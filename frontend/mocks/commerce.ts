import { PortError } from "@/lib/api/errors";
import type {
  CheckoutPayload,
  CommerceOpsPayload,
  CommerceOrderVM,
  CommerceReportPayload,
  LearningScopeVM,
  ListingManagerPayload,
  MoneyVM,
  MyOrdersPayload,
  PresetKey,
  RoleKey,
  StorefrontPayload,
  TenantLifecycle,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

export const COMMERCE_FIXTURE_MARKER = "SYNTHETIC_FE09_FIXTURE";
export const COMMERCE_NOW = "2026-12-03T09:00:00+07:00";
export const COMMERCE_NOW_MS = Date.parse(COMMERCE_NOW);
export const QUOTE_EXPIRY = "2026-12-03T08:45:00+07:00";
export const REQUOTE_EXPIRY = "2026-12-03T09:45:00+07:00";
export const QUOTE_EXPIRY_MS = Date.parse(QUOTE_EXPIRY);

export interface CommerceContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  actor: string;
  activeBranchId: string | "all";
  lifecycle: TenantLifecycle;
  preset: PresetKey;
  branchLabel: string;
  roleLabel: string;
}

export interface CommerceState {
  paidOrders: Record<string, true>;
  refunds: Record<string, string>;
  reQuoted: boolean;
  listingPrices: Record<string, number>;
  exported: boolean;
}

export function createCommerceState(): CommerceState {
  return { paidOrders: {}, refunds: {}, reQuoted: false, listingPrices: {}, exported: false };
}

const COMMERCE_ROLES: Record<string, RoleKey[]> = {
  "CO-01": ["owner", "admin", "branch_admin", "instructor", "learner"],
  "CO-02": ["owner", "admin", "branch_admin", "instructor", "learner", "finance"],
  "CO-03": ["owner", "admin", "branch_admin", "instructor", "learner", "finance"],
  "CO-04": ["owner", "admin"],
  "CO-05": ["owner", "admin", "finance"],
  "CO-06": ["owner", "admin", "finance"],
};

export function assertCommerceAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = COMMERCE_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This commerce area requires a buyer, finance or administrator grant.");
  }
}

function scopeOf(ctx: CommerceContextInput): LearningScopeVM {
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.preset,
    lifecycle: ctx.lifecycle,
    roleLabel: ctx.roleLabel,
    branchLabel: ctx.branchLabel,
    branchScope: ctx.activeBranchId === "all" ? "all" : "single",
    grants: {
      author: false,
      publish: false,
      offerings: false,
      enrollments: false,
      questionBank: false,
      assessments: false,
      assignments: false,
      evaluation: false,
      grades: false,
      gradesPublish: false,
      calendar: false,
      media: false,
      certificates: false,
      teach: false,
    },
  };
}

/** Integer minor units only — no floating-point money. */
function money(amount: number): MoneyVM {
  const formatted = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(
    amount,
  );
  return { amount, currency: "IDR", label: formatted };
}

function isNusantara(ctx: CommerceContextInput): boolean {
  return ctx.tenant.slug === "nusantara";
}

interface ListingSeed {
  id: string;
  title: string;
  summary: string;
  priceMinor: number;
  visibility: "public" | "restricted";
  refundPolicy: string;
  state: "draft" | "active" | "ended";
}

function listingSeeds(ctx: CommerceContextInput): ListingSeed[] {
  if (isNusantara(ctx)) {
    return [
      {
        id: "lst_data",
        title: "Data literacy basics",
        summary: "Public, free introductory course with no prerequisite.",
        priceMinor: 0,
        visibility: "public",
        refundPolicy: "Free course — nothing to refund.",
        state: "active",
      },
      {
        id: "lst_facilitation",
        title: "Facilitation clinic",
        summary: "Private cohort; enrollment requires an invitation and an entitlement.",
        priceMinor: 450_000,
        visibility: "restricted",
        refundPolicy: "Refundable up to 7 days before the start date.",
        state: "active",
      },
      {
        id: "lst_advanced",
        title: "Advanced algebra",
        summary: "Public listing; access requires a completed purchase.",
        priceMinor: 750_000,
        visibility: "public",
        refundPolicy: "Refundable up to 14 days before the start; 50% after that.",
        state: "active",
      },
    ];
  }
  return [
    {
      id: "lst_tenant_core",
      title: "Core workshop",
      summary: "Public listing for this tenant.",
      priceMinor: 300_000,
      visibility: "public",
      refundPolicy: "Refundable up to 7 days before the start.",
      state: "active",
    },
  ];
}

export function buildStorefront(ctx: CommerceContextInput, query?: { id?: string }): StorefrontPayload {
  const canBuy = ctx.roles.some((role) => ["learner", "owner", "admin", "branch_admin", "instructor"].includes(role));
  const listings = listingSeeds(ctx).map((seed) => {
    const restricted = seed.visibility === "restricted";
    return {
      id: seed.id,
      title: seed.title,
      summary: seed.summary,
      price: money(seed.priceMinor),
      visibility: seed.visibility,
      visibilityLabel: restricted ? "Restricted · invitation" : "Public",
      seller: ctx.tenant.name,
      refundPolicy: seed.refundPolicy,
      entitlementRequired: restricted,
      actionDisabledReason: !canBuy
        ? "Your role can browse the storefront but not purchase."
        : restricted
          ? "This listing needs an invitation and an entitlement before it can be purchased."
          : undefined,
      tone: restricted ? ("warning" as const) : ("success" as const),
    };
  });
  return {
    scope: scopeOf(ctx),
    listings,
    selected: listings.find((listing) => listing.id === query?.id) ?? listings[0] ?? null,
    policies: [
      "Price and visibility are separate fields; a public listing does not grant access.",
      "No payment provider is connected. Checkout never confirms a payment.",
      "A restricted listing requires an entitlement that this demo cannot issue.",
    ],
    notices: [
      {
        id: "notice_storefront_synthetic",
        tone: "info",
        title: "No payment is taken",
        description: "Prices are synthetic. No card is charged and no payment provider is contacted.",
      },
    ],
    notes: ["Amounts are integer rupiah; no floating-point arithmetic is used."],
  };
}

export function buildCheckout(ctx: CommerceContextInput, state: CommerceState, query?: { id?: string }): CheckoutPayload {
  const listings = listingSeeds(ctx);
  const listing =
    listings.find((entry) => entry.id === query?.id) ??
    listings.find((entry) => entry.visibility === "public" && entry.priceMinor > 0) ??
    listings[0]!;
  const unit = state.listingPrices[listing.id] ?? listing.priceMinor;
  const total = unit;
  const expired = !state.reQuoted && COMMERCE_NOW_MS >= QUOTE_EXPIRY_MS;
  const stateLabel = expired ? "Expired" : "Quote ready";
  const tone = expired ? ("warning" as const) : ("info" as const);
  return {
    scope: scopeOf(ctx),
    cart: [
      {
        listingId: listing.id,
        title: listing.title,
        quantity: 1,
        unitPrice: money(unit),
        lineTotal: money(total),
      },
    ],
    quote: {
      id: state.reQuoted ? "quote_2" : "quote_1",
      revision: state.reQuoted ? "demo-cart-revision-2" : "demo-cart-revision-1",
      state: expired ? "expired" : "quote",
      stateLabel,
      tone,
      expiresAt: state.reQuoted ? REQUOTE_EXPIRY : QUOTE_EXPIRY,
      subtotal: money(total),
      tax: money(0),
      total: money(total),
      expired,
    },
    reservation: null,
    payment: {
      state: expired ? "expired" : "not_started",
      stateLabel: expired ? "Quote expired" : "Not started",
      note: expired
        ? "This quote has expired. Request a fresh quote before paying; nothing was charged."
        : "Checkout ends pending. No payment is confirmed by this screen.",
      disabledReason: expired
        ? "The quote expired. Request a fresh quote first."
        : listing.visibility === "restricted"
          ? "This restricted listing needs an entitlement that this demo cannot grant."
          : undefined,
    },
    requirements: [
      "A valid, unexpired quote",
      "One cart line, quantity 1",
      listing.visibility === "restricted" ? "An entitlement for this restricted listing — not granted in this demo" : "A public listing needs no entitlement",
      "A payment provider — not connected in this demo",
    ],
    policies: [
      "Checkout never returns paid; the result is always pending.",
      "Duplicate checkout of the same quote is blocked.",
      "No card number, CVV or payment token is stored anywhere.",
    ],
    notices: [
      {
        id: "notice_checkout_synthetic",
        tone: "info",
        title: "Payment is not connected",
        description: "No card field exists in this demo. Submitting a checkout records a pending intent only.",
      },
    ],
    notes: ["An expired quote must be re-quoted; the total is recalculated server-side."],
  };
}

function orderSeeds(ctx: CommerceContextInput, state: CommerceState): CommerceOrderVM[] {
  const listings = listingSeeds(ctx);
  const advanced = listings.find((listing) => listing.priceMinor > 0) ?? listings[0]!;
  const base: CommerceOrderVM[] = [
    {
      id: "ord_001",
      listingTitle: advanced.title,
      state: state.paidOrders.ord_001 ? "paid" : "paid",
      stateLabel: state.paidOrders.ord_001 ? "Paid" : "Paid",
      tone: "success",
      total: money(state.listingPrices[advanced.id] ?? advanced.priceMinor),
      placedAt: "2026-11-30 10:12",
      receiptRef: "rcpt_001",
    },
    {
      id: "ord_002",
      listingTitle: listings[0]!.title,
      state: "pending",
      stateLabel: "Pending payment",
      tone: "warning",
      total: money(0),
      placedAt: "2026-12-02 08:40",
      receiptRef: null,
    },
    {
      id: "ord_003",
      listingTitle: listings[1]?.title ?? advanced.title,
      state: "refunded",
      stateLabel: "Refunded",
      tone: "neutral",
      total: money(listings[1]?.priceMinor ?? 450_000),
      placedAt: "2026-11-14 14:02",
      receiptRef: "rcpt_003",
      refundReason: state.refunds.ord_003 ?? "Cohort rescheduled by the provider.",
    },
  ];
  return base.map((order) =>
    state.refunds[order.id] && order.state !== "refunded"
      ? { ...order, state: "refunded", stateLabel: "Refunded", tone: "neutral", refundReason: state.refunds[order.id] }
      : order,
  );
}

export function buildMyOrders(ctx: CommerceContextInput, state: CommerceState): MyOrdersPayload {
  const orders = orderSeeds(ctx, state);
  const rows = orders.map((order) => ({
    id: order.id,
    cells: {
      order: { text: order.listingTitle, sub: order.id, kind: "strong" as const },
      placed: { text: order.placedAt, kind: "text" as const },
      total: { text: order.total.label, kind: "mono" as const, align: "end" as const },
      state: { text: order.stateLabel, kind: "badge" as const, tone: order.tone },
      receipt: { text: order.receiptRef ?? "—", kind: "text" as const },
    },
  }));
  return {
    scope: scopeOf(ctx),
    orders,
    table: {
      caption: "My orders",
      columns: [
        { key: "order", label: "Order", sortable: true, priority: "primary" },
        { key: "placed", label: "Placed" },
        { key: "total", label: "Total", align: "end" },
        { key: "state", label: "State" },
        { key: "receipt", label: "Receipt" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: 20,
      emptyTitle: "No orders yet",
      emptyDescription: "An empty order history is a real result; nothing is filled in.",
    },
    receiptNote: "A receipt reference exists only after the server records a payment. This demo never confirms one.",
    emptyNote: "You have no orders in this workspace.",
    notices: [],
    notes: ["A refund keeps the original order row and adds a ledger entry."],
  };
}

export function buildListings(ctx: CommerceContextInput, state: CommerceState): ListingManagerPayload {
  const listings = listingSeeds(ctx).map((seed) => ({
    id: seed.id,
    title: seed.title,
    state: seed.state,
    stateLabel: seed.state === "active" ? "Active" : seed.state === "draft" ? "Draft" : "Ended",
    tone: seed.state === "active" ? ("success" as const) : seed.state === "draft" ? ("neutral" as const) : ("warning" as const),
    price: money(state.listingPrices[seed.id] ?? seed.priceMinor),
    channel: seed.visibility,
    channelLabel: seed.visibility === "public" ? "Public storefront" : "Restricted channel",
    discountNote: seed.id === "lst_advanced" ? "10% early-bird until 2026-12-20" : null,
  }));
  const canManage = ctx.roles.some((role) => ["owner", "admin"].includes(role));
  const rows = listings.map((listing) => ({
    id: listing.id,
    cells: {
      listing: { text: listing.title, kind: "strong" as const },
      state: { text: listing.stateLabel, kind: "badge" as const, tone: listing.tone },
      price: { text: listing.price.label, kind: "mono" as const, align: "end" as const },
      channel: { text: listing.channelLabel, kind: "text" as const },
      discount: { text: listing.discountNote ?? "—", kind: "text" as const },
    },
  }));
  return {
    scope: scopeOf(ctx),
    listings,
    table: {
      caption: "Listings",
      columns: [
        { key: "listing", label: "Listing", sortable: true, priority: "primary" },
        { key: "state", label: "State" },
        { key: "price", label: "Price", align: "end" },
        { key: "channel", label: "Channel" },
        { key: "discount", label: "Discount" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: 20,
      emptyTitle: "No listings",
      emptyDescription: "Create a listing to start selling.",
    },
    selected: listings[0] ?? null,
    saveDisabledReason: canManage ? undefined : "Only an owner or administrator can change a listing price.",
    policy:
      "A price change on an active listing needs a reason of at least 8 characters and is recorded. Visibility is not access.",
    notices: [],
    notes: ["A discount window is configuration, not a hardcoded constant."],
  };
}

export function buildOps(ctx: CommerceContextInput, state: CommerceState): CommerceOpsPayload {
  const orders = orderSeeds(ctx, state);
  const rows = orders.map((order) => ({
    id: order.id,
    cells: {
      order: { text: order.id, sub: order.listingTitle, kind: "strong" as const },
      total: { text: order.total.label, kind: "mono" as const, align: "end" as const },
      state: { text: order.stateLabel, kind: "badge" as const, tone: order.tone },
      refund: { text: order.refundReason ?? "—", kind: "text" as const },
    },
  }));
  return {
    scope: scopeOf(ctx),
    orders,
    table: {
      caption: "Commerce orders",
      columns: [
        { key: "order", label: "Order", sortable: true, priority: "primary" },
        { key: "total", label: "Total", align: "end" },
        { key: "state", label: "State" },
        { key: "refund", label: "Refund reason" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: 20,
      emptyTitle: "No commerce orders",
      emptyDescription: "Nothing has been sold in this scope.",
    },
    disputes: [
      { id: "dsp_1", orderId: "ord_003", state: "resolved", stateLabel: "Resolved", tone: "success", note: "Refund issued after the cohort moved." },
      { id: "dsp_2", orderId: "ord_002", state: "open", stateLabel: "Open", tone: "warning", note: "Buyer reports a double submission; no charge exists." },
    ],
    reconciliation: [
      { id: "rec_1", ledger: "commerce", label: "Commerce · ord_001", amount: money(750_000), state: "matched", tone: "success" },
      { id: "rec_2", ledger: "commerce", label: "Commerce · ord_003 refund", amount: money(450_000), state: "refunded", tone: "neutral" },
      ...Object.entries(state.refunds).map(([orderId, reason], index) => {
        const order = orders.find((entry) => entry.id === orderId);
        return {
          id: `rec_refund_${index}`,
          ledger: "commerce" as const,
          label: `Commerce · ${orderId} refund`,
          amount: order?.total ?? money(0),
          state: "refunded",
          tone: "neutral" as const,
          reason,
        };
      }),
      { id: "rec_3", ledger: "saas", label: "SaaS subscription · November", amount: money(2_400_000), state: "invoiced", tone: "info" },
    ],
    reconciliationStatus: "ready",
    counts: {
      pending: orders.filter((order) => order.state === "pending").length,
      paid: orders.filter((order) => order.state === "paid" || order.state === "fulfilled").length,
      refunded: orders.filter((order) => order.state === "refunded").length,
      disputed: 2,
    },
    refundPolicy:
      "A refund needs a reason of at least 8 characters. It adds a ledger entry and never mutates the original order row. Commerce and SaaS ledgers stay separate.",
    notices: [
      {
        id: "notice_ops_synthetic",
        tone: "info",
        title: "Separate ledgers",
        description: "Tenant course commerce is a different ledger from the SaaS subscription. They are never merged.",
      },
    ],
    notes: ["No card data, payout or tax filing is produced."],
  };
}

export function buildReport(ctx: CommerceContextInput, state: CommerceState): CommerceReportPayload {
  const orders = orderSeeds(ctx, state);
  const gross = orders.reduce((sum, order) => sum + order.total.amount, 0);
  const refunded = orders.filter((order) => order.state === "refunded").reduce((sum, order) => sum + order.total.amount, 0);
  return {
    scope: scopeOf(ctx),
    period: { label: "Last 30 days", from: "2026-11-03", to: "2026-12-03" },
    metrics: [
      { id: "gross", label: "Gross sales", definition: "Sum of order totals before refunds.", value: money(gross).label },
      { id: "refunded", label: "Refunded", definition: "Sum of refunded order totals.", value: money(refunded).label },
      { id: "net", label: "Net", definition: "Gross minus refunded.", value: money(gross - refunded).label },
      { id: "orders", label: "Orders", definition: "Count of orders in the period.", value: `${orders.length}` },
    ],
    export: {
      state: state.exported ? "pending" : "pending",
      stateLabel: "Queued",
      tone: "info",
      description:
        "Export is a queued job. No worker is connected, so no file is produced; the job stays queued rather than faking a download.",
    },
    emptyNote: "No sales in this period.",
    notices: [],
    notes: ["Every metric states its definition and the period it covers."],
  };
}