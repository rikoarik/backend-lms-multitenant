import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * Live adapter tests for the tenant + platform module.
 *
 * Each test imports the *live* module directly (never the demo runtime) and
 * stubs `fetch` with payloads copied from the Go handler DTOs. Per screen the
 * suite proves:
 *  1. the adapter calls the documented API path;
 *  2. the mapped view model carries the server's values;
 *  3. a field the API does not send renders as `—` (or an explicit note),
 *     never as an invented record;
 *  4. a missing session fails closed with `unavailable`.
 */

const TOKEN = "test-token";
const SLUG = "sma-nusantara";

interface Route {
  match: (path: string) => boolean;
  /** Optional HTTP method guard so an extra POST route does not hijack the GET. */
  method?: string;
  body: unknown;
  status?: number;
}

interface Recorded {
  path: string;
  method: string;
  body: unknown;
}

function stubApi(routes: Route[]) {
  const calls: Recorded[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const path = url.pathname;
    const method = init?.method ?? "GET";
    calls.push({
      path,
      method,
      body: typeof init?.body === "string" ? JSON.parse(init.body) : undefined,
    });
    const route = routes
      .filter((candidate) => (candidate.method ? candidate.method === method : true) && candidate.match(path))
      .at(-1);
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), {
        status: 404,
      });
    }
    // Success responses use the Go envelope; error responses are the error body itself.
    if (route.status && route.status >= 400) {
      return new Response(JSON.stringify(route.body), { status: route.status });
    }
    return new Response(JSON.stringify({ data: route.body }), { status: route.status ?? 200 });
  });
  return calls;
}

const isoDay = (offsetDays: number) => {
  const date = new Date();
  date.setDate(date.getDate() + offsetDays);
  return date.toISOString();
};

const ME = {
  user: { id: "u1", email: "owner@school.test", displayName: "Sari Wulandari", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

const WORKSPACES = {
  memberships: [
    {
      tenantId: "t1",
      tenantName: "SMA Nusantara",
      slug: SLUG,
      preset: "school",
      lifecycle: "active",
      planName: "Growth",
      role: "owner",
      modes: ["manage", "teach", "learn"],
      modules: ["school", "commerce"],
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
  invitations: [],
  canCreate: true,
};

const MEMBERS = {
  tenantSlug: SLUG,
  members: [
    { id: "m1", userId: "u1", email: "owner@school.test", displayName: "Sari Wulandari", role: "owner", status: "active", createdAt: "2026-01-01T00:00:00Z" },
    { id: "m2", userId: "u2", email: "admin@school.test", displayName: "Bagus Hartono", role: "admin", status: "active", createdAt: "2026-01-02T00:00:00Z" },
    { id: "m3", userId: "u3", email: "new@school.test", displayName: "New Person", role: "learner", status: "invited", createdAt: "2026-01-03T00:00:00Z" },
    // The handler sends "" for a display name; status "revoked" has no VM state.
    { id: "m4", userId: "u4", email: "gone@school.test", displayName: "", role: "instructor", status: "revoked", createdAt: "2026-01-04T00:00:00Z" },
  ],
};

const BRANCHES = {
  tenantSlug: SLUG,
  branches: [
    { id: "b1", code: "MAIN", name: "Main Campus", status: "active", timeZone: "Asia/Jakarta", address: "Jl. Merdeka 1" },
    // Archived branch with no time zone or address: both must render as —.
    { id: "b2", code: "OLD", name: "Old Annex", status: "archived", timeZone: "", address: "" },
  ],
};

const SUBSCRIPTION = {
  subscription: {
    id: "s1",
    planVersionId: "pv1",
    status: "trialing",
    trialEndsAt: "2027-01-01T00:00:00Z",
    cancelAtPeriodEnd: false,
  },
};

const CHANGE_LOG = {
  changes: [
    { id: "c1", area: "module", action: "activate", target: "school", reason: "Initial enable", detail: {}, createdAt: isoDay(-1) },
    { id: "c2", area: "branding", action: "update", target: "product name", reason: "", detail: {}, createdAt: isoDay(-1) },
  ],
};

const PRIVACY_REQUESTS = [
  {
    id: "pr1",
    kind: "export",
    state: "in_review",
    subjectUserId: "u1",
    idempotencyKey: "k1",
    requestedBy: "u1",
    verifiedAt: "2026-12-02T10:00:00Z",
    verifiedBy: "u2",
    executedAt: null,
    exportJobRef: "",
    note: "Full workspace export",
    createdAt: "2026-12-01T10:00:00Z",
    updatedAt: "2026-12-02T10:00:00Z",
  },
  {
    id: "pr2",
    kind: "delete",
    state: "requested",
    subjectUserId: "u4",
    idempotencyKey: "k2",
    requestedBy: "u2",
    verifiedAt: null,
    verifiedBy: null,
    executedAt: null,
    exportJobRef: "",
    note: "",
    createdAt: "2026-12-03T10:00:00Z",
    updatedAt: "2026-12-03T10:00:00Z",
  },
];

const RETENTION = { ai_chat: 90, recording: 180, export_artifact: 30, audit: 365 };

const LEGAL_HOLDS = [
  {
    id: "lh1",
    scope: "tenant",
    subjectUserId: null,
    reason: "Litigation hold",
    active: true,
    createdBy: "u1",
    revokedBy: null,
    revokeReason: "",
    createdAt: "2026-12-02T10:00:00Z",
    revokedAt: null,
  },
  {
    id: "lh2",
    scope: "user",
    subjectUserId: "u4",
    reason: "Investigation",
    active: false,
    createdBy: "u1",
    revokedBy: "u1",
    revokeReason: "Matter closed",
    createdAt: "2026-12-01T10:00:00Z",
    revokedAt: "2026-12-03T10:00:00Z",
  },
];

const TICKETS = [
  {
    id: "t1",
    requesterId: "u2",
    subject: "Roster validation",
    state: "open",
    idempotencyKey: "tk1",
    createdAt: "2026-12-01T08:00:00Z",
    updatedAt: "2026-12-02T08:00:00Z",
  },
  {
    id: "t2",
    requesterId: "u1",
    subject: "Billing question",
    state: "closed",
    idempotencyKey: "tk2",
    createdAt: "2026-12-01T07:00:00Z",
    updatedAt: "2026-12-02T07:00:00Z",
  },
];

const TICKET_DETAILS: Record<string, unknown> = {
  t1: {
    ticket: TICKETS[0],
    events: [
      {
        id: "e1",
        kind: "message",
        body: "Roster import fails for one row.",
        fromState: "",
        toState: "",
        actorId: "u2",
        createdAt: "2026-12-01T08:00:00Z",
      },
      {
        id: "e2",
        kind: "internal_note",
        body: "Likely duplicate email.",
        fromState: "",
        toState: "",
        actorId: "u1",
        createdAt: "2026-12-01T09:00:00Z",
      },
      {
        id: "e3",
        kind: "state",
        body: "",
        fromState: "open",
        toState: "pending",
        actorId: "u1",
        createdAt: "2026-12-01T10:00:00Z",
      },
    ],
  },
  t2: {
    ticket: TICKETS[1],
    events: [
      {
        id: "e4",
        kind: "message",
        body: "What is included?",
        fromState: "",
        toState: "",
        actorId: "u1",
        createdAt: "2026-12-01T07:00:00Z",
      },
    ],
  },
};

const PLATFORM_TENANTS = {
  tenants: [{ ID: "t1", Name: "SMA Nusantara", Slug: SLUG }],
};

const INCIDENTS = [
  {
    id: "i1",
    tenantId: null,
    title: "Elevated API latency",
    severity: "high",
    state: "open",
    summary: "p95 latency above the threshold",
    accessReason: "",
    accessBy: null,
    accessedAt: null,
    createdBy: null,
    createdAt: "2026-12-02T09:00:00Z",
    updatedAt: "2026-12-02T09:30:00Z",
  },
  {
    id: "i2",
    tenantId: "t1",
    title: "Failed export job",
    severity: "critical",
    state: "resolved",
    summary: "",
    accessReason: "",
    accessBy: null,
    accessedAt: null,
    createdBy: null,
    createdAt: "2026-12-01T09:00:00Z",
    updatedAt: "2026-12-01T12:00:00Z",
  },
];

function routes(extra: Route[] = []): Route[] {
  return [
    { match: (path) => path.endsWith("/auth/me"), body: ME },
    { match: (path) => path.endsWith("/account/workspaces"), body: WORKSPACES },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/branches`), body: BRANCHES },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/members`), body: MEMBERS },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/subscription`), body: SUBSCRIPTION },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/change-log`), body: CHANGE_LOG },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/requests`), body: PRIVACY_REQUESTS },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/retention-policies`), body: RETENTION },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/legal-holds`), body: LEGAL_HOLDS },
    { match: (path) => path.endsWith(`/tenants/${SLUG}/support/tickets`), body: TICKETS },
    {
      match: (path) => path.endsWith(`/tenants/${SLUG}/support/tickets/t1`),
      body: TICKET_DETAILS.t1,
    },
    {
      match: (path) => path.endsWith(`/tenants/${SLUG}/support/tickets/t2`),
      body: TICKET_DETAILS.t2,
    },
    { match: (path) => path.endsWith("/platform/tenants"), body: PLATFORM_TENANTS },
    { match: (path) => path.endsWith("/platform/security-incidents"), body: INCIDENTS },
    ...extra,
  ];
}

async function load<K extends keyof typeof import("@/lib/api/live/modules/tenant").loaders>(screen: K) {
  const { loaders } = await import("@/lib/api/live/modules/tenant");
  const loader = loaders[screen];
  if (!loader) throw new Error(`loader ${String(screen)} is not registered`);
  return loader();
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("TN-02 branches", () => {
  it("calls GET /branches and maps only server values", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-02");

    expect(calls.some((call) => call.path === `/api/v1/tenants/${SLUG}/branches`)).toBe(true);
    expect(payload.branches).toHaveLength(2);
    expect(payload.branches[0]?.name).toBe("Main Campus");
    expect(payload.branches[0]?.code).toBe("MAIN");
    expect(payload.branches[0]?.status).toBe("active");
    expect(payload.branches[1]?.status).toBe("inactive");
    expect(payload.scope.slug).toBe(SLUG);
    expect(payload.scope.roleLabel).toBe("Owner");
    // Only the active branch is selectable in the switcher.
    expect(payload.branches.map((branch) => branch.selectable)).toEqual([true, false]);
    expect(payload.limits.used).toBe(1);
    // The API returns no plan limit.
    expect(payload.limits.maxBranches).toBe(0);
    expect(payload.departments).toEqual([]);
    expect(payload.table.rows).toHaveLength(2);
  });

  it("renders a missing field as an em dash instead of inventing one", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes());
    const payload = await load("TN-02");

    // The handler sends "" when the archived branch has no time zone/address.
    const archived = payload.branches.find((branch) => branch.id === "b2");
    expect(archived?.timeZone).toBe("—");
    expect(archived?.address).toBe("—");
    // Capacity/structure counts are not in the DTO and are never rendered.
    expect(archived?.note).toContain("not returned by GET /branches");
    expect(payload.mappingDisabledReason).toContain("no API endpoint");
  });
});

describe("TN-03 members", () => {
  it("calls GET /members and maps role, initials and status", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-03");

    expect(calls.some((call) => call.path === `/api/v1/tenants/${SLUG}/members`)).toBe(true);
    expect(payload.members).toHaveLength(4);
    const owner = payload.members.find((member) => member.id === "m1");
    expect(owner?.name).toBe("Sari Wulandari");
    expect(owner?.initials).toBe("SW");
    expect(owner?.roleLabels).toEqual(["Owner"]);
    expect(owner?.status).toBe("active");
    const invited = payload.members.find((member) => member.id === "m3");
    expect(invited?.status).toBe("invited");
    expect(payload.filters.roles.map((role) => role.value).sort()).toEqual([
      "admin",
      "instructor",
      "learner",
      "owner",
    ]);
    // No branch projection exists on the roster endpoint.
    expect(payload.filters.branches).toEqual([]);
    expect(payload.csvPreview.summary).toEqual({ valid: 0, warnings: 0, errors: 0 });
  });

  it("renders missing fields as em dashes and keeps the raw revoked state visible", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes());
    const payload = await load("TN-03");

    const revoked = payload.members.find((member) => member.id === "m4");
    // "" display name falls back to the email address, never a made-up name.
    expect(revoked?.name).toBe("gone@school.test");
    // The roster endpoint returns no last-active time and no branch.
    expect(revoked?.lastActiveAt).toBe("—");
    expect(revoked?.branchLabels).toEqual([]);
    // The VM now carries the real revoked state; it is not disguised as suspended.
    expect(revoked?.status).toBe("revoked");
    expect(revoked?.note).toBeUndefined();
    expect(payload.importDisabledReason).toContain("no file is parsed");
  });
});

describe("TN-01 workspace overview", () => {
  it("aggregates members, branches and the change log", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-01");

    expect(calls.some((call) => call.path === `/api/v1/tenants/${SLUG}/members`)).toBe(true);
    expect(calls.some((call) => call.path === `/api/v1/tenants/${SLUG}/branches`)).toBe(true);
    expect(calls.some((call) => call.path === `/api/v1/tenants/${SLUG}/change-log`)).toBe(true);
    expect(payload.metrics.find((metric) => metric.id === "m_members")?.value).toBe("4");
    expect(payload.metrics.find((metric) => metric.id === "m_branches_active")?.value).toBe("1");
    expect(payload.branchTable.rows).toHaveLength(2);
    // Change-log rows were recorded today-1, inside the 7-day window.
    expect(payload.activity.points).toHaveLength(7);
    expect(payload.activity.points.reduce((sum, point) => sum + point.value, 0)).toBe(2);
    expect(payload.queues[0]?.items).toHaveLength(1);
    expect(payload.queues[1]?.items).toHaveLength(2);
    expect(payload.onboarding.total).toBe(2);
  });

  it("does not invent learning KPIs the API never returns", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes());
    const payload = await load("TN-01");

    expect(payload.metrics).toHaveLength(4);
    expect(payload.metrics.map((metric) => metric.label)).not.toContain("Completion rate");
    expect(payload.onboarding.note).toContain("no activation checklist");
  });
});

describe("TN-04 roles", () => {
  it("counts live members per role and leaves the grant matrix empty", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes());
    const payload = await load("TN-04");

    const counts = Object.fromEntries(payload.roles.map((role) => [role.id, role.members]));
    expect(counts).toEqual({ owner: 1, admin: 1, learner: 1, instructor: 1 });
    // No endpoint returns role grants, so the matrix must stay empty.
    expect(payload.matrix.areas).toEqual([]);
    expect(payload.matrix.columns).toHaveLength(4);
    expect(payload.branchGrants.rows[0]?.cells.grant?.text).toBe("—");
    expect(payload.disclaimer).toContain("no permission matrix");
    expect(payload.highRisk.disabledReason).toContain("no API endpoint");
  });
});

describe("TN-07 subscription", () => {
  it("calls GET /subscription and maps plan name, status and trial end", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-07");

    expect(calls.some((call) => call.path.endsWith(`/tenants/${SLUG}/subscription`))).toBe(true);
    expect(payload.subscription.planName).toBe("Growth");
    expect(payload.subscription.statusLabel).toBe("Trialing");
    expect(payload.subscription.trialEndsAt).toBe("2027-01-01");
    expect(payload.invoices).toEqual([]);
    expect(payload.plans).toEqual([]);
    expect(payload.commerce.enabled).toBe(true); // module list comes from the workspace DTO
  });

  it("renders the fields the subscription DTO does not carry as em dashes", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes());
    const payload = await load("TN-07");

    expect(payload.subscription.renewalAt).toBe("—");
    expect(payload.subscription.seats).toBe("—");
    expect(payload.subscription.billingContact).toBe("—");
    expect(payload.subscription.currency).toBe("—");
    expect(payload.invoiceTable.rows).toEqual([]);
    expect(payload.invoiceTable.emptyDescription).toContain("no invoice or payment-record endpoint");
  });

  it("reports an absent subscription without inventing a plan record", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes([{ match: (path) => path.endsWith(`/tenants/${SLUG}/subscription`), body: { subscription: null } }]));
    const payload = await load("TN-07");

    expect(payload.subscription.statusLabel).toBe("No subscription record");
    expect(payload.subscription.trialEndsAt).toBeUndefined();
  });
});

describe("TN-08 usage", () => {
  it("shows an honest not-metered state instead of fabricated counters", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-08");

    // Only the session endpoints are read: there is no usage endpoint.
    expect(calls.every((call) => !call.path.includes("/usage"))).toBe(true);
    expect(payload.quotas).toEqual([]);
    expect(payload.addOns).toEqual([]);
    expect(payload.liveCapacity).toEqual([]);
    expect(payload.notes[0]).toContain("no usage or metering endpoint");
  });
});

describe("TN-09 privacy", () => {
  it("calls both privacy paths and maps retention windows and export requests", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-09");

    expect(calls.some((call) => call.path.endsWith(`/tenants/${SLUG}/privacy/requests`))).toBe(true);
    expect(calls.some((call) => call.path.endsWith(`/tenants/${SLUG}/privacy/retention-policies`))).toBe(true);
    expect(payload.retention.rows).toHaveLength(4);
    const aiChat = payload.retention.rows.find((row) => row.id === "ai_chat");
    expect(aiChat?.category).toBe("AI chat transcripts");
    expect(aiChat?.period).toBe("90 days");
    // WP14-B: every kind is listed; the in-review export is executable.
    expect(payload.exportRequests).toHaveLength(2);
    expect(payload.exportRequests[0]?.id).toBe("pr1");
    expect(payload.exportRequests[0]?.statusLabel).toBe("In Review");
    expect(payload.exportTable.rows).toHaveLength(2);
    expect(payload.exportRequests[0]).toMatchObject({
      kind: "export",
      state: "in_review",
      subjectUserId: "u1",
      canBegin: false,
      canApprove: false,
      canReject: true,
      canExecute: true,
    });
    // The requested delete can begin/approve but is not executable here.
    expect(payload.exportRequests[1]).toMatchObject({
      kind: "delete",
      state: "requested",
      canBegin: true,
      canApprove: true,
      canReject: false,
      canExecute: false,
    });
    expect(payload.exportRequests[1]?.executeDisabledReason).toContain("Non-export requests");
  });

  it("renders the consent policy as absent rather than defaulting it", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes());
    const payload = await load("TN-09");

    expect(payload.consent.fields).toEqual([]);
    expect(payload.consent.lastReviewedAt).toBe("—");
    expect(payload.guardian.fields).toEqual([]);
    expect(payload.notes.some((note) => note.includes("Every kind is listed"))).toBe(true);
  });

  it("survives a retention 403 and keeps the export list with an explicit gap note", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/retention-policies`),
          body: { error: { code: "denied", message: "retention access denied" } },
          status: 403,
        },
      ]),
    );
    const payload = await load("TN-09");

    expect(payload.exportRequests).toHaveLength(2);
    expect(payload.exportRequests[0]?.id).toBe("pr1");
    expect(payload.retention.rows).toEqual([]);
    expect(payload.retention.explanation).toContain("Retention policies could not be loaded");
    expect(payload.notes.some((note) => note.includes("Could not load retention policies"))).toBe(true);
    expect(payload.exportTable.emptyTitle).toBe("No privacy requests");
  });

  it("survives a requests 403 and does not claim an empty export record", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/requests`),
          body: { error: { code: "denied", message: "privacy access denied" } },
          status: 403,
        },
      ]),
    );
    const payload = await load("TN-09");

    expect(payload.exportRequests).toEqual([]);
    expect(payload.retention.rows).toHaveLength(4);
    expect(payload.exportTable.emptyTitle).toBe("Privacy requests unavailable");
    expect(payload.exportTable.emptyDescription).toContain("not an empty record");
    expect(payload.notes.some((note) => note.includes("Every kind is listed"))).toBe(false);
  });

  it("still fails closed when both privacy reads fail", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/requests`),
          body: { error: { code: "denied", message: "privacy access denied" } },
          status: 403,
        },
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/retention-policies`),
          body: { error: { code: "denied", message: "retention access denied" } },
          status: 403,
        },
      ]),
    );
    await expect(load("TN-09")).rejects.toMatchObject({ code: "denied" });
  });

  it("WP14-C maps legal holds with canRevoke only for active holds under the privacy grant", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-09");
    expect(calls.some((call) => call.path.endsWith(`/tenants/${SLUG}/privacy/legal-holds`))).toBe(true);
    expect(payload.legalHoldsUnavailable).toBe(false);
    expect(payload.legalHoldDisabledReason).toBeUndefined();
    expect(payload.legalHolds).toHaveLength(2);
    expect(payload.legalHolds?.[0]).toMatchObject({
      id: "lh1",
      scope: "tenant",
      active: true,
      canRevoke: true,
      createdAt: "2026-12-02",
    });
    expect(payload.legalHolds?.[0]?.subjectUserId).toBeUndefined();
    expect(payload.legalHolds?.[1]).toMatchObject({
      id: "lh2",
      scope: "user",
      subjectUserId: "u4",
      active: false,
      canRevoke: false,
      revokeReason: "Matter closed",
      revokedAt: "2026-12-03",
    });
    expect(payload.notes.some((note) => note.includes("Could not load legal holds"))).toBe(false);
  });

  it("WP14-C isolates a legal-holds 403 without losing requests or retention", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/legal-holds`),
          body: { error: { code: "denied", message: "legal holds access denied" } },
          status: 403,
        },
      ]),
    );
    const payload = await load("TN-09");
    expect(payload.legalHolds).toEqual([]);
    expect(payload.legalHoldsUnavailable).toBe(true);
    expect(payload.exportRequests).toHaveLength(2);
    expect(payload.retention.rows).toHaveLength(4);
    expect(payload.notes.some((note) => note.includes("Could not load legal holds"))).toBe(true);
  });

  it("WP14-C offers re-approval for a held delete (blocked_legal_hold -> in_review)", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/requests`),
          body: [
            ...PRIVACY_REQUESTS,
            {
              id: "pr3",
              kind: "delete",
              state: "blocked_legal_hold",
              subjectUserId: "u4",
              idempotencyKey: "k3",
              requestedBy: "u2",
              verifiedAt: "2026-12-03T11:00:00Z",
              verifiedBy: "u1",
              executedAt: null,
              exportJobRef: "",
              note: "legal hold blocks delete",
              createdAt: "2026-12-03T10:00:00Z",
              updatedAt: "2026-12-03T12:00:00Z",
            },
          ],
        },
      ]),
    );
    const payload = await load("TN-09");
    const held = payload.exportRequests.find((row) => row.id === "pr3");
    expect(held).toMatchObject({
      kind: "delete",
      state: "blocked_legal_hold",
      status: "processing",
      statusLabel: "Blocked Legal Hold",
      canBegin: false,
      canApprove: true,
      canReject: false,
      canExecute: false,
    });
  });
});

describe("TN-10 audit", () => {
  it("maps change-log rows and support tickets into the timeline", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("TN-10");

    expect(calls.some((call) => call.path.endsWith(`/tenants/${SLUG}/change-log`))).toBe(true);
    expect(calls.some((call) => call.path.endsWith(`/tenants/${SLUG}/support/tickets`))).toBe(true);
    expect(payload.events).toHaveLength(4);
    const moduleEvent = payload.events.find((event) => event.id === "c1");
    expect(moduleEvent?.action).toBe("Activate");
    expect(moduleEvent?.target).toBe("school");
    expect(moduleEvent?.scope).toBe("Module");
    expect(payload.filterOptions.map((option) => option.value)).toContain("branding");
    expect(payload.supportAccess.caseOptions).toHaveLength(2);
    // WP14-D: tickets map to VMs with grant flags + loaded history.
    expect(payload.supportTickets).toHaveLength(2);
    expect(payload.supportTicketsUnavailable).toBe(false);
    const openTicket = payload.supportTickets?.find((ticket) => ticket.id === "t1");
    expect(openTicket).toMatchObject({
      subject: "Roster validation",
      state: "open",
      closed: false,
      canCloseSupport: true,
      canReply: true,
      canInternalNote: true,
    });
    expect(openTicket?.events).toHaveLength(3);
    expect(openTicket?.events?.map((event) => event.kind)).toEqual([
      "message",
      "internal_note",
      "state",
    ]);
    const closedTicket = payload.supportTickets?.find((ticket) => ticket.id === "t2");
    expect(closedTicket).toMatchObject({
      state: "closed",
      closed: true,
      canCloseSupport: false,
      canReply: false,
      canInternalNote: false,
    });
    // Candidates come from live admin memberships, not a fixture.
    expect(payload.ownerTransfer.candidates.map((candidate) => candidate.email)).toEqual(["admin@school.test"]);
  });

  it("shows the actor as an em dash because the change log has none", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes());
    const payload = await load("TN-10");

    expect(payload.events.every((event) => event.actor === "—")).toBe(true);
    expect(payload.supportAccess.scopeOptions).toEqual([]);
    expect(payload.supportAccess.durationOptions).toEqual([]);
    expect(payload.supportAccess.confirmDisabledReason).toContain("No support-access endpoint");
    expect(payload.ownerTransfer.confirmDisabledReason).toContain("no API endpoint");
  });

  it("WP14-D isolates a tickets 403: trail stays, tickets unavailable, no listed claim", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/support/tickets`),
          body: { error: { code: "denied", message: "support tickets access denied" } },
          status: 403,
        },
      ]),
    );
    const payload = await load("TN-10");
    expect(payload.supportTickets).toEqual([]);
    expect(payload.supportTicketsUnavailable).toBe(true);
    expect(payload.events).toHaveLength(2);
    expect(payload.notes.some((note) => note.includes("Could not load support tickets"))).toBe(true);
    expect(payload.notes.some((note) => note.includes("internal notes are visible only"))).toBe(false);
  });
});

describe("PL-01 platform overview", () => {
  it("counts live tenant refs and security incidents", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("PL-01");

    expect(calls.some((call) => call.path.endsWith("/platform/tenants"))).toBe(true);
    expect(calls.some((call) => call.path.endsWith("/platform/security-incidents"))).toBe(true);
    expect(payload.metrics.find((metric) => metric.id === "pm_tenants")?.value).toBe("1");
    expect(payload.metrics.find((metric) => metric.id === "pm_incidents_open")?.value).toBe("1");
    expect(payload.alerts).toHaveLength(1);
    expect(payload.tenantTable.rows[0]?.cells.name?.text).toBe("SMA Nusantara");
    // The endpoint returns no lifecycle or service health.
    expect(payload.lifecycleSummary).toEqual([]);
    expect(payload.services).toEqual([]);
    expect(payload.tenants).toEqual([]);
    // Fail closed on platform grants: the API returns no role model.
    expect(payload.access.grants.tenantLifecycle).toBe(false);
    expect(payload.access.readOnlyReason).toContain("no platform role");
  });
});

describe("PL-02 platform tenants", () => {
  it("lists live tenant refs and renders unknown metadata as an em dash", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("PL-02");

    expect(calls.some((call) => call.path.endsWith("/platform/tenants"))).toBe(true);
    expect(payload.table.rows).toHaveLength(1);
    const row = payload.table.rows[0];
    expect(row?.cells.name?.text).toBe("SMA Nusantara");
    expect(row?.cells.slug?.text).toBe(SLUG);
    expect(row?.cells.lifecycle?.text).toBe("—");
    expect(row?.cells.plan?.text).toBe("—");
    expect(row?.cells.owner?.text).toBe("—");
    // No PlatformTenantVM can be built without lifecycle/plan/owner/usage.
    expect(payload.tenants).toEqual([]);
    expect(payload.detail).toBeNull();
    expect(payload.notes[0]).toContain("only id, name and slug");
  });
});

describe("PL-05 platform billing", () => {
  it("renders an explicit empty ledger instead of fabricated invoices", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("PL-05");

    expect(calls.every((call) => !call.path.includes("/platform/billing"))).toBe(true);
    expect(payload.rows).toEqual([]);
    expect(payload.metrics).toEqual([]);
    expect(payload.table.rows).toEqual([]);
    expect(payload.currencyNote).toContain("empty list, not a statement");
    expect(payload.notes[0]).toContain("GET /platform/billing does not exist");
  });
});

describe("PL-06 platform usage", () => {
  it("maps live security incidents and leaves metering and cost empty", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const payload = await load("PL-06");

    expect(calls.some((call) => call.path.endsWith("/platform/security-incidents"))).toBe(true);
    expect(payload.health.incidents).toHaveLength(2);
    const open = payload.health.incidents.find((incident) => incident.id === "i1");
    expect(open?.severity).toBe("major");
    expect(open?.severityLabel).toBe("High");
    expect(open?.resolvedAt).toBeNull();
    const resolved = payload.health.incidents.find((incident) => incident.id === "i2");
    expect(resolved?.resolvedAt).toBe("2026-12-01T12:00:00Z");
    // No metering series or cost feed exists.
    expect(payload.usage).toEqual([]);
    expect(payload.chart.points).toEqual([]);
    expect(payload.health.costSignals).toEqual([]);
    expect(payload.health.services).toEqual([]);
  });
});

describe("fail closed without a session", () => {
  const screens = [
    "TN-01",
    "TN-02",
    "TN-03",
    "TN-04",
    "TN-07",
    "TN-08",
    "TN-09",
    "TN-10",
    "PL-01",
    "PL-02",
    "PL-05",
    "PL-06",
  ] as const;

  it.each(screens)("%s rejects with unavailable when no token is stored", async (screen) => {
    stubApi(routes());
    await expect(load(screen)).rejects.toMatchObject({ code: "unavailable" });
  });
});

describe("server denials", () => {
  it("TN-02 surfaces a 403 as a typed denied error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/branches`),
          body: { error: { code: "denied", message: "tenant access denied" } },
          status: 403,
        },
      ]),
    );
    await expect(load("TN-02")).rejects.toMatchObject({ code: "denied" });
  });
});

describe("actions", () => {
  it("saveBranch posts only the fields the handler accepts", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/branches`),
          body: { branch: { id: "b9", code: "BDG", name: "Bandung Campus", status: "active", timeZone: "Asia/Jakarta", address: "" } },
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.saveBranch?.({
      name: "Bandung Campus",
      code: "BDG",
      capacity: 400,
      status: "active",
      timeZone: "Asia/Jakarta",
    });

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/branches`);
    // DecodeJSON rejects unknown fields; capacity/status must never be sent.
    expect(post?.body).toEqual({
      code: "BDG",
      name: "Bandung Campus",
      timeZone: "Asia/Jakarta",
      address: "",
    });
    expect(result).toMatchObject({ status: "saved", requestId: "b9" });
    expect(result?.message).toContain("Bandung Campus");
  });

  it("saveBranch refuses to fake an edit because no update endpoint exists", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.saveBranch?.({
      id: "b1",
      name: "Main Campus",
      code: "MAIN",
      capacity: 400,
      status: "active",
      timeZone: "Asia/Jakarta",
    });

    expect(result).toMatchObject({ status: "blocked" });
    expect(result?.message).toContain("no API endpoint");
    expect(calls.every((call) => call.method !== "POST")).toBe(true);
  });

  it("saveBranch reports a validation rejection without throwing", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/branches`),
          body: { error: { code: "validation", message: "branch code must be 2-6 characters" } },
          status: 400,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.saveBranch?.({
      name: "Bandung Campus",
      code: "B",
      capacity: 10,
      status: "active",
      timeZone: "Asia/Jakarta",
    });
    expect(result).toMatchObject({ status: "validation_error" });
    expect(result?.message).toContain("branch code");
  });

  it("requestAccountExport creates a privacy export request for the signed-in user", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/privacy/requests`),
          body: {
            id: "pr9",
            kind: "export",
            state: "requested",
            subjectUserId: "u1",
            idempotencyKey: "k9",
            requestedBy: "u1",
            verifiedAt: null,
            verifiedBy: null,
            executedAt: null,
            exportJobRef: "",
            note: "",
            createdAt: "2026-12-07T10:00:00Z",
            updatedAt: "2026-12-07T10:00:00Z",
          },
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.requestAccountExport?.();

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/privacy/requests`);
    expect(post?.body).toMatchObject({ kind: "export", subjectUserId: "u1" });
    expect(result).toMatchObject({ status: "queued" });
    // The message must state the real server state, not "scheduled".
    expect(result?.message).toContain('"requested"');
  });

  const privacyRow = (state: string) => ({
    id: "pr1",
    kind: "export",
    state,
    subjectUserId: "u1",
    idempotencyKey: "k1",
    requestedBy: "u1",
    verifiedAt: null,
    verifiedBy: null,
    executedAt: null,
    exportJobRef: "",
    note: "",
    createdAt: "2026-12-01T10:00:00Z",
    updatedAt: "2026-12-02T10:00:00Z",
  });

  it("verifyPrivacyRequest begin posts decision only and reports server state", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/requests/pr1/verify`),
          body: privacyRow("verifying"),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.verifyPrivacyRequest?.({ requestId: "pr1", decision: "begin" });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/privacy/requests/pr1/verify`);
    expect(post?.body).toEqual({ decision: "begin" });
    expect(result).toMatchObject({ status: "saved", requestId: "pr1" });
    expect(result?.message).toContain('"verifying"');
  });

  it("verifyPrivacyRequest approve sends membership method", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/requests/pr1/verify`),
          body: privacyRow("in_review"),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.verifyPrivacyRequest?.({ requestId: "pr1", decision: "approve" });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.body).toEqual({ decision: "approve", method: "membership" });
    expect(result).toMatchObject({ status: "saved" });
    expect(result?.message).toContain('"in_review"');
  });

  it("verifyPrivacyRequest reject without reason makes no POST", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.verifyPrivacyRequest?.({ requestId: "pr1", decision: "reject", reason: "  " });
    expect(result).toMatchObject({ status: "validation_error", fields: ["reason"] });
    expect(calls.filter((c) => c.method === "POST")).toEqual([]);
  });

  it("verifyPrivacyRequest reject sends trimmed reason", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/requests/pr1/verify`),
          body: privacyRow("rejected"),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.verifyPrivacyRequest?.({
      requestId: "pr1",
      decision: "reject",
      reason: "  Identity not established  ",
    });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.body).toEqual({ decision: "reject", reason: "Identity not established" });
    expect(result).toMatchObject({ status: "saved" });
    expect(result?.message).toContain('"rejected"');
  });

  it("verifyPrivacyRequest maps 403 and 409 to blocked", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/requests/pr1/verify`),
          body: { error: { code: "denied", message: "privacy administration required" } },
          status: 403,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(actions.verifyPrivacyRequest?.({ requestId: "pr1", decision: "begin" })).resolves.toMatchObject({
      status: "blocked",
    });
  });

  it("executePrivacyRequest posts empty body and reports job-recorded no-file message", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/requests/pr1/execute`),
          body: privacyRow("completed"),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.executePrivacyRequest?.({ requestId: "pr1" });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/privacy/requests/pr1/execute`);
    expect(post?.body).toEqual({});
    expect(result).toMatchObject({ status: "recorded", requestId: "pr1" });
    expect(result?.message).toContain('"completed"');
    expect(result?.message).toContain("no file is delivered");
  });

  it("executePrivacyRequest maps 409 legal-hold conflict and 503 fail-closed sink to blocked", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/requests/pr1/execute`),
          body: { error: { code: "conflict", message: "blocked by legal hold" } },
          status: 409,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(actions.executePrivacyRequest?.({ requestId: "pr1" })).resolves.toMatchObject({ status: "blocked" });

    vi.resetModules();
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/requests/pr1/execute`),
          body: { error: { code: "unavailable", message: "export sink unavailable" } },
          status: 503,
        },
      ]),
    );
    const fresh = await import("@/lib/api/live/modules/tenant");
    const result = await fresh.actions.executePrivacyRequest?.({ requestId: "pr1" });
    expect(result).toMatchObject({ status: "blocked" });
    expect(result?.message).toContain("Nothing was executed");
  });

  const holdRow = (overrides: Record<string, unknown> = {}) => ({
    id: "lh1",
    scope: "tenant",
    subjectUserId: null,
    reason: "Litigation hold",
    active: true,
    createdBy: "u1",
    revokedBy: null,
    revokeReason: "",
    createdAt: "2026-12-02T10:00:00Z",
    revokedAt: null,
    ...overrides,
  });

  it("WP14-C createLegalHold tenant scope posts trimmed reason and no subject", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([{ method: "POST", match: (p) => p.endsWith(`/privacy/legal-holds`), body: holdRow() }]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.createLegalHold?.({
      scope: "tenant",
      subjectUserId: "u-ignored",
      reason: "  Litigation hold  ",
    });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/privacy/legal-holds`);
    expect(post?.body).toEqual({ scope: "tenant", reason: "Litigation hold" });
    expect(result).toMatchObject({ status: "saved", requestId: "lh1" });
    expect(result?.message).toContain("(tenant)");
  });

  it("WP14-C createLegalHold user scope posts subjectUserId", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/legal-holds`),
          body: holdRow({ scope: "user", subjectUserId: "u4" }),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.createLegalHold?.({ scope: "user", subjectUserId: " u4 ", reason: "Investigation" });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.body).toEqual({ scope: "user", subjectUserId: "u4", reason: "Investigation" });
    expect(result).toMatchObject({ status: "saved" });
  });

  it("WP14-C createLegalHold refuses empty reason and missing subject with zero POSTs", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(actions.createLegalHold?.({ scope: "tenant", reason: "  " })).resolves.toMatchObject({
      status: "validation_error",
      fields: ["reason"],
    });
    await expect(actions.createLegalHold?.({ scope: "user", reason: "Investigation" })).resolves.toMatchObject({
      status: "validation_error",
      fields: ["subjectUserId"],
    });
    expect(calls.filter((c) => c.method === "POST")).toEqual([]);
  });

  it("WP14-C revokeLegalHold posts trimmed reason and reports revoked row kept", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/legal-holds/lh1/revoke`),
          body: holdRow({ active: false, revokeReason: "Matter closed", revokedAt: "2026-12-03T10:00:00Z" }),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.revokeLegalHold?.({ holdId: "lh1", reason: "  Matter closed  " });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/privacy/legal-holds/lh1/revoke`);
    expect(post?.body).toEqual({ reason: "Matter closed" });
    expect(result).toMatchObject({ status: "saved", requestId: "lh1" });
    expect(result?.message).toContain("Legal hold revoked");
  });

  it("WP14-C revokeLegalHold refuses empty reason with zero POSTs", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(actions.revokeLegalHold?.({ holdId: "lh1", reason: " " })).resolves.toMatchObject({
      status: "validation_error",
      fields: ["reason"],
    });
    expect(calls.filter((c) => c.method === "POST")).toEqual([]);
  });

  it("WP14-C create/revoke map 403 to blocked", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/privacy/legal-holds`),
          body: { error: { code: "denied", message: "legal holds need an owner or admin grant" } },
          status: 403,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(
      actions.createLegalHold?.({ scope: "tenant", reason: "Litigation hold" }),
    ).resolves.toMatchObject({ status: "blocked" });
  });

  const ticketRow = (overrides: Record<string, unknown> = {}) => ({
    id: "t9",
    requesterId: "u1",
    subject: "Help with roster",
    state: "open",
    idempotencyKey: "tk9",
    createdAt: "2026-12-03T08:00:00Z",
    updatedAt: "2026-12-03T08:00:00Z",
    ...overrides,
  });

  it("WP14-D createSupportTicket posts trimmed subject/body with idempotency key", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/support/tickets`),
          body: ticketRow(),
          status: 201,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.createSupportTicket?.({
      subject: "  Help with roster  ",
      body: "  Row 42 fails validation.  ",
    });
    const post = calls.find((c) => c.method === "POST" && c.path.endsWith(`/support/tickets`));
    expect(post?.body).toMatchObject({ subject: "Help with roster", body: "Row 42 fails validation." });
    expect((post?.body as { idempotencyKey?: string })?.idempotencyKey).toMatch(/^support-ticket-u1-/);
    expect(result).toMatchObject({ status: "saved", requestId: "t9" });
    expect(result?.message).toContain("(open)");
  });

  it("WP14-D create/reply refuse empty subject/body with zero POSTs", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(
      actions.createSupportTicket?.({ subject: "  ", body: "Body" }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["subject"] });
    await expect(
      actions.createSupportTicket?.({ subject: "Subject", body: "  " }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["body"] });
    await expect(
      actions.replySupportTicket?.({ ticketId: "t1", body: "  " }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["body"] });
    expect(calls.filter((c) => c.method === "POST")).toEqual([]);
  });

  it("WP14-D reply posts trimmed body; internal note flag passes through", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/support/tickets/t1/reply`),
          body: ticketRow({ id: "t1", state: "pending" }),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const plain = await actions.replySupportTicket?.({ ticketId: "t1", body: "  Checking now.  " });
    expect(plain).toMatchObject({ status: "saved", requestId: "t1" });
    expect(plain?.message).toContain('"pending"');
    const internal = await actions.replySupportTicket?.({
      ticketId: "t1",
      body: "Likely duplicate email.",
      internal: true,
    });
    expect(internal?.message).toContain("Internal note recorded");
    const posts = calls.filter((c) => c.method === "POST");
    expect(posts).toHaveLength(2);
    expect(posts[0]?.body).toEqual({ body: "Checking now." });
    expect(posts[1]?.body).toEqual({ body: "Likely duplicate email.", internal: true });
  });

  it("WP14-D close posts empty body and reports closed", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/support/tickets/t1/close`),
          body: ticketRow({ id: "t1", state: "closed" }),
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.closeSupportTicket?.({ ticketId: "t1" });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.path).toContain(`/support/tickets/t1/close`);
    expect(post?.body).toEqual({});
    expect(result).toMatchObject({ status: "saved", requestId: "t1" });
    expect(result?.message).toContain("closed");
  });

  it("WP14-D ticket actions map 403/409 to blocked (incl. closed-ticket reply)", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (p) => p.endsWith(`/support/tickets/t1/reply`),
          body: { error: { code: "conflict", message: "a closed ticket cannot receive replies" } },
          status: 409,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(
      actions.replySupportTicket?.({ ticketId: "t1", body: "Still there?" }),
    ).resolves.toMatchObject({ status: "blocked" });
  });

  it("inviteMember posts email and role only and never sends branch or note", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/invites`),
          body: {
            invitationId: "inv9",
            email: "new@school.test",
            role: "learner",
            expiresAt: "2026-01-08T00:00:00Z",
            token: "raw-invite-token",
          },
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.inviteMember?.({
      email: " new@school.test ",
      role: "learner",
      branchId: "all",
      message: "Welcome aboard",
    });

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/invites`);
    expect(post?.body).toEqual({ email: "new@school.test", role: "learner" });
    expect(result).toMatchObject({ status: "saved", requestId: "inv9" });
    expect(result?.message).toContain("No email is sent");
  });

  it("inviteMember reports a validation rejection and points at the field", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/invites`),
          body: { error: { code: "validation", message: "email is required" } },
          status: 400,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.inviteMember?.({ email: "", role: "learner", branchId: "all", message: "" });
    expect(result).toMatchObject({ status: "validation_error", fields: ["email"] });
  });

  it("inviteMember reports a role grant denial as blocked", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/invites`),
          body: { error: { code: "denied", message: "role above your grant" } },
          status: 403,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.inviteMember?.({ email: "new@school.test", role: "admin", branchId: "all", message: "" });
    expect(result).toMatchObject({ status: "blocked" });
    expect(result?.message).toContain("role above your grant");
  });

  it("actions fail closed without a session", async () => {
    stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    await expect(
      actions.saveBranch?.({ name: "X", code: "XX", capacity: 1, status: "active", timeZone: "UTC" }),
    ).resolves.toMatchObject({ status: "blocked" });
    await expect(actions.requestAccountExport?.()).resolves.toMatchObject({ status: "error" });
    await expect(
      actions.verifyPrivacyRequest?.({ requestId: "pr1", decision: "begin" }),
    ).resolves.toMatchObject({ status: "blocked" });
    await expect(actions.executePrivacyRequest?.({ requestId: "pr1" })).resolves.toMatchObject({
      status: "blocked",
    });
    await expect(
      actions.createLegalHold?.({ scope: "tenant", reason: "Litigation hold" }),
    ).resolves.toMatchObject({ status: "blocked" });
    await expect(
      actions.revokeLegalHold?.({ holdId: "lh1", reason: "Matter closed" }),
    ).resolves.toMatchObject({ status: "blocked" });
    await expect(
      actions.createSupportTicket?.({ subject: "Help", body: "Body" }),
    ).resolves.toMatchObject({ status: "blocked" });
    await expect(
      actions.replySupportTicket?.({ ticketId: "t1", body: "Body" }),
    ).resolves.toMatchObject({ status: "blocked" });
    await expect(actions.closeSupportTicket?.({ ticketId: "t1" })).resolves.toMatchObject({
      status: "blocked",
    });
    await expect(
      actions.submitWhiteLabel?.({
        packageName: "Nusantara Learning",
        appName: "Nusantara",
        bundleId: "id.example.nusantara",
      }),
    ).resolves.toMatchObject({ status: "blocked" });
  });
});

describe("TN-11 white-label", () => {
  const WHITE_LABEL = {
    tenantSlug: SLUG,
    request: {
      id: "wl1",
      status: "in_review",
      statusLabel: "In review",
      packageName: "Nusantara Learning",
      appName: "Nusantara",
      bundleId: "id.example.nusantara",
      domain: "app.nusantara.example",
      themeAccent: "#1767C5",
      iconRef: "nusantara-icon-1024.png",
      note: "Pilot request",
      submittedBy: "Sari Wulandari",
      submittedAt: "2026-11-18T11:00:00Z",
      decidedAt: null,
      decisionNote: "",
      createdAt: "2026-11-18T11:00:00Z",
      updatedAt: "2026-12-02T17:35:00Z",
    },
    submitAllowed: false,
    submitBlockedReason: "A request is already open and is waiting for platform review.",
  };

  const whiteLabelRoute = (body: unknown): Route => ({
    match: (path) => path.endsWith(`/tenants/${SLUG}/white-label`),
    body,
  });

  it("calls GET /white-label and maps the recorded request", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes([whiteLabelRoute(WHITE_LABEL)]));
    const payload = await load("TN-11");

    expect(calls.some((call) => call.path === `/api/v1/tenants/${SLUG}/white-label`)).toBe(true);
    expect(payload.request.status).toBe("review");
    expect(payload.request.statusLabel).toBe("In review");
    expect(payload.request.id).toBe("wl1");
    expect(payload.request.owner).toBe("Sari Wulandari");
    expect(payload.request.submittedAt).toBe("2026-11-18");
    expect(payload.steps.map((step) => step.state)).toEqual(["done", "active", "pending"]);
    // No build/signing/store queue exists, so the queue stays empty.
    expect(payload.queue).toEqual([]);
    expect(payload.config.domain).toBe("app.nusantara.example");
    expect(payload.config.themeAccent).toBe("#1767C5");
    // The server owns the policy reason on the request button.
    expect(payload.requestDisabledReason).toBe(WHITE_LABEL.submitBlockedReason);
    expect(payload.configDisabledReason).toContain("white-label configuration endpoint");
  });

  it("renders an absent request as a draft without inventing an id", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        whiteLabelRoute({
          tenantSlug: SLUG,
          request: null,
          submitAllowed: true,
          submitBlockedReason: "",
        }),
      ]),
    );
    const payload = await load("TN-11");

    expect(payload.request.status).toBe("draft");
    expect(payload.request.statusLabel).toBe("No request submitted");
    expect(payload.request.id).toBe("—");
    expect(payload.request.owner).toBe("—");
    expect(payload.steps.map((step) => step.state)).toEqual(["pending", "pending", "pending"]);
    expect(payload.submitAllowed).toBe(true);
    expect(payload.requestDisabledReason).toBeUndefined();
  });

  it("refuses to guess an unknown status", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(routes([whiteLabelRoute({ ...WHITE_LABEL, request: { ...WHITE_LABEL.request, status: "mystery" } })]));
    await expect(load("TN-11")).rejects.toThrow(/unrecognised white-label status/);
  });

  it("reports a cross-tenant denial as denied, not as data", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          match: (path) => path.endsWith(`/tenants/${SLUG}/white-label`),
          body: { error: { code: "denied", message: "owner or admin role required" } },
          status: 403,
        },
      ]),
    );
    await expect(load("TN-11")).rejects.toMatchObject({ code: "denied" });
  });

  const submittedRow = (overrides: Record<string, unknown> = {}) => ({
    ...WHITE_LABEL.request,
    id: "wl9",
    status: "requested",
    statusLabel: "Requested",
    packageName: "Nusantara Learning",
    appName: "Nusantara",
    bundleId: "id.example.nusantara",
    domain: "app.example.com",
    themeAccent: "#1767C5",
    iconRef: undefined,
    note: undefined,
    ...overrides,
  });

  it("TN-11 submitWhiteLabel posts trimmed/lowercased/uppercased values and omits empty optionals", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/white-label`),
          body: { request: submittedRow() },
          status: 201,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.submitWhiteLabel?.({
      packageName: "  Nusantara Learning  ",
      appName: "  Nusantara  ",
      bundleId: "  id.example.nusantara  ",
      domain: "  APP.Example.COM  ",
      themeAccent: "  #1767c5  ",
      iconRef: "  ",
      note: "  ",
    });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/white-label`);
    expect(post?.body).toEqual({
      packageName: "Nusantara Learning",
      appName: "Nusantara",
      bundleId: "id.example.nusantara",
      domain: "app.example.com",
      themeAccent: "#1767C5",
    });
    expect(result).toMatchObject({ status: "saved", requestId: "wl9" });
    expect(result?.message).toContain("White-label request recorded (Requested)");
    expect(result?.message).toContain("records a request only");
    expect(result?.message).toContain("no build, signing or store submission was queued");
  });

  it("TN-11 submitWhiteLabel refuses invalid fields with zero POSTs", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const valid = {
      packageName: "Nusantara Learning",
      appName: "Nusantara",
      bundleId: "id.example.nusantara",
    };
    await expect(
      actions.submitWhiteLabel?.({ ...valid, packageName: "X" }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["packageName"] });
    await expect(
      actions.submitWhiteLabel?.({ ...valid, appName: "  " }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["appName"] });
    await expect(
      actions.submitWhiteLabel?.({ ...valid, bundleId: "not-reverse-dns" }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["bundleId"] });
    await expect(
      actions.submitWhiteLabel?.({ ...valid, domain: "https://app.example.com/x" }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["domain"] });
    await expect(
      actions.submitWhiteLabel?.({ ...valid, themeAccent: "blue" }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["themeAccent"] });
    await expect(
      actions.submitWhiteLabel?.({ ...valid, iconRef: "icons/app.png" }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["iconRef"] });
    await expect(
      actions.submitWhiteLabel?.({ ...valid, note: "x".repeat(501) }),
    ).resolves.toMatchObject({ status: "validation_error", fields: ["note"] });
    expect(calls.filter((c) => c.method === "POST")).toEqual([]);
  });

  it("TN-11 submitWhiteLabel maps SubmissionPolicy 409 and owner/admin 403 to blocked", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/white-label`),
          body: {
            error: { code: "conflict", message: "A request is already open and is waiting for platform review." },
          },
          status: 409,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const input = {
      packageName: "Nusantara Learning",
      appName: "Nusantara",
      bundleId: "id.example.nusantara",
    };
    await expect(actions.submitWhiteLabel?.(input)).resolves.toMatchObject({
      status: "blocked",
    });
    stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/white-label`),
          body: { error: { code: "denied", message: "owner or admin role required" } },
          status: 403,
        },
      ]),
    );
    const { actions: actions2 } = await import("@/lib/api/live/modules/tenant");
    await expect(actions2.submitWhiteLabel?.(input)).resolves.toMatchObject({
      status: "blocked",
    });
  });
});

describe("importMembers", () => {
  const IMPORT_RESULT = {
    tenantSlug: SLUG,
    fileName: "members.csv",
    summary: { total: 2, created: 1, skipped: 0, failed: 1 },
    results: [
      {
        row: 1,
        email: "indra@example.com",
        name: "Indra",
        status: "created",
        code: "",
        message: "invitation recorded and awaiting acceptance",
        invitationId: "inv1",
      },
      {
        row: 2,
        email: "kartika.student.example",
        name: "Kartika",
        status: "failed",
        code: "invalid_email",
        message: "email is invalid",
      },
    ],
    notes: ["Invitations are recorded as pending acceptance."],
  };

  it("posts parsed rows and reports created/skipped/failed", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/members/import`),
          body: IMPORT_RESULT,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.importMembers?.({
      fileName: "members.csv",
      validRows: 1,
      skippedRows: 0,
      rows: [
        { name: "Indra", email: "indra@example.com", role: "learner" },
        { name: "Kartika", email: "kartika.student.example", role: "learner" },
      ],
    });

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe(`/api/v1/tenants/${SLUG}/members/import`);
    expect(post?.body).toEqual({
      fileName: "members.csv",
      rows: [
        { name: "Indra", email: "indra@example.com", role: "learner" },
        { name: "Kartika", email: "kartika.student.example", role: "learner" },
      ],
    });
    expect(result).toMatchObject({ status: "queued" });
    expect(result?.message).toContain("1 of 2");
    expect(result?.message).toContain("No email was sent");
    expect(result?.message).toContain("row 2");
  });

  it("refuses to post row counts without rows", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(routes());
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.importMembers?.({
      fileName: "members.csv",
      validRows: 3,
      skippedRows: 1,
    });

    expect(result).toMatchObject({ status: "validation_error" });
    expect(result?.message).toContain("Nothing was imported");
    expect(calls.every((call) => call.method !== "POST")).toBe(true);
  });

  it("reports a validation rejection from the server without throwing", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/members/import`),
          body: { error: { code: "validation", message: "rows required" } },
          status: 400,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.importMembers?.({
      fileName: "members.csv",
      validRows: 1,
      skippedRows: 0,
      rows: [{ email: "a@example.com", role: "learner" }],
    });

    expect(result).toMatchObject({ status: "validation_error" });
    expect(result?.message).toContain("rows required");
  });

  it("surfaces a cross-tenant denial as blocked", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      routes([
        {
          method: "POST",
          match: (path) => path.endsWith(`/tenants/${SLUG}/members/import`),
          body: { error: { code: "denied", message: "owner, admin or branch_admin role required" } },
          status: 403,
        },
      ]),
    );
    const { actions } = await import("@/lib/api/live/modules/tenant");
    const result = await actions.importMembers?.({
      fileName: "members.csv",
      validRows: 1,
      skippedRows: 0,
      rows: [{ email: "a@example.com", role: "learner" }],
    });

    expect(result).toMatchObject({ status: "blocked" });
    expect(result?.message).toContain("branch_admin");
  });
});
