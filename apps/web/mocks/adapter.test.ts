import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";
import { PortError } from "@/lib/api/errors";

const runtime = () => createDemoRuntime();

describe("demo ports: deterministic and fail-visible", () => {
  it("requires a second factor and never returns a session on password alone", async () => {
    const { ports } = runtime();
    const first = await ports.actions.startSignIn({ email: "dimas@student.example", password: "demo1234" });
    expect(first.status).toBe("mfa_required");
    if (first.status !== "mfa_required") return;
    const wrong = await ports.actions.verifyMfa({ challengeId: first.challengeId, code: "111111" });
    expect(wrong.status).toBe("invalid");
    const right = await ports.actions.verifyMfa({ challengeId: first.challengeId, code: "246810" });
    expect(right.status).toBe("ok");
    if (right.status === "ok") expect(right.redirectTo).toContain("/t/");
    const session = await ports.session.get();
    expect(session?.user.email).toBe("dimas@student.example");
  });

  it("returns generic reset responses and rejects weak passwords", async () => {
    const { ports } = runtime();
    const sent = await ports.actions.requestPasswordReset({ email: "nobody@example.org" });
    expect(sent.status).toBe("sent_generic");
    const weak = await ports.actions.completePasswordReset({
      token: "demo-reset",
      password: "short",
      confirm: "short",
    });
    expect(weak.status).toBe("weak_password");
  });

  it("enforces demo membership on tenant switch", async () => {
    const { ports } = runtime();
    await expect(ports.session.switchTenant("t_komunitas")).rejects.toBeInstanceOf(PortError);
    const switched = await ports.session.switchTenant("t_aurora");
    expect(switched.activeTenantId).toBe("t_aurora");
    expect(switched.mode).toBe("teach");
  });

  it("checks slugs without inventing availability for reserved or taken values", async () => {
    const { ports } = runtime();
    expect((await ports.actions.checkSlug("platform")).status).toBe("reserved");
    expect((await ports.actions.checkSlug("nusantara")).status).toBe("taken");
    expect((await ports.actions.checkSlug("new-academy")).status).toBe("available");
    expect((await ports.actions.checkSlug("Bad Slug!")).status).toBe("invalid");
  });

  it("surfaces denied, timeout and empty scenarios instead of falling back to success", async () => {
    const { ports } = runtime();
    ports.demo?.setScenario("denied");
    await expect(ports.data.get("AU-03")).rejects.toMatchObject({ code: "denied" });

    ports.demo?.setScenario("empty");
    const empty = await ports.data.get("AU-03");
    expect(empty.memberships).toHaveLength(0);
    expect(empty.invitations).toHaveLength(0);

    ports.demo?.setScenario("success");
    const ready = await ports.data.get("AU-03");
    expect(ready.memberships.length).toBeGreaterThan(0);
  });

  it("records export and checklist mutations as demo-only state", async () => {
    const { ports } = runtime();
    expect((await ports.actions.requestAccountExport()).status).toBe("queued");
    const profile = await ports.data.get("AU-02");
    expect(profile.exportRequest?.status).toBe("queued");
    const before = await ports.data.get("ON-04");
    expect(before.completion.done).toBeLessThan(before.completion.total);
    const toggled = await ports.actions.toggleChecklistItem("people_learners");
    expect(toggled.status).toBe("updated");
    const after = await ports.data.get("ON-04");
    expect(after.completion.done).toBe(before.completion.done + 1);
  });
});
