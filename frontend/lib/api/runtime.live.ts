import { PRESET_LABELS, TERMS } from "@/lib/navigation";
import { PortError } from "./errors";
import type { AppPorts, AppRuntime, ScreenId, ScreenPayloads, ScreenQuery } from "./ports";
import type {
  AnnouncementDraftVM,
  AssignmentEditorVM,
  AssignmentStatus,
  AssignmentSummaryVM,
  AssignmentsPayload,
  AssessmentsPayload,
  AssessmentSummaryVM,
  AttemptQuestionVM,
  AttemptState,
  BrandingPayload,
  BuilderPayload,
  BuilderSectionVM,
  CalendarEventType,
  CalendarEventVM,
  CalendarPayload,
  ChecklistItemVM,
  CourseCatalogPayload,
  CourseDetailVM,
  CourseStatus,
  CourseSummaryVM,
  CourseVersionStatus,
  CourseVersionVM,
  CourseVersionsPayload,
  CourseVisibility,
  CertificateRowVM,
  CertificateState,
  CertificateTemplateVM,
  CertificatesPayload,
  DiscoveryCourseVM,
  EnrollmentVM,
  EnrollmentsPayload,
  EvaluationAnswerVM,
  EvaluationDetailVM,
  EvaluationItemVM,
  EvaluationPayload,
  EvaluationStatus,
  ExamIncidentDetailVM,
  ExamIncidentState,
  ExamIncidentVM,
  ExamIncidentsPayload,
  ExamSessionState,
  ExamSessionVM,
  ExamSessionsPayload,
  ExamSignalKind,
  ExportJobVM,
  ExportJobsPayload,
  GradebookPayload,
  GradeCellState,
  GradeCellVM,
  GradeRowVM,
  InvitationResult,
  LearnerAssignmentPayload,
  LearnerAssignmentState,
  LearnerAttemptPayload,
  LearnerCertificateVM,
  LearnerCertificatesPayload,
  LearnerCourseVM,
  LearnerEnrollState,
  LearnerNotificationsPayload,
  LearnerOfferingPayload,
  LearnerProgressPayload,
  LearnerResultPayload,
  LearnerResultState,
  LessonBlockKind,
  LessonBlockVM,
  LessonOutlineVM,
  LessonPlayerPayload,
  Locale,
  MembershipVM,
  ModuleState,
  ModuleVM,
  ModulesPayload,
  MyLearningPayload,
  OfferingVM,
  OfferingsPayload,
  PasswordResetResult,
  PlanVersionVM,
  PlatformAccessVM,
  PlatformModulesPayload,
  PlatformModuleVM,
  PlatformPlansPayload,
  PlayerBlockVM,
  ReportCatalogPayload,
  ReportDefinitionVM,
  PresetKey,
  ProvisionResult,
  QuestionBankPayload,
  QuestionDifficulty,
  QuestionPoolVM,
  QuestionType,
  QuestionVM,
  ResultRelease,
  RoleKey,
  RowVM,
  SessionVM,
  SignInResult,
  SlugCheckResult,
  StatusTone,
  TableVM,
  NotificationVM,
  TimelineEventVM,
} from "./types";
import {
  getSession,
  loadSession,
  mutationFailure,
  pickMembership,
  scopeFrom,
  withSession,
} from "./live/session";
import { dateOnly, dateTimeLabel, humanize, isResourceId, tableOf, toneFor } from "./live/shared";
import { mapLearnerScope, mapLearningScope } from "./live/scope";
import { screenLoaders } from "./live/screens";
import { actionPorts } from "./live/actions";
import {
  ApiError,
  clearToken,
  liveApi,
  readToken,
  toIdentityPortError,
  toPortError,
  writeToken,
  type AssessmentDTO,
  type AssessmentListDTO,
  type AssessmentPoolDTO,
  type AssessmentPoolsDTO,
  type AssessmentQuestionDTO,
  type AssignmentDTO,
  type AssignmentListDTO,
  type AttemptAnswerDTO,
  type AttemptDTO,
  type CertificateRowDTO,
  type CertificatesDTO,
  type EngagementCalendarDTO,
  type EvaluationDetailDTO,
  type EvaluationItemDTO,
  type EvaluationListDTO,
  type ExamIncidentListDTO,
  type ExamSessionListDTO,
  type ExportJobDTO,
  type ExportJobsDTO,
  type GradebookDTO,
  type LearnerAssignmentDTO,
  type LearnerAttemptDTO,
  type LearnerCertificatesDTO,
  type LearnerMyLearningDTO,
  type LearnerPlayerDTO,
  type LearnerResultDTO,
  type LearningBlockDTO,
  type LearningCourseDTO,
  type LearningSectionWrite,
  type LearningCoursesDTO,
  type LearningEnrollmentDTO,
  type LearningEnrollmentsDTO,
  type LearningLessonDTO,
  type LearningOfferingDTO,
  type LearningOfferingsDTO,
  type LearningScopeDTO,
  type LearningVersionDTO,
  type NotificationsDTO,
  type PlatformModuleDTO,
  type PlatformPlanDTO,
  type QuestionBankDTO,
  type ReportCatalogDTO,
  type ReportDefinitionDTO,
  type TenantBrandingDTO,
  type TenantModuleDTO,
  type TenantModulesDTO,
} from "./live/client";

/**
 * Live runtime for the verified WP01 slice: identity, sessions, tenancy,
 * invitations and branches. Screens and ports that need modules from later
 * work packages still fail closed; this adapter never falls back to fixtures.
 *
 * Provisional profile defaults (locale, time zone, platform access) are recorded
 * in ADR-003 because the profile-preferences work package is not implemented.
 */

function unavailable(method: string): never {
  throw new PortError(
    "unavailable",
    `${method} is not available: this build has no approved live API connection for that area.`,
    { retryable: false },
  );
}

const TERMINOLOGY_LABELS: Record<string, string> = {
  assessment: "Assessment",
  certificate: "Certificate",
  class: "Class",
  course: "Course",
  live_class: "Live class",
  module: "Module",
  student: "Student",
  teacher: "Teacher",
};

const MODULE_STATE_LABEL: Record<ModuleState, string> = {
  enabled: "Enabled",
  available: "Available",
  locked: "Locked",
  dependency: "Dependency missing",
};

const MODULE_IMPACT: Record<ModuleState, string[]> = {
  enabled: [
    "Existing content stays readable while the module is enabled.",
    "Disabling pauses new activity but keeps history and exports readable.",
  ],
  available: [
    "Enabling adds the module to this workspace.",
    "No other module is required by this definition.",
  ],
  locked: [
    "The published plan does not include this module.",
    "An add-on activation is required before it can be enabled.",
  ],
  dependency: [
    "A prerequisite module is not enabled yet.",
    "Activation is dependency-closed; enable the prerequisite first.",
  ],
};

/** Resolve the platform accent from the design token, never a copied literal. */
function platformAccent(): string {
  if (typeof window === "undefined") return "var(--color-accent)";
  const value = window.getComputedStyle(document.documentElement).getPropertyValue("--color-accent").trim();
  return value || "var(--color-accent)";
}

function timeZoneOptions(current: string): string[] {
  return [...new Set([current || "Asia/Jakarta", "Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "UTC"])];
}

function brandingSavedAt(updatedAt: string): string {
  return updatedAt && !updatedAt.startsWith("0001-") ? new Date(updatedAt).toLocaleString() : "Not saved yet";
}

function mapBranding(state: TenantBrandingDTO, session: SessionVM, membership: MembershipVM): BrandingPayload {
  const branding = state.branding;
  const terms = branding.terminology ?? {};
  const termKeys = Object.keys(TERMINOLOGY_LABELS).sort();
  const domain = state.domains[0];
  const productName = branding.productName || membership.tenantName;
  return {
    scope: scopeFrom(session, membership),
    accent: {
      value: branding.accent || null,
      fallback: platformAccent(),
      valid: Boolean(branding.accent),
      note: "The accent must keep 14px label text at 4.5:1 against white or the dark theme foreground; the server repeats the check.",
    },
    terminology: termKeys.map((key) => ({
      key,
      label: TERMINOLOGY_LABELS[key] ?? humanize(key),
      value: terms[key] ?? "",
      example: TERMINOLOGY_LABELS[key] ?? humanize(key),
    })),
    locale: {
      value: (branding.locale === "en" ? "en" : "id") as Locale,
      options: [
        { value: "id", label: "Bahasa Indonesia" },
        { value: "en", label: "English" },
      ],
      note: "Locale changes display formatting only; canonical IDs and permissions do not change.",
    },
    timeZone: {
      value: branding.timeZone || "Asia/Jakarta",
      options: timeZoneOptions(branding.timeZone),
      note: "Stored timestamps remain UTC; this zone is display metadata.",
    },
    domain: domain
      ? {
          host: domain.host,
          status: domain.status,
          dnsRecord: `${domain.recordName} TXT "${domain.recordValue}"`,
          checkedAt: domain.checkedAt ?? undefined,
          note: "Verification reads the DNS TXT challenge on the server.",
        }
      : {
          host: "No custom domain",
          status: "unverified",
          dnsRecord: "—",
          note: "Request a domain through the API to receive its DNS challenge.",
        },
    preview: {
      productName,
      courseLabel: terms.course || "Course",
      navLabels: ["Dashboard", terms.course || "Courses", "Live", "Reports"],
      mobileNavLabels: ["Home", "Learning", "Live", "Profile"],
      footerNote: `${productName} · ${membership.tenantName}`,
    },
    savedAt: brandingSavedAt(branding.updatedAt),
    canEdit: state.canEdit,
    domainDisabledReason: "Domain verification runs through the Go API; this screen lists the challenge only.",
    terminologyDisabledReason: "Only the accent can be edited here. Terminology, locale and time zone are read-only.",
    note: "Tenant branding is validated configuration in the Go API, never arbitrary CSS or scripts.",
  };
}

function mapModules(state: TenantModulesDTO, session: SessionVM, membership: MembershipVM): ModulesPayload {
  const modules: ModuleVM[] = state.modules.map((module: TenantModuleDTO) => ({
    id: module.key,
    name: module.name,
    category: module.category,
    description: module.description,
    state: module.state,
    stateLabel: MODULE_STATE_LABEL[module.state],
    dependencies: module.dependencies,
    dependents: module.dependents,
    planRequirement:
      module.source === "core"
        ? "Core module"
        : module.includedInPlan
          ? "Included in the current plan"
          : module.activated
            ? "Add-on activated for this workspace"
            : "Add-on activation required",
    impact: MODULE_IMPACT[module.state],
    historyNote: module.activated ? "Activated for this workspace." : undefined,
  }));
  return {
    scope: scopeFrom(session, membership),
    plan: {
      name: state.plan.name || "No plan assigned",
      included: state.plan.included,
      note: "Plan entitlements and activations are resolved by the Go API; enabling a module never rewrites history.",
    },
    modules,
    summary: {
      enabled: state.summary.enabled,
      available: state.summary.available,
      locked: state.summary.locked,
    },
    activationDisabledReason: state.canManage
      ? ""
      : "Module activation requires organization administration.",
    note: "Disabling a module pauses new activity but keeps purchased access, certificates and exports readable.",
  };
}

function planLimitValueLabel(value: number | null, unit: string): string {
  if (value === null) return "Not published";
  return unit ? `${value} ${unit}` : String(value);
}

function mapPlan(dto: PlatformPlanDTO): PlanVersionVM {
  const effective = dto.effectiveAt ? new Date(dto.effectiveAt) : null;
  return {
    id: dto.id,
    planId: dto.planKey,
    planName: dto.planName,
    version: dto.version,
    versionLabel: `${dto.planName} v${dto.version}`,
    status: dto.status,
    statusLabel: humanize(dto.status),
    effectiveAt: dto.effectiveAt ?? "",
    effectiveLabel: effective ? effective.toLocaleString() : "Not scheduled",
    limits: dto.limits.map((limit) => ({
      key: limit.key,
      label: limit.label || limit.key,
      value: limit.value,
      valueLabel: planLimitValueLabel(limit.value, limit.unit),
    })),
    modules: dto.modules,
    note:
      dto.priceMonthMinor === null
        ? "No price published."
        : `Monthly price ${dto.priceMonthMinor} minor units ${dto.currency}.`,
  };
}

function plansTable(plans: PlanVersionVM[]): TableVM {
  return {
    caption: "Plan versions",
    columns: [
      { key: "plan", label: "Plan", priority: "primary" },
      { key: "version", label: "Version" },
      { key: "status", label: "Status" },
      { key: "effective", label: "Effective", priority: "secondary" },
      { key: "modules", label: "Modules", priority: "meta" },
      { key: "limits", label: "Limits", priority: "meta" },
    ],
    rows: plans.map((plan) => ({
      id: plan.id,
      cells: {
        plan: { text: plan.planName, sub: plan.planId, kind: "strong" },
        version: { text: `v${plan.version}`, kind: "mono" },
        status: {
          text: plan.statusLabel,
          kind: "badge",
          tone: plan.status === "published" ? "success" : plan.status === "draft" ? "info" : "neutral",
        },
        effective: { text: plan.effectiveLabel },
        modules: { text: plan.modules.length ? plan.modules.join(", ") : "None" },
        limits: {
          text: plan.limits.length
            ? plan.limits.map((limit) => `${limit.label}: ${limit.valueLabel}`).join(" · ")
            : "None",
        },
      },
    })),
    total: plans.length,
    page: 1,
    pageSize: Math.max(plans.length, 1),
    emptyTitle: "No plan versions",
    emptyDescription: "Create a draft plan version through the API; no product default exists.",
  };
}

/**
 * The live API does not return platform role claims. The console only builds this
 * payload after an authorized platform read, so the single supported role is
 * assumed; the Go API still enforces every write (ADR-004).
 */
function platformAccess(): PlatformAccessVM {
  return {
    role: "platform_admin",
    roleLabel: "Platform administrator",
    grants: {
      tenantLifecycle: true,
      planPublish: true,
      whiteLabelBuild: false,
      providerVerify: false,
      supportCaseWrite: false,
      supportApproval: false,
    },
  };
}

function mapPlatformPlans(plans: PlatformPlanDTO[]): PlatformPlansPayload {
  const mapped = plans.map(mapPlan);
  const published = mapped.find((plan) => plan.status === "published");
  const draft = mapped.find((plan) => plan.status === "draft");
  const fallback = mapped[0];
  return {
    access: platformAccess(),
    asOf: new Date().toLocaleString(),
    plans: mapped,
    table: plansTable(mapped),
    defaultFromId: (published ?? fallback)?.id ?? "",
    defaultToId: (draft ?? published ?? fallback)?.id ?? "",
    effectiveRule: "Publishing a version applies it to new subscriptions from its effective date; existing tenants keep their version until renewal.",
    publishRequirements: [
      "Only a draft version can be published.",
      "Every module in the version must exist in the catalog and be dependency-closed.",
      "An effective date is required before publishing.",
    ],
    publishDisabledReason: draft
      ? undefined
      : "No draft plan version exists; create one through the Go API before publishing.",
    notes: [
      "Published plan versions are immutable; the database rejects updates to frozen fields.",
      "No tenant is migrated and no entitlement changes retroactively when a version is published.",
    ],
  };
}

function mapPlatformModules(
  modules: PlatformModuleDTO[],
  summary: { enabled: number; available: number; locked: number },
): PlatformModulesPayload {
  const usage = new Map<string, { tenantId: string; tenantName: string; slug: string; moduleKeys: string[] }>();
  for (const definition of modules) {
    for (const tenant of definition.tenants) {
      const existing = usage.get(tenant.ID) ?? {
        tenantId: tenant.ID,
        tenantName: tenant.Name,
        slug: tenant.Slug,
        moduleKeys: [],
      };
      existing.moduleKeys.push(definition.key);
      usage.set(tenant.ID, existing);
    }
  }
  const mapped: PlatformModuleVM[] = modules.map((definition) => ({
    key: definition.key,
    name: definition.name,
    category: definition.category,
    description: definition.description,
    status: definition.status,
    statusLabel: humanize(definition.status),
    dependencies: definition.dependencies,
    dependents: definition.dependents,
    tenantsUsing: definition.tenants.length,
    tenantSlugs: definition.tenants.map((tenant) => tenant.Slug),
    activationImpact: [
      definition.core ? "Core module: every workspace keeps it." : "Enabling adds the module to entitled workspaces.",
      definition.dependents.length
        ? `Disabling is blocked while dependent modules stay enabled: ${definition.dependents.join(", ")}.`
        : "No dependent module blocks deactivation.",
    ],
  }));
  return {
    access: platformAccess(),
    asOf: new Date().toLocaleString(),
    modules: mapped,
    summary,
    tenantUsage: [...usage.values()].sort((a, b) => a.tenantName.localeCompare(b.tenantName)),
    activation: {
      confirmLabel: "Activation is managed per tenant",
      disabledReason: "Module definitions are managed through the Go API; enable modules from the tenant catalog.",
      policy: "The catalog is product configuration; tenant activation is a separate, audited change.",
    },
    dependencyRule: "A module can only be enabled when every dependency is enabled; deactivation is blocked while anything depends on it.",
    notes: ["The catalog starts empty by design: no seed modules or invented product content are shipped."],
  };
}

// ---------------------------------------------------------------------------
// WP04 learning read models
//
// The Go API is the authority for every value below. This adapter only maps the
// documented JSON contract into the reviewed FE view models; it never invents a
// course, offering, roster entry, price or grade. Where the contract has no
// value (for example an offering instructor), the UI is told "—" rather than a
// guess.
// ---------------------------------------------------------------------------

function asLocale(value: string): Locale {
  return value === "id" ? "id" : "en";
}

function visibilityText(value: string): string {
  return value === "tenant" ? "Tenant" : humanize(value);
}

function modeText(value: string): string {
  if (value === "instructor_led") return "Instructor led";
  if (value === "self_paced") return "Self paced";
  return humanize(value);
}

function scheduleText(startAt?: string | null, endAt?: string | null, timezone?: string): string {
  if (!startAt && !endAt) return timezone ? `Self-paced · ${timezone}` : "Self-paced";
  const date = (value?: string | null) => value && timezone ? wallTime(value, timezone).slice(0, 10) : dateOnly(value);
  return `${date(startAt)} → ${date(endAt)}`;
}

/**
 * Convert a `datetime-local` wall time (no offset) into an RFC3339 instant in
 * the offering's IANA timezone. Inputs that already carry an offset are parsed
 * as-is. Invalid wall times and timezones fail without inventing an instant.
 */
function toInstant(value: string, timezone: string): string | undefined {
  const raw = value?.trim();
  if (!raw) return undefined;
  if (/[zZ]$|[+-]\d{2}:\d{2}$/.test(raw)) {
    const parsed = new Date(raw);
    return Number.isNaN(parsed.getTime()) ? raw : parsed.toISOString();
  }
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(raw);
  if (!match) {
    throw new PortError("error", "Enter a valid date and time.");
  }
  const [, year, month, day, hour, minute, second] = match;
  const wall = Date.UTC(
    Number(year),
    Number(month) - 1,
    Number(day),
    Number(hour),
    Number(minute),
    Number(second ?? "0"),
  );
  try {
    let instant = wall;
    for (let i = 0; i < 2; i += 1) {
      instant = wall - zoneOffsetMs(new Date(instant), timezone);
    }
    const result = new Date(instant);
    if (wallTime(result.toISOString(), timezone) !== raw.slice(0, 16)) {
      throw new Error("invalid wall time");
    }
    // A repeated local time at a clock change represents more than one instant.
    // Do not choose one silently. Existing unchanged instants are preserved by
    // the offering update path before conversion reaches this function.
    for (let minutes = -180; minutes <= 180; minutes += 15) {
      if (minutes !== 0 && wallTime(new Date(instant + minutes * 60_000).toISOString(), timezone) === raw.slice(0, 16)) {
        throw new Error("ambiguous wall time");
      }
    }
    return result.toISOString();
  } catch {
    throw new PortError("error", "The date, time or timezone is invalid, ambiguous, or does not exist.");
  }
}

function wallTime(value: string, timezone: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) throw new PortError("error", "The service returned an invalid date.");
  const formatter = new Intl.DateTimeFormat("en-CA", {
    timeZone: timezone, hourCycle: "h23", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
  });
  const parts = formatter.formatToParts(date);
  const part = (name: string) => parts.find((item) => item.type === name)?.value ?? "";
  return `${part("year")}-${part("month")}-${part("day")}T${part("hour")}:${part("minute")}`;
}

function zoneOffsetMs(date: Date, timezone: string): number {
  const formatter = new Intl.DateTimeFormat("en-US", {
    timeZone: timezone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
  const parts = formatter.formatToParts(date);
  const pick = (type: string) => Number(parts.find((part) => part.type === type)?.value ?? "0");
  const asUtc = Date.UTC(
    pick("year"),
    pick("month") - 1,
    pick("day"),
    pick("hour"),
    pick("minute"),
    pick("second"),
  );
  return asUtc - date.getTime();
}

function formatDuration(seconds: number): string {
  if (seconds <= 0) return "—";
  if (seconds < 60) return `${seconds} sec`;
  const minutes = Math.round(seconds / 60);
  return `${minutes} min`;
}

function activeBranchLabel(session: SessionVM, membership: MembershipVM): string {
  const branch = membership.branches.find((item) => item.id === session.activeBranchId);
  return branch ? branch.name : "All permitted branches";
}

const LESSON_KIND_LABEL: Record<string, string> = {
  content: "Lesson",
  quiz: "Quiz",
  assignment: "Assignment",
};

const BLOCK_KIND_LABEL: Record<string, string> = {
  heading: "Heading",
  paragraph: "Paragraph",
  image: "Image",
  video: "Video",
  pdf: "PDF",
  audio: "Audio",
  embed: "Embed",
  quiz: "Quiz",
};

const BLOCK_KIND_NOTE: Record<string, string> = {
  heading: "A section heading; text only.",
  paragraph: "Plain text. No embedded HTML.",
  image: "Uploaded image with alternative text.",
  video: "Uploaded video with captions and a transcript.",
  pdf: "Uploaded document with a text layer.",
  audio: "Uploaded audio with a transcript.",
  embed: "Allowlisted provider only; never arbitrary HTML.",
  quiz: "A reference to a question pool; no answer is exposed here.",
};

const BLOCK_TYPES: BuilderPayload["blockTypes"] = (
  ["heading", "paragraph", "image", "video", "pdf", "audio", "embed", "quiz"] as LessonBlockKind[]
).map((value) => ({
  value,
  label: BLOCK_KIND_LABEL[value] ?? humanize(value),
  note: BLOCK_KIND_NOTE[value] ?? "",
}));

function mapCourseSummary(
  dto: LearningCourseDTO,
  session: SessionVM,
  membership: MembershipVM,
): CourseSummaryVM {
  const version = dto.currentVersion > 0 ? dto.currentVersion : 0;
  return {
    id: dto.id,
    title: dto.title,
    status: dto.status as CourseStatus,
    statusLabel: humanize(dto.status),
    tone: toneFor(dto.status),
    version,
    versionLabel: version > 0 ? `v${version}` : "Unpublished",
    sections: dto.sectionCount,
    lessons: dto.lessonCount,
    owner: dto.ownerName || "—",
    branchLabel: activeBranchLabel(session, membership),
    updatedAt: dateOnly(dto.updatedAt),
    visibility: dto.visibility as CourseVisibility,
    visibilityLabel: visibilityText(dto.visibility),
  };
}

function courseValidation(course: LearningCourseDTO): ChecklistItemVM[] {
  const sections = course.sections ?? [];
  const lessons = sections.flatMap((section) => section.lessons ?? []);
  const contentLessons = lessons.filter((lesson) => lesson.kind === "content");
  const emptyContent = contentLessons.filter((lesson) => (lesson.blocks ?? []).length === 0);
  return [
    {
      id: "objective",
      label: "Learning objective",
      description: course.objective.trim()
        ? "The objective is recorded."
        : "Add an objective before publishing.",
      state: course.objective.trim() ? "done" : "blocked",
    },
    {
      id: "outline",
      label: "Outline",
      description: lessons.length
        ? `${sections.length} section(s), ${lessons.length} lesson(s).`
        : "Add at least one section and lesson.",
      state: lessons.length ? "done" : "blocked",
    },
    {
      id: "blocks",
      label: "Lesson content",
      description: emptyContent.length
        ? `${emptyContent.length} content lesson(s) have no block yet.`
        : contentLessons.length
          ? "Every content lesson has at least one block."
          : "No content lesson yet; add one before publishing.",
      state: emptyContent.length === 0 && contentLessons.length > 0 ? "done" : "blocked",
    },
  ];
}

function mapCourseDetail(
  dto: LearningCourseDTO,
  session: SessionVM,
  membership: MembershipVM,
): CourseDetailVM {
  return {
    id: dto.id,
    title: dto.title,
    objective: dto.objective,
    locale: asLocale(dto.locale),
    visibility: dto.visibility as CourseVisibility,
    visibilityLabel: visibilityText(dto.visibility),
    prerequisite: dto.prerequisite,
    completionRule: dto.completionRule,
    owner: dto.ownerName || "—",
    branchLabel: activeBranchLabel(session, membership),
    status: dto.status as CourseStatus,
    statusLabel: humanize(dto.status),
    tone: toneFor(dto.status),
    lastSavedAt: dateTimeLabel(dto.updatedAt),
    publishedVersion: dto.currentVersion > 0 ? dto.currentVersion : null,
    // The editable draft lives on the course record; its revision is not a
    // version number, so no draft version number is reported here.
    draftVersion: null,
    validation: courseValidation(dto),
  };
}

function mapCourseCatalog(
  dto: LearningCoursesDTO,
  session: SessionVM,
  membership: MembershipVM,
  selectedCourse: LearningCourseDTO | null,
): CourseCatalogPayload {
  const scope = mapLearningScope(dto.scope, session, membership);
  const courses = dto.courses.map((course) => mapCourseSummary(course, session, membership));
  const rows = dto.courses.map((course) => ({
    id: course.id,
    href: `/t/${membership.slug}/learning/courses?id=${course.id}`,
    cells: {
      course: { text: course.title, sub: course.ownerName || "—", kind: "strong" as const },
      status: { text: humanize(course.status), kind: "badge" as const, tone: toneFor(course.status) },
      version: {
        text: course.currentVersion > 0 ? `v${course.currentVersion}` : "—",
        kind: "mono" as const,
      },
      lessons: {
        text: `${course.lessonCount} lessons · ${course.sectionCount} sections`,
        kind: "text" as const,
      },
      branch: { text: activeBranchLabel(session, membership), kind: "text" as const },
      updated: { text: dateOnly(course.updatedAt), kind: "text" as const },
    },
  }));
  return {
    scope,
    courses,
    table: {
      caption: "Courses in scope",
      columns: [
        { key: "course", label: "Course", sortable: true, priority: "primary" },
        { key: "status", label: "Status" },
        { key: "version", label: "Published version" },
        { key: "lessons", label: "Outline" },
        { key: "branch", label: "Branch" },
        { key: "updated", label: "Last saved", priority: "meta" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: Math.max(rows.length, 10),
      emptyTitle: "No courses in this scope",
      emptyDescription:
        "Create a draft or clear the branch filter. Nothing is invented for an empty catalogue.",
    },
    filters: {
      statuses: [
        { value: "all", label: "All statuses" },
        { value: "draft", label: "Draft" },
        { value: "published", label: "Published" },
        { value: "archived", label: "Archived" },
      ],
      branches: [
        { value: "all", label: "All permitted branches" },
        ...membership.branches.map((branch) => ({ value: branch.id, label: branch.name })),
      ],
    },
    selected: selectedCourse ? mapCourseDetail(selectedCourse, session, membership) : null,
    createDisabledReason: scope.grants.author ? undefined : "Your scope is read-only.",
    notices: [],
    notes: [
      "Published versions are immutable; editing always starts from the draft.",
      "The catalogue is scoped to your membership and branch; no tenant cache is shared.",
    ],
  };
}

function mapBuilderBlock(block: LearningBlockDTO): LessonBlockVM {
  const media = block.kind === "image" || block.kind === "video" || block.kind === "pdf" || block.kind === "audio";
  return {
    id: block.id,
    kind: block.kind as LessonBlockKind,
    kindLabel: BLOCK_KIND_LABEL[block.kind] ?? humanize(block.kind),
    title: block.title,
    body: block.body,
    alt: block.alt,
    captions: block.captions,
    sourceStatus: media ? (block.mediaAssetId ? "ready" : "missing") : undefined,
    sourceStatusLabel: media ? (block.mediaAssetId ? "Ready" : "Missing media") : undefined,
    required: block.required,
    note: block.note ?? "",
  };
}

function mapOutlineLesson(lesson: LearningLessonDTO): LessonOutlineVM {
  const blocks = (lesson.blocks ?? []).length;
  const state: LessonOutlineVM["state"] = blocks > 0 ? "ready" : "empty";
  return {
    id: lesson.id,
    title: lesson.title,
    kind:
      lesson.kind === "quiz" || lesson.kind === "assignment"
        ? lesson.kind
        : ("content" as const),
    kindLabel: LESSON_KIND_LABEL[lesson.kind] ?? humanize(lesson.kind),
    required: lesson.required,
    durationLabel: formatDuration(lesson.durationSeconds),
    blocksCount: blocks,
    state,
    stateLabel: state === "ready" ? "Ready" : "Empty",
    tone: state === "ready" ? "success" : "neutral",
  };
}

function mapBuilder(
  detail: LearningCourseDTO,
  scopeDto: LearningScopeDTO,
  session: SessionVM,
  membership: MembershipVM,
  lessonId?: string,
): BuilderPayload {
  const archived = detail.status === "archived";
  const sections: BuilderSectionVM[] = (detail.sections ?? []).map((section) => ({
    id: section.id,
    title: section.title,
    lessons: (section.lessons ?? []).map(mapOutlineLesson),
  }));
  const allLessons = (detail.sections ?? []).flatMap((section) => section.lessons ?? []);
  const seed = (lessonId ? allLessons.find((lesson) => lesson.id === lessonId) : allLessons[0]) ?? null;
  const published = detail.currentVersion > 0 ? detail.currentVersion : null;
  return {
    scope: mapLearningScope(scopeDto, session, membership),
    course: {
      id: detail.id,
      title: detail.title,
      status: detail.status as CourseStatus,
      statusLabel: humanize(detail.status),
      versionLabel: published ? `Draft based on v${published}` : "Draft (unpublished)",
      objective: detail.objective,
      locale: asLocale(detail.locale),
      visibility: detail.visibility as CourseVisibility,
      lastSavedAt: dateTimeLabel(detail.updatedAt),
    },
    draft: {
      baseVersion: published,
      revision: detail.draftRevision,
      // The base version id is always the mutable draft; the server rejects a
      // published base version, so the adapter never sends one.
      baseVersionId: null,
      locked: archived,
      lockedReason: archived
        ? "This course is archived. Archived versions never change."
        : undefined,
      autosaveNote:
        "Autosave writes the draft only. It never publishes and never sends a draft to learners.",
    },
    sections,
    lesson: seed
      ? {
          id: seed.id,
          title: seed.title,
          blocks: (seed.blocks ?? []).map(mapBuilderBlock),
          note: "Alternative text and captions are required before publish. A quiz reference never exposes answers here.",
        }
      : null,
    preview: {
      readOnly: true,
      note: "Preview renders the learner view without answer keys or unpublished grade data.",
    },
    validation: courseValidation(detail),
    blockTypes: BLOCK_TYPES,
    notices: archived
      ? [
          {
            id: "notice_archived",
            tone: "warning" as const,
            title: "Archived course",
            description: "This course is archived and cannot be published until it is restored.",
          },
        ]
      : [],
    notes: ["Every block is validated on publish; preview is read-only."],
  };
}

function mapCourseVersion(dto: LearningVersionDTO, archivedCurrent: boolean): CourseVersionVM {
  const status = (dto.status === "superseded"
    ? "superseded"
    : archivedCurrent
      ? "archived"
      : "published") as CourseVersionStatus;
  return {
    id: dto.id,
    courseId: dto.courseId,
    version: dto.version,
    versionLabel: `v${dto.version}`,
    status,
    statusLabel: humanize(status),
    tone: toneFor(status),
    publishedAt: dto.publishedAt ? dateTimeLabel(dto.publishedAt) : null,
    author: dto.authorName || "—",
    immutable: true,
    changeSummary: dto.changeSummary ?? [],
  };
}

function mapCourseVersions(
  course: LearningCourseDTO,
  versions: LearningVersionDTO[],
  offerings: LearningOfferingDTO[],
  scopeDto: LearningScopeDTO,
  session: SessionVM,
  membership: MembershipVM,
): CourseVersionsPayload {
  const archived = course.status === "archived";
  const published = versions.map((version) =>
    mapCourseVersion(version, archived && version.id === course.currentVersionId),
  );
  // The mutable draft is a real, editable record on the course; the versions
  // table stores only frozen snapshots. It is labelled as a draft so the
  // publish selector can target it, and the server always publishes the current
  // draft rather than a client-supplied id.
  const draft: CourseVersionVM | null = archived
    ? null
    : {
        id: `draft:${course.id}`,
        courseId: course.id,
        version: course.currentVersion + 1,
        versionLabel: `v${course.currentVersion + 1}`,
        status: "draft",
        statusLabel: "Draft",
        tone: "neutral",
        publishedAt: null,
        author: course.ownerName || "—",
        immutable: false,
        changeSummary: ["Unpublished draft changes are saved on the course record."],
      };
  const all = draft ? [draft, ...published] : published;
  const migrationOfferings = offerings.map((offering) => ({
    id: offering.id,
    label: offering.cohort ? `${offering.courseTitle} · ${offering.cohort}` : offering.courseTitle,
    branchLabel: offering.branchId
      ? membership.branches.find((branch) => branch.id === offering.branchId)?.name ??
        activeBranchLabel(session, membership)
      : activeBranchLabel(session, membership),
    learners: offering.enrolled,
    note: "Learners stay on the version they started until the server migration rule is approved.",
  }));
  return {
    scope: mapLearningScope(scopeDto, session, membership),
    course: { id: course.id, title: course.title, statusLabel: humanize(course.status) },
    versions: all,
    migration: {
      offerings: migrationOfferings,
      inProgressLearners: migrationOfferings.reduce((total, offering) => total + offering.learners, 0),
      notes: [
        "Publishing creates a new immutable snapshot; it does not rewrite progress records.",
        "Migration of in-progress learners needs an approved policy and an audit entry.",
      ],
    },
    validation: courseValidation(course),
    publish: {
      requirements: [
        "All required media is ready and authorized",
        "Captions and alternative text are complete",
        "Prerequisite chain is acyclic and visible",
        "Assessment and completion rules are valid",
        "A reason is recorded for the publish action",
      ],
      disabledReason: archived
        ? "Archived courses cannot be published. Restore a draft first."
        : undefined,
      policy:
        "Publishing is explicit and validated. The published version is immutable; a later edit opens a new draft.",
    },
    audit: published.map((version) => ({
      id: `audit_${version.id}`,
      actor: version.author,
      action: `published ${version.versionLabel}`,
      target: course.title,
      at: version.publishedAt ?? "",
      scope: activeBranchLabel(session, membership),
    })),
    notes: [
      "Publish validation is presentation of server checks; the Go API revalidates before freezing a version.",
      "A publish attempt that fails validation leaves the draft unchanged.",
    ],
  };
}

function mapOffering(
  dto: LearningOfferingDTO,
  session: SessionVM,
  membership: MembershipVM,
): OfferingVM {
  const branch = dto.branchId
    ? membership.branches.find((item) => item.id === dto.branchId)
    : undefined;
  return {
    id: dto.id,
    courseId: dto.courseId,
    courseTitle: dto.courseTitle,
    mode: dto.mode,
    modeLabel: modeText(dto.mode),
    cohort: dto.cohort,
    scheduleLabel: scheduleText(dto.startAt, dto.endAt, dto.timezone),
    startAt: dto.startAt ? wallTime(dto.startAt, dto.timezone) : null,
    endAt: dto.endAt ? wallTime(dto.endAt, dto.timezone) : null,
    timezone: dto.timezone,
    capacity: dto.capacity,
    enrolled: dto.enrolled,
    seatsLeft: dto.seatsLeft,
    status: dto.status,
    statusLabel: humanize(dto.status),
    tone: toneFor(dto.status),
    branchLabel: branch ? branch.name : activeBranchLabel(session, membership),
    enrollmentPolicy: dto.enrollmentPolicy,
    access: dto.access === "invite" || dto.access === "open" || dto.access === "paid" ? dto.access : undefined,
    accessDuration: dto.accessDuration,
    rosterHref: `/t/${membership.slug}/learning/offerings/${dto.id}/enrollments`,
  };
}

function mapOfferings(
  dto: LearningOfferingsDTO,
  session: SessionVM,
  membership: MembershipVM,
  selectedId?: string,
): OfferingsPayload {
  const scope = mapLearningScope(dto.scope, session, membership);
  const offerings = dto.offerings.map((offering) => mapOffering(offering, session, membership));
  const selected = offerings.find((offering) => offering.id === selectedId) ?? null;
  if (selectedId && !selected) throw new PortError("not_found", "The offering is no longer available.");
  const rows = offerings.map((offering) => ({
    id: offering.id,
    href: `/t/${membership.slug}/learning/offerings?id=${offering.id}`,
    cells: {
      offering: {
        text: offering.courseTitle,
        sub: offering.cohort ?? "Open cohort",
        kind: "strong" as const,
      },
      mode: { text: offering.modeLabel, kind: "text" as const },
      schedule: { text: offering.scheduleLabel, sub: offering.timezone, kind: "text" as const },
      seats: {
        text: `${offering.enrolled} / ${offering.capacity}`,
        sub: offering.status === "full" ? "Waitlist only" : `${offering.seatsLeft} seats left`,
        kind: "text" as const,
      },
      status: { text: offering.statusLabel, kind: "badge" as const, tone: offering.tone },
      branch: { text: offering.branchLabel, kind: "text" as const },
    },
  }));
  return {
    scope,
    offerings,
    courses: dto.courses,
    selected,
    defaults: {
      enrollmentPolicy: "",
      accessDuration: "",
      timezone: "",
    },
    table: {
      caption: "Offerings in scope",
      columns: [
        { key: "offering", label: "Offering", sortable: true, priority: "primary" },
        { key: "mode", label: "Mode" },
        { key: "schedule", label: "Schedule" },
        { key: "seats", label: "Enrolled", align: "end" },
        { key: "status", label: "Status" },
        { key: "branch", label: "Branch" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: Math.max(rows.length, 10),
      emptyTitle: "No offerings in this scope",
      emptyDescription:
        "Create an offering after the course draft is ready. Empty is shown as empty, not filled with examples.",
    },
    filters: {
      modes: [
        { value: "all", label: "All modes" },
        { value: "instructor_led", label: "Instructor led" },
        { value: "self_paced", label: "Self paced" },
        { value: "cohort", label: "Cohort" },
      ],
      statuses: [
        { value: "all", label: "All statuses" },
        { value: "draft", label: "Draft" },
        { value: "scheduled", label: "Scheduled" },
        { value: "full", label: "Full" },
        { value: "canceled", label: "Canceled" },
      ],
    },
    scheduleNote:
      "Times are stored in UTC and displayed in the offering timezone. Server time is authoritative for enrollment and capacity.",
    savePolicy:
      "Saving an offering never enrolls anyone. Capacity and timezone are validated before a draft is accepted.",
    createDisabledReason: scope.grants.offerings
      ? undefined
      : "Your scope is read-only; managing offerings needs an instructor or administrator grant.",
    notices: [
      {
        id: "notice_offering",
        tone: "info",
        title: "Visibility is not access",
        description:
          "A public listing can describe an offering without granting content access. Enrollment eligibility is checked separately.",
      },
    ],
    notes: [
      "Waitlist order and capacity are enforced by the Go API; the client never promises a seat.",
      "Roster links open the enrollment view for the same offering.",
    ],
  };
}

function mapEnrollment(enrollment: LearningEnrollmentDTO): EnrollmentVM {
  return {
    id: enrollment.id,
    learnerName: enrollment.learnerName || enrollment.learnerEmail,
    learnerEmail: enrollment.learnerEmail,
    state: enrollment.state,
    stateLabel: humanize(enrollment.state),
    tone: toneFor(enrollment.state),
    waitlistPosition: enrollment.waitlistPosition,
    invitedAt: dateTimeLabel(enrollment.invitedAt ?? enrollment.createdAt),
    note: enrollment.note,
  };
}

function mapEnrollments(
  dto: LearningEnrollmentsDTO,
  session: SessionVM,
  membership: MembershipVM,
): EnrollmentsPayload {
  const scope = mapLearningScope(dto.scope, session, membership);
  const offering = mapOffering(dto.offering, session, membership);
  const enrollments = dto.enrollments.map(mapEnrollment);
  const rows = enrollments.map((enrollment) => ({
    id: enrollment.id,
    cells: {
      learner: {
        text: enrollment.learnerName,
        sub: enrollment.learnerEmail,
        kind: "strong" as const,
      },
      state: { text: enrollment.stateLabel, kind: "badge" as const, tone: enrollment.tone },
      waitlist: {
        text: enrollment.waitlistPosition ? `#${enrollment.waitlistPosition}` : "—",
        kind: "text" as const,
      },
      invited: { text: enrollment.invitedAt, kind: "text" as const },
      note: { text: enrollment.note ?? "—", kind: "text" as const },
    },
  }));
  return {
    scope,
    offering: {
      id: offering.id,
      courseTitle: offering.courseTitle,
      cohort: offering.cohort,
      scheduleLabel: offering.scheduleLabel,
      timezone: offering.timezone,
      capacity: offering.capacity,
      branchLabel: offering.branchLabel,
      statusLabel: humanize(dto.offering.status),
    },
    enrollments,
    table: {
      caption: "Enrollments for this offering",
      columns: [
        { key: "learner", label: "Learner", sortable: true, priority: "primary" },
        { key: "state", label: "State" },
        { key: "waitlist", label: "Waitlist", align: "end" },
        { key: "invited", label: "Invited at" },
        { key: "note", label: "Note", priority: "meta" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: Math.max(rows.length, 10),
      emptyTitle: "No enrollments in this offering",
      emptyDescription:
        "Invite an eligible learner or open the waitlist. Existing learners are never replaced by sample rows.",
    },
    counts: dto.counts,
    policies: [
      "Enrollment is atomic: capacity is reserved before a learner is added.",
      "Waitlist order is first confirmed request first; the server assigns the position.",
      "Enrollment changes retain the roster record; the API does not expose an audit trail here.",
      "Expired invitations do not create a membership or an enrollment.",
    ],
    inviteDisabledReason:
      dto.offering.status === "full"
        ? "This offering is full. Add the learner to the waitlist instead of inviting them."
        : dto.offering.status === "canceled"
          ? "Canceled offerings cannot receive invitations."
          : undefined,
    revokePolicy:
      "Add a note to an enrollment change. The API does not expose an audit trail here.",
    notices: [
      {
        id: "notice_roster",
        tone: "info",
        title: "Roster scope",
        description: "This roster shows records returned for the selected offering.",
      },
    ],
    notes: ["Invitations are created by the Go API; the client never fabricates an enrollment."],
  };
}

function learnerCourseStatus(percent: number): Pick<LearnerCourseVM, "status" | "statusLabel" | "tone"> {
  if (percent >= 100) return { status: "completed", statusLabel: "Lessons complete", tone: "success" };
  if (percent > 0) return { status: "in_progress", statusLabel: "In progress", tone: "info" };
  return { status: "not_started", statusLabel: "Not started", tone: "neutral" };
}

function mapLearnerCourses(
  dto: LearnerMyLearningDTO,
  membership: MembershipVM,
): LearnerCourseVM[] {
  const byId = new Map<string, LearningOfferingDTO>();
  for (const offering of [...dto.offerings, ...dto.discovery]) byId.set(offering.id, offering);
  return dto.enrollments
    .filter((enrollment) => enrollment.state === "enrolled")
    .map((enrollment) => {
      const offering = byId.get(enrollment.offeringId);
      const percent = enrollment.progress?.percent ?? 0;
      const status = learnerCourseStatus(percent);
      return {
        id: offering?.courseId ?? enrollment.offeringId,
        title: offering?.courseTitle ?? "Course",
        offeringTitle: offering?.cohort ?? (offering ? modeText(offering.mode) : "Offering"),
        ...status,
        enrolledAt: dateOnly(enrollment.enrolledAt ?? enrollment.createdAt),
        progressPercent: percent,
        gradeLabel: null,
        gradeNote: "Grades appear only after an authorized release.",
        href: `/t/${membership.slug}/learn/offerings/${enrollment.offeringId}`,
      };
    });
}

function mapDiscoveryItem(offering: LearningOfferingDTO, membership: MembershipVM): DiscoveryCourseVM {
  const prerequisite = offering.coursePrerequisite?.trim() || null;
  let state: DiscoveryCourseVM["state"];
  let stateLabel: string;
  let tone: StatusTone;
  let actionLabel: string;
  let disabledReason: string | undefined;
  if (prerequisite) {
    state = "locked";
    stateLabel = "Prerequisite verification unavailable";
    tone = "neutral";
    actionLabel = "Locked";
    disabledReason = "Prerequisite verification is unavailable for this offering.";
  } else if (offering.capacity > 0 && offering.seatsLeft <= 0) {
    state = "full";
    stateLabel = "Full";
    tone = "warning";
    actionLabel = "Join waitlist";
  } else if (offering.enrollmentPolicy === "invite" || offering.enrollmentPolicy === "approval") {
    state = "invitation";
    stateLabel = "Invitation required";
    tone = "warning";
    actionLabel = "View offering";
    disabledReason = "Only an administrator can issue an invitation in this build.";
  } else {
    state = "eligible";
    stateLabel = "Eligible";
    tone = "success";
    actionLabel = "View offering";
  }
  return {
    id: offering.id,
    title: offering.courseTitle,
    summary: offering.courseObjective || "No summary published.",
    visibilityLabel: visibilityText(offering.courseVisibility || "tenant"),
    priceLabel: offering.access === "paid" ? "Paid enrollment required" : "Included",
    state,
    stateLabel,
    tone,
    prerequisite,
    actionLabel,
    href: `/t/${membership.slug}/learn/offerings/${offering.id}`,
    disabledReason,
  };
}

function mapMyLearning(
  dto: LearnerMyLearningDTO,
  session: SessionVM,
  membership: MembershipVM,
): MyLearningPayload {
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    enrolled: mapLearnerCourses(dto, membership),
    discovery: dto.discovery.map((offering) => mapDiscoveryItem(offering, membership)),
    filters: {
      states: [
        { value: "all", label: "All" },
        { value: "in_progress", label: "In progress" },
        { value: "completed", label: "Lessons complete" },
        { value: "not_started", label: "Not started" },
      ],
    },
    notices: [],
    notes: ["A free enrollment is confirmed by the server; no seat is promised by this screen."],
  };
}

function mapLearnerOffering(
  dto: LearnerMyLearningDTO,
  offeringId: string,
  session: SessionVM,
  membership: MembershipVM,
): LearnerOfferingPayload {
  const offering =
    [...dto.offerings, ...dto.discovery].find((item) => item.id === offeringId) ?? null;
  if (!offering) {
    throw new PortError("not_found", "This offering is not available in your workspace.", {
      retryable: false,
    });
  }
  const enrollment = dto.enrollments.find((item) => item.offeringId === offeringId) ?? null;
  let state: LearnerEnrollState;
  let stateLabel: string;
  let tone: StatusTone;
  let disabledReason: string | undefined;
  if (enrollment?.state === "enrolled") {
    state = "enrolled";
    stateLabel = "Enrolled";
    tone = "success";
  } else if (enrollment?.state === "waitlisted") {
    state = "full";
    stateLabel = "Full — waitlist";
    tone = "warning";
  } else if (enrollment?.state === "invited") {
    state = "invitation_required";
    stateLabel = "Invitation required";
    tone = "warning";
    disabledReason = "An invitation is required before this offering can be joined.";
  } else if (offering.coursePrerequisite?.trim()) {
    state = "denied";
    stateLabel = "Prerequisite verification unavailable";
    tone = "neutral";
    disabledReason = "Prerequisite verification is unavailable for this offering.";
  } else if (offering.capacity > 0 && offering.seatsLeft <= 0) {
    state = "full";
    stateLabel = "Full — waitlist";
    tone = "warning";
  } else if (offering.enrollmentPolicy === "invite" || offering.enrollmentPolicy === "approval") {
    state = "invitation_required";
    stateLabel = "Invitation required";
    tone = "warning";
    disabledReason = "An invitation is required before this offering can be joined.";
  } else {
    state = "not_enrolled";
    stateLabel = "Not enrolled";
    tone = "neutral";
  }
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    course: {
      id: offering.courseId,
      title: offering.courseTitle,
      summary: offering.courseObjective || "No summary published.",
      // The offering contract carries no instructor assignment yet.
      instructor: "—",
      modeLabel: modeText(offering.mode),
      scheduleLabel: scheduleText(offering.startAt, offering.endAt, offering.timezone),
      durationLabel:
        offering.startAt && offering.endAt
          ? `${Math.max(1, Math.round((new Date(offering.endAt).getTime() - new Date(offering.startAt).getTime()) / (7 * 86400000)))} week(s)`
          : "Self-paced",
      capacity: offering.capacity,
      enrolled: offering.enrolled,
      accessDuration: offering.accessDuration || "—",
      priceLabel: offering.access === "paid" ? "Paid enrollment required" : "Included",
      visibilityLabel: visibilityText(offering.courseVisibility || "tenant"),
      refundPolicy:
        offering.access === "paid"
          ? "Payment and refunds are handled at checkout, which is not enabled in this build."
          : "No payment is collected for this offering.",
      outcomes: offering.courseObjective ? [offering.courseObjective] : [],
    },
    state,
    stateLabel,
    tone,
    enroll: {
      disabledReason,
      requirements: [
        "Verified membership",
        "Seat available at confirmation",
        ...(offering.enrollmentPolicy === "invite" || offering.enrollmentPolicy === "approval"
          ? ["Invitation from an administrator"]
          : []),
      ],
      policy: "Enrollment is confirmed by the server. No confirmation is fabricated here.",
      waitlistPosition: enrollment?.waitlistPosition ?? null,
      confirmLabel: state === "enrolled" ? "Open course" : state === "full" ? "Join waitlist" : "Enroll",
    },
    notices: [],
    notes: ["Price and visibility are different concerns; an included private course can still require an invitation."],
  };
}

function mapPlayerBlock(block: LearningBlockDTO & { sourceStatus?: string }): PlayerBlockVM {
  const media = block.kind === "image" || block.kind === "video" || block.kind === "pdf" || block.kind === "audio";
  return {
    id: block.id,
    kind: block.kind as LessonBlockKind,
    kindLabel: BLOCK_KIND_LABEL[block.kind] ?? humanize(block.kind),
    title: block.title,
    body: block.body,
    captions: block.captions,
    sourceStatusLabel: media && block.sourceStatus ? humanize(block.sourceStatus) : undefined,
    required: block.required,
    note: block.note ?? "",
  };
}

function mapPlayer(
  dto: LearnerPlayerDTO,
  session: SessionVM,
  membership: MembershipVM,
): LessonPlayerPayload {
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    offering: {
      id: dto.offering.id,
      courseTitle: dto.offering.courseTitle,
      scheduleLabel: scheduleText(dto.offering.startAt, dto.offering.endAt, dto.offering.timezone),
      instructor: dto.offering.instructor || "—",
    },
    lesson: {
      id: dto.lesson.id,
      title: dto.lesson.title,
      blocks: (dto.lesson.blocks ?? []).map(mapPlayerBlock),
      note: dto.lesson.note,
    },
    outline: (dto.outline ?? []).map((item) => {
      const blocks = item.blocks ?? 0;
      const state: LessonOutlineVM["state"] = blocks > 0 ? "ready" : "empty";
      return {
        id: item.id,
        title: item.title,
        kind:
          item.kind === "quiz" || item.kind === "assignment"
            ? item.kind
            : ("content" as const),
        kindLabel: LESSON_KIND_LABEL[item.kind] ?? humanize(item.kind),
        required: item.required,
        durationLabel: formatDuration(item.durationSeconds),
        blocksCount: blocks,
        state,
        stateLabel: state === "ready" ? (item.completed ? "Completed" : "Ready") : "Empty",
        tone: state === "ready" ? (item.completed ? "success" : "info") : "neutral",
      };
    }),
    progress: dto.progress,
    offline: {
      lastSyncedAt: "",
      pendingCompletion: false,
      message:
        "Progress is written to the server. This build has no offline queue, so nothing is held as a pending completion.",
    },
    ai: {
      contextLabel: `${dto.course.title} · ${dto.lesson.title}`,
      quotaLabel: dto.ai.state === "available" ? "Available" : "Unavailable",
      sources: [],
      state: dto.ai.state === "available" ? "available" : "restricted",
      restrictionReason: dto.ai.restrictionReason,
      policy: dto.ai.policy || "AI never changes grades, billing or permissions.",
      feedbackEnabled: false,
    },
    policies: [
      "Practice content never includes an answer key.",
      "Completion requires a server confirmation.",
    ],
    notices: [],
    notes: ["The AI shell never sends a message on its own and never changes progress."],
  };
}

function mapLearnerProgress(
  dto: LearnerMyLearningDTO,
  session: SessionVM,
  membership: MembershipVM,
): LearnerProgressPayload {
  const byId = new Map<string, LearningOfferingDTO>();
  for (const offering of [...dto.offerings, ...dto.discovery]) byId.set(offering.id, offering);
  const courses = dto.enrollments
    .filter((enrollment) => enrollment.state === "enrolled")
    .map((enrollment) => {
      const offering = byId.get(enrollment.offeringId);
      const progress = enrollment.progress;
      const percent = progress?.percent ?? 0;
      const status = learnerCourseStatus(percent);
      return {
        id: offering?.courseId ?? enrollment.offeringId,
        title: offering?.courseTitle ?? "Course",
        progressPercent: percent,
        completedLessons: progress?.completed ?? 0,
        totalLessons: progress?.total ?? 0,
        statusLabel: status.statusLabel,
        tone: status.tone,
        gradeLabel: null,
        gradeNote: "Grades appear only after an authorized release.",
        certificateState: "pending" as const,
        certificateLabel: "Eligibility not verified",
      };
    });
  const completed = courses.filter((course) => course.statusLabel === "Lessons complete").length;
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    summary: {
      courses: courses.length,
      completed,
      inProgress: courses.filter((course) => course.statusLabel === "In progress").length,
      // Certificates are a later work package; none is issued by this build.
      certificates: 0,
    },
    courses,
    emptyNote: "No learning activity in this workspace yet.",
    notices: [],
    notes: ["Only published grades appear. A withheld grade is not shown as zero."],
  };
}

// ---------------------------------------------------------------------------
// WP05: assessment authoring, evaluation, gradebook, learner exams and CBT
// ---------------------------------------------------------------------------

const QUESTION_TYPE_LABEL: Record<string, string> = {
  single_choice: "Single choice",
  multiple_choice: "Multiple choice",
  true_false: "True / false",
  short_answer: "Short answer",
  essay: "Essay",
};

function questionTypeOf(kind: string): QuestionType {
  if (kind === "multiple_choice") return "multi_choice";
  if (kind === "short_answer" || kind === "essay") return "short_answer";
  return "single_choice";
}

function difficultyOf(value: string): QuestionDifficulty {
  return value === "easy" || value === "hard" ? value : "medium";
}

function mapQuestion(
  q: AssessmentQuestionDTO,
  session: SessionVM,
  membership: MembershipVM,
): QuestionVM {
  const key = [...(q.correctOptions ?? []), ...(q.acceptableAnswers ?? [])];
  return {
    id: q.id,
    type: questionTypeOf(q.kind),
    typeLabel: QUESTION_TYPE_LABEL[q.kind] ?? humanize(q.kind),
    subject: q.subject || "—",
    difficulty: difficultyOf(q.difficulty),
    difficultyLabel: humanize(q.difficulty || "medium"),
    usageLabel: `${q.poolIds.length} ${q.poolIds.length === 1 ? "pool" : "pools"}`,
    usageCount: q.poolIds.length,
    prompt: q.prompt,
    answer: key.length > 0 ? key.join(", ") : null,
    // This screen is authoring-only; the server never returns the bank to a learner.
    answerVisible: true,
    points: q.points,
    poolIds: q.poolIds,
    branchLabel: activeBranchLabel(session, membership),
  };
}

function mapPool(p: AssessmentPoolDTO): QuestionPoolVM {
  return {
    id: p.id,
    label: p.title,
    subject: "—",
    questionCount: p.questionCount,
    note: `${p.approvedCount} approved${p.description ? ` · ${p.description}` : ""}`,
  };
}

function mapQuestionBank(
  dto: QuestionBankDTO,
  session: SessionVM,
  membership: MembershipVM,
): QuestionBankPayload {
  const questions = dto.questions.map((q) => mapQuestion(q, session, membership));
  const rows: RowVM[] = questions.map((q) => ({
    id: q.id,
    cells: {
      prompt: { text: q.prompt, sub: q.subject, kind: "strong" },
      type: { text: q.typeLabel, kind: "badge" },
      difficulty: { text: q.difficultyLabel, kind: "badge", tone: q.difficulty === "hard" ? "warning" : "neutral" },
      points: { text: `${q.points}`, kind: "mono" },
      usage: { text: q.usageLabel, kind: "text" },
    },
  }));
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    questions,
    table: tableOf(
      "Question bank",
      [
        { key: "prompt", label: "Prompt", priority: "primary" },
        { key: "type", label: "Type" },
        { key: "difficulty", label: "Difficulty" },
        { key: "points", label: "Points", align: "end" },
        { key: "usage", label: "Used in" },
      ],
      rows,
      "No questions yet",
      "Create a question or import a reviewed CSV to start the bank.",
    ),
    selected: questions[0] ?? null,
    pools: dto.pools.map(mapPool),
    importPreview: { fileName: "", columns: [], rows: [], issues: [], summary: { valid: 0, warnings: 0, errors: 0 } },
    importDisabledReason: "CSV import is not enabled in this build; questions are created through the reviewed API.",
    answerPolicy: "The answer key is visible to authors only and never to a learner during an attempt.",
    emptyPoolNote: "A pool needs approved questions before an assessment can be published.",
    notices: [],
    notes: ["Changing a question after publication does not rewrite a live assessment until its rules are re-published."],
  };
}

const RELEASE_LABEL: Record<string, string> = {
  immediate: "Immediate",
  after_close: "After close",
  manual: "Manual release",
};

function asRelease(value: string): ResultRelease {
  return value === "immediate" || value === "after_close" ? value : "manual";
}

function mapAssessmentSummary(a: AssessmentDTO): AssessmentSummaryVM {
  return {
    id: a.id,
    title: a.title,
    courseTitle: a.courseTitle,
    attempts: a.attemptsAllowed,
    timeLimitMinutes: a.timeLimitMinutes,
    poolSize: a.poolSize,
    questionCount: a.questionCount,
    passScore: a.passScore,
    totalPoints: a.totalPoints,
    release: asRelease(a.release),
    releaseLabel: RELEASE_LABEL[asRelease(a.release)] ?? humanize(a.release),
    status: a.status === "published" ? "published" : "draft",
    statusLabel: humanize(a.status),
    tone: toneFor(a.status),
  };
}

function mapAssessments(
  list: AssessmentListDTO,
  pools: AssessmentPoolsDTO,
  selected: AssessmentDTO | null,
  session: SessionVM,
  membership: MembershipVM,
): AssessmentsPayload {
  const assessments = list.assessments.map(mapAssessmentSummary);
  const chosen = selected ?? list.assessments[0] ?? null;
  const poolOptions = pools.pools.map((p) => ({ value: p.id, label: p.title, size: p.approvedCount }));
  const rows: RowVM[] = assessments.map((a) => ({
    id: a.id,
    cells: {
      title: { text: a.title, sub: a.courseTitle, kind: "strong" },
      status: { text: a.statusLabel, kind: "badge", tone: a.tone },
      questions: { text: `${a.questionCount} / ${a.poolSize}`, kind: "mono" },
      points: { text: `${a.totalPoints}`, kind: "mono" },
      release: { text: a.releaseLabel, kind: "text" },
    },
  }));
  const validation: ChecklistItemVM[] = chosen
    ? [
        {
          id: "pool",
          label: "Question pool selected",
          description: chosen.poolId ? "The assessment draws from a reviewed pool." : "Choose a pool before publishing.",
          state: chosen.poolId ? "done" : "blocked",
        },
        {
          id: "questions",
          label: "Enough approved questions",
          description: `${chosen.approvedCount} approved; ${chosen.questionCount} required.`,
          state: chosen.approvedCount >= chosen.questionCount ? "done" : "pending",
        },
        {
          id: "points",
          label: "Total points derived",
          description: chosen.totalPoints > 0 ? `${chosen.totalPoints} points are available.` : "Approve questions to derive points.",
          state: chosen.totalPoints > 0 ? "done" : "pending",
        },
        {
          id: "publish",
          label: "Rules published",
          description: chosen.status === "published" ? "Published rules are immutable." : "Publishing freezes the rules for this assessment.",
          state: chosen.status === "published" ? "done" : "pending",
        },
      ]
    : [];
  return {
    scope: mapLearningScope(list.scope, session, membership),
    assessments,
    table: tableOf(
      "Assessments",
      [
        { key: "title", label: "Assessment", priority: "primary" },
        { key: "status", label: "Status" },
        { key: "questions", label: "Questions" },
        { key: "points", label: "Points", align: "end" },
        { key: "release", label: "Release" },
      ],
      rows,
      "No assessments yet",
      "Create an assessment from an approved pool.",
    ),
    selected: chosen
      ? {
          id: chosen.id,
          title: chosen.title,
          rules: {
            attempts: chosen.attemptsAllowed,
            attemptsOptions: [1, 2, 3, 5],
            timeLimitMinutes: chosen.timeLimitMinutes,
            poolId: chosen.poolId ?? "",
            poolOptions,
            questionCount: chosen.questionCount,
            randomize: chosen.randomize,
            passScore: chosen.passScore,
            totalPoints: chosen.totalPoints,
            release: asRelease(chosen.release),
            releaseOptions: (["immediate", "after_close", "manual"] as ResultRelease[]).map((value) => ({
              value,
              label: RELEASE_LABEL[value] ?? humanize(value),
              note:
                value === "immediate"
                  ? "The score is released as soon as it is graded."
                  : value === "after_close"
                    ? "Scores are released when the attempt window closes."
                    : "Staff release scores explicitly.",
            })),
            allowedResources: chosen.allowedResources,
            aiRestriction: chosen.aiRestriction,
          },
          validation,
          preview: {
            questionCount: chosen.questionCount,
            answersShown: false,
            note: "The learner preview never includes the answer key.",
          },
        }
      : null,
    policy: "Published rules are immutable. A change creates a new revision rather than editing live assessment rules.",
    notices: [],
    notes: ["Pass score is a percentage of total points, not a raw point count."],
  };
}

function mapAssignmentSummary(a: AssignmentDTO): AssignmentSummaryVM {
  const status: AssignmentStatus = a.status === "open" || a.status === "closed" ? a.status : "draft";
  return {
    id: a.id,
    title: a.title,
    courseTitle: a.courseTitle,
    status,
    statusLabel: humanize(status),
    tone: toneFor(status),
    dueAt: a.dueAt ?? "",
    timezone: a.timezone,
    submitted: a.submitted,
    graded: a.graded,
  };
}

function mapAssignmentEditor(a: AssignmentDTO): AssignmentEditorVM {
  const weightsTotal = a.rubric.reduce((sum, row) => sum + row.weight, 0);
  return {
    id: a.id,
    title: a.title,
    courseId: a.courseId,
    instructions: a.instructions,
    status: a.status === "open" || a.status === "closed" ? a.status : "draft",
    dueAt: a.dueAt ?? "",
    timezone: a.timezone,
    latePolicy: a.latePolicy,
    feedbackMode: a.feedbackMode,
    rubric: a.rubric.map((row, index) => ({
      id: row.id || `rubric-${index}`,
      criterion: row.criterion,
      weight: row.weight,
      levels: row.levels.map((level) => ({ label: level.label, descriptor: level.descriptor })),
    })),
    weightsTotal,
    weightsValid: Math.round(weightsTotal) === 100,
  };
}

function mapAssignments(
  list: AssignmentListDTO,
  selected: AssignmentDTO | null,
  session: SessionVM,
  membership: MembershipVM,
): AssignmentsPayload {
  const assignments = list.assignments.map(mapAssignmentSummary);
  const rows: RowVM[] = assignments.map((a) => ({
    id: a.id,
    href: `/t/${membership.slug}/learning/assignments?id=${encodeURIComponent(a.id)}`,
    cells: {
      title: { text: a.title, sub: a.courseTitle, kind: "strong" },
      status: { text: a.statusLabel, kind: "badge", tone: a.tone },
      due: { text: a.dueAt ? dateTimeLabel(a.dueAt) : "No deadline", kind: "text" },
      submitted: { text: `${a.submitted}`, kind: "mono" },
      graded: { text: `${a.graded}`, kind: "mono" },
    },
  }));
  return {
    scope: mapLearningScope(list.scope, session, membership),
    assignments,
    table: tableOf(
      "Assignments",
      [
        { key: "title", label: "Assignment", priority: "primary" },
        { key: "status", label: "Status" },
        { key: "due", label: "Due" },
        { key: "submitted", label: "Submitted", align: "end" },
        { key: "graded", label: "Graded", align: "end" },
      ],
      rows,
      "No assignments yet",
      "Create an assignment with a rubric and deadline.",
    ),
    editor: selected ? mapAssignmentEditor(selected) : null,
    statuses: [
      { value: "draft", label: "Draft", note: "Not visible to learners." },
      { value: "open", label: "Open", note: "Learners can submit." },
      { value: "closed", label: "Closed", note: "Submissions stop; grading continues." },
    ],
    policy: "Rubric weights must total 100 before an assignment can be opened.",
    notices: [],
    notes: ["Changing a recorded grade requires a reason that is kept on the submission."],
  };
}

function evalStatusOf(attempt: AttemptDTO): EvaluationStatus {
  if (attempt.state === "graded") return "graded";
  if (attempt.state === "submitted") return "ungraded";
  return "in_review";
}

function evalTone(status: EvaluationStatus): StatusTone {
  return status === "graded" ? "success" : status === "in_review" ? "info" : "warning";
}

function mapEvaluationItem(
  item: EvaluationItemDTO,
  session: SessionVM,
  membership: MembershipVM,
): EvaluationItemVM {
  const status = evalStatusOf(item.attempt);
  return {
    id: item.attempt.id,
    attemptId: item.attempt.id,
    learnerName: item.learnerName,
    courseTitle: item.courseTitle,
    assessmentTitle: item.assessmentTitle,
    submittedAt: item.attempt.submittedAt ?? item.attempt.startedAt,
    status,
    statusLabel: humanize(status),
    tone: evalTone(status),
    incidentFlag: item.attempt.incidentFlag,
    scoreLabel: status === "graded" ? `${item.attempt.totalScore} pts` : null,
    branchLabel: activeBranchLabel(session, membership),
  };
}

function mapEvaluationAnswer(a: AttemptAnswerDTO): EvaluationAnswerVM {
  const objective =
    a.kind === "single_choice" || a.kind === "multiple_choice" || a.kind === "true_false" || a.kind === "numeric";
  const flag: EvaluationAnswerVM["flag"] = a.flagged ? "incident" : objective ? "objective" : "manual";
  return {
    id: a.id,
    questionId: a.questionId,
    prompt: a.prompt,
    answer: a.answer.length > 0 ? a.answer.join(", ") : "—",
    correctAnswer: a.correctAnswer && a.correctAnswer.length > 0 ? a.correctAnswer.join(", ") : "—",
    points: a.maxPoints,
    awarded: a.awarded ?? null,
    flag,
    flagLabel: humanize(flag),
  };
}

function mapEvaluation(
  list: EvaluationListDTO,
  detail: EvaluationDetailDTO | null,
  session: SessionVM,
  membership: MembershipVM,
): EvaluationPayload {
  const queue = list.items.map((item) => mapEvaluationItem(item, session, membership));
  const role = (list.scope.role || membership.roles[0]) as RoleKey;
  const canGrade = role === "owner" || role === "admin" || role === "instructor" || role === "evaluator";
  const rows: RowVM[] = queue.map((item) => ({
    id: item.id,
    cells: {
      learner: { text: item.learnerName, sub: item.assessmentTitle, kind: "strong" },
      course: { text: item.courseTitle, kind: "text" },
      submitted: { text: dateTimeLabel(item.submittedAt), kind: "text" },
      status: { text: item.statusLabel, kind: "badge", tone: item.tone },
      score: { text: item.scoreLabel ?? "—", kind: "mono" },
    },
  }));
  const attached: EvaluationDetailVM | null = detail
    ? {
        id: detail.item.attempt.id,
        attemptId: detail.item.attempt.id,
        learnerName: detail.item.learnerName,
        courseTitle: detail.item.courseTitle,
        assessmentTitle: detail.item.assessmentTitle,
        submittedAt: detail.item.attempt.submittedAt ?? detail.item.attempt.startedAt,
        status: evalStatusOf(detail.item.attempt),
        statusLabel: humanize(evalStatusOf(detail.item.attempt)),
        incident: detail.item.attempt.incidentFlag
          ? {
              label: "Incident recorded",
              detail: "A non-biometric exam signal is attached to this attempt.",
              href: "/exams",
              tone: "warning",
            }
          : null,
        answers: detail.answers.map(mapEvaluationAnswer),
        rubric: [],
        feedbackDraft: detail.feedback,
        totalPoints: detail.totalPoints,
        gradeChangeReasonRequired:
          detail.gradeChanged || evalStatusOf(detail.item.attempt) !== "ungraded",
        reviewPolicy:
          "Changing a recorded grade requires a reason. Each revision is appended to the grade history.",
      }
    : null;
  return {
    scope: mapLearningScope(list.scope, session, membership),
    queue,
    table: tableOf(
      "Evaluation queue",
      [
        { key: "learner", label: "Learner", priority: "primary" },
        { key: "course", label: "Course" },
        { key: "submitted", label: "Submitted" },
        { key: "status", label: "Status" },
        { key: "score", label: "Score", align: "end" },
      ],
      rows,
      "Nothing to evaluate",
      "Submitted attempts appear here once a learner turns them in.",
    ),
    detail: attached,
    filters: { statuses: ["ungraded", "in_review", "graded"].map((value) => ({ value, label: humanize(value) })) },
    counts: {
      ungraded: queue.filter((item) => item.status === "ungraded").length,
      inReview: queue.filter((item) => item.status === "in_review").length,
      graded: queue.filter((item) => item.status === "graded").length,
      incidents: queue.filter((item) => item.incidentFlag).length,
    },
    policies: [
      "The answer key is available to graders only.",
      "A published grade can be revised only with a recorded reason.",
    ],
    gradeDisabledReason: canGrade ? undefined : "Your role can review but not score submissions.",
    notices: [],
    notes: ["Objective questions are auto-scored; manual questions need a grader."],
  };
}

const GRADE_CELL_LABEL: Record<GradeCellState, string> = {
  not_submitted: "Not submitted",
  submitted: "Awaiting release",
  graded: "Graded",
  published: "Published",
  revised: "Revised",
  withheld: "Withheld",
};

const GRADE_CELL_TONE: Record<GradeCellState, StatusTone> = {
  not_submitted: "neutral",
  submitted: "info",
  graded: "accent",
  published: "success",
  revised: "warning",
  withheld: "danger",
};

function asCellState(value: string): GradeCellState {
  switch (value) {
    case "submitted":
    case "graded":
    case "published":
    case "revised":
    case "withheld":
    case "not_submitted":
      return value;
    default:
      return "not_submitted";
  }
}

function mapGradebook(
  dto: GradebookDTO,
  session: SessionVM,
  membership: MembershipVM,
): GradebookPayload {
  const assessments = dto.assessments.map((a) => ({ id: a.id, title: a.title, maxPoints: a.totalPoints }));
  const rows: GradeRowVM[] = dto.rows.map((row) => {
    const cells: Record<string, GradeCellVM> = {};
    for (const [assessmentId, cell] of Object.entries(row.cells)) {
      const state = asCellState(cell.state);
      cells[assessmentId] = {
        state,
        stateLabel: GRADE_CELL_LABEL[state],
        tone: GRADE_CELL_TONE[state],
        scoreLabel: typeof cell.score === "number" ? `${cell.score}` : null,
      };
    }
    return {
      id: row.learnerUserId,
      learnerName: row.learnerName,
      learnerEmail: row.learnerEmail,
      branchLabel: activeBranchLabel(session, membership),
      cells,
    };
  });
  const allCells = rows.flatMap((row) => Object.values(row.cells));
  const history: TimelineEventVM[] = dto.history.map((rev) => ({
    id: rev.id,
    actor: "Staff",
    action: "Grade revised",
    target: rev.learnerUserId,
    at: rev.at,
    reason: rev.reason,
    scope: `Score ${rev.previousScore} → ${rev.newScore}`,
  }));
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    assessments,
    rows,
    table: tableOf(
      "Gradebook",
      [
        { key: "learner", label: "Learner", priority: "primary" },
        ...assessments.map((a) => ({ key: a.id, label: a.title, align: "end" as const })),
      ],
      rows.map((row) => ({
        id: row.id,
        cells: {
          learner: { text: row.learnerName, sub: row.learnerEmail, kind: "strong" },
          ...Object.fromEntries(
            assessments.map((a) => {
              const cell = row.cells[a.id];
              return [
                a.id,
                {
                  text: cell?.scoreLabel ?? cell?.stateLabel ?? "—",
                  kind: "mono" as const,
                  tone: cell?.tone ?? "neutral",
                },
              ];
            }),
          ),
        },
      })),
      "No grades yet",
      "Grades appear after an attempt is submitted.",
    ),
    summary: {
      graded: allCells.filter((cell) => cell.state === "graded").length,
      published: allCells.filter((cell) => cell.state === "published").length,
      withheld: allCells.filter((cell) => cell.state === "withheld").length,
      unpublished: allCells.filter((cell) => cell.state === "submitted" || cell.state === "not_submitted").length,
    },
    publish: {
      requirements: [
        "Only graded attempts can be released.",
        "A release reason is recorded for every learner.",
      ],
      reasonRequired: true,
      policy: "A released grade can be revised, but every change needs a reason and stays in the history.",
    },
    history,
    incidents: [],
    statusLegend: (Object.keys(GRADE_CELL_LABEL) as GradeCellState[]).map((state) => ({
      state,
      label: GRADE_CELL_LABEL[state],
      meaning:
        state === "withheld"
          ? "The grade is held back and never shown as zero."
          : state === "published"
            ? "The learner can see this grade."
            : state === "graded"
              ? "Recorded but not released."
              : state === "submitted"
                ? "Waiting for evaluation or release."
                : state === "revised"
                  ? "Changed after release with a recorded reason."
                  : "No attempt has been submitted.",
      tone: GRADE_CELL_TONE[state],
    })),
    notes: ["A withheld grade is not the same as a zero and is never shown as one."],
  };
}

function attemptStateOf(state: string | undefined): AttemptState {
  switch (state) {
    case "in_progress":
      return "in_progress";
    case "submitted":
    case "graded":
    case "released":
    case "withheld":
      return "submitted";
    case "expired":
      return "expired";
    default:
      return "not_started";
  }
}

function mapLearnerAttempt(dto: LearnerAttemptDTO, session: SessionVM, membership: MembershipVM): LearnerAttemptPayload {
  const attempt = dto.attempt;
  const state = attemptStateOf(attempt?.state);
  const questions: AttemptQuestionVM[] = dto.paper.map((answer, index) => ({
    id: answer.questionId,
    number: index + 1,
    prompt: answer.prompt,
    typeLabel: QUESTION_TYPE_LABEL[answer.kind] ?? humanize(answer.kind),
    options: answer.options.map((option) => ({ value: option.id, label: option.label })),
    points: answer.maxPoints,
    answered: answer.answer.length > 0,
    flagged: answer.flagged,
    savedValues: answer.answer,
    kind: answer.kind,
  }));
  const answered = questions.filter((question) => question.answered).length;
  const flagged = questions.filter((question) => question.flagged).length;
  const assessment = dto.assessment;
  const instructions = assessment.allowedResources.length > 0
    ? `Allowed resources: ${assessment.allowedResources.join(", ")}. ${assessment.aiRestriction}`
    : assessment.aiRestriction || "No additional instructions were recorded.";
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    assessment: {
      id: assessment.id,
      title: assessment.title,
      courseTitle: assessment.courseTitle,
      instructions,
      questionCount: assessment.questionCount,
      timeLimitMinutes: assessment.timeLimitMinutes,
      attemptsAllowed: assessment.attemptsAllowed,
      allowedResources: assessment.allowedResources,
      aiRestriction: assessment.aiRestriction,
      serverTimeNote: "The timer is authoritative on the server; reloading does not add time.",
    },
    state,
    stateLabel: state === "not_started" ? "Not started" : humanize(state),
    tone: state === "expired" ? "danger" : state === "submitted" ? "success" : "info",
    timer: {
      label: dto.secondsRemaining > 0 ? formatDuration(dto.secondsRemaining) : "No active timer",
      secondsRemaining: dto.secondsRemaining,
      authoritativeNote: "Deadline and remaining time come from the server clock.",
    },
    attemptId: attempt?.id,
    autosavedAt: attempt?.autosavedAt ?? null,
    questions,
    review:
      state === "in_progress"
        ? {
            answered,
            unanswered: questions.length - answered,
            flagged,
            items: questions.map((question) => ({
              id: question.id,
              label: `Question ${question.number}`,
              state: question.flagged ? "flagged" : question.answered ? "answered" : "unanswered",
            })),
          }
        : null,
    submitPolicy: "Submitting is final; a submitted attempt cannot be edited.",
    notices: [],
    notes: ["Save your answers before reloading. Unsaved changes are lost."],
  };
}

function mapLearnerResult(dto: LearnerResultDTO, session: SessionVM, membership: MembershipVM): LearnerResultPayload {
  const state: LearnerResultState =
    dto.state === "released" ? "released" : dto.state === "withheld" ? "withheld" : "pending";
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    assessment: { id: dto.assessment.id, title: dto.assessment.title, courseTitle: dto.assessment.courseTitle },
    state,
    stateLabel: humanize(state),
    tone: state === "released" ? "success" : state === "withheld" ? "warning" : "neutral",
    scoreLabel: state === "released" ? `${dto.attempt.totalScore} / ${dto.assessment.totalPoints}` : null,
    scoreNote:
      state === "released"
        ? "The score shown is the released score."
        : "A withheld or pending score is not shown as zero.",
    releasePolicy: `Release mode: ${RELEASE_LABEL[asRelease(dto.assessment.release)]}.`,
    questions: dto.answers.map((answer) => ({
      id: answer.id,
      prompt: answer.prompt,
      answer: answer.answer.length > 0 ? answer.answer.join(", ") : "—",
      correctAnswer:
        state === "released" && answer.correctAnswer && answer.correctAnswer.length > 0
          ? answer.correctAnswer.join(", ")
          : null,
      points: answer.maxPoints,
      awarded: state === "released" ? (answer.awarded ?? null) : null,
      feedback: state === "released" ? answer.feedback : "",
    })),
    history: dto.history.map((attempt) => ({
      attempt: attempt.attemptNumber,
      submittedAt: attempt.submittedAt ?? attempt.startedAt,
      scoreLabel: attempt.releasedAt ? `${attempt.totalScore}` : null,
      stateLabel: humanize(attempt.state),
    })),
    notices: [],
    notes: ["The answer key is revealed only after the score is released."],
  };
}

function mapLearnerAssignment(
  dto: LearnerAssignmentDTO,
  session: SessionVM,
  membership: MembershipVM,
): LearnerAssignmentPayload {
  const submission = dto.submission;
  const state: LearnerAssignmentState =
    submission?.state === "submitted" ||
    submission?.state === "returned" ||
    submission?.state === "resubmitted" ||
    submission?.state === "late"
      ? submission.state
      : "draft";
  const assignment = dto.assignment;
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    assignment: {
      id: assignment.id,
      title: assignment.title,
      courseTitle: assignment.courseTitle,
      prompt: assignment.instructions,
      deadline: assignment.dueAt ?? "",
      timezone: assignment.timezone,
      rubric: assignment.rubric.map((row, index) => ({
        id: row.id || `rubric-${index}`,
        criterion: row.criterion,
        weight: row.weight,
        levels: row.levels.map((level) => ({ label: level.label, descriptor: level.descriptor })),
      })),
      fileRules: ["File uploads are not enabled in this build; submit written text instead."],
      feedback: submission?.gradeFeedback ?? null,
      gradeLabel: typeof submission?.gradeScore === "number" ? `${submission.gradeScore}` : null,
    },
    submissionText: submission?.text ?? "",
    state,
    stateLabel: humanize(state),
    tone: state === "late" ? "warning" : state === "returned" ? "info" : state === "draft" ? "neutral" : "success",
    upload: {
      disabledReason: "File uploads are not available in this build.",
      acceptedTypes: "",
      maxSizeLabel: "",
    },
    history: submission
      ? [
          {
            at: submission.submittedAt ?? submission.updatedAt,
            action: humanize(submission.state),
            note: submission.gradeRevisionReason,
          },
        ]
      : [],
    notices: [],
    notes: [assignment.latePolicy || "No late policy was recorded for this assignment."],
  };
}

function mapExamSessions(
  list: ExamSessionListDTO,
  pools: AssessmentPoolsDTO,
  selectedId: string | undefined,
  session: SessionVM,
  membership: MembershipVM,
): ExamSessionsPayload {
  const poolById = new Map(pools.pools.map((pool) => [pool.id, pool]));
  const sessions: ExamSessionVM[] = list.sessions.map((item) => {
    const state: ExamSessionState =
      item.state === "live" || item.state === "closed" || item.state === "canceled" ? item.state : "scheduled";
    const pool = item.poolId ? poolById.get(item.poolId) : undefined;
    return {
      id: item.id,
      title: item.title,
      courseTitle: item.courseTitle,
      windowStart: wallTime(item.windowStart, item.timezone),
      windowEnd: wallTime(item.windowEnd, item.timezone),
      timezone: item.timezone,
      poolId: item.poolId ?? "",
      poolLabel: pool?.title ?? "No pool",
      poolSize: pool?.approvedCount ?? 0,
      questionCount: item.questionCount,
      capacity: item.capacity,
      registered: item.registered,
      state,
      stateLabel: humanize(state),
      tone: toneFor(state),
      eligibilityLabel: item.eligibilityNote || "All enrolled learners",
      accommodations: 0,
      note: `Window ${wallTime(item.windowStart, item.timezone)} → ${wallTime(item.windowEnd, item.timezone)} (${item.timezone}).`,
    };
  });
  const chosen = sessions.find((item) => item.id === selectedId) ?? sessions[0] ?? null;
  const rows: RowVM[] = sessions.map((item) => ({
    id: item.id,
    cells: {
      title: { text: item.title, sub: item.courseTitle, kind: "strong" },
      state: { text: item.stateLabel, kind: "badge", tone: item.tone },
      window: { text: `${item.windowStart.slice(0, 10)} → ${item.windowEnd.slice(0, 10)}`, kind: "text" },
      registered: { text: `${item.registered} / ${item.capacity}`, kind: "mono" },
    },
  }));
  return {
    scope: mapLearningScope(list.scope, session, membership),
    sessions,
    table: tableOf(
      "Exam sessions",
      [
        { key: "title", label: "Session", priority: "primary" },
        { key: "state", label: "State" },
        { key: "window", label: "Window" },
        { key: "registered", label: "Registered", align: "end" },
      ],
      rows,
      "No exam sessions yet",
      "Schedule a CBT window from an approved pool.",
    ),
    selected: chosen,
    pools: pools.pools.map((pool) => ({ value: pool.id, label: pool.title, size: pool.approvedCount })),
    eligibility: chosen
      ? [
          {
            id: "enrollment",
            label: "Active enrollment",
            description: "A learner must have an active enrollment in the course.",
            state: "met",
          },
          {
            id: "pool",
            label: "Approved questions",
            description: `${chosen.poolSize} approved in the selected pool.`,
            state: chosen.poolSize >= chosen.questionCount ? "met" : "unmet",
          },
        ]
      : [],
    defaults: {
      timezone: chosen?.timezone ?? "Asia/Jakarta",
      capacity: chosen?.capacity ?? 20,
      questionCount: chosen?.questionCount ?? 1,
      poolId: chosen?.poolId ?? "",
    },
    rules: [
      "The window end and the timer are enforced by the server.",
      "Only non-biometric signals are recorded; no camera or microphone capture is used.",
    ],
    policy: "An accommodation adds bounded time to an incident without changing the attempt's original deadline.",
    notices: [],
    notes: ["A session can go live only when its pool has enough approved questions."],
  };
}

function mapExamIncidents(
  dto: ExamIncidentListDTO,
  selectedId: string | undefined,
  session: SessionVM,
  membership: MembershipVM,
): ExamIncidentsPayload {
  const now = Date.now();
  const items = dto.incidents.map((entry) => {
    const incident = entry.incident;
    return { incident, history: entry.history };
  });
  const incidents: ExamIncidentVM[] = items.map(({ incident }) => {
    const state: ExamIncidentState =
      incident.state === "reviewed" || incident.state === "dismissed" ? incident.state : "open";
    const expires = incident.accommodationExpiresAt ? new Date(incident.accommodationExpiresAt).getTime() : null;
    return {
      id: incident.id,
      learnerName: incident.learnerName,
      sessionTitle: incident.sessionName,
      signal: incident.signal as ExamSignalKind,
      signalLabel: humanize(incident.signal),
      at: incident.occurredAt,
      durationLabel: formatDuration(incident.durationSeconds),
      state,
      stateLabel: humanize(state),
      tone: state === "open" ? "warning" : state === "reviewed" ? "danger" : "neutral",
      accommodation:
        incident.accommodationMinutes > 0 ? `${incident.accommodationMinutes} extra minutes` : null,
      accommodationExpired: expires !== null ? expires < now : false,
    };
  });
  const chosen = items.find((entry) => entry.incident.id === selectedId) ?? items[0] ?? null;
  const rows: RowVM[] = incidents.map((incident) => ({
    id: incident.id,
    cells: {
      learner: { text: incident.learnerName, sub: incident.sessionTitle, kind: "strong" },
      signal: { text: incident.signalLabel, kind: "badge", tone: "warning" },
      at: { text: dateTimeLabel(incident.at), kind: "text" },
      state: { text: incident.stateLabel, kind: "badge", tone: incident.tone },
      accommodation: { text: incident.accommodation ?? "—", kind: "text" },
    },
  }));
  const detail: ExamIncidentDetailVM | null = chosen
    ? {
        id: chosen.incident.id,
        learnerName: chosen.incident.learnerName,
        sessionTitle: chosen.incident.sessionName,
        signalLabel: humanize(chosen.incident.signal),
        nonBiometricNote:
          "Only non-biometric connection, focus and network signals are recorded. No camera or microphone is used.",
        at: chosen.incident.occurredAt,
        durationLabel: formatDuration(chosen.incident.durationSeconds),
        state:
          chosen.incident.state === "reviewed" || chosen.incident.state === "dismissed"
            ? chosen.incident.state
            : "open",
        stateLabel: humanize(chosen.incident.state),
        accommodation:
          chosen.incident.accommodationMinutes > 0
            ? {
                label: `${chosen.incident.accommodationMinutes} extra minutes`,
                grantedAt: chosen.incident.accommodationGrantedAt ?? chosen.incident.occurredAt,
                expiresAt: chosen.incident.accommodationExpiresAt ?? "",
                expired: chosen.incident.accommodationExpiresAt
                  ? new Date(chosen.incident.accommodationExpiresAt).getTime() < now
                  : false,
              }
            : null,
        history: chosen.history.map((event) => ({
          id: event.id,
          actor: event.actorUserId ? "Staff" : "System",
          action: event.action,
          target: chosen.incident.learnerName,
          at: event.at,
          reason: event.detail,
        })),
        decisionReason: chosen.incident.decisionReason || null,
      }
    : null;
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    incidents,
    table: tableOf(
      "Exam incidents",
      [
        { key: "learner", label: "Learner", priority: "primary" },
        { key: "signal", label: "Signal" },
        { key: "at", label: "Occurred" },
        { key: "state", label: "State" },
        { key: "accommodation", label: "Accommodation" },
      ],
      rows,
      "No incidents",
      "Connection, focus and network signals appear here for review.",
    ),
    detail,
    counts: {
      open: incidents.filter((item) => item.state === "open").length,
      reviewed: incidents.filter((item) => item.state === "reviewed").length,
      dismissed: incidents.filter((item) => item.state === "dismissed").length,
    },
    accommodationPolicy: "An accommodation adds between 1 and 120 minutes and must expire in the future.",
    decisionPolicy: "A decision needs a reason; a dismissed incident cannot receive extra time.",
    grantDisabledReason: undefined,
    notices: [],
    notes: ["A decision is final for this incident record; a later signal is a new incident."],
  };
}


// ---------------------------------------------------------------------------
// WP06 communication, reporting and certification mappers
// ---------------------------------------------------------------------------

const CERT_TONE: Record<string, StatusTone> = {
  eligible: "success",
  issued: "accent",
  pending: "warning",
  revoked: "danger",
};

const EVENT_TONE: Record<string, StatusTone> = {
  scheduled: "info",
  canceled: "danger",
  completed: "success",
};

const AUDIENCE_LABEL: Record<string, string> = {
  all_members: "All members",
  learners: "Learners",
  instructors: "Instructors",
};

const AUDIENCE_NOTE: Record<string, string> = {
  all_members: "Every active member in this workspace.",
  learners: "Active learners only.",
  instructors: "Active teaching and evaluation staff only.",
};

function calendarType(value: string): CalendarEventType {
  return value === "assessment" || value === "deadline" || value === "class" || value === "live"
    ? value
    : "deadline";
}

function mapCalendar(
  dto: EngagementCalendarDTO,
  session: SessionVM,
  membership: MembershipVM,
): CalendarPayload {
  const events: CalendarEventVM[] = dto.events.map((event) => {
    const type = calendarType(event.type);
    const status =
      event.status === "canceled" || event.status === "completed" ? event.status : "scheduled";
    const start = new Date(event.startsAt);
    const dateLabel = Number.isNaN(start.getTime()) ? event.startsAt.slice(0, 10) : start.toISOString().slice(0, 10);
    const timeLabel = Number.isNaN(start.getTime())
      ? ""
      : start.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
    return {
      id: event.id,
      title: event.title,
      type,
      typeLabel: humanize(type),
      startAt: event.startsAt,
      endAt: event.endsAt,
      dateLabel,
      timeLabel,
      timezone: event.timezone,
      status,
      statusLabel: humanize(status),
      tone: EVENT_TONE[status] ?? "neutral",
      note: event.note,
    };
  });
  const agendaMap = new Map<string, CalendarEventVM[]>();
  for (const event of events) {
    const group = agendaMap.get(event.dateLabel) ?? [];
    group.push(event);
    agendaMap.set(event.dateLabel, group);
  }
  const draft = dto.announcement;
  const audienceOptions = dto.audiences.map((option) => ({
    value: option.value,
    label: AUDIENCE_LABEL[option.value] ?? humanize(option.value),
    recipientCount: option.recipientCount,
    note: AUDIENCE_NOTE[option.value] ?? "Resolved from active memberships at send time.",
  }));
  const audience = draft?.audience ?? audienceOptions[0]?.value ?? "all_members";
  const activeOption = audienceOptions.find((option) => option.value === audience);
  const announcement: AnnouncementDraftVM = {
    id: draft?.id,
    canAuthor: audienceOptions.length > 0,
    subject: draft?.subject ?? "",
    body: draft?.body ?? "",
    audience,
    audienceOptions,
    channels: [
      {
        value: "in_app",
        label: "In-app notification",
        available: true,
        note: "Delivered after an explicit publish command.",
      },
      {
        value: "email",
        label: "Email",
        available: false,
        note: "Email delivery needs a connected provider.",
      },
    ],
    scheduledAt: draft?.scheduledAt ?? "",
    preview: {
      subject: draft?.subject ?? "",
      body: draft?.body ?? "",
      audienceLabel: activeOption?.label ?? "All members",
      recipientCount: activeOption?.recipientCount ?? 0,
      sendState: "not_sent",
    },
    sendDisabledReason: "Publish to the workspace inbox. Scheduling, email and push are not available.",
  };
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    events,
    agenda: [...agendaMap.entries()].map(([date, items]) => ({ date, label: date, events: items })),
    announcement,
    timezoneNote:
      "Every event is stored in UTC and displayed in the offering or workspace timezone. No relative-only due time is shown.",
    policies: [
      "Announcement audiences are recomputed from active memberships when published.",
      "No auto-send: a draft stays a draft until an explicit publish command.",
      "Live sessions are not part of this build; only examination windows and assignment deadlines are listed.",
    ],
    notices: [],
    notes: ["Recipient counts are computed by the server and never accepted from the browser."],
  };
}

function mapCertificateTemplate(t: CertificatesDTO["templates"][number]): CertificateTemplateVM {
  const missingFields: string[] = [];
  if (!t.name.trim()) missingFields.push("name");
  if (!t.issuer.trim()) missingFields.push("issuer");
  const state = missingFields.length === 0 ? "configured" : "missing_fields";
  return {
    id: t.id,
    name: t.name,
    issuer: t.issuer,
    criteria: t.criteria,
    validity: t.validityMonths > 0 ? `${t.validityMonths} months` : "No expiry",
    state,
    stateLabel: state === "configured" ? "Configured" : "Missing fields",
    tone: state === "configured" ? "success" : "warning",
    missingFields,
  };
}

function mapCertificateRow(row: CertificateRowDTO): CertificateRowVM {
  const eligibility: CertificateState =
    row.eligibility === "eligible" ||
    row.eligibility === "issued" ||
    row.eligibility === "revoked"
      ? row.eligibility
      : "pending";
  return {
    id: row.id,
    templateId: row.templateId,
    learnerName: row.learnerName,
    offeringTitle: row.offeringTitle,
    completedAt: row.completedAt,
    eligibility,
    eligibilityLabel: humanize(eligibility),
    tone: CERT_TONE[eligibility] ?? "neutral",
    certificateId: row.certificateId,
    issuedAt: row.issuedAt,
    revokedReason: row.revokedReason,
    branchLabel: row.branchName || "All branches",
  };
}

function mapCertificates(
  dto: CertificatesDTO,
  session: SessionVM,
  membership: MembershipVM,
): CertificatesPayload {
  const templates = dto.templates.map(mapCertificateTemplate);
  const rows = dto.rows.map(mapCertificateRow);
  const tableRows: RowVM[] = rows.map((row) => ({
    id: row.id,
    cells: {
      learner: { text: row.learnerName, sub: row.offeringTitle, kind: "strong" },
      eligibility: { text: row.eligibilityLabel, kind: "badge", tone: row.tone },
      certificate: { text: row.certificateId ?? "—", kind: "mono" },
      issued: { text: row.issuedAt ? dateTimeLabel(row.issuedAt) : "—", sub: row.revokedReason, kind: "text" },
      branch: { text: row.branchLabel, kind: "text" },
    },
  }));
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    templates,
    rows,
    table: tableOf(
      "Certificates",
      [
        { key: "learner", label: "Learner", sortable: true, priority: "primary" },
        { key: "eligibility", label: "State" },
        { key: "certificate", label: "Certificate" },
        { key: "issued", label: "Issued / reason" },
        { key: "branch", label: "Branch" },
      ],
      tableRows,
      "No certificate records in this scope",
      "Issue a certificate after completion is confirmed. A missing template blocks issuance.",
    ),
    counts: {
      eligible: dto.counts.eligible ?? 0,
      pending: dto.counts.pending ?? 0,
      issued: dto.counts.issued ?? 0,
      revoked: dto.counts.revoked ?? 0,
    },
    policy:
      "Issuance is idempotent and audited. A certificate token is opaque; only minimum verification fields are public. Revocation keeps the record and its reason.",
    issueDisabledReason:
      dto.issueBlocked ?? (dto.templateReady ? "" : "No active certificate template is configured."),
    revokeRequiresReason: dto.revokeNeedsText,
    pdfDisabledReason: "PDF rendering is not connected in this build, so no certificate file is produced.",
    notes: ["Completion is computed from required lessons by the server, never from client input."],
  };
}

function mapLearnerCertificates(
  dto: LearnerCertificatesDTO,
  session: SessionVM,
  membership: MembershipVM,
): LearnerCertificatesPayload {
  const certificates: LearnerCertificateVM[] = dto.certificates.map((cert) => {
    const state = cert.state === "revoked" ? "revoked" : "issued";
    return {
      id: cert.id,
      courseTitle: cert.courseTitle,
      state,
      stateLabel: humanize(state),
      tone: state === "revoked" ? "danger" : "success",
      issuedAt: cert.issuedAt,
      verificationToken: cert.verificationToken ?? null,
      revokedReason: cert.revokedReason,
      downloadDisabledReason: "No PDF renderer is connected in this build, so no download is offered.",
    };
  });
  for (const pending of dto.pending) {
    certificates.push({
      id: `pending:${pending.offeringId}`,
      courseTitle: pending.courseTitle,
      state: "pending",
      stateLabel: "Pending",
      tone: "warning",
      issuedAt: null,
      verificationToken: null,
      downloadDisabledReason:
        "A certificate is issued only after the completion rule is met. Nothing is downloadable yet.",
    });
  }
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    certificates,
    counts: {
      issued: certificates.filter((cert) => cert.state === "issued").length,
      pending: certificates.filter((cert) => cert.state === "pending").length,
      revoked: certificates.filter((cert) => cert.state === "revoked").length,
    },
    policy: dto.policy,
    notes: ["A verification token is public by design; it never exposes an email or learner id."],
  };
}

function mapNotifications(
  dto: NotificationsDTO,
  session: SessionVM,
  membership: MembershipVM,
): LearnerNotificationsPayload {
  const notifications: NotificationVM[] = dto.notifications.map((n) => ({
    id: n.id,
    title: n.title,
    body: n.body,
    category: n.category,
    categoryLabel: humanize(n.category),
    at: n.createdAt,
    read: n.readAt !== null,
    href: n.href,
  }));
  const preferences = dto.preferences.map((p) => ({
    id: p.category,
    label: humanize(p.category),
    email: p.email,
    inApp: p.inApp,
    locked: p.category === "security",
    note:
      p.category === "security"
        ? "Security notices cannot be disabled."
        : p.email
          ? "Email delivery needs a connected provider."
          : "In-app only.",
  }));
  return {
    scope: mapLearnerScope(dto.scope, session, membership),
    notifications,
    preferences,
    quietHours: {
      from: dto.quietHours.from,
      to: dto.quietHours.to,
      timeZone: dto.quietHours.timeZone,
      note: "Quiet hours are a provisional default; email delivery is not connected in this build.",
    },
    emptyNote: "No notifications yet. Announcements and alerts appear here when published.",
    policy:
      "Notification preferences are stored per member. Security notices are mandatory and cannot be turned off.",
    notices: [],
    notes: ["Reading a notification marks only your own row."],
  };
}

function reportValue(definition: ReportDefinitionDTO): string | null {
  if (definition.value === null) return null;
  if (definition.unit === "percent") return `${definition.value.toFixed(1)}%`;
  return definition.value.toFixed(1);
}

function mapReportCatalog(
  dto: ReportCatalogDTO,
  branchId: string | undefined,
  session: SessionVM,
  membership: MembershipVM,
): ReportCatalogPayload {
  const scopeLabel = branchId
    ? membership.branches.find((branch) => branch.id === branchId)?.name ?? "Selected branch"
    : "All permitted branches";
  const definitions: ReportDefinitionVM[] = dto.definitions.map((definition) => ({
    id: definition.id,
    label: definition.label,
    description: definition.description,
    metric: definition.metric,
    aggregation: definition.aggregation,
    period: definition.period,
    scope: scopeLabel,
    exclusions: definition.exclusions,
    value: reportValue(definition),
    valueNote: definition.note ?? "",
  }));
  const tableRows: RowVM[] = definitions.map((definition) => ({
    id: definition.id,
    cells: {
      metric: { text: definition.label, sub: definition.metric, kind: "strong" },
      value: { text: definition.value ?? "Not measured", kind: definition.value ? "text" : "badge", tone: definition.value ? "neutral" : "warning" },
      period: { text: definition.period, kind: "text" },
      scope: { text: definition.scope, kind: "text" },
    },
  }));
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    period: { label: dto.period.label, from: dto.period.from, to: dto.period.to },
    scopeOptions: [
      { value: "all", label: "All permitted branches" },
      ...membership.branches.map((branch) => ({ value: branch.id, label: branch.name })),
    ],
    definitions,
    table: tableOf(
      "Report definitions",
      [
        { key: "metric", label: "Metric", sortable: true, priority: "primary" },
        { key: "value", label: "Value" },
        { key: "period", label: "Period" },
        { key: "scope", label: "Scope" },
      ],
      tableRows,
      "No report definitions",
      "A definition without a source measurement is reported as not measured, never as zero.",
    ),
    savedViews: [],
    nullNote:
      "A report with no source data is shown as “not measured”. It is never rendered as zero.",
    notices: [],
    notes: ["Saved views are not implemented in this build; the catalog is computed per request."],
  };
}

function mapExportJob(job: ExportJobDTO): ExportJobVM {
  const state: ExportJobVM["state"] =
    job.state === "running" || job.state === "ready" || job.state === "failed" ? job.state : "queued";
  return {
    id: job.id,
    label: job.definitionLabel,
    format: job.format === "xlsx" ? "xlsx" : "csv",
    requestedBy: job.requestedBy || "—",
    requestedAt: job.requestedAt,
    expiresAt: job.expiresAt,
    state,
    stateLabel: humanize(state),
    tone: state === "ready" ? "success" : state === "failed" ? "danger" : "info",
    detail:
      state === "failed"
        ? job.error || "The export failed."
        : state === "ready"
          ? `${job.rowCount} row${job.rowCount === 1 ? "" : "s"} ready.`
          : "Queued. No export worker is connected, so no file exists yet.",
    downloadDisabledReason:
      state === "ready" ? "No artifact storage is connected in this build, so there is no download link." : undefined,
  };
}

function mapExportJobs(
  dto: ExportJobsDTO,
  session: SessionVM,
  membership: MembershipVM,
): ExportJobsPayload {
  const jobs = dto.jobs.map(mapExportJob);
  const tableRows: RowVM[] = jobs.map((job) => ({
    id: job.id,
    cells: {
      report: { text: job.label, kind: "strong" },
      format: { text: job.format.toUpperCase(), kind: "mono" },
      requested: { text: dateTimeLabel(job.requestedAt), sub: job.requestedBy, kind: "text" },
      state: { text: job.stateLabel, kind: "badge", tone: job.tone },
      expires: { text: job.expiresAt ? dateTimeLabel(job.expiresAt) : "—", kind: "text" },
    },
  }));
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    jobs,
    table: tableOf(
      "Export jobs",
      [
        { key: "report", label: "Report", priority: "primary" },
        { key: "format", label: "Format" },
        { key: "requested", label: "Requested" },
        { key: "state", label: "State" },
        { key: "expires", label: "Expires" },
      ],
      tableRows,
      "No export jobs",
      "Request an export to queue a scoped job. Nothing is generated without a worker.",
    ),
    options: dto.definitions.map((definition) => ({
      value: definition.id,
      label: definition.label,
    })),
    formats: [
      { value: "csv", label: "CSV", note: "Comma-separated values." },
      { value: "xlsx", label: "XLSX", note: "Spreadsheet workbook." },
    ],
    worker: {
      connected: false,
      note: "No export worker is connected in this build; jobs stay queued.",
    },
    expiryPolicy: "A finished export would expire after a fixed window; no artifact exists yet.",
    notices: [],
    notes: ["A repeated active request returns the original job and its timestamp."],
  };
}

function asRfc3339(value: string): string {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : parsed.toISOString();
}

const livePorts: AppPorts = {
  session: {
    get: () => withSession(getSession, "Your session could not be loaded."),
    switchTenant: (tenantId) =>
      withSession(async () => {
        const { memberships } = await liveApi.workspaces();
        const membership = memberships.find((item) => item.tenantId === tenantId);
        const mode = membership?.modes[0];
        if (!mode) throw new PortError("denied", "That workspace is not available to this account.");
        await liveApi.setWorkspace({ tenantId, mode });
        return loadSession();
      }, "The workspace could not be switched."),
    switchBranch: (branchId) =>
      withSession(async () => {
        const { workspace } = await liveApi.me();
        await liveApi.setWorkspace({ tenantId: workspace.activeTenantId, branchId, mode: workspace.mode });
        return loadSession();
      }, "The branch could not be switched."),
    switchMode: (mode) =>
      withSession(async () => {
        const { workspace } = await liveApi.me();
        await liveApi.setWorkspace({ tenantId: workspace.activeTenantId, branchId: workspace.activeBranchId, mode });
        return loadSession();
      }, "The workspace mode could not be switched."),
    refresh: () => withSession(getSession, "Your session could not be refreshed."),
  },
  data: {
    get: async <K extends ScreenId>(screen: K, query?: ScreenQuery): Promise<ScreenPayloads[K]> => {
      // Domain modules register their loaders in `live/screens`. A registered
      // loader wins over the legacy inline chain below, so teams can ship a
      // screen without editing this file.
      const registered = screenLoaders[screen] as
        | ((q?: ScreenQuery) => Promise<ScreenPayloads[K]>)
        | undefined;
      if (registered) return registered(query);
      if (screen === "AU-03") {
        const session = await withSession(loadSession, "Your workspaces could not be loaded.");
        const payload = {
          memberships: session.memberships,
          // Invitations, recents and platform policy are later work packages.
          invitations: [],
          recentTenants: [],
          canCreate: session.canCreateWorkspace === true,
        };
        return payload as unknown as ScreenPayloads[K];
      }
      if (screen === "ON-02") {
        const payload: ScreenPayloads["ON-02"] = {
          mode: "live",
          steps: [
            { id: "organization", label: "Organization", status: "current" },
            { id: "template", label: "Template", status: "pending" },
            { id: "branch", label: "Branch & owner", status: "pending" },
            { id: "review", label: "Trial & review", status: "pending" },
          ],
          templates: Object.keys(PRESET_LABELS)
            .filter((key): key is PresetKey => Object.hasOwn(PRESET_LABELS, key))
            .map((key) => ({ key, label: PRESET_LABELS[key], terminology: TERMS[key] })),
          requirements: ["A verified owner email", "At least one branch name", "A unique workspace slug"],
        };
        return payload as unknown as ScreenPayloads[K];
      }
      if (screen === "TN-05") {
        const slug = query?.tenantSlug;
        if (!slug?.trim()) throw new PortError("not_found", "A workspace is required to load branding.");
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, slug);
        const state = await withSession(() => liveApi.tenantBranding(slug), "Branding could not be loaded.");
        if (state.tenantSlug !== slug) throw new PortError("error", "Branding belongs to a different workspace.");
        return mapBranding(state, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "TN-06") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const state = await withSession(
          () => liveApi.tenantModules(membership.slug),
          "The module catalog could not be loaded.",
        );
        return mapModules(state, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-01") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const list = await withSession(
          () => liveApi.learningCourses(membership.slug),
          "The course catalogue could not be loaded.",
        );
        const selectedId = query?.id ?? list.courses[0]?.id;
        let selected: LearningCourseDTO | null = null;
        if (selectedId) {
          const detail = await withSession(
            () => liveApi.learningCourse(membership.slug, selectedId),
            "The selected course could not be loaded.",
          );
          selected = detail.course;
        }
        return mapCourseCatalog(list, session, membership, selected) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-02") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const list = await withSession(
          () => liveApi.learningCourses(membership.slug),
          "The course catalogue could not be loaded.",
        );
        const courseId = query?.id ?? list.courses[0]?.id;
        if (!courseId) {
          throw new PortError("not_found", "No course is available in this workspace.", {
            retryable: false,
          });
        }
        const detail = await withSession(
          () => liveApi.learningCourse(membership.slug, courseId),
          "The course draft could not be loaded.",
        );
        return mapBuilder(detail.course, detail.scope, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-03") {
        const courseId = query?.id;
        if (!courseId) {
          throw new PortError("not_found", "Select a course to view its versions.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const [versions, offerings] = await Promise.all([
          withSession(
            () => liveApi.learningVersions(membership.slug, courseId),
            "Course versions could not be loaded.",
          ),
          withSession(
            () => liveApi.learningOfferings(membership.slug, courseId),
            "Offerings for this course could not be loaded.",
          ),
        ]);
        return mapCourseVersions(
          versions.course,
          versions.versions,
          offerings.offerings,
          versions.scope,
          session,
          membership,
        ) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-04") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const list = await withSession(
          () => liveApi.learningOfferings(membership.slug),
          "Offerings could not be loaded.",
        );
        return mapOfferings(list, session, membership, query?.id) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-05") {
        const offeringId = query?.id;
        if (!offeringId) {
          throw new PortError("not_found", "Select an offering to open its roster.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const state = await withSession(
          () => liveApi.learningEnrollments(membership.slug, offeringId),
          "The roster could not be loaded.",
        );
        return mapEnrollments(state, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-02") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const state = await withSession(
          () => liveApi.myLearning(membership.slug),
          "Your learning could not be loaded.",
        );
        return mapMyLearning(state, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-03") {
        const offeringId = query?.id;
        if (!offeringId) {
          throw new PortError("not_found", "Select an offering to view it.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const state = await withSession(
          () => liveApi.myLearning(membership.slug),
          "The offering could not be loaded.",
        );
        return mapLearnerOffering(state, offeringId, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-04") {
        const offeringId = query?.id;
        if (!offeringId) {
          throw new PortError("not_found", "Select an offering to open the player.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const state = await withSession(
          () => liveApi.learningPlayer(membership.slug, offeringId, query?.secondId === "start" ? undefined : query?.secondId),
          "The lesson player could not be loaded.",
        );
        return mapPlayer(state, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-09") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const state = await withSession(
          () => liveApi.myLearning(membership.slug),
          "Your progress could not be loaded.",
        );
        return mapLearnerProgress(state, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-06") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learningQuestionBank(membership.slug, query?.id),
          "The question bank could not be loaded.",
        );
        return mapQuestionBank(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-07") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const [list, pools] = await Promise.all([
          withSession(
            () => liveApi.learningAssessments(membership.slug, query?.secondId),
            "Assessments could not be loaded.",
          ),
          withSession(
            () => liveApi.learningPools(membership.slug, query?.secondId),
            "Question pools could not be loaded.",
          ),
        ]);
        const selectedId = query?.id ?? list.assessments[0]?.id;
        let selected: AssessmentDTO | null = null;
        if (selectedId) {
          const detail = await withSession(
            () => liveApi.learningAssessment(membership.slug, selectedId),
            "The selected assessment could not be loaded.",
          );
          selected = detail.assessment;
        }
        return mapAssessments(list, pools, selected, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-08") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const list = await withSession(
          () => liveApi.learningAssignments(membership.slug, query?.secondId),
          "Assignments could not be loaded.",
        );
        const selectedId = query?.id ?? list.assignments[0]?.id;
        let selected: AssignmentDTO | null = null;
        if (selectedId) {
          const detail = await withSession(
            () => liveApi.learningAssignment(membership.slug, selectedId),
            "The selected assignment could not be loaded.",
          );
          selected = detail.assignment;
        }
        return mapAssignments(list, selected, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-09") {
        const assessmentId = query?.id;
        if (!assessmentId) {
          throw new PortError("not_found", "Select an assessment to open its evaluation queue.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const list = await withSession(
          () => liveApi.learningEvaluation(membership.slug, assessmentId),
          "The evaluation queue could not be loaded.",
        );
        const attemptId = query?.secondId ?? list.items[0]?.attempt.id;
        let detail: EvaluationDetailDTO | null = null;
        if (attemptId) {
          detail = await withSession(
            () => liveApi.learningEvaluationDetail(membership.slug, attemptId),
            "The attempt could not be loaded.",
          );
        }
        return mapEvaluation(list, detail, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-10") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learningGradebook(membership.slug, query?.id),
          "The gradebook could not be loaded.",
        );
        return mapGradebook(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-06") {
        const assessmentId = query?.id;
        if (!assessmentId) {
          throw new PortError("not_found", "Select an assessment to open the attempt.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learningAttempt(membership.slug, assessmentId),
          "The attempt could not be loaded.",
        );
        return mapLearnerAttempt(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-07") {
        const assessmentId = query?.id;
        if (!assessmentId) {
          throw new PortError("not_found", "Select an assessment to view the result.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learningResult(membership.slug, assessmentId),
          "The result could not be loaded.",
        );
        return mapLearnerResult(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-08") {
        const assignmentId = query?.id;
        if (!assignmentId) {
          throw new PortError("not_found", "Select an assignment to open it.", { retryable: false });
        }
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learnerAssignment(membership.slug, assignmentId),
          "The assignment could not be loaded.",
        );
        return mapLearnerAssignment(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "EX-01") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const [list, pools] = await Promise.all([
          withSession(
            () => liveApi.learningExamSessions(membership.slug),
            "Exam sessions could not be loaded.",
          ),
          withSession(() => liveApi.learningPools(membership.slug), "Question pools could not be loaded."),
        ]);
        return mapExamSessions(list, pools, query?.id, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "EX-02") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learningExamIncidents(membership.slug),
          "Exam incidents could not be loaded.",
        );
        return mapExamIncidents(dto, query?.id, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-11") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learningCalendar(membership.slug),
          "The calendar could not be loaded.",
        );
        return mapCalendar(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-13") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learningCertificates(membership.slug),
          "Certificate records could not be loaded.",
        );
        return mapCertificates(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-10") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.myCertificates(membership.slug),
          "Your certificates could not be loaded.",
        );
        return mapLearnerCertificates(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LE-11") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.learnerNotifications(membership.slug),
          "Your notifications could not be loaded.",
        );
        return mapNotifications(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "RP-01") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.reportCatalog(membership.slug, query?.secondId),
          "The report catalog could not be loaded.",
        );
        return mapReportCatalog(dto, query?.secondId, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "RP-02") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const dto = await withSession(
          () => liveApi.reportExports(membership.slug),
          "Export jobs could not be loaded.",
        );
        return mapExportJobs(dto, session, membership) as unknown as ScreenPayloads[K];
      }
      if (screen === "LR-12") {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, query?.tenantSlug);
        const state = await withSession(
          () => liveApi.mediaLibrary(membership.slug, query?.id),
          "The media library could not be loaded.",
        );
        // The handler emits the reviewed LR-12 payload verbatim (scope, quota,
        // assets, table, selected, upload, legend, notices, notes).
        return state as unknown as ScreenPayloads[K];
      }
      if (screen === "PL-03") {
        const state = await withSession(
          () => liveApi.platformPlans(),
          "Plan versions could not be loaded.",
        );
        return mapPlatformPlans(state.plans) as unknown as ScreenPayloads[K];
      }
      if (screen === "PL-04") {
        const state = await withSession(
          () => liveApi.platformModules(),
          "The platform module catalog could not be loaded.",
        );
        return mapPlatformModules(state.modules, state.summary) as unknown as ScreenPayloads[K];
      }
      return unavailable(`data.get(${screen})`);
    },
  },
  actions: {
    registerAccount: async (input) => {
      try {
        const result = await liveApi.register(input);
        if (!result?.user?.id) throw new Error("Unexpected registration response");
        return "created";
      } catch (error) {
        if (error instanceof ApiError && error.status === 409) return "conflict";
        if (error instanceof ApiError && error.status === 400) return "invalid";
        throw toIdentityPortError(error, "The account could not be created. Try again.");
      }
    },
    startSignIn: async (input): Promise<SignInResult> => {
      try {
        const result = await liveApi.signIn(input.email, input.password);
        writeToken(result.token);
        // Land on the workspace selector; no client-side routing decision about
        // which tenant to open is made here.
        return { status: "ok", redirectTo: "/account/workspaces" };
      } catch (error) {
        if (error instanceof ApiError && (error.status === 400 || error.status === 401)) {
          return { status: "invalid", message: error.message || "Invalid email or password." };
        }
        throw toPortError(error, "Sign-in could not be completed.");
      }
    },
    verifyMfa: async () => unavailable("actions.verifyMfa"),
    requestEmailVerification: async ({ email }) => {
      try {
        const result = await liveApi.requestEmailVerification(email);
        if (result?.status !== "sent_generic") throw new Error("Unexpected verification response");
      } catch (error) {
        throw toIdentityPortError(error, "The verification request could not be completed.");
      }
    },
    confirmEmailVerification: async ({ token }) => {
      try {
        const result = await liveApi.confirmEmailVerification(token);
        if (result?.status !== "done") throw new Error("Unexpected verification response");
        return "done";
      } catch (error) {
        if (error instanceof ApiError && error.status === 400 && error.code === "validation") return "invalid_token";
        throw toIdentityPortError(error, "The email address could not be verified.");
      }
    },
    requestPasswordReset: async (input): Promise<PasswordResetResult> => {
      try {
        const result = await liveApi.requestPasswordReset(input.email);
        if (result?.status !== "sent_generic") throw new Error("Unexpected recovery response");
        return { status: "sent_generic", message: "If this address is eligible and a reset code arrives, use it to choose a new password." };
      } catch (error) {
        throw toIdentityPortError(error, "The reset request could not be completed.");
      }
    },
    completePasswordReset: async (input): Promise<PasswordResetResult> => {
      const previousToken = readToken();
      try {
        const result = await liveApi.completePasswordReset(input.token, input.password, input.confirm);
        if (result?.status !== "done") throw new Error("Unexpected reset response");
        if (previousToken && readToken() === previousToken) clearToken();
        return { status: "done", message: "Your password was changed. Sign in again." };
      } catch (error) {
        if (error instanceof ApiError && error.status === 400) {
          if (error.code === "invalid_recovery_token") {
            return { status: "invalid_token", message: "This reset code is invalid, expired or already used." };
          }
          if (error.code === "validation") {
            return { status: "weak_password", message: "Check that your password meets the requirements and both entries match." };
          }
        }
        throw toIdentityPortError(error, "The password could not be changed.");
      }
    },
    updatePreferences: async () => unavailable("actions.updatePreferences"),
    setLiveParticipationConsent: async () => unavailable("actions.setLiveParticipationConsent"),
    revokeSession: async () => unavailable("actions.revokeSession"),
    requestAccountExport: async () => unavailable("actions.requestAccountExport"),
    verifyPrivacyRequest: async () => unavailable("actions.verifyPrivacyRequest"),
    executePrivacyRequest: async () => unavailable("actions.executePrivacyRequest"),
    createLegalHold: async () => unavailable("actions.createLegalHold"),
    revokeLegalHold: async () => unavailable("actions.revokeLegalHold"),
    createSupportTicket: async () => unavailable("actions.createSupportTicket"),
    replySupportTicket: async () => unavailable("actions.replySupportTicket"),
    closeSupportTicket: async () => unavailable("actions.closeSupportTicket"),
    submitWhiteLabel: async () => unavailable("actions.submitWhiteLabel"),
    requestAccountDeletion: async () => unavailable("actions.requestAccountDeletion"),
    acceptInvitation: async (invitationId): Promise<InvitationResult> => {
      try {
        const result = await liveApi.acceptInvitation(invitationId);
        return {
          status: "accepted",
          tenantSlug: result.tenantSlug,
          message: `You joined ${result.tenantName}.`,
        };
      } catch (error) {
        if (error instanceof ApiError && (error.status === 404 || error.status === 409)) {
          return { status: "expired", message: error.message };
        }
        throw toPortError(error, "The invitation could not be accepted.");
      }
    },
    declineInvitation: async () => unavailable("actions.declineInvitation"),
    checkSlug: async (slug): Promise<SlugCheckResult> => {
      try {
        const result = await liveApi.checkSlug(slug);
        const status =
          result.status === "available" || result.status === "taken" || result.status === "invalid"
            ? result.status
            : "invalid";
        return { status, slug: result.slug, message: result.message };
      } catch (error) {
        throw toPortError(error, "The slug check could not be completed.");
      }
    },
    provisionTenant: async (input): Promise<ProvisionResult> => {
      try {
        const result = await liveApi.provision(input);
        return {
          status: "created",
          tenantSlug: result.tenant.slug,
          tenantName: result.tenant.name,
          message: `${result.tenant.name} is ready.`,
        };
      } catch (error) {
        if (error instanceof ApiError && error.status === 400) {
          return { status: "validation_error", message: error.message, fields: [] };
        }
        if (error instanceof ApiError && error.status === 409) {
          return { status: "validation_error", message: error.message, fields: ["slug"] };
        }
        if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
          return { status: "denied", message: error.message };
        }
        throw toPortError(error, "Provisioning could not be completed.");
      }
    },
    toggleChecklistItem: async () => unavailable("actions.toggleChecklistItem"),
    saveBranch: async () => unavailable("actions.saveBranch"),
    inviteMember: async () => unavailable("actions.inviteMember"),
    importMembers: async () => unavailable("actions.importMembers"),
    saveBranding: async ({ tenantSlug, accent }, signal) => {
      if (!tenantSlug?.trim() || signal?.aborted) {
        return { status: "blocked", message: "A workspace is required to save branding." };
      }
      const token = readToken();
      try {
        // PUT replaces the full record, so merge against the latest Go response, not the form snapshot.
        const current = await liveApi.tenantBranding(tenantSlug, signal);
        if (signal?.aborted || readToken() !== token || current.tenantSlug !== tenantSlug) {
          return { status: "blocked", message: "The workspace scope changed before branding could be saved." };
        }
        if (current.canEdit !== true) {
          return { status: "blocked", message: "Changing the accent requires organization administration." };
        }
        const { terminology, locale, timeZone, productName } = current.branding;
        if (!terminology || Array.isArray(terminology) || typeof terminology !== "object"
          || Object.values(terminology).some((value) => typeof value !== "string")
          || typeof locale !== "string" || typeof timeZone !== "string" || typeof productName !== "string") {
          throw new PortError("error", "Current branding could not be read safely. Nothing was submitted.");
        }
        const { branding } = await liveApi.saveBranding(tenantSlug, {
          accent: accent.trim().toLowerCase(),
          terminology: Object.entries(terminology).map(([key, value]) => ({ key, value })),
          locale,
          timeZone,
          productName,
        }, signal);
        if (signal?.aborted || readToken() !== token) {
          return { status: "blocked", message: "The workspace scope changed before the save was confirmed." };
        }
        if (typeof branding?.accent !== "string" || !Number.isFinite(Date.parse(branding.updatedAt))) {
          throw new PortError("error", "The server did not confirm the saved accent and timestamp.");
        }
        return {
          status: "saved",
          accent: branding.accent,
          savedAt: brandingSavedAt(branding.updatedAt),
          message: branding.accent ? "Branding saved." : "Branding saved. The platform accent is in use.",
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400) {
            const message = error.message.toLowerCase();
            const fields = message.includes("accent")
              ? ["accent"]
              : message.includes("terminology")
                ? ["terminology"]
                : message.includes("time zone")
                  ? ["timeZone"]
                  : [];
            return { status: "validation_error", message: error.message, fields };
          }
          if (error.status === 403 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "requires_reauth", message: error.message };
          }
        }
        throw toPortError(error, "Branding could not be saved.");
      }
    },
    requestTenantChange: async (input) => {
      if (input.kind !== "module_activation") {
        return unavailable(`actions.requestTenantChange(${input.kind})`);
      }
      try {
        const session = await loadSession();
        const membership = pickMembership(session);
        const result = await liveApi.activateModule(membership.slug, input.moduleId, input.reason);
        return {
          status: "saved",
          message: `${input.moduleId} is now ${result.state} for this workspace.`,
          requestId: result.moduleKey,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 403) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "requires_reauth", message: error.message };
          }
        }
        throw toPortError(error, "The module activation could not be completed.");
      }
    },
    requestPlatformChange: async (input) => {
      if (input.kind !== "plan_publish") {
        return unavailable(`actions.requestPlatformChange(${input.kind})`);
      }
      try {
        const result = await liveApi.publishPlan(input.planId);
        return {
          status: "recorded",
          message: `${result.plan.planName} v${result.plan.version} is now ${result.plan.status}.`,
          requestId: result.plan.id,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400 || error.status === 409) {
            return { status: "validation_error", message: error.message, fields: [] };
          }
          if (error.status === 403) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "requires_reauth", message: error.message };
          }
        }
        throw toPortError(error, "The publish request could not be completed.");
      }
    },
    saveCourseDraft: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        if (!input.courseId) {
          if (!input.title?.trim()) {
            return {
              status: "validation_error",
              message: "A title is required to create a course.",
              fields: ["title"],
            };
          }
          const created = await liveApi.createLearningCourse(membership.slug, {
            title: input.title,
            objective: input.objective,
          });
          return {
            status: "saved",
            message: "Draft course created.",
            requestId: created.course.id,
          };
        }
        if (input.outlineEdit) {
          const { expectedDraftRevision, visibility, textLesson } = input.outlineEdit;
          const { course } = await liveApi.learningCourse(membership.slug, input.courseId);
          if (course.draftRevision !== expectedDraftRevision) {
            return { status: "blocked", message: "The draft changed. Reload it before saving again." };
          }
          const sections: LearningSectionWrite[] = course.sections.map(({ id, title, lessons }) => ({
            id, title,
            lessons: lessons.map(({ id, title, kind, required, durationSeconds, note, blocks }) => ({
              id, title, kind, required, durationSeconds, note,
              blocks: blocks.map(({ id, kind, title, body, alt, captions, mediaAssetId, embedUrl, required, note }) => ({
                id, kind, title, body, alt, captions, mediaAssetId, embedUrl, required, note,
              })),
            })),
          }));
          if (textLesson) {
            const section = textLesson.sectionId
              ? sections.find(({ id }) => id === textLesson.sectionId)
              : { title: textLesson.sectionTitle, lessons: [] };
            if (!section) return { status: "blocked", message: "The selected section is no longer available." };
            section.lessons.push({
              title: textLesson.title,
              kind: "content",
              required: true,
              durationSeconds: 0,
              blocks: [{ kind: "paragraph", title: textLesson.title, body: textLesson.body, required: true }],
            });
            if (!textLesson.sectionId) sections.push(section);
          }
          const result = await liveApi.saveLearningDraft(membership.slug, input.courseId, {
            title: input.title ?? course.title,
            objective: input.objective ?? course.objective,
            locale: course.locale,
            visibility,
            prerequisite: course.prerequisite,
            completionRule: course.completionRule,
            expectedDraftRevision,
            sections,
          });
          return { status: "saved", message: "Draft saved.", requestId: result.course.id };
        }
        // Metadata-only saves do not replace the draft outline.
        let title = input.title;
        let objective = input.objective;
        if (title === undefined || objective === undefined) {
          const current = await liveApi.learningCourse(membership.slug, input.courseId);
          title = title ?? current.course.title;
          objective = objective ?? current.course.objective;
        }
        const result = await liveApi.updateLearningDraftMetadata(membership.slug, input.courseId, {
          title: title ?? "",
          objective: objective ?? "",
        });
        return {
          status: "saved",
          message: input.autosave ? "Draft autosaved." : "Draft saved.",
          requestId: result.course.id,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400) {
            const message = error.message.toLowerCase();
            const fields = message.includes("title")
              ? ["title"]
              : message.includes("objective")
                ? ["objective"]
                : [];
            return { status: "validation_error", message: error.message, fields };
          }
          if (error.status === 403 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "blocked", message: "Your session expired; sign in again to edit the draft." };
          }
        }
        throw toPortError(error, "The draft could not be saved.");
      }
    },
    publishCourseVersion: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const result = await liveApi.publishLearningVersion(membership.slug, input.courseId, {
          reason: input.reason,
          confirm: input.confirm,
        });
        return {
          status: "published",
          message: `Published v${result.version.version}.`,
          requestId: result.version.id,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400) {
            const message = error.message.toLowerCase();
            const fields = message.includes("confirm")
              ? ["confirm"]
              : message.includes("summary") || message.includes("reason")
                ? ["reason"]
                : [];
            return { status: "validation_error", message: error.message, fields };
          }
          if (error.status === 403 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "blocked", message: "Your session expired; sign in again to publish." };
          }
        }
        throw toPortError(error, "The version could not be published.");
      }
    },
    saveOffering: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const existing = input.id
          ? (await liveApi.learningOfferings(membership.slug)).offerings.find((offering) => offering.id === input.id)
          : undefined;
        if (input.id && !existing) throw new PortError("not_found", "The offering is no longer available.");
        const instant = (value: string, original: string | null | undefined) =>
          original && existing?.timezone === input.timezone && wallTime(original, input.timezone) === value
            ? original
            : toInstant(value, input.timezone);
        const startAt = instant(input.startAt, existing?.startAt);
        const endAt = instant(input.endAt, existing?.endAt);
        const body = {
          mode: input.mode,
          cohort: input.cohort?.trim() || undefined,
          startAt,
          endAt,
          timezone: input.timezone,
          capacity: input.capacity,
          enrollmentPolicy: input.enrollmentPolicy,
          accessDuration: input.accessDuration?.trim() || undefined,
        };
        if (input.id) {
          if (!existing) throw new PortError("not_found", "The offering is no longer available.");
          const result = await liveApi.updateLearningOffering(membership.slug, input.id, {
            ...body,
            access: input.access ?? existing.access,
          });
          return {
            status: "saved",
            message: `Offering saved for ${result.offering.courseTitle}.`,
            requestId: result.offering.id,
          };
        }
        const created = await liveApi.createLearningOffering(membership.slug, {
          courseId: input.courseId,
          ...body,
          access: input.access,
        });
        return {
          status: "saved",
          message: `Offering created for ${created.offering.courseTitle}.`,
          requestId: created.offering.id,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400) {
            const message = error.message.toLowerCase();
            const fields = message.includes("capacity")
              ? ["capacity"]
              : message.includes("time zone") || message.includes("timezone")
                ? ["timezone"]
                : message.includes("cohort")
                  ? ["cohort"]
                  : message.includes("mode")
                    ? ["mode"]
                    : [];
            return { status: "validation_error", message: error.message, fields };
          }
          if (error.status === 403 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "blocked", message: "Your session expired; sign in again to save the offering." };
          }
        }
        throw toPortError(error, "The offering could not be saved.");
      }
    },
    enrollMember: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const result = await liveApi.applyLearningEnrollment(membership.slug, input.offeringId, {
          learnerEmail: input.learnerEmail,
          action: input.intent,
          note: input.reason,
        });
        return {
          status: "recorded",
          message: `${humanize(result.enrollment.state)} recorded for ${result.enrollment.learnerEmail}.`,
          requestId: result.enrollment.id,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400) {
            const message = error.message.toLowerCase();
            const fields = message.includes("email") ? ["learnerEmail"] : [];
            return { status: "validation_error", message: error.message, fields };
          }
          if (error.status === 403 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "blocked", message: "Your session expired; sign in again to change the roster." };
          }
        }
        throw toPortError(error, "The enrollment could not be recorded.");
      }
    },
    saveAssessmentRules: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const current = await withSession(
          () => liveApi.learningAssessment(membership.slug, input.assessmentId),
          "The assessment could not be loaded.",
        );
        const assessment = current.assessment;
        const saved = await liveApi.saveLearningAssessmentRules(membership.slug, input.assessmentId, {
          courseId: assessment.courseId,
          poolId: input.poolId,
          title: assessment.title,
          attemptsAllowed: input.attempts,
          timeLimitMinutes: input.timeLimitMinutes,
          questionCount: input.questionCount,
          randomize: assessment.randomize,
          passScore: input.passScore,
          release: input.release,
          allowedResources: assessment.allowedResources,
          aiRestriction: assessment.aiRestriction,
        });
        return {
          status: "saved",
          message: `Rules saved for ${saved.assessment.title}.`,
          requestId: saved.assessment.id,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to save the rules.");
        if (failure) return failure;
        throw toPortError(error, "The assessment rules could not be saved.");
      }
    },
    saveAssignment: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const current = await withSession(
          () => liveApi.learningAssignment(membership.slug, input.assignmentId),
          "The assignment could not be loaded.",
        );
        const assignment = current.assignment;
        if (assignment.rubric.length !== input.rubric.length) {
          throw new PortError("error", "The rubric changed. Reload the assignment before saving.");
        }
        const seenRubricIds = new Set<string>();
        const rubric = input.rubric.map((row, index) => {
          const existing =
            assignment.rubric[index] ??
            assignment.rubric.find((candidate) =>
              row.id ? candidate.id === row.id : candidate.criterion === row.criterion,
            );
          const existingId = existing ? existing.id || `rubric-${index}` : "";
          const levelsChanged = existing?.levels.some(
            (level, levelIndex) => level.label !== row.levels[levelIndex],
          );
          if (
            !existing
            || seenRubricIds.has(existingId)
            || existing.levels.length !== row.levels.length
            || levelsChanged
          ) {
            throw new PortError("error", "The rubric changed. Reload the assignment before saving.");
          }
          seenRubricIds.add(existingId);
          return { id: existing.id, criterion: row.criterion, weight: row.weight, levels: existing.levels };
        });
        const saved = await liveApi.saveLearningAssignment(membership.slug, input.assignmentId, {
          courseId: assignment.courseId,
          title: input.title,
          instructions: input.instructions,
          status: assignment.status,
          dueAt: input.dueAt ? toInstant(input.dueAt, input.timezone) ?? input.dueAt : undefined,
          timezone: input.timezone,
          latePolicy: input.latePolicy,
          feedbackMode: input.feedbackMode ?? assignment.feedbackMode,
          rubric,
        });
        return {
          status: "saved",
          message: `Assignment ${saved.assignment.title} saved.`,
          requestId: saved.assignment.id,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to save the assignment.");
        if (failure) return failure;
        throw toPortError(error, "The assignment could not be saved.");
      }
    },
    gradeSubmission: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const answers =
          input.answers && input.answers.length > 0
            ? input.answers.map((answer) => ({
                questionId: answer.questionId,
                awarded: answer.awarded,
                feedback: answer.feedback ?? input.feedback,
              }))
            : [{ questionId: input.submissionId, awarded: input.score, feedback: input.feedback }];
        const result = await liveApi.gradeLearningAttempt(membership.slug, input.submissionId, {
          answers,
          feedback: input.feedback,
          reason: input.reason,
        });
        return {
          status: "recorded",
          message: `Grade ${input.score} recorded.`,
          requestId: result.item?.attempt?.id ?? input.submissionId,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to grade.");
        if (failure) return failure;
        throw toPortError(error, "The submission could not be graded.");
      }
    },
    publishGrades: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const result = await liveApi.publishLearningGrades(membership.slug, input.assessmentId, {
          learnerIds: input.learnerIds,
          reason: input.reason,
        });
        return {
          status: "published",
          message:
            result.count === 0
              ? "No grade was eligible for release."
              : `${result.count} grade${result.count === 1 ? "" : "s"} released.`,
          requestId: input.assessmentId,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to release grades.");
        if (failure) return failure;
        throw toPortError(error, "The grades could not be released.");
      }
    },
    saveAnnouncement: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session, input.tenantSlug);
        const saved = await liveApi.saveAnnouncement(membership.slug, {
          subject: input.subject,
          body: input.body,
          audience: input.audience,
          scheduledAt: input.scheduledAt || null,
        });
        return {
          status: "saved",
          message: "Announcement saved as a draft. Nothing was sent.",
          requestId: saved.announcement.id,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to save the announcement.");
        if (failure) return failure;
        throw toPortError(error, "The announcement could not be saved.");
      }
    },
    publishAnnouncement: async ({ tenantSlug, announcementId }) => {
      try {
        const published = await liveApi.publishAnnouncement(tenantSlug, announcementId);
        return {
          status: "published",
          message: published.recipients > 0
            ? "Announcement published in the workspace."
            : "Announcement is published. No new in-app notifications were sent.",
          requestId: announcementId,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to publish the announcement.");
        if (failure) return failure;
        throw toPortError(error, "Publication could not be confirmed. Reload to check the draft before trying again.");
      }
    },
    requestMediaUpload: async (input) => {
      if (!("file" in input) || input.file.size === 0) {
        return { status: "validation_error", message: "Choose a file with a positive size.", fields: ["fileName"] };
      }
      try {
        const { file, tenantSlug, kind, signal } = input;
        const created = await liveApi.createMediaUpload(tenantSlug, {
          fileName: file.name,
          sizeBytes: file.size,
          kind,
        }, signal);
        signal?.throwIfAborted();
        await liveApi.sendMediaUpload(created, file, signal);
        signal?.throwIfAborted();
        return {
          status: "queued",
          message: "Upload accepted for scanning.",
          requestId: created.assetId,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to upload.");
        if (failure) return failure;
        if (error instanceof ApiError && error.status === 503) {
          return { status: "blocked", message: error.message };
        }
        throw toPortError(error, "Upload could not be confirmed. Check the media library before trying again.");
      }
    },
    issueCertificate: async ({ tenantSlug, certificateId: rowId, intent, reason }) => {
      const fallback = "The certificate change could not be recorded.";
      if (!tenantSlug || !rowId) return { status: "blocked", message: fallback };
      const status = intent === "revoke" ? "revoked" : "issued";
      try {
        const receipt = await liveApi.changeCertificate(tenantSlug, { rowId, intent, reason });
        if (receipt?.scope?.slug !== tenantSlug || receipt.rowId !== rowId || receipt.status !== status ||
            !isResourceId(receipt.certificateId) ||
            (intent === "revoke" && receipt.certificateId !== rowId) || typeof receipt.message !== "string") {
          throw new PortError("error", fallback);
        }
        return { status, message: receipt.message, requestId: receipt.certificateId };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to change the certificate.");
        if (failure) return failure;
        throw toPortError(error, fallback);
      }
    },
    enrollInOffering: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const result = await liveApi.applyLearningEnrollment(membership.slug, input.offeringId, {
          learnerEmail: session.user.email,
          action: input.intent,
        });
        return {
          status: "recorded",
          message: `${humanize(result.enrollment.state)} recorded for your account.`,
          requestId: result.enrollment.id,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400) {
            return { status: "validation_error", message: error.message, fields: [] };
          }
          if (error.status === 403 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "blocked", message: "Your session expired; sign in again to enroll." };
          }
        }
        throw toPortError(error, "The enrollment could not be recorded.");
      }
    },
    completeLesson: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        await liveApi.saveLearningProgress(membership.slug, input.offeringId, { lessonId: input.lessonId, seconds: 0, complete: true });
        return { status: "recorded", message: "Lesson completion saved." };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to save progress.");
        if (failure) return failure;
        throw toPortError(error, "Lesson completion could not be saved.");
      }
    },
    startAttempt: async ({ assessmentId }) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const started = await liveApi.startLearningAttempt(membership.slug, assessmentId);
        if (!started.attempt) throw new PortError("error", "The server did not open an attempt.", { retryable: false });
        return { status: "recorded", message: "Attempt started." };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to start the attempt.");
        if (failure) return failure;
        throw toPortError(error, "The attempt could not be started.");
      }
    },
    saveAttempt: async ({ tenantSlug, assessmentId, attemptId, answers, flagged }) => {
      if (!tenantSlug || !attemptId) {
        return { status: "blocked", message: "Start an attempt before saving answers." };
      }
      try {
        const receipt = await liveApi.saveLearningAttempt(tenantSlug, attemptId, { answers, flagged });
        if (receipt?.attempt?.id !== attemptId || receipt.attempt.assessmentId !== assessmentId ||
            receipt.attempt.state !== "in_progress" || !receipt.attempt.autosavedAt) {
          throw new PortError("error", "Answers could not be saved.");
        }
        return { status: "saved", message: "Answers saved." };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to save answers.");
        if (failure) return failure;
        throw toPortError(error, "Answers could not be saved.");
      }
    },
    submitAttempt: async ({ tenantSlug, assessmentId, attemptId, answers, flagged }) => {
      if (!tenantSlug || !attemptId) {
        return { status: "blocked", message: "Start an attempt before submitting answers." };
      }
      try {
        const receipt = await liveApi.submitLearningAttempt(tenantSlug, attemptId, { answers, flagged });
        const attempt = receipt?.attempt;
        if (attempt?.id !== attemptId || attempt.assessmentId !== assessmentId || !attempt.submittedAt ||
            (attempt.state !== "submitted" && attempt.state !== "graded")) {
          throw new PortError("error", "The attempt could not be submitted.");
        }
        return { status: "recorded", message: `Attempt ${attempt.attemptNumber} submitted.`, requestId: attemptId };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to submit the attempt.");
        if (failure) return failure;
        throw toPortError(error, "The attempt could not be submitted.");
      }
    },
    saveLearnerAssignment: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        const saved = await liveApi.saveLearnerSubmission(
          membership.slug,
          input.assignmentId,
          input.text,
        );
        return {
          status: "saved",
          message: saved.submission
            ? `Submission ${humanize(saved.submission.state)}.`
            : "The submission was saved.",
          requestId: saved.submission?.id ?? input.assignmentId,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to submit the assignment.");
        if (failure) return failure;
        throw toPortError(error, "The submission could not be saved.");
      }
    },
    updateNotificationPreference: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        await withSession(
          () =>
            liveApi.updateNotificationPreference(membership.slug, input.id, {
              inApp: input.inApp,
              email: input.email,
            }),
          "The notification preference could not be saved.",
        );
        return { status: "saved", message: "Notification preference saved.", requestId: input.id };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to save the preference.");
        if (failure) return failure;
        throw toPortError(error, "The notification preference could not be saved.");
      }
    },
    markNotificationRead: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        await withSession(
          () => liveApi.markNotificationRead(membership.slug, input.id),
          "The notification could not be marked read.",
        );
        return { status: "recorded", message: "Notification marked read.", requestId: input.id };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to update the notification.");
        if (failure) return failure;
        throw toPortError(error, "The notification could not be marked read.");
      }
    },
    scheduleExamSession: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        // Call the API directly (no withSession): mutationFailure needs the
        // raw ApiError status to map Go 400/403/409 into the result vocabulary.
        const scheduled = await liveApi.scheduleLearningExamSession(membership.slug, {
          courseTitle: input.courseTitle,
          poolId: input.poolId,
          title: input.title,
          questionCount: input.questionCount,
          capacity: input.capacity,
          windowStart: toInstant(input.windowStart, input.timezone) ?? input.windowStart,
          windowEnd: toInstant(input.windowEnd, input.timezone) ?? input.windowEnd,
          timezone: input.timezone,
        });
        return {
          status: "saved",
          message: `Session ${scheduled.session.title} scheduled.`,
          requestId: scheduled.session.id,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to schedule the exam.");
        if (failure) return failure;
        throw toPortError(error, "The exam session could not be scheduled.");
      }
    },
    decideExamIncident: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        // Direct call: preserve the raw ApiError status for mutationFailure.
        const result = await liveApi.decideLearningExamIncident(membership.slug, input.incidentId, {
          decision: input.decision,
          reason: input.reason,
        });
        return {
          status: "recorded",
          message: `Incident ${humanize(result.incident.state)}.`,
          requestId: result.incident.id,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to decide the incident.");
        if (failure) return failure;
        throw toPortError(error, "The incident decision could not be recorded.");
      }
    },
    grantExamAccommodation: async (input) => {
      try {
        const session = await withSession(loadSession, "Your workspace could not be loaded.");
        const membership = pickMembership(session);
        // Direct call: preserve the raw ApiError status for mutationFailure.
        const result = await liveApi.grantLearningExamAccommodation(membership.slug, input.incidentId, {
          extraMinutes: input.extraMinutes,
          expiresAt: asRfc3339(input.expiresAt),
          reason: input.reason,
        });
        return {
          status: "recorded",
          message: `${result.incident.accommodationMinutes} extra minutes granted.`,
          requestId: result.incident.id,
        };
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to grant the accommodation.");
        if (failure) return failure;
        throw toPortError(error, "The accommodation could not be granted.");
      }
    },
    signOut: async () => {
      const token = readToken();
      try {
        if (token) await liveApi.signOut();
      } catch {
        // A failed revoke must not trap the user in the session; the server
        // token still expires, and the local credential is removed below.
      } finally {
        clearToken();
      }
      return { status: "signed_out" };
    },

    sendTutorMessage: async () => unavailable("actions.sendTutorMessage"),
    stopTutorMessage: async () => unavailable("actions.stopTutorMessage"),
    runAuthoringJob: async () => unavailable("actions.runAuthoringJob"),
    insertDraft: async () => unavailable("actions.insertDraft"),
    decideSuggestion: async () => unavailable("actions.decideSuggestion"),
    updateAIProvider: async () => unavailable("actions.updateAIProvider"),
    updateAIRetention: async () => unavailable("actions.updateAIRetention"),
    updateAIConsent: async () => unavailable("actions.updateAIConsent"),
    correctAttendance: async () => unavailable("actions.correctAttendance"),
    submitCheckout: async () => unavailable("actions.submitCheckout"),
    refreshCheckoutStatus: async () => unavailable("actions.refreshCheckoutStatus"),
    reQuoteCheckout: async () => unavailable("actions.reQuoteCheckout"),
    requestRefund: async () => unavailable("actions.requestRefund"),
    saveListingPrice: async () => unavailable("actions.saveListingPrice"),
    exportCommerceReport: async () => unavailable("actions.exportCommerceReport"),
    correctSchoolAttendance: async () => unavailable("actions.correctSchoolAttendance"),
    publishReportCard: async () => unavailable("actions.publishReportCard"),
    revokeGuardianLink: async () => unavailable("actions.revokeGuardianLink"),
    lockHeGrades: async () => unavailable("actions.lockHeGrades"),
    reportCommunityPost: async () => unavailable("actions.reportCommunityPost"),
    decideModerationItem: async () => unavailable("actions.decideModerationItem"),
    overrideCompliance: async () => unavailable("actions.overrideCompliance"),
    requestReportExport: async ({ tenantSlug, definitionId, format }) => {
      const fallback = "The export could not be requested.";
      if (!tenantSlug || !definitionId) return { status: "blocked", message: fallback };
      try {
        const receipt = await liveApi.requestReportExport(tenantSlug, { definitionId, format });
        if (receipt?.scope?.slug !== tenantSlug || receipt.definitionId !== definitionId || receipt.format !== format ||
            !isResourceId(receipt.jobId) || typeof receipt.message !== "string") {
          throw new PortError("error", fallback);
        }
        if ((receipt.status === "queued" && receipt.created === true) ||
            (receipt.status === "recorded" && receipt.created === false)) {
          return { status: receipt.status, message: receipt.message, requestId: receipt.jobId };
        }
        throw new PortError("error", fallback);
      } catch (error) {
        const failure = mutationFailure(error, "Your session expired; sign in again to request the export.");
        if (failure) return failure;
        throw toPortError(error, fallback);
      }
    },
    toggleAutomationRule: async () => unavailable("actions.toggleAutomationRule"),
    // Domain modules registered in `live/actions` override the stubs above.
    ...actionPorts,
  },
};

export function createLiveRuntime(): AppRuntime {
  return { ports: livePorts, demo: false };
}
