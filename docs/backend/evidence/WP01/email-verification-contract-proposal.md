# Email verification HTTP proposal

Status: draft for contract and security review. These paths are not mounted, are not part of the authoritative OpenAPI contract, and must not be used to generate clients until reviewed.

Proposed `POST /api/v1/auth/email-verification/request` accepts only JSON `{ "email": "..." }`. A syntactically valid request returns empty `202` whether or not an account exists, is verified, hits an address-specific limit, or delivery fails. Invalid syntax returns `400`. The shared network ingress limit returns `429` with `Retry-After`; unavailable ingress limiting or trusted network resolution returns `503`.

Proposed `POST /api/v1/auth/email-verification/confirm` accepts only JSON `{ "token": "..." }`. Successful confirmation returns empty `204`; invalid, expired or consumed token returns generic `403`; network limiting returns `429` with `Retry-After`; infrastructure failure returns generic `503`.

Both require `application/json`, reject unknown fields and trailing JSON, cap request bodies, apply the network ingress limit before parsing, and send `Cache-Control: no-store`. Tokens must never enter URLs, logs, traces or analytics. The network resolver must derive identity from an approved trusted edge and must not trust arbitrary client forwarding headers. Only the guarded application service may be connected to these handlers. Failures in request delivery or account-specific limiting cannot affect the observable status; a non-sensitive observer records operational failures.

Equal status and body do not prove timing resistance: SMTP delivery is synchronous and may reveal account existence by latency. Before mounting, implement and test an appropriate non-enumerating delivery design, reviewed CSRF/CORS and edge policy, production limiter configuration and secret management, rate limits and retention, delivery retries and availability, localized copy, grants and function ownership. A real sender, owner-reviewed OpenAPI contract, generated client and frontend integration remain required.
