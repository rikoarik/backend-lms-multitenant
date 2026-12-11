import { PortError } from "@/lib/api/errors";
import type {
  CommunityAchievementsPayload,
  CommunityFeedPayload,
  CommunityGroupsPayload,
  CommunityModerationPayload,
  CorporateAssignmentsPayload,
  CorporateCompetenciesPayload,
  CorporateGroupsPayload,
  LearningScopeVM,
  PresetKey,
  RoleKey,
  SupervisorTeamPayload,
  TenantLifecycle,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

export const COMMUNITY_FIXTURE_MARKER = "SYNTHETIC_FE11_FIXTURE";

export interface CommunityContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  actor: string;
  activeBranchId: string | "all";
  lifecycle: TenantLifecycle;
  preset: PresetKey;
  branchLabel: string;
  roleLabel: string;
}

export interface CommunityState {
  reported: Record<string, string>;
  decisions: Record<string, { decision: "uphold" | "dismiss"; reason: string }>;
  overrides: Record<string, string>;
}

export function createCommunityState(): CommunityState {
  return { reported: {}, decisions: {}, overrides: {} };
}

/** Fixtures follow the workspace preset, so a corporate or community tenant is genuinely populated. */
function hasCommunityFixtures(ctx: CommunityContextInput): boolean {
  return ["corporate", "community", "creator"].includes(ctx.preset);
}

export function assertCommunityPreset(screenId: string, preset: string): void {
  const corporate = screenId.startsWith("CP-");
  if (corporate && preset !== "corporate") {
    throw new PortError("denied", "The corporate module is not part of this workspace's plan.");
  }
  if (!corporate && !["community", "creator"].includes(preset)) {
    throw new PortError("denied", "The community module is not part of this workspace's plan.");
  }
}

const COMMUNITY_ROLES: Record<string, RoleKey[]> = {
  "CP-01": ["owner", "admin", "branch_admin", "supervisor"],
  "CP-02": ["owner", "admin", "branch_admin", "supervisor"],
  "CP-03": ["owner", "admin", "branch_admin", "supervisor"],
  "CP-04": ["supervisor", "owner", "admin", "branch_admin"],
  "CM-01": ["owner", "admin", "branch_admin", "instructor", "learner", "moderator"],
  "CM-02": ["owner", "admin", "branch_admin", "instructor", "learner", "moderator"],
  "CM-03": ["owner", "admin", "branch_admin", "instructor", "learner", "moderator"],
  "CM-04": ["owner", "admin", "branch_admin", "moderator", "learner"],
};

export function assertCommunityAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = COMMUNITY_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This area requires a community, supervisor or administrator grant.");
  }
}

function scopeOf(ctx: CommunityContextInput): LearningScopeVM {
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
      teach: false,
    },
  };
}

function table(
  caption: string,
  columns: import("@/lib/api/types").TableVM["columns"],
  rows: import("@/lib/api/types").TableVM["rows"],
  emptyTitle: string,
  emptyDescription: string,
): import("@/lib/api/types").TableVM {
  return { caption, columns, rows, total: rows.length, page: 1, pageSize: 20, emptyTitle, emptyDescription };
}

/* ------------------------------------------------------------------ CP-01 */

export function buildCorporateGroups(ctx: CommunityContextInput): CorporateGroupsPayload {
  const groups = hasCommunityFixtures(ctx) ? [
    { id: "grp_ops", name: "Operations", manager: "Rani Prameswari", headcount: 42, requiredCourses: 3, completedPercent: 76, tone: "success" as const },
    { id: "grp_sales", name: "Sales", manager: "Bagus Hartono", headcount: 28, requiredCourses: 4, completedPercent: 41, tone: "warning" as const },
  ] : [];
  return {
    scope: scopeOf(ctx),
    groups,
    table: table(
      "Groups",
      [
        { key: "group", label: "Group", priority: "primary" },
        { key: "manager", label: "Manager" },
        { key: "headcount", label: "Headcount", align: "end" },
        { key: "completion", label: "Completion", align: "end" },
      ],
      groups.map((group) => ({
        id: group.id,
        cells: {
          group: { text: group.name, kind: "strong" as const },
          manager: { text: group.manager, kind: "text" as const },
          headcount: { text: `${group.headcount}`, kind: "text" as const, align: "end" as const },
          completion: { text: `${group.completedPercent}%`, kind: "text" as const, align: "end" as const },
        },
      })),
      "No groups",
      "Create a group to assign onboarding or SOP paths.",
    ),
    onboarding: hasCommunityFixtures(ctx) ? [
      { id: "onb_1", label: "Policy acknowledgement", owner: "Operations", state: "done", note: "Completed by every member." },
      { id: "onb_2", label: "Safety induction", owner: "Operations", state: "active", note: "Two members still in progress." },
      { id: "onb_3", label: "Manager approval", owner: "Sales", state: "blocked", note: "Awaiting the group manager." },
    ] : [],
    policy: "Group membership and onboarding paths are configuration. This demo does not assign training automatically.",
    notices: [],
    notes: ["A blocked step states its owner; nothing is silently skipped."],
  };
}

/* ------------------------------------------------------------------ CP-02 */

export function buildCorporateAssignments(ctx: CommunityContextInput): CorporateAssignmentsPayload {
  const assignments = hasCommunityFixtures(ctx) ? [
    { id: "asg_1", title: "Annual compliance refresh", audience: "Operations", dueAt: "2026-12-15", completed: 32, total: 42, state: "active" as const, stateLabel: "Active", tone: "info" as const },
    { id: "asg_2", title: "Sales methodology", audience: "Sales", dueAt: "2026-11-30", completed: 18, total: 28, state: "overdue" as const, stateLabel: "Overdue", tone: "danger" as const },
    { id: "asg_3", title: "Onboarding basics", audience: "All groups", dueAt: "2026-10-01", completed: 70, total: 70, state: "complete" as const, stateLabel: "Complete", tone: "success" as const },
  ] : [];
  return {
    scope: scopeOf(ctx),
    assignments,
    table: table(
      "Training assignments",
      [
        { key: "assignment", label: "Assignment", priority: "primary" },
        { key: "audience", label: "Audience" },
        { key: "due", label: "Due" },
        { key: "progress", label: "Completed", align: "end" },
        { key: "state", label: "State" },
      ],
      assignments.map((assignment) => ({
        id: assignment.id,
        cells: {
          assignment: { text: assignment.title, kind: "strong" as const },
          audience: { text: assignment.audience, kind: "text" as const },
          due: { text: assignment.dueAt, kind: "text" as const },
          progress: { text: `${assignment.completed}/${assignment.total}`, kind: "text" as const, align: "end" as const },
          state: { text: assignment.stateLabel, kind: "badge" as const, tone: assignment.tone },
        },
      })),
      "No assignments",
      "Create an assignment to require training.",
    ),
    rules: [
      "Completion is recorded per learner, never inferred from attendance.",
      "An overdue assignment keeps its original due date.",
      "Reassignment requires a recorded reason.",
    ],
    policy: "Deadlines are configuration. The demo does not send reminders.",
    notices: [],
    notes: ["No training completion is fabricated."],
  };
}

/* ------------------------------------------------------------------ CP-03 */

export function buildCorporateCompetencies(ctx: CommunityContextInput, state: CommunityState): CorporateCompetenciesPayload {
  const seed: import("@/lib/api/types").CompetencyRowVM[] = hasCommunityFixtures(ctx) ? [
    { learnerName: "Dimas Aryo", groupLabel: "Operations", required: 3, completed: 3, state: "compliant" as const, stateLabel: "Compliant", tone: "success" as const, evidence: null },
    { learnerName: "Citra Dewi", groupLabel: "Operations", required: 3, completed: 2, state: "at_risk" as const, stateLabel: "At risk", tone: "warning" as const, evidence: null },
    { learnerName: "Eka Putri", groupLabel: "Sales", required: 4, completed: 1, state: "overdue" as const, stateLabel: "Overdue", tone: "danger" as const, evidence: "Policy acknowledgement missing." },
  ] : [];
  // An override records an audit reason; it never rewrites the original completion state or counts.
  const rows: import("@/lib/api/types").CompetencyRowVM[] = seed.map((row) =>
    state.overrides[`${ctx.tenant.id}:${row.learnerName}`]
      ? { ...row, stateLabel: `${row.stateLabel} · override`, tone: "info" as const, evidence: `Override: ${state.overrides[`${ctx.tenant.id}:${row.learnerName}`]}` }
      : row,
  );
  const canOverride = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "supervisor"].includes(role));
  return {
    scope: scopeOf(ctx),
    rows,
    table: table(
      "Competency matrix",
      [
        { key: "learner", label: "Learner", priority: "primary" },
        { key: "group", label: "Group" },
        { key: "completion", label: "Completion", align: "end" },
        { key: "state", label: "State" },
        { key: "evidence", label: "Evidence" },
      ],
      rows.map((row) => ({
        id: row.learnerName,
        cells: {
          learner: { text: row.learnerName, kind: "strong" as const },
          group: { text: row.groupLabel, kind: "text" as const },
          completion: { text: `${row.completed}/${row.required}`, kind: "text" as const, align: "end" as const },
          state: { text: row.stateLabel, kind: "badge" as const, tone: row.tone },
          evidence: { text: row.evidence ?? "—", kind: "text" as const },
        },
      })),
      "No competency rows",
      "Competency rows appear once assignments are assigned.",
    ),
    counts: {
      compliant: rows.filter((row) => row.state === "compliant").length,
      atRisk: rows.filter((row) => row.state === "at_risk").length,
      overdue: rows.filter((row) => row.state === "overdue").length,
    },
    overrideDisabledReason: canOverride ? undefined : "Your role can read the matrix but not override compliance.",
    policy:
      "A compliance override needs a reason and is stored with the row in this demo session. The platform audit log is not implemented here. Compliance is never inferred from activity alone.",
    notices: [],
    notes: ["Override rows keep the original state and label it, so nothing is hidden and no count changes."],
  };
}

/* ------------------------------------------------------------------ CP-04 */

export function buildSupervisorTeam(ctx: CommunityContextInput): SupervisorTeamPayload {
  const team = hasCommunityFixtures(ctx) ? [
    { id: "tm_1", name: "Dimas Aryo", role: "Analyst", dueCount: 1, overdueCount: 0, lastActive: "2026-12-02", tone: "success" as const },
    { id: "tm_2", name: "Citra Dewi", role: "Analyst", dueCount: 2, overdueCount: 1, lastActive: "2026-11-28", tone: "warning" as const },
    { id: "tm_3", name: "Eka Putri", role: "Associate", dueCount: 3, overdueCount: 2, lastActive: "2026-11-20", tone: "danger" as const },
  ] : [];
  return {
    scope: scopeOf(ctx),
    team,
    table: table(
      "My team",
      [
        { key: "member", label: "Member", priority: "primary" },
        { key: "role", label: "Role" },
        { key: "due", label: "Due", align: "end" },
        { key: "overdue", label: "Overdue", align: "end" },
        { key: "state", label: "State" },
      ],
      team.map((member) => ({
        id: member.id,
        cells: {
          member: { text: member.name, kind: "strong" as const },
          role: { text: member.role, kind: "text" as const },
          due: { text: `${member.dueCount}`, kind: "text" as const, align: "end" as const },
          overdue: { text: `${member.overdueCount}`, kind: "text" as const, align: "end" as const },
          state: { text: member.overdueCount > 0 ? "Action needed" : "On track", kind: "badge" as const, tone: member.tone },
        },
      })),
      "No team members",
      "Supervisor scope hides every member outside your team.",
    ),
    metrics: [
      { id: "team_size", label: "Team size", value: `${team.length}`, definition: "Members who report to you in this branch." },
      { id: "overdue", label: "Overdue training", value: `${team.reduce((sum, member) => sum + member.overdueCount, 0)}`, definition: "Assignments past their due date in your team." },
    ],
    policy: "The supervisor view is scoped to your team only; no other team is merged in.",
    notices: [],
    notes: ["A supervisor never sees another team's learner records."],
  };
}

/* ------------------------------------------------------------------ CM-01 */

export function buildCommunityFeed(ctx: CommunityContextInput, state: CommunityState): CommunityFeedPayload {
  const spaceLabel = "Algebra cohort";
  const fixtures = hasCommunityFixtures(ctx) ? [
    { id: "post_1", author: "Sari Wulandari", body: "Sharing a short recap of today's algebra clinic.", at: "2026-12-03 10:12", space: "Algebra cohort", reactions: 12, reported: false },
    { id: "post_2", author: "Dimas Aryo", body: "Does anyone have notes on the balance model?", at: "2026-12-03 09:40", space: "Algebra cohort", reactions: 4, reported: false },
    { id: "post_3", author: "Bagus Hartono", body: "Reminder: the policy acknowledgement closes Friday.", at: "2026-12-02 16:05", space: "Operations", reactions: 7, reported: false },
  ] : [];
  // The header names one space, so the feed may only return that space's posts. Mixing another
  // space's content in here contradicted the "members only" label even in the demo.
  const posts = fixtures.filter((post) => post.space === spaceLabel);
  const withReports = posts.map((post) => {
    const key = `${ctx.tenant.id}:${post.id}`;
    return state.reported[key] ? { ...post, reported: true } : post;
  });
  return {
    scope: scopeOf(ctx),
    spaceLabel,
    visibility: "private",
    visibilityLabel: "Private · members only",
    posts: withReports,
    reportReasons: [
      { value: "harassment", label: "Harassment" },
      { value: "spam", label: "Spam" },
      { value: "unsafe", label: "Unsafe content" },
    ],
    postDisabledReason: ctx.roles.includes("moderator")
      ? undefined
      : "Posting is available to members of this space. This demo has no delivery backend.",
    policy:
      "A private space is not public. This demo returns only this space's posts and never another workspace's space; membership enforcement belongs to the Go API. Reporting a post needs a category and never hides it automatically.",
    notices: [],
    notes: ["Reactions are synthetic and never counted as completion."],
  };
}

/* ------------------------------------------------------------------ CM-02 */

export function buildCommunityGroups(ctx: CommunityContextInput): CommunityGroupsPayload {
  const groups = hasCommunityFixtures(ctx) ? [
    { id: "cg_1", name: "Algebra cohort", visibility: "private" as const, visibilityLabel: "Private", members: 24, events: [{ id: "ev_1", title: "Live clinic", at: "2026-12-04 19:00" }], joined: true, tone: "success" as const },
    { id: "cg_2", name: "Operations community", visibility: "invite" as const, visibilityLabel: "Invitation only", members: 42, events: [], joined: false, tone: "warning" as const },
    { id: "cg_3", name: "Open study hall", visibility: "public" as const, visibilityLabel: "Public", members: 120, events: [], joined: false, tone: "info" as const },
  ] : [];
  return {
    scope: scopeOf(ctx),
    groups,
    table: table(
      "Groups",
      [
        { key: "group", label: "Group", priority: "primary" },
        { key: "visibility", label: "Visibility" },
        { key: "members", label: "Members", align: "end" },
        { key: "joined", label: "Membership" },
      ],
      groups.map((group) => ({
        id: group.id,
        cells: {
          group: { text: group.name, kind: "strong" as const },
          visibility: { text: group.visibilityLabel, kind: "badge" as const, tone: group.tone },
          members: { text: `${group.members}`, kind: "text" as const, align: "end" as const },
          joined: { text: group.joined ? "Joined" : "Not joined", kind: "text" as const },
        },
      })),
      "No groups",
      "Public groups appear here; private groups require an invitation.",
    ),
    policy: "Group visibility is not access: a private group needs an explicit membership.",
    notices: [],
    notes: ["No group is joined automatically."],
  };
}

/* ------------------------------------------------------------------ CM-03 */

export function buildCommunityAchievements(ctx: CommunityContextInput): CommunityAchievementsPayload {
  const fixtures = hasCommunityFixtures(ctx);
  const optedIn = false;
  return {
    scope: scopeOf(ctx),
    points: fixtures ? 340 : 0,
    badges: fixtures ? [
      { id: "bd_1", label: "First course", earnedAt: "2026-09-20", tone: "success" },
      { id: "bd_2", label: "Helpful peer", earnedAt: "2026-11-02", tone: "success" },
      { id: "bd_3", label: "Streak 7", earnedAt: null, tone: "neutral" },
    ] : [],
    // Not opted in: no ranking is returned for anyone, including the viewer.
    leaderboard: optedIn && fixtures ? [
      { rank: 1, name: "Citra Dewi", points: 520, isSelf: false },
      { rank: 2, name: ctx.actor, points: 340, isSelf: true },
      { rank: 3, name: "Eka Putri", points: 280, isSelf: false },
    ] : [],
    optIn: {
      enabled: optedIn,
      note: "The leaderboard is opt-in and has no opt-in control in this demo, so no ranking is returned for anyone, including you.",
    },
    policy: "Points never affect grades or eligibility. The leaderboard is opt-in and can be withdrawn.",
    notices: [],
    notes: ["An unearned badge is shown as locked, never as awarded."],
  };
}

/* ------------------------------------------------------------------ CM-04 */

export function buildCommunityModeration(ctx: CommunityContextInput, state: CommunityState): CommunityModerationPayload {
  const seed = hasCommunityFixtures(ctx) ? [
    { id: "mod_1", postId: "post_2", author: "Dimas Aryo", excerpt: "Does anyone have notes on the balance model?", reason: "Spam", state: "open" as const, stateLabel: "Open", tone: "warning" as const, appealNote: null },
    { id: "mod_2", postId: "post_3", author: "Bagus Hartono", excerpt: "Reminder: the policy acknowledgement closes Friday.", reason: "Off-topic", state: "dismissed" as const, stateLabel: "Dismissed", tone: "neutral" as const, appealNote: null },
  ] : [];
  const reasonLabels: Record<string, string> = { harassment: "Harassment", spam: "Spam", unsafe: "Unsafe content" };
  const reportedPosts = hasCommunityFixtures(ctx)
    ? buildCommunityFeed(ctx, state).posts
        .filter((post) => state.reported[`${ctx.tenant.id}:${post.id}`])
        .filter((post) => !seed.some((item) => item.postId === post.id))
        .map((post) => ({
          id: `rep_${post.id}`,
          postId: post.id,
          author: post.author,
          excerpt: post.body.length > 64 ? `${post.body.slice(0, 64)}…` : post.body,
          reason: reasonLabels[state.reported[`${ctx.tenant.id}:${post.id}`]!] ?? "Reported",
          state: "open" as const,
          stateLabel: "Open",
          tone: "warning" as const,
          appealNote: null,
        }))
    : [];
  const items = [...seed, ...reportedPosts].map((item) => {
    const decision = state.decisions[`${ctx.tenant.id}:${item.id}`];
    if (!decision) return item;
    return {
      ...item,
      state: decision.decision === "uphold" ? ("upheld" as const) : ("dismissed" as const),
      stateLabel: decision.decision === "uphold" ? "Upheld" : "Dismissed",
      tone: decision.decision === "uphold" ? ("danger" as const) : ("neutral" as const),
      appealNote: decision.reason,
    };
  });
  const canDecide = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "moderator"].includes(role));
  return {
    scope: scopeOf(ctx),
    items,
    table: table(
      "Report queue",
      [
        { key: "post", label: "Post", priority: "primary" },
        { key: "reason", label: "Reason" },
        { key: "state", label: "State" },
      ],
      items.map((item) => ({
        id: item.id,
        cells: {
          post: { text: item.excerpt, sub: item.author, kind: "strong" as const },
          reason: { text: item.reason, kind: "text" as const },
          state: { text: item.stateLabel, kind: "badge" as const, tone: item.tone },
        },
      })),
      "No reports",
      "An empty moderation queue is a real result, not a loading placeholder.",
    ),
    counts: {
      open: items.filter((item) => item.state === "open").length,
      upheld: items.filter((item) => item.state === "upheld").length,
      dismissed: items.filter((item) => item.state === "dismissed").length,
    },
    decisionDisabledReason: canDecide ? undefined : "Your role can report content but not decide moderation cases.",
    policy: "A moderation decision needs a reason. Nothing is deleted; the post keeps its state and the reason is recorded.",
    notices: [],
    notes: ["No content moderation AI is called; every decision is human."],
  };
}