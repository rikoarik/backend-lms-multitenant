# Real-service integration checkpoint — 2026-12-07

This checkpoint does not claim completion of the integration mission or approval of any release gate.

The backend checkout contains a web application with live adapters; the separate
`frontend-lms-multitenant` checkout still has an entirely unavailable live runtime.
The integration report in this checkout counts registered loaders and actions,
not complete workflows or real-service verification: it reports 91/96 screens,
56/62 actions, and 168/258 contract operations. Many earlier adapter checks used
stubbed responses, and registered adapters may still be partial or blocked.

## This run

- Started a new isolated PostgreSQL 17 container and applied migrations 000001–000019 in order with `ON_ERROR_STOP=1` (exit 0).
- Started the Go API against that database and the Next.js web app in live mode, with explicit local API origin and CORS configuration. Generated design tokens before testing.
- Ran `PW_CHROMIUM_EXECUTABLE_PATH=/usr/bin/chromium PW_API_BASE_URL=http://127.0.0.1:18090/api/v1 PW_BASE_URL=http://localhost:3100 ... npx playwright test --config=playwright.live.config.ts` from `apps/web`: **2 passed**, 24.9s. Local test-only platform credentials were supplied through environment variables.
- The tests exercised sign-in rejection and success, creation of a workspace and first branch, persisted workspace selection, a real course catalogue across reload, and switching between manage and learn modes. Setup data was created through the Go API. These two tests do not establish coverage for other modules, tenant isolation adversarial cases, or production readiness.
- The first run could not launch the missing Playwright-managed browser; downloading it returned HTTP 403 from the environment's network policy. The live Playwright configuration now accepts an optional explicit Chromium executable path, and the passing run used the preinstalled browser. A subsequent attempt used a Next.js development origin that blocked its own dev resources; the passing run used `localhost` with matching API CORS configuration.

## Branch creation refresh

The TN-02 branch form already posted to the Go API, but after a successful
creation its table and branch selector retained stale data. The screen now
reloads the branch list and refreshes the session after a live save, retains
the result message across the reload, and reports a session-refresh failure
without suggesting that the already-created branch was not saved. Demo mode
retains its existing behavior.

On the same isolated PostgreSQL database and local live services, the extended
`workspace.spec.ts` browser test passed (1 test, 18.9s): it creates a branch
through the UI, checks the Go POST returned 201, sees the new table row and
selector option without reloading, then confirms the row persists after reload.
`node tools/select-runtime.mjs live && npm --workspace @lms/web run typecheck`
and `npm --workspace @lms/web run lint -- --no-cache` both exited 0. This covers
branch creation and refresh only; branch editing, deletion and organization
mapping remain unsupported as described in TN-02.

## Workspace-switch failure and isolation

Tenant routes previously swallowed a failed session switch and displayed a
loading state indefinitely. They now show the typed error and its retry action;
a valid membership can also initiate a switch when no workspace is active.
The route continues to hide workspace content until its session matches the URL.

The live `workspace.spec.ts` test `switches verified workspaces...` passed
(1 test, 10.6s) with Chromium, Go and the isolated PostgreSQL database. It
creates two workspaces for one owner and a third for a different owner, asserts
the Go branches endpoint denies cross-tenant access, injects a network failure
for the first workspace-switch PATCH, verifies the visible error, then retries
against Go and verifies the intended workspace. It also checks a nonmember's
tenant route shows no workspace access and no outsider name. The initial test
attempt found an ambiguous Playwright alert locator; the locator was narrowed
and the rerun passed. Live TypeScript and targeted ESLint checks exited 0.
This is a focused negative test, not a complete tenant-isolation audit.
The full live browser suite subsequently passed all 3 tests in 26.7s.

## Invitation acceptance and discovery gap

Review found that registration creates an unverified email but invitation
acceptance by ID previously trusted an email match alone. The session resolver
now carries the database's email-verification state into the authenticated
actor; accepting by ID requires that state. Token acceptance remains available
to an unverified account and remains bound to the invited email. The provisional
OpenAPI description records this restriction. The live workspaces screen no
longer reports zero pending invitations as fact: the API currently returns an
unconditional empty list and the screen explicitly reports that listing is not
available. Demo behavior remains separate.

Against Go and isolated PostgreSQL, the focused Chromium test passed (1 test,
5.6s): an unverified invitee was denied acceptance by ID, accepted the token,
was denied a token replay, and saw the resulting membership and listing notice
in the real web app. Invitation setup and redemption were HTTP API operations,
not a completed invitation UI workflow. Identity, tenancy and HTTP-auth Go
tests passed; live TypeScript, targeted ESLint, and 12 i18n tests passed.

**Still blocked:** the account UI cannot discover or redeem invitations because
the list is not implemented and there is no email-verification or approved
delivery provider. The provisional invite endpoint returns the raw token to the
inviter; this is not a production delivery mechanism. A verified-email flow,
secure recipient-scoped discovery, delivery and browser acceptance UI are
needed before the invitation feature can be marked complete.

## Course draft metadata

The builder sent only title and objective to the full-replacement draft PUT,
which deleted any existing sections and reset other settings. A provisional
PATCH on the same draft resource now updates only title and objective in Go,
checks authoring permission and entitlement, validates course metadata, and
increments the draft revision without replacing the outline. The live adapter
uses this endpoint; the builder also tracks the last successful save for its
unsaved-changes state. The OpenAPI contract describes the new operation.

The focused live Chromium test passed (1 test, 14.8s): it seeded a course with
sections, lesson, block and metadata via the Go API, edited the title and
objective in the builder, verified the PATCH and persistence after reload, and
compared the full returned outline and unrelated settings before and after.
A learner's PATCH was denied and the title remained unchanged. Go learning
tests, live typecheck, targeted ESLint, backend and integration guards, and
OpenAPI YAML parsing passed. This verifies metadata editing only; simultaneous authoring conflict handling and
the existing full-draft PUT require further review. The existing typed client is
handwritten; generated client adoption remains outstanding.

## Course creation

The live course catalogue now opens a draft-creation dialog and submits title and
objective to the existing Go course endpoint. On confirmed success it opens the
returned course's builder. The server selects the default visibility; demo mode
keeps creation disabled. An uncertain response tells the user to check the
catalogue before retrying because creation has no idempotency contract.

The focused live Chromium test passed (1 test, 10.8s) against Go and isolated
PostgreSQL: it checked empty-title feedback, the real API's short-title 400,
created a private draft, opened the returned builder, and verified its title
after reload and via the API. The learning metadata regression additionally
verified a learner's course-creation request receives 403 (both focused tests
passed together in 16.7s before the extra validation assertion was added).
Live typecheck, targeted ESLint, 26 learning/i18n tests, integration guard and
architecture guard passed. The first run of the additional validation assertion
used the wrong accessibility role for the existing status message; correcting
the test locator yielded the passing result. This does not complete authoring,
publishing, or the other learning workflows.

## Course publication

The versions screen now retains a successful publish result when the version
list reloads, respects its disabled reason, and uses a live-appropriate reason
hint instead of demo audit guidance. No publication policy moved to the client.

Two focused real-service browser tests passed (26.3s) against Go and isolated
PostgreSQL. The publication test observed Go reject an incomplete draft,
published a valid draft, checked the refreshed version and success message,
and verified that a later draft metadata edit did not change the published
snapshot. The companion test verified that a learner receives 403 when trying
to publish. The valid outline was seeded through the API because outline
authoring is not complete in the web builder. Live typecheck, targeted ESLint,
and 26 learning/i18n tests passed. This is not a concurrency or full authoring
verification; the versions screen's in-progress learner projection and the
existing full-draft PUT still need review.

## Offering schedule and save

The live editor previously sliced UTC timestamps into local inputs, shifting
schedules on save, and retained stale form data after a successful update. It
now renders dates in the offering timezone, preserves unchanged stored instants
and access settings, refreshes the selected offering after save, and refuses a
missing edited record rather than defaulting its access. New live forms no longer
contain demo dates or a sample capacity. Invalid, nonexistent and repeated wall
times are rejected rather than silently assigned an instant. The conversion's
overlap check searches 15-minute increments within three hours; historical or
unusual timezone transitions outside that range need further review.

The focused live Chromium test passed (1 test, 24.9s) against Go and isolated
PostgreSQL. It edited a Jakarta offering across local midnight without changing
the stored instants or open access, created another offering through the form,
checked validation and server persistence, and retained the later occurrence of
a repeated New York wall time during an unrelated edit. An earlier regression
run revealed stale input state following a fast reload; the selected record now
keys the form and the final run passed. Live typecheck, targeted ESLint and 26
learning/i18n tests passed. Creation still has no idempotency contract; enrollment
and more unusual timezone transitions remain to be verified separately. The
wall-time conversion helper is also used by assignments and exam scheduling;
their real-service browser regressions were not run in this slice.

## Assignment editing and CBT scheduling

The live assignment adapter previously discarded rubric level descriptions,
replaced IDs when criteria were renamed, and ignored the editable feedback mode.
It now sends stable row IDs, preserves the current server level descriptions,
and fails with a reload message if the rubric shape changed. Assignment rows
link to their editor and a successful save refreshes the data. The CBT screen
now selects an available pool, avoids demo-only schedule and capacity defaults
in live mode, reports conversion failures, refreshes after creation, and shows
session dates in the session timezone.

The two focused Chromium tests passed (28.5s) against Go and isolated
PostgreSQL. One edited an assignment's title, criterion and feedback mode and
verified its IDs, level descriptions and deadline remained intact after reload.
The other scheduled a CBT session with a Jakarta midnight window, verified the
UTC instants in the Go response, and checked the local date and persistence in
the browser. The question pool and assignment were created through API setup.
Live typecheck, targeted ESLint and 35 learning/exam/i18n tests passed. An
initial assignment test used an exact label locator that included a required
marker; correcting the locator yielded the passing result. Assignment creation,
grading, CBT attempts, incident handling and concurrent assignment edits remain
outside this verification; the full-replacement assignment PUT lacks an
optimistic-concurrency contract.

## Offering roster and capacity

The selected offering now links to its roster. The roster retains action results
after a refresh and permits waitlist, withdrawal and revocation controls when a
full offering blocks invitations. Its live copy no longer claims a branch filter
or an audit trail that the API does not supply. Go now locks the offering row
while applying an enrollment transition, so capacity counts and waitlist
positions in this path are serialized per offering.

The focused Chromium/HTTP test passed (1 test, 17.9s) against Go and isolated
PostgreSQL. Two concurrent owner enrollment requests for one seat returned one
201 and one 409; the UI then added a waitlisted learner to the full roster and
showed the persisted row. Two concurrent waitlist requests received distinct
positions, a learner was denied roster access, and that learner could join the
open waitlist. Go learning tests, live typecheck, targeted ESLint and backend,
integration and architecture guards, and 26 learning/i18n tests passed. This does not prove paid checkout
capacity reservation: `GrantPaidAccess` is a separate path that explicitly does
not recheck capacity, so payment reservation and reconciliation remain open.
Branch-scoped roster authorization and immutable enrollment audit evidence also
remain unverified.

## Learner enrollment and text-lesson progress — 2026-12-08

The live learner offering now refreshes after enrollment and links an enrolled
learner to the player; the enrolled-course list links back to the offering.
The player can submit explicit completion for a text-only content lesson, reads
the resulting progress back from Go, and exposes links to other lessons. Demo
mode does not call this live action. Go rejects direct self-completion of quiz,
assignment, empty and non-text/media lessons until verified completion paths are
available. The progress screen labels 100% as lesson progress and does not infer
certificate eligibility or show the fabricated certificate count. A nonempty
prerequisite is presented as unavailable to verify rather than asserted unmet.

The focused Chromium test passed (1 test, 10.9s) against Go and isolated
PostgreSQL: the player denied an unenrolled learner, the learner enrolled through
the web UI, Go rejected a direct quiz-completion request, and a text lesson's
completion and 100% required-lesson progress persisted after reload. It also
checked that the progress screen did not claim certificate eligibility. Course,
offering and tenant membership were provisioned through API setup. Go learning
tests, live typecheck, targeted ESLint, 20 learner/i18n tests, and backend,
integration and architecture guards passed. Earlier assertions were corrected
to use the native progress element's value and an exact text locator.

**Remaining limitations:** the Go prerequisite string is not a verified
prerequisite graph. Direct enrollment now fails closed for nonempty pinned
prerequisites, as described below. Offering version pinning has since been added
as described below. Verified media/assessment completion,
invitation-only enrollment, course-level completion rules and certificate
eligibility remain incomplete. This test verifies only an open, free, text-only
lesson workflow.

## Offering version pinning — 2026-12-08

New offerings capture the current published course version in a tenant- and
course-scoped foreign key. Player, learner catalogue, lesson progress and
learner tutor grounding use that version rather than later draft or published
edits. The database rejects changes to a populated pin. The tutor fails closed
when an enrolled learner has active offerings for different versions because
its current course-only request cannot identify the intended offering.

The migration was applied to the isolated PostgreSQL test database; all 20
pre-existing offering rows remained unpinned, and a direct attempt to clear a
new pin was rejected. Corporate PostgreSQL RLS integration tests passed with versioned fixtures.
Correction: the learning RLS test was initially reported as passing, but used a
fixed unavailable socket and skipped. It was subsequently configured and run
against PostgreSQL, its duplicate version fixture was fixed, and it passed. Go learning tests passed. A focused live Chromium
run passed (1 test, 15.2s): an enrolled learner opened the original lesson after
the owner replaced and republished the course draft, and saved its completion
and progress across reload. It did not verify the tutor, a second offering, or
all consumer modules. No production migration was performed.

**Reconciliation required:** existing offerings have no historical version
reference. The migration intentionally leaves them NULL rather than guessing;
learner catalogue/player/progress and tutor reads fail with a conflict where an
unpinned offering is encountered. In particular, an unpinned discovery offering
can prevent that tenant's learner catalogue from loading. A trusted mapping and
an operational reconciliation procedure are needed before rollout. Cross-module
assessment/version binding and the tutor's offering-selection contract still
need verification; these changes do not establish complete BR-L01 compliance.

## Prerequisite enrollment guard — 2026-12-08

The direct enrollment action now reads the offering's pinned published version
and returns 503 if its prerequisite text is nonempty. This applies to learner
and administrator requests; an unpinned legacy offering also fails closed. The
OpenAPI enrollment response lists 503. This is a temporary availability guard,
not an implementation of the required acyclic prerequisite graph or verified
eligibility. Verified payment grants are a separate path and have not been
checked or changed by this guard; payment reservation and reconciliation remain
open. Existing access and waiting-list behavior were not tested here.

A focused live Chromium/API test passed (1 test, 7.5s): after a course with a
prerequisite was published and scheduled, the author republished a version with
no prerequisite. The learner catalogue retained the pinned warning, direct
learner and owner enrollment requests both returned 503, and the roster remained
empty. The open, prerequisite-free enrollment/player test also passed (1 test,
14.2s). Learning Go tests and backend, integration and architecture guards
passed. The learning PostgreSQL RLS test now reads LMS_TEST_DATABASE_URL, fails
if a configured database is unavailable, and ran without skipping (1 test).

## Enrollment identity and connection use — 2026-12-08

Enrollment identity lookup now runs before the offering transaction, so the
identity adapter does not request a second pooled connection while holding the
offering lock. Self-service uses the authenticated actor ID. Directory errors
other than a genuine missing member propagate instead of silently creating an
unlinked enrollment, and an existing link cannot be reassigned to another user.
A missing directory result no longer erases an existing link.

Against the isolated Go API configured with `LMS_DB_MAX_CONNS=1`, two live
Chromium/API tests passed (23.9s total): concurrent roster enrollment/waitlist
and learner enrollment, republish, player and progress. Go learning tests also
passed, including targeted checks for directory failure, conflicting identity,
self ownership and lookup outside the transaction. This verifies the exercised
paths; it does not establish invitation delivery or complete identity lifecycle
semantics.

**Paid-access review:** checkout has no offering seat reservation or prerequisite
validation. Its payment webhook invokes the learning grant in a separate
transaction while the commerce transaction is open. A learning grant can commit
before a later commerce failure rolls back the payment record, and a
single-connection pool can stall. The payment provider remains a simulator in
non-production and unavailable in production. Do not treat the simulated flow as
production readiness; correct this with a shared atomic or durable fulfillment
and reconciliation design before enabling paid checkout. No payment-flow change
was made in this pass.

## In-app notifications and announcement preference — 2026-12-08

Learners can mark an unread notification read through the existing Go action;
the UI changes the row only after the server confirms it and preserves errors.
Announcement fan-out now checks each recipient's stored announcement in-app
preference, defaults to on when no choice exists, and reports the number of
in-app recipients after opt-outs. The provisional OpenAPI description reflects
that count. Preference updates remain scoped to the signed-in member.

The live Chromium/API test passed (1 test, 12.5s) against Go and isolated
PostgreSQL: two learners received an announcement; another learner could not
mark the first learner's notification read; the first learner marked it read
and saw the state persist after reload; that learner turned off in-app
announcements and did not receive the next one, while the second learner did.
The API denied disabling the security category. The first browser run exposed
an ambiguous test locator, corrected before the passing run. The engagement
PostgreSQL RLS test was configured to use the explicit test database and ran
without skipping (1 test); it verifies tenant isolation with the application
role. Live typecheck, targeted ESLint, eight learner tests, Go engagement tests,
and backend, integration and architecture guards passed.

**Limits:** This verifies immediate in-app announcements only. Email delivery
and scheduled delivery have no provider/worker, quiet hours are provisional
server defaults, and preference handling for other notification producers has
not been audited. The browser test used a database owner connection, so the
separate RLS test is the evidence for tenant enforcement at the database layer.

## Assessment start and unreleased score redaction — 2026-12-08

The live learner screen now explicitly starts an attempt before showing the
paper or permitting submission. Submission requires an in-progress attempt and
no longer silently starts and submits an empty one. The screen restores values
already saved by the API, warns that browser changes are not autosaved, links
to the result after submission, and blocks submission of papers containing
multiple-selection questions because the current API accepts only one string per
question. Demo mode retains its separate behavior.

The learner attempt and result APIs previously exposed objective, manual and
total scores, per-answer awards and feedback before release. Those fields are
now null or omitted/empty in unreleased learner views, including unreleased
history; evaluator views and released results retain them. The provisional
OpenAPI contract records nullable scores. This is a contract change requiring
client compatibility review; the current handwritten live client was updated.

One focused live Chromium/API test passed (10.7s) against Go and isolated
PostgreSQL: an unenrolled learner was denied an attempt, then enrolled, started
the assessment in the UI, answered a single-choice question, submitted it and
opened the pending result. It checked that submitted and pending result/history
responses did not reveal the score or award. The first run expected `withheld`
where the API correctly returned `pending`; the assertion was corrected. Go
assessment tests include a direct redaction/released-data check. Live typecheck,
targeted ESLint, eight learner tests, and backend, integration and architecture
guards passed.

**Limits:** This is a single-choice, manual-release slice, not complete
assessment integration. Assessment-to-offering-version binding, concurrent
attempt creation, reliable browser autosave, multi-select answers, expiration,
release and grading browser workflows remain unverified or incomplete.
Assessment attempt code still makes cross-module calls inside database
transactions; it can stall with a one-connection pool and needs refactoring.
The test used a database owner connection and does not establish assessment RLS.

## Assessment answer saving and connection use — 2026-12-08

The learner attempt screen now offers an explicit Save answers action backed by
the Go attempt PUT. Saved single-value answers and review flags are restored on
reload; the screen continues to warn about unsaved changes and does not claim
autosave. Submitted, graded, released and withheld attempts no longer appear as
not started, and controls are disabled for completed attempts. The provisional
contract now lists released and withheld attempt states.

Attempt start reads the assessment, verifies enrollment after releasing that
transaction, then rechecks the published assessment in its write transaction.
Attempt, save, submit and result reads resolve course titles after their own
transactions. The deadline display now uses the injected service clock. This
removes nested cross-module calls in the exercised learner attempt paths, not
all assessment paths.

The extended Chromium/API test passed (1 test, 22.8s) with the Go API restricted
to one PostgreSQL connection. It saved an answer and flag, restored both after
reload, submitted, checked that scores were hidden, released the grade through
the Go API, and saw the released score in the browser and API. It then verified
a released attempt did not offer a new start action. An initial release check
used an ambiguous text locator; the exact locator passed. Go assessment tests,
live typecheck, targeted ESLint, eight learner tests, and architecture,
integration and backend guards passed. Test setup and grade release used API
calls, not a completed grading UI workflow.

**Remaining:** This is explicit save, not automatic saving. Multiple-selection
answers remain blocked. The enrollment check and attempt write are separate
transactions, so revocation can race attempt creation; concurrent start,
save and submit operations are not serialized, and offering-version binding
remains unresolved. Other evaluation and assignment paths may still nest
transactions. Assessment RLS and negative cross-tenant attempt access were not
verified by this browser test.

## Assessment attempt concurrency — 2026-12-08

Attempt creation and resumption now lock the assessment before checking the
learner's latest attempt. Save, submit and read paths that may expire a sitting
lock the attempt before checking its state or changing answers. An expiry
transition is committed before save/submit returns a conflict; a failed expiry
write is returned rather than ignored. A start with no attempts left likewise
commits an observed expiry before reporting the conflict. The assessment lock
serializes starts for the whole assessment, so load behavior needs assessment.

The extended live Chromium/API test passed (1 test, 14.1s) with ten API database
connections: four concurrent starts for one learner returned one attempt ID;
a simultaneous save and submit did not revert the graded attempt, and a later
save was rejected. A second learner could neither read nor save that attempt.
The browser also completed save, reload, submit and released-result checks. The
assessment PostgreSQL RLS test was configured to use the explicit test database
and passed without skipping under the application role. Go assessment tests
passed, including a service-level test that verifies expiry is committed before
conflict and update errors propagate. Typecheck, targeted ESLint, and backend,
integration and architecture guards passed.

**Remaining:** The enrollment check still precedes the attempt transaction, so
revocation can race creation; offer-version binding is unresolved. The expiry
test uses a service transaction double rather than a PostgreSQL/browser
expiry workflow. Parallel starts across learners serialize on one assessment,
and concurrent grading/publication, full multi-tab conflict UX, autosave and
multiple-selection answers remain unverified or incomplete.

## Assessment multiple-selection answers — 2026-12-08

The provisional attempt request accepts either the existing single `value` or
an array of `values`; providing both or neither is rejected. The Go service
validates selected IDs against the immutable question snapshot, rejects
duplicates and multiple values for single-answer questions, and uses the
existing exact-set scoring rule. An empty array clears an answer. The learner
screen now selects, saves, restores and submits multiple options, and its review
counts reflect the current edits. The explicit-save warning remains; this does
not add autosave. The OpenAPI change is additive for existing value-based
callers but remains provisional and requires generated-client compatibility
review.

The focused live Chromium/API test passed (1 test, 15.2s) against Go and isolated
PostgreSQL. It answered a single-choice and a multiple-selection question,
saved and reloaded both selections, removed one selection and verified it stayed
removed, then submitted the full correct set. Scores remained hidden before
manual release and the browser displayed 10/10 after release. Direct API checks
rejected unknown, duplicate and ambiguous values and accepted an empty array;
parallel attempt checks continued to use the legacy single-value form. Go tests
also exercised exact-set scoring, partial-credit behavior (zero for an
incomplete set), single-answer cardinality and clearing. Live typecheck,
targeted ESLint, eight learner tests, OpenAPI YAML parsing and backend,
integration and architecture guards passed.

**Remaining:** This validates a multiple-selection and single-choice slice.
Essay/manual grading, automatic saving, grade-release UI, offering-version
binding, eligibility races and broader tenant/role coverage are still open.
The browser test uses the database owner connection; it is not production RLS
verification.

## Assessment enrollment recheck — 2026-12-08

The learning service now exposes an explicit transaction-scoped enrollment
check to the assessment application port. It locks the offering row shared by
normal enrollment transitions, verifies the learner's own active enrollment,
course, offering state and pinned version, and performs no nested transaction.
Attempt creation rechecks the selected offering under that lock; resumption,
in-progress reads, saves, submissions and active result reads recheck the
attempt's original offering. Missing historical offering/version references fail
closed. Paid grant and refund access changes now also acquire the offering lock,
but the separate payment transaction and capacity problems remain unresolved.
Completed historical result access is unchanged. Result history is limited to
the requested assessment rather than including all of the learner's assessments.

The extended Chromium/API test passed with the API's normal pool (1 test,
20.9s) and with one database connection (1 test, 19.2s). It raced revocation
against a save and separately against start, then checked that active attempt
reads, result reads, saves and submissions were denied after revocation. A
separate browser session displayed the access error and no paper. The original
single- and multiple-selection, concurrent start, scoring and release checks also
passed. Go learning and assessment tests, API compilation, targeted ESLint,
backend, integration and architecture guards passed. The first run found that
the test assumed a stable paper ordering; it was corrected to identify the
question by ID.

**Remaining:** Assessment definitions are still associated with a course, not
an immutable offering version; this check verifies that the offering has a pin
but cannot establish that the assessment belongs to that version. Concurrent
refund/payment integration, multiple active offerings and production-role
end-to-end behavior need further tests. A paper's initial draw order can differ
from its persisted `created_at, id` ordering after reload; preserving a stable
question order requires a snapshot-order migration. Prior history entries in
this record describe the state at their execution time.

## Stable assessment paper order — 2026-12-08

Migration 000021 stores an immutable, nonnegative position per attempt answer,
with a tenant/attempt/position uniqueness constraint. New papers persist their
actual draw order and reads use that order. For existing rows, the migration
assigns positions in the old database read order (`created_at, id`); the
original first-response draw order was never recorded and cannot be recovered.
The API and migration must be rolled out together: the old API does not provide
the now-required position, and the new API requires the column. No production
migration or deployment was performed. A release must review migration locking,
backup/restore and coordinated rollback before applying it to real data.

On the isolated test database, 44 pre-existing answer rows across 28 attempts
were migrated. A before/after comparison confirmed each previous database read
order was preserved; direct SQL checks rejected a missing position and a position
change. The assessment RLS integration test passed with its fixture updated.
A live Chromium/API test passed (1 test, 23.1s): nonrandom paper order matched
pool order, concurrent resumes returned the same order, and both fixed and
randomized papers kept their order across browser reload and API reads. It also
exercised the prior enrollment, save, scoring and release checks. Go assessment
tests, targeted ESLint, and backend, integration and architecture guards passed.
The browser uses a database owner connection; the separate RLS test uses the
application role.

**Remaining:** This does not recover historical first-draw order, prove a
representative production migration/restore, or complete offering-version
binding and the remaining assessment workflows.

## Unstarted assessment access — 2026-12-08

The unstarted learner attempt view now requires a published assessment and an
active enrollment in an offering of its course. The enrollment is rechecked
under the offering lock in a separate, tenant-scoped transaction; no nested
pool connection is held. Unpublished assessments return 404 on learner attempt,
result and start routes. An eligible learner with no attempt gets a 404 result
instead of a fabricated zero-ID pending attempt. Existing completed historical
results remain accessible under their existing ownership checks. The provisional
OpenAPI operation descriptions and error responses were updated.

The focused live Chromium/API test passed (1 test, 32.8s) with a one-connection
Go pool: before enrollment, direct attempt/result/start requests returned 403
and the browser displayed the access error without the assessment title; after
enrollment, the unstarted attempt loaded while its nonexistent result returned
404. The enrolled learner could not read or start an unpublished assessment.
The same run completed the existing attempt, save, multi-answer, revocation,
scoring, release and fixed/random paper-order checks. Go assessment and learning
tests, targeted ESLint, OpenAPI YAML parsing, and backend, integration and
architecture guards passed.

**Navigation gap:** the published course snapshot contains quiz placeholders but
no assessment or lesson reference; assessment definitions contain a course ID
but no course-version or offering association. The staff assessment listing is
not a learner listing. Therefore a link from a particular lesson/offering to an
assessment would infer a relationship the server has not recorded and could
violate offering version pinning. An explicit version-scoped association and
learner-authorized discovery contract are needed before this navigation can be
completed; no guessed link was added. Multiple active offerings still require an
explicit selection contract. This test used a database owner connection, not a
production-role browser session.

## Remaining work

Reconcile the two web checkouts without overwriting unrelated frontend changes;
use the reviewed/generated API client rather than the existing handwritten DTOs;
validate each adapter against the actual Go service, including negative identity,
authorization and cross-tenant tests; complete unsupported workflows and record
per-feature browser evidence. Provider-backed functionality and unimplemented
endpoints remain unresolved. The coverage report alone is not verification.
