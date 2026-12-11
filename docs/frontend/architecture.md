# Frontend architecture (FE mission)

Scope: Next.js web presentation + isolated mock adapters. No BFF, no business API, no DB,
no provider SDK, no Go, no Flutter. All business authority remains with the future Go API.

```
frontend/
  app/                    # thin routes/layouts only
  features/<module>/      # screen composition, hooks, view models
  components/ui/          # domain-agnostic primitives (gallery + tests)
  components/shell/       # app shell, nav, tenant/role context chrome
  components/patterns/    # reusable page patterns (table page, settings, wizard)
  lib/api/                # typed ports, runtime bootstrap, error/session handling
  lib/context/            # session, tenant, branch, scenario context
  mocks/                  # dev/test only: fixtures + deterministic adapter
  styles/                 # token bindings and global base
shared/packages/design-tokens/   # single token manifest + generator + generated CSS/TS
tools/                    # guards, runtime selector, route scaffold, baseline check
docs/frontend/            # evidence, assumptions, matrices, handoff
```

## Rules enforced

- Routes are thin: they import one feature screen and pass params. No `route.ts` handlers,
  no Server Actions, no DB/provider imports, no mock imports.
- Features consume **ports** through `usePorts()`; only `lib/api/context` wires the runtime.
  No feature imports `@/mocks` or fixtures. Enforced by `tools/guard-architecture.mjs`.
- `lib/api/runtime.ts` is generated per command: demo (mocks) or live (fails closed).
  Production build must not contain mock markers; checked by `tools/check-prod-build.mjs`.
- All visual values resolve from `shared/packages/design-tokens` CSS custom properties. Raw colors,
  arbitrary Tailwind palette utilities, per-page themes and inline styling literals are rejected
  by `tools/guard-tokens.mjs` with a narrow, documented allowlist.
- Tenant branding is validated configuration (accent contrast); semantic status colors are never
  tenant-recolored. Platform/global account keep neutral branding.
- Tenant/role/branch switches reset queries, caches and sensitive view state; no stale chrome.
- Client permission filtering is UX only, never represented as security.

## Data ports

`lib/api/ports.ts` defines provisional view-model contracts derived from FR/BR and source
requirements. They are **not** approved endpoint paths. `docs/frontend/handoff.md` maps each port
to the future Go contract and lists integration tests NOT_RUN.

## Runtime selection

| Command | Runtime | Mock code in bundle |
|---|---|---|
| `npm run dev` / `npm test` | demo | yes (local only) |
| `npm run build` (prod target) | live, fail-closed | no |
| `npm run build:demo` | demo | yes, explicitly local demo |

A visible demo banner (`role="status"`, persistent) renders in demo builds only. There is no
fallback from live to mock.
