/**
 * Commerce + Live sessions live adapter (CO-01..06, LV-01..05).
 *
 * Owner: Team Revenue.
 *
 * Source of truth: `contracts/openapi/v1.yaml` under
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
import { mapLearningScope } from "../scope";
import { dateOnly, dateTimeLabel, humanize, notice, notices, tableOf } from "../shared";
import { formatMoneyMinor } from "../../../platform";
import type {
  CommerceOrderState,
  CommerceOrderVM,
  LearningMutationResult,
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
  membership: MembershipVM,
): CommerceScopeDTO {
  return {
    tenantName: dto.tenant.name,
    slug: dto.tenant.slug,
    preset: membership.preset,
    lifecycle: membership.lifecycle,
    role: membership.roles[0] ?? "member",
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
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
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
    scope: mapLearningScope(scopeForStorefront(dto, membership), session, membership),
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
    label: `${humanize(entry.kind || "entry")} · ${entry.reference || entry.orderId}`,
    amount: money(entry.amountMinor, entry.currency),
    state: humanize(entry.kind || "unknown"),
    tone: settlementTone(entry.kind),
  };
}

function mapCommerceOps(
  ordersDto: { scope: CommerceScopeDTO; orders: CommerceOrderDTO[] },
  settlementsDto: CommerceSettlementsDTO,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["CO-05"] {
  const orders = ordersDto.orders.map(mapOrder);
  const reconciliation = settlementsDto.settlements.map(mapSettlementEntry);
  const summary = settlementsDto.summary;
  if (summary.currency) {
    reconciliation.push({
      id: "commerce-balance",
      ledger: "commerce",
      label: "Commerce balance (server summary)",
      amount: money(summary.balanceMinor, summary.currency),
      state: "reported",
      tone: summary.balanceMinor < 0 ? "danger" : "success",
    });
  }

  return {
    scope: mapLearningScope(ordersDto.scope, session, membership),
    orders,
    table: ordersTable(
      orders,
      "Commerce orders",
      "No commerce orders",
      "Nothing has been sold in this scope.",
      "staff",
    ),
    // The commerce API has no dispute records.
    disputes: [],
    reconciliation,
    counts: {
      pending: orders.filter((order) => order.state === "pending").length,
      paid: orders.filter((order) => order.state === "paid" || order.state === "fulfilled").length,
      refunded: orders.filter((order) => order.state === "refunded").length,
      disputed: 0,
    },
    refundPolicy:
      "A refund request needs a reason; the server computes the amount and the provider must confirm before any funds move. Only a paid order can be refunded.",
    notices: notices(
      // Mirrors the server's refund role policy; the server stays authoritative.
      ordersDto.scope.role !== "owner" && ordersDto.scope.role !== "admin"
        ? notice(
            "notice_commerce_refund_role",
            "info",
            "Read-only ledger",
            "Your role can read commerce orders but cannot request a refund; the server refuses refunds from this role.",
          )
        : undefined,
      notice(
        "notice_commerce_disputes",
        "info",
        "Disputes are not reported",
        "The commerce API exposes no dispute records. The disputed count is 0 by convention, not a measured value.",
      ),
      notice(
        "notice_commerce_refund_request",
        "warning",
        "Refunds wait for the provider",
        "Submitting a refund creates a request only. No funds are shown as returned until the payment provider confirms.",
      ),
    ),
    notes: [
      "Tenant course commerce and the SaaS subscription are separate ledgers; this screen reads the commerce ledger only.",
      "Dispute records are not exposed by the commerce API, so the disputed count stays 0.",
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
  dto: { scope: CommerceScopeDTO; cart: { id: string; status: string; items: { productId: string; title: string; quantity: number; unitAmountMinor: number; lineAmountMinor: number; currency: string }[]; subtotalMinor: number; currency: string } },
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
    scope: mapLearningScope(dto.scope, session, membership),
    // The settlement API sends no period; this is derived from the returned rows.
    period: {
      label: "Settlement ledger",
      from: dateOnly(stamps.at(0)),
      to: dateOnly(stamps.at(-1)),
    },
    metrics: [
      {
        id: "sales",
        label: "Sales",
        definition: "Server settlement summary: total captured sales.",
        value: moneyLabel(summary.saleMinor),
      },
      {
        id: "refunds",
        label: "Refunds",
        definition: "Server settlement summary: total refunded.",
        value: moneyLabel(summary.refundMinor),
      },
      {
        id: "balance",
        label: "Balance",
        definition: "Server settlement summary: sales minus refunds.",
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
      state: "pending",
      stateLabel: "Not available",
      tone: "warning",
      disabledReason:
        "Commerce export is not implemented: the API exposes settlement reads only and has no commerce export endpoint. Nothing is queued.",
    },
    emptyNote: "No settlement rows in this scope.",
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
    cells: {
      session: { text: row.title, sub: row.host, kind: "strong" },
      start: { text: dateTimeLabel(row.startAt), sub: row.timezone, kind: "text" },
      seats: { text: `${row.registered} / ${row.capacity}`, kind: "text", align: "end" },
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
        { key: "seats", label: "Registered", align: "end" },
        { key: "state", label: "State" },
        { key: "recording", label: "Recording" },
      ],
      rows,
      "No live sessions in this scope",
      "A branch filter can hide every session. Clear it or ask for a grant.",
    ),
    selected,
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
  let joinDisabledReason: string | undefined;
  if (live.state === "canceled") {
    joinDisabledReason = "This session was canceled and cannot be joined.";
  } else if (live.state === "closed") {
    joinDisabledReason = "This session has ended and cannot be joined.";
  } else if (!detail.consent.participation) {
    joinDisabledReason =
      "Participation consent has not been recorded on the server; the join-token endpoint refuses without it and this screen has no consent action.";
  } else if (live.recordingEnabled && !detail.consent.recording) {
    joinDisabledReason =
      "Recording consent is required for this session and has not been recorded, so the join-token endpoint refuses.";
  }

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
      note: detail.consent.recording
        ? "Participation and recording consent are recorded on the server. Recording consent is never preselected."
        : "Participation consent is required. Recording consent is separate and is not yet recorded for this account.",
    },
    joinDisabledReason,
    fallbackNote:
      "If media is unavailable, nothing is streamed. This build never renders a placeholder video; the room states that RTC is not connected.",
    policies: [
      "No camera or microphone is requested by this screen.",
      "Consent is a server-side gate; the join-token endpoint is refused without it.",
      "RTC is not connected in this build, so the room reports that plainly.",
    ],
    notices: notices(
      notice(
        "notice_lobby_no_rtc",
        "warning",
        "RTC not connected",
        "A join grant can be requested from the server, but this build has no media server, TURN or peer connection.",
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
      retryDisabledReason:
        "Retry is disabled: the live API exposes no recording-retry endpoint and no recording worker is connected.",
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
  snapshot: {
    participants: LiveSessionDetailDTO["participants"];
    events: LiveSessionDetailDTO["attendance"];
    minutes: { userId: string; minutes: number }[];
    joinedCount: number;
  },
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["LV-04"] {
  const minutes = new Map(snapshot.minutes.map((entry) => [entry.userId, entry.minutes]));
  const attendance = snapshot.participants.map((participant) => {
    const mins = minutes.get(participant.userId);
    return {
      id: participant.userId,
      // Display names are not part of the live session response.
      name: participant.userId,
      joinedAt: dateTimeLabel(participant.joinedAt),
      leftAt: dateTimeLabel(participant.leftAt),
      durationLabel: mins === undefined ? "—" : `${mins} min`,
      note: undefined,
    };
  });

  const history: TimelineEventVM[] = [
    ...detail.moderation.map((entry) => ({
      id: `moderation-${entry.id}`,
      actor: entry.actorId,
      action: humanize(entry.action || "moderation"),
      target: entry.targetUserId ?? undefined,
      at: dateTimeLabel(entry.createdAt),
      reason: entry.reason || undefined,
    })),
    ...snapshot.events.map((entry, index) => ({
      id: `attendance-${index}-${entry.occurredAt}`,
      actor: entry.userId,
      action: humanize(entry.kind || "attendance"),
      at: dateTimeLabel(entry.occurredAt),
    })),
  ];

  return {
    scope: mapLearningScope(detail.scope, session, membership),
    session: {
      id: detail.session.id,
      title: detail.session.title,
      // Only an actually started session has a start timestamp.
      startedAt: detail.session.startedAt ?? "—",
    },
    attendance,
    counts: {
      joined: snapshot.joinedCount,
      // The API reports no roster, so an absence count cannot be derived.
      absent: 0,
      // No correction record exists in the API.
      corrected: 0,
    },
    correctionPolicy:
      "The live API records presence events but exposes no endpoint to amend attendance minutes, so a correction cannot be saved from this screen.",
    recording: reviewRecording(detail.recording),
    history,
    notices: notices(
      notice(
        "notice_review_no_correction",
        "warning",
        "Attendance correction is not available",
        "The API has no attendance-correction endpoint. The form records nothing and the original rows stay unchanged. Absence and corrected counts are not reported.",
      ),
    ),
    notes: [
      "Absence is not reported by the API; the absent count is 0 by convention and is not evidence.",
      "A correction would need a server endpoint and an append-only history; neither exists today.",
    ],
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

export const loaders: ScreenLoaderMap = {
  "CO-01": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await commerceApi.storefront(membership.slug);
      return mapStorefront(dto, session, membership, requestedId(query));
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
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const [orders, settlements] = await Promise.all([
        commerceApi.orders(membership.slug, { tenant: true }),
        commerceApi.settlements(membership.slug),
      ]);
      return mapCommerceOps(orders, settlements, session, membership);
    }, "Commerce orders could not be loaded."),

  "CO-06": (query) =>
    withSession(async () => {
      const session = await requireSession();
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await commerceApi.settlements(membership.slug);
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
  /**
   * Creates a pending order. The payment provider is a server concern and is
   * not selected yet, so the message never claims a charge.
   */
  submitCheckout: async (input) => {
    const listingId = input.listingId.trim();
    const quoteId = input.quoteId.trim();
    if (!listingId || !quoteId) {
      return {
        status: "validation_error",
        message: "A cart line and the server cart id are required before checkout.",
        fields: ["listingId", "quoteId"],
      };
    }
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session);
      const idempotencyKey = `${quoteId}:${listingId}`.slice(0, 128);
      const result = await commerceApi.checkout(membership.slug, { idempotencyKey, provider: "" });
      const paymentState = result.payment?.status ? ` (payment intent: ${result.payment.status})` : "";
      return {
        status: "queued",
        message: `${result.reused ? "Existing pending order" : "Pending order"} ${result.order.id} is awaiting the payment gateway${paymentState}. No money has been charged and no payment is confirmed.`,
      };
    } catch (error) {
      return actionFailure(error, "The checkout could not be recorded.");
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
      const membership = pickMembership(session);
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

  /**
   * Records a refund *request*. The server computes the amount and the provider
   * must confirm; this action never reports funds as returned.
   */
  requestRefund: async (input) => {
    const orderId = input.orderId.trim();
    const reason = input.reason.trim();
    if (!orderId) {
      return { status: "validation_error", message: "Choose an order to refund.", fields: ["orderId"] };
    }
    if (!reason) {
      return { status: "validation_error", message: "A refund reason is required.", fields: ["reason"] };
    }
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session);
      await commerceApi.refund(membership.slug, orderId, { reason });
      return {
        status: "recorded",
        message:
          "The refund request was recorded. No funds are shown as returned until the payment provider confirms the refund.",
      };
    } catch (error) {
      return actionFailure(error, "The refund request could not be recorded.");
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
