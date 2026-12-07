# FE06 fixture specification — advanced examination / CBT (synthetic)

Fixed clock: `2026-12-03T09:00:00+07:00`. Timezone: `Asia/Jakarta` unless stated.

## Sessions (EX-01)

| Id | Title | Course | Window | Pool | Questions | Capacity | Registered | State |
|---|---|---|---|---|---|---|---|---|
| `exs_algebra_final` | Algebra final | Algebra foundations | 2026-12-10 09:00 → 10:30 | `p_algebra_core` (3) | 3 | 30 | 24 | scheduled |
| `exs_science_live` | Science practical check | Science practicals | 2026-12-03 09:00 → 09:45 | `p_science_practical` (1) | 1 | 20 | 18 | live |
| `exs_leadership_closed` | Leadership quiz | Leadership essentials | 2026-11-20 13:00 → 14:00 | `p_algebra_core` (3) | 3 | 25 | 25 | closed |
| `exs_onboarding_canceled` | Onboarding safety check | New staff onboarding | 2026-12-15 10:00 → 11:00 | `p_algebra_core` (3) | 3 | 40 | 0 | canceled |

Eligibility per session:
- `exs_algebra_final`: Jakarta branch membership + Algebra completion. Bandung member → denied with reason.
- `exs_science_live`: Bandung branch membership.
- Closed/canceled: no eligibility path (read-only rows).

Validation rules for create:
1. Title required (≥ 3 characters).
2. `startAt < endAt`, both with an explicit IANA timezone.
3. No overlapping window for the same course + cohort.
4. Capacity integer ≥ 1 and ≤ 500.
5. Requested questions ≥ 1 and ≤ pool size.
6. Pool must exist in the tenant.

Accommodations summary per session: count plus a note that details live in EX-02.

## Incidents (EX-02)

| Id | Learner | Assessment | Signal | At | Duration | State | Accommodation |
|---|---|---|---|---|---|---|---|
| `inc_001` | Dimas Aryo | Algebra final | connection loss | 2026-12-03 09:42 | 3 min | open | none |
| `inc_002` | Citra Dewi | Algebra final | focus change | 2026-12-03 09:47 | 1 min | reviewed | +10 minutes, granted |
| `inc_003` | Eka Putri | Science practical check | network flap | 2026-12-03 09:20 | 1 min | dismissed | none |
| `inc_004` | Gilang Ramadhan | Leadership quiz | connection loss | 2026-11-20 13:31 | 6 min | reviewed | expired 2026-11-21 |

Signal labels must state **non-biometric**: "connection loss (network signal)" and "focus change (tab
visibility)" — no webcam, microphone, face match, keystroke or identity data exists anywhere in the payload.

Decisions:
- Grant accommodation: reason ≥ 8 characters + expiry in the future. An expired accommodation row shows
  the expiry and cannot be granted again.
- Dismiss incident: reason ≥ 8 characters.
- Every decision appends to a per-incident history in session state.
