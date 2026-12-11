# WP14-AP — AI-01 tutor send (enabled policy) live proof

Date: 2026-12-10. Live Chromium proof of `/t/{slug}/learn/ai`
(`AITutorScreen`), against Go and disposable PostgreSQL (canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`). Served bundle
`BUILD_ID=jBxLe-RFWBTH9kKxgc6co` (no rebuild; no product/Go/OpenAPI/migration
change needed). No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST mirroring `probe-ap.py` (EXIT 0, slug `live-ap-*`):
school tenant with `learning`+`ai` modules and a published plan carrying
`limits:[{key:"ai_messages",value:100}]` (effectiveAt now−10s), learner
invite/accept, published course (Photosynthesis lesson) + open offering +
enrolment. AI policy enabled by owner (`stub-model`, retention 30) only after
capturing the disabled-policy denials.

- **REST:** disabled policy — learner tutor 403 `AI is disabled by the tenant
  policy`, learner policy GET/PUT 403 `AI policy requires a tenant
  administrator grant`, owner enable without a model 400 `an enabled AI
  policy needs at least one allowed model`. After enabling: learner and owner
  tutor 200 grounded (`According to the authorized course material: …convert
  sunlight and water into oxygen…`, `refused:false`, `model:"stub-model"`, one
  citation `Photosynthesis`/`Module`); empty question 400 `a question is
  required`; malformed courseId 400 `courseId must be a valid id`; unknown
  course 404 `course not found`; non-member 404 `tenant not found`; anon 403
  `authentication required`; usage meters exactly the two answers
  (`used` +2, `byFeature.tutor` +2, `remaining` 100−used).
- **UI (learner):** composer enabled; Send posts exactly one
  `POST …/ai/tutor` (200, grounded answer + citation asserted on the
  intercepted response — a recorded send clears the composer and reloads, so
  the transient alert is not the durable proof); composer clears; REST usage
  advances by exactly 1.
- **UI (owner, not enrolled):** composer disabled with verbatim
  `No enrolled course was found, so the tutor has no course content to ground
  an answer in.`; Send disabled; no answer fabricated.
- **ID locale:** 390px `lang=id` (`Tutor kontekstual`), composer enabled,
  `scrollWidth ≤ 390`. Zero page errors in every test.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suite | `ai.test.ts` **23/23 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy (953, 954, 994, 995, 1040, 1080, 1764). |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`ai-tutor.spec.ts`, new) | **4/4 PASS** on served `BUILD_ID=jBxLe-RFWBTH9kKxgc6co` (no rebuild). |
| Regression (Chromium) | `workspace.spec.ts` "reads the AI tutor context from Go" **1/1 PASS** isolated. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- The model provider is the deterministic non-production stub
  (`aiProvider.NewStub()` in `backend/apps/api/main.go`, production wires
  `NewUnavailable`); a real vendor remains a G1 decision. The 503
  `no AI model provider is configured` unit path is unchanged and unreachable
  on this stack by design.
- No-sources refusal (`refused:true`), quota-exhausted and
  model-not-allowlisted UI variants were not exercised live this slice
  (REST-proven logic in Go/unit tests only).
- Tutor history is not stored by the API; the thread always starts empty.
