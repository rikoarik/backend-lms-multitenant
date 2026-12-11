# Bilingual follow-ups (separate from backend mission, 2026-12-04)

Source: `.opencode/todo.md` + `.opencode/verification-checklist.md` at backend-mission start.
These remain authorized FE-only work, tracked here so the backend TODO stays focused.
They do NOT block backend foundation unless a file directly conflicts with integration.

## Remaining (from previous mission)

- [~] B3 — Tenant (TN): Audit screen + final audit — `npm run verify` 166/166 green at checkpoint.
- [ ] B4 — Reporting/School: bungkus + katalog (RP/IN/AT, SC/HE)
- [ ] B5 — Sisa domain: auth/onboarding/commerce/live/exams/ai/corporate/platform/system/marketing
- [ ] B6 — Poles keterbacaan: haluskan terjemahan kaku tanpa ubah makna/tes
- [ ] B7 — Mock/fixture: label UI dari mock ikut katalog; konten milik tenant tidak diterjemahkan mesin
- [ ] V2 — `e2e/i18n.spec.ts` hijau lintas 6 lebar
- [ ] V3 — Full e2e hijau + live/demo build tanpa mock bocor
- [ ] V4 — Bukti Indonesia: screenshot/catatan mode `id`

## Rule

- Backend integration must not silently overwrite these files. If a backend live adapter touches
  `frontend/lib/api/*` or `frontend/lib/i18n/*`, reconcile with the bilingual owner first.
- Baseline specifications remain byte-identical (`npm run baseline:check`).
