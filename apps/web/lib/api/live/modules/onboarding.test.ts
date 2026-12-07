import { afterEach, describe, expect, it, vi } from "vitest";
import type { OnboardingCaseDTO } from "./onboarding.client";

/**
 * ON-03 assisted onboarding loader.
 *
 * The live screen must show a real platform case or an honest failure. These
 * tests assert that the loader never invents a case, a provisioning state, a
 * support grant or a CSV row the API did not send.
 */

const CASE: OnboardingCaseDTO = {
  caseId: "SUP-000001",
  customer: "Bina Cendekia Foundation",
  targetTenant: "bina-cendekia",
  preset: "school",
  assignedTo: "Dwi (platform support)",
  status: "queued",
  statusReason: "No provisioning worker is configured; the case stays queued and no tenant, branch or invitation was created.",
  csvPreview: {
    fileName: "bina-cendekia-roster.csv",
    columns: ["name", "email", "role", "branch"],
    rows: [
      { name: "Ayu Lestari", email: "ayu@bina.example", role: "instructor", branch: "Main" },
      { name: "Dadan Ramdan", email: "dadan.bina.example", role: "learner", branch: "Main" },
    ],
    issues: [
      { row: 2, field: "email", message: "Email address is missing @.", severity: "error" },
      { row: 2, field: "branch", message: "Branch is empty; the member will be unassigned.", severity: "warning" },
    ],
    summary: { valid: 1, warnings: 1, errors: 1 },
  },
  provisioning: {
    id: "6f1b6a52-0f37-4a1e-9f4f-1a3c1d2e3f40",
    status: "queued",
    steps: [
      {
        label: "Tenant record created",
        state: "pending",
        detail: "No provisioning worker is configured; the case stays queued and no tenant, branch or invitation was created.",
      },
      { label: "Branch defaults applied", state: "pending" },
      { label: "Roster validation", state: "pending" },
      { label: "Owner invitation", state: "pending" },
      { label: "Domain verification", state: "pending" },
    ],
  },
  supportAccess: {
    caseId: "SUP-000001",
    scope: "",
    expiresAt: "",
    approvedBy: "",
    reason: "",
  },
  activity: [
    {
      id: "5d0f2a44-1111-4a1e-9f4f-1a3c1d2e3f41",
      actor: "Dwi (platform support)",
      action: "opened assisted onboarding case",
      target: "Bina Cendekia Foundation",
      at: "2026-01-01T00:00:00Z",
      reason: "No provisioning worker is configured.",
      scope: "case:SUP-000001",
    },
  ],
  allowedActions: ["Fix CSV and revalidate", "Skip invalid rows with owner approval", "Cancel case"],
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
};

interface Route {
  status?: number;
  data?: unknown;
  error?: { code: string; message: string };
}

function stubApi(routes: Record<string, Route>) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
    const url = String(input);
    calls.push(url);
    for (const [suffix, route] of Object.entries(routes)) {
      if (url.endsWith(suffix)) {
        const status = route.status ?? 200;
        const body =
          status >= 400
            ? { error: route.error ?? { code: "error", message: "failed", retryable: false } }
            : { data: route.data, correlationId: "test" };
        return new Response(JSON.stringify(body), {
          status,
          headers: { "Content-Type": "application/json" },
        });
      }
    }
    return new Response(JSON.stringify({ error: { code: "not_found", message: "no route" } }), { status: 404 });
  });
  return calls;
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

async function expectPortError(promise: Promise<unknown>, code: string) {
  try {
    await promise;
  } catch (error) {
    // Compare by shape, not class identity: vi.resetModules() gives the module
    // under test a fresh copy of the PortError class.
    const failure = error as { name?: string; code?: string };
    expect(failure.name).toBe("PortError");
    expect(failure.code).toBe(code);
    return;
  }
  throw new Error(`expected a PortError with code ${code}`);
}

describe("ON-03 assisted onboarding loader", () => {
  it("maps a real case and preserves the API provisioning state", async () => {
    const calls = stubApi({
      "/platform/onboarding/cases": { data: { cases: [{ ...CASE, csvFileName: CASE.csvPreview.fileName }] } },
      "/platform/onboarding/cases/SUP-000001": { data: { case: CASE } },
    });

    const { loaders } = await import("@/lib/api/live/modules/onboarding");
    const payload = await loaders["ON-03"]!();

    expect(payload.caseId).toBe("SUP-000001");
    expect(payload.targetTenant).toBe("bina-cendekia");
    expect(payload.provisioning.status).toBe("queued");
    expect(payload.provisioning.steps.every((step) => step.state === "pending")).toBe(true);
    expect(payload.provisioning.steps[0]?.detail).toContain("No provisioning worker");
    expect(payload.provisioning.startedAt).toBeUndefined();
    expect(payload.csvPreview.rows).toHaveLength(2);
    expect(payload.csvPreview.summary).toEqual({ valid: 1, warnings: 1, errors: 1 });
    // No grant exists in this release: everything stays empty, nothing invented.
    expect(payload.supportAccess.scope).toBe("");
    expect(payload.supportAccess.approvedBy).toBe("");
    expect(payload.supportAccess.expiresAt).toBe("");
    expect(payload.activity).toHaveLength(1);
    expect(calls.some((url) => url.endsWith("/platform/onboarding/cases"))).toBe(true);
  });

  it("honours an explicit case id from the query", async () => {
    const calls = stubApi({
      "/platform/onboarding/cases": { data: { cases: [{ ...CASE, caseId: "SUP-000009" }] } },
      "/platform/onboarding/cases/SUP-000009": { data: { case: { ...CASE, caseId: "SUP-000009" } } },
    });

    const { loaders } = await import("@/lib/api/live/modules/onboarding");
    const payload = await loaders["ON-03"]!({ id: "SUP-000009" });
    expect(payload.caseId).toBe("SUP-000009");
    expect(calls.some((url) => url.endsWith("/platform/onboarding/cases/SUP-000009"))).toBe(true);
  });

  it("reports 'no case' instead of fabricating one", async () => {
    stubApi({ "/platform/onboarding/cases": { data: { cases: [] } } });
    const { loaders } = await import("@/lib/api/live/modules/onboarding");

    await expectPortError(loaders["ON-03"]!(), "not_found");
  });

  it("maps a platform 403 to a denied state", async () => {
    stubApi({
      "/platform/onboarding/cases": { status: 403, error: { code: "denied", message: "platform access denied" } },
    });
    const { loaders } = await import("@/lib/api/live/modules/onboarding");

    await expectPortError(loaders["ON-03"]!(), "denied");
  });

  it("refuses an unknown status instead of coercing it", async () => {
    stubApi({
      "/platform/onboarding/cases": { data: { cases: [CASE] } },
      "/platform/onboarding/cases/SUP-000001": {
        data: { case: { ...CASE, status: "half_done", provisioning: { ...CASE.provisioning, status: "half_done" } } },
      },
    });
    const { loaders } = await import("@/lib/api/live/modules/onboarding");

    await expectPortError(loaders["ON-03"]!(), "error");
  });

  it("refuses a case whose status and provisioning status disagree", async () => {
    stubApi({
      "/platform/onboarding/cases": { data: { cases: [CASE] } },
      "/platform/onboarding/cases/SUP-000001": {
        data: { case: { ...CASE, provisioning: { ...CASE.provisioning, status: "succeeded" } } },
      },
    });
    const { loaders } = await import("@/lib/api/live/modules/onboarding");

    await expectPortError(loaders["ON-03"]!(), "error");
  });

  it("surfaces a missing case as not_found", async () => {
    stubApi({
      "/platform/onboarding/cases": { data: { cases: [CASE] } },
      "/platform/onboarding/cases/SUP-000001": {
        status: 404,
        error: { code: "not_found", message: "onboarding case not found" },
      },
    });
    const { loaders } = await import("@/lib/api/live/modules/onboarding");

    await expectPortError(loaders["ON-03"]!(), "not_found");
  });
});
