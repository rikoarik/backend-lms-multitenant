# FE00 evidence — foundation, design system, shell, system states

Status: **FE_VERIFIED_MOCK** — independent review returned FIX_REQUIRED (3 High/8 Medium); both fix passes were re-checked and passed. Web mock only; no G0–G5 or production claim.
Date: 2026-12-03.

## Scope delivered

- Token manifest `packages/design-tokens/tokens.json` → CSS/TS bindings; token guard with a narrow allowlist.
- Next.js 16 + React 19 + TypeScript web app, npm workspaces, pinned toolchain.
- Typed provisional ports (`lib/api/ports.ts`), deterministic demo adapter, fail-closed live runtime,
  build-time runtime selection, scenario harness (success/loading/empty/error/denied/timeout/offline/quota/suspended/pending).
- Shared UI primitives + gallery at `/dev/gallery`.
- App shell: grouped navigation by mode/role/preset, tenant switcher, branch scope, mode switch,
  breadcrumbs, notification/account chrome, mobile drawer, persistent demo banner with scenario/identity controls.
- 96-family route registry and thin route files; placeholders are explicitly labelled and not closed.
- System states: `/status/access` (SY-01) and `/status/recovery` (SY-02), all source variants.
- Guards: token, architecture (no BFF/server actions/DB/provider/mock leakage), route integrity,
  baseline hash, production mock-exclusion.

## Verification (actual commands)

| Command | Result |
|---|---|
| `npm run verify` | pass — baseline 8 unchanged, guards OK, typecheck, lint, Vitest 34/34 |
| `npm run build` | pass — clean output; log `build/live-build.log`, check `build/live-check.txt` |
| `npm run build:demo` | pass — explicit demo build, 26 mock marker hits; log `build/demo-check.txt` |
| `npm run test:e2e` | pass — 111/111, 4 expected skips (1440, 1024, 768, 390, 360) |

Screenshots: `screenshots/` across 1440/1280/1024/768/390/360 — status access/recovery, tenant shell, gallery, reset/delete/accept interaction evidence.

## Manual checks

- Keyboard: skip link, visible focus on gallery button, dialog focus handled by native `<dialog>`.
- Reduced motion: global token override; spatial transitions collapse to 0ms.
- Contrast: canonical accents validated; tenant accent rejected unless it reaches 4.5:1 with white or dark text.
- Density/visual direction: compact light-first workspace, grouped sidebar, thin outline icons,
  restrained borders/elevation, 4/8-based spacing. No gradients or decorative media.

## Known limitations

- Reference `references/uxera-dashboard.webp` was inspected via a downscaled local thumbnail. The shell
  follows its direction (grouped left rail, compact learner-home cards + table, docked AI panel,
  restrained borders) without copying branding or content. This is a direction review, not a pixel diff.
- No automated axe/pa11y run; a11y checked by semantics, labels, focus and responsive review.
- Independent review returned FIX_REQUIRED twice; the second re-check passed with no High/Medium blocker. Closed: tenant slug/URL switching + navigation, recovery preview transitions, neutral account chrome, module-aware navigation, typography guard/weights, unique ids, six-width evidence, contextual system links, structural demo exclusion, reproducible live/demo build logs and artifact hash.
- All data is synthetic; no backend, payment, AI, identity, media or deployment verification exists.
