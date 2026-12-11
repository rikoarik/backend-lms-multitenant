import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { LiveReviewPayload, LiveSessionsPayload } from "@/lib/api/types";
import { I18nProvider } from "@/lib/i18n/provider";
import { createDemoRuntime } from "@/mocks/adapter";
import { LiveReviewScreen, LiveSessionsScreen } from "./screens";

const screenData = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api/context", () => ({
  useScreenData: screenData,
  usePorts: () => ({}),
}));

vi.mock("next/navigation", () => ({
  useParams: () => ({ sessionId: "review-session" }),
  useSearchParams: () => new URLSearchParams(),
}));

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

describe("LV-04 review presentation", () => {
  const joinedAt = "2026-12-04T20:01:00Z";
  const occurredAt = "2026-12-04T20:59:00Z";

  async function reviewData(timezone: string): Promise<LiveReviewPayload> {
    const ports = await asInstructor();
    const demo = await ports.data.get("LV-04", { id: "lv_leadership_ended" });
    return {
      ...demo,
      scope: { ...demo.scope, roleLabel: "Owner", branchLabel: "Selected branch", branchScope: "single" },
      session: { id: "review-session", title: "Branch workshop", startedAt: null, timezone, branchLabel: "Actual branch" },
      attendance: [
        { id: "u1", name: "u1", joinedAt, leftAt: occurredAt, minutes: 51 },
        { id: "u2", name: "u2", joinedAt: "2026-12-04T20:01:00", leftAt: null, minutes: 0 },
        { id: "u3", name: "u3", joinedAt: null, leftAt: null, minutes: null },
      ],
      correctionDisabledReason: "Attendance corrections are unavailable. This review is read-only.",
      history: [{ id: "m1", actor: "u9", target: "u1", action: "Mute", at: occurredAt, reason: "Session policy" }],
      notices: [],
    };
  }

  it.each([
    { locale: "en", branch: "Session branch: Actual branch", minutes: "51 min", zero: "0 min", joined: "Joined", left: "Left", target: "Target", notRecorded: "Time not recorded", noMinutes: "No presence minutes recorded", date: "5 Dec 2026" },
    { locale: "id", branch: "Cabang sesi: Actual branch", minutes: "51 mnt", zero: "0 mnt", joined: "Bergabung", left: "Keluar", target: "Sasaran", notRecorded: "Waktu tidak tercatat", noMinutes: "Belum ada menit kehadiran yang tercatat", date: "5 Des 2026" },
  ] as const)("shows branch, arbitrary minutes, timestamps and target in $locale", async ({ locale, branch, minutes, zero, joined, left, target, notRecorded, noMinutes, date }) => {
    const data = await reviewData("Asia/Jakarta");
    screenData.mockReturnValue({ data, status: "success" });
    render(<I18nProvider initialLocale={locale}><LiveReviewScreen /></I18nProvider>);

    expect(screen.getByText(branch)).toBeVisible();
    expect(screen.queryByText("Selected branch")).not.toBeInTheDocument();
    expect(screen.getByText(minutes)).toBeVisible();
    expect(screen.getByText(zero)).toBeVisible();
    expect(screen.getByText(noMinutes)).toBeVisible();
    expect(screen.getByText(new RegExp(`^${joined}: ${date}.*03[.:]01$`))).toBeVisible();
    expect(screen.getByText(new RegExp(`^${left}: ${date}.*03[.:]59$`))).toBeVisible();
    expect(screen.getAllByText(`${joined}: ${notRecorded}`, { exact: true })).toHaveLength(2);
    expect(screen.getAllByText(`${left}: ${notRecorded}`, { exact: true })).toHaveLength(2);
    expect(screen.getByText(`${target}: u1`)).toBeVisible();
    expect(screen.getByText(new RegExp(`u9.*${date}.*03[.:]59.*Session policy`))).toBeVisible();
  });

  it("labels an unassigned session without showing the selected branch", async () => {
    const data = await reviewData("UTC");
    screenData.mockReturnValue({ data: { ...data, session: { ...data.session, branchLabel: null } }, status: "success" });
    render(<I18nProvider initialLocale="en"><LiveReviewScreen /></I18nProvider>);

    const scope = screen.getByRole("group", { name: "Live session scope" });
    expect(within(scope).getByText("Session branch: No branch assigned")).toBeVisible();
    expect(within(scope).queryByText("Selected branch")).not.toBeInTheDocument();
  });

  it.each(["invalid/zone", ""])("falls back to UTC and labels it when the session zone is %j", async (timezone) => {
    const data = await reviewData(timezone);
    screenData.mockReturnValue({ data, status: "success" });
    render(<I18nProvider initialLocale="en"><LiveReviewScreen /></I18nProvider>);

    expect(screen.getByText("Time zone: UTC")).toBeVisible();
    expect(screen.getByText(/^Joined: 4 Dec 2026.*20:01$/)).toBeVisible();
    expect(screen.getByText(/u9.*4 Dec 2026.*20:59/)).toBeVisible();
  });
});

describe("LV-01 attendance review link", () => {
  it.each([true, false])("renders only an available review link (%s)", async (hasLink) => {
    const ports = await asInstructor();
    const sessions = await ports.data.get("LV-01");
    const href = "/t/nusantara/live/sessions/review-session/review";
    const data: LiveSessionsPayload = { ...sessions, reviewHref: hasLink ? href : undefined };
    screenData.mockReturnValue({ data, status: "success" });
    render(<I18nProvider initialLocale="id"><LiveSessionsScreen /></I18nProvider>);

    const detail = screen.getByRole("heading", { level: 2, name: "Tinjauan langsung aljabar" }).closest("section");
    expect(detail).not.toBeNull();
    const link = within(detail!).queryByRole("link", { name: "Tinjau kehadiran" });
    if (hasLink) expect(link).toHaveAttribute("href", href);
    else expect(link).not.toBeInTheDocument();
  });
});