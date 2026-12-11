# Engineering Rules — Dexotic Universal LMS

Version 1.0 | Status: mandatory project guardrails; implementation and gate approvals remain pending.

## 1. Source of truth and scope

- Read this file, PRD.md, DESIGN.md, app-flow.md, testing-guide.md and implementation-plan.md before changing code. Use the reference image in references/.
- This file supplements the existing specifications and explicitly constrains implementation choices: no BFF, no hardcoded design values outside their canonical sources, and enforce module boundaries. It does not change product scope, grant approval, or select pending vendors. The five baseline Markdown files remain unchanged. Where an architecture candidate conflicts with these constraints, record the conflict and reconcile via an approved ADR before implementing.
- Follow WP00–WP16 and G0–G5; all required modules remain in a single commercial release. Do not self-approve gates. If a decision or dependency is unresolved, report it; do not invent a business rule or vendor.

## 2. System architecture — no BFF

Use a domain-oriented Go modular monolith with REST/OpenAPI as the single authoritative business API. Apply Clean Architecture dependency rules inside each bounded context, pragmatically; no empty layers, speculative interfaces, microservice-per-feature, or generic CRUD frameworks.

```mermaid
flowchart LR
  W[Next.js web] --> E[HTTPS edge / reverse proxy]
  M[Flutter mobile] --> E
  E --> A[Go REST API]
  A --> U[Application use cases]
  U --> D[Domain rules]
  U --> P[Repository and provider ports]
  I[Infrastructure adapters] -. implement .-> P
  I --> DB[(PostgreSQL RLS)]
  I --> X[Storage / payment / AI / media]
  J[Go worker] --> U
```

- Next.js and Flutter consume the same versioned Go API through typed clients generated from the reviewed OpenAPI contract. Client-specific UI composition is permitted in the presentation layer; authoritative business orchestration belongs in Go. Do not introduce a Backend for Frontend (BFF), API aggregation service per client, Node.js business backend, GraphQL wrapper or duplicated API facade.
- No Next.js Route Handlers, API routes, Server Actions, middleware or rewrites used as a business API, business proxy, authorization authority, payment webhook handler, or database access layer. Next.js may render SSR/RSC, manage navigation and rendering, and fetch Go API data for rendering via a typed client. SSR must use only verified request context, forward only necessary credentials to the configured trusted Go API, and never share authenticated tenant responses via a public cache. Browser mutations go to Go, not Server Actions. Framework-only rendering metadata is not a business API.
- A standard infrastructure reverse proxy/ingress may route `/api/v1/*` directly to Go (same origin where appropriate) and other paths to Next.js. It is transport infrastructure, not a BFF; no business logic, data transformation, permission decisions, or client-specific aggregation there. Resolve custom domains, cookie scope, CSRF/CORS, TLS and mobile PKCE/session flows in the approved G1 auth/edge ADR; do not weaken security to bypass BFF restrictions.
- Go alone owns business authorization, tenant scope, validation, pricing, grading, subscription, AI policy, payment verification and data writes. Frontend guards improve UX but are never trusted enforcement. Direct-to-provider signed uploads, media signaling, and approved OIDC flows are allowed only with the scoped authorization and contracts specified in the PRD. Go workers use the same application/domain policies and do not implement a second business backend.

### 2.1 Backend boundaries

Use the existing `internal/<bounded-context>/` inventory in implementation-plan.md. Proposed package convention (final names approved at G1):

```text
apps/api/                     # HTTP startup and composition root
apps/worker/                  # job startup and composition root
internal/<module>/
  domain/                     # entities, value objects, invariants, domain errors
  application/                # use cases, transaction orchestration, ports
  transport/http/             # handlers, request/response mapping
  infrastructure/             # PostgreSQL, provider, queue adapters
internal/shared/              # minimal cross-module kernel
contracts/openapi/            # canonical API schema
```

- Domain imports no HTTP framework, SQL driver, ORM, SDK, transport DTO or concrete adapter. Application depends on domain and ports, not transport or concrete infrastructure. Adapters implement the ports. Wire concrete dependencies in composition roots; do not use hidden global service locators.
- HTTP handlers decode/validate transport input, obtain verified request context, invoke use cases, and map results/errors. No SQL, business policies or provider orchestration in handlers. Repository adapters own persistence details; no HTTP responses or UI logic there. Application controls transaction boundaries; preserve atomicity of financial, enrollment and assessment invariants.
- Each module owns its tables, migrations, domain rules and events. Cross-module operations use explicit application ports or versioned events; no direct writes into another module's tables. Use approved scoped read projections for reporting. Avoid circular imports; use small interfaces at the consuming boundary, not interfaces for every struct.
- Use explicit context propagation, deadlines, cancellation, typed errors, transaction/outbox/inbox semantics and idempotency for retries. No swallowing errors or panics for expected business failures.

### 2.2 Web architecture

```text
apps/web/
  app/                        # routing, layouts, rendering composition
  features/<module>/          # feature UI, hooks, view models, validation mapping
  components/ui/              # shared design-system primitives
  components/patterns/        # shared interaction patterns
  lib/api/                    # typed client setup, error/session handling
  styles/                     # generated theme bindings / global styling
```

- Keep routes thin, features cohesive and UI primitives domain-agnostic. Do not import sibling feature internals; use public interfaces and shared contracts. Avoid a giant global store; keep state local unless sharing is required. Distinguish remote server state from local interaction state. Use approved query/cache conventions and include tenant/user scope in cache identity. Cancel stale requests on switch/logout.
- No database access, provider secret, private server key, raw payment or AI vendor SDK with credentials in web/mobile. No duplicated business validation masquerading as client authority. Presentation validation may mirror contract constraints, but Go enforces final rules.
- Use generated clients and types; do not hand-edit generated artifacts, invent undocumented endpoints, or scatter fetch calls with literal URLs across components. Centralize API origin, auth transport, error mapping, cancellation, pagination and idempotency. Feature wrappers may adapt API results to view models; no fabricated response values.

### 2.3 Flutter architecture

- Feature-first presentation/application (client interaction)/data organization; repositories wrap the same generated API client, not local copies of Go business logic. Use native Flutter widgets and accessibility; do not embed web dashboards as the primary mobile experience.
- State management, navigation and dependency injection conventions approved once at G1; no mixing libraries per feature. Secure storage for credentials, scoped local cache, explicit sync status, safe deep links and tenant switch cleanup. Universal and white-label apps share one codebase; build branding from validated configuration, not forks.

## 3. Design system — no hardcoded styling

DESIGN.md defines the candidate visual values and layout direction. Maintain a single versioned token manifest under `packages/design-tokens/` (format and generation tooling approved at G1). Generate web CSS variables/theme bindings and Flutter ThemeData/ThemeExtension from the same source. Values in DESIGN.md are not permission to paste literals into components.

- Token hierarchy: primitive → semantic → component (component tokens only when necessary). Semantic tokens describe purpose, not appearance. Use shared component variants rather than styling every screen separately.
- Centralize colors (including alpha, gradients if approved, charts, status, SVG fill/stroke, focus and overlays), typography (family, size, weight, line-height, tracking), spacing, dimensions, radius, border widths, shadows/elevation, icon sizing/stroke, breakpoint definitions, layout widths, motion duration/easing, z-index and interaction target sizing. All reusable design values must resolve from approved tokens or named layout/component contracts.
- Forbidden outside canonical token/theme definitions and generated output: raw hex/RGB/HSL/OKLCH/color names used as fixed UI palette, Tailwind arbitrary colors/spacing and raw palette utilities bypassing semantics, Flutter `Color(0x...)`/`Colors.blue` for UI styling, inline fixed typography/spacing/shadows, independent per-page theme definitions, hardcoded chart palettes and repeated arbitrary breakpoints. Use CSS `currentColor` for inherited icons, semantic utility classes if configured, or theme values. No new palette merely because a library ships defaults.
- Allowed literals: token source definitions, generated files, documented non-design structural CSS values (`0`, `auto`, `100%`, `1fr` etc.), layout calculations/geometry that are not reusable styling decisions (e.g. chart data coordinates, SVG path geometry, intrinsic image ratios), test-only fixtures and licensed brand artwork. Document and narrowly allowlist genuine exceptions; no blanket lint disable or arbitrary visual overrides.
- Example web (proposed naming): `color: var(--color-text-primary); background: var(--color-surface); padding: var(--space-4); border-radius: var(--radius-card);`. Example Flutter: `final theme = Theme.of(context);` then `theme.colorScheme.primary`, `theme.textTheme.bodyMedium`, and the generated LMS theme extension for spacing/radius/motion. Examples illustrate semantic access, not approved final token API names.
- Tenant branding is validated configuration: logo, accessible accent/on-accent, permitted terminology and other approved brand settings. Generate bounded theme overrides; reject unsafe/unreadable values and use approved fallback. Do not accept arbitrary tenant CSS or scripts. Do not recolor safety/status semantics indiscriminately. Platform console and global identity keep platform theme. White-label builds use the same token/config pipeline.
- Keep UI consistent with Uxera reference direction: compact light-first workspace, grouped sidebar, breadcrumbs, purposeful AI panel, thin outline icons, restrained borders/elevation. Use reusable buttons, fields, tables, cards, badges, dialogs, navigation and empty/loading/error states. Test responsive layout, keyboard/focus, contrast, text scaling and reduced motion; don't use color alone for status.

## 4. No hardcoded business data or configuration

- Plans, prices, quota, billing terms, trial policy, permission grants, branch scopes, entitlements, module dependencies, grading policy, AI model/provider limits, live capacity, feature flags and industry terminology come from the authoritative server configuration/policy or domain model. No magic constants in screens or duplicated pricing tables. Confirmed invariants can be named domain constants or validated configuration; not every invariant should be mutable by tenants.
- No hardcoded tenant/user IDs, tokens, API origins, storage buckets, credentials, provider IDs, tenant-specific logic or mock metrics in production paths. Use typed configuration validated at startup, `.env.example` with placeholders, deployment secret stores, and safe public config for non-secret frontend values. Never put secrets in `NEXT_PUBLIC_*` or Flutter builds. Missing required config fails safely.
- Centralize status/permission identifiers in reviewed contracts; translation keys for UI copy, locale-aware currency/date formatting and approved industry vocabulary. API is authority for financial values, server time, eligibility and final grading. Use integer money (minor units per currency), explicit currency and UTC timestamps; never floating-point monetary calculations.
- Test/demo fixtures may use deterministic values in dedicated fixture directories with obvious mock mode; never ship them as live data or use mock results as release evidence. Do not duplicate constants across languages; generate from a shared contract where appropriate.

## 5. Tenant isolation, security and persistence

- Resolve tenant from verified membership/resource context on server. Enforce identity → membership → entitlement → action grant → branch/resource → business/safety policy. Never trust client role, tenant header, route slug, hidden control or token claim alone for resource access.
- PostgreSQL RLS and tenant-qualified constraints as defense in depth; application DB role must not own protected tables or have BYPASSRLS. Set verified tenant context transaction-locally using approved connection-pool strategy; fail closed without context. Separate narrowly privileged platform operations and audit them. Parameterize SQL; no cross-tenant fallback, dynamic untrusted identifiers, or unauthorized analytics aggregation.
- Scope files, cache, AI retrieval, job payloads, exports, notifications and live room tokens. Recheck access before asynchronous delivery; purge/partition client caches on switch/revoke. Never put sensitive content in URLs, logs or telemetry.
- Enforce provider webhook signatures, replay protection, idempotency, verified amount/currency and distinct SaaS vs tenant commerce ledgers. Use server-authoritative exams/timers, immutable published content versions, private media and expiring scoped access. AI retrieves only authorized content, respects exam/consent policy, and never independently changes grades, billing or permissions.
- Versioned forward migrations, reviewed rollback/recovery, explicit indexes/constraints and transaction tests. Avoid editing applied migrations. Prove backup restore and safe migration on a representative dataset before release.

## 6. Code quality and dependency discipline

- Keep authored code at most 120 columns per line; aim for 100 when it reads naturally. See [code style](docs/engineering/code-style.md) for scope, legacy debt, and `npm run guard:lines`.

- Prefer clear naming, small cohesive functions/components, typed contracts and minimal abstractions. No copy-paste business logic, mega-components, global mutable state, circular dependencies or dead code. Avoid `any`, unsafe casts, non-null assertions or disabled checks used to conceal errors; validate untrusted input at boundaries.
- Reuse existing components and utilities before creating new ones. Do not introduce frameworks, UI kits, provider SDKs, architecture changes or dependencies without documented purpose, compatibility, security/license and owner review per G1. Pin toolchains and lockfiles. Separate generated files from authored source.
- Real loading, empty, denied, quota, error, reconnect and success states. No fake buttons or silent errors; disabled behavior must match approved policy. Accessibility and localization are part of each feature, not a final cleanup.

## 7. Enforcement and definition of done

Set up checks in WP00 (proposed tools, exact rules and thresholds reviewed at G1). Fail CI for violations in changed production code; baseline existing exceptions with owner-approved issue and expiry, never silently expand them.

| Check | Required evidence |
|---|---|
| Design tokens | Manifest schema validation, deterministic generation/diff, CSS/TSX/Dart AST or targeted style rules for raw literals and palette bypass; include charts and icons, exclude only approved sources/generated/fixtures |
| No BFF | Architecture/import checks and route inventory: no business Route Handlers/Server Actions/proxy wrappers, DB/provider SDK imports in Next.js or Flutter, or duplicated business endpoints; confirm infra routes Go directly |
| Go dependencies | Import boundary checks (e.g. depguard or custom graph check), cycle detection, formatting, vet, lint, test and race suites |
| API contract | OpenAPI validation and compatibility review, client regeneration diff, real integration/authorization tests |
| Security | Secret scanning, dependency scanning, RLS + tenant/branch negative tests, cache isolation, replay/idempotency tests |
| UI/mobile | Typecheck, lint, unit/widget and integration tests, Playwright and Flutter device tests, accessibility and visual review |
| Release | testing-guide.md traceability, evidence for actual execution, no required test falsely marked passed or skipped to unblock release |

These checks are requirements, not implemented tooling. Before marking any work package done, review affected modules for hardcoded values and forbidden architecture, run relevant checks, record commands/results and exceptions, and obtain required gate approval. Report changed files, contract impact, test evidence, known blockers and next authorized scope. Do not silently edit specifications, regenerate shared contracts without ownership, or change release scope.

## 8. Frontend-flow-driven service integration

The active execution rules are in [ORCHESTRATION.md](ORCHESTRATION.md) and [docs/backend/mission.md](docs/backend/mission.md). The former FE-only mission is historical; `FRONTEND-PLAN.md` remains a reference for existing screens and mock behavior. This workflow does not change the baseline product scope or approve G0–G5.

1. Start each slice from an existing Next.js journey. Inspect its routes, screens, mock scenarios, controls, ports, and request/response states. Cross-reference the PRD, app flow, design, test guide and work-package dependencies. Reuse prior evidence and inspect what changed instead of repeating the full audit.
2. Implement the smallest usable Go service slice, including authoritative business rules, authorization, persistence, transaction boundaries and the provisional or approved OpenAPI contract. Add only necessary forward migrations. Do not select vendors or infer missing policy.
3. In the same slice, connect every affected screen and action to Go through the central live adapter. Preserve shared components, styling, layout and explicit demo behavior; no live fallback to fixtures. Frontend checks are not authorization. If a capability is blocked, explain the real limit and keep independent controls functional.
4. Exercise the connected flow, including loading, validation, denial, errors and success. Run backend, frontend, integration and end-to-end checks applicable to the slice. Review, fix, rerun and checkpoint. Mark missing infrastructure-dependent evidence `NOT_RUN` with the exact dependency; never report mocked HTTP, a compile or a build as real-service or browser E2E proof.
5. Track backend implementation, frontend integration and verification separately. Close only the evidence-backed slice, then continue with the next dependency-ready journey without waiting for routine approvals. Scope policy, provider and infrastructure blockers to the affected paths. Do not stop at an audit or checkpoint if authorized implementation remains.

No production deployment, release approval, baseline product change, or weakening of existing safeguards is authorized by this workflow.
