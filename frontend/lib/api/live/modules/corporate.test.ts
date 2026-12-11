import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * Live adapter tests for Corporate + Community.
 *
 * Same contract as `sectors.test.ts`: call the live module directly, stub
 * `fetch` with payloads copied from the Go handlers, and prove the documented
 * path, the mapped values and the honest handling of missing fields.
 */

const TOKEN = "test-token";

interface Route {
  method?: "GET" | "POST";
  match: (path: string, search: URLSearchParams) => boolean;
  body: unknown;
  status?: number;
}

interface Call {
  method: string;
  path: string;
  search: string;
  body: string | null;
}

function stubApi(routes: Route[]) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const method = (init?.method ?? "GET").toUpperCase();
    calls.push({
      method,
      path: url.pathname,
      search: url.search,
      body: typeof init?.body === "string" ? init.body : null,
    });
    const route = routes.find(
      (candidate) => (candidate.method ?? "GET") === method && candidate.match(url.pathname, url.searchParams),
    );
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), {
        status: 404,
      });
    }
    const status = route.status ?? 200;
    const payload = status >= 400 ? route.body : { data: route.body };
    return new Response(JSON.stringify(payload), { status });
  });
  return calls;
}

const ME = {
  user: { id: "u1", email: "owner@corp.test", displayName: "Rani Kusuma", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

const WORKSPACES = {
  memberships: [
    {
      tenantId: "t1",
      tenantName: "Nusantara Manufacturing",
      slug: "nusantara-mfg",
      preset: "corporate",
      lifecycle: "active",
      planName: "Business",
      role: "owner",
      modes: ["manage", "teach", "learn"],
      modules: ["corporate", "community"],
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
  invitations: [],
  canCreate: true,
};

const BRANCHES = {
  tenantSlug: "nusantara-mfg",
  branches: [{ id: "b1", code: "HQ", name: "Head Office", status: "active", timeZone: "Asia/Jakarta", address: "" }],
};

const OVERVIEW = {
  programs: [
    {
      id: "p1",
      name: "Safety 2026",
      description: "Mandatory safety training",
      state: "active",
      createdAt: "2026-01-01T00:00:00Z",
    },
  ],
  competencies: [
    {
      id: "c1",
      code: "SAFE",
      name: "Safe handling",
      description: "",
      scaleMin: 1,
      scaleMax: 5,
      createdAt: "2026-01-01T00:00:00Z",
    },
  ],
  paths: [
    {
      id: "path1",
      programId: "p1",
      name: "Safety path",
      description: "",
      validityDays: 365,
      state: "active",
      items: [{ sequence: 1, title: "Module 1", required: true }],
      createdAt: "2026-01-01T00:00:00Z",
    },
  ],
  assignments: [
    {
      id: "a1",
      pathId: "path1",
      learnerUserId: "u1",
      learnerName: "Dimas Aryo",
      dueAt: "2026-12-20T00:00:00Z",
      state: "assigned",
      completionPercent: 40,
      compliance: "pending",
      createdAt: "2026-01-02T00:00:00Z",
    },
    {
      id: "a2",
      pathId: "path1",
      learnerUserId: "u2",
      learnerName: "Citra Dewi",
      dueAt: "2026-12-01T00:00:00Z",
      state: "assigned",
      completionPercent: 10,
      compliance: "overdue",
      createdAt: "2026-01-02T00:00:00Z",
    },
  ],
};

const COMMUNITY_OVERVIEW = {
  settings: {
    leaderboardOptInEnabled: false,
    requireGuardianConsent: true,
    maxPostLength: 2000,
    postsPerHour: 10,
  },
  groups: [
    {
      id: "g1",
      name: "Parents",
      description: "Guardian space",
      joinPolicy: "open",
      visibility: "tenant",
      state: "active",
      createdAt: "2026-01-01T00:00:00Z",
    },
  ],
  events: [
    {
      id: "e1",
      groupId: "g1",
      title: "Meetup",
      description: "",
      startsAt: "2026-12-10T10:00:00Z",
      endsAt: "2026-12-10T12:00:00Z",
      location: "",
      state: "scheduled",
      createdAt: "2026-01-01T00:00:00Z",
    },
  ],
  myMembership: [
    {
      groupId: "g1",
      userId: "u1",
      userName: "Rani Kusuma",
      role: "member",
      state: "active",
      joinedAt: "2026-01-01T00:00:00Z",
      hasConsent: true,
    },
  ],
};

const POSTS = [
  {
    id: "post1",
    groupId: "g1",
    authorUserId: "u2",
    authorName: "Dimas Aryo",
    body: "Hello from the parents group",
    state: "visible",
    createdAt: "2026-12-01T09:00:00Z",
  },
];

const OPEN_REPORT = {
  id: "r1",
  targetType: "post",
  targetId: "post1",
  reporterUserId: "u3",
  reasonCode: "spam",
  note: "Repeated link",
  state: "open",
  createdAt: "2026-12-02T09:00:00Z",
};

const RESOLVED_REPORT = {
  id: "r2",
  targetType: "post",
  targetId: "post1",
  reporterUserId: "u4",
  reasonCode: "harassment",
  state: "resolved",
  resolutionAction: "hide",
  createdAt: "2026-12-03T09:00:00Z",
};

function sessionRoutes(extra: Route[] = []): Route[] {
  return [
    { match: (p) => p.endsWith("/auth/me"), body: ME },
    { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
    { match: (p) => p.includes("/branches"), body: BRANCHES },
    ...extra,
  ];
}

const overviewRoute: Route = { match: (p) => p.endsWith("/corporate/overview"), body: OVERVIEW };
const communityRoute: Route = { match: (p) => p.endsWith("/community/overview"), body: COMMUNITY_OVERVIEW };

function reportsRoutes(overrides?: { open?: unknown[] }) {
  return [
    {
      match: (p, search) => p.endsWith("/community/reports") && search.get("state") === "open",
      body: overrides?.open ?? [OPEN_REPORT],
    },
    {
      match: (p, search) => p.endsWith("/community/reports") && search.get("state") === "resolved",
      body: [RESOLVED_REPORT],
    },
    {
      match: (p, search) => p.endsWith("/community/reports") && search.get("state") === "dismissed",
      body: [],
    },
  ] satisfies Route[];
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("live adapter — corporate programs (CP-01)", () => {
  it("maps real programs and paths as a tenant-wide catalogue, never a group", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([overviewRoute]));

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CP-01"]!();

    expect(calls.every((call) => call.method === "GET")).toBe(true);
    expect(calls.some((call) => call.path.endsWith("/corporate/overview"))).toBe(true);
    expect(payload.variant).toBe("catalogue");
    expect(payload.groups).toEqual([]);
    expect(payload.table.caption).toBe("Training programs");
    expect(payload.table.rows).toHaveLength(1);
    expect(payload.table.rows[0]?.cells.program?.text).toBe("Safety 2026");
    expect(payload.table.rows[0]?.cells.paths?.text).toBe("1");
    expect(payload.table.rows[0]?.cells.items?.text).toBe("1");
    expect(payload.paths).toHaveLength(1);
    expect(payload.paths?.[0]).toMatchObject({
      name: "Safety path",
      programName: "Safety 2026",
      itemCount: 1,
      requiredCount: 1,
      validityDays: 365,
      stateLabel: "Active",
    });
    expect(payload.scope.scopeNotice).toContain("Tenant-wide program metadata");
    expect(payload.notes.some((note) => note.includes("does not model a 'group'"))).toBe(true);
    expect(payload.scope.slug).toBe("nusantara-mfg");
  });

  it("maps an empty overview to the table empty state without inventing rows", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/corporate/overview"),
          body: { programs: [], competencies: [], paths: [], assignments: [] },
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CP-01"]!();

    expect(payload.table.rows).toEqual([]);
    expect(payload.table.emptyTitle).toBe("No training programs");
    expect(payload.paths).toEqual([]);
    expect(payload.groups).toEqual([]);
  });

  it("denies a learner before requesting tenant-wide program metadata", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const learner = {
      ...WORKSPACES,
      memberships: [{ ...WORKSPACES.memberships[0], role: "learner", modes: ["learn"] }],
    };
    const calls = stubApi([
      { match: (p) => p.endsWith("/auth/me"), body: ME },
      { match: (p) => p.endsWith("/account/workspaces"), body: learner },
      { match: (p) => p.includes("/branches"), body: BRANCHES },
    ]);

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    await expect(loaders["CP-01"]!()).rejects.toMatchObject({ code: "denied" });
    expect(calls.some((call) => call.path.endsWith("/corporate/overview"))).toBe(false);
  });

  it("surfaces a 403 as denied, not an empty catalogue", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/corporate/overview"),
          body: { error: { code: "forbidden", message: "Module not entitled" } },
          status: 403,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    await expect(loaders["CP-01"]!()).rejects.toMatchObject({ code: "denied" });
  });

  it("fails closed without a session", async () => {
    stubApi(sessionRoutes());
    const { loaders } = await import("@/lib/api/live/modules/corporate");
    await expect(loaders["CP-01"]!()).rejects.toMatchObject({ code: "unavailable" });
  });
});

describe("live adapter — corporate assignments (CP-02)", () => {
  it("maps compliance and percentage without inventing a path title", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([overviewRoute]));

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CP-02"]!();

    expect(calls.some((call) => call.path.endsWith("/corporate/overview"))).toBe(true);
    expect(payload.assignments[0]?.audience).toBe("Dimas Aryo");
    expect(payload.assignments[0]?.completed).toBe(40);
    expect(payload.assignments[0]?.total).toBe(100);
    expect(payload.assignments[0]?.state).toBe("active");
    expect(payload.assignments[1]?.state).toBe("overdue");
    expect(payload.table.rows[0]?.cells.due?.text).toBe("2026-12-20");
    expect(payload.table.rows[1]?.cells.compliance?.text).toBe("Overdue");
    expect(payload.table.rows[1]?.cells.compliance?.tone).toBe("danger");
  });

  it("surfaces a 403 as denied, not an empty assignment list", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/corporate/overview"),
          body: { error: { code: "forbidden", message: "Module not entitled" } },
          status: 403,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    await expect(loaders["CP-02"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("live adapter — corporate compliance (CP-03)", () => {
  it("groups assignments per learner and blocks the missing override endpoint", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([overviewRoute]));

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CP-03"]!();

    const dimas = payload.rows.find((row) => row.learnerName === "Dimas Aryo");
    const citra = payload.rows.find((row) => row.learnerName === "Citra Dewi");
    expect(dimas).toMatchObject({ required: 1, completed: 0, state: "at_risk" });
    expect(citra).toMatchObject({ required: 1, completed: 0, state: "overdue" });
    expect(payload.counts).toEqual({ compliant: 0, atRisk: 1, overdue: 1 });
    expect(payload.overrideDisabledReason).toContain("no API endpoint");
    expect(payload.notices.some((entry) => entry.title === "Competency framework configured")).toBe(true);
  });
});

describe("live adapter — supervisor team (CP-04)", () => {
  it("derives workload from assignments and shows role/last-active as a dash", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([overviewRoute]));

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CP-04"]!();

    expect(payload.team).toHaveLength(2);
    const citra = payload.team.find((member) => member.name === "Citra Dewi");
    expect(citra?.dueCount).toBe(1);
    expect(citra?.overdueCount).toBe(1);
    expect(citra?.role).toBe("—");
    expect(citra?.lastActive).toBe("—");
    const overdue = payload.metrics.find((metric) => metric.id === "overdue");
    expect(overdue?.value).toBe("1");
    expect(payload.table.rows.find((row) => row.id === "u2")?.cells.state?.text).toBe("Overdue");
  });
});

describe("live adapter — community feed (CM-01)", () => {
  it("marks a post with an open report and never fabricates a reaction count", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        communityRoute,
        { match: (p) => p.endsWith("/community/groups/g1/posts"), body: POSTS },
        ...reportsRoutes(),
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CM-01"]!();

    expect(calls.some((call) => call.path.endsWith("/community/groups/g1/posts"))).toBe(true);
    expect(payload.spaceLabel).toBe("Parents");
    expect(payload.visibility).toBe("public");
    expect(payload.visibilityLabel).toBe("Tenant");
    expect(payload.posts[0]?.author).toBe("Dimas Aryo");
    expect(payload.posts[0]?.reported).toBe(true);
    expect(payload.posts[0]?.reactions).toBe(0);
    expect(payload.notes.some((note) => note.includes("Reactions are not returned"))).toBe(true);
    expect(payload.reportReasons.map((reason) => reason.value)).toEqual(["harassment", "spam", "unsafe"]);
  });
});

describe("live adapter — community groups (CM-02)", () => {
  it("joins groups with their events and own membership, without inventing member counts", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([communityRoute]));

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CM-02"]!();

    expect(payload.groups[0]?.joined).toBe(true);
    expect(payload.groups[0]?.events).toEqual([{ id: "e1", title: "Meetup", at: "2026-12-10T10:00:00Z" }]);
    expect(payload.groups[0]?.members).toBe(0);
    expect(payload.table.rows[0]?.cells.membership?.text).toBe("Joined");
    expect(payload.table.rows[0]?.cells.events?.text).toBe("1");
    expect(payload.notes.some((note) => note.includes("Member counts are not returned"))).toBe(true);
  });
});

describe("live adapter — community achievements (CM-03)", () => {
  it("fails closed because no achievements endpoint exists", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([communityRoute]));

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    await expect(loaders["CM-03"]!()).rejects.toMatchObject({
      code: "unavailable",
      message: expect.stringContaining("no API endpoint"),
    });
    expect(calls.some((call) => call.path.includes("achievement"))).toBe(false);
  });
});

describe("live adapter — community moderation (CM-04)", () => {
  it("reads all three report states and maps the resolved state honestly", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes(reportsRoutes()));

    const { loaders } = await import("@/lib/api/live/modules/corporate");
    const payload = await loaders["CM-04"]!();

    expect(calls.filter((call) => call.path.endsWith("/community/reports"))).toHaveLength(3);
    expect(payload.counts).toEqual({ open: 1, upheld: 1, dismissed: 0 });
    const open = payload.items.find((item) => item.id === "r1");
    expect(open).toMatchObject({ state: "open", reason: "Spam", excerpt: "Repeated link", author: "—" });
    const resolved = payload.items.find((item) => item.id === "r2");
    expect(resolved).toMatchObject({ state: "upheld", stateLabel: "Resolved", appealNote: "Hide" });
  });
});

describe("live actions — community", () => {
  it("files a report with the post target and reason code", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { method: "POST", match: (p) => p.endsWith("/community/reports"), body: OPEN_REPORT },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/corporate");
    const result = await actions.reportCommunityPost!({ postId: "post1", reason: "spam" });

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe("/api/v1/tenants/nusantara-mfg/community/reports");
    expect(JSON.parse(String(post?.body))).toEqual({
      targetType: "post",
      targetId: "post1",
      reasonCode: "spam",
    });
    expect(result.status).toBe("recorded");
  });

  it("requires a reason locally before calling the API", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes());

    const { actions } = await import("@/lib/api/live/modules/corporate");
    const result = await actions.reportCommunityPost!({ postId: "post1", reason: "  " });

    expect(result).toMatchObject({ status: "validation_error", fields: ["postId", "reason"] });
    expect(calls.some((call) => call.method === "POST")).toBe(false);
  });

  it("reads the open report then applies the moderation action", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        ...reportsRoutes(),
        {
          method: "POST",
          match: (p) => p.endsWith("/community/moderation"),
          body: { id: "act1", reportId: "r1", targetType: "post", targetId: "post1", action: "hide", createdAt: "" },
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/corporate");
    const result = await actions.decideModerationItem!({
      itemId: "r1",
      decision: "uphold",
      reason: "Repeated commercial link",
    });

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe("/api/v1/tenants/nusantara-mfg/community/moderation");
    expect(JSON.parse(String(post?.body))).toMatchObject({
      reportId: "r1",
      targetType: "post",
      targetId: "post1",
      action: "hide",
      reason: "Repeated commercial link",
    });
    expect(result.status).toBe("recorded");
  });

  it("refuses a member report instead of guessing the required group id", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes(
        reportsRoutes({ open: [{ ...OPEN_REPORT, id: "r3", targetType: "member" }] }),
      ),
    );

    const { actions } = await import("@/lib/api/live/modules/corporate");
    const result = await actions.decideModerationItem!({
      itemId: "r3",
      decision: "uphold",
      reason: "Repeated commercial link",
    });

    expect(result.status).toBe("blocked");
    expect(result.status === "blocked" && result.message).toContain("group id");
    expect(calls.some((call) => call.method === "POST")).toBe(false);
  });

  it("returns blocked for a compliance override because the API has no endpoint", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes());

    const { actions } = await import("@/lib/api/live/modules/corporate");
    const result = await actions.overrideCompliance!({ learnerId: "u1", reason: "Approved by HR" });

    expect(result.status).toBe("blocked");
    expect(calls.some((call) => call.method === "POST")).toBe(false);
  });

  it("blocks every mutation without a session", async () => {
    stubApi(sessionRoutes());
    const { actions } = await import("@/lib/api/live/modules/corporate");

    const result = await actions.reportCommunityPost!({ postId: "post1", reason: "spam" });
    expect(result.status).toBe("blocked");
  });
});
