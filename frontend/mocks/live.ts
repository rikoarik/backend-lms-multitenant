import { PortError } from "@/lib/api/errors";
import type {
  LearningScopeVM,
  LiveLobbyPayload,
  LiveReplayPayload,
  LiveReviewPayload,
  LiveRoomPayload,
  LiveSessionVM,
  LiveSessionsPayload,
  PresetKey,
  RoleKey,
  TenantLifecycle,
  TimelineEventVM,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

export const LIVE_FIXTURE_MARKER = "SYNTHETIC_FE08_FIXTURE";
export const LIVE_NOW = "2026-12-03T09:00:00+07:00";

export interface LiveContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  actor: string;
  activeBranchId: string | "all";
  lifecycle: TenantLifecycle;
  preset: PresetKey;
  branchLabel: string;
  roleLabel: string;
}

export interface AttendanceCorrection {
  minutes: number;
  reason: string;
  at: string;
}

export interface LiveState {
  /** Keyed `sessionId:attendanceId`; append-only so a correction is never overwritten. */
  attendanceCorrections: Record<string, AttendanceCorrection[]>;
}

export function createLiveState(): LiveState {
  return { attendanceCorrections: {} };
}

const LIVE_ROLES: Record<string, RoleKey[]> = {
  "LV-01": ["owner", "admin", "branch_admin", "instructor"],
  "LV-02": ["owner", "admin", "branch_admin", "instructor", "learner"],
  "LV-03": ["owner", "admin", "branch_admin", "instructor", "learner"],
  "LV-04": ["owner", "admin", "branch_admin", "instructor"],
  "LV-05": ["owner", "admin", "branch_admin", "instructor", "learner"],
};

export function assertLiveAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = LIVE_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This live area requires a teaching, learner or administrator grant.");
  }
}

function scopeOf(ctx: LiveContextInput): LearningScopeVM {
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.preset,
    lifecycle: ctx.lifecycle,
    roleLabel: ctx.roleLabel,
    branchLabel: ctx.branchLabel,
    branchScope: ctx.activeBranchId === "all" ? "all" : "single",
    grants: {
      author: false,
      publish: false,
      offerings: false,
      enrollments: false,
      questionBank: false,
      assessments: false,
      assignments: false,
      evaluation: false,
      grades: false,
      gradesPublish: false,
      calendar: false,
      media: false,
      certificates: false,
      teach: true,
    },
  };
}

function isNusantara(ctx: LiveContextInput): boolean {
  return ctx.tenant.slug === "nusantara";
}

interface SessionSeed {
  id: string;
  title: string;
  host: string;
  startAt: string;
  capacity: number;
  registered: number;
  state: LiveSessionVM["state"];
  recordingState: LiveSessionVM["recordingState"];
  branchIds: string[];
  note: string;
}

function seeds(ctx: LiveContextInput): SessionSeed[] {
  if (isNusantara(ctx)) {
    return [
      {
        id: "lv_algebra_01",
        title: "Algebra review live",
        host: "Sari Wulandari",
        startAt: "2026-12-04T19:00:00+07:00",
        capacity: 30,
        registered: 24,
        state: "scheduled",
        recordingState: "none",
        branchIds: ["b_jkt"],
        note: "Recording requires a participant consent notice before it can start.",
      },
      {
        id: "lv_science_live",
        title: "Science lab walkthrough",
        host: "Sari Wulandari",
        startAt: "2026-12-03T09:00:00+07:00",
        capacity: 20,
        registered: 18,
        state: "live",
        recordingState: "none",
        branchIds: ["b_bdg"],
        note: "No media server is connected; the room shows a token-failed state.",
      },
      {
        id: "lv_leadership_ended",
        title: "Leadership clinic",
        host: "Rani Prameswari",
        startAt: "2026-11-28T19:00:00+07:00",
        capacity: 25,
        registered: 22,
        state: "ended",
        recordingState: "ready",
        branchIds: ["b_bdg"],
        note: "Recording processed by the fixture; playback is available until expiry.",
      },
      {
        id: "lv_onboarding_canceled",
        title: "Onboarding Q&A",
        host: "Bagus Hartono",
        startAt: "2026-12-15T10:00:00+07:00",
        capacity: 40,
        registered: 0,
        state: "canceled",
        recordingState: "none",
        branchIds: ["b_jkt", "b_bdg"],
        note: "Canceled by an administrator. A canceled session is never joinable.",
      },
    ];
  }
  return [
    {
      id: "lv_tenant_01",
      title: "Live workshop",
      host: "Dewi Anggraini",
      startAt: "2026-12-04T19:00:00+07:00",
      capacity: 20,
      registered: 8,
      state: "scheduled",
      recordingState: "none",
      branchIds: ctx.tenant.branches.map((branch) => branch.id),
      note: "No media server is connected in this demo.",
    },
  ];
}

const STATE_LABEL: Record<LiveSessionVM["state"], string> = {
  scheduled: "Scheduled",
  live: "Live now",
  ended: "Ended",
  canceled: "Canceled",
};

const STATE_TONE: Record<LiveSessionVM["state"], LiveSessionVM["tone"]> = {
  scheduled: "info",
  live: "success",
  ended: "neutral",
  canceled: "danger",
};

const RECORDING_LABEL: Record<LiveSessionVM["recordingState"], string> = {
  none: "Not recorded",
  processing: "Processing",
  ready: "Processed",
  failed: "Processing failed",
};

function sessionVM(seed: SessionSeed, ctx: LiveContextInput): LiveSessionVM {
  return {
    id: seed.id,
    title: seed.title,
    host: seed.host,
    startAt: seed.startAt,
    timezone: "Asia/Jakarta",
    capacity: seed.capacity,
    registered: seed.registered,
    state: seed.state,
    stateLabel: STATE_LABEL[seed.state],
    tone: STATE_TONE[seed.state],
    recordingState: seed.recordingState,
    recordingLabel: RECORDING_LABEL[seed.recordingState],
    branchLabel:
      ctx.activeBranchId === "all"
        ? "All permitted branches"
        : ctx.tenant.branches.find((branch) => branch.id === ctx.activeBranchId)?.name ?? "All permitted branches",
    note: seed.note,
  };
}

function scopedSeeds(ctx: LiveContextInput): SessionSeed[] {
  return seeds(ctx).filter((seed) => ctx.activeBranchId === "all" || seed.branchIds.includes(ctx.activeBranchId));
}

export function buildLiveSessions(ctx: LiveContextInput, query?: { id?: string }): LiveSessionsPayload {
  const list = scopedSeeds(ctx);
  const sessions = list.map((seed) => sessionVM(seed, ctx));
  const selected = sessions.find((session) => session.id === query?.id) ?? sessions[0] ?? null;
  const canSchedule = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role));
  const rows = sessions.map((session) => ({
    id: session.id,
    href: `/t/${ctx.tenant.slug}/live/sessions?id=${session.id}`,
    cells: {
      session: { text: session.title, sub: session.host, kind: "strong" as const },
      start: { text: `${session.startAt.slice(0, 16).replace("T", " ")}`, sub: session.timezone, kind: "text" as const },
      seats: { text: `${session.registered} / ${session.capacity}`, kind: "text" as const, align: "end" as const },
      state: { text: session.stateLabel, kind: "badge" as const, tone: session.tone },
      recording: { text: session.recordingLabel, kind: "text" as const },
    },
  }));
  return {
    scope: scopeOf(ctx),
    sessions,
    table: {
      caption: "Live sessions",
      columns: [
        { key: "session", label: "Session", sortable: true, priority: "primary" },
        { key: "start", label: "Start" },
        { key: "seats", label: "Registered", align: "end" },
        { key: "state", label: "State" },
        { key: "recording", label: "Recording" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: 20,
      emptyTitle: "No live sessions in this scope",
      emptyDescription: "A branch filter can hide every session. Clear it or ask for a grant.",
    },
    selected,
    createDisabledReason: canSchedule
      ? undefined
      : "Your role can attend sessions but not schedule them. Ask an administrator for a host grant.",
    policies: [
      "No media server, TURN or recording pipeline is connected in this demo.",
      "A canceled session is read-only and is never shown as joinable.",
      "Recording requires an explicit consent notice before it can start.",
    ],
    notices: [
      {
        id: "notice_live_synthetic",
        tone: "info",
        title: "No media is captured",
        description:
          "This demo never opens a camera, microphone or peer connection. Lobby and room states are presentation only.",
      },
    ],
    notes: ["Attendance and recording states are fixture-driven; no stream URL exists."],
  };
}

export function buildLobby(ctx: LiveContextInput, sessionId: string): LiveLobbyPayload {
  const session = buildLiveSessions(ctx, { id: sessionId }).selected;
  if (!session) throw new PortError("not_found", "This live session is not in your scope.");
  const isLearner = ctx.roles.includes("learner");
  const denied = session.state === "ended" || session.state === "canceled";
  return {
    scope: scopeOf(ctx),
    session: {
      id: session.id,
      title: session.title,
      host: session.host,
      scheduleLabel: `${session.startAt.slice(0, 16).replace("T", " ")} · ${session.timezone}`,
      timezone: session.timezone,
    },
    checks: [
      { id: "chk_camera", label: "Camera", state: "denied", note: "This demo never requests a camera; a read-only fallback is offered." },
      { id: "chk_mic", label: "Microphone", state: "denied", note: "No microphone is requested in this demo." },
      { id: "chk_network", label: "Network", state: "granted", note: "Browser reports a connection. It is not a media-server health check." },
      { id: "chk_browser", label: "Browser support", state: "granted", note: "Chromium supports the media stack; no peer connection is opened." },
    ],
    consent: {
      required: true,
      granted: false,
      note: "Consent is required before joining. Recording consent is separate and never preselected.",
    },
    joinDisabledReason: denied
      ? session.state === "canceled"
        ? "This session was canceled and cannot be joined."
        : "This session has ended and cannot be joined."
      : isLearner
        ? "Consent must be recorded before joining. Ask the host or an administrator in this demo."
        : undefined,
    fallbackNote:
      "If a device is blocked, join in read-only mode: slides and captions remain available, but no audio or video is sent.",
    policies: [
      "Camera and microphone permissions are never requested by this demo.",
      "Consent is a hard gate; the join button stays disabled until it is recorded.",
      "No media token is issued and no peer connection is created.",
    ],
    notices: [],
    notes: ["A denied device does not block the read-only fallback."],
  };
}

export function buildRoom(ctx: LiveContextInput, sessionId: string): LiveRoomPayload {
  const session = buildLiveSessions(ctx, { id: sessionId }).selected;
  if (!session) throw new PortError("not_found", "This live session is not in your scope.");
  const isHost = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role));
  const role: LiveRoomPayload["role"] = isHost ? "host" : "participant";
  const state: LiveRoomPayload["state"] =
    session.state === "live"
      ? "token_failed"
      : session.state === "ended"
        ? "ended"
        : session.state === "canceled"
          ? "ended"
          : "token_failed";
  const stateLabel =
    session.state === "canceled"
      ? "Session canceled"
      : state === "token_failed"
        ? "Waiting for the host"
        : "Ended";
  const tone = session.state === "canceled" ? "danger" : state === "token_failed" ? "warning" : "neutral";
  return {
    scope: scopeOf(ctx),
    session: { id: session.id, title: session.title, host: session.host, scheduleLabel: `${session.startAt.slice(0, 16).replace("T", " ")} · ${session.timezone}` },
    role,
    roleLabel: isHost ? "Host" : "Participant",
    state,
    stateLabel,
    tone,
    tokenNote:
      session.state === "canceled"
        ? "This session was canceled. No room is opened and no token was issued."
        : session.state === "scheduled"
          ? "This session has not started. No room is open yet and no token was issued."
          : "No media server is connected, so no join token was issued. Nothing was retried and no stream was opened.",
    participants: [
      { id: "p_host", name: session.host, roleLabel: "Host", mic: "muted", handRaised: false },
      { id: "p_learner", name: "Dimas Aryo", roleLabel: "Participant", mic: "blocked", handRaised: true },
    ],
    chat: [
      {
        id: "chat_1",
        author: session.host,
        body: "Welcome. This demo has no live audio or video; the room chrome is a presentation only.",
        at: "2026-12-03 09:01",
        localOnly: true,
      },
    ],
    recording: {
      state: session.recordingState === "ready" ? "active" : session.recordingState === "processing" ? "requested" : "blocked",
      label: session.recordingLabel,
      note: "Recording is not started in this demo; the indicator shows the fixture state only.",
    },
    controls: [
      { id: "ctrl_mute", label: "Mute all", disabledReason: isHost ? "No media server is connected." : "Host only." },
      { id: "ctrl_record", label: "Request recording", disabledReason: "Recording needs a media pipeline and participant consent." },
      { id: "ctrl_leave", label: "Leave", disabledReason: undefined },
    ],
    reconnectNote:
      state === "token_failed"
        ? "Reconnect is disabled: without a media server a retry would claim a connection that cannot happen."
        : undefined,
    policies: [
      "Chat is local-only in this demo and is not delivered to anyone.",
      "The recording indicator reflects a fixture state; no capture occurs.",
      "A token failure is stated plainly and never faked as reconnecting.",
    ],
    notices: [],
    notes: ["No join token, TURN credential or stream URL is present in this payload."],
  };
}

export function buildReview(ctx: LiveContextInput, state: LiveState, sessionId: string): LiveReviewPayload {
  const session = buildLiveSessions(ctx, { id: sessionId }).selected;
  if (!session) throw new PortError("not_found", "This live session is not in your scope.");
  const originalMinutes: Record<string, number> = { att_1: 64, att_2: 51, att_3: 51, att_4: 12 };
  const rowSeed = [
    { id: "att_1", name: session.host, joinedAt: "2026-11-28 18:58", leftAt: "2026-11-28 20:02" },
    { id: "att_2", name: "Dimas Aryo", joinedAt: "2026-11-28 19:04", leftAt: "2026-11-28 19:55" },
    { id: "att_3", name: "Citra Dewi", joinedAt: "2026-11-28 19:10", leftAt: "2026-11-28 20:01" },
    { id: "att_4", name: "Eka Putri", joinedAt: "2026-11-28 19:00", leftAt: "2026-11-28 19:12" },
  ];
  const correctionsFor = (attendanceId: string) => state.attendanceCorrections[`${session.id}:${attendanceId}`] ?? [];
  const attendance = rowSeed.map((row) => {
    const corrections = correctionsFor(row.id);
    const latest = corrections[corrections.length - 1];
    return {
      ...row,
      durationLabel: latest
        ? `${originalMinutes[row.id]} min → ${latest.minutes} min (corrected)`
        : `${originalMinutes[row.id]} min`,
      note: latest ? latest.reason : undefined,
    };
  });
  const corrected = Object.entries(state.attendanceCorrections)
    .filter(([key]) => key.startsWith(`${session.id}:`))
    .reduce((sum, [, list]) => sum + list.length, 0);
  const history: TimelineEventVM[] = [
    {
      id: "hist_live_1",
      actor: "System",
      action: "session ended",
      target: session.title,
      at: "2026-11-28 20:02",
    },
    ...Object.entries(state.attendanceCorrections)
      .filter(([key]) => key.startsWith(`${session.id}:`))
      .flatMap(([key, list]) =>
        list.map((entry, index) => ({
          id: `hist_live_corr_${key}_${index}`,
          actor: ctx.actor,
          action: "corrected attendance",
          target: key.split(":").pop() ?? key,
          at: entry.at,
          reason: `${entry.minutes} min: ${entry.reason}`,
        })),
      ),
  ];
  const recordingState = session.recordingState === "failed" ? "failed" : session.recordingState === "ready" ? "ready" : "processing";
  return {
    scope: scopeOf(ctx),
    session: { id: session.id, title: session.title, startedAt: session.startAt },
    attendance,
    counts: { joined: 4, absent: 1, corrected },
    correctionPolicy:
      "An attendance correction needs a reason of at least 8 characters and appends to history. The original duration is never overwritten or deleted.",
    recording: {
      state: recordingState,
      label: recordingState === "ready" ? "Processed" : recordingState === "failed" ? "Processing failed" : "Processing",
      tone: recordingState === "ready" ? "success" : recordingState === "failed" ? "danger" : "info",
      retryDisabledReason:
        recordingState === "ready"
          ? "Recording is already processed."
          : "Retry is disabled: no recording worker is connected and a retry would claim progress that cannot happen.",
    },
    history,
    notices: [
      {
        id: "notice_live_review",
        tone: "info",
        title: "Synthetic attendance",
        description: "Attendance rows and recording states are fixture data. No media was captured or processed.",
      },
    ],
    notes: ["A correction is additive; the original row stays in history."],
  };
}

export function buildReplay(ctx: LiveContextInput, sessionId: string): LiveReplayPayload {
  const session = buildLiveSessions(ctx, { id: sessionId }).selected;
  if (!session) throw new PortError("not_found", "This live session is not in your scope.");
  const state: LiveReplayPayload["state"] =
    session.recordingState === "ready" ? "available" : session.recordingState === "failed" ? "expired" : "processing";
  const stateLabel = state === "available" ? "Available" : state === "expired" ? "Expired" : "Processing";
  const tone = state === "available" ? "success" : state === "expired" ? "warning" : "info";
  return {
    scope: scopeOf(ctx),
    session: { id: session.id, title: session.title, endedAt: session.startAt },
    state,
    stateLabel,
    tone,
    retentionNote: "Replays are retained for 30 days after the session ends; expired replays are removed, not archived.",
    transcript:
      state === "available"
        ? [
            { id: "tr_1", at: "00:14", speaker: session.host, text: "Welcome to the clinic. We will cover two feedback models." },
            { id: "tr_2", at: "03:20", speaker: "Dimas Aryo", text: "Could you repeat the second model?" },
            { id: "tr_3", at: "03:44", speaker: session.host, text: "Of course — it starts with a concrete observation." },
          ]
        : [],
    playerDisabledReason:
      state === "available"
        ? "No stream URL exists in this demo; the transcript is shown instead."
        : state === "expired"
          ? "This replay is outside the retention window and cannot be played."
          : "The recording is still processing; no player is available yet.",
    consentNote: "Playback is available only to members with access to the session's course.",
    notices: [],
    notes: ["No recording file, stream URL or download link is present in this payload."],
  };
}