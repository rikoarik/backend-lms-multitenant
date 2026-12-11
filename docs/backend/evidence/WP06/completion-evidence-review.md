# WP06 completion evidence review

**Status: blocked for release.** This is a source review, not a change to eligibility or reporting.

[BR-L01, BR-L06 and BR-L10](../../../../PRD.md) require completion rules tied to the offering's pinned version, with all required lessons complete, required assessments passed, required assignments approved, and attendance satisfied when configured. Certificates may be issued only after eligibility is established.

| Evidence | What the current code can establish | What is missing |
|---|---|---|
| Required lessons | Published `VersionContent` freezes lesson IDs and `required` flags. The learning progress service validates against the pinned version and stores progress by enrollment and lesson. | The WP06 view in `000011_engagement.sql` counts mutable `course_lessons` instead. A pinned lesson projection would correct the lesson count, not the overall completion decision. |
| Required assessments | Attempt records can identify an offering and store scores. | The frozen `completionRule` is free text, not a list of required assessments and accepted results. Publication markers are not bound to an attempt and grade revision. |
| Required assignments | Submissions record a learner, assignment, submission state and grade. | Records do not establish an approved submission for the pinned offering/version. Neither `submitted` nor a non-null score is proof of approval. |
| Required attendance | Live events record a participant's activity in a session; a session can reference an offering. | There is no frozen requirement identifying which sessions and attendance threshold count for this offering. A join or heartbeat is not proof the requirement was met. |

Both `CertificateCandidate.Eligible()` and `report_completion_projection.completed` currently treat 100% of a nonempty required-lesson set as completion. Neither should be used as evidence of BR-L06 compliance. An audited override, completion timestamp, and certificate re-evaluation also need a defined source of truth. Do not infer completion from free text, treat missing evidence as optional, or change historical migrations to backfill a result.

The next implementation needs an approved, machine-readable rule bound to the pinned offering version, tenant- and enrollment-qualified evidence from the owning modules, and explicit handling for missing rules/evidence and legacy offerings. Use the same authoritative completion decision for new issuance and reporting. Verify separately that concurrent issue requests cannot create duplicate credentials or report false success. Database tests should prove that later draft/version edits cannot change pinned requirements, that missing or unapproved evidence cannot qualify a learner, and that other offerings, branches and tenants cannot supply qualifying evidence. No database or browser test was run for this review.
