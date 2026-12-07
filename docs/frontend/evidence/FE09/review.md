# FE09 independent review — course commerce (CO-01..CO-06)

Verdict: **FIX_REQUIRED** · Reviewer scope: read-only inspection of code, contracts, mocks, tests,
routes and evidence, plus the focused commands listed below. Date: 2026-12-04.

## Commands re-run (no full e2e, no builds)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| `npm run guard:tokens` | pass — no raw visual values outside canonical token sources |
| `npm run guard:architecture` | pass — no BFF / fixture leakage / cross-feature imports |
| `npm run guard:routes` | pass — 96 families, thin routes |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` | pass — 104 tests / 11 files |
| `npm test -- features/commerce/commerce.test.tsx` | pass — 10/10 |
| `npx playwright test e2e/commerce.spec.ts --project=desktop` | pass — 4/4 (15.7 s) |

Evidence claims for build markers/artifact were checked against
`docs/frontend/evidence/FE00/build/` and are consistent (live check `EXIT:0`, demo build
`26 mock marker hits`, `BUILD_ID` hash `2481aea0…`). Note: the focused Playwright run regenerated the
four `desktop` screenshots in `docs/frontend/evidence/FE09/screenshots/`.

## Findings

### High

**H1 — The expired-quote state is unreachable, is never enforced, and its test cannot fail.**
`apps/web/mocks/commerce.ts:19-22` fixes "now" at `09:00` and the quote expiry at `09:15`, so
`apps/web/mocks/commerce.ts:207` (`!state.reQuoted && COMMERCE_NOW_MS >= QUOTE_EXPIRY_MS`) is always
`false`; `state.reQuoted` is initialised once (`commerce.ts:44`) and never written anywhere in the app
(grep: only reads). The adapter's second guard at `apps/web/mocks/adapter.ts:2051`
(`COMMERCE_NOW_MS >= Date.parse(checkout.quote.expiresAt)`) is also always false for both `quote_1`
(09:15) and `quote_2` (09:45). Consequently the UI branch `screens.tsx:179-180` never renders, the
`payment.state: "expired"` / `quote.state: "expired"` variants are dead, and an expired quote can still
be paid. The unit test at `apps/web/features/commerce/commerce.test.tsx:66-80` is a conditional that
falls through to `expect(checkout.payment.state).not.toBe("paid")` — a tautology that passes precisely
because the defect exists; its comment ("the fixed clock is past the seeded quote expiry") is factually
wrong. README `:23` and acceptance `FE09-acceptance.md:10` claim this behaviour.
Fix: make expiry observable (advance the demo clock or seed an expired quote, e.g. `expiresAt`
`2026-12-03T08:45…` selectable by `?quote=expired`), drive `reQuoted`/`requote` through a real
`ActionPort` method, and assert `status === "blocked"` unconditionally. Also add the re-quote action the
acceptance requires (`FE09-acceptance.md:32-34`) — no such action exists in `ports.ts:308-311`.

**H2 — "Restricted" is display-only; checkout does not require an entitlement, and the default cart is
the restricted listing.**
`apps/web/mocks/commerce.ts:159-199` only sets `entitlementRequired`, a label and a text
`actionDisabledReason`. `buildCheckout` (`commerce.ts:202-262`) has no visibility check, and
`submitCheckout` (`apps/web/mocks/adapter.ts:2040-2062`) checks role, cart membership, expiry and
duplicate only — there is no entitlement store anywhere (`grep entitlement` returns prose only).
Worse, the default checkout line is chosen by `listings.find(entry => entry.priceMinor > 0)`
(`commerce.ts:204`), which for Nusantara resolves to `lst_facilitation` — the invitation-only cohort —
so `/t/nusantara/commerce/checkout` sells a restricted listing with no entitlement and returns
`recorded`. Acceptance `:14` ("restricted listings require entitlement") is therefore unmet, and
criterion 5 ("visibility ≠ access") holds only as copy.
Fix: add an entitlement projection to `CommerceState` (or per-listing `entitled` flag), block in both
`buildCheckout` (disabled reason) and `submitCheckout` (`status: "blocked"`), and add a unit test that a
non-entitled learner is refused for `lst_facilitation`.

**H3 — Duplicate-checkout protection is keyed on a client-supplied `quoteId` and is trivially bypassed.**
`apps/web/mocks/adapter.ts:2054,2057` use `` `quote:${input.quoteId}` `` but never compare
`input.quoteId` with the server-built `checkout.quote.id` (`commerce.ts:222`). The port
(`types.ts:3039-3042`) lets any caller choose the id, so `{quoteId:"a"}` then `{quoteId:"b"}`
records two checkouts for the same listing. The test at `commerce.test.tsx:56-63` only replays the same
id, so it passes while the guard is defeatable. Criterion 3 requires duplicate checkout to be blocked.
Fix: derive the idempotency key from `checkout.quote.id` (plus `listingId`) inside the adapter, reject a
mismatched `input.quoteId`, and add a test with a different `quoteId`.

### Medium

**M1 — CO-02 delivers 1 of 4 required quote states and no reservation.**
`commerce.ts:222-239`: only `quote` is reachable; `reservation` is hard `null` (`:232`); payment state
is `not_started` or the dead `expired` branch; `QuoteState` "reserved"/"pending" (`types.ts:2943`) are
never produced. The UI has no reservation card and no re-quote control (`screens.tsx:170-195`).
Acceptance `:32-34` lists quote/reserved/pending/expired plus a re-quote action.

**M2 — A recorded checkout never becomes an order, and two "state" branches are fake.**
`submitCheckout` writes `paidOrders["quote:…"]`, while `orderSeeds` reads `paidOrders.ord_001`
(`commerce.ts:271`) and both arms of the ternary are the literal `"paid"`; `paidOrders.ord_001` is never
set. CO-03 therefore never shows the pending order CO-02 produced. `commerce.ts:468`
(`state.exported ? "pending" : "pending"`) is the same dead pattern, and `exportCommerceReport`
(`adapter.ts:2109-2122`) never records a job. Fix: model orders as created records
(`pendingOrders` keyed by order id) and replace the constant-ternaries with observable state.

**M3 — A refund adds no ledger row and leaves the reconciliation contradicted.**
`adapter.ts:2077` writes `state.refunds[orderId]`; `orderSeeds` (`commerce.ts:300-304`) overlays
`state:"refunded"` on the order *projection*, but `reconciliation` (`commerce.ts:429-433`) is a static
array: after refunding `ord_001`, the order reads "Refunded" while `rec_1` still reads "matched". There
is no append-only ledger entry, and refunding an unpaid `ord_002` is permitted. README `:24` claims a
ledger entry is recorded and the original row is intact; the only test
(`commerce.test.tsx:90-92`) asserts the response *message string*, not row behaviour.
Fix: append a reconciliation row from `state.refunds`, forbid refunds for `pending`/`expired`, and test
before/after rows plus the appended entry.

**M4 — Editing a listing price rewrites historical order totals and the report, leaving the ledger stale.**
`commerce.ts:274` computes the paid order's total from `state.listingPrices`, so
`saveListingPrice(lst_advanced, 800_000)` changes an order placed `2026-11-30` and the CO-06 gross
(`commerce.ts:456-464`), while reconciliation keeps the hardcoded `750_000`
(`commerce.ts:430-432`). Two numbers on the same screen then disagree. Criterion 2 ("server-authoritative
money") is about more than float-free arithmetic.
Fix: freeze the order total at placement time and derive reconciliation from the order/refund records
rather than literals.

**M5 — Module entitlement is not enforced for commerce.**
`apps/web/mocks/fixtures.ts:158` gives Nusantara no `Commerce` module, yet `/t/nusantara/commerce/*`
serves full payloads; `hasModule` is applied only in navigation (`lib/navigation.ts:34-35,173`). All FE09
Playwright evidence runs on exactly this tenant. Acceptance `:16` requires tenant/branch isolation and
the global rules require identity → membership → entitlement → action.
Fix: reject commerce screens in `data.get` when the active membership lacks the module (or move the
evidence tenant to one that has it), and add a negative test.

**M6 — CO-03 and CO-04 have no Playwright coverage and no screenshots, so one-h1/overflow is unverified
for 2 of 6 families.**
`e2e/commerce.spec.ts` covers CO-01/02/05/06 only; the screenshot directory contains only those four
families at six widths. `FE09-acceptance.md:19` requires no overflow at six widths for the delivered
screens, and criterion 8 asks for the same. Nothing else in the repo asserts CO-03/CO-04 layout.
Fix: add two tests using the same helpers (`assertSingleH1`, `assertNoPageOverflow`) and screenshots.

**M7 — State coverage claimed for CO-03/CO-04/CO-05/CO-06 is not present.**
Orders: no `fulfilled` and no `expired` (`commerce.ts:264-305`), although README `:12` lists all five.
Disputes: no `under_review` (`commerce.ts:425-428`). Listings: only `active` seeds, no `draft`/`ended`
(`commerce.ts:114-157`), and no discount editing despite "listing/price/discount manager". Reports: only
`pending`; `ready`/`empty`/`failed` unreachable and `emptyNote` is never rendered (`screens.tsx:445-496`).

**M8 — CO-01 has no purchase action and its detail pane is pinned to the first listing.**
`screens.tsx:48-49` calls `useScreenData("CO-01")` without passing `?id=`, so `buildStorefront`
(`commerce.ts:184`) always selects `listings[0]`; the list has no links/buttons, so no other detail is
reachable. Acceptance `:29` requires "a disabled purchase action with a reason" — the reason is rendered
as plain text (`screens.tsx:72`) and `canBuy` is otherwise unused. Criterion 5's "restricted listing"
is only a badge here.

**M9 — Commerce forms bypass the design-system field primitives, losing hint/required semantics.**
`screens.tsx:283-291` and `:385-391` use raw `<input>`/`<select>` inside `<Field>`, so the
`FieldContext` (`components/ui/forms.tsx:42-57`) never reaches them: the hint gets an id but no
`aria-describedby`, `aria-invalid` and `required` are not applied. The DS `Input`/`Select`
(`forms.tsx:60-100`) already exist. Labels do work (`htmlFor`), so this is hint/required/error
announcement, not unlabelled controls. No keyboard/focus assertion exists for commerce in e2e.

**M10 — CO-01/02/03 have no navigation entry; they are reachable only by typing the URL.**
`lib/navigation.ts:136-138` exposes listings/orders/reports to owner/admin/finance only; no learner or
storefront link exists anywhere (grep for `/commerce/checkout` and `/commerce/my-orders`). The e2e
navigates by absolute URL, which hides the gap. A delivered family that no role can reach from the shell
is not a usable screen.

**M11 — Several unit tests assert prose, not behaviour.**
`commerce.test.tsx:66-80` (expired, tautological — see H1), `:90-92` (refund "original unchanged"
asserts the message), `:95-101` (ledger separation only checks that a static array contains both keys),
`:103-111` (export asserts a message and a constant `"pending"`). There is no entitlement test, no
tenant/branch-isolation test, and no DOM/component test for CO-03 or CO-04.

### Low

- **L1 — Fixture spec diverges from the code it documents.** `plans/FE09-fixtures.md:39-43` says
  `ord_002` = Facilitation clinic / 450 000 / pending and `ord_003` = Data literacy / 0 / refunded;
  `commerce.ts:279-298` has `ord_002` = free listing / 0 and `ord_003` = 450 000. The same file calls the
  09:00 clock "older" than the 09:15 quote. Quote total is documented as 750 000 but the default cart is
  450 000 (`commerce.ts:204`).
- **L2 — Hardcoded discount copy**: `"10% early-bird until 2026-12-20"` (`commerce.ts:355`) is a literal,
  and the listing manager cannot edit a discount window.
- **L3 — Export has no job record**: `format` is validated then unused, `state.exported` is never set, and
  the type's `ready`/`empty` states are unreachable.
- **L4 — CO-05 metric cards render raw keys** (`pending`, `paid`, …) instead of human labels
  (`screens.tsx:369-376`).
- **L5 — Redundant CSS breakpoint**: `.metrics` collapses at both `1100px` and `640px`
  (`commerce.module.css:113-124`).
- **L6 — Docs inconsistency**: `docs/frontend/screen-matrix.md:100` and `traceability.md:120` still mark
  CO-01 `/s/:slug` as PLACEHOLDER while the dispatch relocates CO-01 to `/t/[slug]/commerce`. The
  dispatch route is implemented, so this is documentation drift, not a code defect.
- **L7 — Refund select includes already-refunded orders** (`screens.tsx:386-390`), producing a
  predictable "already refunded" error path instead of filtering.

## Criterion results

| # | Criterion | Result |
|---|---|---|
| 1 | CO-01..06 genuinely implemented with state variants | **Partial** — real screens, but CO-02 1/4 states, CO-03 3/5, CO-04 1/3, CO-06 1/4; M1/M2/M7 |
| 2 | Integer minor units, explicit currency, no float, no hardcoded prices in screens | **Pass** for money type/format/UI; **Partial** for historical-price integrity (M4) |
| 3 | Never `paid`, no card field, duplicate blocked, expired blocked | **Fail** — H1, H3 (never-paid and no-card pass) |
| 4 | Refund reason ≥8, ledger entry, no mutation; ledgers separate | **Partial** — reason and the `commerce`/`saas` labels pass; no ledger entry, reconciliation stale, unpaid refunds allowed (M3) |
| 5 | Visibility ≠ access; restricted requires entitlement | **Fail** — H2 |
| 6 | Export queued with reason, no fake file | **Pass** (L3/L4 are cosmetic) |
| 7 | Role gates learner/finance/admin, tenant isolation | **Partial** — role gates and tenant derivation pass; module entitlement and branch isolation absent (M5) |
| 8 | One h1, labels, keyboard/focus, states, six-width, token-only | **Partial** — h1, labels, loading/empty/error, token-only pass; hint/required semantics and CO-03/04 six-width unverified (M6, M9); no keyboard assertion |
| 9 | Test quality and README truthfulness | **Fail** — H1/M11 and the README claims at `:12`, `:23`, `:24` |

## Evidence README truthfulness

Accurate: command results, 104/11, 10/10, 4/4, 344/10, build markers, artifact hash, the CO-05 reload
defect note, and the per-family route table (it matches the dispatch).

Overstated or false:

- `README.md:6` "6/6 implemented" while four families deliver a single state of their specified set.
- `README.md:12` "pending/paid/fulfilled/refunded/expired" — `fulfilled` and `expired` do not exist.
- `README.md:23` "An expired quote blocks payment with a re-quote reason" — no expiry can fire and no
  re-quote exists (H1).
- `README.md:24` "records a ledger entry and leaves the original order row intact" — no entry is
  appended and the order projection is rewritten (M3).
- The unit-coverage sentence (README `:47-48`) repeats the expired/original-preserved claims that the
  tests do not establish.

## Blockers to PASS

1. H1 — observable, enforced quote expiry with a re-quote action and a test that can fail.
2. H2 — entitlement enforcement for restricted listings (including the default cart).
3. H3 — server-derived duplicate-checkout key, with a bypass test.
4. M3 — append-only refund ledger entry; prohibit refunds of unpaid orders.
5. README corrections for the false claims above, and evidence for CO-03/CO-04 (M6).

Not defects: thin routes, token-only CSS (`commerce.module.css` uses only `--space-*`, `--color-*`,
`--radius-*`, `--text-*`, `--border-width`), no card payloads, checkout never returning `paid`, and the
CO-05 refund-reason gating at both adapter and UI level.

---

# Focused re-check — post-fix verification

Date: 2026-12-04. Scope: read-only verification of the H1–H3 fixes against the current tree, plus a
re-run of the static gates and the FE09 unit suite. Full Playwright/builds were deliberately not repeated;
the focused e2e was not re-run because port 3100 is already held by a `next-server` (v16.5.0), and the
instruction was to run it only if the port is free.

## Commands re-run (sequential, actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| `npm run guard:tokens` | pass — no raw visual values outside canonical token sources |
| `npm run guard:architecture` | pass — no BFF / fixture leakage / cross-feature imports / DB code |
| `npm run guard:routes` | pass — 96 families, thin routes |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` | pass — **107 tests / 11 files** |
| `npm test -- features/commerce/commerce.test.tsx` | pass — **10/10** |
| `npx playwright test e2e/commerce.spec.ts --project=desktop` | **not run** — port 3100 occupied by an existing `next-server` (per instruction) |

The counts confirm the Commander’s `107 / 11` and `10/10`. They also show that `README.md:39` (104) and
`README.md:47` (artifact `2481aea0…`) are now stale: the on-disk artifact is `86232ed4…`.

## Per-finding status

### H1 — expired quote: **PASS (core defect resolved)**, one acceptance gap carried to M1

Verified in code:

- `apps/web/mocks/commerce.ts:19-23` — `QUOTE_EXPIRY` is `08:45`, `COMMERCE_NOW` is `09:00`, so
  `COMMERCE_NOW_MS >= QUOTE_EXPIRY_MS` is genuinely true.
- `commerce.ts:211-247` — `expired` now becomes `true`, so `quote.state`, `payment.state`, the disabled
  reason and the warning branch in `screens.tsx:179-180` are all reachable on first load.
- `apps/web/mocks/adapter.ts:2107-2120` + `apps/web/lib/api/ports.ts:309` + `runtime.live.ts:78` — a real
  `reQuoteCheckout` action exists, sets `state.reQuoted`, and the next `buildCheckout` returns `quote_2`
  with `REQUOTE_EXPIRY` (`09:45`).
- `adapter.ts:2094-2096` — an expired quote is refused independently of the client.
- `commerce.test.tsx:52-86` — the rewritten test is unconditional: expired → `blocked` → re-quote → fresh
  quote → `recorded` (and `not "paid"`) → duplicate `blocked`. It can fail if enforcement is removed;
  the earlier tautology is gone.

Residual (already tracked as M1, but it is an acceptance requirement, `FE09-acceptance.md:31-34`):
`CheckoutScreen` only renders a disabled “Submit checkout” button (`screens.tsx:188-193`) and never calls
`reQuoteCheckout`; `grep` finds the action only in the port, adapter, live stub and test. The expired
screen therefore shows the expiry and reason but gives the learner no way to recover — “a re-quote action”
on the screen is not delivered. The data-layer fix is correct; the affordance is not.

### H2 — restricted listing entitlement: **FIX_REQUIRED (test only; enforcement is correct)**

Verified in code (both requested guards exist):

- `adapter.ts:2090-2093` resolves the listing through `buildStorefront` and returns
  `{ status: "blocked" }` when `entitlementRequired`.
- `commerce.ts:203-208` now defaults the cart to a **public priced** listing (`lst_advanced`), so the
  default `/t/nusantara/commerce/checkout` no longer sells the invitation-only cohort.
- `commerce.ts:245-247` still provides the disabled reason for a restricted listing.

But the claimed test does not establish it. `commerce.test.tsx:88-92` submits
`{ listingId: "lst_facilitation", quoteId: "quote_2" }` on a fresh runtime where `reQuoted === false`
and therefore `checkout.quote.id === "quote_1"`. The adapter’s check order is:

1. role (pass), 2. listing in cart (pass), 3. **`input.quoteId !== checkout.quote.id` → `validation_error`**
   (`adapter.ts:2087-2089`), 4. entitlement block (`:2090-2093`).

The stale-quote mismatch short-circuits before the entitlement branch, and the assertion
`status === "blocked" || status === "validation_error"` accepts exactly that. The test passes with the
entitlement guard deleted, so it cannot regress H2. The requested positive assertion
(`status === "blocked"`, after a re-quote) is still missing, and `README.md:29-30`
(“`submitCheckout` refuses a restricted listing…”) is unsupported by the suite.

Required: re-quote first (or seed `reQuoted`), then assert `status === "blocked"` and the entitlement
message, unconditionally.

### H3 — duplicate checkout key: **PASS (code)**, test follow-up outstanding

Verified in code:

- `adapter.ts:2087-2089` rejects a client `quoteId` that differs from the server-resolved quote.
- `adapter.ts:2098-2101` keys the duplicate guard on `checkout.quote.id`, never on `input.quoteId`, and
  sets the key only after all guards pass. A caller can no longer record two checkouts by changing
  `quoteId`.

Residual test gap: the suite only replays the **same** id (`commerce.test.tsx:80-85`); there is no test
that a different/stale `quoteId` is rejected, which the fix request explicitly asked for. The guard is
sound but only partially pinned by tests.

Minor consequence of the key shape (Low, not a bypass): `quote.id` is listing-agnostic (`quote_1` /
`quote_2` for every listing) and `reQuoted` is a single store-level boolean, so after one successful
checkout the same demo runtime blocks every subsequent listing as “duplicate”, and a second identity in
the same runtime inherits the `paidOrders` entry. Over-blocking and demo-state bleed, not privilege
escalation.

### Medium findings

| # | Status | Evidence in current tree |
|---|---|---|
| M1 | **OPEN** (partially improved) | `commerce.ts:236` `reservation: null`; only `quote`/`expired` produced (`:225-235`); no reserved/pending; no UI re-quote control (`screens.tsx:188-193`, grep). |
| M2 | **OPEN** | `commerce.ts:279-280` still `paidOrders.ord_001 ? "paid" : "paid"`; checkout writes `paidOrders["quote_2"]`, never `ord_001`, so a recorded checkout still never becomes an order. |
| M3 | **OPEN — blocker** | `adapter.ts:2135` writes `refunds[orderId]`; `commerce.ts:437-441` reconciliation is a static array; `requestRefund` still permits `ord_002` (`pending`). No append-only entry, no unpaid-order guard. `README.md:26` remains false. |
| M4 | **OPEN** | `commerce.ts:282` still derives `ord_001.total` from `state.listingPrices`, while `rec_1` is a literal `750_000` (`:438`); the report gross (`:464`) moves with a price edit. |
| M5 | **OPEN** | `fixtures.ts:158` gives Nusantara no `Commerce` module, yet `adapter.ts:659-675` serves all FE09 screens with no module check; `hasModule` remains nav-only (`navigation.ts:34-35,173`). All FE09 e2e still runs on Nusantara. |
| M6 | **OPEN — blocker** | `e2e/commerce.spec.ts` still has exactly four tests (CO-01/02/05/06); `screenshots/` still holds only those four families at six widths. CO-03/CO-04 remain unverified. |
| M7 | **OPEN** | `fulfilled`/`expired` orders absent; disputes lack `under_review` (`commerce.ts:433-436`); listings still `active`-only; export state still constant (`:476`). |
| M8 | **OPEN** | `screens.tsx:49` still `useScreenData("CO-01")` with no `?id=`; detail is pinned to `listings[0]`, no list links/actions. |
| M9 | **OPEN** | `screens.tsx:283` and `:385` still use raw `<input>`/`<select>` inside `<Field>`; hint/`aria-invalid`/`required` still not wired. |
| M10 | **OPEN** | `navigation.ts:134-138` exposes only listings/orders/reports to owner/admin/finance; no storefront/checkout/my-orders entry for learners. |
| M11 | **PARTIAL** | H1’s test is now behavioural, but refund (`commerce.test.tsx:96-105`), ledger (`:107-113`) and export (`:115-123`) still assert messages/static arrays; the entitlement test is invalid (see H2); still no tenant/branch-isolation test and no CO-03/CO-04 DOM test. |

### Low findings

Unchanged and acceptable as named follow-ups: L1 (`plans/FE09-fixtures.md:19` still says `quote_1`
expires `09:15` and `:29-31` still swaps `ord_002`/`ord_003`), L2 (`commerce.ts:363` hardcoded
“10% early-bird”), L3 (export job not recorded; `state.exported` never set), L4 (raw metric keys,
`screens.tsx:369-376`), L5 (breakpoints at both `1100px` and `640px`), L6 (`screen-matrix.md:100`,
`traceability.md:120` still PLACEHOLDER), L7 (refund select unfiltered, `screens.tsx:385-390`).
L1 is now internally worse: the fixture doc’s quote expiry (`09:15`) contradicts the code (`08:45`).

## Verdict

**FIX_REQUIRED**

The three High *code* defects are materially addressed: quote expiry is reachable and enforced, restricted
listings are blocked by the adapter, and duplicate checkout is keyed on the server-resolved quote. Two
test gaps remain (H2’s test passes for the wrong reason; H3 has no stale-quote test), and no Medium was
addressed. The original blockers 4 and 5 are still open: there is no append-only refund ledger entry and
unpaid orders are still refundable (M3), CO-03/CO-04 still have no e2e/screenshots (M6), and the README
still overstates order states, the refund ledger and the test count/artifact (lines 12, 26, 39, 47).
Also still unmet: module entitlement for commerce (M5), six-width evidence for half the families (M6),
and the on-screen re-quote control required by `FE09-acceptance.md:33` (M1).

To reach PASS:

1. H2 test — re-quote, then assert `status === "blocked"` unconditionally (drop the `validation_error`
   escape hatch).
2. H3 test — submit with a mismatched/stale `quoteId` and assert rejection.
3. M3 — append a reconciliation/ledger row from `state.refunds`, block refunds for `pending`/`expired`,
   and assert before/after rows.
4. M6 — add CO-03/CO-04 Playwright tests (`assertSingleH1`, `assertNoPageOverflow`) and screenshots.
5. README — correct order states (line 12), the refund-ledger claim (line 26), `107` tests and the
   `86232ed4…` artifact (lines 39, 47); refresh `FE09-fixtures.md` (L1).
6. M1 — expose `reQuoteCheckout` from the expired CO-02 screen so the disabled pay button is not a
   dead end.
