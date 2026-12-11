# BE00 migration inventory

Snapshot: 2026-12-08. Scope: repository `db/migrations/*.sql`, existing evidence, and read-only inspection of locally reachable PostgreSQL. This is an inventory, not migration approval, a deployment plan, or proof of a production state. No SQL, runner, or database was changed.

## Files and SHA-256

Computed over current working-tree bytes with `shasum -a 256 db/migrations/*.sql`. These hashes are not evidence of bytes previously applied to any database.

| File | SHA-256 |
|---|---|
| `000001_foundation.sql` | `b3aaa34cd5348e46dd4e97f88c4f27dd6544c7953f1fd5e81ce59ac2788ffa0c` |
| `000002_identity_tenancy_org.sql` | `dfec90ced335f311e9e35dba683208afe6a233e9e3be1813a0ba19235bcdd4e3` |
| `000003_tenant_rls_permissive.sql` | `86b991ab6c9424b15c334f66f2995c392567cb570d07f2b63ad82bdee6031d2f` |
| `000004_auth_runtime_rls.sql` | `de2282f9e329c141ad86273f993f7c9ffef73a34beafe897bbc35a4cd5df6246` |
| `000005_branches_platform_write.sql` | `32931af225f48bf3c010c1b8edeb96c7f07888da054568f776a90a2e45bbb381` |
| `000006_platform_entitlements.sql` | `c149812bd4a8b07ea2d8675ecb3e3a2be4a1c8b4d6b92994599a8f8f2fe933b8` |
| `000007_media.sql` | `fc19dc61f32b21112d6a05a40e005e12e44d50a62023960c2feb821b2a8fdaa9` |
| `000008_learning.sql` | `fd561facdc967c01e0f5c59181200aaad9f26f195aadcbe4aaf54205b12ddd21` |
| `000009_users_tenant_member_read.sql` | `5846bf52ec1fede4e1b219317482480f502fc44af8854c6af085f8b9e4b116fe` |
| `000010_assessment.sql` | `a1014e17e0661ee7048099d9ce582da22c93c4be4fd6c0c40d3c0a11283962e5` |
| `000011_engagement.sql` | `84a1702c2b6b61fd99183cb027982f99cbd1e09cde6db610c8da829284c4b9b6` |
| `000012_commerce.sql` | `e12d9878f1415507dd8d4d15ad6cc11a824a11de69405c6f617efdace27fa973` |
| `000013_live.sql` | `199ef0d18c9cda4fa622caaac83a2c54d832832e67eb45cb4b09ed500195b456` |
| `000014_ai.sql` | `df0c88b759a18828fa01b6edf7a3c959a67e7a2fdd9aa3bc57d13ad91e69eeb7` |
| `000015_school_highered.sql` | `a1aad586cf59bddbd6f2467d4a340e66a37d912ea0f04085e6325fcbca878d31` |
| `000016_corporate_community.sql` | `a0dfb33a8daa32d225ca336761fe2cbd8781fa07ddb432fba51c780a88ae092a` |
| `000017_privacy.sql` | `36068f3eae21f3b4aba0bba4b79b55f3f44a291f8793faf44aebad69ed625da0` |
| `000018_integration.sql` | `b2f3a80e3a19ea503eda78982099844dd01e17c8d0f3449eee5e1799622c5a8b` |
| `000019_perf_read_indexes.sql` | `ffeba7d111f6e37907b039d6dfdb47feac97da75d6beff6de46a50da7d53b4f2` |
| `000020_account_selfservice.sql` | `2c0287b7eb6c44efa98212c11519eeaf2966adb2f3ab0ac9d52ec7a839e76058` |
| `000020_offering_version_pin.sql` | `758a12ca4d8af65a5c6b6f41d56ff1bf06b0cd3e2f4bd851d77ae32221bbf54f` |
| `000021_assisted_onboarding.sql` | `8d6815fabb03482590828007c5b0dfc6dd6eeac065e5c244c43d64160a32e065` |
| `000021_attempt_answer_order.sql` | `2cc5204b3ff11ea99527d02c13bb0df04fa55392e4755b0cb7112d370e751f92` |
| `000022_privacy_platform_support.sql` | `0f01e7cbd5d2e8634fb79e38b9f2b18af0292129d8be11a752341ba8cdbfd133` |
| `000023_platform_console_white_label.sql` | `3b5d96f6b055c4ec3c0196f500b5e725be061f9bc571af5f7fbe280ef0b82a1d` |
| `000024_tenant_white_label.sql` | `a1bccfbdc559c384b504710ff5a139508964a5166c9a255135c599205b7cf651` |

There are 26 files, numeric versions 1 through 24 with no numeric gaps, and duplicate versions **20 and 21**. Full filenames distinguish them; version-only identity does not. Lexicographic filename order is account before offering and assisted onboarding before attempt order, but that is not an approved reconciliation strategy.

## Runner and dependency observations

- `internal/shared/migrate/migrate.go` sorts solely by integer `Version`; its `schema_migrations.version` is the primary key and `Applied` reads only versions. If two same-version migrations are both pending, the second bookkeeping insert conflicts; if that version is already recorded, both are skipped. The in-memory applied map is not updated during the loop. There is no duplicate validation. Equal-version ordering is not specified. Actual caller transaction handling determines the final database outcome.
- The runner comment says checksum is recorded, but the struct and table have no checksum and inserts record only version, name and run ID. It cannot verify current bytes against previously applied bytes. `docs/backend/evidence/WP16/ops-runbook.md` says the API/worker do not call the runner; its PITR drill used `psql -f` and did not create bookkeeping. These are source/evidence observations, not proof about every environment.
- Direct prerequisites visible in SQL include: 000003/000004/000005/000009 depend on 000002 identity/tenant objects; 000006 and 000007 depend on identity/tenancy; 000008 depends on identity/tenancy; 000010 depends on 000008 courses/offerings; 000011 views reference assessment and learning objects; 000013 references learning offerings; 000016 has learning projections; 000019 indexes `assignments` from 000010. Other domain migrations also reference identity/tenancy, and 000014, 000021 assisted, 000022, 000023 and 000024 grant to the role created in 000004. This list describes direct observed prerequisites, not a complete dependency graph or a claim that unlisted migrations are independent.
- `000020_account_selfservice` uses users, invitations and tenants from 000002; `000020_offering_version_pin` alters course offerings and course versions from 000008. `000021_assisted_onboarding` uses users and the runtime role; `000021_attempt_answer_order` alters `attempt_answers` from 000010. `000022` alters support tables from 000017; 000023 and 000024 refer to tenants/users and the runtime role. Both 000020 files and both 000021 files remain distinct operations despite shared versions.
- Offering-pin migration leaves existing pins NULL, adds a scoped FK and triggers, and is not safe to blindly rerun because constraint and triggers are unconditionally created. Attempt-order migration backfills from `(created_at, id)`, requires a matching API rollout, and is not safe to blindly rerun (unconditional column, constraint, index, function and trigger). See their SQL and integration evidence. No migration was executed during this inventory.

## Known historical claims from existing evidence

- `docs/backend/evidence/WP01/README.md` records 000001 through 000005 in order on `dexotic_lms_dev` and `dexotic_lms_test`. Its defect section and `docs/backend/decisions/ADR-003-wp01-contract-runtime.md` explicitly state 000004 was extended after application; 000005 was subsequently applied to both to add a missing policy. Historical 000004 bytes and checksums are not recorded there.
- `docs/backend/evidence/WP02/README.md` through `WP11/README.md` record application of 000006 through 000016 to dev/test by the owning work packages; `WP04/README.md` also documents 000009. `docs/backend/evidence/WAVE2-MERGE.md` records 000017 and 000018 on both dev/test. These are historical reports, not a fresh verification of exact bytes or all current objects.
- `docs/backend/evidence/WP14/README.md` reports 000001 through 000018 on scratch `dexotic_lms_wp14`; `WP15/README.md` reports 000001 through 000018 on scratch `dexotic_lms_wp15`. `docs/backend/evidence/INTEGRATION/real-service-2026-12-07.md` reports an isolated PostgreSQL 17 container with 000001 through 000019 applied in order. Separately it reports offering-pin application to an isolated test database and, later, attempt-order migration of existing rows there. It explicitly says no production migration was performed for these changes. The precise identity and continuity of those isolated instances, and the applied SQL hashes, are not established by these statements.
- `docs/backend/evidence/WP16/production-readiness-follow-up.md` states its local restore drill applied migrations via `psql -f`, did not create `schema_migrations`, and fingerprinted only six tables. It is not a full migration-history verification.

## Local PostgreSQL inspection

Inspected only the local `/tmp` Unix socket on port 5432, explicitly selecting a locally observed role, with `psql -X -w`, a clean environment, `PGOPTIONS='-c default_transaction_read_only=on'`, and SELECT-only catalog queries. The server reports PostgreSQL 18.6 and each inspected database reported `transaction_read_only=on`. A failed attempt using a different local role was authentication-only. No remote hosts were contacted. There may be other local instances not detected; no environment connection strings or credentials were inspected or disclosed. An unrelated local database was not inspected.

Markers below mean catalog object present, not proof that the entire migration ran successfully or that current SQL bytes match applied bytes. `none` means none of the eight later markers checked are present, not that no migrations exist. The seven markers are: 019 `assignments_tenant_due_idx`, 020 account `user_preferences`, 020 offering `course_offerings.course_version_id`, 021 onboarding `onboarding_cases`, 021 answer `attempt_answers.position`, 022 `support_tickets.severity`, 023 `white_label_builds`, and 024 `tenant_white_label_requests` (eight markers total).

| Local database | Later markers present | `public.schema_migrations` |
|---|---|---|
| `dexotic_lms_dev` | none | absent |
| `dexotic_lms_test` | none | absent |
| `dexotic_lms_onboarding` | 019, 021 onboarding | absent |
| `dexotic_lms_platform` | 019, 022, 023 | absent |
| `dexotic_lms_tenant` | 019, 024 | absent |
| `dexotic_lms_wp07`, `wp08`, `wp09`, `wp10`, `wp11`, `wp14`, `wp15` (each with prefix `dexotic_lms_`) | none | absent in each |

`public.schema_migrations` absence does not rule out a differently named or non-public ledger. None of the eight selected markers was present for 020 account, 020 offering, or 021 answer in any inspected database. No row contents, checksums, exact per-migration completion, earlier schema equivalence, remote/staging/production history, or historical database identity were established by these catalog checks.

## Follow-up read-only local inspection (2026-12-08)

A second independent read-only inspection of the same 12 explicitly named local databases on the known `/tmp` PostgreSQL socket confirmed PostgreSQL 18.6, `transaction_read_only=on`, and absence of `public.schema_migrations` in each. Selected markers matched the table above: dev/test and wp07–wp11/wp14/wp15 had none; onboarding had 019 + 021 onboarding; platform had 019 + 022 + 023; tenant had 019 + 024. The selected 020 account, 020 offering and 021 answer-order markers were absent in all 12. The inspection used `psql -X -w`, locally observed role `macbookm2`, a clean environment and SELECT-only catalog queries; no connection secret was inspected. No file or database was changed by the inspection. This confirms only these catalog observations on these named local databases; it does not prove complete object state, migration identity/bytes, partial execution, other ledgers, or any remote environment. Do not infer history or authorize migration replay/adoption from marker presence/absence.

## Unknowns and handoff

Applied file bytes and dates, exact full histories, whether databases were recreated, other ledgers or partial applications, and remote environment state remain unknown. Evidence for the isolated container does not establish that it is any currently inspected local database. Renumbering, baselining, checksum adoption, repair, replay or any database change requires an owner-reviewed reconciliation against each actual environment; do not infer safety from filename order or marker absence. The documented 000004 drift is already known, and no new gate approval is implied.
