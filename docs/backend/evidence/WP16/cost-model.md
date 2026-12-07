# WP16 variable cost-per-tenant model (structure, not pricing)

No final pricing is set here (pricing needs owner approval per testing-guide
§9: A02/A05/A10). This model defines the metered quantities the platform
already records, the formula that turns them into per-tenant variable cost,
and what is still unpriced. All counts below are real dev-DB observations
(2026-12-07), not projections.

## 1. Metered quantities (already in schema)

| Cost driver | Source table.column | Dev observation |
|---|---|---|
| AI tokens | `ai_usage_events.input_tokens + output_tokens`, grouped by `tenant_id`, `feature` (`tutor`/`course_draft`/`question_draft`), `model`, `status` | 12 rows, 556 tokens, all `stub-model`/`succeeded` |
| AI policy surface | `ai_policies` + `retention_policies` (`ai_chat`, `recording`, `export_artifact`, `audit`) | retention-bounded storage |
| Media bytes | `media_assets.size_bytes`, `media_variants`, `media_uploads` | 9 assets |
| Media delivery | `media_playback_tokens` (scoped, expiring) | token-issue counts proxy egress sessions |
| Live participation | `live_attendance_events` (join/heartbeat deduped), `live_consents` | 34 events |
| Live recording | recording artifacts via media pipeline (worker-finalized) | needs worker running |
| Commerce volume | `settlements`, `webhook_deliveries`, orders/refunds | 16 settlements, 3 deliveries |
| Automation runs | `automation_runs`, `csv_jobs` + `csv_job_rows` | 4 CSV jobs |
| Notification fan-out | `notifications`, `announcement_recipients` | 5 notifications |
| Audit volume | `platform_audit` | 295 rows |

## 2. Formula (per tenant, per billing period)

```text
variable_cost(tenant) =
    SUM(ai_tokens(tenant, feature, model)  × price_per_1k_tokens(model))
  + SUM(media_bytes_stored(tenant)          × price_per_GB_month)
  + SUM(media_egress_sessions(tenant)       × price_per_session_or_GB)
  + SUM(live_participant_minutes(tenant)   × price_per_minute)
  + SUM(recording_minutes_stored(tenant)    × price_per_GB_month)
  + SUM(settled_volume(tenant)              × gateway_fee_rate)
  + fixed_share(platform infra amortized over paying tenants)
```

Plan limits already guard the unbounded drivers: `plan_version_limits`
(`storage_gb`, `ai_messages`, …) resolve through the entitlement catalog,
and over-limit behavior is a policy decision (block vs overage), not
implemented pricing.

## 3. Worked dev example (illustrative quantities, NO prices)

Tenant from the WP16 run holds: 1 course, 2 offerings, ~6 AI stub calls
(0 real tokens billed), 0 media bytes, 1 live session × 2 participants ×
heartbeats deduped, 1 settled order of 250000 minor. Plugging real vendor
prices into §2 gives that tenant's variable cost; the harness records the
quantities, the owner sets the prices.

## 4. Unpriced / open (needs G1/G4 decisions)

- Real AI vendor price per model (only `stub-model` exists; EXT-03).
- Media storage/egress vendor rates; recording retention default.
- Gateway fee schedule, settlement/refund cost allocation (EXT-02).
- Fixed-share amortization policy and trial-cost accounting.
- Overage vs hard-block policy per limit key.

Bottom line for G3: the metering hooks exist and replay/idempotency keeps
the ledger exact (NFR-07); the money math needs vendor contracts + owner
pricing, explicitly not invented in WP16.
