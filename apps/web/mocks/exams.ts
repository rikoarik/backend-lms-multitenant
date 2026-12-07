import { PortError } from "@/lib/api/errors";
import type {
  ExamIncidentDetailVM,
  ExamIncidentVM,
  ExamIncidentsPayload,
  ExamSessionVM,
  ExamSessionsPayload,
  LearningScopeVM,
  RoleKey,
  TableVM,
  TenantLifecycle,
  PresetKey,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

export const EXAM_FIXTURE_MARKER = "SYNTHETIC_FE06_FIXTURE";
export const EXAM_NOW = "2026-12-03T09:00:00+07:00";
export const EXAM_NOW_MS = Date.parse(EXAM_NOW);

export interface ExamContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  actor: string;
  activeBranchId: string | "all";
  lifecycle: TenantLifecycle;
  preset: PresetKey;
  branchLabel: string;
  roleLabel: string;
}

function scopeOf(ctx: ExamContextInput): LearningScopeVM {
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.preset,
    lifecycle: ctx.lifecycle,
    roleLabel: ctx.roleLabel,
    branchLabel: ctx.branchLabel,
    branchScope: ctx.activeBranchId === "all" ? "all" : "single",
    scopeNotice:
      ctx.activeBranchId === "all"
        ? undefined
        : `Branch scope: ${ctx.branchLabel} only. Sessions and incidents from other branches are not returned.`,
    grants: {
      author: false,
      publish: false,
      offerings: false,
      enrollments: false,
      questionBank: false,
      assessments: true,
      assignments: false,
      evaluation: true,
      grades: true,
      gradesPublish: false,
      calendar: false,
      media: false,
      certificates: false,
      teach: true,
    },
  };
}

const SESSION_ROLES: Record<string, RoleKey[]> = {
  "EX-01": ["owner", "admin", "branch_admin", "instructor"],
  "EX-02": ["owner", "admin", "branch_admin", "instructor", "evaluator"],
};

export function assertExamAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = SESSION_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This examination area requires a teaching, evaluator or administrator grant.");
  }
}

function isNusantara(ctx: ExamContextInput): boolean {
  return ctx.tenant.slug === "nusantara";
}

function table(caption: string, columns: TableVM["columns"], rows: TableVM["rows"], emptyTitle: string, emptyDescription: string): TableVM {
  return { caption, columns, rows, total: rows.length, page: 1, pageSize: 20, emptyTitle, emptyDescription };
}

interface SessionSeed {
  id: string;
  title: string;
  courseTitle: string;
  windowStart: string;
  windowEnd: string;
  poolId: string;
  poolLabel: string;
  poolSize: number;
  questionCount: number;
  capacity: number;
  registered: number;
  state: ExamSessionVM["state"];
  eligibilityLabel: string;
  accommodations: number;
  branchIds: string[];
  note: string;
}

function sessionSeeds(ctx: ExamContextInput): SessionSeed[] {
  if (isNusantara(ctx)) {
    return [
      {
        id: "exs_algebra_final",
        title: "Algebra final",
        courseTitle: "Algebra foundations",
        windowStart: "2026-12-10T09:00:00+07:00",
        windowEnd: "2026-12-10T10:30:00+07:00",
        poolId: "p_algebra_core",
        poolLabel: "Algebra core pool",
        poolSize: 3,
        questionCount: 3,
        capacity: 30,
        registered: 24,
        state: "scheduled",
        eligibilityLabel: "Jakarta branch + Algebra completion",
        accommodations: 1,
        branchIds: ["b_jkt"],
        note: "Server time is authoritative for the window; the browser clock never extends it.",
      },
      {
        id: "exs_science_live",
        title: "Science practical check",
        courseTitle: "Science practicals",
        windowStart: "2026-12-03T09:00:00+07:00",
        windowEnd: "2026-12-03T09:45:00+07:00",
        poolId: "p_science_practical",
        poolLabel: "Science practical pool",
        poolSize: 1,
        questionCount: 1,
        capacity: 20,
        registered: 18,
        state: "live",
        eligibilityLabel: "Bandung branch",
        accommodations: 0,
        branchIds: ["b_bdg"],
        note: "Live window. No proctoring stream, webcam or identity check exists in this demo.",
      },
      {
        id: "exs_leadership_closed",
        title: "Leadership quiz",
        courseTitle: "Leadership essentials",
        windowStart: "2026-11-20T13:00:00+07:00",
        windowEnd: "2026-11-20T14:00:00+07:00",
        poolId: "p_algebra_core",
        poolLabel: "Algebra core pool",
        poolSize: 3,
        questionCount: 3,
        capacity: 25,
        registered: 25,
        state: "closed",
        eligibilityLabel: "Bandung branch",
        accommodations: 1,
        branchIds: ["b_bdg"],
        note: "Closed window. Results follow the assessment release policy.",
      },
      {
        id: "exs_onboarding_canceled",
        title: "Onboarding safety check",
        courseTitle: "New staff onboarding",
        windowStart: "2026-12-15T10:00:00+07:00",
        windowEnd: "2026-12-15T11:00:00+07:00",
        poolId: "p_algebra_core",
        poolLabel: "Algebra core pool",
        poolSize: 3,
        questionCount: 3,
        capacity: 40,
        registered: 0,
        state: "canceled",
        eligibilityLabel: "All branches",
        accommodations: 0,
        branchIds: ["b_jkt", "b_bdg"],
        note: "Canceled by an administrator. A canceled session is never joinable.",
      },
    ];
  }
  const first = isNusantara(ctx) ? "Safety check" : "Workplace safety check";
  return [
    {
      id: "exs_tenant_final",
      title: `${first} — final`,
      courseTitle: isNusantara(ctx) ? "Workplace safety" : "Service excellence",
      windowStart: "2026-12-10T09:00:00+07:00",
      windowEnd: "2026-12-10T10:00:00+07:00",
      poolId: "pool_main",
      poolLabel: "Main pool",
      poolSize: 3,
      questionCount: 3,
      capacity: 20,
      registered: 8,
      state: "scheduled",
      eligibilityLabel: "All permitted branches",
      accommodations: 0,
      branchIds: ctx.tenant.branches.map((branch) => branch.id),
      note: "Server time is authoritative for the window; the browser clock never extends it.",
    },
  ];
}

function sessionVM(seed: SessionSeed, ctx: ExamContextInput): ExamSessionVM {
  const stateLabel =
    seed.state === "scheduled"
      ? "Scheduled"
      : seed.state === "live"
        ? "Live now"
        : seed.state === "closed"
          ? "Closed"
          : "Canceled";
  const tone =
    seed.state === "scheduled" ? "info" : seed.state === "live" ? "success" : seed.state === "closed" ? "neutral" : "danger";
  const branchLabel =
    ctx.activeBranchId === "all"
      ? "All permitted branches"
      : ctx.tenant.branches.find((branch) => branch.id === ctx.activeBranchId)?.name ?? "All permitted branches";
  return {
    id: seed.id,
    title: seed.title,
    courseTitle: seed.courseTitle,
    windowStart: seed.windowStart,
    windowEnd: seed.windowEnd,
    timezone: "Asia/Jakarta",
    poolId: seed.poolId,
    poolLabel: seed.poolLabel,
    poolSize: seed.poolSize,
    questionCount: seed.questionCount,
    capacity: seed.capacity,
    registered: seed.registered,
    state: seed.state,
    stateLabel,
    tone,
    eligibilityLabel: seed.eligibilityLabel,
    accommodations: seed.accommodations,
    note: `${seed.note} Scope: ${branchLabel}.`,
  };
}

export function buildExamSessions(ctx: ExamContextInput, query?: { id?: string }): ExamSessionsPayload {
  const seeds = sessionSeeds(ctx).filter(
    (seed) => ctx.activeBranchId === "all" || seed.branchIds.includes(ctx.activeBranchId),
  );
  const sessions = seeds.map((seed) => sessionVM(seed, ctx));
  const selected = sessions.find((session) => session.id === query?.id) ?? sessions[0] ?? null;
  const rows = sessions.map((session) => ({
    id: session.id,
    href: `/t/${ctx.tenant.slug}/exams/sessions?id=${session.id}`,
    cells: {
      session: { text: session.title, sub: session.courseTitle, kind: "strong" as const },
      window: {
        text: `${session.windowStart.slice(0, 16).replace("T", " ")} → ${session.windowEnd.slice(11, 16)}`,
        sub: session.timezone,
        kind: "text" as const,
      },
      pool: { text: `${session.questionCount} of ${session.poolSize}`, sub: session.poolLabel, kind: "text" as const },
      seats: { text: `${session.registered} / ${session.capacity}`, kind: "text" as const, align: "end" as const },
      state: { text: session.stateLabel, kind: "badge" as const, tone: session.tone },
      accommodations: { text: `${session.accommodations}`, kind: "text" as const, align: "end" as const },
    },
  }));
  const pools = Array.from(
    new Map(seeds.map((seed) => [seed.poolId, { value: seed.poolId, label: seed.poolLabel, size: seed.poolSize }])).values(),
  );
  const canWrite = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role));
  return {
    scope: scopeOf(ctx),
    sessions,
    table: table(
      "Examination sessions",
      [
        { key: "session", label: "Session", sortable: true, priority: "primary" },
        { key: "window", label: "Window" },
        { key: "pool", label: "Pool" },
        { key: "seats", label: "Registered", align: "end" },
        { key: "state", label: "State" },
        { key: "accommodations", label: "Accommodations", align: "end", priority: "meta" },
      ],
      rows,
      "No examination sessions in this scope",
      "A branch filter can hide every session. Clear it or ask an administrator for a grant.",
    ),
    selected,
    pools,
    eligibility: [
      {
        id: "elig_membership",
        label: "Verified membership",
        description: "The learner must hold an active membership in this tenant.",
        state: "met",
      },
      {
        id: "elig_branch",
        label: "Branch scope",
        description: selected ? `Learner branch must match ${selected.eligibilityLabel}.` : "Learner branch must match the session scope.",
        state: "met",
      },
      {
        id: "elig_prereq",
        label: "Prerequisite completion",
        description: "Completion of the linked course is required before the window opens.",
        state: "unknown",
      },
    ],
    defaults: {
      timezone: "Asia/Jakarta",
      capacity: 30,
      questionCount: Math.min(3, selected?.poolSize ?? 3),
      poolId: selected?.poolId ?? pools[0]?.value ?? "",
    },
    createDisabledReason: canWrite
      ? undefined
      : "Your role can review sessions but not schedule them. Ask an administrator for an authoring grant.",
    rules: [
      "The window must end after it starts, in an explicit IANA timezone.",
      "Two sessions for the same course and cohort cannot overlap.",
      "Capacity must be a whole number between 1 and 500.",
      "The requested question count cannot exceed the selected pool size.",
      "Eligibility is re-checked by the server when the learner opens the session.",
    ],
    policy:
      "Scheduling never enrolls a learner and never reserves a seat. The server owns the timer; this demo does not simulate proctoring.",
    notices: [
      {
        id: "notice_exam_boundary",
        tone: "info",
        title: "No proctoring capture",
        description:
          "This module stores no webcam, microphone, face-match or keystroke data. Incident signals are network and tab-visibility events only, and they are labelled non-biometric.",
      },
    ],
    notes: [
      "Accommodation details live in the incident monitor (EX-02).",
      "A canceled session is read-only and is never shown as joinable.",
    ],
  };
}

interface IncidentSeed {
  id: string;
  learnerName: string;
  sessionTitle: string;
  signal: ExamIncidentVM["signal"];
  at: string;
  durationLabel: string;
  state: ExamIncidentVM["state"];
  accommodation: string | null;
  accommodationExpiresAt: string | null;
  branchIds: string[];
  reason: string | null;
}

function incidentSeeds(ctx: ExamContextInput): IncidentSeed[] {
  if (!isNusantara(ctx)) {
    return [
      {
        id: "inc_t1",
        learnerName: "Ayu Lestari",
        sessionTitle: "Workplace safety check — final",
        signal: "connection_loss",
        at: "2026-12-03 09:41",
        durationLabel: "2 min",
        state: "open",
        accommodation: null,
        accommodationExpiresAt: null,
        branchIds: ctx.tenant.branches.map((branch) => branch.id),
        reason: null,
      },
    ];
  }
  return [
    {
      id: "inc_001",
      learnerName: "Dimas Aryo",
      sessionTitle: "Algebra final",
      signal: "connection_loss",
      at: "2026-12-03 09:42",
      durationLabel: "3 min",
      state: "open",
      accommodation: null,
      accommodationExpiresAt: null,
      branchIds: ["b_jkt"],
      reason: null,
    },
    {
      id: "inc_002",
      learnerName: "Citra Dewi",
      sessionTitle: "Algebra final",
      signal: "focus_change",
      at: "2026-12-03 09:47",
      durationLabel: "1 min",
      state: "reviewed",
      accommodation: "+10 minutes",
      accommodationExpiresAt: "2026-12-10T10:30:00+07:00",
      branchIds: ["b_jkt"],
      reason: "Approved after reviewing the connection log.",
    },
    {
      id: "inc_003",
      learnerName: "Eka Putri",
      sessionTitle: "Science practical check",
      signal: "network_flap",
      at: "2026-12-03 09:20",
      durationLabel: "1 min",
      state: "dismissed",
      accommodation: null,
      accommodationExpiresAt: null,
      branchIds: ["b_bdg"],
      reason: "Single brief flap; the attempt continued and no time was lost.",
    },
    {
      id: "inc_004",
      learnerName: "Gilang Ramadhan",
      sessionTitle: "Leadership quiz",
      signal: "connection_loss",
      at: "2026-11-20 13:31",
      durationLabel: "6 min",
      state: "reviewed",
      accommodation: "+15 minutes",
      accommodationExpiresAt: "2026-11-21T14:00:00+07:00",
      branchIds: ["b_bdg"],
      reason: "Granted for the closed window; the accommodation has since expired.",
    },
  ];
}

const SIGNAL_LABEL: Record<ExamIncidentVM["signal"], string> = {
  connection_loss: "Connection loss (network signal)",
  focus_change: "Focus change (tab visibility)",
  network_flap: "Network flap (reconnect)",
};

export function buildExamIncidents(
  ctx: ExamContextInput,
  state: { reasons: Record<string, string>; grants: Record<string, string> },
  query?: { id?: string },
): ExamIncidentsPayload {
  const seeds = incidentSeeds(ctx).filter(
    (seed) => ctx.activeBranchId === "all" || seed.branchIds.includes(ctx.activeBranchId),
  );
  const incidents: ExamIncidentVM[] = seeds.map((seed) => {
    const expired = seed.accommodationExpiresAt ? Date.parse(seed.accommodationExpiresAt) < EXAM_NOW_MS : false;
    const stateLabel = seed.state === "open" ? "Open" : seed.state === "reviewed" ? "Reviewed" : "Dismissed";
    const tone = seed.state === "open" ? "warning" : seed.state === "reviewed" ? "info" : "neutral";
    return {
      id: seed.id,
      learnerName: seed.learnerName,
      sessionTitle: seed.sessionTitle,
      signal: seed.signal,
      signalLabel: SIGNAL_LABEL[seed.signal],
      at: seed.at,
      durationLabel: seed.durationLabel,
      state: seed.state,
      stateLabel,
      tone,
      accommodation: seed.accommodation ? `${seed.accommodation}${expired ? " (expired)" : ""}` : null,
      accommodationExpired: expired,
    };
  });
  const selectedSeed = seeds.find((seed) => seed.id === query?.id) ?? seeds[0];
  const selected = incidents.find((incident) => incident.id === selectedSeed?.id) ?? null;
  const detail: ExamIncidentDetailVM | null = selectedSeed
    ? {
        id: selectedSeed.id,
        learnerName: selectedSeed.learnerName,
        sessionTitle: selectedSeed.sessionTitle,
        signalLabel: SIGNAL_LABEL[selectedSeed.signal],
        nonBiometricNote:
          "This signal is a network or tab-visibility event. No webcam, microphone, face match, keystroke or identity data was captured.",
        at: selectedSeed.at,
        durationLabel: selectedSeed.durationLabel,
        state: selectedSeed.state,
        stateLabel: selected?.stateLabel ?? "Open",
        accommodation: selectedSeed.accommodation
          ? {
              label: selectedSeed.accommodation,
              grantedAt: "2026-12-03 09:55",
              expiresAt: selectedSeed.accommodationExpiresAt ?? "",
              expired: selectedSeed.accommodationExpiresAt
                ? Date.parse(selectedSeed.accommodationExpiresAt) < EXAM_NOW_MS
                : false,
            }
          : null,
        history: [
          {
            id: `hist_${selectedSeed.id}_1`,
            actor: "System signal",
            action: `recorded ${SIGNAL_LABEL[selectedSeed.signal].toLowerCase()}`,
            target: selectedSeed.sessionTitle,
            at: selectedSeed.at,
          },
          ...(selectedSeed.reason
            ? [
                {
                  id: `hist_${selectedSeed.id}_2`,
                  actor: "Sari Wulandari",
                  action: selectedSeed.state === "dismissed" ? "dismissed the incident" : "granted an accommodation",
                  target: selectedSeed.learnerName,
                  at: "2026-12-03 09:55",
                  reason: selectedSeed.reason,
                },
              ]
            : []),
          ...(state.reasons[selectedSeed.id]
            ? [
                {
                  id: `hist_${selectedSeed.id}_session`,
                  actor: ctx.actor,
                  action: "recorded a decision in this demo session",
                  target: selectedSeed.learnerName,
                  at: "2026-12-03 09:00",
                  reason: state.reasons[selectedSeed.id],
                },
              ]
            : []),
          ...(state.grants[selectedSeed.id]
            ? [
                {
                  id: `hist_${selectedSeed.id}_grant`,
                  actor: ctx.actor,
                  action: "granted an accommodation in this demo session",
                  target: selectedSeed.learnerName,
                  at: "2026-12-03 09:00",
                  reason: state.grants[selectedSeed.id],
                },
              ]
            : []),
        ],
        decisionReason: state.reasons[selectedSeed.id] ?? selectedSeed.reason,
      }
    : null;
  const rows = incidents.map((incident) => ({
    id: incident.id,
    href: `/t/${ctx.tenant.slug}/exams/incidents?id=${incident.id}`,
    cells: {
      learner: { text: incident.learnerName, sub: incident.sessionTitle, kind: "strong" as const },
      signal: { text: incident.signalLabel, sub: incident.durationLabel, kind: "text" as const },
      at: { text: incident.at, kind: "text" as const },
      state: { text: incident.stateLabel, kind: "badge" as const, tone: incident.tone },
      accommodation: { text: incident.accommodation ?? "—", kind: "text" as const },
    },
  }));
  const canDecide = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "instructor", "evaluator"].includes(role));
  return {
    scope: scopeOf(ctx),
    incidents,
    table: table(
      "Exam incidents",
      [
        { key: "learner", label: "Learner", sortable: true, priority: "primary" },
        { key: "signal", label: "Signal" },
        { key: "at", label: "Recorded" },
        { key: "state", label: "State" },
        { key: "accommodation", label: "Accommodation" },
      ],
      rows,
      "No incidents in this scope",
      "An empty monitor is a real result, not a loading placeholder.",
    ),
    detail,
    counts: {
      open: incidents.filter((incident) => incident.state === "open").length,
      reviewed: incidents.filter((incident) => incident.state === "reviewed").length,
      dismissed: incidents.filter((incident) => incident.state === "dismissed").length,
    },
    accommodationPolicy:
      "An accommodation extends the attempt window for one learner. It needs a reason and a future expiry, and it is recorded in the incident history.",
    decisionPolicy: "Dismissing an incident needs a reason of at least 8 characters. Decisions are append-only.",
    grantDisabledReason: canDecide
      ? detail?.accommodation?.expired
        ? "This accommodation has expired. Grant a new one with a fresh reason and expiry."
        : undefined
      : "Your role can read incidents but not grant accommodations.",
    notices: [
      {
        id: "notice_incident_boundary",
        tone: "info",
        title: "Signals are not surveillance",
        description:
          "Connection loss and focus change are technical events. This demo records no biometric data and does not infer misconduct from a signal.",
      },
    ],
    notes: [
      "A dismissed incident stays in the audit history; nothing is deleted.",
      "Accommodation expiry is compared against the fixed demo clock.",
    ],
  };
}
