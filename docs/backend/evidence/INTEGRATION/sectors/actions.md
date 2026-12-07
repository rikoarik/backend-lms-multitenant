# Slice — sector actions (7)

Team: Team Sectors
Date: 2026-12-07
Status: 5 **LIVE_VERIFIED (stubbed contract)**, 2 **BLOCKED (no endpoint)**.
Runtime against a real Go API + PostgreSQL: **NOT_RUN**.

| Action | Status | Endpoint | Notes |
|---|---|---|---|
| `correctSchoolAttendance` | LIVE_VERIFIED | `GET /school/classes/{classId}/attendance` then `POST /school/attendance` | Reads the server's current attendance date before posting, because the port input has no date field. Sends `source: "manual"`, `minutes: 0` and the reason as `correctionReason`. |
| `publishReportCard` | LIVE_VERIFIED | `POST /school/terms/{termId}/report-cards/{learnerId}/publish` | The endpoint accepts no body; the free-text reason is not stored and the result message says so. |
| `revokeGuardianLink` | LIVE_VERIFIED | `POST /school/guardians/{guardianId}/revoke` | Body `{reason}`. |
| `lockHeGrades` | **BLOCKED** | none | `internal/highered` exposes no grade-lock route. Returns `blocked` without a request; nothing is changed. |
| `reportCommunityPost` | LIVE_VERIFIED | `POST /community/reports` | Body `{targetType:"post", targetId, reasonCode}`. Empty post/reason returns `validation_error` before the call. |
| `decideModerationItem` | LIVE_VERIFIED | `GET /community/reports?state=open` then `POST /community/moderation` | Uphold → `action:"hide"`, dismiss → `action:"dismiss"`, with the report id and target. A member report is refused because its required `groupId` is not in the report DTO. |
| `overrideCompliance` | **BLOCKED** | none | No compliance-override route exists in `internal/corporate`. Returns `blocked`; counts are unchanged. |

## Tests

`apps/web/lib/api/live/modules/sectors.test.ts` and
`apps/web/lib/api/live/modules/corporate.test.ts` cover the request method,
path and body for the five live actions, the no-request behaviour of the two
blocked actions, and the no-session path (all return `blocked`, never a silent
success).

## Gate

| Command | Exit | Output |
|---|---|---|
| `npm --workspace @lms/web run typecheck` | 0 | `tsc --noEmit`, no diagnostics |
| `npx --workspace @lms/web vitest run lib/api/live/modules/sectors.test.ts` | 0 | 24 passed |
| `npx --workspace @lms/web vitest run lib/api/live/modules/corporate.test.ts` | 0 | 16 passed |
| `npm --workspace @lms/web run lint` | 0 | `eslint .`, no findings |

## Gap

- `publishReportCard.reason` is accepted by the UI but dropped by the API.
- `lockHeGrades` and `overrideCompliance` have no route; their UI buttons are
  blocked honestly (the compliance button is disabled by
  `overrideDisabledReason`).
