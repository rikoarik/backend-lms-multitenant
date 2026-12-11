import { describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AppProviders } from "@/lib/api/context";
import { createDemoRuntime } from "@/mocks/adapter";
import { buildSession, TENANTS } from "@/mocks/fixtures";
import { buildBilling, buildWhiteLabel, type TenantContextInput } from "@/mocks/tenant";
import { ErrorState } from "@/components/ui/states";
import { BrandingScreen } from "./BrandingScreen";
import { MembersScreen } from "./MembersScreen";
import { RolesScreen } from "./RolesScreen";
import { WhiteLabelScreen } from "./WhiteLabelScreen";

const runtime = () => createDemoRuntime();

describe("tenant ports (FE02 payload contracts)", () => {
  it("TN-01 exposes four defined KPIs, a 7-day chart, three queues and a checklist", async () => {
    const { ports } = runtime();
    const payload = await ports.data.get("TN-01");
    expect(payload.metrics).toHaveLength(4);
    for (const metric of payload.metrics) {
      expect(metric.definition.length).toBeGreaterThan(0);
      expect(metric.period?.length ?? 0).toBeGreaterThan(0);
    }
    expect(payload.activity.points).toHaveLength(7);
    expect(payload.activity.tableEquivalent).toHaveLength(7);
    expect(payload.queues.map((queue) => queue.id)).toEqual(["queue_ungraded", "queue_live", "queue_alerts"]);
    expect(payload.onboarding.total).toBeGreaterThan(payload.onboarding.done);
    expect(payload.branchTable.rows.length).toBeGreaterThan(0);
    expect(payload.scope.branchScope).toBe("all");
  });

  it("branch switching narrows TN-01 numbers without widening the role", async () => {
    const { ports } = runtime();
    const all = await ports.data.get("TN-01");
    await ports.session.switchBranch("b_jkt");
    const scoped = await ports.data.get("TN-01");
    expect(scoped.scope.branchScope).toBe("single");
    expect(scoped.scope.branchLabel).toBe("Jakarta Campus");
    expect(scoped.scope.scopeNotice).toContain("Branch filter active");
    const allLearners = Number(all.metrics[0]?.value.replaceAll(",", ""));
    const scopedLearners = Number(scoped.metrics[0]?.value.replaceAll(",", ""));
    expect(scopedLearners).toBeLessThan(allLearners);
  });

  it("TN-03 contains only this workspace's people and records demo suspension intent", async () => {
    const { ports } = runtime();
    const payload = await ports.data.get("TN-03");
    expect(payload.members.length).toBeGreaterThan(5);
    for (const member of payload.members) {
      expect(member.email).toMatch(/@(nusantara|student)\.example$/);
    }
    expect(payload.members.filter((member) => member.status === "suspended")).toHaveLength(1);
    const suspend = await ports.actions.requestTenantChange({
      kind: "member_suspend",
      memberId: "m_gilang",
      reason: "Duplicate enrollment review",
    });
    expect(suspend.status).toBe("recorded");
    expect(suspend.message).toContain("No session was revoked");
  });

  it("TN-05 validates accents and terminology before a demo-only save", async () => {
    const { ports } = runtime();
    const payload = await ports.data.get("TN-05");
    expect(payload.terminology.map((item) => item.key)).toEqual([
      "learner",
      "instructor",
      "course",
      "group",
      "organization",
    ]);
    expect(payload.domain.status).toBe("verified");
    const demoSettings = {
      terminology: { learner: "Student", course: "Subject" }, locale: "en", timeZone: "Asia/Jakarta",
    } as const;
    const input = { tenantSlug: payload.scope.slug, demoSettings };
    const invalid = await ports.actions.saveBranding({ ...input, accent: "not-a-colour" });
    expect(invalid).toMatchObject({ status: "validation_error", fields: ["accent"] });
    const invalidTerms = await ports.actions.saveBranding({
      ...input, accent: "", demoSettings: { ...demoSettings, terminology: { course: "Subject" } },
    });
    expect(invalidTerms).toMatchObject({ status: "validation_error", fields: ["terminology"] });
    const reset = await ports.actions.saveBranding({ ...input, accent: "" });
    expect(reset).toMatchObject({ status: "saved", accent: "" });
  });

  it("TN-07 separates SaaS billing from course commerce and requires a server plan change", async () => {
    const { ports } = runtime();
    const payload = await ports.data.get("TN-07");
    expect(payload.invoices.length).toBeGreaterThan(2);
    expect(payload.pastDue?.invoiceId).toBe("INV-2026-0114");
    expect(payload.commerce.enabled).toBe(false);
    for (const plan of payload.plans) {
      expect(plan.effectiveDate.length).toBeGreaterThan(0);
      expect(plan.taxNote.length).toBeGreaterThan(0);
      expect(plan.impact.length).toBeGreaterThan(0);
    }
    const change = await ports.actions.requestTenantChange({
      kind: "plan_change",
      planId: "starter",
      reason: "Cost review",
    });
    expect(change.status).toBe("blocked");
  });

  it("TN-11 never promises store approval and keeps the release queue visible", async () => {
    const { ports } = runtime();
    const payload = await ports.data.get("TN-11");
    expect(payload.request.status).toBe("submitted");
    expect(payload.steps.some((step) => step.state === "active" && step.id === "submitted")).toBe(true);
    expect(payload.approval.disclaimer).toContain("not promised");
    expect(payload.queue.length).toBeGreaterThan(0);
    const build = await ports.actions.requestTenantChange({
      kind: "white_label",
      packageId: "wl_nusantara_01",
      reason: "New build",
    });
    expect(build.status).toBe("blocked");
  });

  it("tenant settings are denied for a learner identity instead of faking data", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_dimas");
    await expect(ports.data.get("TN-01")).rejects.toMatchObject({ code: "denied" });
    await expect(ports.data.get("TN-11")).rejects.toMatchObject({ code: "denied" });
  });

  it("a finance administrator reads billing but cannot open the owner-only package page", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_bagus");
    const billing = await ports.data.get("TN-07");
    expect(billing.scope.grants.billing).toBe(true);
    expect(billing.scope.grants.billingWrite).toBe(true);
    expect(billing.scope.grants.whiteLabel).toBe(false);
    await expect(ports.data.get("TN-11")).rejects.toMatchObject({ code: "denied" });
    await expect(ports.data.get("TN-04")).resolves.toBeTruthy();
  });

  it("every tenant payload resolves a scope for all eleven families", async () => {
    const { ports } = runtime();
    const ids = [
      "TN-01",
      "TN-02",
      "TN-03",
      "TN-04",
      "TN-05",
      "TN-06",
      "TN-07",
      "TN-08",
      "TN-09",
      "TN-10",
      "TN-11",
    ] as const;
    for (const id of ids) {
      const payload = await ports.data.get(id);
      expect(payload.scope.tenantName).toBe("Nusantara Institute");
      expect(payload.scope.roleLabel.length).toBeGreaterThan(0);
      expect(payload.scope.grants.organization).toBe(true);
    }
  });

  it("policy, entitlement and ownership actions stay blocked or require re-authentication", async () => {
    const { ports } = runtime();
    const roles = await ports.data.get("TN-04");
    expect(roles.highRisk.disabledReason.length).toBeGreaterThan(0);
    const modules = await ports.data.get("TN-06");
    expect(modules.activationDisabledReason).toContain("Nothing is enabled");
    const privacy = await ports.data.get("TN-09");
    expect(privacy.requestDisabledReason.length).toBeGreaterThan(0);
    expect(privacy.exportRequests.length).toBeGreaterThan(0);
    const audit = await ports.data.get("TN-10");
    expect(audit.ownerTransfer.confirmDisabledReason).toContain("does not execute");
    expect(audit.events.length).toBeGreaterThan(3);
    const transfer = await ports.actions.requestTenantChange({
      kind: "owner_transfer",
      recipientEmail: "bagus@nusantara.example",
      reason: "Review",
    });
    expect(transfer.status).toBe("requires_reauth");
  });

  it("empty scenario keeps arrays empty rather than inventing members", async () => {
    const { ports } = runtime();
    ports.demo?.setScenario("empty");
    const payload = await ports.data.get("TN-03");
    expect(payload.members).toHaveLength(0);
    expect(payload.scope.tenantName.length).toBeGreaterThan(0);
  });

  it("the second demo tenant carries its own billing records, not the first tenant's", async () => {
    const aurora = TENANTS.find((tenant) => tenant.id === "t_aurora");
    if (!aurora) throw new Error("aurora fixture missing");
    const payload = buildBilling({
      tenant: aurora,
      roles: ["owner"],
      mode: "manage",
      activeBranchId: "all",
    });
    expect(payload.scope.tenantName).toBe("Aurora Skills Academy");
    expect(payload.invoices[0]?.id).toBe("INV-2026-0312");
    expect(payload.commerce.enabled).toBe(true);
  });
});

describe("MembersScreen interaction", () => {
  it("filters the member directory by search text", async () => {
    const user = userEvent.setup();
    render(
      <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
        <MembersScreen />
      </AppProviders>,
    );
    expect(await screen.findByRole("heading", { name: "Members" })).toBeInTheDocument();
    expect((await screen.findAllByText("Rani Prameswari")).length).toBeGreaterThan(0);
    const search = screen.getByLabelText("Search members by name or email");
    await user.type(search, "Citra");
    expect(await screen.findByText(/Showing 1 of 11 members in this scope/)).toBeInTheDocument();
    expect(screen.getAllByText("Citra Dewi").length).toBeGreaterThan(0);
    expect(screen.queryAllByText("Rani Prameswari")).toHaveLength(0);
  });

  it("opens a read-only member detail dialog with suspend and close controls", async () => {
    const modal = typeof HTMLDialogElement === "undefined" ? undefined : HTMLDialogElement.prototype;
    const hadShowModal = modal !== undefined && typeof modal.showModal === "function";
    const hadClose = modal !== undefined && typeof modal.close === "function";
    if (modal && !hadShowModal) {
      Object.defineProperty(modal, "showModal", {
        value(this: HTMLDialogElement) {
          this.setAttribute("open", "");
        },
        configurable: true,
        writable: true,
      });
    }
    if (modal && !hadClose) {
      Object.defineProperty(modal, "close", {
        value(this: HTMLDialogElement) {
          this.removeAttribute("open");
        },
        configurable: true,
        writable: true,
      });
    }
    try {
      const user = userEvent.setup();
      render(
        <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
          <MembersScreen />
        </AppProviders>,
      );
      expect(await screen.findByRole("heading", { name: "Members" })).toBeInTheDocument();
      const openers = await screen.findAllByRole("button", { name: "View details for Citra Dewi" });
      expect(openers.length).toBeGreaterThan(0);
      await user.click(openers[0]!);
      const dialog = await screen.findByRole("dialog");
      expect(dialog).toBeInTheDocument();
      expect(dialog.textContent).toContain("citra@student.example");
      expect(dialog.textContent).toContain("Roles:");
      expect(dialog.textContent).toContain("Learner");
      expect(dialog.textContent).toContain("Branches:");
      expect(dialog.textContent).toContain("Jakarta Campus");
      expect(dialog.textContent).toContain("Last active:");
      expect(within(dialog).getByRole("button", { name: "Suspend" })).toBeInTheDocument();
      expect(within(dialog).getAllByRole("button", { name: "Close" }).length).toBeGreaterThanOrEqual(2);
      await user.click(within(dialog).getAllByRole("button", { name: "Close" }).at(-1)!);
      cleanup();
    } finally {
      if (modal) {
        if (!hadShowModal) delete (modal as unknown as Record<string, unknown>)["showModal"];
        if (!hadClose) delete (modal as unknown as Record<string, unknown>)["close"];
      }
    }
  });
});

describe("FE02 frontend fix regressions", () => {
  it("renders retry only for retryable codes and h1 for full-page tenant errors", async () => {
    const user = userEvent.setup();
    const retryable = vi.fn();
    const { rerender } = render(
      <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
        <ErrorState code="timeout" onRetry={retryable} />
      </AppProviders>,
    );
    expect(screen.getByRole("heading", { level: 3 })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(retryable).toHaveBeenCalledTimes(1);

    rerender(
      <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
        <ErrorState code="denied" onRetry={() => undefined} headingLevel="h1" />
      </AppProviders>,
    );
    expect(screen.getByRole("heading", { level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open workspaces" })).toHaveAttribute("href", "/account/workspaces");
  });

  it("derives the white-label config badge from the disabled reason, not a hardcoded lock", () => {
    const { ports } = runtime();
    return ports.data.get("TN-11").then((payload) => {
      const locked = Boolean(payload.configDisabledReason);
      expect(locked).toBe(true);
      const tenant = TENANTS[0];
      if (!tenant) throw new Error("nusantara fixture missing");
      const lockedPayload = buildWhiteLabel({
        tenant,
        roles: ["owner"],
        mode: "manage",
        activeBranchId: "all",
      } satisfies TenantContextInput);
      expect(Boolean(lockedPayload.configDisabledReason)).toBe(true);
      render(
        <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
          <WhiteLabelScreen />
        </AppProviders>,
      );
      return expect(screen.findByText(/Locked ·/)).resolves.toBeInTheDocument();
    });
  });

  it("keeps the member module labels aligned with the module catalog copy", async () => {
    const { ports } = runtime();
    const modules = await ports.data.get("TN-06");
    const labels = new Map(modules.modules.map((module) => [module.state, module.stateLabel]));
    expect(labels.get("enabled")).toBe("Enabled");
    expect(labels.get("available")).toBe("Available");
    expect(labels.get("locked")).toContain("Locked");
  });

  it("exposes scrollable regions with keyboard focus for roles, members and the build queue", async () => {
    render(
      <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
        <RolesScreen />
      </AppProviders>,
    );
    expect(await screen.findByRole("region", { name: "Permission matrix, scrollable" })).toHaveAttribute("tabindex", "0");

    render(
      <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
        <MembersScreen />
      </AppProviders>,
    );
    expect(await screen.findByRole("region", { name: "Member directory, scrollable" })).toBeInTheDocument();
  });

  it("supports resetting the tenant accent to the platform default", async () => {
    const user = userEvent.setup();
    render(
      <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
        <BrandingScreen tenantSlug="nusantara" />
      </AppProviders>,
    );
    expect(await screen.findByRole("heading", { name: "Branding & terminology" })).toBeInTheDocument();
    expect(await screen.findByDisplayValue("#1767C5")).toBeInTheDocument();
    expect(screen.getByLabelText("Learner label")).toBeEnabled();
    expect(screen.getByLabelText("Default locale")).toBeEnabled();
    expect(screen.getByLabelText("Default time zone")).toBeEnabled();
    const reset = await screen.findByRole("button", { name: "Use platform default" });
    expect(reset).toBeEnabled();
    const accent = screen.getByLabelText("Accent hex value");
    await user.clear(accent);
    expect(await screen.findByRole("button", { name: "Use platform default" })).toBeDisabled();
    await user.type(accent, "nope");
    expect(await screen.findByText("Contrast check failed")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Use platform default" })).toBeEnabled();
    await user.clear(accent);
    await user.type(accent, "#0F6B5C");
    expect(await screen.findByText("Contrast passes")).toBeInTheDocument();
    const enabledReset = await screen.findByRole("button", { name: "Use platform default" });
    expect(enabledReset).toBeEnabled();
    await user.click(enabledReset);
    expect(await screen.findByText("Platform default")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Use platform default" })).toBeDisabled();

    const picker = screen.getByLabelText("Pick accent color");
    fireEvent.change(picker, { target: { value: "#0f6b5c" } });
    expect(await screen.findByDisplayValue("#0F6B5C")).toBeInTheDocument();
    expect(await screen.findByText("Contrast passes")).toBeInTheDocument();
  });
});


describe("FE02 review regressions: tenant boundaries and delegation", () => {
  it("does not leak Nusantara roles/audit records into another tenant", async () => {
    const { ports } = runtime();
    await ports.actions.acceptInvitation("inv_cendekia");
    await ports.session.switchTenant("t_cendekia");
    const roles = JSON.stringify(await ports.data.get("TN-04")).toLowerCase();
    const audit = JSON.stringify(await ports.data.get("TN-10")).toLowerCase();
    for (const forbidden of ["nusantara", "jakarta campus", "bandung", "bagus@", "sup-1042", "rani prameswari", "inv-2026-0114"]) {
      expect(roles).not.toContain(forbidden);
      expect(audit).not.toContain(forbidden);
    }
  });

  it("narrows branch tables and grants to the selected branch without zeroed out-of-scope rows", async () => {
    const { ports } = runtime();
    await ports.session.switchBranch("b_jkt");
    const branches = JSON.stringify(await ports.data.get("TN-02"));
    const roles = JSON.stringify(await ports.data.get("TN-04"));
    expect(branches).not.toContain("Bandung");
    expect(roles).not.toContain("Bandung");
    const overview = await ports.data.get("TN-01");
    expect(JSON.stringify(overview.branchTable)).not.toContain("Bandung");
    expect(JSON.stringify(overview.branchTable)).not.toContain("Surabaya Annex");
  });

  it("enforces a branch-admin delegation ceiling and branch creation limit", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_tari");
    const members = await ports.data.get("TN-03");
    expect(members.inviteRoles.map((role) => role.value)).not.toContain("administrator");
    expect(members.inviteRoles.map((role) => role.value)).not.toContain("branch_admin");
    const denial = await ports.actions.inviteMember({ email: "new@example.org", role: "administrator", branchId: "all" });
    expect(denial.status).toBe("validation_error");
    const scopeDenial = await ports.actions.inviteMember({ email: "new@example.org", role: "instructor", branchId: "all" });
    expect(scopeDenial.status).toBe("validation_error");
    if (scopeDenial.status === "validation_error") expect(scopeDenial.fields).toContain("branchId");
    const allowed = await ports.actions.inviteMember({ email: "new@example.org", role: "instructor", branchId: "Jakarta Campus" });
    expect(allowed.status).toBe("queued");
    const branches = await ports.data.get("TN-02");
    expect(branches.createDisabledReason).toBeTruthy();
    expect(branches.branches.every((branch) => branch.id === "b_jkt")).toBe(true);
  });

  it("rejects support access without a case or reason and records a valid bounded request", async () => {
    const { ports } = runtime();
    const invalid = await ports.actions.requestTenantChange({
      kind: "support_access",
      caseId: "",
      scope: "",
      durationHours: 2,
      reason: "",
    });
    expect(invalid.status).toBe("validation_error");
    const valid = await ports.actions.requestTenantChange({
      kind: "support_access",
      caseId: "NUS-1042",
      scope: "settings_read",
      durationHours: 2,
      reason: "Assisted onboarding review",
    });
    expect(valid.status).toBe("recorded");
  });
});
