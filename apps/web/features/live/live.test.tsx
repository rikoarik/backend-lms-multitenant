import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";

const runtime = () => createDemoRuntime();

async function asInstructor() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_sari");
  return ports;
}

async function asLearner() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_dimas");
  return ports;
}

describe("FE08 live access and isolation", () => {
  it("denies a learner the session manager and allows the learner lobby", async () => {
    const learner = await asLearner();
    await expect(learner.data.get("LV-01")).rejects.toMatchObject({ code: "denied" });
    const lobby = await learner.data.get("LV-02", { id: "lv_algebra_01" });
    expect(lobby.session.title).toBe("Algebra review live");

    const instructor = await asInstructor();
    const sessions = await instructor.data.get("LV-01");
    expect(sessions.sessions.length).toBeGreaterThan(0);
  });

  it("keeps tenant data isolated", async () => {
    const ports = await asInstructor();
    const nusantara = await ports.data.get("LV-01");
    expect(nusantara.scope.tenantName).toContain("Nusantara");
    await ports.session.switchTenant("t_aurora");
    const aurora = await ports.data.get("LV-01");
    expect(aurora.scope.tenantName).toContain("Aurora");
    expect(aurora.sessions.some((session) => session.id === "lv_algebra_01")).toBe(false);
  });
});

describe("FE08 lobby and room honesty", () => {
  it("requires consent before joining and keeps a read-only fallback", async () => {
    const ports = await asLearner();
    const lobby = await ports.data.get("LV-02", { id: "lv_algebra_01" });
    expect(lobby.consent.required).toBe(true);
    expect(lobby.consent.granted).toBe(false);
    expect(lobby.joinDisabledReason).toBeTruthy();
    expect(lobby.fallbackNote).toMatch(/read-only/i);
    expect(lobby.checks.some((check) => check.state === "denied")).toBe(true);
  });

  it("never issues a media token and states the token failure", async () => {
    const ports = await asLearner();
    const room = await ports.data.get("LV-03", { id: "lv_science_live" });
    expect(room.state).toBe("token_failed");
    expect(room.tokenNote).toMatch(/no media server/i);
    const serialised = JSON.stringify(room).toLowerCase();
    expect(serialised).not.toMatch(/"(turn|stun|streamurl|jointoken)"/);
    expect(room.chat.every((entry) => entry.localOnly)).toBe(true);
    expect(room.recording.state).not.toBe("active");
  });

  it("refuses to join a canceled or ended session", async () => {
    const ports = await asLearner();
    const canceled = await ports.data.get("LV-02", { id: "lv_onboarding_canceled" });
    expect(canceled.joinDisabledReason).toMatch(/canceled/i);
    const ended = await ports.data.get("LV-02", { id: "lv_leadership_ended" });
    expect(ended.joinDisabledReason).toMatch(/ended/i);
  });
});

describe("FE08 attendance and replay", () => {
  it("requires a reason for an attendance correction and appends history", async () => {
    const ports = await asInstructor();
    const missing = await ports.actions.correctAttendance({
      sessionId: "lv_leadership_ended",
      attendanceId: "att_4",
      minutes: 42,
      reason: "",
    });
    expect(missing.status).toBe("validation_error");
    expect(missing.status === "validation_error" && missing.fields).toContain("reason");

    const recorded = await ports.actions.correctAttendance({
      sessionId: "lv_leadership_ended",
      attendanceId: "att_4",
      minutes: 42,
      reason: "Learner reconnected after a network drop",
    });
    expect(recorded.status).toBe("recorded");

    const review = await ports.data.get("LV-04", { id: "lv_leadership_ended" });
    expect(review.counts.corrected).toBe(1);
    expect(review.history.some((event) => event.action === "corrected attendance")).toBe(true);
  });

  it("never advances a recording to ready and disables retry with a reason", async () => {
    const ports = await asInstructor();
    const review = await ports.data.get("LV-04", { id: "lv_algebra_01" });
    expect(review.recording.state).toBe("processing");
    expect(review.recording.retryDisabledReason).toMatch(/no recording worker/i);
  });

  it("shows a transcript only when the replay is available", async () => {
    const ports = await asInstructor();
    const available = await ports.data.get("LV-05", { id: "lv_leadership_ended" });
    expect(available.state).toBe("available");
    expect(available.transcript.length).toBeGreaterThan(0);
    expect(available.playerDisabledReason).toMatch(/no stream url/i);

    const processing = await ports.data.get("LV-05", { id: "lv_algebra_01" });
    expect(processing.state).toBe("processing");
    expect(processing.transcript).toHaveLength(0);
  });

  it("denies a learner an attendance correction", async () => {
    const ports = await asLearner();
    await expect(
      ports.actions.correctAttendance({ sessionId: "lv_leadership_ended", attendanceId: "att_4", minutes: 42, reason: "Not allowed here" }),
    ).rejects.toMatchObject({ code: "denied" });
  });
});