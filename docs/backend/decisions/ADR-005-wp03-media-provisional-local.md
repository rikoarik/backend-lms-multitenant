# ADR-005 — WP03 media: provisional local storage, structural scan and ffmpeg

Date: 2026-12-06
Status: provisional (reversible, does NOT approve G0/G1)
Authority: AGENTS.md §2–§5, §7; `contracts/openapi/v1.yaml` is the canonical business API.
Extends: ADR-003 (WP01 runtime defaults), ADR-004 (WP02 platform scope).

## Context

WP03 implements media (FR-15): signed direct uploads, a safety scan, asynchronous
transcoding, a ready/quarantined state machine, short-lived playback and embed
tokens, an embedder allowlist and per-tenant storage accounting. Several provider
choices — object storage, transcoding service, malware engine, CDN — are open at
G1. Rather than stub them with fake results, WP03 ships provider-neutral ports and
one honest local adapter per port. Every default below is provisional, narrow and
replaceable without touching the domain or application layers.

## Decision — implemented surface

`contracts/openapi/v1.yaml` documents only served operations. WP03 adds:

| Area | Operation | Path |
|---|---|---|
| Tenant | media library + quota | `GET /tenants/{tenantSlug}/media` |
| Tenant | request a signed upload | `POST /tenants/{tenantSlug}/media/uploads` |
| Tenant | retry a failed asset | `POST /tenants/{tenantSlug}/media/{assetId}/retry` |
| Tenant | issue a playback token | `GET /tenants/{tenantSlug}/media/{assetId}/playback` |
| Tenant | issue an embed token | `POST /tenants/{tenantSlug}/media/{assetId}/embed` |
| Tenant | list embed hosts | `GET /tenants/{tenantSlug}/media/embed-hosts` |
| Tenant | add embed host | `POST /tenants/{tenantSlug}/media/embed-hosts` |
| Tenant | remove embed host | `DELETE /tenants/{tenantSlug}/media/embed-hosts/{host}` |
| Public | upload body (token is the credential) | `PUT /media/uploads/{token}` |
| Public | playback file (token is the credential) | `GET /media/playback/{token}/{file}` |

The public routes trust only the opaque token. The token is prefixed with the
tenant UUID (`<tenantID>.<random>`) so the unauthenticated request can publish the
RLS tenant scope *before* reading the token row; possession is still proven by the
SHA-256 hash of the whole token.

## Provisional defaults (replaceable at G1)

| Decision | Provisional value | Reversal |
|---|---|---|
| Object store | local filesystem root from `LMS_MEDIA_STORAGE_DIR` (default `./.data/media`) | implement `application.Storage` with an S3-compatible adapter |
| Transcoder | local `ffmpeg`/`ffprobe`, single-rendition HLS + poster | implement `application.Transcoder` with a managed service |
| Scanner | structural magic-byte check against the declared MIME; executable signatures are quarantined | implement `application.Scanner` with an antivirus engine |
| Upload TTL | 30 minutes (`domain.UploadTTL`) | named constant |
| Playback/embed TTL | 15 minutes (`domain.PlaybackTTL`) | named constant |
| Size ceilings | video 2 GiB, audio 512 MiB, image 25 MiB, PDF 50 MiB | named domain constants |
| Storage quota key | `storage_gb` from the published plan limits | catalog data, not code |

A host without `ffmpeg` still serves the API: transcoding jobs fail cleanly with a
retryable, coarsely-worded job error and never mark an asset ready. `clamscan` is
deliberately **not** required; the structural scanner is a safety filter, not a
malware guarantee, and the port is the seam where a real engine replaces it.

## Roles and authorization

- `owner`, `admin`, `instructor` may request uploads and retry failed assets.
- `owner`, `admin` may change the embed allowlist.
- Every authenticated media route resolves membership through tenancy
  (`WorkspaceAccess`) and re-derives tenant scope server-side; no client header is
  trusted.
- Playback and embed tokens are tenant-scoped, purpose-tagged and expiring. An
  embed token additionally requires the requesting origin to be on the tenant's
  allowlist.

## Quota

`CreateUpload` asks the entitlements catalog for the published `storage_gb` limit
and refuses an upload that would exceed it. A plan with no published limit is
reported as "no published limit" in the UI; WP03 never invents a ceiling. The
library response always reports actual usage so the frontend renders truth, not a
placeholder metric.

## Consequences

- RLS applies to every media table. Only the worker claims jobs, under explicit
  platform scope; the API never writes cross-tenant media rows.
- Derived files are published under the asset's tenant-scoped prefix. Playback
  reads only a persisted variant, an HLS segment of the asset's own playlist, or
  the stored PDF original.
- Replacing any provider means adding an adapter, not editing the domain,
  application or transport layers.
