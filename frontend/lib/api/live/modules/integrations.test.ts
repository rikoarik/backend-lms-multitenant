import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * Live adapter tests for IN-01, IN-02, AT-01, AT-02 and `toggleAutomationRule`.
 *
 * These tests import the *live* module directly (never the demo runtime) and
 * stub `fetch` with payloads copied from the Go handler contracts
 * (`internal/integration/transport/http/handler.go`). Each screen proves:
 *  1. the adapter calls the documented API path;
 *  2. the mapped view model carries the server's values;
 *  3. a field the API did not send is a dash / empty, never an invented value;
 *  4. no session fails closed and a 403 maps to `denied`;
 *  5. the fail-closed sinks stay fail-closed — the CSV execute result is pinned
 *     as `failed`, never `completed`.
 */

const TOKEN = "test-token";

interface Route {
  match: (path: string) => boolean;
  body: unknown;
  status?: number;
  method?: string;
}

function stubApi(routes: Route[]) {
  const calls: { method: string; path: string }[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const method = (init?.method ?? "GET").toUpperCase();
    // Record the API path without the shared `/api/v1` base so assertions can
    // name the exact documented path.
    calls.push({ method, path: url.pathname.replace(/^\/api\/v1/, "") });
    const route = routes.find((candidate) => {
      const methodOk = !candidate.method || candidate.method === method;
      return methodOk && candidate.match(url.pathname);
    });
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), {
        status: 404,
      });
    }
    const status = route.status ?? 200;
    // A success carries the `data` envelope; an error carries `error` at the
    // top level, exactly like `httpapi.WriteError`.
    const payload = status >= 400 ? route.body : { data: route.body };
    return new Response(JSON.stringify(payload), { status });
  });
  return calls;
}

const ME = {
  user: { id: "u1", email: "owner@school.test", displayName: "Sari Wulandari", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

const WORKSPACES = {
  memberships: [
    {
      tenantId: "t1",
      tenantName: "SMA Nusantara",
      slug: "sma-nusantara",
      preset: "school",
      lifecycle: "active",
      planName: "Growth",
      role: "owner",
      modes: ["manage", "teach", "learn"],
      modules: ["learning"],
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
  invitations: [],
  canCreate: true,
};

const BRANCHES = {
  tenantSlug: "sma-nusantara",
  branches: [
    { id: "b1", code: "MAIN", name: "Main Campus", status: "active", timeZone: "Asia/Jakarta", address: "" },
  ],
};

const SCOPE = {
  tenantName: "SMA Nusantara",
  slug: "sma-nusantara",
  preset: "school",
  lifecycle: "active",
  role: "owner",
};

/* -------------------------------------------------------------- IN-01 data */

const CREDENTIALS = {
  scope: SCOPE,
  credentials: [
    {
      id: "c1",
      name: "SIAKAD bridge",
      scopes: ["import:learning", "export:report"],
      revoked: false,
      idempotencyKey: "cred-1",
      createdAt: "2026-12-03T08:41:00Z",
    },
    {
      id: "c2",
      name: "Legacy importer",
      scopes: [],
      revoked: true,
      idempotencyKey: "cred-2",
      createdAt: "2026-11-20T04:00:00Z",
    },
  ],
};

const ENDPOINTS = {
  scope: SCOPE,
  endpoints: [
    {
      id: "e1",
      name: "Enrolment hook",
      url: "https://example.invalid/hooks/enrolments",
      events: ["enrolment.created", "enrolment.completed"],
      status: "active",
      idempotencyKey: "ep-1",
      updatedAt: "2026-12-02T18:11:00Z",
    },
    {
      id: "e2",
      name: "Legacy hook",
      url: "https://example.invalid/hooks/legacy",
      events: [],
      status: "disabled",
      idempotencyKey: "ep-2",
      updatedAt: "2026-11-29T13:40:00Z",
    },
  ],
};

const DELIVERIES = {
  scope: SCOPE,
  deliveries: [
    {
      id: "d1",
      endpointId: "e1",
      eventId: "evt-1",
      eventType: "enrolment.created",
      status: "pending",
      attempt: 0,
      nextRetryAt: "2026-12-02T18:16:00Z",
      idempotencyKey: "dlv-1",
      updatedAt: "2026-12-02T18:11:00Z",
    },
    {
      id: "d2",
      endpointId: "e1",
      eventId: "evt-2",
      eventType: "enrolment.completed",
      status: "delivered",
      attempt: 1,
      nextRetryAt: null,
      idempotencyKey: "dlv-2",
      updatedAt: "2026-12-01T09:30:00Z",
    },
    {
      id: "d3",
      endpointId: "e2",
      eventId: "evt-3",
      eventType: "invoice.paid",
      status: "failed",
      attempt: 5,
      nextRetryAt: null,
      lastError: "endpoint is disabled",
      idempotencyKey: "dlv-3",
      updatedAt: "2026-11-30T07:00:00Z",
    },
  ],
};

/* -------------------------------------------------------------- IN-02 data */

const CSV_JOB_FAILED = {
  id: "job-1",
  kind: "import",
  entity: "users",
  // The exact record the Go service writes when the row sink is unconfigured.
  state: "failed",
  totalRows: 3,
  validRows: 1,
  invalidRows: 2,
  appliedRows: 0,
  error: "no rows applied",
  idempotencyKey: "job-wp15-1",
  updatedAt: "2026-12-04T10:02:00Z",
};

const CSV_JOB_DRAFT = {
  id: "job-2",
  kind: "import",
  entity: "enrollments",
  state: "draft",
  totalRows: 0,
  validRows: 0,
  invalidRows: 0,
  appliedRows: 0,
  idempotencyKey: "job-wp15-2",
  updatedAt: "2026-12-05T11:00:00Z",
};

const CSV_JOBS = { scope: SCOPE, jobs: [CSV_JOB_FAILED, CSV_JOB_DRAFT] };

const CSV_JOB = { scope: SCOPE, job: CSV_JOB_FAILED };

// The create → preview → execute progression the WP15 e2e walks; the last step
// is the fail-closed record, not a completion.
const CSV_JOB_CREATED = { ...CSV_JOB_DRAFT, id: "job-3" };
const CSV_JOB_PREVIEWED = {
  ...CSV_JOB_CREATED,
  state: "previewed",
  totalRows: 3,
  validRows: 1,
  invalidRows: 2,
};
const CSV_JOB_EXECUTED = {
  ...CSV_JOB_PREVIEWED,
  state: "failed",
  appliedRows: 0,
  error: "no rows applied",
  updatedAt: "2026-12-04T10:02:00Z",
};

const CSV_ROWS = {
  scope: SCOPE,
  rows: [
    { rowNo: 1, status: "failed", error: "unavailable: the csv import sink is not configured", data: { email: "a@example.com" } },
    { rowNo: 2, status: "invalid", error: "email must be a valid address", data: { email: "bad" } },
    { rowNo: 3, status: "invalid", error: "email is required", data: { name: "no-email" } },
  ],
};

/* -------------------------------------------------------------- AT-01 data */

const RULES = {
  scope: SCOPE,
  rules: [
    {
      id: "rule-1",
      template: "completion_notice",
      name: "Completion notice",
      triggerEvent: "course.completed",
      filter: { offeringId: "of-1" },
      action: "notify",
      enabled: true,
      respectOptOut: true,
      updatedAt: "2026-12-05T06:00:00Z",
    },
    {
      id: "rule-2",
      template: "due_date_reminder",
      name: "",
      triggerEvent: "assignment.due_soon",
      filter: {},
      action: "remind",
      enabled: false,
      respectOptOut: true,
      updatedAt: "2026-12-04T06:00:00Z",
    },
  ],
};

const RULE_ENABLED = { scope: SCOPE, rule: { ...RULES.rules[0], enabled: true } };
const RULE_DISABLED = { scope: SCOPE, rule: { ...RULES.rules[0], enabled: false } };

/* -------------------------------------------------------------- AT-02 data */

const RUNS = {
  scope: SCOPE,
  runs: [
    {
      id: "run-1",
      ruleId: "rule-1",
      eventId: "evt-1",
      status: "delivered",
      detail: "notify",
      createdAt: "2026-12-05T06:00:00Z",
    },
    {
      id: "run-2",
      ruleId: "rule-1",
      eventId: "evt-2",
      status: "skipped_opt_out",
      detail: "skipped_opt_out",
      createdAt: "2026-12-04T06:00:00Z",
    },
    {
      id: "run-3",
      ruleId: "rule-1",
      eventId: "evt-3",
      status: "failed",
      detail: "failed",
      createdAt: "2026-12-03T06:00:00Z",
    },
  ],
};

const RUNS_EMPTY = { scope: SCOPE, runs: [] };

function sessionRoutes(extra: Route[] = []): Route[] {
  return [
    { match: (p) => p.endsWith("/auth/me"), body: ME },
    { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
    { match: (p) => p.includes("/branches"), body: BRANCHES },
    ...extra,
  ];
}

function integrationRoutes(extra: Route[] = []): Route[] {
  return sessionRoutes([
    { match: (p) => p.endsWith("/integrations/credentials"), body: CREDENTIALS },
    { match: (p) => p.endsWith("/integrations/webhooks"), body: ENDPOINTS },
    { match: (p) => p.endsWith("/integrations/webhooks/deliveries"), body: DELIVERIES },
    { match: (p) => p.endsWith("/integrations/csv-jobs"), body: CSV_JOBS },
    { match: (p) => p.endsWith("/csv-jobs/job-1/rows"), body: CSV_ROWS },
    { match: (p) => p.endsWith("/automations/rules"), body: RULES },
    { match: (p) => p.endsWith("/automations/rules/rule-1/runs"), body: RUNS },
    ...extra,
  ]);
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("live adapter — integrations (IN-01)", () => {
  it("calls the documented paths and maps only server values", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["IN-01"]!();

    const paths = calls.map((call) => call.path);
    expect(paths).toContain("/tenants/sma-nusantara/integrations/credentials");
    expect(paths).toContain("/tenants/sma-nusantara/integrations/webhooks");
    expect(paths).toContain("/tenants/sma-nusantara/integrations/webhooks/deliveries");

    expect(payload.scope.slug).toBe("sma-nusantara");
    expect(payload.integrations).toHaveLength(2);
    expect(payload.integrations[0]?.name).toBe("SIAKAD bridge");
    expect(payload.integrations[0]?.scopes).toEqual(["import:learning", "export:report"]);
    expect(payload.integrations[0]?.stateLabel).toBe("Active");
    // `revoked: true` is the only lifecycle fact the API returns.
    expect(payload.integrations[1]?.stateLabel).toBe("Revoked");
    expect(payload.integrations[1]?.credential.state).toBe("missing");

    expect(payload.webhooks.endpoints).toHaveLength(2);
    expect(payload.webhooks.endpoints[0]?.url).toBe("https://example.invalid/hooks/enrolments");
    expect(payload.webhooks.endpoints[0]?.state).toBe("active");
    expect(payload.webhooks.endpoints[1]?.state).toBe("paused");
    expect(payload.webhooks.endpoints[1]?.stateLabel).toBe("Disabled");
  });

  it("never returns a credential secret or a mask fragment", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["IN-01"]!();

    for (const integration of payload.integrations) {
      expect(["configured", "missing"]).toContain(integration.credential.state);
      // The API never sends a secret on read, so there is nothing to mask.
      expect(integration.credential.masked).toBeNull();
    }
    expect(JSON.stringify(payload.integrations)).not.toMatch(/secret|token|password/i);
    expect(payload.credentialPolicy).toMatch(/never again|never shows/i);
  });

  it("renders a missing DTO field as empty, and never claims a delivery succeeded", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["IN-01"]!();

    // No category and no sync timestamp exist in the DTO.
    expect(payload.integrations.every((row) => row.lastSync === null)).toBe(true);
    expect(payload.integrations[0]?.category).toBe("Service credential");

    // Only the pending record can be expressed by the reviewed view model.
    expect(payload.webhooks.deliveries.map((row) => row.id)).toEqual(["d1"]);
    for (const delivery of payload.webhooks.deliveries) {
      expect(delivery.state).toBe("not_attempted");
      expect(delivery.detail).not.toMatch(/delivered successfully|signed with/i);
    }
    // The terminal records are disclosed, not silently dropped or mislabelled.
    const terminalNotice = payload.notices.find((entry) => entry.id === "integration_terminal_deliveries");
    expect(terminalNotice?.description).toMatch(/2 delivery record/);
    expect(JSON.stringify(payload.webhooks.deliveries)).not.toContain("Delivered");
  });

  it("fails closed without a session instead of returning a fixture", async () => {
    stubApi(integrationRoutes());
    const { loaders } = await import("@/lib/api/live/modules/integrations");
    await expect(loaders["IN-01"]!()).rejects.toMatchObject({ code: "unavailable" });
  });

  it("surfaces a server denial as a typed error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/integrations/credentials"),
          body: { error: { code: "forbidden", message: "Module not entitled" } },
          status: 403,
        },
      ]),
    );
    const { loaders } = await import("@/lib/api/live/modules/integrations");
    await expect(loaders["IN-01"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("live adapter — CSV import (IN-02)", () => {
  it("maps the documented job and reads the selected job's rows", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["IN-02"]!();

    expect(calls.some((call) => call.path === "/tenants/sma-nusantara/integrations/csv-jobs")).toBe(true);
    expect(calls.some((call) => call.path === "/tenants/sma-nusantara/integrations/csv-jobs/job-1/rows")).toBe(true);

    expect(payload.jobs).toHaveLength(2);
    expect(payload.jobs[0]?.stateLabel).toBe("Failed");
    expect(payload.jobs[1]?.stateLabel).toBe("Draft");
    expect(payload.worker.connected).toBe(false);
  });

  it("pins the csv-sink-unconfigured failure: failed, never completed", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["IN-02"]!();

    const failed = payload.jobs.find((job) => job.id === "job-1");
    expect(failed?.state).toBe("blocked");
    expect(failed?.stateLabel).toBe("Failed");
    expect(failed?.detail).toBe("no rows applied");
    // The reviewed job view model cannot express a completed/failed terminal
    // state; the server's own word is what is rendered.
    expect(payload.jobs.some((job) => job.stateLabel === "Completed")).toBe(false);

    // Per-row honesty: the sink message is shown verbatim, not swallowed.
    const sinkRow = payload.validation.find((entry) => /csv import sink is not configured/i.test(entry.message));
    expect(sinkRow?.row).toBe(1);
    expect(sinkRow?.message).toBe("unavailable: the csv import sink is not configured");

    const failure = payload.notices.find((entry) => entry.id === "import_job_failed");
    expect(failure?.description).toContain("the csv import sink is not configured");
    expect(payload.notices.some((entry) => /not configured/i.test(entry.title))).toBe(true);
    expect(payload.retryDisabledReason).toMatch(/import sink/i);
  });

  it("renders a missing DTO field as a dash instead of inventing one", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["IN-02"]!();

    // The job record has no uploaded file name.
    expect(payload.jobs.every((job) => job.fileName === "—")).toBe(true);
    // The API accepts a mapping on create but never returns it.
    expect(payload.mapping).toEqual([]);
    expect(payload.table.rows).toEqual([]);
    // The row DTO has no column field.
    expect(payload.validation.every((entry) => entry.column === "—")).toBe(true);
  });

  it("walks create → preview → execute and ends failed, never completed", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/integrations/csv-jobs"),
          method: "POST",
          status: 201,
          body: { scope: SCOPE, job: CSV_JOB_CREATED },
        },
        {
          match: (p) => p.endsWith("/csv-jobs/job-3/preview"),
          method: "POST",
          body: { scope: SCOPE, job: CSV_JOB_PREVIEWED },
        },
        {
          match: (p) => p.endsWith("/csv-jobs/job-3/execute"),
          method: "POST",
          body: { scope: SCOPE, job: CSV_JOB_EXECUTED },
        },
      ]),
    );

    const { integrationsApi } = await import("@/lib/api/live/modules/integrations.client");

    const created = await integrationsApi.createCsvJob("sma-nusantara", {
      kind: "import",
      entity: "users",
      mapping: { email: "email" },
      idempotencyKey: "job-wp15-3",
    });
    expect(created.job.state).toBe("draft");

    const previewed = await integrationsApi.previewCsvJob("sma-nusantara", "job-3", [
      { email: "a@example.com" },
      { email: "bad" },
      { name: "no-email" },
    ]);
    expect(previewed.job.state).toBe("previewed");
    expect(previewed.job.invalidRows).toBe(2);

    const executed = await integrationsApi.executeCsvJob("sma-nusantara", "job-3");
    expect(executed.job.state).toBe("failed");
    expect(executed.job.appliedRows).toBe(0);
    expect(executed.job.state).not.toBe("completed");

    expect(calls.filter((call) => call.method === "POST").map((call) => call.path)).toEqual([
      "/tenants/sma-nusantara/integrations/csv-jobs",
      "/tenants/sma-nusantara/integrations/csv-jobs/job-3/preview",
      "/tenants/sma-nusantara/integrations/csv-jobs/job-3/execute",
    ]);
  });

  it("posts execute to the documented path and returns the failed job as recorded", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/csv-jobs/job-1/execute"),
          method: "POST",
          body: CSV_JOB,
        },
      ]),
    );

    const { integrationsApi } = await import("@/lib/api/live/modules/integrations.client");
    const result = await integrationsApi.executeCsvJob("sma-nusantara", "job-1");

    const executeCall = calls.find((call) => call.path.endsWith("/csv-jobs/job-1/execute"));
    expect(executeCall?.method).toBe("POST");
    expect(result.job.state).toBe("failed");
    expect(result.job.error).toBe("no rows applied");
    expect(result.job.appliedRows).toBe(0);
    // Do not expect "completed" and do not translate the failure into success.
    expect(result.job.state).not.toBe("completed");
  });

  it("fails closed without a session instead of returning a fixture", async () => {
    stubApi(integrationRoutes());
    const { loaders } = await import("@/lib/api/live/modules/integrations");
    await expect(loaders["IN-02"]!()).rejects.toMatchObject({ code: "unavailable" });
  });

  it("surfaces a server denial as a typed error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/integrations/csv-jobs"),
          body: { error: { code: "forbidden", message: "Module not entitled" } },
          status: 403,
        },
      ]),
    );
    const { loaders } = await import("@/lib/api/live/modules/integrations");
    await expect(loaders["IN-02"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("live adapter — automation rules (AT-01)", () => {
  it("calls the documented path and maps the rule record", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["AT-01"]!();

    expect(calls.some((call) => call.path === "/tenants/sma-nusantara/automations/rules")).toBe(true);
    expect(payload.rules).toHaveLength(2);
    expect(payload.rules[0]?.trigger).toBe("course.completed");
    expect(payload.rules[0]?.condition).toBe("offeringId=of-1");
    expect(payload.rules[0]?.stateLabel).toBe("Enabled");
    // The API only exposes `enabled`; a disabled rule is shown as Disabled.
    expect(payload.rules[1]?.stateLabel).toBe("Disabled");
    // No name in the record: fall back to the template label, not a guess.
    expect(payload.rules[1]?.name).toBe("Due Date Reminder");
    expect(payload.rules[1]?.condition).toBe("No filter");
    expect(payload.table.rows).toHaveLength(2);
  });

  it("leaves fields the API does not send empty and says why", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["AT-01"]!();

    expect(payload.rules.every((rule) => rule.lastRunAt === null)).toBe(true);
    expect(payload.notes.some((note) => /no last-run timestamp|run count/i.test(note))).toBe(true);
    // Templates come from the contract enum, never from a data endpoint.
    expect(payload.templates.map((template) => template.id)).toEqual([
      "enrollment_reminder",
      "due_date_reminder",
      "completion_notice",
      "certificate_delivery",
    ]);
    expect(payload.notices.some((entry) => /notification sink/i.test(entry.title))).toBe(true);
  });

  it("fails closed without a session instead of returning a fixture", async () => {
    stubApi(integrationRoutes());
    const { loaders } = await import("@/lib/api/live/modules/integrations");
    await expect(loaders["AT-01"]!()).rejects.toMatchObject({ code: "unavailable" });
  });

  it("surfaces a server denial as a typed error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/automations/rules"),
          body: { error: { code: "forbidden", message: "Integration not enabled" } },
          status: 403,
        },
      ]),
    );
    const { loaders } = await import("@/lib/api/live/modules/integrations");
    await expect(loaders["AT-01"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("live adapter — automation runs (AT-02)", () => {
  it("calls the documented per-rule path and names the rule from the rules list", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["AT-02"]!();

    expect(calls.some((call) => call.path === "/tenants/sma-nusantara/automations/rules")).toBe(true);
    expect(calls.some((call) => call.path === "/tenants/sma-nusantara/automations/rules/rule-1/runs")).toBe(true);

    expect(payload.runs).toHaveLength(3);
    // The run DTO has no rule name; it comes from the rules list.
    expect(payload.runs.every((run) => run.ruleName === "Completion notice")).toBe(true);
    expect(payload.counts).toEqual({ succeeded: 1, failed: 1, skipped: 1 });
    expect(payload.worker.connected).toBe(false);
  });

  it("never claims a delivery and never invents a failing step", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(integrationRoutes());

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["AT-02"]!();

    const delivered = payload.runs.find((run) => run.id === "run-1");
    // The server stores "delivered", but no notification sink exists.
    expect(delivered?.stateLabel).toBe("Recorded");
    expect(delivered?.tone).toBe("warning");
    expect(delivered?.detail).toMatch(/no notification sink is configured, so nothing was sent/i);
    for (const run of payload.runs) {
      expect(run.detail).not.toMatch(/reminders recorded|messages? (was|were) sent/i);
      // The run record has no failing-step field.
      expect(run.failingStep).toBeNull();
    }
    expect(payload.table.columns.some((column) => column.key === "status")).toBe(true);
  });

  it("keeps an empty history honest when no rule exists", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        { match: (p) => p.endsWith("/automations/rules"), body: { scope: SCOPE, rules: [] } },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["AT-02"]!();

    expect(payload.runs).toEqual([]);
    expect(payload.counts).toEqual({ succeeded: 0, failed: 0, skipped: 0 });
  });

  it("has no run history on a rule with no runs", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        { match: (p) => p.endsWith("/automations/rules"), body: RULES },
        { match: (p) => p.endsWith("/automations/rules/rule-1/runs"), body: RUNS_EMPTY },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/integrations");
    const payload = await loaders["AT-02"]!();
    expect(payload.runs).toEqual([]);
    expect(payload.table.emptyTitle).toBe("No runs recorded");
  });

  it("fails closed without a session instead of returning a fixture", async () => {
    stubApi(integrationRoutes());
    const { loaders } = await import("@/lib/api/live/modules/integrations");
    await expect(loaders["AT-02"]!()).rejects.toMatchObject({ code: "unavailable" });
  });
});

describe("live action — toggleAutomationRule", () => {
  it("rejects a reason shorter than 8 characters without calling the API", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(integrationRoutes());

    const { actions } = await import("@/lib/api/live/modules/integrations");
    const outcome = await actions.toggleAutomationRule!({ ruleId: "rule-1", enabled: true, reason: "short" });

    expect(outcome.status).toBe("validation_error");
    expect(outcome.status === "validation_error" && outcome.fields).toContain("reason");
    expect(calls.some((call) => call.path.endsWith("/enable"))).toBe(false);
  });

  it("disables the rule through the documented endpoint and does not claim the reason was stored", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      integrationRoutes([
        { match: (p) => p.endsWith("/automations/rules/rule-1/disable"), method: "POST", body: RULE_DISABLED },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/integrations");
    const outcome = await actions.toggleAutomationRule!({
      ruleId: "rule-1",
      enabled: false,
      reason: "Pausing while the onboarding path is rewritten",
    });

    const disableCall = calls.find((call) => call.path === "/tenants/sma-nusantara/automations/rules/rule-1/disable");
    expect(disableCall?.method).toBe("POST");
    expect(outcome.status).toBe("saved");
    expect(outcome.message).toMatch(/reason was not recorded/i);
  });

  it("enables the rule through the documented endpoint", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      integrationRoutes([
        { match: (p) => p.endsWith("/automations/rules/rule-1/enable"), method: "POST", body: RULE_ENABLED },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/integrations");
    const outcome = await actions.toggleAutomationRule!({
      ruleId: "rule-1",
      enabled: true,
      reason: "Onboarding path is ready for new hires",
    });

    expect(calls.some((call) => call.path === "/tenants/sma-nusantara/automations/rules/rule-1/enable")).toBe(true);
    expect(outcome.status).toBe("saved");
    expect(outcome.message).toMatch(/Rule enabled/i);
  });

  it("blocks a denied toggle instead of reporting success", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      integrationRoutes([
        {
          match: (p) => p.endsWith("/automations/rules/rule-1/enable"),
          method: "POST",
          body: { error: { code: "forbidden", message: "requires an owner or administrator grant" } },
          status: 403,
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/integrations");
    const outcome = await actions.toggleAutomationRule!({
      ruleId: "rule-1",
      enabled: true,
      reason: "Onboarding path is ready for new hires",
    });

    expect(outcome.status).toBe("blocked");
    expect(outcome.message).toMatch(/owner or administrator/);
  });

  it("blocks without a session instead of sending the request", async () => {
    const calls = stubApi(integrationRoutes());
    const { actions } = await import("@/lib/api/live/modules/integrations");
    const outcome = await actions.toggleAutomationRule!({
      ruleId: "rule-1",
      enabled: true,
      reason: "Onboarding path is ready for new hires",
    });

    expect(outcome.status).toBe("blocked");
    expect(calls).toEqual([]);
  });
});
