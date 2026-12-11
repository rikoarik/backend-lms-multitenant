import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";

const runtime = () => createDemoRuntime();

async function asInstructor() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_sari");
  return ports;
}

describe("FE06 examination access", () => {
  it("denies a learner and allows an evaluator", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_dimas");
    await expect(ports.data.get("EX-01")).rejects.toMatchObject({ code: "denied" });

    const instructor = await asInstructor();
    const sessions = await instructor.data.get("EX-01");
    expect(sessions.sessions.length).toBeGreaterThan(0);
    expect(sessions.scope.tenantName).toContain("Nusantara");
  });

  it("never exposes biometric or proctoring data", async () => {
    const ports = await asInstructor();
    const sessions = await ports.data.get("EX-01");
    const incidents = await ports.data.get("EX-02");
    const serialised = JSON.stringify({ sessions, incidents }).toLowerCase();
    for (const forbidden of ["webcam", "microphone", "face", "keystroke", "biometric"]) {
      // The copy may *state* that no biometric data exists; it must never carry a biometric value.
      expect(serialised).not.toMatch(new RegExp(`"${forbidden}(id|hash|score|match)"`));
    }
    expect(incidents.detail?.nonBiometricNote).toMatch(/no webcam/i);
  });
});

describe("FE06 session validation", () => {
  it("rejects an inverted window and an oversized question count", async () => {
    const ports = await asInstructor();
    const inverted = await ports.actions.scheduleExamSession({
      title: "Algebra retake",
      courseTitle: "Algebra foundations",
      windowStart: "2027-02-10T11:00",
      windowEnd: "2027-02-10T09:00",
      timezone: "Asia/Jakarta",
      poolId: "p_algebra_core",
      questionCount: 2,
      capacity: 20,
    });
    expect(inverted.status).toBe("validation_error");
    expect(inverted.status === "validation_error" && inverted.fields).toContain("windowEnd");

    const oversized = await ports.actions.scheduleExamSession({
      title: "Algebra retake",
      courseTitle: "Algebra foundations",
      windowStart: "2027-02-10T09:00",
      windowEnd: "2027-02-10T10:30",
      timezone: "Asia/Jakarta",
      poolId: "p_science_practical",
      questionCount: 5,
      capacity: 20,
    });
    expect(oversized.status).toBe("validation_error");
    expect(oversized.status === "validation_error" && oversized.fields).toContain("questionCount");
  });

  it("rejects an overlapping window for the same course", async () => {
    const ports = await asInstructor();
    const overlap = await ports.actions.scheduleExamSession({
      title: "Algebra second sitting",
      courseTitle: "Algebra foundations",
      windowStart: "2026-12-10T10:00",
      windowEnd: "2026-12-10T11:00",
      timezone: "Asia/Jakarta",
      poolId: "p_algebra_core",
      questionCount: 3,
      capacity: 20,
    });
    expect(overlap.status).toBe("validation_error");
    expect(overlap.status === "validation_error" && overlap.fields).toContain("window");
  });

  it("accepts a valid non-overlapping session", async () => {
    const ports = await asInstructor();
    const created = await ports.actions.scheduleExamSession({
      title: "Algebra retake",
      courseTitle: "Leadership essentials",
      windowStart: "2027-02-10T09:00",
      windowEnd: "2027-02-10T10:30",
      timezone: "Asia/Jakarta",
      poolId: "p_algebra_core",
      questionCount: 3,
      capacity: 20,
    });
    expect(created.status).toBe("saved");
    expect(created.message).toMatch(/no learner was enrolled/i);
  });
});

describe("FE06 incident decisions", () => {
  it("requires a reason to decide an incident", async () => {
    const ports = await asInstructor();
    const missing = await ports.actions.decideExamIncident({ incidentId: "inc_001", decision: "dismiss", reason: "" });
    expect(missing.status).toBe("validation_error");
    expect(missing.status === "validation_error" && missing.fields).toContain("reason");

    const recorded = await ports.actions.decideExamIncident({
      incidentId: "inc_001",
      decision: "dismiss",
      reason: "Single network drop with no lost time",
    });
    expect(recorded.status).toBe("recorded");

    const after = await ports.data.get("EX-02", { id: "inc_001" });
    expect(after.detail?.decisionReason).toMatch(/no lost time/i);
  });

  it("requires a future expiry and a reason for an accommodation", async () => {
    const ports = await asInstructor();
    const past = await ports.actions.grantExamAccommodation({
      incidentId: "inc_001",
      extraMinutes: 10,
      expiresAt: "2020-01-01T10:00",
      reason: "Extra time for a documented need",
    });
    expect(past.status).toBe("validation_error");
    expect(past.status === "validation_error" && past.fields).toContain("expiresAt");

    const noReason = await ports.actions.grantExamAccommodation({
      incidentId: "inc_001",
      extraMinutes: 10,
      expiresAt: "2027-01-12T10:30",
      reason: "",
    });
    expect(noReason.status).toBe("validation_error");

    const granted = await ports.actions.grantExamAccommodation({
      incidentId: "inc_001",
      extraMinutes: 10,
      expiresAt: "2027-01-12T10:30",
      reason: "Extra time for a documented need",
    });
    expect(granted.status).toBe("recorded");
  });

  it("refuses to re-grant an expired accommodation", async () => {
    const ports = await asInstructor();
    const incidents = await ports.data.get("EX-02", { id: "inc_004" });
    expect(incidents.detail?.accommodation?.expired).toBe(true);
    const blocked = await ports.actions.grantExamAccommodation({
      incidentId: "inc_004",
      extraMinutes: 10,
      expiresAt: "2027-01-12T10:30",
      reason: "Extend the previous accommodation",
    });
    expect(blocked.status).toBe("blocked");
  });

  it("denies a learner the incident monitor", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_dimas");
    await expect(ports.data.get("EX-02")).rejects.toMatchObject({ code: "denied" });
    await expect(
      ports.actions.decideExamIncident({ incidentId: "inc_001", decision: "dismiss", reason: "not allowed here" }),
    ).rejects.toMatchObject({ code: "denied" });
  });
});
