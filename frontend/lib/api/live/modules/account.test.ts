import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * Team Account & Auth live adapter: AU-02 profile/preferences/sessions/deletion
 * and AU-03 invitations, plus the four actions wired to the Go API.
 *
 * Each test proves the documented endpoint is called, the server values are
 * mapped, and nothing the API does not send is invented.
 */

const TOKEN = "test-token";

interface Route {
  method?: string;
  match: (path: string) => boolean;
  body?: unknown;
  status?: number;
}

function stubApi(routes: Route[]) {
  const calls: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const method = init?.method ?? "GET";
    calls.push({ method, path: url.pathname, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    const route = routes.find(
      (candidate) => (candidate.method ?? "GET") === method && candidate.match(url.pathname),
    );
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), { status: 404 });
    }
    if (route.status === 204) return new Response(null, { status: 204 });
    const status = route.status ?? 200;
    if (status >= 400) {
      return new Response(JSON.stringify(route.body ?? {}), { status });
    }
    return new Response(JSON.stringify({ data: route.body }), { status });
  });
  return calls;
}

const ME = {
  user: { id: "u1", email: "rani@learn.test", displayName: "Rani Puspita", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

const WORKSPACES = {
  memberships: [
    {
      tenantId: "t1",
      tenantName: "Akademi Nusantara",
      slug: "akademi",
      preset: "school",
      lifecycle: "active",
      planName: "Growth",
      role: "owner",
      modes: ["manage"],
      modules: ["learning"],
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
  invitations: [],
  canCreate: true,
};

const BRANCHES = { tenantSlug: "akademi", branches: [] };

const PREFERENCES = {
  preferences: {
    locale: "en",
    timeZone: "Asia/Makassar",
    emailNotifications: true,
    productUpdates: false,
    updatedAt: "2026-03-01T00:00:00Z",
    stored: true,
  },
};

const SESSIONS = {
  sessions: [
    {
      id: "s1",
      device: "",
      browser: "",
      location: "",
      current: true,
      lastActiveAt: "",
      createdAt: "2026-03-01T00:00:00Z",
      expiresAt: "2026-03-08T00:00:00Z",
    },
    {
      id: "s2",
      device: "Pixel 8",
      browser: "",
      location: "",
      current: false,
      lastActiveAt: "2026-03-02T00:00:00Z",
      createdAt: "2026-03-01T00:00:00Z",
      expiresAt: "2026-03-08T00:00:00Z",
    },
  ],
};

const PRIVACY_EXPORTS = [
  {
    id: "pe-old",
    kind: "export",
    state: "rejected",
    subjectUserId: "u1",
    idempotencyKey: "k-old",
    requestedBy: "u1",
    verifiedAt: null,
    verifiedBy: null,
    executedAt: null,
    exportJobRef: "",
    note: "",
    createdAt: "2026-03-01T00:00:00Z",
    updatedAt: "2026-03-01T00:00:00Z",
  },
  {
    id: "pe-other",
    kind: "export",
    state: "completed",
    subjectUserId: "u2",
    idempotencyKey: "k-other",
    requestedBy: "u2",
    verifiedAt: null,
    verifiedBy: null,
    executedAt: null,
    exportJobRef: "",
    note: "",
    createdAt: "2026-03-05T00:00:00Z",
    updatedAt: "2026-03-05T00:00:00Z",
  },
  {
    id: "pe-latest",
    kind: "export",
    state: "in_review",
    subjectUserId: "u1",
    idempotencyKey: "k-latest",
    requestedBy: "u1",
    verifiedAt: null,
    verifiedBy: null,
    executedAt: null,
    exportJobRef: "",
    note: "",
    createdAt: "2026-03-04T00:00:00Z",
    updatedAt: "2026-03-04T00:00:00Z",
  },
  {
    id: "pd1",
    kind: "delete",
    state: "requested",
    subjectUserId: "u1",
    idempotencyKey: "k-del",
    requestedBy: "u1",
    verifiedAt: null,
    verifiedBy: null,
    executedAt: null,
    exportJobRef: "",
    note: "",
    createdAt: "2026-03-06T00:00:00Z",
    updatedAt: "2026-03-06T00:00:00Z",
  },
];

const NO_DELETION = { request: null };
const DELETION = { request: { id: "d1", status: "pending_verification", requestedAt: "2026-03-03T00:00:00Z" } };

const INVITATIONS = {
  invitations: [
    {
      id: "inv1",
      tenantName: "Cendekia University",
      slug: "cendekia",
      preset: "higher_ed",
      role: "instructor",
      invitedBy: "",
      expiresAt: "2026-04-01T00:00:00Z",
      status: "pending",
    },
    {
      id: "inv2",
      tenantName: "Komunitas Belajar",
      slug: "komunitas",
      preset: "community",
      role: "moderator",
      invitedBy: "",
      expiresAt: "2025-12-01T00:00:00Z",
      status: "expired",
    },
  ],
};

function accountRoutes(extra: Route[] = []): Route[] {
  return [
    { match: (p) => p.endsWith("/auth/me"), body: ME },
    { match: (p) => p.endsWith("/account/preferences"), body: PREFERENCES },
    { match: (p) => p.endsWith("/account/sessions"), body: SESSIONS },
    { match: (p) => p.endsWith("/account/deletion-request"), body: NO_DELETION },
    ...extra,
  ];
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("AU-02 account profile", () => {
  it("maps saved preferences, sessions and the absence of a deletion request", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(accountRoutes());
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();

    expect(payload.user.email).toBe("rani@learn.test");
    expect(payload.preferences).toEqual({
      locale: "en",
      timeZone: "Asia/Makassar",
      emailNotifications: true,
      productUpdates: false,
    });
    expect(payload.sessions).toHaveLength(2);
    // Uncaptured fields are labelled honestly, not guessed.
    expect(payload.sessions[0]?.device).toBe("Unrecognised device");
    expect(payload.sessions[1]?.device).toBe("Pixel 8");
    expect(payload.sessions[0]?.browser).toBe("Not recorded");
    expect(payload.sessions[0]?.location).toBe("Not recorded");
    expect(payload.deletionRequest).toBeUndefined();
    // No export endpoint: the profile never claims a queued export.
    expect(payload.exportRequest).toBeUndefined();
    expect(calls.some((call) => call.path.endsWith("/account/sessions"))).toBe(true);
  });

  it("reports a recorded deletion request with its real status", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), "http://api.test");
      const method = init?.method ?? "GET";
      const body = url.pathname.endsWith("/account/deletion-request") && method === "GET" ? DELETION : null;
      if (body) return new Response(JSON.stringify({ data: body }), { status: 200 });
      const route = accountRoutes().find(
        (candidate) => (candidate.method ?? "GET") === method && candidate.match(url.pathname),
      );
      if (!route) return new Response(null, { status: 404 });
      return new Response(JSON.stringify({ data: route.body }), { status: 200 });
    });
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();

    expect(payload.deletionRequest).toEqual({
      status: "pending_verification",
      requestedAt: "2026-03-03T00:00:00Z",
    });
  });

  it("fails closed without a token and makes no request", async () => {
    const calls = stubApi([]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    await expect(loaders["AU-02"]!()).rejects.toMatchObject({ code: "unavailable" });
    expect(calls).toEqual([]);
  });

  it("reads back only the caller's latest export in the active workspace", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi([
      ...accountRoutes([
        { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
        { match: (p) => p.includes("/branches"), body: BRANCHES },
        { match: (p) => p.endsWith("/tenants/akademi/privacy/requests"), body: PRIVACY_EXPORTS },
      ]),
    ]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();

    // Latest own export (in_review → queued) wins over the rejected older row;
    // another subject's completed export is never claimed.
    expect(payload.exportRequest).toEqual({
      id: "pe-latest",
      status: "queued",
      requestedAt: "2026-03-04T00:00:00Z",
    });
    expect(payload.preferences.locale).toBe("en");
    expect(payload.sessions).toHaveLength(2);
  });

  it("maps a rejected latest own export to denied instead of dropping it", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const rejectedOnly = [PRIVACY_EXPORTS[0]];
    stubApi([
      ...accountRoutes([
        { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
        { match: (p) => p.includes("/branches"), body: BRANCHES },
        { match: (p) => p.endsWith("/tenants/akademi/privacy/requests"), body: rejectedOnly },
      ]),
    ]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();

    expect(payload.exportRequest).toEqual({
      id: "pe-old",
      status: "denied",
      requestedAt: "2026-03-01T00:00:00Z",
    });
  });

  it("maps a completed latest own export to ready", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const completed = [
      {
        ...PRIVACY_EXPORTS[1],
        id: "pe-ready",
        subjectUserId: "u1",
        requestedBy: "u1",
        createdAt: "2026-03-07T00:00:00Z",
        updatedAt: "2026-03-07T00:00:00Z",
      },
    ];
    stubApi([
      ...accountRoutes([
        { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
        { match: (p) => p.includes("/branches"), body: BRANCHES },
        { match: (p) => p.endsWith("/tenants/akademi/privacy/requests"), body: completed },
      ]),
    ]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();
    expect(payload.exportRequest).toEqual({
      id: "pe-ready",
      status: "ready",
      requestedAt: "2026-03-07T00:00:00Z",
    });
  });

  it("keeps a legal-hold latest own export queued, not denied", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const held = [
      {
        ...PRIVACY_EXPORTS[2],
        id: "pe-hold",
        state: "blocked_legal_hold",
        createdAt: "2026-03-08T00:00:00Z",
        updatedAt: "2026-03-08T00:00:00Z",
      },
    ];
    stubApi([
      ...accountRoutes([
        { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
        { match: (p) => p.includes("/branches"), body: BRANCHES },
        { match: (p) => p.endsWith("/tenants/akademi/privacy/requests"), body: held },
      ]),
    ]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();
    expect(payload.exportRequest).toEqual({
      id: "pe-hold",
      status: "queued",
      requestedAt: "2026-03-08T00:00:00Z",
    });
  });

  it("never claims a row requested by me for another subject", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const rows = [
      PRIVACY_EXPORTS[2],
      {
        ...PRIVACY_EXPORTS[1],
        id: "pe-for-other",
        subjectUserId: "u2",
        requestedBy: "u1",
        createdAt: "2026-03-09T00:00:00Z",
        updatedAt: "2026-03-09T00:00:00Z",
      },
    ];
    stubApi([
      ...accountRoutes([
        { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
        { match: (p) => p.includes("/branches"), body: BRANCHES },
        { match: (p) => p.endsWith("/tenants/akademi/privacy/requests"), body: rows },
      ]),
    ]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();
    // Server also returns rows merely requested for another subject; only
    // subjectUserId === me.id may become the badge, however new the other row is.
    expect(payload.exportRequest).toEqual({
      id: "pe-latest",
      status: "queued",
      requestedAt: "2026-03-04T00:00:00Z",
    });
  });

  it("survives a failure on the privacy list and keeps the profile intact", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi([
      ...accountRoutes([
        { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
        { match: (p) => p.includes("/branches"), body: BRANCHES },
        {
          match: (p) => p.endsWith("/tenants/akademi/privacy/requests"),
          body: { error: { code: "denied", message: "privacy access denied" } },
          status: 403,
        },
      ]),
    ]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-02"]!();

    expect(payload.exportRequest).toBeUndefined();
    expect(payload.user.email).toBe("rani@learn.test");
    expect(payload.preferences.locale).toBe("en");
    expect(payload.sessions).toHaveLength(2);
  });
});

describe("AU-03 invitations", () => {
  it("lists invitations addressed to the account and labels an unknown inviter", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi([
      { match: (p) => p.endsWith("/auth/me"), body: ME },
      { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
      { match: (p) => p.includes("/branches"), body: BRANCHES },
      { match: (p) => p.endsWith("/account/invitations"), body: INVITATIONS },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/account");
    const payload = await loaders["AU-03"]!();

    expect(payload.memberships).toHaveLength(1);
    expect(payload.invitations).toHaveLength(2);
    expect(payload.invitations[0]).toMatchObject({
      id: "inv1",
      tenantName: "Cendekia University",
      role: "Instructor",
      invitedBy: "Not disclosed",
      status: "pending",
    });
    expect(payload.invitations[1]?.status).toBe("expired");
    // No last-used projection exists, so no recent tenant is invented.
    expect(payload.recentTenants).toEqual([]);
  });
});

describe("account actions", () => {
  it("saves preferences with PUT /account/preferences", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi([{ method: "PUT", match: (p) => p.endsWith("/account/preferences"), body: PREFERENCES }]);
    const { actions } = await import("@/lib/api/live/modules/account");
    const result = await actions.updatePreferences!({
      locale: "en",
      timeZone: "Asia/Makassar",
      emailNotifications: true,
      productUpdates: false,
    });

    expect(result.status).toBe("saved");
    const call = calls.find((item) => item.method === "PUT");
    expect(call?.path).toBe("/api/v1/account/preferences");
    expect(call?.body).toEqual({
      locale: "en",
      timeZone: "Asia/Makassar",
      emailNotifications: true,
      productUpdates: false,
    });
  });

  it("returns a validation message instead of claiming a save", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi([
      {
        method: "PUT",
        match: (p) => p.endsWith("/account/preferences"),
        status: 400,
        body: { error: { code: "validation", message: "locale must be one of: id, en" } },
      },
    ]);
    const { actions } = await import("@/lib/api/live/modules/account");
    const result = await actions.updatePreferences!({
      locale: "fr" as "en",
      timeZone: "Asia/Jakarta",
      emailNotifications: false,
      productUpdates: false,
    });
    expect(result.status).toBe("error");
    expect(result.message).toMatch(/locale/);
  });

  it("revokes a session with DELETE /account/sessions/{id}", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi([
      { method: "DELETE", match: (p) => p.includes("/account/sessions/s2"), status: 204 },
    ]);
    const { actions } = await import("@/lib/api/live/modules/account");
    const result = await actions.revokeSession!({ sessionId: "s2" });

    expect(result.status).toBe("revoked");
    expect(calls[0]).toMatchObject({ method: "DELETE", path: "/api/v1/account/sessions/s2" });
  });

  it("reports a refused revocation as an error, not as revoked", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi([
      {
        method: "DELETE",
        match: (p) => p.includes("/account/sessions/"),
        status: 400,
        body: { error: { code: "validation", message: "the current session must be ended by signing out" } },
      },
    ]);
    const { actions } = await import("@/lib/api/live/modules/account");
    const result = await actions.revokeSession!({ sessionId: "s1" });
    expect(result.status).toBe("error");
    expect(result.message).toMatch(/signing out/);
  });

  it("records a deletion request without claiming deletion", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi([
      {
        method: "POST",
        match: (p) => p.endsWith("/account/deletion-request"),
        status: 201,
        body: DELETION,
      },
    ]);
    const { actions } = await import("@/lib/api/live/modules/account");
    const result = await actions.requestAccountDeletion!({ confirmation: "DELETE" });

    expect(result.status).toBe("recorded");
    expect(result.message).toMatch(/Nothing has been deleted/);
    expect(calls[0]?.body).toEqual({ confirmation: "DELETE" });
  });

  it("declines an invitation with the documented endpoint", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi([
      {
        method: "POST",
        match: (p) => p.includes("/tenant-invitations/inv1/decline"),
        body: { status: "declined", invitationId: "inv1" },
      },
    ]);
    const { actions } = await import("@/lib/api/live/modules/account");
    const result = await actions.declineInvitation!("inv1");

    expect(result.status).toBe("declined");
    expect(calls[0]?.path).toBe("/api/v1/tenant-invitations/inv1/decline");
  });

  it("maps a missing invitation to expired", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi([
      {
        method: "POST",
        match: (p) => p.includes("/decline"),
        status: 404,
        body: { error: { code: "not_found", message: "invitation not found" } },
      },
    ]);
    const { actions } = await import("@/lib/api/live/modules/account");
    const result = await actions.declineInvitation!("gone");
    expect(result.status).toBe("expired");
  });
});
