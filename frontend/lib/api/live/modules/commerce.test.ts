import { afterEach, describe, expect, it, vi } from "vitest";
import { translate } from "@/lib/i18n/messages";

/**
 * Live adapter tests for Commerce + Live (CO-01..06, LV-01..05).
 *
 * These import the *live* modules directly (never the demo runtime) and stub
 * `fetch` with payloads copied from the Go handler contracts. They prove four
 * things per screen:
 *  1. the adapter calls the documented API path;
 *  2. the mapped view model carries the server's values;
 *  3. a field the API did not send is rendered as a dash or an honest note;
 *  4. the provider-gated buttons report the real state (pending, request-only,
 *     RTC not connected) instead of inventing a charge, refund or stream.
 */

const TOKEN = "test-token";

interface Call {
  path: string;
  search: string;
  method: string;
  body: string | null;
  auth: string | null;
}

interface Route {
  match: (path: string) => boolean;
  method?: string;
  body: unknown;
  status?: number;
}

function stubApi(routes: Route[]): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const method = (init?.method ?? "GET").toUpperCase();
    const headers = new Headers(init?.headers);
    calls.push({
      path: url.pathname,
      search: url.search,
      method,
      body: typeof init?.body === "string" ? init.body : null,
      auth: headers.get("Authorization"),
    });
    const route = routes.find(
      (candidate) => candidate.match(url.pathname) && (!candidate.method || candidate.method === method),
    );
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), {
        status: 404,
      });
    }
    if (route.status && route.status >= 400) {
      return new Response(JSON.stringify(route.body), { status: route.status });
    }
    return new Response(JSON.stringify({ data: route.body }), { status: route.status ?? 200 });
  });
  return calls;
}

const ME = {
  user: { id: "u1", email: "owner@nusantara.test", displayName: "Rani Prameswari", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

function workspace(role: string) {
  return {
    memberships: [
      {
        tenantId: "t1",
        tenantName: "Nusantara Academy",
        slug: "nusantara",
        preset: "creator",
        lifecycle: "active",
        planName: "Growth",
        role,
        modes: ["manage", "teach", "learn"],
        modules: ["commerce", "live"],
        unreadNotifications: 0,
        joinedAt: "2026-01-01T00:00:00Z",
      },
    ],
    invitations: [],
    canCreate: true,
  };
}

const BRANCHES = {
  tenantSlug: "nusantara",
  branches: [
    { id: "b1", code: "MAIN", name: "Main Campus", status: "active", timeZone: "Asia/Jakarta", address: "" },
  ],
};

const SCOPE = {
  tenantName: "Nusantara Academy",
  slug: "nusantara",
  preset: "creator",
  lifecycle: "active",
  role: "owner",
};

const ZERO_UUID = "00000000-0000-0000-0000-000000000000";

const STOREFRONT = {
  tenant: { slug: "nusantara", name: "Nusantara Academy" },
  products: [
    {
      id: "prod1",
      offeringId: ZERO_UUID,
      slug: "data-literacy",
      title: "Data literacy",
      description: "A public introductory course.",
      status: "active",
      price: { amountMinor: 450_000, currency: "IDR" },
      createdAt: "2026-11-01T00:00:00Z",
      updatedAt: "2026-11-02T00:00:00Z",
    },
    {
      id: "prod2",
      offeringId: ZERO_UUID,
      slug: "free-intro",
      title: "Free intro",
      description: "",
      status: "active",
      price: null,
      createdAt: "2026-11-03T00:00:00Z",
      updatedAt: "2026-11-04T00:00:00Z",
    },
  ],
};

const PRODUCTS = {
  scope: SCOPE,
  products: [
    {
      id: "prod1",
      offeringId: ZERO_UUID,
      slug: "data-literacy",
      title: "Data literacy",
      description: "A public introductory course.",
      status: "active",
      price: { amountMinor: 450_000, currency: "IDR" },
      createdAt: "2026-11-01T00:00:00Z",
      updatedAt: "2026-11-02T00:00:00Z",
    },
    {
      id: "prod2",
      offeringId: ZERO_UUID,
      slug: "free-intro",
      title: "Free intro",
      description: "",
      status: "draft",
      price: null,
      createdAt: "2026-11-03T00:00:00Z",
      updatedAt: "2026-11-04T00:00:00Z",
    },
    {
      id: "prod3",
      offeringId: ZERO_UUID,
      slug: "old-course",
      title: "Retired course",
      description: "No longer sold.",
      status: "archived",
      price: { amountMinor: 300_000, currency: "IDR" },
      createdAt: "2026-10-01T00:00:00Z",
      updatedAt: "2026-10-02T00:00:00Z",
    },
  ],
};

const UPDATED_PRODUCT = {
  scope: SCOPE,
  product: {
    ...PRODUCTS.products[0],
    price: { amountMinor: 500_000, currency: "IDR" },
    updatedAt: "2026-12-07T00:00:00Z",
  },
};

const CART_REVISION = "a".repeat(64);

const CART = {
  scope: SCOPE,
  cart: {
    id: "cart-1",
    status: "open",
    revision: CART_REVISION,
    items: [
      {
        id: "ci1",
        productId: "prod1",
        offeringId: ZERO_UUID,
        title: "Data literacy",
        quantity: 1,
        unitAmountMinor: 450_000,
        lineAmountMinor: 450_000,
        currency: "IDR",
      },
    ],
    subtotalMinor: 450_000,
    currency: "IDR",
  },
};

const EMPTY_CART = {
  scope: SCOPE,
  cart: { id: "", status: "", revision: "", items: [], subtotalMinor: 0, currency: "" },
};

const ORDERS = {
  scope: SCOPE,
  orders: [
    {
      id: "ord1",
      userId: "u1",
      status: "paid",
      currency: "IDR",
      totalMinor: 750_000,
      items: [
        {
          id: "oi1",
          productId: "prod1",
          offeringId: ZERO_UUID,
          title: "Advanced algebra",
          quantity: 1,
          unitAmountMinor: 750_000,
          lineAmountMinor: 750_000,
        },
      ],
      refundQuote: { paymentId: "pay1", amountMinor: 750_000, currency: "IDR", simulated: true },
      payment: {
        provider: "local-stub",
        intentId: "intent1",
        status: "succeeded",
        amountMinor: 750_000,
        currency: "IDR",
      },
      createdAt: "2026-11-30T03:00:00Z",
      updatedAt: "2026-11-30T03:05:00Z",
      paidAt: "2026-11-30T03:05:00Z",
      fulfilledAt: null,
      canceledAt: null,
    },
    {
      id: "ord2",
      userId: "u1",
      status: "partially_refunded",
      currency: "IDR",
      totalMinor: 450_000,
      items: [],
      payment: null,
      createdAt: "2026-11-14T07:02:00Z",
      updatedAt: "2026-11-20T08:00:00Z",
      paidAt: "2026-11-14T07:05:00Z",
      fulfilledAt: null,
      canceledAt: null,
    },
  ],
};

const EMPTY_SETTLEMENTS = {
  scope: SCOPE,
  settlements: [],
  summary: { currency: "", saleMinor: 0, refundMinor: 0, balanceMinor: 0, settlementRows: 0 },
};

const SETTLEMENTS = {
  scope: SCOPE,
  settlements: [
    {
      id: "st1",
      orderId: "ord1",
      paymentId: "pay1",
      refundId: null,
      kind: "sale",
      reference: "sale ord1",
      amountMinor: 750_000,
      currency: "IDR",
      createdAt: "2026-11-30T03:00:00Z",
    },
    {
      id: "st2",
      orderId: "ord2",
      paymentId: "pay2",
      refundId: "rf1",
      kind: "refund",
      reference: "refund ord2",
      amountMinor: -450_000,
      currency: "IDR",
      createdAt: "2026-12-01T04:00:00Z",
    },
  ],
  summary: {
    currency: "IDR",
    saleMinor: 750_000,
    refundMinor: 450_000,
    balanceMinor: 300_000,
    settlementRows: 2,
  },
};

const SESSION_LIVE = {
  id: "sess1",
  title: "Algebra live",
  description: "",
  state: "live",
  startAt: "2026-12-04T12:00:00Z",
  endAt: "2026-12-04T13:00:00Z",
  timezone: "Asia/Jakarta",
  capacity: 30,
  joinedCount: 12,
  recordingEnabled: false,
  hostUserId: "u-host",
  branchId: "b1",
  offeringId: null,
  startedAt: "2026-12-04T12:00:00Z",
  endedAt: null,
  canceledAt: null,
};

const SESSIONS = {
  scope: SCOPE,
  serverTime: "2026-12-04T12:30:00Z",
  sessions: [
    SESSION_LIVE,
    {
      ...SESSION_LIVE,
      id: "sess2",
      title: "Science walkthrough",
      state: "closed",
      capacity: 0,
      joinedCount: 0,
      recordingEnabled: true,
      branchId: null,
      startedAt: null,
      endedAt: "2026-11-28T13:00:00Z",
    },
    {
      ...SESSION_LIVE,
      id: "sess3",
      title: "Onboarding Q&A",
      state: "canceled",
      joinedCount: 0,
      canceledAt: "2026-12-02T08:00:00Z",
      cancelReason: "Host unavailable",
    },
  ],
};

function sessionDetail(overrides: Record<string, unknown> = {}) {
  return {
    scope: SCOPE,
    session: SESSION_LIVE,
    isHost: true,
    consent: { participation: true, recording: false },
    recording: null,
    participants: [
      {
        userId: "u2",
        role: "participant",
        state: "joined",
        joinedAt: "2026-12-04T12:01:00Z",
        leftAt: null,
        lastSeenAt: "2026-12-04T12:30:00Z",
      },
    ],
    moderation: [
      {
        id: "m1",
        actorId: "u-host",
        targetUserId: "u2",
        action: "mute",
        reason: "Off-topic",
        createdAt: "2026-12-04T12:05:00Z",
      },
    ],
    attendance: [{ kind: "join", userId: "u2", occurredAt: "2026-12-04T12:01:00Z" }],
    serverTime: "2026-12-04T12:30:00Z",
    ...overrides,
  };
}

const ATTENDANCE = {
  scope: SCOPE,
  participants: [
    {
      userId: "u2",
      role: "participant",
      state: "left",
      joinedAt: "2026-12-04T12:01:00Z",
      leftAt: "2026-12-04T12:52:00Z",
      lastSeenAt: "2026-12-04T12:52:00Z",
    },
  ],
  events: [{ kind: "join", userId: "u2", occurredAt: "2026-12-04T12:01:00Z" }],
  minutes: [{ userId: "u2", minutes: 51 }],
  joinedCount: 1,
};

function sessionRoutes(extra: Route[] = [], role = "owner", me: typeof ME = ME): Route[] {
  return [
    { match: (path) => path.endsWith("/auth/me"), body: me },
    { match: (path) => path.endsWith("/account/workspaces"), body: workspace(role) },
    { match: (path) => path.includes("/branches"), body: BRANCHES },
    ...extra,
  ];
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("commerce live adapter — CO-01 storefront", () => {
  it("calls the anonymous catalog path and maps only server values", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([{ match: (path) => path.endsWith("/storefronts/nusantara/products"), body: STOREFRONT }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-01"]!();

    expect(calls.some((call) => call.path.endsWith("/storefronts/nusantara/products"))).toBe(true);
    const storefrontCall = calls.find((call) => call.path.endsWith("/storefronts/nusantara/products"));
    // The public catalog is anonymous: no bearer token is sent.
    expect(storefrontCall?.auth).toBeNull();
    expect(payload.scope.slug).toBe("nusantara");
    expect(payload.scope.roleLabel).toBe("Owner");
    expect(payload.listings).toHaveLength(2);
    expect(payload.listings[0]?.title).toBe("Data literacy");
    expect(payload.listings[0]?.seller).toBe("Nusantara Academy");
    expect(payload.listings[0]?.price.amount).toBe(450_000);
    expect(payload.listings[0]?.price.currency).toBe("IDR");
    expect(payload.notices[0]?.title).toBe("Payment gateway not connected");
    expect(payload.notices[0]?.description).toContain("no money is charged");
  });

  it("renders a missing price and refund policy honestly", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([{ match: (path) => path.endsWith("/storefronts/nusantara/products"), body: STOREFRONT }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-01"]!();

    const noPrice = payload.listings.find((listing) => listing.id === "prod2");
    expect(noPrice?.price.label).toBe("—");
    expect(noPrice?.refundPolicy).toContain("not published");
    expect(noPrice?.actionDisabledReason).toContain("no payment provider");
  });

  it("selects a listing by its public slug", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([{ match: (path) => path.endsWith("/storefronts/nusantara/products"), body: STOREFRONT }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-01"]!({ id: "free-intro" });

    expect(payload.selected?.id).toBe("prod2");
  });

  it("fails closed without a session instead of returning a fixture", async () => {
    const calls = stubApi(sessionRoutes([{ match: (path) => path.endsWith("/storefronts/nusantara/products"), body: STOREFRONT }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    await expect(loaders["CO-01"]!()).rejects.toMatchObject({ code: "unavailable" });
    expect(calls).toHaveLength(0);
  });

  it("reads the public catalog anonymously by slug without a session", async () => {
    const calls = stubApi([
      { match: (path) => path.endsWith("/storefronts/nusantara/products"), body: STOREFRONT },
    ]);

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-01"]!({ tenantSlug: "nusantara" });

    expect(calls).toHaveLength(1);
    expect(calls[0]?.auth).toBeNull();
    expect(payload.scope).toMatchObject({
      tenantName: "Nusantara Academy",
      slug: "nusantara",
      roleLabel: "Visitor",
      branchScope: "all",
    });
    expect(payload.scope.grants.author).toBe(false);
    expect(payload.listings).toHaveLength(2);
  });

  it("signed-in non-member slug also uses the visitor scope", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([
      { match: (path) => path.endsWith("/storefronts/other/products"), body: STOREFRONT },
    ]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-01"]!({ tenantSlug: "other" });
    expect(payload.scope.roleLabel).toBe("Visitor");
  });
});

describe("commerce live adapter — CO-02 checkout", () => {
  it("maps the server cart and states that payment awaits the gateway", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/cart"), body: CART }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-02"]!();

    expect(calls.some((call) => call.path.endsWith("/tenants/nusantara/commerce/cart"))).toBe(true);
    expect(payload.cart).toHaveLength(1);
    expect(payload.cart[0]?.listingId).toBe("prod1");
    expect(payload.cart[0]?.lineTotal.amount).toBe(450_000);
    expect(payload.quote.id).toBe("cart-1");
    expect(payload.quote.revision).toBe(CART_REVISION);
    expect(payload.quote.subtotal.amount).toBe(450_000);
    expect(payload.quote.total.amount).toBe(450_000);
    expect(payload.quote.tax.label).toBe("—");
    expect(payload.payment.state).toBe("not_started");
    expect(payload.payment.stateLabel).toBe("Awaiting gateway");
    expect(payload.payment.disabledReason).toBeUndefined();
    expect(payload.payment.note).toContain("no money is charged");
  });

  it("disables submit when the server has no open cart", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/cart"), body: EMPTY_CART }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-02"]!();

    expect(payload.cart).toHaveLength(0);
    expect(payload.quote.expiresAt).toBe("—");
    expect(payload.payment.disabledReason).toContain("cart is empty");
  });
});

describe("commerce live adapter — CO-03 my orders", () => {
  it("maps orders and keeps a partial refund labelled correctly", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/orders"), body: ORDERS }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-03"]!();

    const orderCall = calls.find((call) => call.path.endsWith("/tenants/nusantara/commerce/orders"));
    expect(orderCall?.method).toBe("GET");
    expect(orderCall?.search).toBe("");
    expect(orderCall?.auth).toBe(`Bearer ${TOKEN}`);
    expect(payload.orders).toHaveLength(2);
    expect(payload.orders[0]?.listingTitle).toBe("Advanced algebra");
    expect(payload.orders[0]?.state).toBe("paid");
    expect(payload.orders[0]?.total.amount).toBe(750_000);
    // partially_refunded cannot be expressed by the web union; the label carries the truth.
    expect(payload.orders[1]?.state).toBe("refunded");
    expect(payload.orders[1]?.stateLabel).toBe("Partially refunded");
    // No item title was sent, so nothing is invented.
    expect(payload.orders[1]?.listingTitle).toBe("—");
    // No receipt reference exists in the API.
    expect(payload.orders[0]?.receiptRef).toBeNull();
    expect(payload.table.rows).toHaveLength(2);
    expect(payload.table.rows[0]?.cells.receipt?.text).toBe("—");
    expect(payload.receiptNote).toContain("does not expose one");
  });

  it("surfaces a server denial as a typed error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/commerce/orders"),
          body: { error: { code: "forbidden", message: "Module not entitled" } },
          status: 403,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    await expect(loaders["CO-03"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("commerce live adapter — CO-04 listings", () => {
  it("maps catalog states and an unpublished price without inventing one", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/products"), body: PRODUCTS }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-04"]!();

    expect(calls.some((call) => call.path.endsWith("/tenants/nusantara/commerce/products"))).toBe(true);
    expect(payload.listings).toHaveLength(3);
    expect(payload.listings[0]?.state).toBe("active");
    expect(payload.listings[1]?.state).toBe("draft");
    expect(payload.listings[1]?.price.label).toBe("—");
    expect(payload.listings[2]?.state).toBe("ended");
    expect(payload.listings[2]?.stateLabel).toBe("Archived");
    expect(payload.selected?.id).toBe("prod1");
    expect(payload.saveDisabledReason).toBeUndefined();
    expect(payload.notes.join(" ")).toContain("no field for a price-change reason");
  });

  it("disables the save control for a role the server will refuse", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const instructorScope = { ...PRODUCTS, scope: { ...SCOPE, role: "instructor" } };
    stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/products"), body: instructorScope }], "instructor"));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-04"]!();

    expect(payload.saveDisabledReason).toContain("owner or administrator");
  });
});

describe("commerce live adapter — CO-05 commerce ops", () => {
  it("reads tenant orders plus the settlement ledger and does not recompute money", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { match: (path) => path.endsWith("/commerce/orders"), body: ORDERS },
        { match: (path) => path.endsWith("/commerce/settlements"), body: SETTLEMENTS },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-05"]!();

    const orderCall = calls.find((call) => call.path.endsWith("/tenants/nusantara/commerce/orders"));
    expect(orderCall?.search).toBe("?scope=tenant");
    const settlementCall = calls.find((call) => call.path.endsWith("/tenants/nusantara/commerce/settlements"));
    expect(settlementCall?.search).toBe("?limit=50");
    expect(payload.orders).toHaveLength(2);
    // 1 paid + 1 partially refunded, from the server rows: a partial refund
    // is not a completed refund.
    expect(payload.counts.pending).toBe(0);
    expect(payload.counts.paid).toBe(1);
    expect(payload.counts.partiallyRefunded).toBe(1);
    expect(payload.counts.refunded).toBe(0);
    expect(payload.disputesUnavailable).toBe(true);
    expect(payload.counts.disputed).toBeUndefined();
    expect(payload.reconciliationStatus).toBe("ready");
    expect(payload.refundQuotes).toEqual({
      ord1: { paymentId: "pay1", amount: expect.objectContaining({ amount: 750_000 }), simulated: true },
    });
    // Two ledger rows plus the server balance summary.
    expect(payload.reconciliation).toHaveLength(3);
    expect(payload.reconciliation[0]?.amount.amount).toBe(750_000);
    expect(payload.reconciliation[1]).toMatchObject({
      label: "Refund", reference: "refund ord2", amount: { amount: -450_000, label: expect.stringContaining("-") },
    });
    expect(payload.reconciliation[2]?.amount.amount).toBe(300_000);
    expect(payload.reconciliation[2]?.label).toContain("server summary");
    expect(payload.refundPolicy).toContain("remaining balance of an entire order");
    expect(payload.refundPolicy).toContain("revokes its paid access");
    const labels = [payload.reconciliation[1]?.label, payload.reconciliation[2]?.label, payload.orders[1]?.stateLabel];
    expect(labels.map((label) => translate("id", label ?? ""))).toEqual([
      "Pengembalian dana", "Saldo perdagangan (ringkasan server)", "Dana dikembalikan sebagian",
    ]);
  });

  it.each([[403, "denied"], [503, "unavailable"]] as const)(
    "preserves tenant orders when the ledger returns %i",
    async (status, reconciliationStatus) => {
      window.localStorage.setItem("lms.session.token", TOKEN);
      const role = status === 403 ? "finance" : "owner";
      stubApi(sessionRoutes([
        {
          match: (path) => path.endsWith("/commerce/orders"),
          body: { ...ORDERS, scope: { ...SCOPE, role } },
        },
        { match: (path) => path.endsWith("/commerce/settlements"), body: {}, status },
      ], role));
      const { loaders } = await import("@/lib/api/live/modules/commerce");
      const payload = await loaders["CO-05"]!();
      expect(payload.orders).toHaveLength(2);
      expect(payload.reconciliationStatus).toBe(reconciliationStatus);
      expect(payload.reconciliation).toEqual([]);
      if (role === "finance") {
        expect(payload.refundQuotes).toEqual({});
        expect(payload.refundDisabledReason).toBe("Your role cannot request a refund.");
      }
    },
  );

  it("keeps an empty ledger distinct and excludes pending orders from refunds", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([
      { match: (path) => path.endsWith("/commerce/orders"), body: {
        ...ORDERS, orders: [{ ...ORDERS.orders[0], status: "pending" }],
      } },
      { match: (path) => path.endsWith("/commerce/settlements"), body: EMPTY_SETTLEMENTS },
    ]));
    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-05"]!();
    expect(payload).toMatchObject({
      reconciliationStatus: "ready", reconciliation: [], refundQuotes: {}, counts: { pending: 1 },
      refundDisabledReason: "No paid order in the returned rows can be refunded.",
    });
  });

  it("fails closed when the required tenant order read is denied", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([
      { match: (path) => path.endsWith("/commerce/orders"), body: {}, status: 403 },
    ], "learner"));
    const { loaders } = await import("@/lib/api/live/modules/commerce");
    await expect(loaders["CO-05"]!()).rejects.toMatchObject({ code: "denied" });
    expect(calls.some(({ path }) => path.endsWith("/commerce/settlements"))).toBe(false);
  });
});

describe("commerce live adapter — CO-06 sales report", () => {
  it("uses the server summary as-is and reports export as unavailable", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([{ match: (path) => path.endsWith("/commerce/settlements"), body: SETTLEMENTS }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["CO-06"]!();

    const settlementCall = calls.find((call) => call.path.endsWith("/tenants/nusantara/commerce/settlements"));
    expect(settlementCall?.search).toBe("?limit=50");
    expect(payload.metrics.find((metric) => metric.id === "balance")?.value).toContain("300");
    expect(payload.metrics.find((metric) => metric.id === "rows")?.value).toBe("2");
    expect(payload.period?.from).toBe("2026-11-30");
    expect(payload.period?.to).toBe("2026-12-01");
    expect(payload.export.state).toBe("unavailable");
    expect(payload.snapshotNote).toContain("up to the {limit} newest settlement entries");
    expect(payload.settlementLimit).toBe(50);
    expect(payload.export.disabledReason).toContain("no commerce export endpoint");
    expect(payload.notes.join(" ")).toContain("nothing is recalculated");
  });

  it("renders no dates or metrics for an authorized empty settlement read", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/settlements"), body: EMPTY_SETTLEMENTS }]));
    const { loaders } = await import("@/lib/api/live/modules/commerce");
    await expect(loaders["CO-06"]!()).resolves.toMatchObject({
      period: null, metrics: [], export: { state: "unavailable" },
    });
  });

  it.each([[401, "session_expired"], [403, "denied"]])("maps settlement HTTP %i to %s", async (status, code) => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/settlements"), body: {}, status }], "finance"));
    const { loaders } = await import("@/lib/api/live/modules/commerce");
    await expect(loaders["CO-06"]!()).rejects.toMatchObject({ code });
  });
});

describe("live adapter — LV-01 sessions", () => {
  it("maps derived states and reports unsupported fields honestly", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([{ match: (path) => path.endsWith("/live/sessions"), body: SESSIONS }]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-01"]!();

    expect(calls.some((call) => call.path.endsWith("/tenants/nusantara/live/sessions"))).toBe(true);
    expect(payload.sessions).toHaveLength(3);
    expect(payload.sessions[0]?.state).toBe("live");
    expect(payload.sessions[0]?.registered).toBe(12);
    expect(payload.sessions[0]?.capacity).toBe(30);
    expect(payload.table.columns.find(({ key }) => key === "seats")?.label).toBe("Joined / capacity");
    expect(payload.table.rows[0]?.cells.seats).toMatchObject({ text: "12 / 30" });
    expect(payload.table.rows[1]?.cells.seats).toMatchObject({ text: "{count} / Unlimited", textVars: { count: 0 } });
    // The response sends a host id, not a display name.
    expect(payload.sessions[0]?.host).toBe("—");
    expect(payload.sessions[0]?.branchLabel).toBe("Main Campus");
    // closed is surfaced as ended, with no invented recording state.
    expect(payload.sessions[1]?.state).toBe("ended");
    expect(payload.sessions[1]?.recordingLabel).toBe("Recording enabled (state not reported)");
    expect(payload.sessions[2]?.note).toBe("Host unavailable");
    expect(payload.createDisabledReason).toBeUndefined();
    expect(payload.notices[0]?.title).toBe("RTC is not connected");
  });

  it("selects the requested session and scopes the branch filter", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { match: (path) => path.endsWith("/live/sessions"), body: SESSIONS },
        { match: (path) => path.endsWith("/branches"), body: BRANCHES },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-01"]!({ id: "sess2" });

    expect(payload.selected?.id).toBe("sess2");
    expect(payload.reviewHref).toBe("/t/nusantara/live/sessions/sess2/review");
    // activeBranchId is "" in /auth/me, so no branchId filter is sent.
    const liveCall = calls.find((call) => call.path.endsWith("/live/sessions"));
    expect(liveCall?.search).toBe("");
  });

  it.each(["admin", "branch_admin", "instructor", "learner"])("derives review discoverability from the Go list role (%s)", async (role) => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([
      { match: (path) => path.endsWith("/live/sessions"), body: { ...SESSIONS, scope: { ...SCOPE, role } } },
    ]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-01"]!({ id: "sess1" });

    expect(payload.reviewHref).toBe(role === "admin" ? "/t/nusantara/live/sessions/sess1/review" : undefined);
    expect(calls.some(({ path }) => path.endsWith("/attendance"))).toBe(false);
  });

  it("has no review destination when the session list is empty", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([
      { match: (path) => path.endsWith("/live/sessions"), body: { ...SESSIONS, sessions: [] } },
    ]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-01"]!();
    expect(payload.selected).toBeNull();
    expect(payload.reviewHref).toBeUndefined();
  });
});

describe("live adapter — LV-02 lobby", () => {
  it("records consent as a server gate and never claims a device check", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { match: (path) => path.endsWith("/live/sessions/sess1"), body: sessionDetail() },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-02"]!({ id: "sess1" });

    expect(calls.some((call) => call.path.endsWith("/tenants/nusantara/live/sessions/sess1"))).toBe(true);
    expect(payload.session.id).toBe("sess1");
    expect(payload.consent.granted).toBe(true);
    expect(payload.joinDisabledReason).toContain("live media is not connected");
    expect(payload.consent.canRevoke).toBe(false);
    expect(payload.checks.every((check) => check.state === "unsupported")).toBe(true);
    expect(payload.fallbackNote).toContain("never renders a placeholder video");
  });

  it("maps Go's grant decision independently of media availability", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/live/sessions/sess1"),
          body: sessionDetail({ consent: { participation: false, recording: false, canGrantParticipation: true, canRevokeParticipation: false } }),
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-02"]!({ id: "sess1" });

    expect(payload.consent).toMatchObject({ granted: false, canGrant: true, canRevoke: false });
    expect(payload.joinDisabledReason).toContain("live media is not connected");
  });

  it.each([true, false])("sends only an explicit participation decision (%s)", async (granted) => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const path = "/tenants/nusantara/live/sessions/sess1/consent";
    const calls = stubApi(sessionRoutes([
      { match: (url) => url.endsWith(path), method: "POST", body: { scope: { slug: "nusantara" }, kind: "participation", granted } },
    ]));
    const { actions } = await import("@/lib/api/live/modules/commerce");
    await expect(actions.setLiveParticipationConsent!({ tenantSlug: "nusantara", sessionId: "sess1", granted }))
      .resolves.toMatchObject({ status: granted ? "saved" : "revoked" });
    const writes = calls.filter((call) => call.method === "POST");
    expect(writes).toHaveLength(1);
    expect(writes[0]?.path).toMatch(/\/tenants\/nusantara\/live\/sessions\/sess1\/consent$/);
    expect(JSON.parse(writes[0]?.body ?? "")).toEqual({ kind: "participation", granted });
  });

  it("refuses a canceled session", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const session = { ...SESSION_LIVE, state: "canceled", canceledAt: "2026-12-02T08:00:00Z" };
    stubApi(
      sessionRoutes([{ match: (path) => path.endsWith("/live/sessions/sess1"), body: sessionDetail({ session }) }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-02"]!({ id: "sess1" });

    expect(payload.joinDisabledReason).toContain("canceled");
  });
});

describe("live adapter — LV-03 room", () => {
  it("states RTC is not connected instead of rendering a fake stream", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([{ match: (path) => path.endsWith("/live/sessions/sess1"), body: sessionDetail() }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-03"]!({ id: "sess1" });

    expect(calls.some((call) => call.path.endsWith("/tenants/nusantara/live/sessions/sess1"))).toBe(true);
    expect(payload.state).toBe("token_failed");
    expect(payload.stateLabel).toBe("RTC not connected");
    expect(payload.tokenNote).toContain("RTC is not connected");
    expect(payload.role).toBe("host");
    // No display name exists in the response; the user id is shown.
    expect(payload.participants[0]?.name).toBe("u2");
    expect(payload.participants[0]?.mic).toBe("blocked");
    expect(payload.chat).toEqual([]);
    expect(payload.recording.state).toBe("idle");
    expect(payload.controls.find((control) => control.id === "ctrl_record")?.disabledReason).toContain(
      "media pipeline",
    );
    expect(payload.reconnectNote).toContain("cannot happen");
  });

  it("shows a ready recording without claiming a player", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/live/sessions/sess1"),
          body: sessionDetail({
            recording: {
              id: "rec1",
              sessionId: "sess1",
              assetId: "asset1",
              state: "ready",
              durationSeconds: 3600,
              createdAt: "2026-12-04T13:05:00Z",
            },
          }),
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-03"]!({ id: "sess1" });

    expect(payload.recording.state).toBe("active");
    expect(payload.recording.label).toBe("Recording ready");
    expect(payload.recording.note).toContain("no stream URL");
  });
});

describe("live adapter — LV-04 review", () => {
  it("maps attendance minutes from the server and refuses a fake correction", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { match: (path) => path.endsWith("/live/sessions/sess1"), body: sessionDetail() },
        { match: (path) => path.endsWith("/live/sessions/sess1/attendance"), body: ATTENDANCE },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-04"]!({ id: "sess1" });

    expect(calls.some((call) => call.path.endsWith("/live/sessions/sess1/attendance"))).toBe(true);
    expect(payload.attendance).toEqual([
      { id: "u2", name: "u2", joinedAt: "2026-12-04T12:01:00Z", leftAt: "2026-12-04T12:52:00Z", minutes: 51 },
    ]);
    expect(payload.session).toMatchObject({ branchLabel: "Main Campus", timezone: "Asia/Jakarta" });
    expect(payload.counts.joined).toBe(1);
    expect(payload.counts.absent).toBeNull();
    expect(payload.counts.corrected).toBeNull();
    expect(payload.recording.label).toBe("No recording published");
    expect(payload.correctionDisabledReason).toBe("Attendance corrections are unavailable. This review is read-only.");
  });

  it.each([
    ["b2", "South Campus"],
    [null, null],
    ["unknown-branch", "unknown-branch"],
  ])("uses the session branch even when another branch is selected (%s)", async (branchId, branchLabel) => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi([
      { match: (path) => path.endsWith("/auth/me"), body: { ...ME, workspace: { ...ME.workspace, activeBranchId: "b1" } } },
      { match: (path) => path.endsWith("/branches"), body: { ...BRANCHES, branches: [
        ...BRANCHES.branches, { ...BRANCHES.branches[0], id: "b2", code: "SOUTH", name: "South Campus" },
      ] } },
      ...sessionRoutes([
        { match: (path) => path.endsWith("/live/sessions/sess1"), body: sessionDetail({ session: { ...SESSION_LIVE, branchId } }) },
        { match: (path) => path.endsWith("/live/sessions/sess1/attendance"), body: ATTENDANCE },
      ]),
    ]);

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-04"]!({ id: "sess1" });
    expect(payload.scope.branchLabel).toBe("Main Campus");
    expect(payload.session.branchLabel).toBe(branchLabel);
    expect(calls.filter(({ path }) => path.includes("/live/sessions")).map(({ search }) => search)).toEqual(["", ""]);
  });

  it("orders mixed history by instant, retains moderation targets, and distinguishes zero minutes from missing", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const late = "2026-12-04T05:10:00-07:00";
    const middle = "2026-12-04T12:05:00Z";
    const early = "2026-12-04T13:03:00+01:00";
    const snapshot = {
      ...ATTENDANCE,
      participants: [{ ...ATTENDANCE.participants[0], leftAt: null }, { ...ATTENDANCE.participants[0], userId: "u3" }],
      minutes: [{ userId: "u2", minutes: 0 }],
      events: [
        { kind: "join", userId: "u2", occurredAt: early },
        { kind: "heartbeat", userId: "u2", occurredAt: late },
        { kind: "leave", userId: "u2", occurredAt: "invalid" },
      ],
    };
    stubApi(sessionRoutes([
      { match: (path) => path.endsWith("/live/sessions/sess1"), body: sessionDetail() },
      { match: (path) => path.endsWith("/live/sessions/sess1/attendance"), body: snapshot },
    ]));

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-04"]!({ id: "sess1" });

    expect(payload.history.map(({ at }) => at)).toEqual([late, middle, early, "invalid"]);
    expect(payload.history[1]).toMatchObject({ id: "moderation-m1", actor: "u-host", target: "u2", reason: "Off-topic" });
    expect(payload.history[0]?.target).toBeUndefined();
    expect(payload.attendance.map(({ minutes }) => minutes)).toEqual([0, null]);
    expect(payload.attendance[0]?.leftAt).toBeNull();
  });
});

describe("live adapter — LV-05 replay", () => {
  it("reports a processed recording while admitting there is no player", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const session = { ...SESSION_LIVE, state: "closed", endedAt: "2026-12-04T13:00:00Z" };
    const calls = stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/live/sessions/sess1"),
          body: sessionDetail({
            session,
            recording: {
              id: "rec1",
              sessionId: "sess1",
              assetId: "asset1",
              state: "ready",
              durationSeconds: 3600,
              createdAt: "2026-12-04T13:05:00Z",
            },
          }),
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-05"]!({ id: "sess1" });

    expect(calls.some((call) => call.path.endsWith("/tenants/nusantara/live/sessions/sess1"))).toBe(true);
    expect(payload.state).toBe("available");
    expect(payload.transcript).toEqual([]);
    expect(payload.playerDisabledReason).toContain("no media player");
    expect(payload.retentionNote).toContain("does not report a retention window");
  });

  it("reports no recording rather than inventing a replay", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const session = { ...SESSION_LIVE, state: "closed", endedAt: "2026-12-04T13:00:00Z" };
    stubApi(
      sessionRoutes([{ match: (path) => path.endsWith("/live/sessions/sess1"), body: sessionDetail({ session }) }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/commerce");
    const payload = await loaders["LV-05"]!({ id: "sess1" });

    expect(payload.state).toBe("expired");
    expect(payload.stateLabel).toBe("No recording");
    expect(payload.playerDisabledReason).toBe("No recording is attached to this session.");
  });
});

describe("commerce actions — provider-gated states", () => {
  it("submitCheckout posts a pending order and never claims a charge", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/commerce/checkout"),
          method: "POST",
          body: {
            scope: SCOPE,
            order: { ...ORDERS.orders[0], status: "pending", payment: null, paidAt: null },
            payment: {
              provider: "local-stub",
              intentId: "intent-new",
              status: "requires_payment",
              amountMinor: 450_000,
              currency: "IDR",
            },
            redirectUrl: "local-payment://checkout/x",
            reused: false,
          },
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.submitCheckout!({ listingId: "prod1", quoteId: "cart-1", tenantSlug: "nusantara", cartRevision: CART_REVISION });

    const checkoutCall = calls.find((call) => call.path.endsWith("/commerce/checkout"));
    expect(checkoutCall?.method).toBe("POST");
    const body = JSON.parse(checkoutCall?.body ?? "{}") as { idempotencyKey?: string; cartRevision?: string; provider?: string };
    expect(body.idempotencyKey).toBe(`cart:${CART_REVISION}`);
    expect(body.cartRevision).toBe(CART_REVISION);
    expect(body.provider).toBe("");
    expect(result.status).toBe("queued");
    expect(result.message).toContain("No money has been charged");
    expect(result.message).toContain("is pending");
    expect(result.message).toContain("intent-new");
    expect(result).toHaveProperty("requestId", ORDERS.orders[0]!.id);
  });

  it("submitCheckout reports an already settled order without claiming a new charge", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/commerce/checkout"),
          method: "POST",
          body: {
            scope: SCOPE,
            order: { ...ORDERS.orders[0], status: "paid" },
            payment: {
              provider: "local-stub",
              intentId: "intent-old",
              status: "succeeded",
              amountMinor: 450_000,
              currency: "IDR",
            },
            reused: true,
          },
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.submitCheckout!({ listingId: "prod1", quoteId: "cart-1", tenantSlug: "nusantara", cartRevision: CART_REVISION });

    expect(result.status).toBe("recorded");
    expect(result.message).toContain("already paid");
    expect(result.message).toContain("did not create a new charge");
  });

  it("submitCheckout refuses a workspace the account no longer belongs to", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([]));
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.submitCheckout!({ listingId: "prod1", quoteId: "cart-1", tenantSlug: "elsewhere", cartRevision: CART_REVISION });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("not available");
    expect(calls.some((call) => call.path.includes("/commerce/checkout"))).toBe(false);
  });

  it("refreshCheckoutStatus reads the displayed order without creating a charge", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const orderId = "8cf1c9de-6f04-4a0e-9c0b-1d4b3c2a1f00";
    const order = {
      id: orderId,
      userId: "u1",
      status: "pending",
      currency: "IDR",
      totalMinor: 750_000,
      items: [],
      payment: null,
      createdAt: "2026-12-01T00:00:00Z",
      updatedAt: "2026-12-01T00:00:00Z",
      paidAt: null,
      fulfilledAt: null,
      canceledAt: null,
    };
    const calls = stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith(`/commerce/checkout/${orderId}`),
          body: {
            scope: SCOPE,
            order,
            payment: { provider: "local-stub", intentId: "intent1", status: "requires_payment", amountMinor: 750_000, currency: "IDR" },
          },
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.refreshCheckoutStatus!({ orderId, tenantSlug: "nusantara" });

    expect(result.status).toBe("recorded");
    expect(result).toHaveProperty("receipt.recordStatus", "pending");
    expect(result).toHaveProperty("receipt.paymentStatus", "requires payment");
    expect(result.message).toContain("as last reported by the provider");
    const call = calls.find((entry) => entry.path.endsWith(`/commerce/checkout/${orderId}`));
    expect(call?.method).toBe("GET");
  });

  it("refreshCheckoutStatus refuses a receipt for a different order", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const orderId = "8cf1c9de-6f04-4a0e-9c0b-1d4b3c2a1f00";
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith(`/commerce/checkout/${orderId}`),
          body: { scope: SCOPE, order: ORDERS.orders[0], payment: null },
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.refreshCheckoutStatus!({ orderId, tenantSlug: "nusantara" });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("does not match");
  });

  it("refreshCheckoutStatus requires the displayed workspace and sends no request without it", async () => {
    const calls = stubApi([]);
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.refreshCheckoutStatus!({ orderId: "8cf1c9de-6f04-4a0e-9c0b-1d4b3c2a1f00" });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("Reopen checkout");
    expect(calls).toHaveLength(0);
  });

  it("submitCheckout fails closed when the payment provider is unavailable", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/commerce/checkout"),
          method: "POST",
          body: { error: { code: "unavailable", message: "the payment provider is not configured" } },
          status: 503,
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.submitCheckout!({ listingId: "prod1", quoteId: "cart-1", tenantSlug: "nusantara", cartRevision: CART_REVISION });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("payment provider is not configured");
  });

  it("submitCheckout refuses a cart rendered without a current revision", async () => {
    const calls = stubApi([]);
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.submitCheckout!({ listingId: "prod1", quoteId: "cart-1", tenantSlug: "nusantara" });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("Re-read the cart");
    expect(calls).toHaveLength(0);
  });

  it("submitCheckout reports a stale cart instead of charging the new price", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/commerce/checkout"),
          method: "POST",
          body: { error: { code: "conflict", message: "the cart changed; reload it before checking out" } },
          status: 409,
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.submitCheckout!({ listingId: "prod1", quoteId: "cart-1", tenantSlug: "nusantara", cartRevision: CART_REVISION });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("cart changed");
  });

  it("submitCheckout validates its input before touching the network", async () => {
    const calls = stubApi([]);
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.submitCheckout!({ listingId: "", quoteId: "", tenantSlug: "nusantara", cartRevision: CART_REVISION });

    expect(result).toMatchObject({ status: "validation_error" });
    expect(calls).toHaveLength(0);
  });

  const REFUND_INPUT = {
    orderId: "ord1", tenantSlug: "nusantara", paymentId: "pay1", expectedAmountMinor: 750_000,
    reason: "Cohort rescheduled by the provider.", simulated: false,
  };
  const REFUND_RECEIPT = {
    scope: SCOPE,
    simulated: false,
    refund: {
      id: "rf1", orderId: "ord1", paymentId: "pay1", orderItemId: null, status: "succeeded",
      amountMinor: 750_000, currency: "IDR", reason: REFUND_INPUT.reason, providerRefundId: "provider-refund-1",
      createdAt: "2026-12-07T00:00:00Z", completedAt: "2026-12-07T00:00:00Z",
    },
    orderStatus: "refunded",
    remainingMinor: 0,
  };
  function stubRefund(body: unknown, status = 201) {
    return stubApi(sessionRoutes([{
      match: (path) => path.endsWith("/commerce/orders/ord1/refunds"), method: "POST", body, status,
    }]));
  }

  it("requestRefund reports a verified full-order refund without asserting buyer receipt", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubRefund(REFUND_RECEIPT);

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.requestRefund!(REFUND_INPUT);

    const refundCall = calls.find((call) => call.path.endsWith("/orders/ord1/refunds"));
    expect(refundCall?.method).toBe("POST");
    expect(JSON.parse(refundCall?.body ?? "{}")).toEqual({
      reason: REFUND_INPUT.reason, amountMinor: 750_000, expectedPaymentId: "pay1",
    });
    expect(result).toMatchObject({
      status: "recorded",
      message: expect.stringContaining("does not confirm when the buyer receives the funds"),
      refund: { amount: { amount: 750_000 }, remaining: { amount: 0 }, orderStatus: "Refunded" },
    });
  });

  it.each([undefined, "other-workspace"])("does not post a refund for missing or unknown scope (%s)", async (slug) => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes());
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.requestRefund!({ ...REFUND_INPUT, tenantSlug: slug });
    expect(result.status).toBe("blocked");
    expect(calls.filter(({ method }) => method === "POST")).toEqual([]);
  });

  it("posts a refund when no workspace was ever activated (null active tenant)", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const me = { ...ME, workspace: { ...ME.workspace, activeTenantId: "" } };
    const route = {
      match: (path: string) => path.endsWith("/commerce/orders/ord1/refunds"),
      method: "POST", body: REFUND_RECEIPT, status: 201,
    };
    const calls = stubApi(sessionRoutes([route], "owner", me));
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.requestRefund!(REFUND_INPUT);
    expect(result.status).toBe("recorded");
    expect(calls.filter(({ method }) => method === "POST")).toHaveLength(1);
  });

  it("blocks a refund when a different workspace is active", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const me = { ...ME, workspace: { ...ME.workspace, activeTenantId: "other-tenant" } };
    const calls = stubApi(sessionRoutes([{
      match: (path) => path.endsWith("/commerce/orders/ord1/refunds"), method: "POST", body: REFUND_RECEIPT,
    }], "owner", me));
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.requestRefund!(REFUND_INPUT);
    expect(result.status).toBe("blocked");
    expect(calls.filter(({ method }) => method === "POST")).toEqual([]);
  });

  it.each<[string, unknown]>([
    ["scope", { ...REFUND_RECEIPT, scope: { ...SCOPE, slug: "other-workspace" } }],
    ["mode", { ...REFUND_RECEIPT, simulated: true }],
    ["missing refund", { ...REFUND_RECEIPT, refund: null }],
    ...Object.entries({
      orderId: "ord2", paymentId: "other-payment", providerRefundId: " ", currency: "USD",
      amountMinor: 749_999, reason: "A different reason", completedAt: null, orderItemId: "line1",
      completedAtText: "not-a-date",
    }).map(([field, value]): [string, unknown] => {
      const receiptField = field === "completedAtText" ? "completedAt" : field;
      return [field, { ...REFUND_RECEIPT, refund: { ...REFUND_RECEIPT.refund, [receiptField]: value } }];
    }),
  ])("rejects an unbound refund receipt: %s", async (_field, receipt) => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubRefund(receipt);
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.requestRefund!(REFUND_INPUT);
    expect(result).toMatchObject({ status: "blocked", message: expect.stringContaining("before retrying") });
    expect(calls.filter(({ method }) => method === "POST")).toHaveLength(1);
  });

  it("does not accept an otherwise valid receipt with an unexpected HTTP success status", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubRefund(REFUND_RECEIPT, 200);
    const { actions } = await import("@/lib/api/live/modules/commerce");
    expect(await actions.requestRefund!(REFUND_INPUT)).toMatchObject({ status: "blocked" });
  });

  it("labels simulator confirmation without implying a money movement", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubRefund({ ...REFUND_RECEIPT, simulated: true });
    const { actions } = await import("@/lib/api/live/modules/commerce");
    expect(await actions.requestRefund!({ ...REFUND_INPUT, simulated: true })).toMatchObject({
      status: "recorded", message: "Simulated refund recorded. No money moved.",
    });
  });

  it.each([[409, "The order changed"], [503, "The payment provider is unavailable"]])(
    "localizes refund HTTP %i without echoing raw provider errors",
    async (status, message) => {
      window.localStorage.setItem("lms.session.token", TOKEN);
      stubRefund({ error: { code: "error", message: "raw internal text" } }, status);
      const { actions } = await import("@/lib/api/live/modules/commerce");
      expect(await actions.requestRefund!(REFUND_INPUT)).toMatchObject({
        status: "blocked", message: expect.stringContaining(message),
      });
    },
  );

  it("saveListingPrice reads the listing first and preserves its fields", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { match: (path) => path.endsWith("/commerce/products"), method: "GET", body: PRODUCTS },
        { match: (path) => path.endsWith("/commerce/products/prod1"), method: "PUT", body: UPDATED_PRODUCT },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.saveListingPrice!({
      listingId: "prod1",
      priceMinor: 500_000,
      reason: "Early-bird correction",
    });

    const updateCall = calls.find((call) => call.method === "PUT");
    expect(updateCall?.path.endsWith("/commerce/products/prod1")).toBe(true);
    const body = JSON.parse(updateCall?.body ?? "{}") as {
      offeringId?: string;
      title?: string;
      status?: string;
      priceMinor?: number;
    };
    // The zero UUID would be rejected by the Go handler, so it is omitted.
    expect(body.offeringId).toBe("");
    expect(body.title).toBe("Data literacy");
    expect(body.status).toBe("active");
    expect(body.priceMinor).toBe(500_000);
    expect(result.status).toBe("saved");
    expect(result.message).toContain("no price-change reason");
  });

  it("exportCommerceReport fails closed without an invented export", async () => {
    const calls = stubApi([]);
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.exportCommerceReport!({ format: "csv" });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("no commerce export endpoint");
    expect(calls).toHaveLength(0);
  });

  it("correctAttendance fails closed because the API has no correction endpoint", async () => {
    const calls = stubApi([]);
    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.correctAttendance!({
      sessionId: "sess1",
      attendanceId: "u2",
      minutes: 60,
      reason: "Participant rejoined.",
    });

    expect(result.status).toBe("blocked");
    expect(result.message).toContain("no endpoint to amend minutes");
    expect(calls).toHaveLength(0);
  });

  it("reQuoteCheckout re-reads the server cart and invents no quote id", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([{ match: (path) => path.endsWith("/commerce/cart"), body: CART }]));

    const { actions } = await import("@/lib/api/live/modules/commerce");
    const result = await actions.reQuoteCheckout!({ listingId: "prod1" });

    expect(calls.some((call) => call.path.endsWith("/tenants/nusantara/commerce/cart"))).toBe(true);
    expect(result.status).toBe("saved");
    expect(result.message).toContain("no quote id");
    expect(result.message).toContain("cart-1");
  });
});

describe("live adapter — session/query guards", () => {
  it("fails closed without a session for the live list", async () => {
    stubApi(sessionRoutes([{ match: (path) => path.endsWith("/live/sessions"), body: SESSIONS }]));
    const { loaders } = await import("@/lib/api/live/modules/commerce");

    await expect(loaders["LV-01"]!()).rejects.toMatchObject({ code: "unavailable" });
  });

  it("refuses a live screen without a session id", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([]));
    const { loaders } = await import("@/lib/api/live/modules/commerce");

    await expect(loaders["LV-02"]!()).rejects.toMatchObject({ code: "not_found" });
  });
});
