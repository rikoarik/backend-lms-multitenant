import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";

const runtime = () => createDemoRuntime();

async function asLearner() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_dimas");
  return ports;
}

describe("FE05 learner access and isolation", () => {
  it("allows a learner and an instructor read-only preview", async () => {
    const ports = await asLearner();
    const home = await ports.data.get("LE-01");
    expect(home.resumes.length).toBeGreaterThan(0);

    const other = runtime().ports;
    await other.demo?.switchIdentity("u_sari");
    const preview = await other.data.get("LE-01");
    expect(preview.scope.roleLabel).toContain("instructor");
    await expect(other.actions.submitAttempt({ assessmentId: "as_algebra_check", answers: [{ questionId: "q_1", value: "a" }], flagged: [] })).rejects.toMatchObject({ code: "denied" });
  });

  it("keeps tenant data isolated", async () => {
    const ports = await asLearner();
    const nusantara = await ports.data.get("LE-01");
    expect(nusantara.scope.tenantName).toContain("Nusantara");
    expect(nusantara.courses[0]?.title).toBe("Algebra foundations");

    await ports.session.switchTenant("t_aurora");
    const aurora = await ports.data.get("LE-01");
    expect(aurora.scope.tenantName).toContain("Aurora");
    expect(aurora.courses[0]?.title).toBe("Workplace safety");
  });

  it("never renders a withheld or pending result as zero", async () => {
    const ports = await asLearner();
    const withheld = await ports.data.get("LE-07", { id: "as_algebra_check" });
    expect(withheld.state).toBe("withheld");
    expect(withheld.scoreLabel).toBeNull();
    expect(withheld.scoreNote).toMatch(/not zero/i);

    const released = await ports.data.get("LE-07", { id: "as_algebra_released" });
    expect(released.state).toBe("released");
    expect(released.scoreLabel).toBe("80 / 100");
  });

  it("keeps an expired attempt unsubmittable and records a valid submission", async () => {
    const ports = await asLearner();
    const expired = await ports.actions.submitAttempt({
      assessmentId: "as_expired",
      answers: [{ questionId: "q_1", value: "a" }],
      flagged: [],
    });
    expect(expired.status).toBe("blocked");

    const submitted = await ports.actions.submitAttempt({
      assessmentId: "as_algebra_check",
      answers: [{ questionId: "q_1", value: "a" }],
      flagged: ["q_3"],
    });
    expect(submitted.status).toBe("recorded");
  });

  it("enforces invitation and full-cohort enrollment states", async () => {
    const ports = await asLearner();
    const invitation = await ports.actions.enrollInOffering({ offeringId: "offering_facilitation", intent: "enroll" });
    expect(invitation.status).toBe("blocked");

    const full = await ports.actions.enrollInOffering({ offeringId: "offering_full", intent: "enroll" });
    expect(full.status).toBe("queued");
  });
});

describe("FE05 certificates, notifications and public verification", () => {
  it("keeps security notices mandatory", async () => {
    const ports = await asLearner();
    const blocked = await ports.actions.updateNotificationPreference({ id: "pref_security", email: false, inApp: false });
    expect(blocked.status).toBe("blocked");
    const saved = await ports.actions.updateNotificationPreference({ id: "pref_live", email: false, inApp: true });
    expect(saved.status).toBe("saved");
  });

  it("shows a revoked certificate and requires no download success", async () => {
    const ports = await asLearner();
    const payload = await ports.data.get("LE-10");
    const revoked = payload.certificates.find((certificate) => certificate.state === "revoked");
    expect(revoked?.revokedReason).toBeTruthy();
    expect(payload.certificates.every((certificate) => certificate.downloadDisabledReason.length > 0)).toBe(true);
  });

  it("returns minimum data for public verification states", async () => {
    const ports = await asLearner();
    const valid = await ports.data.get("LE-12", { id: "VERIFY-ALG-0142" });
    expect(valid.state).toBe("valid");
    expect(valid.holderName).toBe("Dimas Aryo");

    const unknown = await ports.data.get("LE-12", { id: "UNKNOWN" });
    expect(unknown.state).toBe("not_found");
    expect(unknown.holderName).toBeNull();
    expect(unknown.courseTitle).toBeNull();
  });
});
