import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * PL-07 / PL-08 / PL-09 platform console adapter.
 *
 * Each test proves the documented path is called, the server values are mapped
 * one-to-one, and anything the API does not send is stated instead of invented.
 * A non-operator session (403) must surface as `denied`, never as an empty but
 * plausible payload.
 */

const TOKEN = "operator-token";

interface Route {
  method?: string;
  match: (path: string) => boolean;
  body: unknown;
  status?: number;
}

interface Call {
  path: string;
  method: string;
  body: unknown;
}

function stubApi(routes: Route[]): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const method = (init?.method ?? "GET").toUpperCase();
    calls.push({
      path: url.pathname,
      method,
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    });
    const route = routes.find(
      (candidate) =>
        (candidate.method ?? "GET") === method && candidate.match(url.pathname),
    );
    if (!route) {
      return new Response(
        JSON.stringify({ error: { code: "not_found", message: "no stub" } }),
        { status: 404 },
      );
    }
    if (route.status && route.status >= 400) {
      return new Response(
        JSON.stringify({
          error: { code: "denied", message: String((route.body as { message?: string }).message ?? "denied") },
        }),
        { status: route.status },
      );
    }
    return new Response(JSON.stringify({ data: route.body }), { status: route.status ?? 200 });
  });
  return calls;
}

const ACCESS = {
  role: "platform_admin",
  grants: {
    tenantLifecycle: false,
    planPublish: false,
    whiteLabelBuild: false,
    providerVerify: false,
    supportCaseWrite: false,
    supportApproval: false,
  },
};

const CASE_A = {
  id: "11111111-1111-1111-1111-111111111111",
  tenantId: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
  tenantName: "Sekolah Nusantara",
  tenantSlug: "sekolah",
  subject: "Roster CSV rejected",
  severity: "high",
  status: "open",
  assignee: "",
  openedAt: "2026-12-07T01:30:00Z",
  updatedAt: "2026-12-07T02:00:00Z",
};

const CASE_B = {
  ...CASE_A,
  id: "22222222-2222-2222-2222-222222222222",
  subject: "Invoice question",
  severity: "normal",
  status: "resolved",
};

const QUEUE = {
  asOf: "2026-12-07T09:00:00Z",
  access: ACCESS,
  cases: [CASE_A, CASE_B],
  audit: [
    {
      id: "audit-1",
      actor: "Operator",
      action: "white_label.build.requested",
      target: "build-1",
      reason: "release the approved package",
      at: "2026-12-07T03:00:00Z",
    },
  ],
};

const BUILD = {
  id: "33333333-3333-3333-3333-333333333333",
  tenantId: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
  tenantName: "Sekolah Nusantara",
  tenantSlug: "sekolah",
  packageName: "Nusantara iOS",
  platform: "iOS",
  status: "requested",
  note: "release the approved package",
  submittedAt: "2026-12-07T03:00:00Z",
  updatedAt: "2026-12-07T03:00:00Z",
};

const BUILDS = {
  asOf: "2026-12-07T09:00:00Z",
  access: { ...ACCESS, grants: { ...ACCESS.grants, whiteLabelBuild: true } },
  builds: [BUILD],
};

const TENANTS = {
  tenants: [{ ID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", Name: "Sekolah Nusantara", Slug: "sekolah" }],
};

const SETTINGS = {
  asOf: "2026-12-07T09:00:00Z",
  access: ACCESS,
  groups: [
    {
      id: "platform",
      rows: [
        {
          id: "database",
          owner: "Platform operations",
          state: "configured",
          lastVerifiedAt: "2026-12-07T08:00:00Z",
          secret: { configured: true },
        },
        {
          id: "operator_allowlist",
          owner: "Platform operations",
          state: "configured",
          lastVerifiedAt: null,
          secret: null,
        },
      ],
    },
    {
      id: "payments",
      rows: [
        {
          id: "payment_provider",
          owner: "Finance systems",
          state: "degraded",
          lastVerifiedAt: null,
          secret: { configured: false },
        },
      ],
    },
  ],
};

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

function signIn() {
  window.localStorage.setItem("lms.session.token", TOKEN);
}

describe("PL-07 support case queue", () => {
  it("requires a session and makes no request without a token", async () => {
    const calls = stubApi([]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    await expect(loaders["PL-07"]!()).rejects.toMatchObject({ code: "unavailable" });
    expect(calls).toEqual([]);
  });

  it("maps a 403 to denied instead of an empty queue", async () => {
    signIn();
    stubApi([{ match: (p) => p.endsWith("/platform/support/cases"), body: { message: "platform access denied" }, status: 403 }]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    await expect(loaders["PL-07"]!()).rejects.toMatchObject({ code: "denied" });
  });

  it("maps the queue, filters, audit and read-only support panel", async () => {
    signIn();
    const calls = stubApi([
      { match: (p) => p.endsWith("/platform/support/cases"), body: QUEUE },
      {
        match: (p) => p.endsWith(`/platform/support/cases/${CASE_A.id}`),
        body: { asOf: QUEUE.asOf, access: ACCESS, case: { ...CASE_A, summary: "" } },
      },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-07"]!();

    expect(calls).toHaveLength(2);
    expect(calls[0]?.path).toMatch(/\/platform\/support\/cases$/);
    expect(payload.cases).toHaveLength(2);
    expect(payload.cases[0]?.severityLabel).toBe("High");
    // An empty server value is stated as unassigned, never invented.
    expect(payload.cases[0]?.assignee).toBe("Unassigned");
    expect(payload.cases[1]?.statusLabel).toBe("Resolved");
    expect(payload.table.rows).toHaveLength(2);
    expect(payload.table.rows[0]?.cells.case?.sub).toBe("Roster CSV rejected");
    expect(payload.table.rows[0]?.cells.tenant?.sub).toBe("/t/sekolah");
    // No ?case= query: the first queue row is selected so the detail pane and
    // the case selector agree.
    expect(payload.detail?.id).toBe(CASE_A.id);
    // Only unresolved cases are offered for a support grant.
    expect(payload.supportAccess.caseOptions.map((option) => option.id)).toEqual([CASE_A.id]);
    expect(payload.supportAccess.grants).toEqual([]);
    expect(payload.supportAccess.requestDisabledReason).toMatch(/not enabled/i);
    expect(payload.audit[0]?.action).toBe("White Label Build Requested");
    expect(payload.access.readOnlyReason).toMatch(/read-only/i);
    // A read-only surface must not advertise a write grant.
    expect(payload.access.grants.supportCaseWrite).toBe(false);
  });

  it("loads the detail summary from the single-case read", async () => {
    signIn();
    const calls = stubApi([
      { match: (p) => p.endsWith("/platform/support/cases"), body: QUEUE },
      {
        match: (p) => p.endsWith(`/platform/support/cases/${CASE_A.id}`),
        body: {
          asOf: QUEUE.asOf,
          access: ACCESS,
          case: { ...CASE_A, summary: "Ask the tenant to re-export with branch codes." },
        },
      },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-07"]!({ id: CASE_A.id });

    expect(calls.some((call) => call.path.endsWith(CASE_A.id))).toBe(true);
    expect(payload.detail?.id).toBe(CASE_A.id);
    expect(payload.detail?.summary).toBe("Ask the tenant to re-export with branch codes.");
  });

  it("states a missing summary instead of inventing one", async () => {
    signIn();
    stubApi([
      { match: (p) => p.endsWith("/platform/support/cases"), body: QUEUE },
      {
        match: (p) => p.endsWith(`/platform/support/cases/${CASE_A.id}`),
        body: { asOf: QUEUE.asOf, access: ACCESS, case: { ...CASE_A, summary: "" } },
      },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-07"]!({ id: CASE_A.id });
    expect(payload.detail?.summary).toMatch(/No support summary/i);
  });

  it("keeps the queue when a stale ?case= id no longer exists", async () => {
    signIn();
    stubApi([
      { match: (p) => p.endsWith("/platform/support/cases"), body: QUEUE },
      { match: (p) => p.includes("/platform/support/cases/"), body: {}, status: 404 },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-07"]!({ id: "stale-id" });
    expect(payload.cases).toHaveLength(2);
    expect(payload.detail).toBeNull();
  });

  it("renders an empty queue without an error", async () => {
    signIn();
    const calls = stubApi([
      { match: (p) => p.endsWith("/platform/support/cases"), body: { ...QUEUE, cases: [], audit: [] } },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-07"]!();
    expect(payload.cases).toEqual([]);
    expect(payload.table.rows).toEqual([]);
    expect(payload.table.total).toBe(0);
    expect(payload.audit).toEqual([]);
    // No case exists, so no detail request is made and none is invented.
    expect(payload.detail).toBeNull();
    expect(calls).toHaveLength(1);
  });
});

describe("PL-08 white-label provisioning", () => {
  it("maps the queue, status counters and tenant options", async () => {
    signIn();
    stubApi([
      { match: (p) => p.endsWith("/platform/white-label/builds"), body: BUILDS },
      { match: (p) => p.endsWith("/platform/tenants"), body: TENANTS },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-08"]!();

    expect(payload.builds).toHaveLength(1);
    expect(payload.table.rows[0]?.cells.status?.text).toBe("Requested");
    expect(payload.summary.find((row) => row.label === "Requested")?.count).toBe(1);
    expect(payload.summary.find((row) => row.label === "Released")?.count).toBe(0);
    expect(payload.request.tenantOptions).toEqual([
      { value: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", label: "Sekolah Nusantara" },
    ]);
    // The server grants the build capability, so the form is enabled.
    expect(payload.request.disabledReason).toBeUndefined();
  });

  it("queues a build through the action port and audits nothing locally", async () => {
    signIn();
    const calls = stubApi([
      {
        method: "POST",
        match: (p) => p.endsWith("/platform/white-label/builds"),
        body: { build: BUILD },
        status: 201,
      },
    ]);
    const { actions } = await import("@/lib/api/live/modules/platform");
    const result = await actions.requestPlatformChange!({
      kind: "white_label_build",
      tenantId: BUILD.tenantId,
      packageName: "Nusantara iOS",
      platform: "iOS",
      reason: "release the approved package",
    });

    expect(result.status).toBe("queued");
    if (result.status === "queued") {
      expect(result.message).toContain(BUILD.id);
      expect(result.message).toMatch(/No build starts/i);
    }
    expect(calls[0]?.path).toMatch(/\/platform\/white-label\/builds$/);
    expect(calls[0]?.body).toMatchObject({
      tenantId: BUILD.tenantId,
      packageName: "Nusantara iOS",
      platform: "ios",
      reason: "release the approved package",
    });
  });

  it("maps a duplicate request to blocked and a short reason to validation", async () => {
    signIn();
    stubApi([
      {
        method: "POST",
        match: (p) => p.endsWith("/platform/white-label/builds"),
        body: { message: "an open build request already exists" },
        status: 409,
      },
    ]);
    const { actions } = await import("@/lib/api/live/modules/platform");
    const blocked = await actions.requestPlatformChange!({
      kind: "white_label_build",
      tenantId: BUILD.tenantId,
      packageName: BUILD.packageName,
      platform: "iOS",
      reason: "release the approved package",
    });
    expect(blocked.status).toBe("blocked");

    vi.unstubAllGlobals();
    stubApi([
      {
        method: "POST",
        match: (p) => p.endsWith("/platform/white-label/builds"),
        body: { message: "reason must be 8-500 characters" },
        status: 400,
      },
    ]);
    const invalid = await actions.requestPlatformChange!({
      kind: "white_label_build",
      tenantId: BUILD.tenantId,
      packageName: BUILD.packageName,
      platform: "Android",
      reason: "short",
    });
    expect(invalid.status).toBe("validation_error");
  });

  it("does not pretend a support grant was requested", async () => {
    signIn();
    const calls = stubApi([]);
    const { actions } = await import("@/lib/api/live/modules/platform");
    const result = await actions.requestPlatformChange!({
      kind: "support_access",
      intent: "request",
      caseId: CASE_A.id,
      reason: "assisted onboarding",
      scope: "settings_read",
      expiryHours: 4,
    });
    expect(result.status).toBe("blocked");
    expect(result.message).toMatch(/no grant endpoint/i);
    expect(calls).toEqual([]);
  });
});

describe("PL-09 platform settings", () => {
  it("maps groups and rows and sends only the secret state", async () => {
    signIn();
    stubApi([{ match: (p) => p.endsWith("/platform/settings"), body: SETTINGS }]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-09"]!();

    expect(payload.groups).toHaveLength(2);
    expect(payload.groups[0]?.label).toBe("Platform services");
    const database = payload.groups[0]?.rows.find((row) => row.id === "database");
    expect(database?.state).toBe("configured");
    expect(database?.stateLabel).toBe("Configured");
    expect(database?.secret).toEqual({ state: "configured", masked: "••••" });
    expect(database?.lastVerifiedLabel).not.toBe("Never verified");

    const allowlist = payload.groups[0]?.rows.find((row) => row.id === "operator_allowlist");
    expect(allowlist?.secret).toBeNull();
    expect(allowlist?.lastVerifiedLabel).toBe("Never verified");

    const payment = payload.groups[1]?.rows.find((row) => row.id === "payment_provider");
    expect(payment?.state).toBe("degraded");
    expect(payment?.secret).toEqual({ state: "missing", masked: null });
    expect(payment?.actionDisabledReason).toMatch(/live provider/i);

    // Read-only surface: no write grant is advertised.
    expect(payload.access.grants.providerVerify).toBe(false);
    expect(payload.access.readOnlyReason).toMatch(/read-only/i);
    // The mask is a literal, never a fragment of a value.
    const serialized = JSON.stringify(payload);
    expect(serialized).not.toContain("postgres://");
    expect(serialized).not.toContain("password");
  });

  it("does not invent rows the API did not send", async () => {
    signIn();
    stubApi([{ match: (p) => p.endsWith("/platform/settings"), body: { ...SETTINGS, groups: [] } }]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    const payload = await loaders["PL-09"]!();
    expect(payload.groups).toEqual([]);
  });

  it("reports a 403 as denied", async () => {
    signIn();
    stubApi([{ match: (p) => p.endsWith("/platform/settings"), body: { message: "platform access denied" }, status: 403 }]);
    const { loaders } = await import("@/lib/api/live/modules/platform");
    await expect(loaders["PL-09"]!()).rejects.toMatchObject({ code: "denied" });
  });
});
