# WP14-R — LR-12 media library and upload processing

Date: 2026-12-10. Live Chromium proof of the media library (LR-12):
reserve → scoped body upload → worker scan/transcode → tenant-scoped
playback, against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, worker running, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=DJQfSMtriGDdBNF4hjU9M`). No G0–G5 gate is approved by this
record. No Go/OpenAPI/migration or product change — frontend proof
only (new spec).

## LR-12 (`runtime.live.ts`, `features/learning/screens-records.tsx`)

- Go (media): `GET /tenants/{slug}/media` (`?id=` selection),
  `POST …/media/uploads` (reservation), `PUT /media/uploads/{token}`
  (public body upload), `POST …/media/{assetId}/retry`,
  `GET …/media/{assetId}/playback`,
  `POST …/media/{assetId}/embed`, `GET|POST|DELETE …/media/embed-hosts`
  (`handler.go:38-51`). Library payload is emitted verbatim by the
  Go handler (scope/quota/assets/table/selected/upload/notices).
- Upload validation (`domain.NormalizeUpload`): file name required
  ≤200 chars, no `/` or unsupported characters; extensions
  `mp4|webm|mp3|m4a|wav|png|jpg|webp|pdf` only, and the extension must
  match the declared kind; size must be one positive value
  (`sizeBytes` XOR `sizeMb`); per-kind caps (image 25MiB proven, video
  2GiB in the payload note). Malformed `branchId` is refused 400
  "invalid branch id". Grant: uploading/retrying requires
  instructor-or-administration (learner 403 "uploading media requires
  instructor or organization administration"); library read is
  membership-scoped (non-member 404 "tenant not found").
- Upload flow: reservation returns `{assetId, uploadUrl, expiresAt,
  maxBytes}` with a 30-minute upload TTL. The body PUT sniffs content
  against the declared type — a mismatched body is refused 400 and
  the asset stays `uploading`; a used token re-PUT is 409 "upload
  session already used"; a bad token is 400. A valid body returns
  `202` in state `processing`.
- Worker: the already-running Go worker drains scan/transcode jobs
  (`ProcessNext`); the structural scanner checks magic bytes
  (executable payloads → quarantine path, no malware engine bundled,
  ADR-005). A small valid PDF reached `ready` on the first poll in
  both the REST probe and the browser proof — processing is never
  advanced artificially by the client. Selected detail shows steps
  Upload → Safety scan → Transcode → Ready to attach, all `done`.
- Playback: tenant-scoped token issue; not-ready asset 409 "asset is
  not ready for playback", unknown asset/non-member 404. The
  short-lived (15 min) public file URL serves the exact uploaded
  bytes anonymously; unknown file 404, bad token and traversal file
  (`..%2fsecret`) 400. Retry is only from `failed` (409 otherwise,
  404 unknown, learner 403).
- Embed allowlist: org-admin only (learner add/remove 403
  "changing the embed allowlist requires organization
  administration"); host must be a bare hostname (scheme/path 400).
  Embed token requires a ready asset (409) and a listed origin
  (403 "origin is not on the embed allowlist"); removing the host
  revokes further issuance (403).
- Frontend: LR-11-style passthrough loader
  (`liveApi.mediaLibrary(slug, id)`). `requestMediaUpload` reserves
  via `createMediaUpload`, then rebases the scoped upload path onto
  the configured API in `sendMediaUpload` (rejects foreign paths,
  non-UUID assets, unsafe sizes, and files over `maxBytes`), and
  returns `queued` "Upload accepted for scanning." only after both
  legs succeed; `mutationFailure` maps Go 400/403/409/503 honestly.
  The screen holds the result in local state (no auto-reload), so
  the success alert persists while the table/counts refresh on the
  next navigation. Live file name/size inputs are read-only and the
  hidden file input drives the upload; learners see the upload
  button disabled with the Go `disabledReason`.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (683 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| REST probe (`probe-media.py`) | Fresh tenant passed fully: owner/learner library 200 (media grant true/false, quota "no published limit"), non-member 404; eight bad reservations 400 with Go messages (empty name, slash name, bad extension, kind mismatch, zero size, no size, image over 25MiB, malformed branch); learner create 403, non-member create 404; reservation `201` + scoped upload URL; library shows `uploading` + step "Waiting for the file body"; playback-not-ready 409, retry-uploading 409, learner retry 403, unknown retry 404; embed-hosts learner 403, scheme host 400, add 201, embed-not-ready 409, unlisted origin 403; mismatched PNG body 400 sniff refusal with asset still `uploading`; bad token 400; valid PDF body 202 `processing`, reuse 409; worker `ready` on first poll (~2s), selected steps all done; playback ready 200, anonymous file read returns the exact 48 bytes, traversal 400, unknown file 404, bad token 400, unknown/non-member playback 404; embed ready 200, host removal 200 then embed 403, learner remove 403. |
| Chromium (`media-library.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=DJQfSMtriGDdBNF4hjU9M`. Test 1: fresh tenant REST validation matrix (7×400, learner 403) then owner UI `/learning/media` picks PDF kind, uploads `probe-ui.pdf` via the hidden file input (reserve POST 201 observed, "Upload accepted for scanning." visible), REST poll durable `ready`, detail page (`?id=`) shows Ready + "Processed and available for authorized playback." + retry guidance, playback URL fetched anonymously returns `%PDF-` bytes, traversal 400, unknown file 404, unknown/non-member playback 404, embed-host lifecycle (empty list, learner 403, scheme host 400, add 201, embed 200 for listed origin, 403 unlisted, remove 200, 403 after removal). Zero page errors. Test 2: REST-seeded PDF — not-ready playback 409, retry-uploading 409, learner retry 403, body PUT 202, worker ready, learner UI shows the ready asset with Queue upload disabled and the administration-role reason. Zero page errors. Test 3: learner/owner-quota LR-12 in ID locale at 390px, `scrollWidth ≤ 390`, zero page errors. |
| Regressions (Chromium) | Combined `calendar-notifications`+`certificates`+`exam-incidents`+`reports`+`tenant-modules` (15 tests): 6 passed, 9 failed on disposable-DB identity rate limits (429s at sign-in, limiter not weakened). Isolated reruns after clearing `identity_rate_limits`: `exam-incidents` **3/3 PASS**, `reports`+`tenant-modules` **6/6 PASS**. Effective coverage 15/15. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `DJQfSMtriGDdBNF4hjU9M` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Only PDF assets were uploaded end-to-end (browser + probe). Video/
  audio/image transcoding through ffmpeg variants, caption/transcript
  generation, and the player UI were not exercised; the detail
  stepper and playback bytes are proven, not in-browser playback.
- `failed` and `quarantined` asset paths were not seeded: retry-from-
  failed success, quarantine on dangerous magic bytes, and their UI
  states remain unit/Go-tested only. Retry refusal paths (409/403/404)
  are proven above.
- Embed token issuance is REST-proven only; there is no embed-host
  management UI in LR-12, so no browser embed flow is claimed.
- Expired upload/playback tokens (30 min / 15 min TTLs), mid-transfer
  abort, oversized-body rejection at PUT, quota-limit enforcement
  (fresh tenant publishes no limit), and real-branch scoping
  (`branchId` with a real branch) were not exercised.
- The structural scanner is signature-only by design (ADR-005); no
  malware-engine claim is made.
- No Go/OpenAPI/migration change in this slice.
