import { PortError } from "@/lib/api/errors";
import { validateAccent } from "@/lib/config/branding";
import type {
  AppPorts,
  AppRuntime,
  ScreenId,
  ScreenPayloads,
  ScreenQuery,
} from "@/lib/api/ports";
import type {
  AnnouncementInput,
  AssessmentRulesInput,
  AssignmentInput,
  BranchInput,
  BrandingInput,
  BrandingSaveResult,
  CertificateInput,
  ChecklistItemVM,
  CheckoutInput,
  ComplianceOverrideInput,
  CorrectAttendanceInput,
  ModerationDecisionInput,
  ReportPostInput,
  RequestExportInput,
  ToggleAutomationInput,
  LockHeGradesInput,
  PublishReportCardInput,
  RevokeGuardianLinkInput,
  SchoolAttendanceInput,
  ExportCommerceInput,
  RefundInput,
  SaveListingInput,
  CourseDraftInput,
  DecideSuggestionInput,
  EnrollOfferingInput,
  EnrollmentInput,
  ExamAccommodationInput,
  ExamDecisionInput,
  GradeInput,
  ImportMembersInput,
  InsertDraftInput,
  InvitationVM,
  InviteMemberInput,
  LearningMutationResult,
  MarkNotificationReadInput,
  MediaUploadInput,
  MembershipVM,
  NotificationPreferenceInput,
  OfferingInput,
  PlatformChangeInput,
  PlatformChangeResult,
  PlatformRole,
  PublishCourseVersionInput,
  PublishGradesInput,
  RoleKey,
  RunAuthoringInput,
  SaveLearnerAssignmentInput,
  Scenario,
  ScheduleExamSessionInput,
  SendTutorInput,
  SessionVM,
  StopTutorInput,
  SubmitAttemptInput,
  SupportGrantVM,
  SupportScope,
  TenantChangeInput,
  TenantMutationResult,
  TimelineEventVM,
  WorkspaceMode,
} from "@/lib/api/types";
import * as fx from "./fixtures";
import {
  assertCommunityAccess,
  assertCommunityPreset,
  buildCommunityAchievements,
  buildCommunityFeed,
  buildCommunityGroups,
  buildCommunityModeration,
  buildCorporateAssignments,
  buildCorporateCompetencies,
  buildCorporateGroups,
  buildSupervisorTeam,
  createCommunityState,
  type CommunityContextInput,
  type CommunityState,
} from "./corporate";
import {
  assertReportingAccess,
  buildAutomationRules,
  buildAutomationRuns,
  buildExportJobs,
  buildIntegrations,
  buildReportCatalog,
  buildImportMapping,
  createReportingState,
  exportRequestKey,
  REPORTING_NOW,
  type ReportingContextInput,
  type ReportingState,
} from "./reporting";
import {
  assertSchoolAccess,
  buildAcademic,
  buildAttendance,
  buildGuardianPortal,
  buildGuardians,
  buildHeAcademic,
  buildHeGrades,
  buildHeOfferings,
  buildReportCards,
  buildRoster,
  buildTuition,
  createSchoolState,
  schoolStateKey,
  type SchoolContextInput,
  type SchoolState,
} from "./school";
import {
  COMMERCE_NOW_MS,
  assertCommerceAccess,
  buildCheckout,
  buildListings,
  buildMyOrders,
  buildOps,
  buildReport,
  buildStorefront,
  createCommerceState,
  type CommerceContextInput,
  type CommerceState,
} from "./commerce";
import {
  assertLiveAccess,
  buildLiveSessions,
  buildLobby,
  buildReplay,
  buildReview as buildLiveReview,
  buildRoom,
  createLiveState,
  type LiveContextInput,
  type LiveState,
} from "./live";
import {
  assertAIAccess,
  buildAuthoring,
  buildReview,
  buildSettings,
  buildTutor,
  createAIState,
  AI_AUTHORING_LIMIT,
  AI_TUTOR_LIMIT,
  type AIContextInput,
  type AIState,
} from "./ai";
import {
  EXAM_NOW_MS,
  assertExamAccess,
  buildExamIncidents,
  buildExamSessions,
  type ExamContextInput,
} from "./exams";
import {
  assertLearnerAccess,
  buildLearnerAssignment,
  buildLearnerAttempt,
  buildLearnerCertificates,
  buildLearnerHome,
  buildLearnerNotifications,
  buildLearnerOffering,
  buildLearnerProgress,
  buildLearnerResult,
  buildLearnerSchedule,
  buildLessonPlayer,
  buildMyLearning,
  buildVerification,
  type LearnerContextInput,
} from "./learner";
import {
  assertLearningAccess,
  buildAssessments,
  buildAssignments,
  buildBuilder,
  buildCalendar,
  buildCertificates,
  buildCourseCatalog,
  buildCourseVersions,
  buildEnrollments,
  buildEvaluation,
  buildGradebook,
  buildMedia,
  buildOfferings,
  buildQuestionBank,
  buildTeachOverview,
  createLearningState,
  learningAssessmentById,
  learningAssignmentById,
  learningCertificateById,
  learningCourseById,
  learningHasBlockingValidation,
  learningOfferingById,
  learningPublishedVersion,
  learningSubmissionById,
  learningVersionById,
  validateRubric,
  validationFields,
  type LearningContextInput,
  type LearningState,
} from "./learning";
import {
  activateSupportGrant,
  buildBilling as buildPlatformBilling,
  buildModules as buildPlatformModules,
  buildOverview as buildPlatformOverview,
  buildPlans as buildPlatformPlans,
  buildSettings as buildPlatformSettings,
  buildSupport as buildPlatformSupport,
  buildTenants as buildPlatformTenants,
  buildUsage as buildPlatformUsage,
  buildWhiteLabel as buildPlatformWhiteLabel,
  PLATFORM_NOW,
  SUPPORT_SCOPE_OPTIONS,
  platformPlanById,
  platformRoleFor,
  platformTenantById,
  seedSupportGrants,
  supportCaseById,
} from "./platform";
import { platformRoleGrants } from "@/lib/platform";
import {
  buildAudit,
  buildBilling,
  buildBranches,
  buildBranding,
  buildMembers,
  buildModules,
  buildPrivacy,
  buildRoles,
  buildTenantOverview,
  buildUsage,
  buildWhiteLabel,
  type TenantContextInput,
} from "./tenant";
import { buildRecoveryState, buildSystemState } from "./system-states";

const delay = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

interface Challenge {
  userId: string;
  attempts: number;
}

interface Store {
  currentUserId: string;
  activeTenantId: string | null;
  activeBranchId: string | "all";
  mode: WorkspaceMode;
  scenario: Scenario;
  invitations: InvitationVM[];
  acceptedTenantIds: string[];
  profile: typeof fx.ACCOUNT_PROFILE;
  checklist: Record<string, ChecklistItemVM["state"]>;
  challenges: Map<string, Challenge>;
  provisioningStatus: "queued" | "running" | "succeeded";
  platformGrants: SupportGrantVM[];
  platformAudit: TimelineEventVM[];
  learning: LearningState;
  exam: { reasons: Record<string, string>; grants: Record<string, string> };
  /** Learner sessions currently inside an assessment attempt or a live room (server-derived). */
  activeAttempts: Set<string>;
  activeRooms: Set<string>;
  ai: Record<string, AIState>;
  live: LiveState;
  commerce: CommerceState;
  school: SchoolState;
  /** Community state is keyed by tenant id so one workspace never sees another's reports or decisions. */
  community: Record<string, CommunityState>;
  /** Reporting state is keyed by tenant id so one workspace never sees another's jobs or rules. */
  reporting: Record<string, ReportingState>;
}

function createStore(): Store {
  return {
    currentUserId: "u_rani",
    activeTenantId: "t_nusantara",
    activeBranchId: "all",
    mode: "manage",
    scenario: "success",
    invitations: fx.buildInvitations(),
    acceptedTenantIds: [],
    profile: structuredClone(fx.ACCOUNT_PROFILE),
    checklist: Object.fromEntries(fx.CHECKLIST_ITEMS.map((item) => [item.id, item.state])),
    challenges: new Map(),
    provisioningStatus: "running",
    platformGrants: seedSupportGrants(),
    platformAudit: [],
    learning: createLearningState(),
    exam: { reasons: {}, grants: {} },
    activeAttempts: new Set<string>(),
    activeRooms: new Set<string>(),
    ai: {},
    live: createLiveState(),
    commerce: createCommerceState(),
    school: createSchoolState(),
    community: {},
    reporting: {},
  };
}

function cloneMembershipMemberships(userId: string, acceptedTenantIds: string[]): MembershipVM[] {
  const base = fx.membershipsFor(userId);
  for (const tenantId of acceptedTenantIds) {
    if (base.some((membership) => membership.tenantId === tenantId)) continue;
    const tenant = fx.tenantById(tenantId);
    if (tenant) base.push(fx.buildMembership(tenant, ["admin"], ["manage"]));
  }
  return base;
}

function currentSession(store: Store): SessionVM {
  const seed = fx.USERS.find((user) => user.id === store.currentUserId) ?? fx.USERS[0]!;
  const memberships = cloneMembershipMemberships(seed.id, store.acceptedTenantIds);
  const selected =
    memberships.find((membership) => membership.tenantId === store.activeTenantId) ?? memberships[0] ?? null;
  const mode = selected && selected.modes.includes(store.mode) ? store.mode : selected?.modes[0] ?? "learn";
  const restrictedBranch =
    selected &&
    selected.roles.includes("branch_admin") &&
    !selected.roles.includes("owner") &&
    !selected.roles.includes("admin")
      ? selected.branches[0]?.id
      : undefined;
  const requestedBranch = restrictedBranch ?? store.activeBranchId;
  const branchValid =
    selected != null && (requestedBranch === "all" || selected.branches.some((branch) => branch.id === requestedBranch));
  return {
    user: fx.buildUser(seed),
    memberships,
    activeTenantId: selected?.tenantId ?? null,
    activeBranchId: branchValid ? requestedBranch : "all",
    mode,
  };
}

/**
 * Deterministic "empty" scenario: data collections become empty without inventing values.
 *
 * Structural keys are not collection data: `columns` is the table schema, and `formats`,
 * `reportReasons`, `steps` and `requirements` are fixed enumerations the screen needs to stay
 * operable. Emptying them produced invalid markup (`colSpan={0}`) and dead forms, so they are
 * preserved while their row/record counterparts still go empty.
 */
const STRUCTURAL_KEYS = new Set([
  "columns",
  "formats",
  "reportReasons",
  "steps",
  "requirements",
  "providers",
]);

function emptyify<T>(value: T, key?: string): T {
  if (Array.isArray(value)) return (key && STRUCTURAL_KEYS.has(key) ? value : []) as T;
  if (value && typeof value === "object") {
    const output: Record<string, unknown> = {};
    for (const [childKey, child] of Object.entries(value as Record<string, unknown>)) {
      output[childKey] = emptyify(child, childKey);
    }
    return output as T;
  }
  return value;
}

function scenarioError(scenario: Scenario): PortError | null {
  switch (scenario) {
    case "denied":
      return new PortError("denied", "This role or branch scope does not include the requested data.");
    case "quota":
      return new PortError("quota", "Plan or add-on quota reached; no data was created.");
    case "suspended":
      return new PortError("suspended", "Workspace is suspended; this area is unavailable.");
    case "offline":
      return new PortError("offline", "The browser reports no connection.");
    case "timeout":
      return new PortError("timeout", "The synthetic request timed out. Retry is safe.");
    case "error":
      return new PortError("error", "The synthetic request failed before confirmation.", {
        requestId: "req_demo_8f31",
      });
    default:
      return null;
  }
}

function buildChecklist(store: Store) {
  const items: ChecklistItemVM[] = fx.CHECKLIST_ITEMS.map((item) => ({
    ...item,
    state: store.checklist[item.id] ?? item.state,
  }));
  const sections = [
    { id: "organization", title: "Organization", items: items.slice(0, 3) },
    { id: "people", title: "People", items: items.slice(3, 5) },
    { id: "learning", title: "Learning", items: items.slice(5, 8) },
    { id: "billing", title: "Billing", items: items.slice(8) },
  ];
  return {
    completion: { done: items.filter((item) => item.state === "done").length, total: items.length },
    sections,
    nextAction: { label: "Publish your first offering", href: "/t/nusantara/learning/offerings" },
    blockers: ["Publish your first offering before opening pilot learner enrollment."],
  };
}

function activeTenantName(store: Store): string | undefined {
  const session = currentSession(store);
  return session.memberships.find((membership) => membership.tenantId === session.activeTenantId)?.tenantName;
}

function learnerSessionKey(store: Store): string {
  const session = currentSession(store);
  return `${session.activeTenantId ?? "none"}:${session.user.id}`;
}

/** Roles for the active workspace membership; empty when there is no membership. */
function activeRoles(store: Store): RoleKey[] {
  const session = currentSession(store);
  return session.memberships.find((membership) => membership.tenantId === session.activeTenantId)?.roles ?? [];
}

/**
 * Presentation gate for tenant settings screens. This mirrors intent for the demo only;
 * authoritative authorization remains a server responsibility.
 */
const TENANT_SCREEN_ROLES: Record<string, RoleKey[]> = {
  "TN-01": ["owner", "admin", "branch_admin"],
  "TN-02": ["owner", "admin", "branch_admin"],
  "TN-03": ["owner", "admin", "branch_admin"],
  "TN-04": ["owner", "admin"],
  "TN-05": ["owner", "admin"],
  "TN-06": ["owner", "admin"],
  "TN-07": ["owner", "admin", "finance"],
  "TN-08": ["owner", "admin"],
  "TN-09": ["owner", "admin"],
  "TN-10": ["owner", "admin"],
  "TN-11": ["owner"],
};

function tenantContext(store: Store): TenantContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  return {
    tenant,
    roles: membership.roles,
    mode: store.mode,
    activeBranchId: session.activeBranchId,
  };
}

function signInRedirect(session: SessionVM): string {
  if (session.user.platformAccess) return "/platform/overview";
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  if (!membership) return "/account/workspaces";
  return membership.modes.includes("manage")
    ? `/t/${membership.slug}/overview`
    : `/t/${membership.slug}/learn`;
}

/**
 * Presentation gate for the platform console. A typed `denied` failure is returned when the
 * session has no platform grant; authoritative authorization remains a server responsibility.
 */
function platformRole(store: Store): PlatformRole {
  const session = currentSession(store);
  if (!session.user.platformAccess) {
    throw new PortError("denied", "This account has no platform administration grant.");
  }
  const role = platformRoleFor(session.user.id);
  if (!role) {
    throw new PortError("denied", "This account has platform access but no recognised platform role.");
  }
  return role;
}

function learningContext(store: Store): LearningContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  return {
    tenant,
    roles: membership.roles,
    activeBranchId: session.activeBranchId,
    actor: session.user.name,
  };
}

function learnerContext(store: Store): LearnerContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  return {
    tenant,
    actor: session.user.name,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
    branchLabel: branch,
    locale: session.user.locale,
    timeZone: session.user.timeZone,
  };
}

function examContext(store: Store): ExamContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  return {
    tenant,
    roles: membership.roles,
    actor: session.user.name,
    activeBranchId: session.activeBranchId,
    lifecycle: tenant.lifecycle,
    preset: tenant.preset,
    branchLabel: branch,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
  };
}

function aiStateFor(store: Store): AIState {
  const session = currentSession(store);
  const tenantId = session.activeTenantId ?? "unscoped";
  if (!store.ai[tenantId]) store.ai[tenantId] = createAIState();
  return store.ai[tenantId];
}

function aiContext(store: Store): AIContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  const key = learnerSessionKey(store);
  return {
    tenant,
    roles: membership.roles,
    actor: session.user.name,
    activeBranchId: session.activeBranchId,
    lifecycle: tenant.lifecycle,
    preset: tenant.preset,
    branchLabel: branch,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
    examInProgress: store.activeAttempts.has(key),
    liveInProgress: store.activeRooms.has(key),
  };
}

function liveContext(store: Store): LiveContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  return {
    tenant,
    roles: membership.roles,
    actor: session.user.name,
    activeBranchId: session.activeBranchId,
    lifecycle: tenant.lifecycle,
    preset: tenant.preset,
    branchLabel: branch,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
  };
}

function commerceContext(store: Store): CommerceContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  return {
    tenant,
    roles: membership.roles,
    actor: session.user.name,
    activeBranchId: session.activeBranchId,
    lifecycle: tenant.lifecycle,
    preset: tenant.preset,
    branchLabel: branch,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
  };
}

function schoolContext(store: Store): SchoolContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  return {
    tenant,
    roles: membership.roles,
    actor: session.user.name,
    activeBranchId: session.activeBranchId,
    lifecycle: tenant.lifecycle,
    preset: tenant.preset,
    branchLabel: branch,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
  };
}

function communityContext(store: Store): CommunityContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  return {
    tenant,
    roles: membership.roles,
    actor: session.user.name,
    activeBranchId: session.activeBranchId,
    lifecycle: tenant.lifecycle,
    preset: tenant.preset,
    branchLabel: branch,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
  };
}

function reportingState(store: Store): ReportingState {
  const session = currentSession(store);
  const tenantId = session.activeTenantId ?? session.memberships[0]?.tenantId ?? "no-tenant";
  const branchId = session.activeBranchId ?? "all";
  const key = `${tenantId}:${branchId}`;
  store.reporting[key] ??= createReportingState();
  return store.reporting[key]!;
}

function reportingContext(store: Store): ReportingContextInput {
  const session = currentSession(store);
  const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
  const tenant = membership ? fx.TENANTS.find((item) => item.id === membership.tenantId) : undefined;
  if (!membership || !tenant) {
    throw new PortError("denied", "No verified membership for this workspace.");
  }
  const branch =
    session.activeBranchId === "all"
      ? "All permitted branches"
      : tenant.branches.find((item) => item.id === session.activeBranchId)?.name ?? "All permitted branches";
  return {
    tenant,
    roles: membership.roles,
    actor: session.user.name,
    activeBranchId: session.activeBranchId,
    lifecycle: tenant.lifecycle,
    preset: tenant.preset,
    branchLabel: branch,
    roleLabel: membership.roles.map((role) => role.replaceAll("_", " ")).join(", "),
  };
}

function communityState(store: Store): CommunityState {
  const session = currentSession(store);
  const tenantId = session.activeTenantId ?? session.memberships[0]?.tenantId ?? "no-tenant";
  store.community[tenantId] ??= createCommunityState();
  return store.community[tenantId]!;
}

const COMMUNITY_SCREENS = new Set<ScreenId>(["CP-01", "CP-02", "CP-03", "CP-04", "CM-01", "CM-02", "CM-03", "CM-04"]);

const REPORTING_SCREENS = new Set<ScreenId>(["RP-01", "RP-02", "IN-01", "IN-02", "AT-01", "AT-02"]);

const SCHOOL_SCREENS = new Set<ScreenId>(["SC-01", "SC-02", "SC-03", "SC-04", "SC-05", "SC-06", "SC-07", "HE-01", "HE-02", "HE-03"]);

const COMMERCE_SCREENS = new Set<ScreenId>(["CO-01", "CO-02", "CO-03", "CO-04", "CO-05", "CO-06"]);

const LIVE_SCREENS = new Set<ScreenId>(["LV-01", "LV-02", "LV-03", "LV-04", "LV-05"]);

const AI_SCREENS = new Set<ScreenId>(["AI-01", "AI-02", "AI-03", "AI-04"]);

const EXAM_SCREENS = new Set<ScreenId>(["EX-01", "EX-02"]);

const LEARNER_SCREENS = new Set<ScreenId>([
  "LE-01",
  "LE-02",
  "LE-03",
  "LE-04",
  "LE-05",
  "LE-06",
  "LE-07",
  "LE-08",
  "LE-09",
  "LE-10",
  "LE-11",
  "LE-12",
]);

const LEARNING_SCREENS = new Set<ScreenId>([
  "LR-01",
  "LR-02",
  "LR-03",
  "LR-04",
  "LR-05",
  "LR-06",
  "LR-07",
  "LR-08",
  "LR-09",
  "LR-10",
  "LR-11",
  "LR-12",
  "LR-13",
  "LR-14",
]);

const PLATFORM_SCREENS = new Set<ScreenId>([
  "PL-01",
  "PL-02",
  "PL-03",
  "PL-04",
  "PL-05",
  "PL-06",
  "PL-07",
  "PL-08",
  "PL-09",
]);

function addHours(iso: string, hours: number): string {
  const date = new Date(iso);
  return new Date(date.getTime() + hours * 60 * 60 * 1000).toISOString();
}

const PLATFORM_READ_ONLY =
  "Support scope is read-only outside the case queue. This action requires a platform administrator.";

export function createDemoRuntime(): AppRuntime {
  const store = createStore();

  const session = {
    get: async () => {
      await delay(12);
      return currentSession(store);
    },
    switchTenant: async (tenantId: string) => {
      await delay(140);
      const memberships = cloneMembershipMemberships(store.currentUserId, store.acceptedTenantIds);
      if (!memberships.some((membership) => membership.tenantId === tenantId)) {
        throw new PortError("denied", "No verified membership for this workspace.");
      }
      store.activeTenantId = tenantId;
      store.activeBranchId = "all";
      store.mode = memberships.find((membership) => membership.tenantId === tenantId)?.modes[0] ?? "learn";
      return currentSession(store);
    },
    switchBranch: async (branchId: string | "all") => {
      await delay(80);
      const selected = cloneMembershipMemberships(store.currentUserId, store.acceptedTenantIds).find(
        (membership) => membership.tenantId === store.activeTenantId,
      );
      if (branchId !== "all" && !selected?.branches.some((branch) => branch.id === branchId)) {
        throw new PortError("denied", "This branch is outside your scope.");
      }
      store.activeBranchId = branchId;
      return currentSession(store);
    },
    switchMode: async (mode: WorkspaceMode) => {
      await delay(80);
      const selected = cloneMembershipMemberships(store.currentUserId, store.acceptedTenantIds).find(
        (membership) => membership.tenantId === store.activeTenantId,
      );
      if (!selected?.modes.includes(mode)) throw new PortError("denied", "This mode is not granted.");
      store.mode = mode;
      return currentSession(store);
    },
    refresh: async () => {
      await delay(60);
      return currentSession(store);
    },
  };

  const data = {
    get: async <K extends ScreenId>(screen: K, query?: ScreenQuery): Promise<ScreenPayloads[K]> => {
      await delay(18);
      if (store.scenario === "loading") return new Promise<ScreenPayloads[K]>(() => {});
      if (store.scenario === "timeout") {
        await delay(420);
        throw scenarioError("timeout");
      }
      const failure = scenarioError(store.scenario);
      if (failure) throw failure;

      const tenantName = activeTenantName(store);
      const stateSession = currentSession(store);
      const stateSlug = stateSession.memberships.find((membership) => membership.tenantId === stateSession.activeTenantId)?.slug;
      const stateAccount = stateSession.user.email;
      const requiredRoles = TENANT_SCREEN_ROLES[screen];
      if (requiredRoles) {
        const roles = activeRoles(store);
        if (!roles.some((role) => requiredRoles.includes(role))) {
          throw new PortError("denied", "This role or branch scope does not include the requested tenant area.");
        }
      }
      const payload = (() => {
        if (REPORTING_SCREENS.has(screen)) {
          assertReportingAccess(screen, activeRoles(store));
          const ctx = reportingContext(store);
          switch (screen) {
            case "RP-01":
              return buildReportCatalog(ctx, { id: query?.id, period: query?.filter });
            case "RP-02":
              return buildExportJobs(ctx, reportingState(store));
            case "IN-01":
              return buildIntegrations(ctx);
            case "IN-02":
              return buildImportMapping(ctx);
            case "AT-01":
              return buildAutomationRules(ctx, reportingState(store));
            default:
              return buildAutomationRuns(ctx);
          }
        }
        if (COMMUNITY_SCREENS.has(screen)) {
          assertCommunityAccess(screen, activeRoles(store));
          const ctx = communityContext(store);
          assertCommunityPreset(screen, ctx.preset);
          switch (screen) {
            case "CP-01":
              return buildCorporateGroups(ctx);
            case "CP-02":
              return buildCorporateAssignments(ctx);
            case "CP-03":
              return buildCorporateCompetencies(ctx, communityState(store));
            case "CP-04":
              return buildSupervisorTeam(ctx);
            case "CM-01":
              return buildCommunityFeed(ctx, communityState(store));
            case "CM-02":
              return buildCommunityGroups(ctx);
            case "CM-03":
              return buildCommunityAchievements(ctx);
            default:
              return buildCommunityModeration(ctx, communityState(store));
          }
        }
        if (SCHOOL_SCREENS.has(screen)) {
          assertSchoolAccess(screen, activeRoles(store));
          const ctx = schoolContext(store);
          switch (screen) {
            case "SC-01":
              return buildAcademic(ctx);
            case "SC-02":
              return buildRoster(ctx);
            case "SC-03":
              return buildAttendance(ctx, store.school);
            case "SC-04":
              return buildReportCards(ctx, store.school);
            case "SC-05":
              return buildGuardians(ctx, store.school);
            case "SC-06":
              return buildTuition(ctx);
            case "SC-07":
              return buildGuardianPortal(ctx, store.school);
            case "HE-01":
              return buildHeAcademic(ctx);
            case "HE-02":
              return buildHeOfferings(ctx);
            default:
              return buildHeGrades(ctx, store.school);
          }
        }
        if (COMMERCE_SCREENS.has(screen)) {
          assertCommerceAccess(screen, activeRoles(store));
          const ctx = commerceContext(store);
          switch (screen) {
            case "CO-01":
              return buildStorefront(ctx, { id: query?.id });
            case "CO-02":
              return buildCheckout(ctx, store.commerce, { id: query?.id });
            case "CO-03":
              return buildMyOrders(ctx, store.commerce);
            case "CO-04":
              return buildListings(ctx, store.commerce);
            case "CO-05":
              return buildOps(ctx, store.commerce);
            default:
              return buildReport(ctx, store.commerce);
          }
        }
        if (LIVE_SCREENS.has(screen)) {
          const roles = activeRoles(store);
          assertLiveAccess(screen, roles);
          const ctx = liveContext(store);
          const id = query?.id ?? "lv_algebra_01";
          // Demo-only presence signal: opening the room is the "joined live" state, the same way
          // opening LE-06 is the "attempt in progress" state. It lets FE07 derive the live
          // restriction; the authoritative gate still belongs to the server.
          if (roles.includes("learner")) {
            if (screen === "LV-03") store.activeRooms.add(learnerSessionKey(store));
            else store.activeRooms.delete(learnerSessionKey(store));
          }
          switch (screen) {
            case "LV-01":
              return buildLiveSessions(ctx, { id: query?.id });
            case "LV-02":
              return buildLobby(ctx, id);
            case "LV-03":
              return buildRoom(ctx, id);
            case "LV-04":
              return buildLiveReview(ctx, store.live, id);
            default:
              return buildReplay(ctx, id);
          }
        }
        if (AI_SCREENS.has(screen)) {
          assertAIAccess(screen, activeRoles(store));
          const ctx = aiContext(store);
          const ai = aiStateFor(store);
          if (screen === "AI-01") return buildTutor(ctx, ai, { id: query?.id });
          switch (screen) {
            case "AI-02":
              return buildAuthoring(ctx, ai);
            case "AI-03":
              return buildReview(ctx, ai);
            default:
              return buildSettings(ctx, ai);
          }
        }
        if (EXAM_SCREENS.has(screen)) {
          assertExamAccess(screen, activeRoles(store));
          const ctx = examContext(store);
          if (screen === "EX-01") return buildExamSessions(ctx, { id: query?.id });
          return buildExamIncidents(ctx, store.exam, { id: query?.id });
        }
        if (LEARNER_SCREENS.has(screen)) {
          if (screen === "LE-12") {
            return buildVerification(query?.id ?? "");
          }
          assertLearnerAccess(screen, activeRoles(store));
          const ctx = learnerContext(store);
          switch (screen) {
            case "LE-01":
              return buildLearnerHome(ctx);
            case "LE-02":
              return buildMyLearning(ctx);
            case "LE-03":
              return buildLearnerOffering(ctx, query?.id ?? "offering_first");
            case "LE-04":
              return buildLessonPlayer(ctx, query?.id ?? "offering_first", query?.secondId ?? "les_alg_1");
            case "LE-05":
              return buildLearnerSchedule(ctx);
            case "LE-06":
              // Opening the attempt is the demo's "attempt in progress" signal; submitting clears it.
              store.activeAttempts.add(learnerSessionKey(store));
              return buildLearnerAttempt(ctx, query?.id ?? "as_algebra_check");
            case "LE-07":
              return buildLearnerResult(ctx, query?.id ?? "as_algebra_check");
            case "LE-08":
              return buildLearnerAssignment(ctx, query?.id ?? "asg_reflection_2");
            case "LE-09":
              return buildLearnerProgress(ctx);
            case "LE-10":
              return buildLearnerCertificates(ctx);
            case "LE-11":
              return buildLearnerNotifications(ctx);
            default:
              throw new PortError("not_found", "Unknown learner screen.");
          }
        }
        if (LEARNING_SCREENS.has(screen)) {
          const roles = activeRoles(store);
          assertLearningAccess(screen, roles);
          const ctx = learningContext(store);
          const state = store.learning;
          const id = query?.id;
          switch (screen) {
            case "LR-01":
              return buildCourseCatalog(ctx, state, { id });
            case "LR-02":
              return buildBuilder(ctx, state, { id, lesson: query?.secondId });
            case "LR-03":
              return buildCourseVersions(ctx, state, { id });
            case "LR-04":
              return buildOfferings(ctx, state, { id });
            case "LR-05":
              return buildEnrollments(ctx, state, { id });
            case "LR-06":
              return buildQuestionBank(ctx, state, { id });
            case "LR-07":
              return buildAssessments(ctx, state, { id });
            case "LR-08":
              return buildAssignments(ctx, state, { id });
            case "LR-09":
              return buildEvaluation(ctx, state, { id });
            case "LR-10":
              return buildGradebook(ctx, state, { id });
            case "LR-11":
              return buildCalendar(ctx, state, { id });
            case "LR-12":
              return buildMedia(ctx, state, { id });
            case "LR-13":
              return buildCertificates(ctx, state, { id });
            case "LR-14":
              return buildTeachOverview(ctx, state, { id });
            default:
              throw new PortError("not_found", "Unknown learning screen.");
          }
        }
        if (PLATFORM_SCREENS.has(screen)) {
          const role = platformRole(store);
          const grants = store.platformGrants;
          const context = { role, grants, now: PLATFORM_NOW, audit: store.platformAudit };
          switch (screen) {
            case "PL-01":
              return buildPlatformOverview(context);
            case "PL-02":
              return buildPlatformTenants(context, query?.id);
            case "PL-03":
              return buildPlatformPlans(context);
            case "PL-04":
              return buildPlatformModules(context);
            case "PL-05":
              return buildPlatformBilling(context);
            case "PL-06":
              return buildPlatformUsage(context);
            case "PL-07":
              return buildPlatformSupport(context, query?.id);
            case "PL-08":
              return buildPlatformWhiteLabel(context);
            case "PL-09":
              return buildPlatformSettings(context);
            default:
              throw new PortError("not_found", "Unknown platform screen.");
          }
        }
        switch (screen) {
          case "SY-01":
            return buildSystemState((query?.reason as never) ?? "no_access", tenantName, {
              slug: stateSlug,
              account: stateAccount,
            });
          case "SY-02":
            return buildRecoveryState((query?.reason as never) ?? "offline", tenantName, {
              slug: stateSlug,
              account: stateAccount,
            });
          case "AU-01":
            return { ...fx.AUTH_PAYLOAD };
          case "AU-02": {
            const seed = fx.USERS.find((user) => user.id === store.currentUserId) ?? fx.USERS[0]!;
            return { ...structuredClone(store.profile), user: fx.buildUser(seed) };
          }
          case "AU-03":
            return {
              ...fx.buildWorkspaces(store.currentUserId),
              memberships: cloneMembershipMemberships(store.currentUserId, store.acceptedTenantIds),
              invitations: structuredClone(store.invitations),
            };
          case "ON-01":
            return fx.MARKETING;
          case "ON-02":
            return fx.ONBOARDING_SETUP;
          case "ON-03":
            return {
              ...fx.ASSISTED_PAYLOAD,
              provisioning: {
                ...fx.ASSISTED_PAYLOAD.provisioning,
                status: store.provisioningStatus,
              },
            };
          case "ON-04":
            return buildChecklist(store);
          case "TN-01":
            return buildTenantOverview(tenantContext(store));
          case "TN-02":
            return buildBranches(tenantContext(store));
          case "TN-03":
            return buildMembers(tenantContext(store));
          case "TN-04":
            return buildRoles(tenantContext(store));
          case "TN-05":
            return buildBranding(tenantContext(store));
          case "TN-06":
            return buildModules(tenantContext(store));
          case "TN-07":
            return buildBilling(tenantContext(store));
          case "TN-08":
            return buildUsage(tenantContext(store));
          case "TN-09":
            return buildPrivacy(tenantContext(store));
          case "TN-10":
            return buildAudit(tenantContext(store));
          case "TN-11":
            return buildWhiteLabel(tenantContext(store));
          default:
            throw new PortError("not_found", "This screen has not been implemented in the demo adapter yet.");
        }
      })();

      return (store.scenario === "empty" ? emptyify(payload) : payload) as ScreenPayloads[K];
    },
  };

  async function act<T>(fn: () => T): Promise<T> {
    await delay(280);
    if (store.scenario === "pending") {
      await delay(800);
      throw new PortError("timeout", "The simulated pending state timed out; nothing was submitted. Retry or exit.");
    }
    const failure = scenarioError(store.scenario);
    if (failure) throw failure;
    return fn();
  }

  const actions = {
    startSignIn: async (input: { email: string; password: string; tenantSlug?: string }) =>
      act(() => {
        const seed = fx.USERS.find((user) => user.email.toLowerCase() === input.email.trim().toLowerCase());
        if (!seed || input.password !== "demo1234") {
          return { status: "invalid" as const, message: "Email or password is not recognized. Demo password is demo1234." };
        }
        const challengeId = `chal_${seed.id}`;
        store.challenges.set(challengeId, { userId: seed.id, attempts: 3 });
        return {
          status: "mfa_required" as const,
          challengeId,
          hint: "Demo verification code 246810. This is simulated; no identity provider is connected.",
        };
      }),

    verifyMfa: async (input: { challengeId: string; code: string }) =>
      act(() => {
        const challenge = store.challenges.get(input.challengeId);
        if (!challenge) {
          return { status: "expired" as const, message: "The verification challenge expired. Sign in again." };
        }
        if (input.code.trim() !== "246810") {
          challenge.attempts -= 1;
          if (challenge.attempts <= 0) {
            store.challenges.delete(input.challengeId);
            return { status: "expired" as const, message: "Too many attempts. Start again." };
          }
          return {
            status: "invalid" as const,
            message: "That code is not correct.",
            attemptsLeft: challenge.attempts,
          };
        }
        store.challenges.delete(input.challengeId);
        store.currentUserId = challenge.userId;
        const memberships = cloneMembershipMemberships(store.currentUserId, store.acceptedTenantIds);
        store.activeTenantId = memberships[0]?.tenantId ?? null;
        store.mode = memberships[0]?.modes[0] ?? "learn";
        store.activeBranchId = "all";
        return { status: "ok" as const, redirectTo: signInRedirect(currentSession(store)) };
      }),

    registerAccount: async () => { throw new PortError("unavailable", "Registration is not available in demo mode."); },
    requestEmailVerification: async () => { throw new PortError("unavailable", "Email verification is not available in demo mode."); },
    confirmEmailVerification: async () => { throw new PortError("unavailable", "Email verification is not available in demo mode."); },
    requestPasswordReset: async (input: { email: string }) =>
      act(() => ({
        status: "sent_generic" as const,
        message: `If an account exists for ${input.email.trim()}, a reset link will be sent. This demo does not send email.`,
      })),

    completePasswordReset: async (input: { token: string; password: string; confirm: string }) =>
      act(() => {
        if (input.password.length < 10) {
          return { status: "weak_password" as const, message: "Use at least 10 characters. This demo does not store the password." };
        }
        if (input.password !== input.confirm) {
          return { status: "weak_password" as const, message: "Passwords do not match." };
        }
        if (input.token !== "demo-reset") {
          return { status: "invalid_token" as const, message: "This reset link is invalid or has expired." };
        }
        return { status: "done" as const, message: "Password changed in the demo. No credential was stored." };
      }),

    updatePreferences: async (input: {
      locale: "id" | "en";
      timeZone: string;
      emailNotifications: boolean;
      productUpdates: boolean;
    }) =>
      act(() => {
        store.profile = { ...store.profile, preferences: { ...input } };
        return { status: "saved" as const, message: "Preferences saved for this demo session." };
      }),

    revokeSession: async (input: { sessionId: string }) =>
      act(() => {
        const target = store.profile.sessions.find((item) => item.id === input.sessionId);
        if (!target) return { status: "error" as const, message: "Session not found." };
        if (target.current) return { status: "error" as const, message: "Sign out instead of revoking the current session." };
        store.profile = {
          ...store.profile,
          sessions: store.profile.sessions.filter((item) => item.id !== input.sessionId),
        };
        return { status: "revoked" as const, message: `${target.device} signed out.` };
      }),

    requestAccountExport: async () =>
      act(() => {
        store.profile = {
          ...store.profile,
          exportRequest: {
            id: "exp_demo",
            status: "queued",
            requestedAt: "2026-12-03T09:00:00+07:00",
          },
        };
        return { status: "queued" as const, message: "Export queued. In production this is delivered by the backend." };
      }),

    verifyPrivacyRequest: async () => ({
      status: "blocked" as const,
      message: "Privacy verification runs on the server in the live workspace; it is unavailable in this demo.",
    }),

    executePrivacyRequest: async () => ({
      status: "blocked" as const,
      message: "Export execution runs on the server in the live workspace; it is unavailable in this demo.",
    }),

    createLegalHold: async () => ({
      status: "blocked" as const,
      message: "Legal holds run on the server in the live workspace; they are unavailable in this demo.",
    }),

    revokeLegalHold: async () => ({
      status: "blocked" as const,
      message: "Legal hold revocation runs on the server in the live workspace; it is unavailable in this demo.",
    }),

    createSupportTicket: async () => ({
      status: "blocked" as const,
      message: "Support tickets run on the server in the live workspace; they are unavailable in this demo.",
    }),

    replySupportTicket: async () => ({
      status: "blocked" as const,
      message: "Support ticket replies run on the server in the live workspace; they are unavailable in this demo.",
    }),

    closeSupportTicket: async () => ({
      status: "blocked" as const,
      message: "Closing a support ticket runs on the server in the live workspace; it is unavailable in this demo.",
    }),

    submitWhiteLabel: async () => ({
      status: "blocked" as const,
      message: "White-label requests run on the server in the live workspace; they are unavailable in this demo.",
    }),

    requestAccountDeletion: async (input: { confirmation: string }) =>
      act(() => {
        if (input.confirmation !== "DELETE") {
          return { status: "error" as const, message: 'Type DELETE exactly to confirm.' };
        }
        store.profile = {
          ...store.profile,
          deletionRequest: { status: "pending_verification", requestedAt: "2026-12-03T09:00:00+07:00" },
        };
        return { status: "scheduled" as const, message: "Deletion request recorded. No data was deleted in this demo." };
      }),

    acceptInvitation: async (invitationId: string) =>
      act(() => {
        const invitation = store.invitations.find((item) => item.id === invitationId);
        if (!invitation) return { status: "expired" as const, message: "Invitation not found." };
        if (invitation.status === "expired") return { status: "expired" as const, message: "This invitation expired. Ask for a new one." };
        if (invitation.status === "accepted") {
          return { status: "accepted" as const, tenantSlug: invitation.slug, message: "This invitation was already accepted." };
        }
        store.invitations = store.invitations.map((item) =>
          item.id === invitationId ? { ...item, status: "accepted" as const } : item,
        );
        const tenant = fx.TENANTS.find((item) => item.slug === invitation.slug);
        if (tenant && !store.acceptedTenantIds.includes(tenant.id)) store.acceptedTenantIds.push(tenant.id);
        return {
          status: "accepted" as const,
          tenantSlug: invitation.slug,
          message: `Joined ${invitation.tenantName} as administrator.`,
        };
      }),

    declineInvitation: async (invitationId: string) =>
      act(() => {
        store.invitations = store.invitations.filter((item) => item.id !== invitationId);
        return { status: "declined" as const, message: "Invitation declined." };
      }),

    checkSlug: async (slug: string) =>
      act(() => {
        const normalized = slug.trim().toLowerCase();
        if (!/^[a-z0-9][a-z0-9-]{1,28}[a-z0-9]$/.test(normalized)) {
          return {
            status: "invalid" as const,
            slug: normalized,
            message: "Use 3–30 lowercase letters, numbers or hyphens; start and end with a letter or number.",
          };
        }
        const reserved = ["admin", "api", "app", "platform", "support", "verify"];
        if (reserved.includes(normalized)) {
          return { status: "reserved" as const, slug: normalized, message: "This slug is reserved for the platform." };
        }
        if (fx.TENANTS.some((tenant) => tenant.slug === normalized)) {
          return {
            status: "taken" as const,
            slug: normalized,
            message: "This slug is already used.",
            suggestions: [`${normalized}-2`, `${normalized}-academy`],
          };
        }
        return { status: "available" as const, slug: normalized, message: "This slug is available in the demo." };
      }),

    provisionTenant: async (input: {
      organizationName: string;
      slug: string;
      preset: string;
      ownerEmail: string;
      branchName: string;
    }) =>
      act(() => {
        const fields: string[] = [];
        const reserved = ["admin", "api", "app", "platform", "support", "verify"];
        const normalizedSlug = input.slug.trim().toLowerCase();
        if (input.organizationName.trim().length < 3) fields.push("organizationName");
        if (!/^[a-z0-9][a-z0-9-]{1,28}[a-z0-9]$/.test(normalizedSlug) || reserved.includes(normalizedSlug) || fx.TENANTS.some((tenant) => tenant.slug === normalizedSlug)) {
          fields.push("slug");
        }
        if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(input.ownerEmail)) fields.push("ownerEmail");
        if (input.branchName.trim().length < 2) fields.push("branchName");
        if (fields.length > 0) {
          return { status: "validation_error" as const, message: "Review the highlighted fields.", fields };
        }
        store.provisioningStatus = "running";
        return {
          status: "queued" as const,
          caseId: "prov_demo_01",
          message: "Provisioning is simulated. No tenant, email or billing record was created.",
        };
      }),

    toggleChecklistItem: async (itemId: string) =>
      act(() => {
        const item = fx.CHECKLIST_ITEMS.find((entry) => entry.id === itemId);
        if (!item) return { status: "blocked" as const, message: "Unknown checklist item." };
        if (store.checklist[itemId] === "blocked") {
          return { status: "blocked" as const, message: "Resolve the blocker before completing this item." };
        }
        store.checklist[itemId] = "done";
        return { status: "updated" as const, message: "Checklist updated in this demo." };
      }),

    saveBranch: async (input: BranchInput) =>
      act<TenantMutationResult>(() => {
        const fields: string[] = [];
        if (input.name.trim().length < 2) fields.push("name");
        if (!/^[A-Z0-9]{2,6}$/.test(input.code.trim())) fields.push("code");
        if (!Number.isFinite(input.capacity) || input.capacity <= 0) fields.push("capacity");
        if (fields.length > 0) {
          return { status: "validation_error", message: "Review the highlighted branch fields.", fields };
        }
        return {
          status: "queued",
          message: input.id
            ? "Branch changes validated in the demo. The Go API must confirm scope before anything is saved."
            : "New branch validated in the demo. Provisioning is not connected, so no branch was created.",
        };
      }),

    inviteMember: async (input: InviteMemberInput) =>
      act<TenantMutationResult>(() => {
        const fields: string[] = [];
        if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(input.email.trim())) fields.push("email");
        if (!input.role) fields.push("role");
        const roles = activeRoles(store);
        const owner = roles.includes("owner");
        const admin = roles.includes("admin");
        const branchAdmin = roles.includes("branch_admin") && !owner && !admin;
        const allowed = owner
          ? ["administrator", "branch_admin", "instructor", "learner"]
          : admin
            ? ["branch_admin", "instructor", "learner"]
            : branchAdmin
              ? ["instructor", "learner"]
              : [];
        if (input.role && !allowed.includes(input.role)) {
          fields.push("role");
          return {
            status: "validation_error",
            message: "Your role cannot delegate that role or scope. Choose an option inside your own grant.",
            fields,
          };
        }
        const session = currentSession(store);
        const membership = session.memberships.find((item) => item.tenantId === session.activeTenantId);
        const branchAdminOnly =
          branchAdmin && !roles.includes("owner") && !roles.includes("admin");
        const allowedBranchNames = (membership?.branches ?? [])
          .filter((branch) => branch.status === "active")
          .map((branch) => branch.name);
        if (branchAdminOnly && input.branchId === "all") {
          fields.push("branchId");
          return {
            status: "validation_error",
            message: "A branch administrator cannot invite to all branches. Choose the branch inside your grant.",
            fields,
          };
        }
        if (input.branchId !== "all" && !allowedBranchNames.includes(input.branchId)) {
          fields.push("branchId");
          return {
            status: "validation_error",
            message: "That branch is outside your grant. Choose a branch you administer.",
            fields,
          };
        }
        if (fields.length > 0) {
          return { status: "validation_error", message: "Review the highlighted invitation fields.", fields };
        }
        return {
          status: "queued",
          message: `Invitation previewed for ${input.email.trim()}. No email was sent and no membership was created.`,
        };
      }),

    importMembers: async (input: ImportMembersInput) =>
      act<TenantMutationResult>(() => {
        if (input.validRows <= 0) {
          return { status: "validation_error", message: "There are no valid rows to import.", fields: ["file"] };
        }
        return {
          status: "queued",
          message: `${input.validRows} valid row${input.validRows === 1 ? "" : "s"} validated in the demo; ${input.skippedRows} skipped. No member record was written.`,
        };
      }),

    saveBranding: async (input: BrandingInput) =>
      act<BrandingSaveResult>(() => {
        const context = tenantContext(store);
        if (input.tenantSlug !== context.tenant.slug || !buildBranding(context).canEdit) {
          return { status: "blocked", message: "Changing the accent requires organization administration." };
        }
        const accent = input.accent.trim();
        if (accent !== "" && !validateAccent(accent).valid) {
          return {
            status: "validation_error",
            message: "The accent must be a 6-digit hex value that keeps white or dark 14px text at 4.5:1.",
            fields: ["accent"],
          };
        }
        const terminology = input.demoSettings?.terminology;
        if (!terminology?.learner?.trim() || !terminology.course?.trim()) {
          return { status: "validation_error", message: "Terminology labels cannot be empty.", fields: ["terminology"] };
        }
        return {
          status: "saved",
          accent,
          savedAt: "Saved just now",
          message: "Branding saved to this demo session only. Server contrast validation and the audit entry are not connected.",
        };
      }),

    requestTenantChange: async (input: TenantChangeInput) =>
      act<TenantMutationResult>(() => {
        switch (input.kind) {
          case "owner_transfer":
            return {
              status: "requires_reauth",
              message: "Re-authentication and recipient acceptance are required. No ownership change was executed.",
            };
          case "support_access": {
            const fields: string[] = [];
            if (!input.caseId.trim()) fields.push("caseId");
            if (!input.reason.trim()) fields.push("reason");
            if (!input.scope.trim()) fields.push("scope");
            if (!input.durationHours) fields.push("durationHours");
            if (fields.length > 0) {
              return {
                status: "validation_error",
                message: "A case reference, reason, authorized scope and bounded duration are required.",
                fields,
              };
            }
            return {
              status: "recorded",
              requestId: "sa_demo_01",
              message: `Support access for ${input.caseId} requested for ${input.durationHours}h. It stays pending until an owner approves it server-side.`,
            };
          }
          case "member_suspend":
            return {
              status: "recorded",
              message: "Suspension recorded in this demo. No session was revoked and no server record changed.",
            };
          case "module_activation":
            return {
              status: "blocked",
              message: "Activation needs an entitlement check and a server enable step; nothing was enabled.",
            };
          case "plan_change":
            return {
              status: "blocked",
              message: "Plan changes need a quote or verified payment plus server-side entitlement recalculation.",
            };
          case "privacy_export":
            return {
              status: "blocked",
              message: "Tenant exports are executed by an authorized server job with a signed link; not connected.",
            };
          case "white_label":
            return {
              status: "blocked",
              message: "White-label requests need contract review and the platform build pipeline; not connected.",
            };
        }
      }),

    requestPlatformChange: async (input: PlatformChangeInput) =>
      act<PlatformChangeResult>(() => {
        const role = platformRole(store);
        const grants = platformRoleGrants(role);
        const session = currentSession(store);

        switch (input.kind) {
          case "support_access": {
            if (!grants.supportCaseWrite) throw new PortError("denied", PLATFORM_READ_ONLY);
            const caseItem = input.caseId ? supportCaseById(input.caseId) : undefined;

            if (input.intent === "exit") {
              if (!input.caseId.trim()) {
                return {
                  status: "validation_error",
                  message: "A case reference is required to end support access.",
                  fields: ["caseId"],
                };
              }
              const active = store.platformGrants.find((grant) => grant.caseId === input.caseId && grant.active);
              if (!active) {
                return {
                  status: "blocked",
                  message: "No active support grant exists for this case, so nothing was ended.",
                };
              }
              store.platformGrants = store.platformGrants.map((grant) =>
                grant.caseId === input.caseId && grant.active
                  ? { ...grant, active: false, state: "expired", stateLabel: "Ended by operator" }
                  : grant,
              );
              store.platformAudit = [
                {
                  id: `pa_exit_${store.platformAudit.length + 1}`,
                  actor: `${session.user.name} (${role === "support" ? "support" : "platform administrator"})`,
                  action: "ended scoped support access",
                  target: `${input.caseId} · ${active.tenantName}`,
                  at: PLATFORM_NOW,
                  scope: "platform:supported_access",
                },
                ...store.platformAudit,
              ];
              return {
                status: "ended",
                message: `Support access for ${input.caseId} ended. The exit is recorded in the platform audit; the grant can never be reactivated.`,
              };
            }

            const fields: string[] = [];
            const scopeValues = SUPPORT_SCOPE_OPTIONS.map((option) => option.value);
            if (!input.caseId.trim() || !caseItem) fields.push("caseId");
            if (input.intent === "request" && !input.reason.trim()) fields.push("reason");
            if (input.intent === "request" && (!input.scope.trim() || !scopeValues.includes(input.scope as SupportScope))) {
              fields.push("scope");
            }
            if (![2, 4, 8].includes(input.expiryHours)) fields.push("expiryHours");
            if (fields.length > 0) {
              return {
                status: "validation_error",
                message: "A case reference, reason, one authorized scope and a bounded expiry (2, 4 or 8 hours) are required.",
                fields,
              };
            }
            if (input.intent === "approve") {
              if (!grants.supportApproval) {
                throw new PortError("denied", "Only a platform administrator can approve a support grant.");
              }
              const pending = store.platformGrants.find(
                (grant) => grant.caseId === input.caseId && grant.state === "requested",
              );
              if (pending?.requestedBy === session.user.id) {
                return {
                  status: "blocked",
                  message: "A second platform administrator must approve this request; self-approval is not allowed.",
                };
              }
              if (!pending) {
                return {
                  status: "blocked",
                  message: "No pending support request exists for this case. Request access before approving it.",
                };
              }
              const expiresAt = addHours(PLATFORM_NOW, input.expiryHours);
              const approved = activateSupportGrant(
                pending,
                expiresAt,
                `${session.user.name} (platform administrator)`,
              );
              store.platformGrants = store.platformGrants.map((grant) =>
                grant.id === pending.id
                  ? approved
                  : grant.caseId === pending.caseId && grant.active
                    ? { ...grant, active: false, state: "expired", stateLabel: "Ended by operator" }
                    : grant,
              );
              store.platformAudit = [
                {
                  id: `pa_approve_${store.platformAudit.length + 1}`,
                  actor: `${session.user.name} (platform administrator)`,
                  action: "approved scoped support access",
                  target: `${input.caseId} · ${pending.tenantName}`,
                  at: PLATFORM_NOW,
                  reason: input.reason.trim(),
                  scope: "platform:support_access",
                },
                ...store.platformAudit,
              ];
              return {
                status: "approved",
                message: `Support access for ${input.caseId} is active until ${approved.expiresAt} with scope ${approved.scopeLabel}. It is visible to the tenant and audited; approval never grants impersonation or payment access.`,
                expiresAt,
              };
            }

            const scope = input.scope as SupportScope;
            const activeForCase = store.platformGrants.find(
              (grant) => grant.caseId === input.caseId && grant.active,
            );
            if (activeForCase) {
              return {
                status: "blocked",
                message: `Support access for ${input.caseId} is already active until ${activeForCase.expiresAt}. End the active grant before requesting a new one.`,
              };
            }
            const scopeOption = SUPPORT_SCOPE_OPTIONS.find((option) => option.value === scope);
            const grantId = `sg_${input.caseId.replace(/^SUP-/, "")}_${store.platformGrants.length + 1}`;
            const grant: SupportGrantVM = {
              id: grantId,
              caseId: input.caseId,
              tenantName: caseItem!.tenantName,
              tenantSlug: caseItem!.tenantSlug,
              scope,
              scopeLabel: scopeOption?.label ?? scope,
              reason: input.reason.trim(),
              requestedAt: PLATFORM_NOW,
              expiresAt: addHours(PLATFORM_NOW, input.expiryHours),
              state: "requested",
              stateLabel: "Requested",
              active: false,
              requestedBy: session.user.id,
              scopeNote: scopeOption?.detail ?? "",
            };
            store.platformGrants = [...store.platformGrants, grant];
            store.platformAudit = [
              {
                id: `pa_request_${store.platformAudit.length + 1}`,
                actor: `${session.user.name} (${role === "support" ? "support" : "platform administrator"})`,
                action: "requested scoped support access",
                target: `${input.caseId} · ${grant.tenantName}`,
                at: PLATFORM_NOW,
                reason: input.reason.trim(),
                scope: "platform:supported_access",
              },
              ...store.platformAudit,
            ];
            return {
              status: "recorded",
              requestId: grantId,
              message: `Support access for ${input.caseId} requested for ${input.expiryHours}h with scope ${grant.scopeLabel}. It stays pending until the tenant or a second administrator approves it server-side; nothing was granted.`,
            };
          }

          case "suspend":
          case "resume": {
            if (!grants.tenantLifecycle) throw new PortError("denied", PLATFORM_READ_ONLY);
            const tenant = platformTenantById(input.tenantId);
            const fields: string[] = [];
            if (!tenant) fields.push("tenantId");
            if (input.reason.trim().length < 8) fields.push("reason");
            if (input.kind === "suspend" && tenant && input.confirmation.trim().toLowerCase() !== tenant.slug) {
              fields.push("confirmation");
            }
            if (fields.length > 0) {
              return {
                status: "validation_error",
                message:
                  input.kind === "suspend"
                    ? "Record a reason of at least 8 characters and type the tenant slug to confirm."
                    : "Record a reason of at least 8 characters before resuming a tenant.",
                fields,
              };
            }
            if (input.kind === "resume" && tenant && tenant.lifecycle !== "suspended") {
              return {
                status: "blocked",
                message: `${tenant.name} is ${tenant.lifecycleLabel.toLowerCase()}, so there is nothing to resume.`,
              };
            }
            return {
              status: "requires_reauth",
              message:
                input.kind === "suspend"
                  ? `Suspension of ${tenant!.name} requires re-authentication and a second approver. Nothing was suspended and no tenant data changed.`
                  : `Resuming ${tenant!.name} requires re-authentication and an entitlement re-check. Nothing was resumed and no tenant data changed.`,
            };
          }

          case "plan_publish": {
            if (!grants.planPublish) throw new PortError("denied", PLATFORM_READ_ONLY);
            const plan = platformPlanById(input.planId);
            const fields: string[] = [];
            if (!plan) fields.push("planId");
            if (input.reason.trim().length < 8) fields.push("reason");
            if (!input.effectiveAt.trim()) fields.push("effectiveAt");
            if (fields.length > 0) {
              return {
                status: "validation_error",
                message: "Select a plan version, record a reason and confirm the effective date.",
                fields,
              };
            }
            if (plan && plan.status !== "draft") {
              return {
                status: "blocked",
                message: `${plan.versionLabel} is ${plan.status}; only a draft version can be published.`,
              };
            }
            return {
              status: "requires_reauth",
              message:
                `Publishing ${plan!.versionLabel} is recorded for server execution in the live runtime. ` +
                "No entitlement was changed and no tenant was migrated in this demo.",
            };
          }

          case "white_label_build": {
            if (!grants.whiteLabelBuild) throw new PortError("denied", PLATFORM_READ_ONLY);
            const tenant = platformTenantById(input.tenantId);
            const fields: string[] = [];
            if (!tenant) fields.push("tenantId");
            if (input.packageName.trim().length < 3) fields.push("packageName");
            if (input.platform !== "iOS" && input.platform !== "Android") fields.push("platform");
            if (input.reason.trim().length < 8) fields.push("reason");
            if (fields.length > 0) {
              return {
                status: "validation_error",
                message: "Choose a tenant and platform, name the package and record a reason of at least 8 characters.",
                fields,
              };
            }
            return {
              status: "queued",
              message: `Build request for ${tenant!.name} (${input.platform}) recorded for review. Store approval is not promised and no build or submission was created.`,
            };
          }

          case "provider_verify": {
            if (!grants.providerVerify) throw new PortError("denied", PLATFORM_READ_ONLY);
            return {
              status: "blocked",
              message: `Verification of ${input.provider || "this provider"} needs a live connection and a credential. This demo has neither, so no secret was read, written or displayed.`,
            };
          }
        }
      }),

    saveCourseDraft: async (input: CourseDraftInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Course authoring requires an instructor or administrator grant.");
        }
        const fields: string[] = [];
        if (!input.title?.trim()) fields.push("title");
        if (!input.objective?.trim()) fields.push("objective");
        if (fields.length > 0) {
          return { status: "validation_error", message: "A title and learning objective are required before saving a draft.", fields };
        }
        const ctx = learningContext(store);
        if (input.courseId) {
          const published = learningPublishedVersion(ctx, input.courseId, store.learning);
          const base = input.baseVersionId ? learningVersionById(ctx, input.courseId, input.baseVersionId, store.learning) : undefined;
          if (base && (base.immutable || base.version === published)) {
            return { status: "blocked", message: `${base.versionLabel} is published and immutable. Open a new draft instead of editing it.` };
          }
        }
        return {
          status: "saved",
          message: input.autosave
            ? "Draft changes held in this demo session. No course was written to a server."
            : "Draft saved for review in this demo session. Publishing remains a separate, validated step.",
          requestId: "req_demo_course_draft",
        };
      }),
    publishCourseVersion: async (input: PublishCourseVersionInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Publishing a course version requires an instructor or administrator grant.");
        }
        const ctx = learningContext(store);
        const version = learningVersionById(ctx, input.courseId, input.versionId, store.learning);
        if (!version) return { status: "blocked", message: "That version is not in your branch scope." };
        if (version.immutable) {
          return { status: "blocked", message: `${version.versionLabel} is already published and cannot be changed.` };
        }
        const blocking = learningHasBlockingValidation(ctx, input.courseId, store.learning);
        if (blocking.length > 0) {
          return {
            status: "validation_error",
            message: "Resolve blocking validation items before publishing.",
            fields: validationFields(blocking),
          };
        }
        const fields: string[] = [];
        if (input.reason.trim().length < 8) fields.push("reason");
        if (!input.confirm) fields.push("confirm");
        if (fields.length > 0) {
          return { status: "validation_error", message: "Record a reason of at least 8 characters and confirm the publish.", fields };
        }
        store.learning.publishedVersions[input.courseId] = version.version;
        return {
          status: "published",
          message: `${version.versionLabel} published in this demo session. Existing offerings keep their pinned version.`,
          requestId: "req_demo_publish",
        };
      }),
    saveOffering: async (input: OfferingInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Offering management requires an instructor or administrator grant.");
        }
        const ctx = learningContext(store);
        const fields: string[] = [];
        if (!input.courseId) fields.push("courseId");
        try {
          if (input.courseId) learningCourseById(ctx, input.courseId);
        } catch {
          fields.push("courseId");
        }
        if (!Number.isInteger(input.capacity) || input.capacity < 1) fields.push("capacity");
        if (!input.startAt || !input.endAt) fields.push("schedule");
        if (input.startAt && input.endAt && new Date(input.startAt) >= new Date(input.endAt)) fields.push("endAt");
        if (fields.length > 0) {
          return { status: "validation_error", message: "Choose a course, a positive capacity and an end after the start.", fields };
        }
        return { status: "saved", message: "Offering saved in this demo session. Seats and schedules are not published to learners." };
      }),
    enrollMember: async (input: EnrollmentInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Enrollment changes require an instructor or administrator grant.");
        }
        const ctx = learningContext(store);
        const offering = learningOfferingById(ctx, input.offeringId);
        if (!offering) return { status: "blocked", message: "That offering is not in your branch scope." };
        if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(input.learnerEmail.trim())) {
          return { status: "validation_error", message: "Enter a valid learner email address.", fields: ["learnerEmail"] };
        }
        if ((input.intent === "revoke" || input.intent === "withdraw") && (input.reason ?? "").trim().length < 8) {
          return { status: "validation_error", message: "Record a reason of at least 8 characters for this enrollment change.", fields: ["reason"] };
        }
        if (input.intent === "invite" && offering.enrolled >= offering.capacity) {
          return { status: "queued", message: "The offering is full, so this learner was placed on the waitlist in this demo session." };
        }
        return { status: "saved", message: `Enrollment ${input.intent} recorded in this demo session. No invitation email was sent.` };
      }),
    saveAssessmentRules: async (input: AssessmentRulesInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Assessment rules require a teaching or administrator grant.");
        }
        const ctx = learningContext(store);
        if (!learningAssessmentById(ctx, input.assessmentId)) {
          return { status: "blocked", message: "That assessment is not in your branch scope." };
        }
        const fields: string[] = [];
        if (!Number.isInteger(input.attempts) || input.attempts < 1 || input.attempts > 5) fields.push("attempts");
        if (!Number.isInteger(input.questionCount) || input.questionCount < 1) fields.push("questionCount");
        if (!Number.isFinite(input.passScore) || input.passScore < 0 || input.passScore > 100) fields.push("passScore");
        if (!Number.isFinite(input.timeLimitMinutes) || input.timeLimitMinutes < 1) fields.push("timeLimitMinutes");
        if (fields.length > 0) {
          return { status: "validation_error", message: "Attempts must be 1–5; question count, pass score and time limit must be valid.", fields };
        }
        return { status: "saved", message: "Assessment rules saved in this demo session. Active attempts keep their original rules." };
      }),
    saveAssignment: async (input: AssignmentInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Assignments require a teaching or administrator grant.");
        }
        const ctx = learningContext(store);
        if (!learningAssignmentById(ctx, input.assignmentId)) {
          return { status: "blocked", message: "That assignment is not in your branch scope." };
        }
        const fields: string[] = [];
        if (!input.title.trim()) fields.push("title");
        if (!input.instructions.trim()) fields.push("instructions");
        const total = validateRubric(input.rubric).total;
        if (Math.round(total * 100) / 100 !== 100) fields.push("rubric");
        if (fields.length > 0) {
          return { status: "validation_error", message: "A title, instructions and rubric weights totalling exactly 100 are required.", fields };
        }
        return { status: "saved", message: "Assignment saved in this demo session. No notification was sent." };
      }),
    gradeSubmission: async (input: GradeInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "instructor", "evaluator"].includes(role))) {
          throw new PortError("denied", "Grading requires an evaluator or administrator grant.");
        }
        const ctx = learningContext(store);
        const submission = learningSubmissionById(ctx, input.submissionId);
        if (!submission) return { status: "blocked", message: "That submission is not in your branch scope." };
        const fields: string[] = [];
        if (!Number.isFinite(input.score) || input.score < 0 || input.score > 100) fields.push("score");
        if (submission.detail.status === "graded" && (input.reason ?? "").trim().length < 8) fields.push("reason");
        if (fields.length > 0) {
          return {
            status: "validation_error",
            message: fields.includes("reason")
              ? "Changing a recorded grade needs a reason of at least 8 characters."
              : "Enter a score between 0 and 100.",
            fields,
          };
        }
        return { status: "recorded", message: "Grade recorded in this demo session. Releasing it to the learner is a separate step." };
      }),
    publishGrades: async (input: PublishGradesInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor", "evaluator"].includes(role))) {
          throw new PortError("denied", "Publishing grades requires a teaching, evaluator or administrator grant.");
        }
        const ctx = learningContext(store);
        if (!learningAssessmentById(ctx, input.assessmentId)) {
          return { status: "blocked", message: "That assessment is not in your branch scope." };
        }
        const fields: string[] = [];
        if (input.learnerIds.length === 0) fields.push("learnerIds");
        if (input.reason.trim().length < 8) fields.push("reason");
        if (fields.length > 0) {
          return { status: "validation_error", message: "Select at least one learner and record a reason of at least 8 characters.", fields };
        }
        store.learning.publishedGrades.push(...input.learnerIds.map((id) => `${input.assessmentId}:${id}`));
        return { status: "published", message: "Grades released in this demo session. Learners see them only after this simulated step." };
      }),
    saveAnnouncement: async (input: AnnouncementInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Announcements require an instructor or administrator grant.");
        }
        const fields: string[] = [];
        if (!input.subject.trim()) fields.push("subject");
        if (!input.body.trim()) fields.push("body");
        if (!input.audience) fields.push("audience");
        if (fields.length > 0) {
          return { status: "validation_error", message: "A subject, body and audience are required.", fields };
        }
        return { status: "recorded", message: "Announcement saved as a demo draft. No email, push or message was sent." };
      }),
    publishAnnouncement: async (): Promise<LearningMutationResult> => ({
      status: "blocked", message: "Publishing is disabled in the demo.",
    }),
    requestMediaUpload: async (input: MediaUploadInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Media upload requires a teaching or administrator grant.");
        }
        if ("file" in input || !input.fileName.trim() || input.sizeMb <= 0) {
          return { status: "validation_error", message: "Choose a file with a positive size.", fields: ["fileName", "sizeMb"] };
        }
        if (input.sizeMb > 2048) {
          return { status: "validation_error", message: "This demo accepts files up to 2 GB.", fields: ["sizeMb"] };
        }
        return {
          status: "queued",
          message: "Upload queued for a provider that is not connected. Processing never advances to ready in this demo.",
        };
      }),
    issueCertificate: async (input: CertificateInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin"].includes(role))) {
          throw new PortError("denied", "Certificate issuance requires an administrator grant.");
        }
        const ctx = learningContext(store);
        const row = learningCertificateById(ctx, input.certificateId);
        if (!row) return { status: "blocked", message: "That certificate record is not in your branch scope." };
        if (input.intent === "revoke") {
          if (row.eligibility !== "issued") return { status: "blocked", message: "Only an issued certificate can be revoked." };
          if ((input.reason ?? "").trim().length < 8) {
            return { status: "validation_error", message: "Record a reason of at least 8 characters before revoking.", fields: ["reason"] };
          }
          return { status: "revoked", message: "Certificate revoked in this demo session. No PDF or registry entry was changed." };
        }
        if (row.eligibility !== "eligible") {
          return { status: "blocked", message: `This learner is ${row.eligibilityLabel.toLowerCase()}; issue is not available.` };
        }
        return { status: "issued", message: "Certificate marked issued in this demo session. PDF generation is not connected." };
      }),
    enrollInOffering: async (input: EnrollOfferingInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.includes("learner")) throw new PortError("denied", "Only a learner can enroll from this screen.");
        const ctx = learnerContext(store);
        const offering = buildLearnerOffering(ctx, input.offeringId);
        if (offering.state === "invitation_required") {
          return { status: "blocked", message: "An invitation is required; no enrollment was created." };
        }
        if (offering.state === "denied") {
          return { status: "blocked", message: "The prerequisite is not met; no enrollment was created." };
        }
        if (offering.state === "full" || input.intent === "waitlist") {
          return { status: "queued", message: "Waitlist position recorded in this demo. A seat is not promised." };
        }
        if (offering.state === "enrolled") {
          return { status: "saved", message: "You are already enrolled in this offering." };
        }
        return { status: "recorded", message: "Enrollment recorded for server confirmation in this demo. No seat was reserved." };
      }),
    completeLesson: async (): Promise<LearningMutationResult> => ({ status: "blocked", message: "Lesson completion is not recorded in this demo." }),
    startAttempt: async (): Promise<LearningMutationResult> => ({ status: "blocked", message: "Starting an attempt is unavailable in this demo." }),
    saveAttempt: async (): Promise<LearningMutationResult> => ({ status: "blocked", message: "Saving an attempt is unavailable in this demo." }),
    submitAttempt: async (input: SubmitAttemptInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.includes("learner")) throw new PortError("denied", "Only a learner can submit this attempt.");
        const ctx = learnerContext(store);
        const attempt = buildLearnerAttempt(ctx, input.assessmentId);
        if (attempt.state === "expired") return { status: "blocked", message: "The server deadline passed; this attempt cannot be submitted." };
        if (attempt.state === "submitted") return { status: "blocked", message: "This attempt was already submitted." };
        if (input.answers.length === 0) {
          return { status: "validation_error", message: "Answer at least one question before submitting.", fields: ["answers"] };
        }
        store.activeAttempts.delete(learnerSessionKey(store));
        return { status: "recorded", message: "Attempt submitted to the server in this demo. Answers are not graded here." };
      }),
    saveLearnerAssignment: async (input: SaveLearnerAssignmentInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.includes("learner")) throw new PortError("denied", "Only a learner can save this assignment.");
        const ctx = learnerContext(store);
        const assignment = buildLearnerAssignment(ctx, input.assignmentId);
        if (input.text.trim().length < 20) {
          return { status: "validation_error", message: "Write at least 20 characters before saving.", fields: ["text"] };
        }
        if (assignment.state === "returned" || assignment.state === "late") {
          return { status: "saved", message: "Resubmission draft held in this demo session. No file was uploaded." };
        }
        return { status: "saved", message: "Draft saved in this demo session. No submission was sent." };
      }),
    updateNotificationPreference: async (input: NotificationPreferenceInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.includes("learner")) throw new PortError("denied", "Only a learner can change these preferences.");
        if (input.id === "pref_security") {
          return { status: "blocked", message: "Security notices cannot be disabled." };
        }
        return { status: "saved", message: "Preference saved in this demo session. No email or push is sent." };
      }),
    setLiveParticipationConsent: async (): Promise<LearningMutationResult> => ({ status: "blocked", message: "Participation consent is not saved in demo mode." }),
    markNotificationRead: async (input: MarkNotificationReadInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.includes("learner")) throw new PortError("denied", "Only a learner can mark notifications.");
        if (!input.id) return { status: "validation_error", message: "Choose a notification.", fields: ["id"] };
        return { status: "recorded", message: "Notification marked read in this demo session." };
      }),
    scheduleExamSession: async (input: ScheduleExamSessionInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Scheduling an examination session requires a teaching or administrator grant.");
        }
        const ctx = examContext(store);
        const sessions = buildExamSessions(ctx).sessions;
        const fields: string[] = [];
        if (input.title.trim().length < 3) fields.push("title");
        if (!input.courseTitle.trim()) fields.push("courseTitle");
        if (!input.windowStart || !input.windowEnd) fields.push("window");
        if (input.windowStart && input.windowEnd && new Date(input.windowStart) >= new Date(input.windowEnd)) {
          fields.push("windowEnd");
        }
        if (!input.timezone.trim() || !input.timezone.includes("/")) fields.push("timezone");
        if (!Number.isInteger(input.capacity) || input.capacity < 1 || input.capacity > 500) fields.push("capacity");
        const pool = buildExamSessions(ctx).pools.find((entry) => entry.value === input.poolId);
        if (!pool) fields.push("poolId");
        if (!Number.isInteger(input.questionCount) || input.questionCount < 1) fields.push("questionCount");
        if (pool && input.questionCount > pool.size) fields.push("questionCount");
        const overlaps = sessions.some((session) => {
          if (session.state === "canceled" || session.courseTitle !== input.courseTitle) return false;
          const start = new Date(input.windowStart).getTime();
          const end = new Date(input.windowEnd).getTime();
          const otherStart = new Date(session.windowStart).getTime();
          const otherEnd = new Date(session.windowEnd).getTime();
          return start < otherEnd && end > otherStart;
        });
        if (overlaps) fields.push("window");
        if (fields.length > 0) {
          return {
            status: "validation_error",
            message: fields.includes("window")
              ? "The window overlaps another session for this course. Choose a different window."
              : "Check the title, window order, timezone, pool size and capacity before scheduling.",
            fields,
          };
        }
        return {
          status: "saved",
          message: "Session recorded in this demo session. No learner was enrolled and no seat was reserved.",
        };
      }),
    decideExamIncident: async (input: ExamDecisionInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor", "evaluator"].includes(role))) {
          throw new PortError("denied", "Recording an incident decision requires an evaluator or administrator grant.");
        }
        const ctx = examContext(store);
        const incidents = buildExamIncidents(ctx, store.exam).incidents;
        if (!incidents.some((incident) => incident.id === input.incidentId)) {
          return { status: "blocked", message: "That incident is not in your branch scope." };
        }
        if (input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record a reason of at least 8 characters.", fields: ["reason"] };
        }
        store.exam.reasons[input.incidentId] = `${input.decision === "dismiss" ? "Dismissed" : "Upheld"}: ${input.reason.trim()}`;
        return { status: "recorded", message: "Decision recorded in this demo session. The incident history is append-only." };
      }),
    grantExamAccommodation: async (input: ExamAccommodationInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor", "evaluator"].includes(role))) {
          throw new PortError("denied", "Granting an accommodation requires an evaluator or administrator grant.");
        }
        const ctx = examContext(store);
        const payload = buildExamIncidents(ctx, store.exam);
        const detail = payload.detail;
        if (!detail || detail.id !== input.incidentId) {
          return { status: "blocked", message: "That incident is not in your branch scope." };
        }
        if (detail.accommodation?.expired) {
          return { status: "blocked", message: "This accommodation has expired; grant a new one with a fresh expiry." };
        }
        const fields: string[] = [];
        if (!Number.isInteger(input.extraMinutes) || input.extraMinutes < 1 || input.extraMinutes > 120) fields.push("extraMinutes");
        if (!input.expiresAt || Date.parse(input.expiresAt) <= EXAM_NOW_MS) fields.push("expiresAt");
        if (input.reason.trim().length < 8) fields.push("reason");
        if (fields.length > 0) {
          return {
            status: "validation_error",
            message: "Choose 1–120 extra minutes, a future expiry and a reason of at least 8 characters.",
            fields,
          };
        }
        store.exam.grants[input.incidentId] = `+${input.extraMinutes} minutes until ${input.expiresAt}: ${input.reason.trim()}`;
        return { status: "recorded", message: "Accommodation recorded in this demo session. The learner is not notified here." };
      }),
    sendTutorMessage: async (input: SendTutorInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.includes("learner")) throw new PortError("denied", "Only a learner can use the study tutor.");
        const ai = aiStateFor(store);
        if (!ai.consentGranted) {
          return { status: "blocked", message: "AI study help is off until consent is recorded in tenant settings." };
        }
        if (input.message.trim().length < 2) {
          return { status: "validation_error", message: "Write a question before sending.", fields: ["message"] };
        }
        if (ai.tutorUsed >= AI_TUTOR_LIMIT) {
          return { status: "blocked", message: "Daily question quota reached. It resets at midnight Asia/Jakarta." };
        }
        const actor = currentSession(store).user.name;
        const key = `learner_${actor}_${Object.keys(ai.tutorMessages).length + 1}`;
        ai.tutorMessages[key] = { id: key, content: input.message.trim(), state: "draft", author: actor };
        const assistantKey = `assistant_${actor}_${Object.keys(ai.tutorMessages).length + 1}`;
        ai.tutorMessages[assistantKey] = {
          id: assistantKey,
          content: "Synthetic reply: no model is connected, so no answer was generated.",
          state: "draft",
          author: actor,
        };
        ai.tutorUsed += 1;
        return { status: "recorded", message: "Message recorded in this demo session. No model was called." };
      }),
    stopTutorMessage: async (input: StopTutorInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.includes("learner")) throw new PortError("denied", "Only a learner can stop a tutor message.");
        if (!input.messageId) return { status: "validation_error", message: "Choose a message to stop.", fields: ["messageId"] };
        const ai = aiStateFor(store);
        for (const key of Object.keys(ai.tutorMessages)) {
          if (key === input.messageId || key.includes(input.messageId)) {
            ai.tutorMessages[key] = { ...ai.tutorMessages[key]!, state: "stopped" };
          }
        }
        return { status: "recorded", message: "Generation stopped in this demo session. Nothing was billed." };
      }),
    runAuthoringJob: async (input: RunAuthoringInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Authoring requires a teaching or administrator grant.");
        }
        if (input.prompt.trim().length < 8) {
          return { status: "validation_error", message: "Describe the draft you want in at least 8 characters.", fields: ["prompt"] };
        }
        if (!["outline", "lesson", "question", "rubric"].includes(input.kind)) {
          return { status: "validation_error", message: "Choose a valid draft kind.", fields: ["kind"] };
        }
        const ai = aiStateFor(store);
        if (ai.authoringUsed >= AI_AUTHORING_LIMIT) {
          ai.authoring = { state: "quota", prompt: input.prompt.trim(), drafts: [], inserted: [] };
          return { status: "blocked", message: "Daily authoring quota reached. It resets at midnight Asia/Jakarta." };
        }
        ai.authoringUsed += 1;
        ai.authoring = {
          state: "complete",
          prompt: input.prompt.trim(),
          inserted: [],
          drafts: [
            {
              kind: input.kind,
              kindLabel: input.kind.charAt(0).toUpperCase() + input.kind.slice(1),
              title: `Synthetic ${input.kind} draft`,
              body: "No model produced this text. It exists only to demonstrate the insert step.",
              inserted: false,
            },
          ],
        };
        return { status: "recorded", message: "Synthetic draft prepared. Nothing was inserted or published." };
      }),
    insertDraft: async (input: InsertDraftInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Inserting a draft requires a teaching or administrator grant.");
        }
        const ai = aiStateFor(store);
        const draft = ai.authoring.drafts.find((entry) => entry.title === input.draftId || entry.kind === input.draftId);
        if (!draft) return { status: "validation_error", message: "Choose a draft from the completed job.", fields: ["draftId"] };
        if (ai.authoring.state !== "complete") {
          return { status: "blocked", message: "A completed draft is required before inserting." };
        }
        if (!ai.authoring.inserted.includes(draft.title)) {
          ai.authoring.inserted.push(draft.title);
        }
        return { status: "saved", message: "Draft inserted into the demo course outline. Nothing was published." };
      }),
    decideSuggestion: async (input: DecideSuggestionInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor", "evaluator"].includes(role))) {
          throw new PortError("denied", "Deciding a suggestion requires a teaching, review or administrator grant.");
        }
        if (!["sug_1", "sug_2", "sug_3"].includes(input.suggestionId)) {
          return { status: "validation_error", message: "Choose a suggestion from the queue.", fields: ["suggestionId"] };
        }
        if (input.decision === "reject" && input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record a reason of at least 8 characters when rejecting.", fields: ["reason"] };
        }
        aiStateFor(store).suggestions[input.suggestionId] = input.decision === "accept" ? "accepted" : "rejected";
        return { status: "recorded", message: "Decision recorded in this demo session. No grade or content was changed." };
      }),
    updateAIProvider: async (input: { providerId: string; enabled: boolean }) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin"].includes(role))) {
          throw new PortError("denied", "Only an owner or administrator can change AI providers.");
        }
        if (!["prov_primary", "prov_embeddings"].includes(input.providerId)) {
          return { status: "validation_error", message: "Choose a known provider.", fields: ["providerId"] };
        }
        aiStateFor(store).providerEnabled[input.providerId] = input.enabled;
        return { status: "saved", message: "Provider state changed in this demo session. No credential was read or verified." };
      }),
    updateAIRetention: async (input: { days: number }) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin"].includes(role))) {
          throw new PortError("denied", "Only an owner or administrator can change retention.");
        }
        if (!Number.isInteger(input.days) || input.days < 1 || input.days > 365) {
          return { status: "validation_error", message: "Retention must be between 1 and 365 days.", fields: ["days"] };
        }
        aiStateFor(store).retentionDays = input.days;
        return { status: "saved", message: "Retention changed in this demo session. No conversation was deleted." };
      }),
    updateAIConsent: async (input: { granted: boolean }) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin"].includes(role)) && !roles.includes("learner")) {
          throw new PortError("denied", "Only an owner, administrator or the learner can change consent.");
        }
        aiStateFor(store).consentGranted = input.granted;
        return {
          status: "saved",
          message: input.granted
            ? "Consent recorded in this demo session."
            : "Consent withdrawn in this demo session. AI study help is off until it is granted again.",
        };
      }),
    correctAttendance: async (input: CorrectAttendanceInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Correcting attendance requires a teaching or administrator grant.");
        }
        const ctx = liveContext(store);
        // The session must belong to the active tenant and branch before any write.
        const session = buildLiveSessions(ctx, { id: input.sessionId }).selected;
        if (!session || session.id !== input.sessionId) {
          return { status: "blocked", message: "That live session is not in your scope." };
        }
        const review = buildLiveReview(ctx, store.live, input.sessionId);
        if (!review.attendance.some((entry) => entry.id === input.attendanceId)) {
          return { status: "blocked", message: "That attendance row is not in this session." };
        }
        const fields: string[] = [];
        if (!Number.isFinite(input.minutes) || input.minutes < 0 || input.minutes > 600) fields.push("minutes");
        if (input.reason.trim().length < 8) fields.push("reason");
        if (fields.length > 0) {
          return {
            status: "validation_error",
            message: "Enter 0–600 corrected minutes and a reason of at least 8 characters.",
            fields,
          };
        }
        const key = `${input.sessionId}:${input.attendanceId}`;
        const list = store.live.attendanceCorrections[key] ?? [];
        store.live.attendanceCorrections[key] = [
          ...list,
          { minutes: input.minutes, reason: input.reason.trim(), at: "2026-12-03 09:00" },
        ];
        return { status: "recorded", message: "Attendance correction recorded in this demo session. The original row stays in history." };
      }),
    submitCheckout: async (input: CheckoutInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["learner", "owner", "admin", "branch_admin", "instructor", "finance"].includes(role))) {
          throw new PortError("denied", "Your role cannot check out in this workspace.");
        }
        const ctx = commerceContext(store);
        const checkout = buildCheckout(ctx, store.commerce, { id: input.listingId });
        if (!checkout.cart.some((line) => line.listingId === input.listingId)) {
          return { status: "validation_error", message: "That listing is not in the cart.", fields: ["listingId"] };
        }
        if (input.quoteId !== checkout.quote.id) {
          return { status: "validation_error", message: "That quote is stale. Reload the checkout.", fields: ["quoteId"] };
        }
        const listing = buildStorefront(ctx, { id: input.listingId }).selected;
        if (listing?.entitlementRequired) {
          return { status: "blocked", message: "This restricted listing needs an entitlement that this demo cannot grant." };
        }
        if (checkout.quote.expired || COMMERCE_NOW_MS >= Date.parse(checkout.quote.expiresAt)) {
          return { status: "blocked", message: "This quote has expired. Request a fresh quote before paying; nothing was charged." };
        }
        // Keyed on the server-resolved quote, never the client-supplied id.
        if (store.commerce.paidOrders[checkout.quote.id]) {
          return { status: "blocked", message: "This quote was already submitted. Duplicate checkout is blocked." };
        }
        store.commerce.paidOrders[checkout.quote.id] = true;
        return {
          status: "recorded",
          message: "Checkout recorded as pending. No payment provider is connected, so nothing was charged or confirmed.",
        };
      }),
    refreshCheckoutStatus: async () =>
      act<LearningMutationResult>(() => ({
        status: "blocked",
        message: "This demo has no server order status feed, so no order or payment state can be refreshed.",
      })),
    reQuoteCheckout: async (input: { listingId: string }) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["learner", "owner", "admin", "branch_admin", "instructor", "finance"].includes(role))) {
          throw new PortError("denied", "Your role cannot check out in this workspace.");
        }
        const ctx = commerceContext(store);
        const checkout = buildCheckout(ctx, store.commerce, { id: input.listingId });
        if (!checkout.cart.some((line) => line.listingId === input.listingId)) {
          return { status: "validation_error", message: "That listing is not in the cart.", fields: ["listingId"] };
        }
        store.commerce.reQuoted = true;
        return { status: "recorded", message: "A fresh quote was issued in this demo session. Nothing was charged." };
      }),
    requestRefund: async (input: RefundInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "finance"].includes(role))) {
          throw new PortError("denied", "Issuing a refund requires a finance or administrator grant.");
        }
        const ctx = commerceContext(store);
        const ops = buildOps(ctx, store.commerce);
        const order = ops.orders.find((entry) => entry.id === input.orderId);
        if (!order) return { status: "blocked", message: "That order is not in your scope." };
        if (order.state === "refunded") return { status: "blocked", message: "This order is already refunded." };
        if (order.state !== "paid" && order.state !== "fulfilled") {
          return { status: "blocked", message: "Only a paid or fulfilled order can be refunded; this one was never charged." };
        }
        if (input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record a refund reason of at least 8 characters.", fields: ["reason"] };
        }
        store.commerce.refunds[input.orderId] = input.reason.trim();
        return {
          status: "recorded",
          message: "Refund recorded as a ledger entry in this demo session. The original order row is unchanged.",
        };
      }),
    saveListingPrice: async (input: SaveListingInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin"].includes(role))) {
          throw new PortError("denied", "Only an owner or administrator can change a listing price.");
        }
        const ctx = commerceContext(store);
        const listings = buildListings(ctx, store.commerce).listings;
        const listing = listings.find((entry) => entry.id === input.listingId);
        if (!listing) return { status: "blocked", message: "That listing is not in your scope." };
        const fields: string[] = [];
        if (!Number.isInteger(input.priceMinor) || input.priceMinor < 0) fields.push("priceMinor");
        if (listing.state === "active" && (input.reason ?? "").trim().length < 8) fields.push("reason");
        if (fields.length > 0) {
          return {
            status: "validation_error",
            message:
              fields.includes("reason")
                ? "Changing an active listing price needs a reason of at least 8 characters."
                : "Price must be a non-negative whole amount in minor units.",
            fields,
          };
        }
        store.commerce.listingPrices[input.listingId] = input.priceMinor;
        return { status: "saved", message: "Listing price changed in this demo session. No payment or invoice was created." };
      }),
    exportCommerceReport: async (input: ExportCommerceInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "finance"].includes(role))) {
          throw new PortError("denied", "Exporting a report requires a finance or administrator grant.");
        }
        if (!["csv", "xlsx"].includes(input.format)) {
          return { status: "validation_error", message: "Choose a supported export format.", fields: ["format"] };
        }
        return {
          status: "queued",
          message: "Export queued. No worker is connected, so no file was produced and none is offered for download.",
        };
      }),
    correctSchoolAttendance: async (input: SchoolAttendanceInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Correcting attendance requires a teacher or administrator grant.");
        }
        const ctx = schoolContext(store);
        const attendance = buildAttendance(ctx, store.school);
        if (input.classId !== attendance.classId) {
          return { status: "blocked", message: "That class is not in your scope." };
        }
        if (!attendance.rows.some((row) => row.id === input.learnerId)) {
          return { status: "blocked", message: "That learner is not in this class roster." };
        }
        const fields: string[] = [];
        if (!["present", "absent", "late", "excused"].includes(input.state)) fields.push("state");
        if (input.reason.trim().length < 8) fields.push("reason");
        if (fields.length > 0) {
          return { status: "validation_error", message: "Choose a valid state and record a reason of at least 8 characters.", fields };
        }
        const key = schoolStateKey(ctx, `attendance:${input.classId}:${input.learnerId}`);
        const list = store.school.attendanceCorrections[key] ?? [];
        store.school.attendanceCorrections[key] = [
          ...list,
          { state: input.state, reason: input.reason.trim(), at: "2026-12-03 09:00" },
        ];
        return { status: "recorded", message: "Attendance correction recorded in this demo session. The original state is kept in history." };
      }),
    publishReportCard: async (input: PublishReportCardInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Publishing a report card requires a teacher or administrator grant.");
        }
        const ctx = schoolContext(store);
        const cards = buildReportCards(ctx, store.school);
        if (input.termId !== cards.termId) {
          return { status: "blocked", message: "That term is not in your scope." };
        }
        const row = cards.rows.find((entry) => entry.learnerId === input.learnerId);
        if (!row) {
          return { status: "blocked", message: "That learner is not in this term." };
        }
        if (row.state === "published") {
          return { status: "blocked", message: "This card is already published and immutable. Reopening requires a new version." };
        }
        if (row.missing) {
          return { status: "blocked", message: "This card still has an ungraded subject; it cannot be published." };
        }
        if (input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record a publish reason of at least 8 characters.", fields: ["reason"] };
        }
        store.school.publishedCards[schoolStateKey(ctx, `card:${input.termId}:${input.learnerId}`)] = true;
        return { status: "published", message: "Report card published in this demo session. The card is now immutable." };
      }),
    revokeGuardianLink: async (input: RevokeGuardianLinkInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin"].includes(role))) {
          throw new PortError("denied", "Revoking a guardian link requires an administrator grant.");
        }
        const ctx = schoolContext(store);
        const guardians = buildGuardians(ctx, store.school);
        if (!guardians.links.some((link) => link.id === input.linkId)) {
          return { status: "blocked", message: "That guardian link is not in your scope." };
        }
        if (input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record a revocation reason of at least 8 characters.", fields: ["reason"] };
        }
        store.school.revokedLinks[schoolStateKey(ctx, input.linkId)] = input.reason.trim();
        return { status: "recorded", message: "Guardian link revoked in this demo session. Access is removed immediately." };
      }),
    lockHeGrades: async (input: LockHeGradesInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role))) {
          throw new PortError("denied", "Locking a grade report requires an academic or administrator grant.");
        }
        const ctx = schoolContext(store);
        const grades = buildHeGrades(ctx, store.school);
        if (input.offeringId !== grades.offeringId) {
          return { status: "blocked", message: "That offering is not in your scope." };
        }
        // Reason is a form-level validation, checked before any server-derived row state so a
        // short reason always yields validation_error (with the aria-invalid field binding).
        if (input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record a lock reason of at least 8 characters.", fields: ["reason"] };
        }
        if (grades.rows.length === 0) return { status: "blocked", message: "No grades are available to lock." };
        if (grades.rows.some((row) => row.score === null)) {
          return { status: "blocked", message: "Every learner needs a score before the report can be locked." };
        }
        store.school.lockedOfferings[schoolStateKey(ctx, `he:${input.offeringId}`)] = input.reason.trim();
        return { status: "recorded", message: "Grade report locked in this demo session. A correction now needs a reason." };
      }),
    reportCommunityPost: async (input: ReportPostInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "instructor", "learner", "moderator"].includes(role))) {
          throw new PortError("denied", "Reporting a post requires a community membership.");
        }
        if (!["harassment", "spam", "unsafe"].includes(input.reason)) {
          return { status: "validation_error", message: "Choose a report category.", fields: ["reason"] };
        }
        const ctx = communityContext(store);
        const feed = buildCommunityFeed(ctx, communityState(store));
        if (!feed.posts.some((post) => post.id === input.postId)) {
          return { status: "blocked", message: "That post is not in this space." };
        }
        communityState(store).reported[`${ctx.tenant.id}:${input.postId}`] = input.reason;
        return { status: "recorded", message: "Report recorded in this demo session. The post is not hidden automatically." };
      }),
    decideModerationItem: async (input: ModerationDecisionInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "moderator"].includes(role))) {
          throw new PortError("denied", "Deciding a moderation case requires a moderator or administrator grant.");
        }
        if (input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record a moderation reason of at least 8 characters.", fields: ["reason"] };
        }
        const ctx = communityContext(store);
        const queue = buildCommunityModeration(ctx, communityState(store));
        if (!queue.items.some((item) => item.id === input.itemId)) {
          return { status: "blocked", message: "That report is not in this queue." };
        }
        communityState(store).decisions[`${ctx.tenant.id}:${input.itemId}`] = { decision: input.decision, reason: input.reason.trim() };
        return { status: "recorded", message: "Moderation decision recorded in this demo session. Nothing was deleted." };
      }),
    overrideCompliance: async (input: ComplianceOverrideInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin", "branch_admin", "supervisor"].includes(role))) {
          throw new PortError("denied", "Overriding compliance requires a supervisor or administrator grant.");
        }
        if (input.reason.trim().length < 8) {
          return { status: "validation_error", message: "Record an override reason of at least 8 characters.", fields: ["reason"] };
        }
        const ctx = communityContext(store);
        const matrix = buildCorporateCompetencies(ctx, communityState(store));
        if (!matrix.rows.some((row) => row.learnerName === input.learnerId)) {
          return { status: "blocked", message: "That learner is not in this compliance matrix." };
        }
        communityState(store).overrides[`${ctx.tenant.id}:${input.learnerId}`] = input.reason.trim();
        return {
          status: "recorded",
          message: "Compliance override recorded in this demo session. The original completion state and counts are unchanged. No audit log exists in this demo.",
        };
      }),
    requestReportExport: async (input: RequestExportInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin"].includes(role))) {
          throw new PortError("denied", "Requesting an export requires an administrator grant.");
        }
        if (!["csv", "xlsx"].includes(input.format)) {
          return { status: "validation_error", message: "Choose a CSV or XLSX export.", fields: ["format"] };
        }
        const ctx = reportingContext(store);
        const catalog = buildReportCatalog(ctx);
        if (!catalog.definitions.some((definition) => definition.id === input.definitionId)) {
          return { status: "blocked", message: "That report is not in your scope." };
        }
        const key = exportRequestKey(input.definitionId, input.format);
        const state = reportingState(store);
        const existing = state.exports[key];
        if (existing) {
          return {
            status: "recorded",
            message: `This export (${input.definitionId} · ${input.format.toUpperCase()}) is already queued since ${existing.requestedAt}. No duplicate was created and the original timestamp is unchanged.`,
          };
        }
        state.exports[key] = { definitionId: input.definitionId, format: input.format, requestedAt: REPORTING_NOW };
        return {
          status: "queued",
          message: "Export queued in this demo session. No worker is connected, so no file was produced.",
        };
      }),
    toggleAutomationRule: async (input: ToggleAutomationInput) =>
      act<LearningMutationResult>(() => {
        const roles = activeRoles(store);
        if (!roles.some((role) => ["owner", "admin"].includes(role))) {
          throw new PortError("denied", "Changing an automation rule requires an administrator grant.");
        }
        const ctx = reportingContext(store);
        const rules = buildAutomationRules(ctx, reportingState(store));
        if (!rules.rules.some((rule) => rule.id === input.ruleId)) {
          return { status: "blocked", message: "That rule is not in your scope." };
        }
        if (input.reason.trim().length < 8) {
          return {
            status: "validation_error",
            message: "Record a reason of at least 8 characters when enabling or pausing a rule.",
            fields: ["reason"],
          };
        }
        reportingState(store).automation[input.ruleId] = {
          state: input.enabled ? "enabled" : "paused",
          reason: input.reason.trim(),
        };
        return {
          status: "recorded",
          message: input.enabled
            ? "Rule enabled in this demo session. No worker will run it and nothing is sent."
            : "Rule paused in this demo session.",
        };
      }),
    signOut: async () =>
      act(() => {
        store.currentUserId = "u_rani";
        store.activeTenantId = "t_nusantara";
        store.mode = "manage";
        store.challenges.clear();
        store.platformGrants = seedSupportGrants();
        return { status: "signed_out" as const };
      }),
  };

  const demo = {
    identities: async () =>
      fx.USERS.map((user) => ({
        id: user.id,
        name: user.name,
        email: user.email,
        persona: user.persona,
      })),
    switchIdentity: async (userId: string) => {
      await delay(80);
      const seed = fx.USERS.find((user) => user.id === userId);
      if (!seed) throw new PortError("not_found", "Unknown demo identity.");
      store.currentUserId = userId;
      const memberships = cloneMembershipMemberships(userId, store.acceptedTenantIds);
      store.activeTenantId = memberships[0]?.tenantId ?? null;
      store.mode = memberships[0]?.modes[0] ?? "learn";
      store.activeBranchId = "all";
      return currentSession(store);
    },
    getScenario: () => store.scenario,
    setScenario: (scenario: Scenario) => {
      store.scenario = scenario;
    },
  };

  const ports: AppPorts = { session, data, actions, demo };
  return { ports, demo: true };
}
