/**
 * Commerce + Live sessions live adapter (CO-01..06, LV-01..05).
 *
 * Owner: Team Revenue.
 *
 * Source of truth: `shared/contracts/openapi/v1.yaml` under
 * `/tenants/{tenantSlug}/commerce/*`, `/storefronts/{tenantSlug}/*` and
 * `/tenants/{tenantSlug}/live/*`, plus the Go handlers in
 * `internal/commerce/transport/http` and `internal/live/transport/http`.
 *
 * Payments, refunds and RTC are provider-gated. Every string below states what
 * the API actually returned; nothing is charged, refunded, recorded or streamed
 * by this module. Missing DTO fields become `—` or an explicit note.
 */
import { ApiError, toPortError } from "../client";
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { getSession, mutationFailure, pickMembership, withSession } from "../session";
import { learningGrants, mapLearningScope } from "../scope";
import { dateOnly, dateTimeLabel, humanize, notice, notices, tableOf } from "../shared";
import { formatMoneyMinor } from "../../../platform";
import type {
  CommerceOrderState,
  CommerceOrderVM,
  LearningMutationResult,
  LearningScopeVM,
  LiveSessionState,
  LiveSessionVM,
  MembershipVM,
  MoneyVM,
  RowVM,
  StatusTone,
  TimelineEventVM,
} from "../../types";
import {
  commerceApi,
  type CommerceOrderDTO,
  type CommerceProductDTO,
  type CommerceScopeDTO,
  type CommerceSettlementDTO,
  type CommerceSettlementsDTO,
  type CommerceStorefrontDTO,
  type LiveAttendanceSnapshotDTO,
  type LiveRecordingDTO,
  type LiveSessionDTO,
  type LiveSessionDetailDTO,
} from "./commerce.client";

// ---------------------------------------------------------------------------
// Money and status helpers
// ---------------------------------------------------------------------------

/**
 * Money is always integer minor units. The server enables IDR only; a different
 * code is labelled explicitly and never silently converted or rounded.
 */
function money(amountMinor: number, currency = "IDR"): MoneyVM {
  if (currency === "IDR") {
    return { amount: amountMinor, currency: "IDR", label: formatMoneyMinor(amountMinor, "IDR") };
  }
  return { amount: amountMinor, currency: "IDR", label: `${amountMinor} ${currency}` };
}

/**
 * A field the API did not send. `amount` stays 0 because `MoneyVM` has no null
 * representation, but the label is what every screen renders.
 */
function notReportedMoney(label = "—"): MoneyVM {
  return { amount: 0, currency: "IDR", label };
}

interface OrderStateVM {
  state: CommerceOrderState;
  label: string;
  tone: StatusTone;
}

/**
 * The Go order machine has `partially_refunded` and `canceled`, which the web
 * contract cannot express. The label keeps the server wording even where the
 * union has to coerce the state (documented in REPORT.md).
 */
const ORDER_STATE: Record<string, OrderStateVM> = {
  pending: { state: "pending", label: "Pending payment", tone: "warning" },
  paid: { state: "paid", label: "Paid", tone: "success" },
  fulfilled: { state: "fulfilled", label: "Fulfilled", tone: "success" },
  partially_refunded: { state: "refunded", label: "Partially refunded", tone: "warning" },
  refunded: { state: "refunded", label: "Refunded", tone: "neutral" },
  canceled: { state: "expired", label: "Canceled", tone: "danger" },
  expired: { state: "expired", label: "Expired", tone: "neutral" },
};

function orderStateOf(status: string): OrderStateVM {
  return (
    ORDER_STATE[status] ?? {
      state: "pending",
      label: `Unrecognized status: ${status || "—"}`,
      tone: "warning",
    }
  );
}

interface ListingStateVM {
  state: "draft" | "active" | "ended";
  label: string;
  tone: StatusTone;
}

const LISTING_STATE: Record<string, ListingStateVM> = {
  draft: { state: "draft", label: "Draft", tone: "neutral" },
  active: { state: "active", label: "Active", tone: "success" },
  archived: { state: "ended", label: "Archived", tone: "warning" },
};

function listingStateOf(status: string): ListingStateVM {
  return (
    LISTING_STATE[status] ?? {
      state: "ended",
      label: `Unrecognized status: ${status || "—"}`,
      tone: "warning",
    }
  );
}

const LIVE_STATE: Record<string, LiveSessionState> = {
  scheduled: "scheduled",
  live: "live",
  closed: "ended",
  ended: "ended",
  canceled: "canceled",
};

const LIVE_TONE: Record<string, StatusTone> = {
  scheduled: "info",
  live: "success",
  closed: "neutral",
  ended: "neutral",
  canceled: "danger",
};

function liveStateOf(value: string): LiveSessionState {
  return LIVE_STATE[value] ?? "ended";
}

function liveStateLabel(value: string): string {
  return value === "closed" ? "Ended" : humanize(value || "unknown");
}

function scopeForStorefront(
  dto: CommerceStorefrontDTO,
  membership: MembershipVM | undefined,
): CommerceScopeDTO {
  return {
    tenantName: dto.tenant.name,
    slug: dto.tenant.slug,
    // The anonymous response carries no preset/lifecycle/role, so the public
    // scope must not borrow a signed-in membership's values.
    preset: membership?.preset ?? "creator",
    lifecycle: membership?.lifecycle ?? "active",
    role: membership?.roles[0] ?? "visitor",
  };
}

function publicStorefrontScope(dto: CommerceStorefrontDTO): LearningScopeVM {
  return {
    tenantName: dto.tenant.name,
    slug: dto.tenant.slug,
    // The anonymous response carries no preset/lifecycle; use the neutral
    // public defaults rather than borrowing a signed-in membership's values.
    preset: "creator",
    lifecycle: "active",
    roleLabel: "Visitor",
    branchLabel: "All permitted branches",
    branchScope: "all",
    grants: learningGrants([]),
  };
}

function branchLabelOf(membership: MembershipVM, branchId: string | null): string {
  if (!branchId) return "All branches";
  return membership.branches.find((branch) => branch.id === branchId)?.name ?? branchId;
}

const NO_PROVIDER_REASON =
  "Purchase cannot complete: no payment provider is selected, so checkout can only create a pending order.";

// ---------------------------------------------------------------------------
// CO-01 — public storefront
// ---------------------------------------------------------------------------

function mapStorefront(
  dto: CommerceStorefrontDTO,
  session: Parameters<typeof mapLearningScope>[1] | undefined,
  membership: Parameters<typeof mapLearningScope>[2] | undefined,
  requestedId?: string,
): ScreenPayloads["CO-01"] {
  const chosen =
    dto.products.find((product) => product.id === requestedId || product.slug === requestedId) ??
    dto.products[0];

  const listings = dto.products.map((product) => ({
    id: product.id,
    title: product.title,
    summary: product.description.trim() || "No description was published for this listing.",
    price: product.price ? money(product.price.amountMinor, product.price.currency) : notReportedMoney(),
    visibility: "public" as const,
    visibilityLabel: "Public catalog",
    seller: dto.tenant.name,
    // The storefront response has no refund-policy field.
    refundPolicy: "Refund terms are not published on the storefront.",
    // Entitlement requirements are not part of the anonymous catalog response.
    entitlementRequired: false,
    actionDisabledReason: NO_PROVIDER_REASON,
    tone: product.status === "active" ? ("success" as const) : ("neutral" as const),
  }));

  const selected = chosen ? (listings.find((listing) => listing.id === chosen.id) ?? null) : null;

  return {
    scope: session && membership
      ? mapLearningScope(scopeForStorefront(dto, membership), session, membership)
      : publicStorefrontScope(dto),
    listings,
    selected,
    policies: [
      "The public catalog lists active listings only; being public does not grant access to course content.",
      "Prices come from the server in integer minor units and are never recalculated on the client.",
      "No payment provider is connected, so checkout can only create a pending order.",
    ],
    notices: notices(
      notice(
        "notice_storefront_gateway",
        "warning",
        "Payment gateway not connected",
        "A checkout can create a pending order, but no money is charged and no payment is confirmed by this screen.",
      ),
    ),
    notes: [
      "This endpoint is anonymous: it never includes member or enrollment data.",
      "Refund terms and entitlement requirements are not part of the public listing response.",
    ],
  };
}

// ---------------------------------------------------------------------------
// Orders (CO-03, CO-05)
// ---------------------------------------------------------------------------

function mapOrder(order: CommerceOrderDTO): CommerceOrderVM {
  const state = orderStateOf(order.status);
  return {
    id: order.id,
    listingTitle: order.items.length > 0 ? order.items.map((item) => item.title).join(", ") : "—",
    state: state.state,
    stateLabel: state.label,
    tone: state.tone,
    total: money(order.totalMinor, order.currency),
    placedAt: dateTimeLabel(order.createdAt),
    // A receipt reference is not exposed by the commerce API.
    receiptRef: null,
  };
}

function ordersTable(
  orders: CommerceOrderVM[],
  caption: string,
  emptyTitle: string,
  emptyDescription: string,
  mode: "buyer" | "staff",
): ScreenPayloads["CO-03"]["table"] {
  const rows: RowVM[] =
    mode === "buyer"
      ? orders.map((order) => ({
          id: order.id,
          cells: {
            order: { text: order.listingTitle, sub: order.id, kind: "strong" },
            placed: { text: order.placedAt, kind: "text" },
            total: { text: order.total.label, kind: "mono", align: "end" },
            state: { text: order.stateLabel, kind: "badge", tone: order.tone },
            receipt: { text: order.receiptRef ?? "—", kind: "text" },
          },
        }))
      : orders.map((order) => ({
          id: order.id,
          cells: {
            order: { text: order.id, sub: order.listingTitle, kind: "strong" },
            total: { text: order.total.label, kind: "mono", align: "end" },
            state: { text: order.stateLabel, kind: "badge", tone: order.tone },
            refund: { text: order.refundReason ?? "—", kind: "text" },
          },
        }));

  const columns =
    mode === "buyer"
      ? [
          { key: "order", label: "Order", sortable: true, priority: "primary" as const },
          { key: "placed", label: "Placed" },
          { key: "total", label: "Total", align: "end" as const },
          { key: "state", label: "State" },
          { key: "receipt", label: "Receipt" },
        ]
      : [
          { key: "order", label: "Order", sortable: true, priority: "primary" as const },
          { key: "total", label: "Total", align: "end" as const },
          { key: "state", label: "State" },
          { key: "refund", label: "Refund reason" },
        ];

  return tableOf(caption, columns, rows, emptyTitle, emptyDescription);
}

function mapMyOrders(
  dto: { scope: CommerceScopeDTO; orders: CommerceOrderDTO[] },
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["CO-03"] {
  const orders = dto.orders.map(mapOrder);
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    orders,
    table: ordersTable(
      orders,
      "My orders",
      "No orders yet",
      "An empty order history is a real result; nothing is filled in.",
      "buyer",
    ),
    receiptNote:
      "A receipt reference exists only after the server records a payment. The commerce API does not expose one.",
    emptyNote: "You have no orders in this workspace.",
    notices: [],
    notes: ["A refund keeps the original order row and adds a settlement entry."],
  };
}

function settlementTone(kind: string): StatusTone {
  if (kind === "refund") return "neutral";
  if (kind === "sale") return "success";
  return "info";
}

function mapSettlementEntry(entry: CommerceSettlementDTO) {
  return {
    id: entry.id,
    ledger: "commerce" as const,
    label: humanize(entry.kind || "entry"),
    reference: entry.reference || entry.orderId,
    amount: money(entry.amountMinor, entry.currency),
    state: humanize(entry.kind || "unknown"),
    tone: settlementTone(entry.kind),
  };
}

function mapCommerceOps(
  ordersDto: { scope: CommerceScopeDTO; orders: CommerceOrderDTO[] },
  settlementsDto: CommerceSettlementsDTO | null,
  reconciliationStatus: "ready" | "denied" | "unavailable",
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["CO-05"] {
  const orders = ordersDto.orders.map(mapOrder);
  const reconciliation: ScreenPayloads["CO-05"]["reconciliation"] =
    settlementsDto?.settlements.map(mapSettlementEntry) ?? [];
  const summary = settlementsDto?.summary;
  if (summary?.currency) {
    reconciliation.push({
      id: "commerce-balance",
      ledger: "commerce",
      label: "Commerce balance (server summary)",
      amount: money(summary.balanceMinor, summary.currency),
      state: "reported",
      tone: summary.balanceMinor < 0 ? "danger" : "success",
    });
  }
  const canRefundRole = ordersDto.scope.role === "owner" || ordersDto.scope.role === "admin";
  const refundQuotes: NonNullable<ScreenPayloads["CO-05"]["refundQuotes"]> = {};
  if (canRefundRole) {
    for (const order of ordersDto.orders) {
      const quote = order.refundQuote;
      if (
        quote?.currency === "IDR" && typeof quote.paymentId === "string" && quote.paymentId.trim() &&
        Number.isSafeInteger(quote.amountMinor) && quote.amountMinor > 0 && quote.amountMinor <= order.totalMinor &&
        typeof quote.simulated === "boolean" &&
        ["paid", "fulfilled", "partially_refunded"].includes(order.status) &&
        order.payment && ["succeeded", "partially_refunded"].includes(order.payment.status)
      ) {
        refundQuotes[order.id] = {
          paymentId: quote.paymentId,
          amount: money(quote.amountMinor, quote.currency),
          simulated: quote.simulated,
        };
      }
    }
  }

  return {
    scope: {
      ...mapLearningScope(ordersDto.scope, session, membership),
      branchScope: "all",
      branchLabel: "Tenant-wide orders",
      scopeNotice: undefined,
    },
    orders,
    table: ordersTable(
      orders,
      "Commerce orders",
      "No commerce orders",
      "The server returned no orders for this workspace.",
      "staff",
    ),
    // The commerce API has no dispute records.
    disputes: [],
    disputesUnavailable: true,
    reconciliation,
    reconciliationStatus,
    counts: {
      pending: ordersDto.orders.filter((order) => order.status === "pending").length,
      paid: ordersDto.orders.filter((order) => order.status === "paid" || order.status === "fulfilled").length,
      partiallyRefunded: ordersDto.orders.filter((order) => order.status === "partially_refunded").length,
      refunded: ordersDto.orders.filter((order) => order.status === "refunded").length,
    },
    refundQuotes,
    settlementLimit: SETTLEMENT_LIMIT,
    refundDisabledReason: !canRefundRole
      ? "Your role cannot request a refund."
      : Object.keys(refundQuotes).length === 0
        ? "No paid order in the returned rows can be refunded."
        : undefined,
    refundPolicy: "Refund the remaining balance of an entire order. A confirmed refund revokes its paid access.",
    notices: [],
    notes: [
      "Tenant course commerce and the SaaS subscription are separate ledgers; this screen reads the commerce ledger only.",
      "The commerce API exposes no dispute records.",
    ],
  };
}

// ---------------------------------------------------------------------------
// CO-04 — listing manager
// ---------------------------------------------------------------------------

function mapListings(
  dto: { scope: CommerceScopeDTO; products: CommerceProductDTO[] },
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
  requestedId?: string,
): ScreenPayloads["CO-04"] {
  const listings = dto.products.map((product) => {
    const state = listingStateOf(product.status);
    return {
      id: product.id,
      title: product.title,
      state: state.state,
      stateLabel: state.label,
      tone: state.tone,
      price: product.price ? money(product.price.amountMinor, product.price.currency) : notReportedMoney(),
      channel: "public" as const,
      channelLabel:
        product.status === "active"
          ? "Published listing"
          : product.status === "draft"
            ? "Draft — not published"
            : "Archived — not listed",
      // The catalog API has no discount field.
      discountNote: null,
    };
  });

  const selected = listings.find((listing) => listing.id === requestedId) ?? listings[0] ?? null;
  const canManage = dto.scope.role === "owner" || dto.scope.role === "admin";

  const rows: RowVM[] = listings.map((listing) => ({
    id: listing.id,
    cells: {
      listing: { text: listing.title, kind: "strong" },
      state: { text: listing.stateLabel, kind: "badge", tone: listing.tone },
      price: { text: listing.price.label, kind: "mono", align: "end" },
      channel: { text: listing.channelLabel, kind: "text" },
      discount: { text: listing.discountNote ?? "—", kind: "text" },
    },
  }));

  return {
    scope: mapLearningScope(dto.scope, session, membership),
    listings,
    table: tableOf(
      "Listings",
      [
        { key: "listing", label: "Listing", sortable: true, priority: "primary" },
        { key: "state", label: "State" },
        { key: "price", label: "Price", align: "end" },
        { key: "channel", label: "Channel" },
        { key: "discount", label: "Discount" },
      ],
      rows,
      "No listings",
      "Create a listing to start selling.",
    ),
    selected,
    saveDisabledReason: !canManage
      ? "Only an owner or administrator can change a listing price."
      : listings.length === 0
        ? "There is no listing to edit."
        : undefined,
    policy:
      "A price change replaces the active price server-side. Visibility is not access, and the catalog API has no separate channel field.",
    notices: [],
    notes: [
      "The catalog API does not model discounts, so the discount column stays empty.",
      "The API has no field for a price-change reason; this screen does not pretend one was stored.",
    ],
  };
}

// ---------------------------------------------------------------------------
// CO-02 — cart and checkout
// ---------------------------------------------------------------------------

function mapCheckout(
  dto: {
    scope: CommerceScopeDTO;
    cart: {
      id: string;
      status: string;
      revision: string;
      items: {
        productId: string;
        title: string;
        quantity: number;
        unitAmountMinor: number;
        lineAmountMinor: number;
        currency: string;
      }[];
      subtotalMinor: number;
      currency: string;
    };
  },
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["CO-02"] {
  const cart = dto.cart;
  const currency = cart.currency || "IDR";
  const disabledReason =
    cart.items.length === 0
      ? "The cart is empty; add a listing before checking out."
      : !cart.id
        ? "The server has no open cart for this account."
        : !cart.revision
          ? "A cart line is no longer for sale or priced. Re-read the cart before checking out."
          : undefined;

  return {
    scope: mapLearningScope(dto.scope, session, membership),
    cart: cart.items.map((item) => ({
      listingId: item.productId,
      title: item.title,
      quantity: item.quantity,
      unitPrice: money(item.unitAmountMinor, item.currency),
      lineTotal: money(item.lineAmountMinor, item.currency),
    })),
    quote: {
      // The commerce API has no quote object: the server cart is the only total.
      id: cart.id || "—",
      revision: cart.revision,
      state: "quote",
      stateLabel: cart.id ? "Server cart total" : "No open cart",
      tone: cart.id ? "info" : "warning",
      expiresAt: "—",
      subtotal: money(cart.subtotalMinor, currency),
      // Tax is not modelled by the commerce API.
      tax: notReportedMoney(),
      total: money(cart.subtotalMinor, currency),
      expired: false,
    },
    reservation: null,
    payment: {
      state: "not_started",
      stateLabel: "Awaiting gateway",
      note: "Submitting creates a pending order only. No payment provider is connected in production, so no money is charged and no payment is confirmed.",
      disabledReason,
    },
    requirements: [
      "An open cart with at least one line",
      "The cart revision shown on this page",
      "A payment provider — not connected in production",
      "A checkout attempt key; resubmitting the same cart is idempotent",
    ],
    policies: [
      "Checkout ends pending; no card is charged and no payment is confirmed by this screen.",
      "The server computes the order total from the cart lines; the client never recalculates money.",
      "The API does not model tax or a quote expiry.",
    ],
    notices: notices(
      notice(
        "notice_checkout_gateway",
        "warning",
        "Payment is not connected",
        "Submitting a checkout creates a pending order. No money is taken and no payment is confirmed.",
      ),
    ),
    notes: [
      "The cart and subtotal are server values.",
      "Tax and quote expiry are not reported by the commerce API and are shown as —.",
    ],
  };
}

// ---------------------------------------------------------------------------
// CO-06 — commerce report
// ---------------------------------------------------------------------------

function mapCommerceReport(
  dto: CommerceSettlementsDTO,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["CO-06"] {
  const summary = dto.summary;
  const moneyLabel = (amount: number) => (summary.currency ? money(amount, summary.currency).label : "—");
  const stamps = dto.settlements.map((entry) => entry.createdAt).filter(Boolean).sort();

  return {
    scope: {
      ...mapLearningScope(dto.scope, session, membership),
      branchScope: "all",
      branchLabel: "Workspace settlement ledger",
      scopeNotice: undefined,
    },
    period: stamps.length > 0 ? {
      label: "Dates of returned entries",
      from: dateOnly(stamps.at(0)),
      to: dateOnly(stamps.at(-1)),
    } : null,
    snapshotNote: "Totals cover up to the {limit} newest settlement entries, not all sales or a selected period.",
    settlementLimit: SETTLEMENT_LIMIT,
    metrics: dto.settlements.length === 0 ? [] : [
      {
        id: "sales",
        label: "Sales",
        definition: "Server-reported non-refund entries in the returned settlements.",
        value: moneyLabel(summary.saleMinor),
      },
      {
        id: "refunds",
        label: "Refunds",
        definition: "Refunds in the returned entries.",
        value: moneyLabel(summary.refundMinor),
      },
      {
        id: "balance",
        label: "Balance",
        definition: "Sales minus refunds in the returned entries.",
        value: moneyLabel(summary.balanceMinor),
      },
      {
        id: "rows",
        label: "Settlement rows",
        definition: "Number of ledger rows the server returned.",
        value: `${summary.settlementRows}`,
      },
    ],
    export: {
      state: "unavailable",
      stateLabel: "Not available",
      tone: "warning",
      disabledReason: "There is no commerce export endpoint. No file can be queued.",
    },
    emptyNote: "The server returned no settlement entries.",
    notices: [],
    notes: [
      "Every figure is the server's settlement summary; nothing is recalculated here.",
      "The period is derived from the returned ledger rows because the API does not send one.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LV-01 — session list
// ---------------------------------------------------------------------------

function mapLiveSession(dto: LiveSessionDTO, membership: MembershipVM): LiveSessionVM {
  return {
    id: dto.id,
    title: dto.title,
    // The list response sends a host user id, not a display name.
    host: "—",
    startAt: dto.startAt,
    timezone: dto.timezone,
    capacity: dto.capacity,
    registered: dto.joinedCount,
    state: liveStateOf(dto.state),
    stateLabel: liveStateLabel(dto.state),
    tone: LIVE_TONE[dto.state] ?? "neutral",
    // Only "recording enabled" is reported in the list; the recording state is not.
    recordingState: dto.recordingEnabled ? "processing" : "none",
    recordingLabel: dto.recordingEnabled ? "Recording enabled (state not reported)" : "Not recorded",
    branchLabel: branchLabelOf(membership, dto.branchId),
    note:
      dto.state === "canceled"
        ? dto.cancelReason?.trim() || "Canceled."
        : "No media server, TURN or recording pipeline is connected in this environment.",
  };
}

function canSchedule(role: string): boolean {
  return role === "owner" || role === "admin" || role === "branch_admin" || role === "instructor";
}

function mapLiveSessions(
  dto: { scope: CommerceScopeDTO; sessions: LiveSessionDTO[]; serverTime: string },
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
  requestedId?: string,
): ScreenPayloads["LV-01"] {
  const sessions = dto.sessions.map((row) => mapLiveSession(row, membership));
  const selected = sessions.find((row) => row.id === requestedId) ?? sessions[0] ?? null;

  const rows: RowVM[] = sessions.map((row) => ({
    id: row.id,
    href: `/t/${membership.slug}/live/sessions?id=${row.id}`,
    actionLabel: row.title,
    cells: {
      session: { text: row.title, sub: row.host, kind: "strong" },
      start: { text: dateTimeLabel(row.startAt), sub: row.timezone, kind: "text" },
      seats: row.capacity === 0
        ? { text: "{count} / Unlimited", textVars: { count: row.registered }, kind: "text" }
        : { text: `${row.registered} / ${row.capacity}`, kind: "text" },
      state: { text: row.stateLabel, kind: "badge", tone: row.tone },
      recording: { text: row.recordingLabel, kind: "text" },
    },
  }));

  return {
    scope: mapLearningScope(dto.scope, session, membership),
    sessions,
    table: tableOf(
      "Live sessions",
      [
        { key: "session", label: "Session", sortable: true, priority: "primary" },
        { key: "start", label: "Start" },
        { key: "seats", label: "Joined / capacity", align: "end" },
        { key: "state", label: "State" },
        { key: "recording", label: "Recording" },
      ],
      rows,
      "No live sessions in this scope",
      "A branch filter can hide every session. Clear it or ask for a grant.",
    ),
    selected,
    reviewHref: selected && (dto.scope.role === "owner" || dto.scope.role === "admin")
      ? `/t/${encodeURIComponent(membership.slug)}/live/sessions/${encodeURIComponent(selected.id)}/review`
      : undefined,
    createDisabledReason: canSchedule(dto.scope.role)
      ? undefined
      : "Your role can attend sessions but not schedule them. Ask an administrator for a host grant.",
    policies: [
      "Live session state is derived by the server from the schedule and explicit start/end actions.",
      "No media server, TURN credential or recording pipeline is connected in this environment.",
      "A canceled session is read-only and is never shown as joinable.",
    ],
    notices: notices(
      notice(
        "notice_live_no_rtc",
        "warning",
        "RTC is not connected",
        "The lobby and room do not open a camera, microphone or peer connection. Session states are server reads, not a stream.",
      ),
    ),
    notes: [
      "The list response does not include host display names; the host column shows —.",
      "The list response reports only whether recording is enabled, not its state.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LV-02 — lobby
// ---------------------------------------------------------------------------

function mapLobby(
  detail: LiveSessionDetailDTO,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["LV-02"] {
  const live = detail.session;
  const joinDisabledReason = live.state === "canceled"
    ? "This session was canceled and cannot be joined."
    : live.state === "closed"
      ? "This session has ended and cannot be joined."
      : "Joining is unavailable because live media is not connected.";

  return {
    scope: mapLearningScope(detail.scope, session, membership),
    session: {
      id: live.id,
      title: live.title,
      // The session response sends a host user id, not a display name.
      host: "—",
      scheduleLabel: `${dateTimeLabel(live.startAt)} · ${live.timezone}`,
      timezone: live.timezone,
    },
    checks: [
      {
        id: "chk_camera",
        label: "Camera",
        state: "unsupported",
        note: "This screen never requests a camera; no media stack is connected.",
      },
      {
        id: "chk_mic",
        label: "Microphone",
        state: "unsupported",
        note: "This screen never requests a microphone.",
      },
      {
        id: "chk_network",
        label: "Media network",
        state: "unsupported",
        note: "No media-server health check exists in this build.",
      },
      {
        id: "chk_browser",
        label: "Peer connection",
        state: "unsupported",
        note: "WebRTC is not implemented, so browser support cannot be claimed.",
      },
    ],
    consent: {
      required: true,
      granted: detail.consent.participation,
      canGrant: detail.consent.canGrantParticipation === true,
      canRevoke: detail.consent.canRevokeParticipation === true,
      note: "This decision is for participation only. It does not give permission to record the session.",
    },
    joinDisabledReason,
    fallbackNote:
      "If media is unavailable, nothing is streamed. This build never renders a placeholder video; the room states that RTC is not connected.",
    policies: [
      "No camera or microphone is requested by this screen.",
      "Saving participation consent does not join the session.",
      "RTC is not connected in this build, so the room reports that plainly.",
    ],
    notices: notices(
      notice(
        "notice_lobby_no_rtc",
        "warning",
        "RTC not connected",
        "Audio, video, and joining are unavailable in this build.",
      ),
    ),
    notes: ["The session response reports consent for the signed-in account only."],
  };
}

// ---------------------------------------------------------------------------
// LV-03 — room
// ---------------------------------------------------------------------------

function roomRecording(
  recording: LiveRecordingDTO | null,
  recordingEnabled: boolean,
): ScreenPayloads["LV-03"]["recording"] {
  if (!recording) {
    return {
      state: "idle",
      label: recordingEnabled ? "Recording enabled, none published" : "Not recorded",
      note: recordingEnabled
        ? "Recording is enabled for this session, but no recording has been published."
        : "This session is not recorded.",
    };
  }
  switch (recording.state) {
    case "ready":
      return {
        state: "active",
        label: "Recording ready",
        note: "The server reports a processed recording. This build exposes no stream URL.",
      };
    case "processing":
      return {
        state: "requested",
        label: "Recording processing",
        note: "The server reports a recording in progress. No capture happens in this client.",
      };
    case "failed":
      return {
        state: "blocked",
        label: "Recording failed",
        note: "The server reports a failed recording; it cannot be played.",
      };
    default:
      return {
        state: "blocked",
        label: `Recording state: ${recording.state || "—"}`,
        note: "The recording state is not one this build understands.",
      };
  }
}

function mapRoom(
  detail: LiveSessionDetailDTO,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["LV-03"] {
  const live = detail.session;
  const ended = live.state === "closed" || live.state === "canceled";
  const state: ScreenPayloads["LV-03"]["state"] = ended ? "ended" : "token_failed";
  const stateLabel = ended
    ? live.state === "canceled"
      ? "Session canceled"
      : "Session ended"
    : live.state === "live"
      ? "RTC not connected"
      : "Waiting for the host — RTC not connected";
  const tone: StatusTone = ended ? (live.state === "canceled" ? "danger" : "neutral") : "warning";

  return {
    scope: mapLearningScope(detail.scope, session, membership),
    session: {
      id: live.id,
      title: live.title,
      // The session response sends a host user id, not a display name.
      host: "—",
      scheduleLabel: `${dateTimeLabel(live.startAt)} · ${live.timezone}`,
    },
    role: detail.isHost ? "host" : "participant",
    roleLabel: detail.isHost ? "Host" : "Participant",
    state,
    stateLabel,
    tone,
    tokenNote:
      "RTC is not connected in this build. No join token is issued by this client, no peer connection is opened and no video is rendered.",
    participants: detail.participants.map((participant) => ({
      id: participant.userId,
      // Display names are not part of the live session response.
      name: participant.userId,
      roleLabel: humanize(participant.role || "participant"),
      // No audio is transmitted, so claiming a live microphone would be false.
      mic: "blocked",
      handRaised: false,
    })),
    // Chat is not part of the live API.
    chat: [],
    recording: roomRecording(detail.recording, live.recordingEnabled),
    controls: [
      {
        id: "ctrl_mute",
        label: "Mute all",
        disabledReason: detail.isHost ? "No media server is connected." : "Host only.",
      },
      {
        id: "ctrl_record",
        label: "Request recording",
        disabledReason: "Recording requires a media pipeline and recorded participant consent.",
      },
      { id: "ctrl_leave", label: "Leave" },
    ],
    reconnectNote: ended
      ? undefined
      : "Reconnect is disabled: without a media server a retry would claim a connection that cannot happen.",
    policies: [
      "No media is captured or transmitted by this screen.",
      "The recording indicator reflects the server's recording row, not a local capture.",
      "A token failure is stated plainly and never faked as reconnecting.",
    ],
    notices: notices(
      notice(
        "notice_room_no_rtc",
        "warning",
        "No media server",
        "Nothing is streamed. The room is a server-state view only.",
      ),
    ),
    notes: [
      "Participant display names are not included in the live session response; user ids are shown instead.",
      "A non-host moderator is shown as a participant because the response only reports isHost.",
      "No join token, TURN credential or stream URL is present in this payload.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LV-04 — review
// ---------------------------------------------------------------------------

function reviewRecording(
  recording: LiveRecordingDTO | null,
): ScreenPayloads["LV-04"]["recording"] {
  if (!recording) {
    return {
      state: "processing",
      label: "No recording published",
      tone: "neutral",
      retryDisabledReason: "Recording retry is unavailable.",
    };
  }
  switch (recording.state) {
    case "ready":
      return {
        state: "ready",
        label: "Processed",
        tone: "success",
        retryDisabledReason: "Recording is already processed.",
      };
    case "failed":
      return {
        state: "failed",
        label: "Processing failed",
        tone: "danger",
        retryDisabledReason:
          "Retry is disabled: the live API exposes no recording-retry endpoint and no recording worker is connected.",
      };
    case "processing":
    default:
      return {
        state: "processing",
        label: recording.state === "processing" ? "Processing" : `Recording state: ${recording.state || "—"}`,
        tone: "info",
        retryDisabledReason:
          "Retry is disabled: the live API exposes no recording-retry endpoint and no recording worker is connected.",
      };
  }
}

function mapReview(
  detail: LiveSessionDetailDTO,
  snapshot: LiveAttendanceSnapshotDTO,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["LV-04"] {
  const minutes = new Map(snapshot.minutes.map((entry) => [entry.userId, entry.minutes]));
  const attendance = snapshot.participants.map((participant) => ({
    id: participant.userId,
    name: participant.userId,
    joinedAt: participant.joinedAt,
    leftAt: participant.leftAt,
    minutes: minutes.get(participant.userId) ?? null,
  }));

  const history: TimelineEventVM[] = [
    ...detail.moderation.map((entry) => ({
      id: `moderation-${entry.id}`,
      actor: entry.actorId,
      action: humanize(entry.action || "moderation"),
      target: entry.targetUserId ?? undefined,
      at: entry.createdAt,
      reason: entry.reason || undefined,
    })),
    ...snapshot.events.map((entry, index) => ({
      id: `attendance-${index}-${entry.occurredAt}`,
      actor: entry.userId,
      action: humanize(entry.kind || "attendance"),
      at: entry.occurredAt,
    })),
  ];
  history.sort((a, b) => {
    const aTime = Date.parse(a.at);
    const bTime = Date.parse(b.at);
    if (Number.isNaN(aTime)) return Number.isNaN(bTime) ? 0 : 1;
    if (Number.isNaN(bTime)) return -1;
    return bTime - aTime;
  });

  const live = detail.session;
  return {
    scope: mapLearningScope(detail.scope, session, membership),
    session: {
      id: live.id,
      title: live.title,
      startedAt: live.startedAt,
      timezone: live.timezone ?? "",
      branchLabel: live.branchId ? branchLabelOf(membership, live.branchId) : null,
    },
    attendance,
    counts: {
      joined: snapshot.joinedCount,
      absent: null,
      corrected: null,
    },
    correctionPolicy: "Review attendance and recent activity for this session.",
    correctionDisabledReason: "Attendance corrections are unavailable. This review is read-only.",
    recording: reviewRecording(detail.recording),
    history,
    notices: [],
    notes: ["Absence is not reported without a verified roster."],
  };
}

// ---------------------------------------------------------------------------
// LV-05 — replay
// ---------------------------------------------------------------------------

function mapReplay(
  detail: LiveSessionDetailDTO,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["LV-05"] {
  const recording = detail.recording;
  const closed = detail.session.state === "closed" || detail.session.state === "canceled";
  let state: ScreenPayloads["LV-05"]["state"];
  let stateLabel: string;
  let tone: StatusTone;
  let playerDisabledReason: string;

  if (recording?.state === "ready") {
    state = "available";
    stateLabel = "Available";
    tone = "success";
    playerDisabledReason =
      "The server reports a processed recording, but this build has no media player or stream URL. The transcript is not exposed by the API.";
  } else if (recording?.state === "processing") {
    state = "processing";
    stateLabel = "Processing";
    tone = "info";
    playerDisabledReason = "The recording is still processing; no player is available yet.";
  } else if (recording?.state === "failed") {
    state = "expired";
    stateLabel = "Recording failed";
    tone = "danger";
    playerDisabledReason = "The recording failed and cannot be played.";
  } else if (closed) {
    state = "expired";
    stateLabel = "No recording";
    tone = "neutral";
    playerDisabledReason = "No recording is attached to this session.";
  } else {
    state = "processing";
    stateLabel = "Not available yet";
    tone = "info";
    playerDisabledReason = "The session has not ended, so no replay exists yet.";
  }

  return {
    scope: mapLearningScope(detail.scope, session, membership),
    session: {
      id: detail.session.id,
      title: detail.session.title,
      endedAt: detail.session.endedAt ?? "—",
    },
    state,
    stateLabel,
    tone,
    retentionNote: "Replay retention is server policy; the API does not report a retention window.",
    // The live API exposes no transcript.
    transcript: [],
    playerDisabledReason,
    consentNote: "Playback is available only with participation consent recorded on the server.",
    notices: notices(
      notice(
        "notice_replay_no_player",
        "info",
        "No player or transcript",
        "This build has no media player and the API exposes no transcript. Only the recording state is shown.",
      ),
    ),
    notes: ["No recording file, stream URL or download link is present in this payload."],
  };
}

// ---------------------------------------------------------------------------
// Session helpers for loaders
// ---------------------------------------------------------------------------

async function requireSession() {
  const session = await getSession();
  if (!session) {
    throw new PortError("unavailable", "Sign in to load this screen.", { retryable: false });
  }
  return session;
}

function requestedId(query?: { id?: string }): string | undefined {
  const id = query?.id?.trim();
  return id && id.length > 0 ? id : undefined;
}

// ---------------------------------------------------------------------------
// Loaders
// ---------------------------------------------------------------------------

const SETTLEMENT_LIMIT = 50;

async function staffCommerceRead<T>(read: () => Promise<T>, fallback: string): Promise<T> {
  try {
    return await read();
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      throw new PortError("session_expired", "Your session expired; sign in again.");
    }
    if (error instanceof ApiError && error.status === 403) {
      throw new PortError("denied", "Your role cannot access this commerce view.");
    }
    if (error instanceof PortError) throw error;
    throw new PortError("error", fallback);
  }
}

export const loaders: ScreenLoaderMap = {
  "CO-01": (query) =>
    withSession(async () => {
      // The public route `/s/{slug}` resolves the tenant by slug and reads
      // the anonymous catalog; it must work signed out and for members of
      // other workspaces. The tenant route keeps the membership-scoped
      // read. Never invent a tenant when neither applies.
      if (query?.tenantSlug) {
        const session = await getSession();
        const membership = session?.memberships.find(
          (item) => item.slug === query.tenantSlug,
        );
        const dto = await commerceApi.storefront(query.tenantSlug);
        return mapStorefront(dto, membership && session ? session : undefined, membership, requestedId(query));
      }
      const resolved = await requireSession();
      const membership = pickMembership(resolved, query?.tenantSlug);
      const dto = await commerceApi.storefront(membership.slug);
      return mapStorefront(dto, resolved, membership, requestedId(query));
    }, "The storefront could not be loaded."),

  "CO-02": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await commerceApi.cart(membership.slug);
      return mapCheckout(dto, session, membership);
    }, "The checkout could not be loaded."),

  "CO-03": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await commerceApi.orders(membership.slug);
      return mapMyOrders(dto, session, membership);
    }, "Your orders could not be loaded."),

  "CO-04": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await commerceApi.products(membership.slug);
      return mapListings(dto, session, membership, requestedId(query));
    }, "The listings could not be loaded."),

  "CO-05": (query) =>
    staffCommerceRead(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const orders = await commerceApi.orders(membership.slug, { tenant: true });
      const ledger = await commerceApi.settlements(membership.slug, { limit: SETTLEMENT_LIMIT }).then(
        (data) => ({ data, status: "ready" as const }),
        (error: unknown) => {
          if (error instanceof ApiError && error.status === 401) throw error;
          return {
            data: null,
            status: error instanceof ApiError && error.status === 403 ? "denied" as const : "unavailable" as const,
          };
        },
      );
      return mapCommerceOps(orders, ledger.data, ledger.status, session, membership);
    }, "Commerce orders could not be loaded."),

  "CO-06": (query) =>
    staffCommerceRead(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await commerceApi.settlements(membership.slug, { limit: SETTLEMENT_LIMIT });
      return mapCommerceReport(dto, session, membership);
    }, "The sales report could not be loaded."),

  "LV-01": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const branchId = session.activeBranchId !== "all" ? session.activeBranchId : undefined;
      const dto = await commerceApi.liveSessions(membership.slug, branchId);
      return mapLiveSessions(dto, session, membership, requestedId(query));
    }, "Live sessions could not be loaded."),

  "LV-02": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const id = requestedId(query);
      if (!id) throw new PortError("not_found", "This screen needs a session id.", { retryable: false });
      const dto = await commerceApi.liveSession(membership.slug, id);
      return mapLobby(dto, session, membership);
    }, "The live lobby could not be loaded."),

  "LV-03": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const id = requestedId(query);
      if (!id) throw new PortError("not_found", "This screen needs a session id.", { retryable: false });
      const dto = await commerceApi.liveSession(membership.slug, id);
      return mapRoom(dto, session, membership);
    }, "The live room could not be loaded."),

  "LV-04": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const id = requestedId(query);
      if (!id) throw new PortError("not_found", "This screen needs a session id.", { retryable: false });
      const [detail, snapshot] = await Promise.all([
        commerceApi.liveSession(membership.slug, id),
        commerceApi.liveAttendance(membership.slug, id),
      ]);
      return mapReview(detail, snapshot, session, membership);
    }, "Live attendance could not be loaded."),

  "LV-05": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const id = requestedId(query);
      if (!id) throw new PortError("not_found", "This screen needs a session id.", { retryable: false });
      const dto = await commerceApi.liveSession(membership.slug, id);
      return mapReplay(dto, session, membership);
    }, "The replay could not be loaded."),
};

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

const ZERO_UUID = "00000000-0000-0000-0000-000000000000";

function actionFailure(error: unknown, fallback: string): LearningMutationResult {
  const failure = mutationFailure(error, "Your session expired; sign in again.");
  if (failure) return failure;
  if (error instanceof PortError) return { status: "blocked", message: error.message };
  if (error instanceof ApiError) return { status: "blocked", message: error.message || fallback };
  throw toPortError(error, fallback);
}

export const actions: Partial<ActionPort> = {
  setLiveParticipationConsent: async ({ tenantSlug, sessionId, granted }) => {
    try {
      const session = await requireSession();
      const membership = pickMembership(session, tenantSlug);
      if (membership.slug !== tenantSlug || session.activeTenantId !== membership.tenantId) {
        return { status: "blocked", message: "Open the session's workspace before changing consent." };
      }
      const receipt = await commerceApi.liveParticipationConsent(membership.slug, sessionId, granted);
      if (receipt.scope?.slug !== tenantSlug || receipt.kind !== "participation" || receipt.granted !== granted) {
        throw new PortError("error", "The server did not confirm the requested consent change.");
      }
      return granted
        ? { status: "saved", message: "Participation consent saved." }
        : { status: "revoked", message: "Participation consent withdrawn." };
    } catch (error) {
      return actionFailure(error, "Participation consent could not be updated. Check the current status before retrying.");
    }
  },
  /**
   * Creates a pending order. The payment provider is a server concern and is
   * not selected yet, so the message never claims a charge.
   */
  submitCheckout: async (input) => {
    const listingId = input.listingId.trim();
    const quoteId = input.quoteId.trim();
    const tenantSlug = (input.tenantSlug ?? "").trim();
    const cartRevision = (input.cartRevision ?? "").trim();
    if (!listingId || !quoteId) {
      return {
        status: "validation_error",
        message: "A cart line and the server cart id are required before checkout.",
        fields: ["listingId", "quoteId"],
      };
    }
    if (!tenantSlug) {
      return {
        status: "blocked",
        message: "Reopen checkout from the workspace whose cart you want to pay for.",
        fields: ["tenantSlug"],
      };
    }
    if (!/^[0-9a-f]{64}$/.test(cartRevision)) {
      return {
        status: "blocked",
        message: "This page was not rendered with a current server cart. Re-read the cart before checking out.",
        fields: ["cartRevision"],
      };
    }
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session, tenantSlug);
      // One key per reviewed cart revision: retrying the same displayed cart
      // returns the same order, while an edited cart cannot reuse the key.
      const idempotencyKey = `cart:${cartRevision}`;
      const result = await commerceApi.checkout(membership.slug, { idempotencyKey, cartRevision, provider: "" });
      if (result.scope?.slug !== membership.slug || !result.order?.id) {
        throw new PortError("error", "The checkout receipt does not match the workspace on screen.");
      }
      const order = result.order;
      const intent = result.payment?.intentId ? ` Payment intent ${result.payment.intentId} is ${result.payment.status.replace(/_/g, " ")}.` : "";
      const receipt = {
        id: order.id,
        amount: money(order.totalMinor, order.currency || "IDR").label,
        recordStatus: order.status.replace(/_/g, " "),
        paymentStatus: (result.payment?.status ?? "not_started").replace(/_/g, " "),
        reused: Boolean(result.reused),
      };
      if (order.status === "pending") {
        return {
          status: "queued",
          message: `${result.reused ? "Existing order" : "Order"} ${order.id} is pending.${intent} No money has been charged and no payment is confirmed.`,
          requestId: order.id,
          receipt,
        };
      }
      // A reused key can return an order that has already moved past pending.
      return {
        status: "recorded",
        message: `Order ${order.id} is already ${order.status.replace(/_/g, " ")}.${intent} This retry did not create a new charge.`,
        requestId: order.id,
        receipt,
      };
    } catch (error) {
      return actionFailure(error, "The checkout could not be recorded.");
    }
  },

  /**
   * Reads one order and its payment as the provider last reported them. This is
   * a status read: it never creates an intent, charges or refunds.
   */
  refreshCheckoutStatus: async (input) => {
    const orderId = input.orderId.trim();
    const tenantSlug = (input.tenantSlug ?? "").trim();
    if (!orderId) {
      return {
        status: "validation_error",
        message: "Choose the order whose status you want to refresh.",
        fields: ["orderId"],
      };
    }
    if (!tenantSlug) {
      return {
        status: "blocked",
        message: "Reopen checkout from the workspace whose order you want to check.",
        fields: ["tenantSlug"],
      };
    }
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session, tenantSlug);
      const result = await commerceApi.checkoutStatus(membership.slug, orderId);
      if (result.scope?.slug !== membership.slug || result.order?.id !== orderId) {
        throw new PortError("error", "The order status does not match the workspace and order on screen.");
      }
      const order = result.order;
      const orderStatus = order.status.replace(/_/g, " ");
      const paymentStatus = (result.payment?.status ?? "not_started").replace(/_/g, " ");
      return {
        status: "recorded",
        message: `Order ${order.id} is ${orderStatus}; payment is ${paymentStatus} as last reported by the provider.`,
        requestId: order.id,
        receipt: {
          id: order.id,
          amount: money(order.totalMinor, order.currency || "IDR").label,
          recordStatus: orderStatus,
          paymentStatus,
          reused: false,
        },
      };
    } catch (error) {
      return actionFailure(error, "The order status could not be read.");
    }
  },

  /**
   * The API has no quote object. Re-reading the server cart is the only honest
   * "refresh": it never invents a quote id, expiry or total.
   */
  reQuoteCheckout: async (input) => {
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session, (input.tenantSlug ?? "").trim() || undefined);
      const view = await commerceApi.cart(membership.slug);
      if (!view.cart.id && view.cart.items.length === 0) {
        return {
          status: "blocked",
          message: "The server has no open cart to re-quote. Add a listing from the storefront first.",
        };
      }
      const listing = view.cart.items.find((item) => item.productId === input.listingId);
      const subtotal = money(view.cart.subtotalMinor, view.cart.currency || "IDR").label;
      return {
        status: "saved",
        message: listing
          ? `Server cart ${view.cart.id || "without an id"} was re-read: ${listing.title} · subtotal ${subtotal}. The API has no quote id or expiry, so none is issued.`
          : `Server cart ${view.cart.id || "without an id"} was re-read (subtotal ${subtotal}). The API has no quote id or expiry, so none is issued.`,
      };
    } catch (error) {
      return actionFailure(error, "The quote could not be refreshed.");
    }
  },

  requestRefund: async (input) => {
    const orderId = input.orderId.trim();
    const reason = input.reason.trim();
    const tenantSlug = input.tenantSlug?.trim();
    if (!orderId) {
      return { status: "validation_error", message: "Choose an order to refund.", fields: ["orderId"] };
    }
    if (!reason) {
      return { status: "validation_error", message: "A refund reason is required.", fields: ["reason"] };
    }
    if ([...reason].length > 500) {
      return { status: "validation_error", message: "Use 500 characters or fewer for the reason.", fields: ["reason"] };
    }
    if (!tenantSlug) {
      return { status: "blocked", message: "Open the order's workspace before requesting a refund." };
    }
    const { paymentId, expectedAmountMinor, simulated } = input;
    if (
      !paymentId?.trim() || typeof simulated !== "boolean" || expectedAmountMinor === undefined ||
      !Number.isSafeInteger(expectedAmountMinor) || expectedAmountMinor <= 0
    ) {
      return { status: "blocked", message: "Reload orders to get the current refund amount." };
    }
    try {
      const session = await requireSession();
      const membership = pickMembership(session, tenantSlug);
      // Go authorizes by membership + role on the slug. A null active tenant
      // (account never switched workspaces) must not block; a different one does.
      if (
        session.activeTenantId != null && session.activeTenantId !== "" &&
        session.activeTenantId !== membership.tenantId
      ) {
        return { status: "blocked", message: "Open the order's workspace before requesting a refund." };
      }
      const result = await commerceApi.refund(membership.slug, orderId, {
        reason, amountMinor: expectedAmountMinor, expectedPaymentId: paymentId,
      });
      const refund = result?.refund;
      if (
        result?.scope?.slug !== tenantSlug || result.simulated !== simulated ||
        refund?.orderId !== orderId || typeof refund.id !== "string" || !refund.id.trim() ||
        refund.paymentId !== paymentId ||
        typeof refund.completedAt !== "string" || Number.isNaN(Date.parse(refund.completedAt)) ||
        typeof refund.providerRefundId !== "string" || !refund.providerRefundId.trim() ||
        refund.status !== "succeeded" || refund.orderItemId !== null || refund.reason !== reason ||
        refund.amountMinor !== expectedAmountMinor || refund.currency !== "IDR" ||
        result.orderStatus !== "refunded" || result.remainingMinor !== 0
      ) {
        return {
          status: "blocked",
          message: "The refund could not be verified. Check the order status before retrying.",
        };
      }
      return {
        status: "recorded",
        message: simulated
          ? "Simulated refund recorded. No money moved."
          : "The payment provider confirmed the refund. This does not confirm when the buyer receives the funds.",
        refund: {
          amount: money(refund.amountMinor, refund.currency),
          remaining: money(result.remainingMinor, refund.currency),
          orderStatus: orderStateOf(result.orderStatus).label,
        },
      };
    } catch (error) {
      if (error instanceof ApiError) {
        switch (error.status) {
          case 401:
            return { status: "blocked", message: "Your session expired; sign in again." };
          case 403:
            return { status: "blocked", message: "Your role cannot request a refund." };
          case 404:
          case 409:
            return { status: "blocked", message: "The order changed. Reload orders and review the refund again." };
          case 503:
            return {
              status: "blocked", message: "The payment provider is unavailable or did not confirm the refund.",
            };
        }
      }
      if (error instanceof PortError && error.code === "not_found") {
        return { status: "blocked", message: "Open the order's workspace before requesting a refund." };
      }
      return {
        status: "blocked", message: "The refund could not be verified. Check the order status before retrying.",
      };
    }
  },

  /**
   * Replaces the active price. The Go handler replaces every mutable field, so
   * the current title/slug/status are read back and preserved.
   */
  saveListingPrice: async (input) => {
    if (!Number.isInteger(input.priceMinor) || input.priceMinor < 0) {
      return {
        status: "validation_error",
        message: "A price must be a whole number of minor units and cannot be negative.",
        fields: ["priceMinor"],
      };
    }
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session);
      const catalog = await commerceApi.products(membership.slug);
      const product = catalog.products.find((entry) => entry.id === input.listingId);
      if (!product) {
        return { status: "blocked", message: "That listing is not in this workspace." };
      }
      const updated = await commerceApi.updateProduct(membership.slug, product.id, {
        // A zero UUID is rejected by the handler; omit it instead.
        offeringId: product.offeringId && product.offeringId !== ZERO_UUID ? product.offeringId : "",
        slug: product.slug,
        title: product.title,
        description: product.description,
        status: product.status,
        priceMinor: input.priceMinor,
        currency: product.price?.currency || "IDR",
      });
      const price = updated.product.price ?? { amountMinor: input.priceMinor, currency: "IDR" };
      return {
        status: "saved",
        message: `Price updated to ${money(price.amountMinor, price.currency).label}. The API stores no price-change reason, so none was recorded.`,
      };
    } catch (error) {
      return actionFailure(error, "The price could not be saved.");
    }
  },

  /**
   * No commerce export endpoint exists in the Go module, so this fails closed
   * instead of inventing a download or a queued job.
   */
  exportCommerceReport: async () => ({
    status: "blocked",
    message:
      "Commerce export is not available: the API exposes settlement reads only and has no commerce export endpoint. Nothing was queued.",
  }),

  /**
   * The live module records presence events but has no endpoint to amend
   * attendance minutes. Fails closed rather than writing a fake correction.
   */
  correctAttendance: async () => ({
    status: "blocked",
    message:
      "Attendance correction is not available: the live API records presence events but has no endpoint to amend minutes. Nothing was recorded.",
  }),
};
