import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";
import {
  buildPlanDiff,
  isActivationReady,
  lifecycleTone,
  moduleDependency,
  platformRoleGrants,
  quantityLabel,
} from "@/lib/platform";
import type { PlanVersionVM } from "@/lib/api/types";

const runtime = () => createDemoRuntime();

async function asPlatformAdmin() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_yusuf");
  return ports;
}

describe("FE03 platform access and data boundaries", () => {
  it("denies a tenant-only account and grants a platform admin", async () => {
    const { ports } = runtime();
    await expect(ports.data.get("PL-01")).rejects.toMatchObject({ code: "denied" });
    await ports.demo?.switchIdentity("u_yusuf");
    const overview = await ports.data.get("PL-01");
    expect(overview.access.role).toBe("platform_admin");
    expect(overview.tenants).toHaveLength(6);
  });

  it("marks support read-only outside the case queue", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_support");
    const overview = await ports.data.get("PL-01");
    expect(overview.access.role).toBe("support");
    expect(overview.access.grants.tenantLifecycle).toBe(false);
    expect(overview.access.grants.supportCaseWrite).toBe(true);
    expect(overview.access.readOnlyReason).toBeTruthy();
    await expect(
      ports.actions.requestPlatformChange({ kind: "suspend", tenantId: "t_nusantara", reason: "long enough reason", confirmation: "nusantara" }),
    ).rejects.toMatchObject({ code: "denied" });
  });

  it("requires case/reason/scope/expiry, blocks self-approval, and records audit", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_yusuf");

    const missing = await ports.actions.requestPlatformChange({
      kind: "support_access",
      intent: "request",
      caseId: "SUP-1043",
      reason: "",
      scope: "settings_read",
      expiryHours: 4,
    });
    expect(missing.status).toBe("validation_error");

    const requested = await ports.actions.requestPlatformChange({
      kind: "support_access",
      intent: "request",
      caseId: "SUP-1043",
      reason: "Assisted reconciliation review",
      scope: "settings_read",
      expiryHours: 4,
    });
    expect(requested.status).toBe("recorded");

    const selfApproval = await ports.actions.requestPlatformChange({
      kind: "support_access",
      intent: "approve",
      caseId: "SUP-1043",
      reason: "Assisted reconciliation review",
      scope: "settings_read",
      expiryHours: 4,
    });
    expect(selfApproval.status).toBe("blocked");

    const approved = await ports.actions.requestPlatformChange({
      kind: "support_access",
      intent: "approve",
      caseId: "SUP-1044",
      reason: "Second administrator approval",
      scope: "members_read",
      expiryHours: 4,
    });
    expect(approved.status).toBe("approved");

    const support = await ports.data.get("PL-07");
    expect(support.audit.some((event) => event.action.includes("approved scoped support access"))).toBe(true);
    expect(support.supportAccess.grants.some((grant) => grant.caseId === "SUP-1044" && grant.active)).toBe(true);

    const ended = await ports.actions.requestPlatformChange({
      kind: "support_access",
      intent: "exit",
      caseId: "SUP-1044",
      reason: "",
      scope: "members_read",
      expiryHours: 4,
    });
    expect(ended.status).toBe("ended");
  });

  it("does not expose tenant-private content in platform payloads", async () => {
    const ports = await asPlatformAdmin();
    const collectKeys = (value: unknown, keys: string[] = []): string[] => {
      if (Array.isArray(value)) {
        for (const item of value) collectKeys(item, keys);
      } else if (value && typeof value === "object") {
        for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
          keys.push(key);
          collectKeys(child, keys);
        }
      }
      return keys;
    };
    const overview = collectKeys(await ports.data.get("PL-01"));
    const tenants = collectKeys(await ports.data.get("PL-02"));
    const forbiddenKeys = ["grades", "gradeValue", "messages", "mediaContent", "assessmentAnswer"];
    for (const key of forbiddenKeys) {
      expect(overview).not.toContain(key);
      expect(tenants).not.toContain(key);
    }
    const serialized = JSON.stringify(await ports.data.get("PL-02"));
    expect(serialized).toContain("***@");
  });

  it("never carries a credential value", async () => {
    const ports = await asPlatformAdmin();
    const settings = await ports.data.get("PL-09");
    const secrets = settings.groups.flatMap((group) => group.rows.map((row) => row.secret)).filter(Boolean);
    expect(secrets.length).toBeGreaterThan(0);
    for (const secret of secrets) {
      if (secret && secret.masked) expect(secret.masked).toMatch(/^••••(?: [0-9a-f]{4})?$/);
    }
    const serialized = JSON.stringify(settings);
    expect(serialized).not.toContain("sk_live");
    expect(serialized).not.toContain("password=");
  });
});

describe("FE03 pure platform logic", () => {
  it("computes module dependency closure and activation readiness", () => {
    const catalog = [
      { key: "learning", dependencies: [] },
      { key: "assessment", dependencies: ["learning"] },
      { key: "school", dependencies: ["learning", "assessment"] },
    ];
    const dependency = moduleDependency("school", catalog);
    expect(dependency.closure).toEqual(expect.arrayContaining(["learning", "assessment"]));
    expect(dependency.missing).toEqual([]);
    const ready = isActivationReady({ key: "school", dependencies: ["learning", "assessment"] }, ["learning", "assessment"], catalog);
    expect(ready.ready).toBe(true);
    const blocked = isActivationReady({ key: "school", dependencies: ["learning", "assessment"] }, ["learning"], catalog);
    expect(blocked.ready).toBe(false);
    expect(blocked.missingDependencies).toContain("assessment");
  });

  it("computes plan diffs without changing entitlements", () => {
    const from: PlanVersionVM = {
      id: "growth_v5", planId: "growth", planName: "Growth", version: 5, versionLabel: "v5",
      status: "published", statusLabel: "Published", effectiveAt: "2026-10-01T00:00:00+07:00", effectiveLabel: "Effective 2026-10-01",
      limits: [{ key: "ai_messages", label: "AI messages", value: 5000, valueLabel: "5,000" }],
      modules: ["Learning"], note: "",
    };
    const to: PlanVersionVM = {
      ...from, id: "growth_v6", version: 6, versionLabel: "v6", status: "draft", statusLabel: "Draft",
      effectiveLabel: "Proposed 2027-01-01",
      limits: [{ key: "ai_messages", label: "AI messages", value: 7500, valueLabel: "7,500" }],
    };
    const diff = buildPlanDiff(from, to);
    expect(diff.publishable).toBe(true);
    expect(diff.limitChanges[0]?.direction).toBe("increase");
    expect(diff.impacts.length).toBeGreaterThan(0);
  });

  it("keeps null distinct from zero and role grants explicit", () => {
    expect(quantityLabel(null, "GB")).toBe("Not reported");
    expect(quantityLabel(0, "GB")).toBe("0 GB");
    expect(platformRoleGrants("support").planPublish).toBe(false);
    expect(platformRoleGrants("platform_admin").planPublish).toBe(true);
  });
});

describe("FE03 lifecycle, expiry and dependency guards", () => {
  it("maps every tenant lifecycle to a distinct, non-colour-only tone", () => {
    expect(lifecycleTone("trial")).toBe("info");
    expect(lifecycleTone("active")).toBe("success");
    expect(lifecycleTone("past_due")).toBe("warning");
    expect(lifecycleTone("restricted")).toBe("warning");
    expect(lifecycleTone("suspended")).toBe("danger");
    expect(lifecycleTone("archived")).toBe("neutral");
  });

  it("never shows an expired support grant as active", async () => {
    const ports = await asPlatformAdmin();
    const support = await ports.data.get("PL-07");
    const expired = support.supportAccess.grants.find((grant) => grant.id === "sg_1038");
    expect(expired?.state).toBe("expired");
    expect(expired?.active).toBe(false);
    expect(support.supportAccess.current?.active).toBe(true);
    expect(support.supportAccess.current?.id).not.toBe("sg_1038");
  });

  it("returns requires_reauth for suspend/resume and changes no lifecycle state", async () => {
    const ports = await asPlatformAdmin();
    const suspended = await ports.actions.requestPlatformChange({
      kind: "suspend",
      tenantId: "t_rimba",
      reason: "Invoice unresolved after the grace period",
      confirmation: "rimba",
    });
    expect(suspended.status).toBe("requires_reauth");
    expect(suspended.message).toContain("Nothing was suspended");

    const mismatched = await ports.actions.requestPlatformChange({
      kind: "suspend",
      tenantId: "t_rimba",
      reason: "Invoice unresolved after the grace period",
      confirmation: "nusantara",
    });
    expect(mismatched.status).toBe("validation_error");
    if (mismatched.status === "validation_error") expect(mismatched.fields).toContain("confirmation");

    const after = await ports.data.get("PL-02", { id: "rimba" });
    expect(after.detail?.tenant.lifecycle).toBe("past_due");

    const resumed = await ports.actions.requestPlatformChange({
      kind: "resume",
      tenantId: "t_komunitas",
      reason: "Invoice dispute resolved with the owner",
    });
    expect(resumed.status).toBe("requires_reauth");
  });

  it("blocks plan publish and provider verification without a server action", async () => {
    const ports = await asPlatformAdmin();
    const published = await ports.actions.requestPlatformChange({
      kind: "plan_publish",
      planId: "plan_growth_v5",
      reason: "Attempting to publish an already published plan",
      effectiveAt: "2027-02-01T00:00:00+07:00",
    });
    expect(published.status).toBe("blocked");

    const draft = await ports.actions.requestPlatformChange({
      kind: "plan_publish",
      planId: "plan_growth_v6",
      reason: "Raise the AI allowance for the next billing period",
      effectiveAt: "2027-02-01T00:00:00+07:00",
    });
    expect(draft.status).toBe("requires_reauth");

    const verify = await ports.actions.requestPlatformChange({ kind: "provider_verify", provider: "ai" });
    expect(verify.status).toBe("blocked");
    if (verify.status === "blocked") expect(verify.message).toContain("no secret was read");
  });

  it("closes every first-party dependency chain used by activation impact", () => {
    const catalog = [
      { key: "learning", dependencies: [] },
      { key: "assessment", dependencies: [] },
      { key: "media", dependencies: [] },
      { key: "school", dependencies: ["learning", "assessment"] },
      { key: "higher_ed", dependencies: ["learning", "assessment"] },
      { key: "commerce", dependencies: ["learning"] },
      { key: "ai", dependencies: ["learning"] },
      { key: "white_label", dependencies: ["media"] },
    ];
    expect(moduleDependency("school", catalog).closure.sort()).toEqual(["assessment", "learning"]);
    expect(moduleDependency("higher_ed", catalog).closure.sort()).toEqual(["assessment", "learning"]);
    expect(moduleDependency("commerce", catalog).closure).toEqual(["learning"]);
    expect(moduleDependency("ai", catalog).closure).toEqual(["learning"]);
    expect(moduleDependency("white_label", catalog).closure).toEqual(["media"]);
    expect(moduleDependency("learning", catalog).dependentsClosure).toEqual(
      expect.arrayContaining(["school", "higher_ed", "commerce", "ai"]),
    );
  });
});
