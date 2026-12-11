# WP05 attempt-target checkpoint

The web save and submit actions now use the workspace slug and attempt ID from the attempt that supplied the displayed questions. They no longer look up the latest attempt before writing. A stale tab therefore targets its original attempt; Go still checks ownership, enrollment, state and deadline on its existing attempt-ID routes. The client does not retry against a newer attempt on conflict.

The adapter requires the same attempt and assessment in its receipt before reporting success: an in-progress attempt with an autosave timestamp for a save, or a submitted/graded attempt with a submission timestamp for a final submit. No wire contract, migration, grading policy, screen layout or demo fixture changed.

The uncached Go assessment package race suite passed without a database. All 12 focused web regressions passed with mocked HTTP, exercising exact request routing, rejected closed attempts, missing IDs and malformed or mismatched receipts. The existing database and browser suites were not rerun. This slice does not prevent stale writes within the **same** attempt; durable answer revisions, conflict/reconnect behavior and EXAM-02 concurrency verification remain open. No WP05 or gate approval is claimed.
