import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";

const runtime = () => createDemoRuntime();

async function asAdmin() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_rani");
  return ports;
}

async function asLearner() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_dimas");
  return ports;
}

describe("FE12 reporting access and definitions", () => {
  it("denies a learner the reporting and automation area", async () => {
    const learner = await asLearner();
    await expect(learner.data.get("RP-01")).rejects.toMatchObject({ code: "denied" });
    await expect(learner.data.get("RP-02")).rejects.toMatchObject({ code: "denied" });
    await expect(learner.data.get("AT-01")).rejects.toMatchObject({ code: "denied" });
  });

  it("shows a null measurement as not measured, never zero", async () => {
    const admin = await asAdmin();
    const report = await admin.data.get("RP-01");
    const engagement = report.definitions.find((entry) => entry.id === "rep_engagement");
    expect(engagement?.value).toBeNull();
    expect(engagement?.valueNote).toMatch(/not measured/i);
    expect(report.nullNote).toMatch(/never zero/i);
  });

  it("keeps every report definition explicit about metric, scope and exclusions", async () => {
    const admin = await asAdmin();
    const report = await admin.data.get("RP-01");
    for (const definition of report.definitions) {
      expect(definition.metric.length).toBeGreaterThan(0);
      expect(definition.scope.length).toBeGreaterThan(0);
      expect(definition.exclusions.length).toBeGreaterThan(0);
    }
  });

  it("narrows the measurement itself when a single branch is selected", async () => {
    const admin = await asAdmin();
    const allBranches = await admin.data.get("RP-01");
    const tenantWide = allBranches.definitions.find((entry) => entry.id === "rep_completion");
    expect(tenantWide?.value).toBe("68.4%");
    expect(allBranches.savedViews[0]?.scopeLabel).toBe("All permitted branches");

    await admin.session.switchBranch("b_jkt");
    const single = await admin.data.get("RP-01");
    const branchScoped = single.definitions.find((entry) => entry.id === "rep_completion");
    // The value and the label must both move; a relabelled tenant-wide number would repeat 68.4%.
    expect(branchScoped?.value).not.toBe("68.4%");
    expect(branchScoped?.scope).toBe("Jakarta Campus");
    expect(branchScoped?.valueNote).toMatch(/Jakarta Campus/);
    expect(single.savedViews[0]?.scopeLabel).toBe("Jakarta Campus");
  });
});

describe("FE12 exports stay queued without a worker", () => {
  it("queues an export and never fabricates a download or an expiry", async () => {
    const admin = await asAdmin();
    const before = await admin.data.get("RP-02");
    expect(before.worker.connected).toBe(false);
    expect(before.jobs.some((job) => job.state === "ready")).toBe(false);
    // Nothing may imply a produced file: a queued job has no expiry and no produced link.
    for (const job of before.jobs) {
      if (job.state === "queued") expect(job.expiresAt).toBeNull();
      expect(job.downloadDisabledReason).toMatch(/no file|nothing|expired/i);
    }

    const outcome = await admin.actions.requestReportExport({ definitionId: "rep_completion", format: "csv" });
    expect(outcome.status).toBe("queued");

    const after = await admin.data.get("RP-02");
    const created = after.jobs[0]!;
    expect(created.state).toBe("queued");
    expect(created.expiresAt).toBeNull();
    expect(created.downloadDisabledReason).toMatch(/no worker/i);
  });

  it("offers the same report list the catalog defines, including every format", async () => {
    const admin = await asAdmin();
    const catalog = await admin.data.get("RP-01");
    const exports = await admin.data.get("RP-02");
    expect(exports.options.map((option) => option.value)).toEqual(catalog.definitions.map((definition) => definition.id));
    expect(exports.formats.map((format) => format.value)).toEqual(["csv", "xlsx"]);
  });

  it("scopes queued exports to the branch that requested them", async () => {
    const admin = await asAdmin();
    await admin.session.switchBranch("b_jkt");
    await admin.actions.requestReportExport({ definitionId: "rep_scores", format: "csv" });
    const jakarta = await admin.data.get("RP-02");
    expect(jakarta.jobs.some((job) => job.id === "exp_new_1")).toBe(true);

    await admin.session.switchBranch("b_bdg");
    const bandung = await admin.data.get("RP-02");
    expect(bandung.jobs.some((job) => job.id === "exp_new_1")).toBe(false);

    await admin.session.switchBranch("b_jkt");
    const back = await admin.data.get("RP-02");
    expect(back.jobs.some((job) => job.id === "exp_new_1")).toBe(true);
  });

  it("rejects an export for a report that is not in scope", async () => {
    const admin = await asAdmin();
    const outcome = await admin.actions.requestReportExport({ definitionId: "rep_unknown", format: "csv" });
    expect(outcome.status).toBe("blocked");
  });

  it("dedupes repeat export requests on `${definitionId}:${format}` without overwriting", async () => {
    const admin = await asAdmin();
    const first = await admin.actions.requestReportExport({ definitionId: "rep_completion", format: "csv" });
    expect(first.status).toBe("queued");
    const before = await admin.data.get("RP-02");
    const queued = before.jobs.find((job) => job.id === "exp_new_1");
    expect(queued?.requestedAt).toBeTruthy();

    const repeat = await admin.actions.requestReportExport({ definitionId: "rep_completion", format: "csv" });
    expect(repeat.status).toBe("recorded");
    expect(repeat.message).toMatch(/already queued/i);

    const after = await admin.data.get("RP-02");
    expect(after.jobs.filter((job) => job.id.startsWith("exp_new_"))).toHaveLength(1);
    expect(after.jobs.find((job) => job.id === "exp_new_1")?.requestedAt).toBe(queued?.requestedAt);

    // A different format is a different idempotency key.
    const otherFormat = await admin.actions.requestReportExport({ definitionId: "rep_completion", format: "xlsx" });
    expect(otherFormat.status).toBe("queued");
    const both = await admin.data.get("RP-02");
    expect(both.jobs.filter((job) => job.id.startsWith("exp_new_"))).toHaveLength(2);
  });
});

describe("FE12 integrations never return a credential", () => {
  it("returns only a configured/missing state, never a value fragment", async () => {
    const admin = await asAdmin();
    const payload = await admin.data.get("IN-01");
    for (const integration of payload.integrations) {
      expect(["configured", "missing"]).toContain(integration.credential.state);
      expect(integration.credential.masked === null || integration.credential.masked === "configured").toBe(true);
      expect(JSON.stringify(integration.credential)).not.toMatch(/[0-9a-f]{4}"|secret|token|password/i);
    }
    expect(payload.credentialPolicy).toMatch(/never returned/i);
    expect(payload.verifyDisabledReason).toMatch(/disabled/i);
  });

  it("never exposes, masks or compares a webhook signing secret", async () => {
    const admin = await asAdmin();
    const payload = await admin.data.get("IN-01");
    for (const endpoint of payload.webhooks.endpoints) {
      expect(endpoint.signing.state).toMatch(/^(configured|missing)$/);
      expect(Object.keys(endpoint.signing)).toEqual(["state"]);
    }
    expect(JSON.stringify(payload.webhooks)).not.toMatch(/•|[0-9a-f]{4}"/i);
    expect(payload.webhooks.signatureNote).toMatch(/never displayed/i);
    expect(payload.webhooks.retryDisabledReason).toMatch(/worker/i);
  });

  it("never claims a webhook delivery succeeded", async () => {
    const admin = await asAdmin();
    const payload = await admin.data.get("IN-01");
    expect(payload.webhooks.deliveries.length).toBeGreaterThan(0);
    for (const delivery of payload.webhooks.deliveries) {
      expect(["not_attempted", "skipped"]).toContain(delivery.state);
      expect(delivery.detail).not.toMatch(/signed with|delivered successfully/i);
    }
    expect(payload.webhooks.endpoints.every((endpoint) => endpoint.lastDeliveryAt === null)).toBe(true);
  });
});

describe("FE12 import mapping (IN-02)", () => {
  it("maps explicit columns, validates the file and queues nothing by itself", async () => {
    const admin = await asAdmin();
    const payload = await admin.data.get("IN-02");
    expect(payload.mapping.some((row) => row.column === "email" && row.required)).toBe(true);
    expect(payload.validation.some((entry) => entry.severity === "error")).toBe(true);
    expect(payload.validation.some((entry) => entry.severity === "warning")).toBe(true);
    expect(payload.jobs.some((job) => job.state === "queued")).toBe(true);
    expect(payload.jobs.find((job) => job.state === "blocked")?.detail).toMatch(/validation errors/i);
    expect(payload.worker.connected).toBe(false);
    expect(payload.notices.some((notice) => /nothing is uploaded/i.test(notice.title))).toBe(true);
    expect(payload.policy).toMatch(/nothing is written/i);
  });
});

describe("FE12 automation rules require a reason", () => {  it("refuses to enable a rule without an 8-character reason", async () => {
    const admin = await asAdmin();
    const outcome = await admin.actions.toggleAutomationRule({ ruleId: "rule_3", enabled: true, reason: "short" });
    expect(outcome.status).toBe("validation_error");
    expect(outcome.status === "validation_error" && outcome.fields).toContain("reason");

    const recorded = await admin.actions.toggleAutomationRule({
      ruleId: "rule_3",
      enabled: true,
      reason: "Onboarding path is ready for new hires",
    });
    expect(recorded.status).toBe("recorded");

    const after = await admin.data.get("AT-01");
    expect(after.rules.find((rule) => rule.id === "rule_3")?.state).toBe("enabled");
    expect(after.notices.some((notice) => /no worker/i.test(notice.title))).toBe(true);
  });

  it("keeps run retry disabled, names the failing step and never claims a delivery", async () => {
    const admin = await asAdmin();
    const payload = await admin.data.get("AT-02");
    expect(payload.worker.connected).toBe(false);
    expect(payload.retryDisabledReason).toMatch(/worker/i);
    const failed = payload.runs.find((run) => run.state === "failed");
    expect(failed?.failingStep).toBeTruthy();
    for (const run of payload.runs) {
      expect(run.detail).not.toMatch(/reminders recorded|notifications? (was|were) sent/i);
    }
  });
});

describe("FE12 tenant isolation", () => {
  it("never presents another workspace's measurements", async () => {
    const admin = await asAdmin();
    const own = await admin.data.get("RP-01");
    expect(own.definitions.some((definition) => definition.value !== null)).toBe(true);

    await admin.session.switchTenant("t_aurora");
    const aurora = await admin.data.get("RP-01");
    expect(aurora.scope.tenantName).toContain("Aurora");
    expect(aurora.definitions.every((definition) => definition.value === null)).toBe(true);
    expect(aurora.savedViews).toEqual([]);
  });
});

describe("deterministic empty scenario keeps the screen operable", () => {
  it("empties records but preserves table schema and fixed enumerations", async () => {
    const admin = await asAdmin();
    admin.demo?.setScenario("empty");

    const catalog = await admin.data.get("RP-01");
    expect(catalog.definitions).toEqual([]);
    expect(catalog.savedViews).toEqual([]);
    // Schema must survive, otherwise the empty table renders colSpan={0} and no header.
    expect(catalog.table.columns.length).toBeGreaterThan(0);
    expect(catalog.table.rows).toEqual([]);

    const exports = await admin.data.get("RP-02");
    expect(exports.jobs).toEqual([]);
    expect(exports.formats.length).toBeGreaterThan(0);
  });

  it("keeps AI settings operable with no provider records left", async () => {
    const admin = await asAdmin();
    admin.demo?.setScenario("empty");
    const settings = await admin.data.get("AI-04");
    expect(settings.providers.length).toBeGreaterThan(0);
    expect(settings.retention.days).toBeGreaterThan(0);
  });
});
