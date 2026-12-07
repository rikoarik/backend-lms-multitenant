# FE04 acceptance matrix (learning management & instructor tools)

Dependency: FE02 (tenant context, branch/role scope) — satisfied once FE02 passes. 14 families.
Every authoring surface must keep draft/publish separation, immutable published versions, and
human-only publish/grade actions.

| ID | Route | Must deliver | Required states |
|---|---|---|---|
| LR-01 | `/learning/courses` | course list (search, status, owner), course detail summary, create draft | empty/no-results, draft/published/archived, denied |
| LR-02 | `/learning/courses/:courseId/builder` | 3-pane builder, section/lesson outline, lesson blocks (text/video/PDF/audio/embed), alt/caption fields, preview, autosave draft | saving/saved/error, validation, unsaved exit guard, locked version |
| LR-03 | `/learning/courses/:courseId/versions` | version history, publish validation summary, migration impact | published immutable, missing media, affected offerings |
| LR-04 | `/learning/offerings` | offering/cohort list, schedule/timezone/capacity, roster link | draft/scheduled/full/canceled |
| LR-05 | `/learning/offerings/:offeringId/enrollments` | enrollment list, invite, waitlist, withdraw/revoke | waitlisted/enrolled/revoked/expired |
| LR-06 | `/learning/question-bank` | question list/detail, import preview, pool selection | invalid import, empty pool |
| LR-07 | `/learning/assessments` | assessment rules (attempts, time, pool, release), preview | invalid rules, result withheld |
| LR-08 | `/learning/assignments` | assignment editor, rubric rows, deadline | draft/open/closed, rubric sum invalid |
| LR-09 | `/learning/evaluation` | evaluation queue, attempt/submission detail, rubric scoring | ungraded/in review/graded, incident flag |
| LR-10 | `/learning/grades` | gradebook, publish/revise with reason, incident review | unpublished/published/revised/withheld |
| LR-11 | `/learning/calendar` | calendar/agenda, announcement editor + preview | empty, scheduled, canceled |
| LR-12 | `/learning/media` | media list, upload quota, processing detail | uploading/processing/ready/failed/quarantined/archived |
| LR-13 | `/learning/certificates` | template, eligibility, issue/revoke | eligible/issued/revoked, template missing |
| LR-14 | `/teach` | instructor overview, assigned queues, upcoming live | empty, denied, branch scope |

## Hard rules

- Autosave writes drafts only; publish is explicit and validated; published versions are immutable.
- Grade publication/revise requires a reason and is audited in copy.
- Media upload/transcode is provider-dependent: show real processing states but never fake completion;
  retry disabled with a reason when no worker exists.
- AI drafting (FE07) is insert/review only; no auto-publish.
- Branch/role scoping enforced in mock data and covered by tests (FE02 lesson).

## Evidence

Unit: publish validation, version immutability, rubric validation, grade revision reason.
Component: builder unsaved guard, publish dialog, media processing states, evaluation detail.
Playwright: LR-01, LR-02, LR-09, LR-12 at 1440/1024/390 with screenshots after interaction.
