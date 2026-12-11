# WP06 certificate mutation receipts

Go returns the enrollment or certificate row it acted on and the ID of the certificate written, after the transaction succeeds. The existing certificate form sends the workspace slug from the displayed register. The live adapter reports success only if Go confirms the same workspace, target row and requested operation with a valid certificate ID. For revocation that ID must also match the input. No layout, demo behavior, authorization policy or migration changed.

The provisional `CertificateChangeData` schema now includes `rowId` and `certificateId`. The response additions are safe for older clients that ignore extra fields; the updated web client requires them and will not confirm writes against an older API.

`TestCertificateChangeReceiptIdentifiesStoredCredential` exercises the real Go route and service with a fake accessor, transaction and repository. It verifies issuance returns the stored credential ID, not the enrollment ID, and revocation returns the same ID and preserves the reason. The engagement race suite passed. All nine certificate adapter cases passed with mocked HTTP, including malformed and mismatched receipts and an authoritative conflict. `bash -n` passed for the updated E2E script; the script was not run against PostgreSQL.

The [final web verification](export-queue-checkpoint.md) includes these receipt changes.

Open: the provisional eligibility view counts mutable course lesson rows, not the pinned offering version. The [completion evidence review](completion-evidence-review.md) explains why pinned lessons alone cannot establish eligibility under BR-L06. Verify full eligibility and issuance concurrency before relying on certificate issuance. PDF production, report export processing, and delivery remain separate. No migration, deployment or WP06/gate approval is claimed.
