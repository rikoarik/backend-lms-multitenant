import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * SY-01 / SY-02 system state screens.
 *
 * These must render even when the API is down: a recovery screen that needs a
 * network call cannot report a network failure. The tests assert they resolve
 * purely from the reason code and never fabricate invoice, quota or session
 * figures the demo fixtures used to show.
 */

afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

describe("SY-01 access states", () => {
  it("resolves every access reason without touching the network", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
      calls.push(String(input));
      return new Response("{}", { status: 200 });
    });

    const { loaders } = await import("@/lib/api/live/modules/system");
    for (const reason of ["no_access", "module_disabled", "quota", "restricted", "suspended"]) {
      const payload = await loaders["SY-01"]!({ reason });
      expect(payload.reason).toBe(reason);
      expect(payload.title.length).toBeGreaterThan(0);
      expect(payload.helpText.length).toBeGreaterThan(0);
    }
    expect(calls).toEqual([]);
  });

  it("never prints an invented invoice or quota figure", async () => {
    const { loaders } = await import("@/lib/api/live/modules/system");

    const quota = await loaders["SY-01"]!({ reason: "quota" });
    const quotaText = quota.details.map((row) => `${row.label} ${row.value}`).join(" ");
    // The demo build printed "5,000 of 5,000 messages"; the live page must not.
    expect(quotaText).not.toMatch(/5,000/);
    expect(quota.details).toContainEqual({
      label: "Usage",
      value: "Current usage figures are not shown on this page.",
    });
    expect(quota.primary.href).toBe("/t/…/billing/usage");

    const restricted = await loaders["SY-01"]!({ reason: "restricted" });
    const restrictedText = restricted.details.map((row) => `${row.label} ${row.value}`).join(" ");
    // The demo build printed a specific invoice id and amount.
    expect(restrictedText).not.toMatch(/INV-2026/);
    expect(restrictedText).not.toMatch(/Rp /);
  });

  it("falls back to a valid reason for an unknown query value", async () => {
    const { loaders } = await import("@/lib/api/live/modules/system");
    const payload = await loaders["SY-01"]!({ reason: "not_a_real_reason" });
    expect(payload.reason).toBe("no_access");
  });
});

describe("SY-02 recovery states", () => {
  it("returns ordered steps for each recovery reason", async () => {
    const { loaders } = await import("@/lib/api/live/modules/system");
    for (const reason of ["offline", "error", "reconnect", "not_found", "update_required"]) {
      const payload = await loaders["SY-02"]!({ reason });
      expect(payload.reason).toBe(reason);
      expect(payload.steps.length).toBeGreaterThan(0);
      // `offline` and `not_found` have no in-progress step: one waits for the
      // network, the other is a terminal verdict.
      if (reason === "reconnect" || reason === "error" || reason === "update_required") {
        expect(payload.steps.some((step) => step.state === "active")).toBe(true);
      }
      expect(payload.steps.some((step) => step.state !== "pending")).toBe(true);
      expect(payload.checkedAt).toBeTruthy();
    }
  });

  it("does not invent a session id or attempt count", async () => {
    const { loaders } = await import("@/lib/api/live/modules/system");
    const payload = await loaders["SY-02"]!({ reason: "reconnect" });
    const text = payload.details.map((row) => `${row.label} ${row.value}`).join(" ");
    expect(text).not.toMatch(/Algebra foundations/);
    expect(text).not.toMatch(/2 of 3/);
  });
});
