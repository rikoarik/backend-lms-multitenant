/**
 * SYNTHETIC_FE04_FIXTURE
 *
 * Deterministic learning-management fixtures for the authorized local demo only. Every course,
 * offering, learner, question, submission, grade, media asset and certificate below is invented.
 * The module is reachable only through the demo runtime. The builders enforce role and branch
 * scope so a branch instructor never receives another branch's courses or rosters, and one
 * tenant's fixture never appears in another tenant's payload.
 */
import { PortError } from "@/lib/api/errors";
import type {
  AssignmentEditorVM,
  AssignmentSummaryVM,
  AssessmentRulesVM,
  AssessmentSummaryVM,
  BuilderSectionVM,
  CalendarEventVM,
  CertificateRowVM,
  CertificateTemplateVM,
  ChecklistItemVM,
  CourseDetailVM,
  CourseSummaryVM,
  CourseVersionVM,
  CsvPreviewVM,
  DashboardQueueVM,
  EnrollmentVM,
  EvaluationDetailVM,
  EvaluationItemVM,
  GradeCellVM,
  GradeRowVM,
  LessonBlockVM,
  LearningScopeVM,
  MediaAssetVM,
  MediaState,
  MetricVM,
  NoticeVM,
  OfferingVM,
  QuestionPoolVM,
  QuestionVM,
  RoleKey,
  RubricRowVM,
  StatusTone,
  TableVM,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";
import { DEMO_NOW } from "./fixtures";

export const LEARNING_FIXTURE_MARKER = "SYNTHETIC_FE04_FIXTURE";

export const LEARNING_NOW = DEMO_NOW;
const NOW_LABEL = "2026-12-03 09:00 (Asia/Jakarta)";

export interface LearningContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  activeBranchId: string | "all";
  actor: string;
}

/** Demo-only state: publishing a version and releasing grades changes these within the session. */
export interface LearningState {
  publishedVersions: Record<string, number>;
  publishedGrades: string[];
}

export function createLearningState(): LearningState {
  return { publishedVersions: {}, publishedGrades: [] };
}

const ROLE_LABEL: Record<RoleKey, string> = {
  owner: "Owner",
  admin: "Administrator",
  branch_admin: "Branch administrator",
  instructor: "Instructor",
  evaluator: "Evaluator",
  learner: "Learner",
  guardian: "Guardian",
  finance: "Finance",
  supervisor: "Supervisor",
  moderator: "Moderator",
  platform_admin: "Platform administrator",
  support: "Support",
};

const roleLabel = (roles: RoleKey[]): string =>
  roles.length === 0 ? "No role" : roles.map((role) => ROLE_LABEL[role]).join(" · ");

const TONE_BY_STATUS: Record<string, StatusTone> = {
  draft: "neutral",
  published: "success",
  archived: "warning",
  scheduled: "info",
  active: "success",
  full: "warning",
  canceled: "danger",
  closed: "neutral",
  superseded: "neutral",
  ready: "success",
  processing: "info",
  uploading: "info",
  failed: "danger",
  quarantined: "warning",
  invited: "info",
  waitlisted: "warning",
  enrolled: "success",
  withdrawn: "neutral",
  revoked: "danger",
  expired: "neutral",
  ungraded: "warning",
  in_review: "info",
  graded: "success",
  eligible: "info",
  pending: "warning",
  issued: "success",
  not_submitted: "neutral",
  submitted: "info",
  revised: "accent",
  withheld: "danger",
  open: "success",
};

function label(value: string): string {
  return value.replaceAll("_", " ").replace(/^\w/, (letter) => letter.toUpperCase());
}

function grantsFor(roles: RoleKey[]): LearningScopeVM["grants"] {
  const owner = roles.includes("owner");
  const admin = roles.includes("admin");
  const branchAdmin = roles.includes("branch_admin");
  const instructor = roles.includes("instructor");
  const evaluator = roles.includes("evaluator");
  const full = owner || admin;
  const teaching = full || branchAdmin || instructor;
  return {
    author: teaching,
    publish: teaching,
    offerings: teaching,
    enrollments: teaching,
    questionBank: teaching,
    assessments: teaching,
    assignments: teaching,
    evaluation: teaching || evaluator,
    grades: teaching || evaluator,
    gradesPublish: teaching || evaluator,
    calendar: teaching,
    media: teaching,
    certificates: full,
    teach: teaching || evaluator,
  };
}

export function learningGrants(roles: RoleKey[]): LearningScopeVM["grants"] {
  return grantsFor(roles);
}

function branchName(ctx: LearningContextInput): string {
  if (ctx.activeBranchId === "all") return "All permitted branches";
  return ctx.tenant.branches.find((branch) => branch.id === ctx.activeBranchId)?.name ?? "All permitted branches";
}

export function buildLearningScope(ctx: LearningContextInput): LearningScopeVM {
  const scoped = ctx.activeBranchId !== "all";
  const notices: string[] = [];
  if (scoped) {
    notices.push(
      `Branch scope: ${branchName(ctx)} only. Courses, rosters and submissions from other branches are not returned, and the scope never widens your role.`,
    );
  }
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.tenant.preset,
    lifecycle: ctx.tenant.lifecycle,
    roleLabel: roleLabel(ctx.roles),
    branchLabel: branchName(ctx),
    branchScope: scoped ? "single" : "all",
    scopeNotice: notices.length > 0 ? notices.join(" ") : undefined,
    grants: grantsFor(ctx.roles),
  };
}

/** Demo presentation gate. The Go API must re-check every entitlement. */
const SCREEN_ROLES: Record<string, RoleKey[]> = {
  "LR-01": ["owner", "admin", "branch_admin", "instructor"],
  "LR-02": ["owner", "admin", "branch_admin", "instructor"],
  "LR-03": ["owner", "admin", "branch_admin", "instructor"],
  "LR-04": ["owner", "admin", "branch_admin", "instructor"],
  "LR-05": ["owner", "admin", "branch_admin", "instructor"],
  "LR-06": ["owner", "admin", "branch_admin", "instructor"],
  "LR-07": ["owner", "admin", "branch_admin", "instructor"],
  "LR-08": ["owner", "admin", "branch_admin", "instructor"],
  "LR-09": ["owner", "admin", "instructor", "evaluator"],
  "LR-10": ["owner", "admin", "instructor", "evaluator"],
  "LR-11": ["owner", "admin", "branch_admin", "instructor"],
  "LR-12": ["owner", "admin", "branch_admin", "instructor"],
  "LR-13": ["owner", "admin"],
  "LR-14": ["owner", "admin", "branch_admin", "instructor", "evaluator"],
};

export function assertLearningAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = SCREEN_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This role does not include the requested learning-management area.");
  }
}

// ---------------------------------------------------------------------------
// Seed shapes
// ---------------------------------------------------------------------------

interface CourseSeed {
  summary: Omit<CourseSummaryVM, "statusLabel" | "tone" | "versionLabel" | "branchLabel" | "visibilityLabel">;
  detail: Omit<
    CourseDetailVM,
    "statusLabel" | "tone" | "publishedVersion" | "draftVersion" | "branchLabel" | "visibilityLabel" | "lastSavedAt"
  >;
  branchIds: string[];
  lastSavedAt: string;
}

interface VersionSeed {
  version: number;
  status: CourseVersionVM["status"];
  publishedAt: string | null;
  author: string;
  changeSummary: string[];
}

interface SectionSeed {
  id: string;
  title: string;
  lessons: (Omit<BuilderSectionVM["lessons"][number], "stateLabel" | "tone"> & { state: BuilderSectionVM["lessons"][number]["state"] })[];
}

interface OfferingSeed extends Omit<OfferingVM, "branchLabel" | "statusLabel" | "tone" | "rosterHref" | "modeLabel" | "seatsLeft"> {
  branchIds: string[];
}

interface AssessmentSeed extends Omit<AssessmentSummaryVM, "statusLabel" | "tone" | "releaseLabel" | "poolSize"> {
  branchIds: string[];
  rules: AssessmentRulesVM;
  validation: ChecklistItemVM[];
}

interface AssignmentSeed extends Omit<AssignmentSummaryVM, "statusLabel" | "tone"> {
  branchIds: string[];
  editor: AssignmentEditorVM;
}

interface SubmissionSeed {
  item: EvaluationItemVM;
  branchIds: string[];
  detail: EvaluationDetailVM;
}

interface CalendarSeed extends CalendarEventVM {
  branchIds: string[];
}

interface MediaSeed extends MediaAssetVM {
  branchIds: string[];
}

interface CertificateRowSeed extends CertificateRowVM {
  branchIds: string[];
}

interface LiveSeed {
  id: string;
  title: string;
  startAt: string;
  timezone: string;
  status: "upcoming" | "live" | "canceled";
  branchIds: string[];
}

interface TenantFixture {
  courses: CourseSeed[];
  versions: Record<string, VersionSeed[]>;
  outline: Record<string, SectionSeed[]>;
  blocks: Record<string, LessonBlockVM[]>;
  offerings: OfferingSeed[];
  enrollments: Record<string, EnrollmentVM[]>;
  pools: (QuestionPoolVM & { branchIds: string[] })[];
  questions: (QuestionVM & { branchIds: string[] })[];
  importPreview: CsvPreviewVM;
  assessments: AssessmentSeed[];
  assignments: AssignmentSeed[];
  submissions: SubmissionSeed[];
  gradeAssessments: { id: string; title: string; maxPoints: number }[];
  gradeRows: (GradeRowVM & { branchIds: string[] })[];
  calendar: CalendarSeed[];
  media: MediaSeed[];
  certTemplates: CertificateTemplateVM[];
  certRows: CertificateRowSeed[];
  live: LiveSeed[];
}

// Shared synthetic import preview with two deliberate bad rows.
const IMPORT_PREVIEW: CsvPreviewVM = {
  fileName: "algebra-question-import.csv",
  columns: ["type", "prompt", "answer", "points"],
  rows: [
    { type: "single_choice", prompt: "Solve 2x + 3 = 11", answer: "x = 4", points: "2" },
    { type: "multi_choice", prompt: "Select every prime number", answer: "2;3;5", points: "3" },
    { type: "single_choice", prompt: "Which graph is linear?", answer: "", points: "2" },
    { type: "numeric", prompt: "Simplify 6/8 as a decimal", answer: "0.75", points: "1" },
    { type: "short_answer", prompt: "Explain the distributive property", answer: "a(b+c) = ab + ac", points: "two" },
  ],
  issues: [
    { row: 3, field: "answer", message: "A single-choice question needs a correct option.", severity: "error" },
    { row: 5, field: "points", message: "Points must be a whole number.", severity: "error" },
  ],
  summary: { valid: 3, warnings: 0, errors: 2 },
};

const BLOCK_TYPES: { value: LessonBlockVM["kind"]; label: string; note: string }[] = [
  { value: "heading", label: "Heading", note: "Semantic heading inside the lesson body." },
  { value: "paragraph", label: "Paragraph", note: "Plain text; rendered with the reading scale." },
  { value: "image", label: "Image", note: "Alternative text is required before publish." },
  { value: "video", label: "Video", note: "Captions are required before publish." },
  { value: "pdf", label: "PDF", note: "Opens in the accessible document viewer." },
  { value: "audio", label: "Audio", note: "A transcript is required before publish." },
  { value: "embed", label: "Embed", note: "Only allowlisted providers can be embedded." },
  { value: "quiz", label: "Quiz reference", note: "References a question pool; answers never render here." },
];

// ---------------------------------------------------------------------------
// Nusantara fixtures (primary tenant)
// ---------------------------------------------------------------------------

function nusantaraFixture(): TenantFixture {
  const courses: CourseSeed[] = [
    {
      summary: {
        id: "c_algebra",
        title: "Algebra foundations",
        status: "published",
        version: 3,
        sections: 3,
        lessons: 12,
        owner: "Sari Wulandari",
        updatedAt: "2026-12-03 08:52 (Asia/Jakarta)",
        visibility: "tenant",
      },
      detail: {
        id: "c_algebra",
        title: "Algebra foundations",
        objective: "Build confidence with linear equations, fractions and graphs before the term assessment.",
        locale: "en",
        visibility: "tenant",
        prerequisite: "None",
        completionRule: "Complete all 12 lessons and pass the final assessment at 70 or above.",
        owner: "Sari Wulandari",
        status: "published",
        validation: [],
      },
      branchIds: ["b_jkt"],
      lastSavedAt: "2026-12-03 08:52 (Asia/Jakarta)",
    },
    {
      summary: {
        id: "c_science",
        title: "Science practicals",
        status: "draft",
        version: 1,
        sections: 2,
        lessons: 7,
        owner: "Sari Wulandari",
        updatedAt: "2026-12-02 16:18 (Asia/Jakarta)",
        visibility: "private",
      },
      detail: {
        id: "c_science",
        title: "Science practicals",
        objective: "Prepare safe, repeatable laboratory work for the second semester.",
        locale: "en",
        visibility: "private",
        prerequisite: "Algebra foundations",
        completionRule: "Complete every required practical log and one graded report.",
        owner: "Sari Wulandari",
        status: "draft",
        validation: [],
      },
      branchIds: ["b_bdg"],
      lastSavedAt: "2026-12-02 16:18 (Asia/Jakarta)",
    },
    {
      summary: {
        id: "c_leadership",
        title: "Leadership essentials",
        status: "published",
        version: 2,
        sections: 2,
        lessons: 6,
        owner: "Rani Prameswari",
        updatedAt: "2026-11-28 10:05 (Asia/Jakarta)",
        visibility: "tenant",
      },
      detail: {
        id: "c_leadership",
        title: "Leadership essentials",
        objective: "Practice feedback, delegation and inclusive team rituals for new coordinators.",
        locale: "en",
        visibility: "tenant",
        prerequisite: "None",
        completionRule: "Complete all lessons and submit the reflection assignment.",
        owner: "Rani Prameswari",
        status: "published",
        validation: [],
      },
      branchIds: ["b_bdg"],
      lastSavedAt: "2026-11-28 10:05 (Asia/Jakarta)",
    },
    {
      summary: {
        id: "c_onboarding",
        title: "New staff onboarding",
        status: "archived",
        version: 4,
        sections: 3,
        lessons: 10,
        owner: "Bagus Hartono",
        updatedAt: "2026-10-19 14:40 (Asia/Jakarta)",
        visibility: "tenant",
      },
      detail: {
        id: "c_onboarding",
        title: "New staff onboarding",
        objective: "Introduce policies, tools and safeguarding expectations for new staff.",
        locale: "en",
        visibility: "tenant",
        prerequisite: "None",
        completionRule: "Complete every policy acknowledgement and the safety quiz.",
        owner: "Bagus Hartono",
        status: "archived",
        validation: [],
      },
      branchIds: ["b_jkt", "b_bdg"],
      lastSavedAt: "2026-10-19 14:40 (Asia/Jakarta)",
    },
  ];

  const outline: Record<string, SectionSeed[]> = {
    c_algebra: [
      {
        id: "sec_algebra_1",
        title: "Expressions and equations",
        lessons: [
          { id: "les_alg_1", title: "What makes an equation", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "12 min", blocksCount: 5, state: "ready" },
          { id: "les_alg_2", title: "Solving one-step equations", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "18 min", blocksCount: 6, state: "missing_caption" },
          { id: "les_alg_3", title: "Practice set A", kind: "quiz", kindLabel: "Quiz", required: true, durationLabel: "10 min", blocksCount: 1, state: "ready" },
        ],
      },
      {
        id: "sec_algebra_2",
        title: "Fractions and decimals",
        lessons: [
          { id: "les_alg_4", title: "Equivalent fractions", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "14 min", blocksCount: 4, state: "ready" },
          { id: "les_alg_5", title: "Practice set B", kind: "quiz", kindLabel: "Quiz", required: true, durationLabel: "10 min", blocksCount: 1, state: "ready" },
          { id: "les_alg_6", title: "Reflection", kind: "assignment", kindLabel: "Assignment", required: false, durationLabel: "20 min", blocksCount: 1, state: "empty" },
        ],
      },
      {
        id: "sec_algebra_3",
        title: "Graphs and review",
        lessons: [
          { id: "les_alg_7", title: "Plotting points", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "16 min", blocksCount: 5, state: "ready" },
          { id: "les_alg_8", title: "Final review", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "22 min", blocksCount: 3, state: "ready" },
        ],
      },
    ],
    c_science: [
      {
        id: "sec_science_1",
        title: "Safety first",
        lessons: [
          { id: "les_sci_1", title: "Lab safety briefing", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "15 min", blocksCount: 4, state: "missing_caption" },
          { id: "les_sci_2", title: "Equipment check", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "10 min", blocksCount: 2, state: "missing_media" },
        ],
      },
      {
        id: "sec_science_2",
        title: "Practical work",
        lessons: [
          { id: "les_sci_3", title: "Recording observations", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "20 min", blocksCount: 4, state: "empty" },
        ],
      },
    ],
    c_leadership: [
      {
        id: "sec_lead_1",
        title: "Feedback that works",
        lessons: [
          { id: "les_lead_1", title: "The feedback loop", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "12 min", blocksCount: 3, state: "ready" },
          { id: "les_lead_2", title: "Practice conversation", kind: "content", kindLabel: "Lesson", required: false, durationLabel: "18 min", blocksCount: 3, state: "ready" },
        ],
      },
      {
        id: "sec_lead_2",
        title: "Delegation",
        lessons: [
          { id: "les_lead_3", title: "Choosing what to delegate", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "14 min", blocksCount: 3, state: "ready" },
        ],
      },
    ],
    c_onboarding: [
      {
        id: "sec_onb_1",
        title: "Policies",
        lessons: [
          { id: "les_onb_1", title: "Safeguarding policy", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "10 min", blocksCount: 2, state: "ready" },
        ],
      },
    ],
  };

  const blocks: Record<string, LessonBlockVM[]> = {
    les_alg_1: [
      { id: "blk_a1_1", kind: "heading", kindLabel: "Heading", title: "What makes an equation", required: true, note: "Rendered as an h2 inside the lesson body." },
      { id: "blk_a1_2", kind: "paragraph", kindLabel: "Paragraph", title: "An equation states that two expressions are equal.", body: "We solve an equation by applying the same operation to both sides until the variable is isolated.", required: true, note: "Plain text, no embedded HTML." },
      { id: "blk_a1_3", kind: "video", kindLabel: "Video", title: "Balance model walkthrough", captions: "auto-draft only", sourceStatus: "ready", sourceStatusLabel: "Ready", required: true, note: "Captions need human review before publish." },
      { id: "blk_a1_4", kind: "image", kindLabel: "Image", title: "Balance scale diagram", alt: "", sourceStatus: "ready", sourceStatusLabel: "Ready", required: true, note: "Alternative text is empty; publish is blocked until it is written." },
      { id: "blk_a1_5", kind: "quiz", kindLabel: "Quiz reference", title: "Check your understanding", required: false, note: "References Practice set A. Answers never render in the learner player." },
    ],
    les_alg_2: [
      { id: "blk_a2_1", kind: "heading", kindLabel: "Heading", title: "Solving one-step equations", required: true, note: "Semantic heading." },
      { id: "blk_a2_2", kind: "video", kindLabel: "Video", title: "Worked examples", captions: "missing", sourceStatus: "ready", sourceStatusLabel: "Ready", required: true, note: "Captions are missing; publish stays blocked." },
      { id: "blk_a2_3", kind: "pdf", kindLabel: "PDF", title: "Practice worksheet", sourceStatus: "ready", sourceStatusLabel: "Ready", required: false, note: "Document viewer with text layer." },
    ],
    les_sci_1: [
      { id: "blk_s1_1", kind: "video", kindLabel: "Video", title: "Safety briefing", captions: "missing", sourceStatus: "ready", sourceStatusLabel: "Ready", required: true, note: "Captions were never supplied." },
      { id: "blk_s1_2", kind: "embed", kindLabel: "Embed", title: "External simulation", embedAllowlisted: false, required: true, note: "Provider is not on the embed allowlist." },
    ],
    les_sci_2: [
      { id: "blk_s2_1", kind: "video", kindLabel: "Video", title: "Equipment walkthrough", sourceStatus: "processing", sourceStatusLabel: "Processing", required: true, note: "Media is still processing; it cannot be attached." },
    ],
    les_lead_1: [
      { id: "blk_l1_1", kind: "paragraph", kindLabel: "Paragraph", title: "Feedback is a two-way loop.", body: "Ask, listen, agree on one next step, then follow up.", required: true, note: "No external media." },
    ],
    les_onb_1: [
      { id: "blk_o1_1", kind: "paragraph", kindLabel: "Paragraph", title: "Safeguarding summary", body: "Every staff member reports concerns through the designated channel.", required: true, note: "Archived course; editing is disabled." },
    ],
  };

  const validation: Record<string, ChecklistItemVM[]> = {
    c_algebra: [
      { id: "v_alg_perm", label: "Permission and visibility", description: "Tenant visibility is allowed for this course.", state: "done" },
      { id: "v_alg_prereq", label: "Prerequisites are acyclic", description: "No prerequisite chain loops back to this course.", state: "done" },
      { id: "v_alg_media", label: "Media captions", description: "One video still has auto-draft captions. Publishing is allowed but the accessibility note is carried forward.", state: "active", help: "Review captions before the next major version." },
      { id: "v_alg_scoring", label: "Assessment rules", description: "The final assessment has a release policy and passing score.", state: "done" },
    ],
    c_science: [
      { id: "v_sci_caption", label: "Required video captions", description: "The safety briefing video has no captions.", state: "blocked" },
      { id: "v_sci_section", label: "Empty section", description: "Practical work has a lesson with no content blocks.", state: "blocked" },
      { id: "v_sci_prereq", label: "Broken prerequisite", description: "The prerequisite course is not visible to the target cohort.", state: "blocked" },
    ],
    c_leadership: [
      { id: "v_lead_perm", label: "Permission and visibility", description: "Tenant visibility is allowed.", state: "done" },
      { id: "v_lead_media", label: "Media captions", description: "Every required video has reviewed captions.", state: "done" },
    ],
    c_onboarding: [
      { id: "v_onb_archive", label: "Archived course", description: "Archived courses are read-only; publish requires a restored draft.", state: "blocked" },
    ],
  };

  for (const course of courses) {
    course.detail.validation = validation[course.summary.id] ?? [];
  }

  const versions: Record<string, VersionSeed[]> = {
    c_algebra: [
      { version: 1, status: "superseded", publishedAt: "2026-09-14 11:00 (Asia/Jakarta)", author: "Sari Wulandari", changeSummary: ["First published outline"] },
      { version: 2, status: "superseded", publishedAt: "2026-10-21 09:20 (Asia/Jakarta)", author: "Sari Wulandari", changeSummary: ["Added practice set B", "Rebalanced section 2"] },
      { version: 3, status: "published", publishedAt: "2026-11-18 15:10 (Asia/Jakarta)", author: "Sari Wulandari", changeSummary: ["New graphs section", "Captions reviewed on two videos"] },
      { version: 4, status: "draft", publishedAt: null, author: "Sari Wulandari", changeSummary: ["Draft: shorter practice set B", "Draft: new final review lesson"] },
    ],
    c_science: [{ version: 1, status: "draft", publishedAt: null, author: "Sari Wulandari", changeSummary: ["Initial draft, not publishable"] }],
    c_leadership: [
      { version: 1, status: "superseded", publishedAt: "2026-08-02 10:30 (Asia/Jakarta)", author: "Rani Prameswari", changeSummary: ["First release"] },
      { version: 2, status: "published", publishedAt: "2026-11-28 10:05 (Asia/Jakarta)", author: "Rani Prameswari", changeSummary: ["Added delegation section"] },
    ],
    c_onboarding: [
      { version: 1, status: "superseded", publishedAt: "2026-02-11 09:00 (Asia/Jakarta)", author: "Bagus Hartono", changeSummary: ["Initial release"] },
      { version: 2, status: "superseded", publishedAt: "2026-05-19 09:00 (Asia/Jakarta)", author: "Bagus Hartono", changeSummary: ["Policy refresh"] },
      { version: 3, status: "superseded", publishedAt: "2026-08-01 09:00 (Asia/Jakarta)", author: "Bagus Hartono", changeSummary: ["Safety quiz added"] },
      { version: 4, status: "published", publishedAt: "2026-10-19 14:40 (Asia/Jakarta)", author: "Bagus Hartono", changeSummary: ["Final published version before archive"] },
    ],
  };

  const offerings: OfferingSeed[] = [
    {
      id: "off_algebra_jkt",
      courseId: "c_algebra",
      courseTitle: "Algebra foundations",
      mode: "instructor_led",
      cohort: "JKT-2026-A",
      scheduleLabel: "2026-12-08 → 2027-01-30",
      startAt: "2026-12-08T08:00:00+07:00",
      endAt: "2027-01-30T17:00:00+07:00",
      timezone: "Asia/Jakarta",
      capacity: 30,
      enrolled: 24,
      status: "scheduled",
      enrollmentPolicy: "Invitation required; waitlist opens when full",
      accessDuration: "Until 2027-02-28",
      branchIds: ["b_jkt"],
    },
    {
      id: "off_science_bdg",
      courseId: "c_science",
      courseTitle: "Science practicals",
      mode: "self_paced",
      cohort: null,
      scheduleLabel: "Open enrollment",
      startAt: null,
      endAt: null,
      timezone: "Asia/Jakarta",
      capacity: 100,
      enrolled: 12,
      status: "draft",
      enrollmentPolicy: "Self-enrollment after publication",
      accessDuration: "180 days from enrollment",
      branchIds: ["b_bdg"],
    },
    {
      id: "off_algebra_full",
      courseId: "c_algebra",
      courseTitle: "Algebra foundations",
      mode: "cohort",
      cohort: "BDG-2026-C",
      scheduleLabel: "2027-01-05 → 2027-03-01",
      startAt: "2027-01-05T08:00:00+07:00",
      endAt: "2027-03-01T17:00:00+07:00",
      timezone: "Asia/Jakarta",
      capacity: 25,
      enrolled: 25,
      status: "full",
      enrollmentPolicy: "Waitlist only; invites reopen when a seat is released",
      accessDuration: "Until 2027-04-15",
      branchIds: ["b_bdg"],
    },
  ];

  const enrollments: Record<string, EnrollmentVM[]> = {
    off_algebra_jkt: [
      { id: "enr_001", learnerName: "Citra Dewi", learnerEmail: "citra@student.example", state: "enrolled", stateLabel: "Enrolled", tone: "success", waitlistPosition: null, invitedAt: "2026-11-21 09:12 (Asia/Jakarta)" },
      { id: "enr_002", learnerName: "Dimas Aryo", learnerEmail: "dimas@student.example", state: "enrolled", stateLabel: "Enrolled", tone: "success", waitlistPosition: null, invitedAt: "2026-11-21 09:14 (Asia/Jakarta)" },
      { id: "enr_003", learnerName: "Eka Putri", learnerEmail: "eka@student.example", state: "invited", stateLabel: "Invited", tone: "info", waitlistPosition: null, invitedAt: "2026-12-01 10:00 (Asia/Jakarta)", note: "Invitation expires 2026-12-08." },
      { id: "enr_004", learnerName: "Gilang Ramadhan", learnerEmail: "gilang@student.example", state: "waitlisted", stateLabel: "Waitlisted", tone: "warning", waitlistPosition: 1, invitedAt: "2026-11-30 14:20 (Asia/Jakarta)", note: "Seat order is deterministic for the demo." },
      { id: "enr_005", learnerName: "Hana Safira", learnerEmail: "hana@student.example", state: "revoked", stateLabel: "Revoked", tone: "danger", waitlistPosition: null, invitedAt: "2026-11-12 08:30 (Asia/Jakarta)", note: "Revoked 2026-11-30: moved to another cohort." },
    ],
    off_science_bdg: [
      { id: "enr_101", learnerName: "Rizky Pratama", learnerEmail: "rizky@student.example", state: "enrolled", stateLabel: "Enrolled", tone: "success", waitlistPosition: null, invitedAt: "2026-11-26 11:00 (Asia/Jakarta)" },
      { id: "enr_102", learnerName: "Putri Anggraini", learnerEmail: "putri@student.example", state: "expired", stateLabel: "Expired", tone: "neutral", waitlistPosition: null, invitedAt: "2026-11-04 09:00 (Asia/Jakarta)", note: "Invitation expired; no enrollment was created." },
    ],
    off_algebra_full: [
      { id: "enr_201", learnerName: "Rizky Pratama", learnerEmail: "rizky@student.example", state: "enrolled", stateLabel: "Enrolled", tone: "success", waitlistPosition: null, invitedAt: "2026-11-10 09:00 (Asia/Jakarta)" },
      { id: "enr_202", learnerName: "Putri Anggraini", learnerEmail: "putri@student.example", state: "enrolled", stateLabel: "Enrolled", tone: "success", waitlistPosition: null, invitedAt: "2026-11-10 09:05 (Asia/Jakarta)" },
      { id: "enr_203", learnerName: "Fajar Nugraha", learnerEmail: "fajar@student.example", state: "waitlisted", stateLabel: "Waitlisted", tone: "warning", waitlistPosition: 1, invitedAt: "2026-12-02 07:40 (Asia/Jakarta)", note: "Offering is full." },
    ],
  };

  const pools: (QuestionPoolVM & { branchIds: string[] })[] = [
    { id: "p_algebra_core", label: "Algebra core pool", subject: "Algebra", questionCount: 3, note: "Three reviewed questions; enough for a three-question assessment.", branchIds: ["b_jkt"] },
    { id: "p_science_practical", label: "Science practical pool", subject: "Science", questionCount: 1, note: "Only one approved question; a five-question assessment cannot draw from this pool.", branchIds: ["b_bdg"] },
  ];

  const questions: (QuestionVM & { branchIds: string[] })[] = [
    {
      id: "q_linear_1",
      type: "single_choice",
      typeLabel: "Single choice",
      subject: "Algebra",
      difficulty: "easy",
      difficultyLabel: "Easy",
      usageLabel: "4 assessments",
      usageCount: 4,
      prompt: "Solve 2x + 3 = 11. Which value of x is correct?",
      answer: "x = 4",
      answerVisible: true,
      points: 2,
      poolIds: ["p_algebra_core"],
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
    },
    {
      id: "q_linear_2",
      type: "multi_choice",
      typeLabel: "Multiple choice",
      subject: "Algebra",
      difficulty: "medium",
      difficultyLabel: "Medium",
      usageLabel: "2 assessments",
      usageCount: 2,
      prompt: "Select every expression that is equivalent to 2(x + 3).",
      answer: "2x + 6; 2x + 3 + 3",
      answerVisible: true,
      points: 3,
      poolIds: ["p_algebra_core"],
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
    },
    {
      id: "q_fraction_1",
      type: "numeric",
      typeLabel: "Numeric",
      subject: "Algebra",
      difficulty: "medium",
      difficultyLabel: "Medium",
      usageLabel: "3 assessments",
      usageCount: 3,
      prompt: "Write 6/8 as a decimal.",
      answer: "0.75",
      answerVisible: true,
      points: 1,
      poolIds: ["p_algebra_core"],
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
    },
    {
      id: "q_science_1",
      type: "short_answer",
      typeLabel: "Short answer",
      subject: "Science",
      difficulty: "hard",
      difficultyLabel: "Hard",
      usageLabel: "1 assessment",
      usageCount: 1,
      prompt: "Describe two safety checks before heating a liquid in a test tube.",
      answer: "Point the tube away from people; use goggles and a holder; never fill more than one third.",
      answerVisible: true,
      points: 5,
      poolIds: ["p_science_practical"],
      branchLabel: "Bandung Campus",
      branchIds: ["b_bdg"],
    },
  ];

  const assessments: AssessmentSeed[] = [
    {
      id: "as_algebra_quiz1",
      title: "Algebra check-in",
      courseTitle: "Algebra foundations",
      attempts: 2,
      timeLimitMinutes: 45,
      questionCount: 3,
      passScore: 70,
      totalPoints: 100,
      release: "manual",
      status: "published",
      branchIds: ["b_jkt"],
      rules: {
        attempts: 2,
        attemptsOptions: [1, 2, 3],
        timeLimitMinutes: 45,
        poolId: "p_algebra_core",
        poolOptions: [
          { value: "p_algebra_core", label: "Algebra core pool", size: 3 },
          { value: "p_science_practical", label: "Science practical pool", size: 1 },
        ],
        questionCount: 3,
        randomize: true,
        passScore: 70,
        totalPoints: 100,
        release: "manual",
        releaseOptions: [
          { value: "immediate", label: "Immediately after submission", note: "Only for low-stakes practice." },
          { value: "after_close", label: "After the assessment window closes", note: "Prevents score sharing during the window." },
          { value: "manual", label: "Manual release by an instructor", note: "Required when results need review." },
        ],
        allowedResources: ["Calculator", "Formula sheet"],
        aiRestriction: "AI tutor is disabled during the attempt; no answer assistance is available.",
      },
      validation: [
        { id: "arv_pool", label: "Pool covers the question count", description: "3 questions are available for 3 slots.", state: "done" },
        { id: "arv_pass", label: "Pass score within total points", description: "70 of 100 points.", state: "done" },
        { id: "arv_release", label: "Release policy set", description: "Results are released manually after review.", state: "done" },
      ],
    },
    {
      id: "as_algebra_final",
      title: "Algebra final",
      courseTitle: "Algebra foundations",
      attempts: 1,
      timeLimitMinutes: 90,
      questionCount: 3,
      passScore: 75,
      totalPoints: 100,
      release: "after_close",
      status: "draft",
      branchIds: ["b_jkt"],
      rules: {
        attempts: 1,
        attemptsOptions: [1, 2, 3],
        timeLimitMinutes: 90,
        poolId: "p_algebra_core",
        poolOptions: [
          { value: "p_algebra_core", label: "Algebra core pool", size: 3 },
          { value: "p_science_practical", label: "Science practical pool", size: 1 },
        ],
        questionCount: 3,
        randomize: false,
        passScore: 75,
        totalPoints: 100,
        release: "after_close",
        releaseOptions: [
          { value: "immediate", label: "Immediately after submission", note: "Only for low-stakes practice." },
          { value: "after_close", label: "After the assessment window closes", note: "Prevents score sharing during the window." },
          { value: "manual", label: "Manual release by an instructor", note: "Required when results need review." },
        ],
        allowedResources: [],
        aiRestriction: "AI tutor is disabled during the attempt.",
      },
      validation: [
        { id: "arv_pool2", label: "Pool covers the question count", description: "3 questions are available for 3 slots.", state: "done" },
        { id: "arv_release2", label: "Release policy set", description: "Results release after the window closes.", state: "done" },
      ],
    },
    {
      id: "as_science_check",
      title: "Practical safety check",
      courseTitle: "Science practicals",
      attempts: 1,
      timeLimitMinutes: 30,
      questionCount: 5,
      passScore: 80,
      totalPoints: 50,
      release: "immediate",
      status: "draft",
      branchIds: ["b_bdg"],
      rules: {
        attempts: 1,
        attemptsOptions: [1, 2, 3],
        timeLimitMinutes: 30,
        poolId: "p_science_practical",
        poolOptions: [
          { value: "p_science_practical", label: "Science practical pool", size: 1 },
          { value: "p_algebra_core", label: "Algebra core pool", size: 3 },
        ],
        questionCount: 5,
        randomize: true,
        passScore: 80,
        totalPoints: 50,
        release: "immediate",
        releaseOptions: [
          { value: "immediate", label: "Immediately after submission", note: "Only for low-stakes practice." },
          { value: "after_close", label: "After the assessment window closes", note: "Prevents score sharing during the window." },
          { value: "manual", label: "Manual release by an instructor", note: "Required when results need review." },
        ],
        allowedResources: [],
        aiRestriction: "AI tutor is disabled during the attempt.",
      },
      validation: [
        { id: "arv_pool3", label: "Pool covers the question count", description: "The pool has 1 question but 5 are requested.", state: "blocked" },
        { id: "arv_pass3", label: "Pass score within total points", description: "80 is greater than the 50 available points.", state: "blocked" },
      ],
    },
  ];

  const rubricValid: RubricRowVM[] = [
    { id: "rub_1", criterion: "Mathematical accuracy", weight: 50, levels: [{ label: "Proficient", descriptor: "Correct method and answer" }, { label: "Developing", descriptor: "Minor arithmetic slip" }] },
    { id: "rub_2", criterion: "Explanation", weight: 30, levels: [{ label: "Proficient", descriptor: "Clear reasoning" }, { label: "Developing", descriptor: "Partially explained" }] },
    { id: "rub_3", criterion: "Presentation", weight: 20, levels: [{ label: "Proficient", descriptor: "Readable working" }, { label: "Developing", descriptor: "Disorganised but legible" }] },
  ];
  const rubricInvalid: RubricRowVM[] = [
    { id: "rub_s1", criterion: "Observation record", weight: 50, levels: [{ label: "Proficient", descriptor: "Complete record" }, { label: "Developing", descriptor: "Some gaps" }] },
    { id: "rub_s2", criterion: "Safety reflection", weight: 40, levels: [{ label: "Proficient", descriptor: "Specific reflection" }, { label: "Developing", descriptor: "Generic reflection" }] },
  ];

  const assignments: AssignmentSeed[] = [
    {
      id: "asg_algebra_report",
      title: "Algebra application report",
      courseTitle: "Algebra foundations",
      status: "open",
      dueAt: "2026-12-15T23:59:00+07:00",
      timezone: "Asia/Jakarta",
      submitted: 18,
      graded: 12,
      branchIds: ["b_jkt"],
      editor: {
        id: "asg_algebra_report",
        title: "Algebra application report",
        courseId: "c_algebra",
        instructions: "Apply one linear model to a real situation, show your working and explain each step.",
        status: "open",
        dueAt: "2026-12-15T23:59:00+07:00",
        timezone: "Asia/Jakarta",
        latePolicy: "Late submissions are accepted for 48 hours with a recorded timestamp and a 10% cap.",
        feedbackMode: "Rubric plus written feedback",
        rubric: rubricValid,
        weightsTotal: 100,
        weightsValid: true,
      },
    },
    {
      id: "asg_science_log",
      title: "Practical observation log",
      courseTitle: "Science practicals",
      status: "draft",
      dueAt: "2026-12-20T23:59:00+07:00",
      timezone: "Asia/Jakarta",
      submitted: 0,
      graded: 0,
      branchIds: ["b_bdg"],
      editor: {
        id: "asg_science_log",
        title: "Practical observation log",
        courseId: "c_science",
        instructions: "Record two safe observations, the equipment used and one follow-up question.",
        status: "draft",
        dueAt: "2026-12-20T23:59:00+07:00",
        timezone: "Asia/Jakarta",
        latePolicy: "No late submissions without an approved extension.",
        feedbackMode: "Rubric only",
        rubric: rubricInvalid,
        weightsTotal: 90,
        weightsValid: false,
      },
    },
  ];

  const submissions: SubmissionSeed[] = [
    {
      item: {
        id: "sub_001",
        attemptId: "att_4401",
        learnerName: "Citra Dewi",
        courseTitle: "Algebra foundations",
        assessmentTitle: "Algebra check-in",
        submittedAt: "2026-12-02 20:14 (Asia/Jakarta)",
        status: "graded",
        statusLabel: "Graded",
        tone: "success",
        incidentFlag: false,
        scoreLabel: "82 / 100",
        branchLabel: "Jakarta Campus",
      },
      branchIds: ["b_jkt"],
      detail: {
        id: "sub_001",
        attemptId: "att_4401",
        learnerName: "Citra Dewi",
        courseTitle: "Algebra foundations",
        assessmentTitle: "Algebra check-in",
        submittedAt: "2026-12-02 20:14 (Asia/Jakarta)",
        status: "graded",
        statusLabel: "Graded",
        incident: null,
        answers: [
          {
            id: "ans_1",
            questionId: "q_ans_1",
            prompt: "Solve 2x + 3 = 11.",
            answer: "x = 4",
            correctAnswer: "x = 4",
            points: 2,
            awarded: 2,
            flag: "objective",
            flagLabel: "Objective",
          },
          {
            id: "ans_2",
            questionId: "q_ans_2",
            prompt: "Explain why both sides change equally.",
            answer: "Because we subtract three from each side, then divide each side by two.",
            correctAnswer: "The same operation must be applied to both sides to keep the equality.",
            points: 5,
            awarded: 4,
            flag: "manual",
            flagLabel: "Manual review",
          },
        ],
        rubric: [
          { criterion: "Mathematical accuracy", max: 50, awarded: 42, note: "One arithmetic slip in the second step." },
          { criterion: "Explanation", max: 30, awarded: 25, note: "Reasoning is clear but incomplete." },
          { criterion: "Presentation", max: 20, awarded: 15, note: "Working is readable." },
        ],
        feedbackDraft: "Your method is sound. Re-check the division step and name the operation in your explanation.",
        totalPoints: 100,
        gradeChangeReasonRequired: true,
        reviewPolicy: "Correct answers are visible only in this authorized review queue; learners see them only after the release policy allows it.",
      },
    },
    {
      item: {
        id: "sub_002",
        attemptId: "att_4402",
        learnerName: "Dimas Aryo",
        courseTitle: "Algebra foundations",
        assessmentTitle: "Algebra check-in",
        submittedAt: "2026-12-03 07:40 (Asia/Jakarta)",
        status: "ungraded",
        statusLabel: "Ungraded",
        tone: "warning",
        incidentFlag: false,
        scoreLabel: null,
        branchLabel: "Jakarta Campus",
      },
      branchIds: ["b_jkt"],
      detail: {
        id: "sub_002",
        attemptId: "att_4402",
        learnerName: "Dimas Aryo",
        courseTitle: "Algebra foundations",
        assessmentTitle: "Algebra check-in",
        submittedAt: "2026-12-03 07:40 (Asia/Jakarta)",
        status: "ungraded",
        statusLabel: "Ungraded",
        incident: null,
        answers: [
          {
            id: "ans_3",
            questionId: "q_ans_3",
            prompt: "Solve 6/8 as a decimal.",
            answer: "0,75",
            correctAnswer: "0.75",
            points: 1,
            awarded: null,
            flag: "objective",
            flagLabel: "Objective",
          },
          {
            id: "ans_4",
            questionId: "q_ans_4",
            prompt: "Select every equivalent expression.",
            answer: "2x + 6",
            correctAnswer: "2x + 6; 2x + 3 + 3",
            points: 3,
            awarded: null,
            flag: "manual",
            flagLabel: "Manual review",
          },
        ],
        rubric: [
          { criterion: "Mathematical accuracy", max: 50, awarded: 0, note: "" },
          { criterion: "Explanation", max: 30, awarded: 0, note: "" },
          { criterion: "Presentation", max: 20, awarded: 0, note: "" },
        ],
        feedbackDraft: "",
        totalPoints: 100,
        gradeChangeReasonRequired: false,
        reviewPolicy: "Score manually; objective items are pre-scored but never released automatically.",
      },
    },
    {
      item: {
        id: "sub_003",
        attemptId: "att_4403",
        learnerName: "Eka Putri",
        courseTitle: "Algebra foundations",
        assessmentTitle: "Algebra final",
        submittedAt: "2026-12-01 13:02 (Asia/Jakarta)",
        status: "in_review",
        statusLabel: "In review",
        tone: "info",
        incidentFlag: true,
        scoreLabel: null,
        branchLabel: "Jakarta Campus",
      },
      branchIds: ["b_jkt"],
      detail: {
        id: "sub_003",
        attemptId: "att_4403",
        learnerName: "Eka Putri",
        courseTitle: "Algebra foundations",
        assessmentTitle: "Algebra final",
        submittedAt: "2026-12-01 13:02 (Asia/Jakarta)",
        status: "in_review",
        statusLabel: "In review",
        incident: {
          label: "Incident review required",
          detail: "A reconnect event was recorded during the attempt. The server timer was authoritative; no automatic cheating verdict was made.",
          href: "/t/nusantara/exams/incidents",
          tone: "warning",
        },
        answers: [
          {
            id: "ans_5",
            questionId: "q_ans_5",
            prompt: "Explain the distributive property.",
            answer: "You multiply the outside number by each term inside.",
            correctAnswer: "a(b + c) = ab + ac",
            points: 5,
            awarded: null,
            flag: "incident",
            flagLabel: "Incident hold",
          },
        ],
        rubric: [
          { criterion: "Mathematical accuracy", max: 50, awarded: 0, note: "" },
          { criterion: "Explanation", max: 30, awarded: 0, note: "" },
          { criterion: "Presentation", max: 20, awarded: 0, note: "" },
        ],
        feedbackDraft: "",
        totalPoints: 100,
        gradeChangeReasonRequired: false,
        reviewPolicy: "An incident flag blocks automatic release; an authorized reviewer must record a decision.",
      },
    },
    {
      item: {
        id: "sub_004",
        attemptId: "att_4501",
        learnerName: "Rizky Pratama",
        courseTitle: "Science practicals",
        assessmentTitle: "Practical safety check",
        submittedAt: "2026-12-02 15:25 (Asia/Jakarta)",
        status: "ungraded",
        statusLabel: "Ungraded",
        tone: "warning",
        incidentFlag: false,
        scoreLabel: null,
        branchLabel: "Bandung Campus",
      },
      branchIds: ["b_bdg"],
      detail: {
        id: "sub_004",
        attemptId: "att_4501",
        learnerName: "Rizky Pratama",
        courseTitle: "Science practicals",
        assessmentTitle: "Practical safety check",
        submittedAt: "2026-12-02 15:25 (Asia/Jakarta)",
        status: "ungraded",
        statusLabel: "Ungraded",
        incident: null,
        answers: [
          {
            id: "ans_6",
            questionId: "q_ans_6",
            prompt: "Describe two safety checks before heating a liquid.",
            answer: "Point away and use goggles.",
            correctAnswer:
              "Point the tube away from people; use goggles and a holder; never fill more than one third.",
            points: 5,
            awarded: null,
            flag: "manual",
            flagLabel: "Manual review",
          },
        ],
        rubric: [
          { criterion: "Observation record", max: 50, awarded: 0, note: "" },
          { criterion: "Safety reflection", max: 50, awarded: 0, note: "" },
        ],
        feedbackDraft: "",
        totalPoints: 100,
        gradeChangeReasonRequired: false,
        reviewPolicy: "Same authorized review rules as every assessment.",
      },
    },
  ];

  const gradeAssessments = [
    { id: "as_algebra_quiz1", title: "Algebra check-in", maxPoints: 100 },
    { id: "as_algebra_final", title: "Algebra final", maxPoints: 100 },
  ];

  const cell = (state: GradeCellVM["state"], scoreLabel: string | null, note?: string): GradeCellVM => ({
    state,
    stateLabel: label(state),
    tone: TONE_BY_STATUS[state] ?? "neutral",
    scoreLabel,
    note,
  });

  const gradeRows: (GradeRowVM & { branchIds: string[] })[] = [
    {
      id: "gr_citra",
      learnerName: "Citra Dewi",
      learnerEmail: "citra@student.example",
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
      cells: {
        as_algebra_quiz1: cell("published", "82 / 100"),
        as_algebra_final: cell("revised", "88 / 100", "Revised after rubric review."),
      },
    },
    {
      id: "gr_dimas",
      learnerName: "Dimas Aryo",
      learnerEmail: "dimas@student.example",
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
      cells: {
        as_algebra_quiz1: cell("graded", "76 / 100"),
        as_algebra_final: cell("submitted", null),
      },
    },
    {
      id: "gr_eka",
      learnerName: "Eka Putri",
      learnerEmail: "eka@student.example",
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
      cells: {
        as_algebra_quiz1: cell("withheld", null, "Incident review is open; the score stays hidden."),
        as_algebra_final: cell("not_submitted", null),
      },
    },
    {
      id: "gr_rizky",
      learnerName: "Rizky Pratama",
      learnerEmail: "rizky@student.example",
      branchLabel: "Bandung Campus",
      branchIds: ["b_bdg"],
      cells: {
        as_algebra_quiz1: cell("graded", "91 / 100"),
        as_algebra_final: cell("not_submitted", null),
      },
    },
  ];

  const calendar: CalendarSeed[] = [
    {
      id: "ev_class_algebra",
      title: "Algebra foundations · live class",
      type: "class",
      typeLabel: "Class",
      startAt: "2026-12-08T08:00:00+07:00",
      endAt: "2026-12-08T09:30:00+07:00",
      dateLabel: "Tue 8 Dec 2026",
      timeLabel: "08:00–09:30",
      timezone: "Asia/Jakarta",
      status: "scheduled",
      statusLabel: "Scheduled",
      tone: "info",
      href: "/t/nusantara/live/sessions/lv_algebra_01/lobby",
      branchIds: ["b_jkt"],
    },
    {
      id: "ev_quiz_window",
      title: "Algebra check-in window opens",
      type: "assessment",
      typeLabel: "Assessment",
      startAt: "2026-12-10T07:00:00+07:00",
      endAt: "2026-12-10T21:00:00+07:00",
      dateLabel: "Thu 10 Dec 2026",
      timeLabel: "07:00–21:00",
      timezone: "Asia/Jakarta",
      status: "scheduled",
      statusLabel: "Scheduled",
      tone: "accent",
      href: "/t/nusantara/learning/assessments",
      branchIds: ["b_jkt"],
    },
    {
      id: "ev_live_leadership",
      title: "Leadership essentials · coaching",
      type: "live",
      typeLabel: "Live session",
      startAt: "2026-12-12T13:00:00+07:00",
      endAt: "2026-12-12T14:00:00+07:00",
      dateLabel: "Sat 12 Dec 2026",
      timeLabel: "13:00–14:00",
      timezone: "Asia/Jakarta",
      status: "canceled",
      statusLabel: "Canceled",
      tone: "danger",
      note: "Canceled by the host; attendees were notified in the demo copy.",
      branchIds: ["b_bdg"],
    },
    {
      id: "ev_deadline_report",
      title: "Algebra application report due",
      type: "deadline",
      typeLabel: "Deadline",
      startAt: "2026-12-15T23:59:00+07:00",
      endAt: "2026-12-15T23:59:00+07:00",
      dateLabel: "Tue 15 Dec 2026",
      timeLabel: "23:59",
      timezone: "Asia/Jakarta",
      status: "scheduled",
      statusLabel: "Scheduled",
      tone: "warning",
      href: "/t/nusantara/learning/assignments",
      branchIds: ["b_jkt"],
    },
  ];

  const media: MediaSeed[] = [
    {
      id: "m_video_intro",
      name: "algebra-intro-v3.mp4",
      kind: "video",
      kindLabel: "Video",
      state: "processing",
      stateLabel: "Processing",
      tone: "info",
      sizeLabel: "412 MB",
      uploadedAt: "2026-12-03 08:44 (Asia/Jakarta)",
      owner: "Sari Wulandari",
      captions: "processing",
      transcript: "processing",
      usage: "Algebra foundations · lesson 1",
      branchLabel: "Jakarta Campus",
      note: "Transcoding started 18 minutes ago. Completion is not simulated.",
      branchIds: ["b_jkt"],
    },
    {
      id: "m_video_ready",
      name: "balance-model.mp4",
      kind: "video",
      kindLabel: "Video",
      state: "ready",
      stateLabel: "Ready",
      tone: "success",
      sizeLabel: "188 MB",
      uploadedAt: "2026-11-18 14:02 (Asia/Jakarta)",
      owner: "Sari Wulandari",
      captions: "ready",
      transcript: "ready",
      usage: "Algebra foundations · lesson 2",
      branchLabel: "Jakarta Campus",
      note: "Captions reviewed; safe to attach to a draft.",
      branchIds: ["b_jkt"],
    },
    {
      id: "m_audio_welcome",
      name: "welcome-note.m4a",
      kind: "audio",
      kindLabel: "Audio",
      state: "uploading",
      stateLabel: "Uploading",
      tone: "info",
      sizeLabel: "8 MB",
      uploadedAt: "2026-12-03 08:58 (Asia/Jakarta)",
      owner: "Ayu Lestari",
      captions: "n/a",
      transcript: "missing",
      usage: "Not attached",
      branchLabel: "Jakarta Campus",
      note: "Upload reservation only; the provider has not confirmed the object.",
      branchIds: ["b_jkt"],
    },
    {
      id: "m_pdf_worksheet",
      name: "practice-worksheet.pdf",
      kind: "pdf",
      kindLabel: "PDF",
      state: "ready",
      stateLabel: "Ready",
      tone: "success",
      sizeLabel: "1.2 MB",
      uploadedAt: "2026-11-20 10:15 (Asia/Jakarta)",
      owner: "Sari Wulandari",
      captions: "n/a",
      transcript: "ready",
      usage: "Algebra foundations · lesson 2",
      branchLabel: "Jakarta Campus",
      note: "Text layer present.",
      branchIds: ["b_jkt"],
    },
    {
      id: "m_video_old",
      name: "old-intro-2024.mp4",
      kind: "video",
      kindLabel: "Video",
      state: "failed",
      stateLabel: "Failed",
      tone: "danger",
      sizeLabel: "640 MB",
      uploadedAt: "2026-10-02 09:10 (Asia/Jakarta)",
      owner: "Ayu Lestari",
      captions: "missing",
      transcript: "missing",
      usage: "Not attached",
      branchLabel: "Jakarta Campus",
      note: "Transcode failed: unsupported audio track.",
      branchIds: ["b_jkt"],
    },
    {
      id: "m_img_diagram",
      name: "lab-setup.jpg",
      kind: "image",
      kindLabel: "Image",
      state: "quarantined",
      stateLabel: "Quarantined",
      tone: "warning",
      sizeLabel: "3.4 MB",
      uploadedAt: "2026-12-01 11:33 (Asia/Jakarta)",
      owner: "Sari Wulandari",
      captions: "n/a",
      transcript: "n/a",
      usage: "Not attached",
      branchLabel: "Bandung Campus",
      note: "Malware scan flagged the file. It cannot be attached or played.",
      branchIds: ["b_bdg"],
    },
    {
      id: "m_video_archive",
      name: "2025-recap.mp4",
      kind: "video",
      kindLabel: "Video",
      state: "archived",
      stateLabel: "Archived",
      tone: "neutral",
      sizeLabel: "220 MB",
      uploadedAt: "2025-12-20 16:00 (Asia/Jakarta)",
      owner: "Bagus Hartono",
      captions: "ready",
      transcript: "ready",
      usage: "Retained; not attachable to new drafts",
      branchLabel: "All branches",
      note: "Archived assets are retained for audit; deletion is destructive and out of scope.",
      branchIds: ["b_jkt", "b_bdg"],
    },
  ];

  const certTemplates: CertificateTemplateVM[] = [
    {
      id: "tpl_algebra",
      name: "Algebra foundations completion",
      issuer: "Nusantara Institute",
      criteria: ["Course completed", "Final assessment passed at 70 or above", "Identity display name confirmed"],
      validity: "Valid for 24 months from issue",
      state: "configured",
      stateLabel: "Configured",
      tone: "success",
      missingFields: [],
    },
    {
      id: "tpl_leadership",
      name: "Leadership essentials completion",
      issuer: "Nusantara Institute",
      criteria: ["All lessons complete"],
      validity: "Not set",
      state: "missing_fields",
      stateLabel: "Missing fields",
      tone: "warning",
      missingFields: ["Authorized signatory", "Validity period"],
    },
  ];

  const certRows: CertificateRowSeed[] = [
    {
      id: "cert_row_1",
      templateId: "tpl_algebra",
      learnerName: "Citra Dewi",
      offeringTitle: "Algebra foundations · JKT-2026-A",
      completedAt: "2026-11-30 18:20 (Asia/Jakarta)",
      eligibility: "issued",
      eligibilityLabel: "Issued",
      tone: "success",
      certificateId: "cert_2026_0142",
      issuedAt: "2026-12-01 09:00 (Asia/Jakarta)",
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
    },
    {
      id: "cert_row_2",
      templateId: "tpl_algebra",
      learnerName: "Dimas Aryo",
      offeringTitle: "Algebra foundations · JKT-2026-A",
      completedAt: "2026-12-02 21:10 (Asia/Jakarta)",
      eligibility: "eligible",
      eligibilityLabel: "Eligible",
      tone: "info",
      certificateId: null,
      issuedAt: null,
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
    },
    {
      id: "cert_row_3",
      templateId: "tpl_algebra",
      learnerName: "Eka Putri",
      offeringTitle: "Algebra foundations · JKT-2026-A",
      completedAt: null,
      eligibility: "pending",
      eligibilityLabel: "Pending",
      tone: "warning",
      certificateId: null,
      issuedAt: null,
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
    },
    {
      id: "cert_row_4",
      templateId: "tpl_algebra",
      learnerName: "Gilang Ramadhan",
      offeringTitle: "Algebra foundations · JKT-2025-B",
      completedAt: "2026-11-08 12:00 (Asia/Jakarta)",
      eligibility: "revoked",
      eligibilityLabel: "Revoked",
      tone: "danger",
      certificateId: "cert_2026_0088",
      issuedAt: "2026-11-09 10:00 (Asia/Jakarta)",
      revokedReason: "Issued against a superseded completion record.",
      branchLabel: "Jakarta Campus",
      branchIds: ["b_jkt"],
    },
    {
      id: "cert_row_5",
      templateId: "tpl_leadership",
      learnerName: "Rizky Pratama",
      offeringTitle: "Leadership essentials · BDG-2026-A",
      completedAt: "2026-12-01 16:45 (Asia/Jakarta)",
      eligibility: "eligible",
      eligibilityLabel: "Eligible",
      tone: "info",
      certificateId: null,
      issuedAt: null,
      branchLabel: "Bandung Campus",
      branchIds: ["b_bdg"],
    },
  ];

  const live: LiveSeed[] = [
    { id: "lv_algebra_01", title: "Algebra foundations · live class", startAt: "2026-12-08T08:00:00+07:00", timezone: "Asia/Jakarta", status: "upcoming", branchIds: ["b_jkt"] },
    { id: "lv_leadership_02", title: "Leadership essentials · coaching", startAt: "2026-12-12T13:00:00+07:00", timezone: "Asia/Jakarta", status: "canceled", branchIds: ["b_bdg"] },
  ];

  return {
    courses,
    versions,
    outline,
    blocks,
    offerings,
    enrollments,
    pools,
    questions,
    importPreview: IMPORT_PREVIEW,
    assessments,
    assignments,
    submissions,
    gradeAssessments,
    gradeRows,
    calendar,
    media,
    certTemplates,
    certRows,
    live,
  };
}

// ---------------------------------------------------------------------------
// Aurora fixtures (second demo tenant, training center)
// ---------------------------------------------------------------------------

function auroraFixture(): TenantFixture {
  const courses: CourseSeed[] = [
    {
      summary: {
        id: "c_aurora_safety",
        title: "Workplace safety essentials",
        status: "published",
        version: 2,
        sections: 2,
        lessons: 8,
        owner: "Maya Anindita",
        updatedAt: "2026-12-01 10:20 (Asia/Jakarta)",
        visibility: "tenant",
      },
      detail: {
        id: "c_aurora_safety",
        title: "Workplace safety essentials",
        objective: "Meet the annual safety induction for studio and online cohorts.",
        locale: "en",
        visibility: "tenant",
        prerequisite: "None",
        completionRule: "Complete all lessons and pass the safety check.",
        owner: "Maya Anindita",
        status: "published",
        validation: [],
      },
      branchIds: ["b_online", "b_sby"],
      lastSavedAt: "2026-12-01 10:20 (Asia/Jakarta)",
    },
    {
      summary: {
        id: "c_aurora_service",
        title: "Customer service foundations",
        status: "draft",
        version: 1,
        sections: 2,
        lessons: 6,
        owner: "Dewi Kartika",
        updatedAt: "2026-11-30 16:44 (Asia/Jakarta)",
        visibility: "private",
      },
      detail: {
        id: "c_aurora_service",
        title: "Customer service foundations",
        objective: "Practice clear, respectful customer conversations across channels.",
        locale: "en",
        visibility: "private",
        prerequisite: "None",
        completionRule: "Complete the scenarios and one graded reflection.",
        owner: "Dewi Kartika",
        status: "draft",
        validation: [],
      },
      branchIds: ["b_online"],
      lastSavedAt: "2026-11-30 16:44 (Asia/Jakarta)",
    },
  ];

  const outline: Record<string, SectionSeed[]> = {
    c_aurora_safety: [
      {
        id: "sec_aus_1",
        title: "Everyday safety",
        lessons: [
          { id: "les_aus_1", title: "Studio hazards", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "10 min", blocksCount: 2, state: "ready" },
          { id: "les_aus_2", title: "Emergency exits", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "8 min", blocksCount: 2, state: "ready" },
        ],
      },
    ],
    c_aurora_service: [
      {
        id: "sec_auc_1",
        title: "Conversation basics",
        lessons: [
          { id: "les_auc_1", title: "Greeting and listening", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "12 min", blocksCount: 2, state: "ready" },
        ],
      },
    ],
  };

  const blocks: Record<string, LessonBlockVM[]> = {
    les_aus_1: [
      { id: "blk_aus_1", kind: "paragraph", kindLabel: "Paragraph", title: "Know the studio", body: "Identify exits, first-aid kits and the incident channel.", required: true, note: "Text-only lesson." },
    ],
    les_auc_1: [
      { id: "blk_auc_1", kind: "video", kindLabel: "Video", title: "Listening practice", captions: "ready", sourceStatus: "ready", sourceStatusLabel: "Ready", required: true, note: "Captions reviewed." },
    ],
  };

  const versions: Record<string, VersionSeed[]> = {
    c_aurora_safety: [
      { version: 1, status: "superseded", publishedAt: "2026-06-04 09:00 (Asia/Jakarta)", author: "Maya Anindita", changeSummary: ["Initial release"] },
      { version: 2, status: "published", publishedAt: "2026-12-01 10:20 (Asia/Jakarta)", author: "Maya Anindita", changeSummary: ["Emergency exit refresh"] },
    ],
    c_aurora_service: [{ version: 1, status: "draft", publishedAt: null, author: "Dewi Kartika", changeSummary: ["First draft"] }],
  };

  const offerings: OfferingSeed[] = [
    {
      id: "off_aurora_safety_online",
      courseId: "c_aurora_safety",
      courseTitle: "Workplace safety essentials",
      mode: "self_paced",
      cohort: null,
      scheduleLabel: "Open enrollment",
      startAt: null,
      endAt: null,
      timezone: "Asia/Jakarta",
      capacity: 50,
      enrolled: 31,
      status: "scheduled",
      enrollmentPolicy: "Self-enrollment after sign-in",
      accessDuration: "90 days",
      branchIds: ["b_online"],
    },
    {
      id: "off_aurora_service_sby",
      courseId: "c_aurora_service",
      courseTitle: "Customer service foundations",
      mode: "cohort",
      cohort: "SBY-2026-D",
      scheduleLabel: "2027-01-11 → 2027-02-05",
      startAt: "2027-01-11T09:00:00+07:00",
      endAt: "2027-02-05T16:00:00+07:00",
      timezone: "Asia/Jakarta",
      capacity: 18,
      enrolled: 18,
      status: "full",
      enrollmentPolicy: "Waitlist only",
      accessDuration: "Until 2027-03-01",
      branchIds: ["b_sby"],
    },
  ];

  const enrollments: Record<string, EnrollmentVM[]> = {
    off_aurora_safety_online: [
      { id: "enr_a01", learnerName: "Bima Saputra", learnerEmail: "bima@aurora.example", state: "enrolled", stateLabel: "Enrolled", tone: "success", waitlistPosition: null, invitedAt: "2026-11-20 10:00 (Asia/Jakarta)" },
      { id: "enr_a02", learnerName: "Nadia Putri", learnerEmail: "nadia@aurora.example", state: "invited", stateLabel: "Invited", tone: "info", waitlistPosition: null, invitedAt: "2026-12-02 08:00 (Asia/Jakarta)" },
    ],
    off_aurora_service_sby: [
      { id: "enr_a11", learnerName: "Bima Saputra", learnerEmail: "bima@aurora.example", state: "enrolled", stateLabel: "Enrolled", tone: "success", waitlistPosition: null, invitedAt: "2026-11-15 09:00 (Asia/Jakarta)" },
      { id: "enr_a12", learnerName: "Nadia Putri", learnerEmail: "nadia@aurora.example", state: "waitlisted", stateLabel: "Waitlisted", tone: "warning", waitlistPosition: 1, invitedAt: "2026-12-01 12:00 (Asia/Jakarta)" },
    ],
  };

  const pools: (QuestionPoolVM & { branchIds: string[] })[] = [
    { id: "p_aurora_safety", label: "Safety check pool", subject: "Safety", questionCount: 2, note: "Two reviewed questions.", branchIds: ["b_online", "b_sby"] },
  ];

  const questions: (QuestionVM & { branchIds: string[] })[] = [
    {
      id: "q_aurora_safety_1",
      type: "single_choice",
      typeLabel: "Single choice",
      subject: "Safety",
      difficulty: "easy",
      difficultyLabel: "Easy",
      usageLabel: "1 assessment",
      usageCount: 1,
      prompt: "Where is the nearest first-aid kit in the studio?",
      answer: "At the reception desk",
      answerVisible: true,
      points: 2,
      poolIds: ["p_aurora_safety"],
      branchLabel: "Online",
      branchIds: ["b_online", "b_sby"],
    },
    {
      id: "q_aurora_safety_2",
      type: "multi_choice",
      typeLabel: "Multiple choice",
      subject: "Safety",
      difficulty: "medium",
      difficultyLabel: "Medium",
      usageLabel: "1 assessment",
      usageCount: 1,
      prompt: "Select every action after an incident.",
      answer: "Make the area safe; report in the incident channel; record the time",
      answerVisible: true,
      points: 3,
      poolIds: ["p_aurora_safety"],
      branchLabel: "Online",
      branchIds: ["b_online", "b_sby"],
    },
  ];

  const assessments: AssessmentSeed[] = [
    {
      id: "as_aurora_safety",
      title: "Annual safety check",
      courseTitle: "Workplace safety essentials",
      attempts: 2,
      timeLimitMinutes: 30,
      questionCount: 2,
      passScore: 80,
      totalPoints: 100,
      release: "immediate",
      status: "published",
      branchIds: ["b_online", "b_sby"],
      rules: {
        attempts: 2,
        attemptsOptions: [1, 2, 3],
        timeLimitMinutes: 30,
        poolId: "p_aurora_safety",
        poolOptions: [{ value: "p_aurora_safety", label: "Safety check pool", size: 2 }],
        questionCount: 2,
        randomize: false,
        passScore: 80,
        totalPoints: 100,
        release: "immediate",
        releaseOptions: [
          { value: "immediate", label: "Immediately after submission", note: "Low-stakes induction check." },
          { value: "after_close", label: "After the assessment window closes", note: "Prevents score sharing." },
          { value: "manual", label: "Manual release by an instructor", note: "Requires review." },
        ],
        allowedResources: [],
        aiRestriction: "AI tutor is disabled during the attempt.",
      },
      validation: [{ id: "arv_a", label: "Pool covers the question count", description: "2 questions for 2 slots.", state: "done" }],
    },
  ];

  const rubric: RubricRowVM[] = [
    { id: "rub_a1", criterion: "Safety understanding", weight: 70, levels: [{ label: "Proficient", descriptor: "Correct and specific" }, { label: "Developing", descriptor: "Partially correct" }] },
    { id: "rub_a2", criterion: "Communication", weight: 30, levels: [{ label: "Proficient", descriptor: "Clear" }, { label: "Developing", descriptor: "Unclear" }] },
  ];

  const assignments: AssignmentSeed[] = [
    {
      id: "asg_aurora_safety",
      title: "Safety walkthrough reflection",
      courseTitle: "Workplace safety essentials",
      status: "open",
      dueAt: "2026-12-18T23:59:00+07:00",
      timezone: "Asia/Jakarta",
      submitted: 6,
      graded: 2,
      branchIds: ["b_online"],
      editor: {
        id: "asg_aurora_safety",
        title: "Safety walkthrough reflection",
        courseId: "c_aurora_safety",
        instructions: "Describe one hazard you found and the safe action you took.",
        status: "open",
        dueAt: "2026-12-18T23:59:00+07:00",
        timezone: "Asia/Jakarta",
        latePolicy: "Late work is accepted with a recorded timestamp.",
        feedbackMode: "Rubric plus written feedback",
        rubric,
        weightsTotal: 100,
        weightsValid: true,
      },
    },
  ];

  const submissions: SubmissionSeed[] = [
    {
      item: {
        id: "sub_a001",
        attemptId: "att_a101",
        learnerName: "Bima Saputra",
        courseTitle: "Workplace safety essentials",
        assessmentTitle: "Annual safety check",
        submittedAt: "2026-12-02 11:10 (Asia/Jakarta)",
        status: "graded",
        statusLabel: "Graded",
        tone: "success",
        incidentFlag: false,
        scoreLabel: "90 / 100",
        branchLabel: "Online",
      },
      branchIds: ["b_online"],
      detail: {
        id: "sub_a001",
        attemptId: "att_a101",
        learnerName: "Bima Saputra",
        courseTitle: "Workplace safety essentials",
        assessmentTitle: "Annual safety check",
        submittedAt: "2026-12-02 11:10 (Asia/Jakarta)",
        status: "graded",
        statusLabel: "Graded",
        incident: null,
        answers: [
          {
            id: "ans_a1",
            questionId: "q_ans_a1",
            prompt: "Where is the nearest first-aid kit?",
            answer: "At the reception desk",
            correctAnswer: "At the reception desk",
            points: 2,
            awarded: 2,
            flag: "objective",
            flagLabel: "Objective",
          },
        ],
        rubric: [{ criterion: "Safety understanding", max: 100, awarded: 90, note: "Specific and correct." }],
        feedbackDraft: "Clear walkthrough. Add the incident channel name next time.",
        totalPoints: 100,
        gradeChangeReasonRequired: true,
        reviewPolicy: "Authorized review only.",
      },
    },
  ];

  const gradeAssessments = [{ id: "as_aurora_safety", title: "Annual safety check", maxPoints: 100 }];
  const gradeRows: (GradeRowVM & { branchIds: string[] })[] = [
    {
      id: "gr_bima",
      learnerName: "Bima Saputra",
      learnerEmail: "bima@aurora.example",
      branchLabel: "Online",
      branchIds: ["b_online"],
      cells: {
        as_aurora_safety: { state: "published", stateLabel: "Published", tone: "success", scoreLabel: "90 / 100" },
      },
    },
    {
      id: "gr_nadia",
      learnerName: "Nadia Putri",
      learnerEmail: "nadia@aurora.example",
      branchLabel: "Surabaya Studio",
      branchIds: ["b_sby"],
      cells: {
        as_aurora_safety: { state: "submitted", stateLabel: "Submitted", tone: "info", scoreLabel: null },
      },
    },
  ];

  const calendar: CalendarSeed[] = [
    {
      id: "ev_aurora_induction",
      title: "Safety induction · online",
      type: "class",
      typeLabel: "Class",
      startAt: "2026-12-09T09:00:00+07:00",
      endAt: "2026-12-09T10:30:00+07:00",
      dateLabel: "Wed 9 Dec 2026",
      timeLabel: "09:00–10:30",
      timezone: "Asia/Jakarta",
      status: "scheduled",
      statusLabel: "Scheduled",
      tone: "info",
      branchIds: ["b_online"],
    },
  ];

  const media: MediaSeed[] = [
    {
      id: "m_aurora_safety_video",
      name: "studio-safety.mp4",
      kind: "video",
      kindLabel: "Video",
      state: "ready",
      stateLabel: "Ready",
      tone: "success",
      sizeLabel: "156 MB",
      uploadedAt: "2026-11-29 14:00 (Asia/Jakarta)",
      owner: "Maya Anindita",
      captions: "ready",
      transcript: "ready",
      usage: "Workplace safety essentials",
      branchLabel: "Online",
      note: "Captions reviewed.",
      branchIds: ["b_online"],
    },
    {
      id: "m_aurora_audio",
      name: "service-scenario.m4a",
      kind: "audio",
      kindLabel: "Audio",
      state: "processing",
      stateLabel: "Processing",
      tone: "info",
      sizeLabel: "22 MB",
      uploadedAt: "2026-12-03 08:30 (Asia/Jakarta)",
      owner: "Dewi Kartika",
      captions: "n/a",
      transcript: "processing",
      usage: "Customer service foundations",
      branchLabel: "Surabaya Studio",
      note: "Transcript generation is pending; nothing is marked complete.",
      branchIds: ["b_sby"],
    },
  ];

  const certTemplates: CertificateTemplateVM[] = [
    {
      id: "tpl_aurora_safety",
      name: "Safety induction",
      issuer: "Aurora Skills Academy",
      criteria: ["Safety check passed"],
      validity: "12 months",
      state: "configured",
      stateLabel: "Configured",
      tone: "success",
      missingFields: [],
    },
  ];
  const certRows: CertificateRowSeed[] = [
    {
      id: "cert_row_a1",
      templateId: "tpl_aurora_safety",
      learnerName: "Bima Saputra",
      offeringTitle: "Workplace safety essentials · online",
      completedAt: "2026-12-02 11:30 (Asia/Jakarta)",
      eligibility: "eligible",
      eligibilityLabel: "Eligible",
      tone: "info",
      certificateId: null,
      issuedAt: null,
      branchLabel: "Online",
      branchIds: ["b_online"],
    },
  ];

  return {
    courses,
    versions,
    outline,
    blocks,
    offerings,
    enrollments,
    pools,
    questions,
    importPreview: { ...IMPORT_PREVIEW, fileName: "aurora-safety-import.csv" },
    assessments,
    assignments,
    submissions,
    gradeAssessments,
    gradeRows,
    calendar,
    media,
    certTemplates,
    certRows,
    live: [],
  };
}

/** A minimal, tenant-local fixture for presets outside the two detailed demo tenants. */
function genericFixture(tenant: TenantSeed): TenantFixture {
  const branchIds = tenant.branches.map((branch) => branch.id);
  const courseId = `${tenant.slug}_course_1`;
  const lessonId = `${tenant.slug}_lesson_1`;
  const course: CourseSeed = {
    summary: {
      id: courseId,
      title: `${tenant.name} induction`,
      status: "draft",
      version: 1,
      sections: 1,
      lessons: 1,
      owner: "Workspace administrator",
      updatedAt: NOW_LABEL,
      visibility: "private",
    },
    detail: {
      id: courseId,
      title: `${tenant.name} induction`,
      objective: "A starter draft for this workspace; add objectives before publishing.",
      locale: "en",
      visibility: "private",
      prerequisite: "None",
      completionRule: "Not set",
      owner: "Workspace administrator",
      status: "draft",
      validation: [],
    },
    branchIds,
    lastSavedAt: NOW_LABEL,
  };
  return {
    courses: [course],
    versions: { [courseId]: [{ version: 1, status: "draft", publishedAt: null, author: "Workspace administrator", changeSummary: ["Starter draft"] }] },
    outline: {
      [courseId]: [
        {
          id: `${tenant.slug}_section_1`,
          title: "Getting started",
          lessons: [{ id: lessonId, title: "Welcome", kind: "content", kindLabel: "Lesson", required: true, durationLabel: "5 min", blocksCount: 1, state: "empty" }],
        },
      ],
    },
    blocks: {
      [lessonId]: [{ id: `${tenant.slug}_block_1`, kind: "heading", kindLabel: "Heading", title: "Welcome", required: true, note: "Add lesson content before publishing." }],
    },
    offerings: [],
    enrollments: {},
    pools: [{ id: `${tenant.slug}_pool_1`, label: "Starter pool", subject: "General", questionCount: 0, note: "No approved questions yet.", branchIds }],
    questions: [],
    importPreview: { ...IMPORT_PREVIEW, fileName: `${tenant.slug}-questions.csv` },
    assessments: [],
    assignments: [],
    submissions: [],
    gradeAssessments: [],
    gradeRows: [],
    calendar: [],
    media: [],
    certTemplates: [],
    certRows: [],
    live: [],
  };
}

const NUSANTARA = nusantaraFixture();
const AURORA = auroraFixture();

function fixtureFor(tenant: TenantSeed): TenantFixture {
  if (tenant.id === "t_nusantara") return NUSANTARA;
  if (tenant.id === "t_aurora") return AURORA;
  return genericFixture(tenant);
}

// ---------------------------------------------------------------------------
// Scope helpers
// ---------------------------------------------------------------------------

export function inBranchScope(activeBranchId: string | "all", branchIds: string[]): boolean {
  return activeBranchId === "all" || branchIds.includes(activeBranchId);
}

function scopedBranchLabel(ctx: LearningContextInput, branchIds: string[]): string {
  if (ctx.activeBranchId !== "all") return branchName(ctx);
  const names = branchIds
    .map((id) => ctx.tenant.branches.find((branch) => branch.id === id)?.name)
    .filter((name): name is string => Boolean(name));
  return names.length === 0 ? "All branches" : names.join(" · ");
}

function courseStatusLabel(status: string): string {
  return label(status);
}

function visibilityLabel(visibility: string): string {
  return visibility === "tenant" ? "Tenant" : label(visibility);
}

function publishedVersionFor(courseId: string, seedVersion: number, state: LearningState): number {
  return state.publishedVersions[courseId] ?? seedVersion;
}

function courseFor(ctx: LearningContextInput, courseId: string): CourseSeed {
  const fixture = fixtureFor(ctx.tenant);
  const course = fixture.courses.find((entry) => entry.summary.id === courseId);
  if (!course) throw new PortError("not_found", "This course does not exist in the current workspace.");
  if (!inBranchScope(ctx.activeBranchId, course.branchIds)) {
    throw new PortError("denied", "This course is outside your branch scope.");
  }
  return course;
}

function summaryFor(ctx: LearningContextInput, course: CourseSeed, state: LearningState): CourseSummaryVM {
  return {
    ...course.summary,
    statusLabel: courseStatusLabel(course.summary.status),
    tone: TONE_BY_STATUS[course.summary.status] ?? "neutral",
    version: publishedVersionFor(course.summary.id, course.summary.version, state),
    versionLabel: `v${publishedVersionFor(course.summary.id, course.summary.version, state)}`,
    branchLabel: scopedBranchLabel(ctx, course.branchIds),
    visibilityLabel: visibilityLabel(course.summary.visibility),
  };
}

function detailFor(ctx: LearningContextInput, course: CourseSeed, state: LearningState): CourseDetailVM {
  const fixture = fixtureFor(ctx.tenant);
  const versions = versionsFor(course, state);
  const published = versions.filter((version) => version.status === "published").sort((a, b) => b.version - a.version)[0];
  const draft = versions.filter((version) => version.status === "draft").sort((a, b) => b.version - a.version)[0];
  const validation = fixture.courses.find((entry) => entry.summary.id === course.summary.id)?.detail.validation ?? [];
  const seededValidation = validation.length > 0 ? validation : validationSeedFor(ctx, course.summary.id);
  return {
    ...course.detail,
    statusLabel: courseStatusLabel(course.detail.status),
    tone: TONE_BY_STATUS[course.detail.status] ?? "neutral",
    publishedVersion: published ? published.version : null,
    draftVersion: draft ? draft.version : null,
    branchLabel: scopedBranchLabel(ctx, course.branchIds),
    visibilityLabel: visibilityLabel(course.detail.visibility),
    lastSavedAt: course.lastSavedAt,
    validation: seededValidation,
  };
}

function validationSeedFor(ctx: LearningContextInput, courseId: string): ChecklistItemVM[] {
  const detail = fixtureFor(ctx.tenant).courses.find((entry) => entry.summary.id === courseId)?.detail;
  return detail?.validation ?? [];
}

function versionsFor(course: CourseSeed, state: LearningState): CourseVersionVM[] {
  const fixtureVersions = NUSANTARA_VERSIONS(course.summary.id) ?? [];
  const currentPublished = publishedVersionFor(course.summary.id, course.summary.version, state);
  return fixtureVersions.map((seed) => {
    let status: CourseVersionVM["status"] = seed.status;
    if (seed.version === currentPublished && course.summary.status !== "archived") status = "published";
    if (currentPublished !== null && seed.version < currentPublished && seed.status === "published") status = "superseded";
    if (course.summary.status === "archived" && seed.version === currentPublished) status = "archived";
    return {
      id: `${course.summary.id}_v${seed.version}`,
      courseId: course.summary.id,
      version: seed.version,
      versionLabel: `v${seed.version}`,
      status,
      statusLabel: label(status),
      tone: TONE_BY_STATUS[status] ?? "neutral",
      publishedAt: seed.publishedAt,
      author: seed.author,
      immutable: status === "published" || status === "superseded" || status === "archived",
      changeSummary: seed.changeSummary,
    };
  });
}

/** Version seeds are per tenant; the lookup keeps `versionsFor` small. */
function NUSANTARA_VERSIONS(courseId: string): VersionSeed[] | undefined {
  return NUSANTARA.versions[courseId] ?? AURORA.versions[courseId] ?? undefined;
}

function versionsForTenant(ctx: LearningContextInput, course: CourseSeed, state: LearningState): CourseVersionVM[] {
  const fixtureVersions = fixtureFor(ctx.tenant).versions[course.summary.id] ?? [];
  const seededPublished =
    course.summary.status === "published" || course.summary.status === "archived" ? course.summary.version : null;
  const currentPublished = state.publishedVersions[course.summary.id] ?? seededPublished;
  return fixtureVersions.map((seed) => {
    let status: CourseVersionVM["status"] = seed.status;
    if (currentPublished !== null && seed.version === currentPublished && course.summary.status !== "archived") status = "published";
    if (currentPublished !== null && seed.version < currentPublished && seed.status === "published") status = "superseded";
    if (course.summary.status === "archived" && seed.version === currentPublished) status = "archived";
    return {
      id: `${course.summary.id}_v${seed.version}`,
      courseId: course.summary.id,
      version: seed.version,
      versionLabel: `v${seed.version}`,
      status,
      statusLabel: label(status),
      tone: TONE_BY_STATUS[status] ?? "neutral",
      publishedAt: seed.publishedAt,
      author: seed.author,
      immutable: status === "published" || status === "superseded" || status === "archived",
      changeSummary: seed.changeSummary,
    };
  });
}

function table(caption: string, columns: TableVM["columns"], rows: TableVM["rows"], emptyTitle: string, emptyDescription: string): TableVM {
  return {
    caption,
    columns,
    rows,
    total: rows.length,
    page: 1,
    pageSize: Math.max(rows.length, 10),
    emptyTitle,
    emptyDescription,
  };
}

const NOTICES: Record<string, NoticeVM[]> = {
  authoring: [
    {
      id: "notice_publish",
      tone: "info",
      title: "Draft and publish are separate",
      description: "Saving writes a draft. Publishing is an explicit, validated action and freezes the version. No AI or autosave can publish.",
    },
  ],
  grading: [
    {
      id: "notice_audit",
      tone: "info",
      title: "Grade changes are audited",
      description: "Publishing or revising a released grade needs a reason. The demo records the reason in copy only; the Go API must append an immutable audit entry.",
    },
  ],
  media: [
    {
      id: "notice_media",
      tone: "warning",
      title: "Processing is never faked",
      description: "Upload, scan and transcode need a connected provider. This demo shows the state it was given and never advances an asset to ready.",
    },
  ],
};

function cloneNotices(key: keyof typeof NOTICES): NoticeVM[] {
  return (NOTICES[key] ?? []).map((notice) => ({ ...notice }));
}

// ---------------------------------------------------------------------------
// LR-01 catalogue
// ---------------------------------------------------------------------------

export function buildCourseCatalog(ctx: LearningContextInput, state: LearningState, query?: { id?: string }): import("@/lib/api/types").CourseCatalogPayload {
  const fixture = fixtureFor(ctx.tenant);
  const courses = fixture.courses.filter((course) => inBranchScope(ctx.activeBranchId, course.branchIds));
  const summaries = courses.map((course) => summaryFor(ctx, course, state));
  const selectedCourse = query?.id ? courses.find((course) => course.summary.id === query.id) : courses[0];
  const selected = selectedCourse ? detailFor(ctx, selectedCourse, state) : null;
  const rows = summaries.map((course) => ({
    id: course.id,
    href: `/t/${ctx.tenant.slug}/learning/courses?id=${course.id}`,
    actionLabel: `Open ${course.title}`,
    cells: {
      course: { text: course.title, sub: course.owner, kind: "strong" as const },
      status: { text: course.statusLabel, kind: "badge" as const, tone: course.tone },
      version: { text: course.versionLabel, kind: "mono" as const },
      lessons: { text: `${course.lessons} lessons · ${course.sections} sections`, kind: "text" as const },
      branch: { text: course.branchLabel, kind: "text" as const },
      updated: { text: course.updatedAt, kind: "text" as const },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    courses: summaries,
    table: table(
      "Courses in scope",
      [
        { key: "course", label: "Course", sortable: true, priority: "primary" },
        { key: "status", label: "Status" },
        { key: "version", label: "Published version" },
        { key: "lessons", label: "Outline" },
        { key: "branch", label: "Branch" },
        { key: "updated", label: "Last saved", priority: "meta" },
      ],
      rows,
      "No courses in this scope",
      "Create a draft or clear the branch filter. Nothing is invented for an empty catalogue.",
    ),
    filters: {
      statuses: [
        { value: "all", label: "All statuses" },
        { value: "draft", label: "Draft" },
        { value: "published", label: "Published" },
        { value: "archived", label: "Archived" },
      ],
      branches: [
        { value: "all", label: "All permitted branches" },
        ...ctx.tenant.branches.map((branch) => ({ value: branch.id, label: branch.name })),
      ],
    },
    selected,
    createDisabledReason:
      !ctx.roles.some((role) => ["owner", "admin", "instructor", "evaluator"].includes(role))
        ? "Your scope is read-only."
        : undefined,
    notices: cloneNotices("authoring"),
    notes: [
      "Search and status filters run on the returned scope; the server must paginate in production.",
      "Published versions are immutable. Editing always starts from a draft.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LR-02 builder
// ---------------------------------------------------------------------------

export function buildBuilder(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string; lesson?: string },
): import("@/lib/api/types").BuilderPayload {
  const fixture = fixtureFor(ctx.tenant);
  const course = courseFor(ctx, query?.id ?? fixture.courses[0]?.summary.id ?? "");
  const versions = versionsForTenant(ctx, course, state);
  const draftVersion = versions.filter((version) => version.status === "draft").sort((a, b) => b.version - a.version)[0];
  const sections = (fixture.outline[course.summary.id] ?? []).map((section) => ({
    ...section,
    lessons: section.lessons.map((lesson) => {
      const stateValue = lesson.state as "ready" | "missing_media" | "missing_caption" | "empty";
      return {
        ...lesson,
        state: stateValue,
        stateLabel:
          stateValue === "ready"
            ? "Ready"
            : stateValue === "missing_media"
              ? "Missing media"
              : stateValue === "missing_caption"
                ? "Missing captions"
                : "Empty",
        tone: stateValue === "ready" ? ("success" as const) : stateValue === "empty" ? ("neutral" as const) : ("warning" as const),
      };
    }),
  }));
  const allLessons = sections.flatMap((section) => section.lessons);
  const lessonId = query?.lesson ?? allLessons[0]?.id;
  const lessonSeed = allLessons.find((lesson) => lesson.id === lessonId);
  const validation = detailFor(ctx, course, state).validation;
  return {
    scope: buildLearningScope(ctx),
    course: {
      id: course.summary.id,
      title: course.summary.title,
      status: course.summary.status,
      statusLabel: courseStatusLabel(course.summary.status),
      versionLabel: draftVersion ? `Draft based on v${Math.max(1, draftVersion.version - 1)}` : `Published v${publishedVersionFor(course.summary.id, course.summary.version, state)}`,
      objective: course.detail.objective,
      locale: course.detail.locale,
      visibility: course.detail.visibility,
      lastSavedAt: course.lastSavedAt,
    },
    draft: {
      baseVersion: draftVersion?.version ?? null,
      baseVersionId: draftVersion?.id ?? null,
      locked: !draftVersion || course.summary.status === "archived",
      lockedReason:
        course.summary.status === "archived"
          ? "This course is archived. Restore a draft before editing; archived versions never change."
          : !draftVersion
            ? "No draft version exists. Published versions are immutable, so start a new draft before editing."
            : undefined,
      autosaveNote: "Autosave writes the draft only. It never publishes and never sends a draft to learners.",
    },
    sections,
    lesson: lessonSeed
      ? {
          id: lessonSeed.id,
          title: lessonSeed.title,
          blocks: fixture.blocks[lessonSeed.id] ?? [],
          note: "Alternative text and captions are required before publish. A quiz reference never exposes answers here.",
        }
      : null,
    preview: { readOnly: true, note: "Preview renders the learner view without answer keys or unpublished grade data." },
    validation,
    blockTypes: BLOCK_TYPES,
    notices: [
      ...cloneNotices("authoring"),
      ...(course.summary.status === "published"
        ? [
            {
              id: "notice_immutable",
              tone: "warning" as const,
              title: "Editing a draft",
              description: `Published v${publishedVersionFor(course.summary.id, course.summary.version, state)} is immutable. Your edits are saved to the draft version only.`,
            },
          ]
        : []),
    ],
    notes: [
      "Outline reordering has a move up/down control as the accessible alternative to drag.",
      "Every block is validated on publish; preview is read-only.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LR-03 versions
// ---------------------------------------------------------------------------

export function buildCourseVersions(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").CourseVersionsPayload {
  const fixture = fixtureFor(ctx.tenant);
  const course = courseFor(ctx, query?.id ?? fixture.courses[0]?.summary.id ?? "");
  const versions = versionsForTenant(ctx, course, state);
  const detail = detailFor(ctx, course, state);
  const offeringSeeds = fixture.offerings.filter(
    (offering) => offering.courseId === course.summary.id && inBranchScope(ctx.activeBranchId, offering.branchIds),
  );
  const blocked = detail.validation.filter((item) => item.state === "blocked");
  const hasDraft = versions.some((version) => version.status === "draft");
  const publishDisabledReason =
    course.summary.status === "archived"
      ? "Archived courses cannot be published. Restore a draft first."
      : !hasDraft
        ? "There is no draft version to publish. Published versions are immutable."
        : blocked.length > 0
          ? `${blocked.length} blocking validation item(s) must be resolved before publishing.`
          : undefined;
  return {
    scope: buildLearningScope(ctx),
    course: { id: course.summary.id, title: course.summary.title, statusLabel: courseStatusLabel(course.summary.status) },
    versions,
    migration: {
      offerings: offeringSeeds.map((offering) => ({
        id: offering.id,
        label: offering.cohort ? `${offering.courseTitle} · ${offering.cohort}` : offering.courseTitle,
        branchLabel: scopedBranchLabel(ctx, offering.branchIds),
        learners: offering.enrolled,
        note: "Learners stay on the version they started until the server migration rule is approved.",
      })),
      inProgressLearners: offeringSeeds.reduce((total, offering) => total + offering.enrolled, 0),
      notes: [
        "Publishing creates a new immutable snapshot; it does not rewrite progress records.",
        "Migration of in-progress learners needs an approved policy and an audit entry.",
      ],
    },
    validation: detail.validation,
    publish: {
      requirements: [
        "All required media is ready and authorized",
        "Captions and alternative text are complete",
        "Prerequisite chain is acyclic and visible",
        "Assessment and completion rules are valid",
        "A reason is recorded for the publish action",
      ],
      disabledReason: publishDisabledReason,
      policy: "Publishing is explicit and validated. The published version is immutable; a later edit opens a new draft.",
    },
    audit: versions
      .filter((version) => version.publishedAt)
      .map((version) => ({
        id: `audit_${version.id}`,
        actor: version.author,
        action: `published ${version.versionLabel}`,
        target: course.summary.title,
        at: version.publishedAt ?? "",
        scope: scopedBranchLabel(ctx, course.branchIds),
      })),
    notes: [
      "Publish validation is presentation of server checks; the Go API must revalidate before freezing a version.",
      "Migration impact is synthetic and must be confirmed server-side.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LR-04 offerings
// ---------------------------------------------------------------------------

export function buildOfferings(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").OfferingsPayload {
  const fixture = fixtureFor(ctx.tenant);
  const courseOptions = fixture.courses
    .filter((course) => inBranchScope(ctx.activeBranchId, course.branchIds))
    .map((course) => ({ id: course.summary.id, title: course.summary.title }));
  const offerings = fixture.offerings
    .filter((offering) => inBranchScope(ctx.activeBranchId, offering.branchIds))
    .map((offering) => {
      const course = fixture.courses.find((entry) => entry.summary.id === offering.courseId);
      const version = course ? publishedVersionFor(course.summary.id, course.summary.version, state) : 1;
      return {
        ...offering,
        courseTitle: course ? `${course.summary.title} · v${version}` : offering.courseTitle,
        modeLabel: label(offering.mode),
        statusLabel: label(offering.status),
        tone: TONE_BY_STATUS[offering.status] ?? "neutral",
        branchLabel: scopedBranchLabel(ctx, offering.branchIds),
        seatsLeft: Math.max(offering.capacity - offering.enrolled, 0),
        rosterHref: `/t/${ctx.tenant.slug}/learning/offerings/${offering.id}/enrollments`,
      };
    });
  const rows = offerings.map((offering) => ({
    id: offering.id,
    href: `/t/${ctx.tenant.slug}/learning/offerings?id=${offering.id}`,
    cells: {
      offering: { text: offering.courseTitle, sub: offering.cohort ?? "Open cohort", kind: "strong" as const },
      mode: { text: offering.modeLabel, kind: "text" as const },
      schedule: { text: offering.scheduleLabel, sub: offering.timezone, kind: "text" as const },
      seats: { text: `${offering.enrolled} / ${offering.capacity}`, sub: offering.status === "full" ? "Waitlist only" : `${offering.seatsLeft} seats left`, kind: "text" as const },
      status: { text: offering.statusLabel, kind: "badge" as const, tone: offering.tone },
      branch: { text: offering.branchLabel, kind: "text" as const },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    offerings,
    courses: courseOptions,
    selected: offerings.find((offering) => offering.id === query?.id) ?? null,
    defaults: {
      enrollmentPolicy: offerings[0]?.enrollmentPolicy ?? "Invitation required; waitlist opens when full",
      accessDuration: offerings[0]?.accessDuration ?? "Until offering close",
      timezone: offerings[0]?.timezone ?? "Asia/Jakarta",
    },
    table: table(
      "Offerings in scope",
      [
        { key: "offering", label: "Offering", sortable: true, priority: "primary" },
        { key: "mode", label: "Mode" },
        { key: "schedule", label: "Schedule" },
        { key: "seats", label: "Enrolled", align: "end" },
        { key: "status", label: "Status" },
        { key: "branch", label: "Branch" },
      ],
      rows,
      "No offerings in this scope",
      "Create an offering after the course draft is ready. Empty is shown as empty, not filled with examples.",
    ),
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
    scheduleNote: "Times are stored in UTC and displayed in the offering timezone. Server time is authoritative for enrollment and capacity.",
    savePolicy: "Saving an offering never enrolls anyone. Capacity and timezone are validated before a draft is accepted.",
    createDisabledReason: undefined,
    notices: [
      {
        id: "notice_offering",
        tone: "info",
        title: "Visibility is not access",
        description: "A public listing can describe an offering without granting content access. Enrollment eligibility is checked separately.",
      },
    ],
    notes: [
      "Waitlist order and capacity are deterministic in the demo; the Go API must reserve seats atomically.",
      "Roster links open the enrollment view for the same offering.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LR-05 enrollments
// ---------------------------------------------------------------------------

export function buildEnrollments(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").EnrollmentsPayload {
  const fixture = fixtureFor(ctx.tenant);
  const scopedOfferings = fixture.offerings.filter((offering) => inBranchScope(ctx.activeBranchId, offering.branchIds));
  if (query?.id && !scopedOfferings.some((offering) => offering.id === query.id)) {
    throw new PortError("denied", "This roster is outside your branch scope.");
  }
  const offering = scopedOfferings.find((entry) => entry.id === query?.id) ?? scopedOfferings[0];
  if (!offering) throw new PortError("not_found", "No offering is available in this scope.");
  const enrollments = fixture.enrollments[offering.id] ?? [];
  const counts = {
    enrolled: enrollments.filter((entry) => entry.state === "enrolled").length,
    waitlisted: enrollments.filter((entry) => entry.state === "waitlisted").length,
    invited: enrollments.filter((entry) => entry.state === "invited").length,
    revoked: enrollments.filter((entry) => entry.state === "revoked").length,
    capacity: offering.capacity,
  };
  const rows = enrollments.map((enrollment) => ({
    id: enrollment.id,
    cells: {
      learner: { text: enrollment.learnerName, sub: enrollment.learnerEmail, kind: "strong" as const },
      state: { text: enrollment.stateLabel, kind: "badge" as const, tone: enrollment.tone },
      waitlist: { text: enrollment.waitlistPosition ? `#${enrollment.waitlistPosition}` : "—", kind: "text" as const },
      invited: { text: enrollment.invitedAt, kind: "text" as const },
      note: { text: enrollment.note ?? "—", kind: "text" as const },
    },
  }));
  const course = fixture.courses.find((entry) => entry.summary.id === offering.courseId);
  const version = course ? publishedVersionFor(course.summary.id, course.summary.version, state) : 1;
  return {
    scope: buildLearningScope(ctx),
    offering: {
      id: offering.id,
      courseTitle: course ? `${course.summary.title} · v${version}` : offering.courseTitle,
      cohort: offering.cohort,
      scheduleLabel: offering.scheduleLabel,
      timezone: offering.timezone,
      capacity: offering.capacity,
      branchLabel: scopedBranchLabel(ctx, offering.branchIds),
      statusLabel: label(offering.status),
    },
    enrollments,
    table: table(
      "Enrollments for this offering",
      [
        { key: "learner", label: "Learner", sortable: true, priority: "primary" },
        { key: "state", label: "State" },
        { key: "waitlist", label: "Waitlist", align: "end" },
        { key: "invited", label: "Invited at" },
        { key: "note", label: "Note", priority: "meta" },
      ],
      rows,
      "No enrollments in this offering",
      "Invite an eligible learner or open the waitlist. Existing learners are never replaced by sample rows.",
    ),
    counts,
    policies: [
      "Enrollment is atomic: capacity is reserved before a learner is added.",
      "Waitlist order is first confirmed request first; the position shown is deterministic in the demo.",
      "Revocation requires a reason and keeps the audit record. It never deletes the enrollment history.",
      "Expired invitations do not create a membership or an enrollment.",
    ],
    inviteDisabledReason:
      offering.status === "full"
        ? "This offering is full. Add the learner to the waitlist instead of inviting them."
        : offering.status === "canceled"
          ? "Canceled offerings cannot receive invitations."
          : undefined,
    revokePolicy: "Revoking access requires a reason and is audited. The learner keeps their historical records.",
    notices: [
      {
        id: "notice_roster",
        tone: "info",
        title: "Roster scope",
        description: `This roster is limited to ${scopedBranchLabel(ctx, offering.branchIds)}. Learners from other branches are not returned.`,
      },
    ],
    notes: ["Invitations are previewed only; the demo sends no email and creates no membership."],
  };
}

// ---------------------------------------------------------------------------
// LR-06 question bank
// ---------------------------------------------------------------------------

export function buildQuestionBank(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").QuestionBankPayload {
  const fixture = fixtureFor(ctx.tenant);
  const questions = fixture.questions.filter((question) => inBranchScope(ctx.activeBranchId, question.branchIds));
  const selected = questions.find((question) => question.id === query?.id) ?? questions[0] ?? null;
  const pools = fixture.pools
    .filter((pool) => inBranchScope(ctx.activeBranchId, pool.branchIds))
    .map((pool) => ({
      ...pool,
      questionCount: questions.filter((question) => question.poolIds.includes(pool.id)).length,
    }));
  const rows = questions.map((question) => ({
    id: question.id,
    href: `/t/${ctx.tenant.slug}/learning/question-bank?id=${question.id}`,
    cells: {
      question: { text: question.prompt, sub: question.id, kind: "strong" as const },
      type: { text: question.typeLabel, kind: "text" as const },
      subject: { text: question.subject, sub: question.difficultyLabel, kind: "text" as const },
      usage: { text: question.usageLabel, kind: "text" as const },
      points: { text: `${question.points}`, kind: "text" as const, align: "end" as const },
      branch: { text: question.branchLabel, kind: "text" as const },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    questions: questions.map((question) => ({
      ...question,
      answerVisible: grantsFor(ctx.roles).questionBank,
      answerHiddenReason: grantsFor(ctx.roles).questionBank
        ? undefined
        : "Answer keys are visible only to an authorized authoring or review grant.",
    })),
    table: table(
      "Question bank",
      [
        { key: "question", label: "Question", sortable: true, priority: "primary" },
        { key: "type", label: "Type" },
        { key: "subject", label: "Subject" },
        { key: "usage", label: "Usage" },
        { key: "points", label: "Points", align: "end" },
        { key: "branch", label: "Branch", priority: "meta" },
      ],
      rows,
      "No questions in this scope",
      "Import reviewed questions or choose another branch. An empty pool is stated as empty.",
    ),
    selected: selected
      ? {
          ...selected,
          answerVisible: grantsFor(ctx.roles).questionBank,
          answerHiddenReason: grantsFor(ctx.roles).questionBank ? undefined : "Answer keys are visible only to an authorized authoring or review grant.",
        }
      : null,
    pools,
    importPreview: fixture.importPreview,
    importDisabledReason:
      "Import is preview-only: committing questions needs a server-side validate-and-save step and an authoring audit entry.",
    answerPolicy: "Answer keys appear only in this authorized authoring view. They are never included in a learner preview or an unreleased result.",
    emptyPoolNote: "A pool with no approved questions cannot fill an assessment. Add or import questions first.",
    notices: [
      {
        id: "notice_answer",
        tone: "warning",
        title: "Answer-key boundary",
        description: "Correct answers are limited to authorized authoring and review surfaces. Preview never renders them.",
      },
    ],
    notes: ["Import errors are shown before any write; the demo never imports a partial file."],
  };
}

// ---------------------------------------------------------------------------
// LR-07 assessments
// ---------------------------------------------------------------------------

export function buildAssessments(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").AssessmentsPayload {
  const fixture = fixtureFor(ctx.tenant);
  const assessments = fixture.assessments
    .filter((assessment) => inBranchScope(ctx.activeBranchId, assessment.branchIds))
    .map((assessment) => {
      const pool = assessment.rules.poolOptions.find((option) => option.value === assessment.rules.poolId);
      return {
        ...assessment,
        poolSize: pool?.size ?? 0,
        releaseLabel:
          assessment.release === "immediate" ? "Immediate" : assessment.release === "after_close" ? "After close" : "Manual",
        statusLabel: label(assessment.status),
        tone: TONE_BY_STATUS[assessment.status] ?? "neutral",
      };
    });
  const selected = assessments.find((assessment) => assessment.id === query?.id) ?? assessments[0] ?? null;
  const rows = assessments.map((assessment) => ({
    id: assessment.id,
    href: `/t/${ctx.tenant.slug}/learning/assessments?id=${assessment.id}`,
    cells: {
      assessment: { text: assessment.title, sub: assessment.courseTitle, kind: "strong" as const },
      attempts: { text: `${assessment.attempts}`, kind: "text" as const },
      time: { text: `${assessment.timeLimitMinutes} min`, kind: "text" as const },
      pool: { text: `${assessment.questionCount} of ${assessment.poolSize}`, kind: "text" as const },
      release: { text: assessment.releaseLabel, kind: "text" as const },
      status: { text: assessment.statusLabel, kind: "badge" as const, tone: assessment.tone },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    assessments: assessments.map(({ rules: _rules, validation: _validation, branchIds: _branchIds, ...assessment }) => assessment),
    table: table(
      "Assessments in scope",
      [
        { key: "assessment", label: "Assessment", sortable: true, priority: "primary" },
        { key: "attempts", label: "Attempts", align: "end" },
        { key: "time", label: "Time limit", align: "end" },
        { key: "pool", label: "Questions / pool", align: "end" },
        { key: "release", label: "Result release" },
        { key: "status", label: "Status" },
      ],
      rows,
      "No assessments in this scope",
      "Create an assessment from the question bank. Invalid rules are shown, never silently corrected.",
    ),
    selected: selected
      ? {
          id: selected.id,
          title: selected.title,
          rules: selected.rules,
          validation: selected.validation,
          preview: {
            questionCount: selected.questionCount,
            answersShown: false,
            note: "Preview shows the paper structure without answer keys. AI assistance is disabled during an attempt.",
          },
        }
      : null,
    policy: "Attempts, timer, pool, pass score and release policy are server-authoritative. The timer is never reset by a refresh.",
    notices: [
      {
        id: "notice_rules",
        tone: "info",
        title: "Results are withheld until released",
        description: "A submitted attempt is not a released result. Release follows the policy and incident review.",
      },
    ],
    notes: ["Saving rules writes a draft assessment; publishing is a separate validated action."],
  };
}

// ---------------------------------------------------------------------------
// LR-08 assignments
// ---------------------------------------------------------------------------

export function buildAssignments(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").AssignmentsPayload {
  const fixture = fixtureFor(ctx.tenant);
  const assignments = fixture.assignments.filter((assignment) => inBranchScope(ctx.activeBranchId, assignment.branchIds));
  const selected = assignments.find((assignment) => assignment.id === query?.id) ?? assignments[0] ?? null;
  const rows = assignments.map((assignment) => ({
    id: assignment.id,
    href: `/t/${ctx.tenant.slug}/learning/assignments?id=${assignment.id}`,
    cells: {
      assignment: { text: assignment.title, sub: assignment.courseTitle, kind: "strong" as const },
      status: { text: label(assignment.status), kind: "badge" as const, tone: TONE_BY_STATUS[assignment.status] ?? "neutral" },
      due: { text: assignment.dueAt.slice(0, 10), sub: assignment.timezone, kind: "text" as const },
      submitted: { text: `${assignment.submitted}`, kind: "text" as const },
      graded: { text: `${assignment.graded}`, kind: "text" as const },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    assignments: assignments.map(({ branchIds: _branchIds, editor: _editor, ...assignment }) => ({
      ...assignment,
      statusLabel: label(assignment.status),
      tone: TONE_BY_STATUS[assignment.status] ?? "neutral",
    })),
    table: table(
      "Assignments in scope",
      [
        { key: "assignment", label: "Assignment", sortable: true, priority: "primary" },
        { key: "status", label: "Status" },
        { key: "due", label: "Deadline" },
        { key: "submitted", label: "Submitted", align: "end" },
        { key: "graded", label: "Graded", align: "end" },
      ],
      rows,
      "No assignments in this scope",
      "Create an assignment and rubric. Rubric weights must total 100 before saving.",
    ),
    editor: selected ? selected.editor : null,
    statuses: [
      { value: "draft", label: "Draft", note: "Not visible to learners." },
      { value: "open", label: "Open", note: "Accepts submissions until the deadline." },
      { value: "closed", label: "Closed", note: "Read-only; late policy still applies." },
    ],
    policy: "Rubric weights must total exactly 100. A non-100 total blocks the save with a field error and keeps the draft unsaved.",
    notices: [
      {
        id: "notice_late",
        tone: "info",
        title: "Late policy is explicit",
        description: "Deadlines are stored in UTC and shown in the assignment timezone. Late work follows the recorded policy.",
      },
    ],
    notes: ["The rubric editor validates weights locally and again through the port; the server remains authoritative."],
  };
}

// ---------------------------------------------------------------------------
// LR-09 evaluation
// ---------------------------------------------------------------------------

export function buildEvaluation(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").EvaluationPayload {
  const fixture = fixtureFor(ctx.tenant);
  const queue = fixture.submissions
    .filter((submission) => inBranchScope(ctx.activeBranchId, submission.branchIds))
    .map((submission) => submission.item);
  const selected = fixture.submissions.find((submission) => submission.item.id === query?.id);
  const usable = selected && inBranchScope(ctx.activeBranchId, selected.branchIds) ? selected : undefined;
  const first = fixture.submissions.find((submission) => inBranchScope(ctx.activeBranchId, submission.branchIds));
  const detail = usable?.detail ?? first?.detail ?? null;
  const rows = queue.map((item) => ({
    id: item.id,
    href: `/t/${ctx.tenant.slug}/learning/evaluation?id=${item.id}`,
    cells: {
      learner: { text: item.learnerName, sub: item.attemptId, kind: "strong" as const },
      course: { text: item.courseTitle, sub: item.assessmentTitle, kind: "text" as const },
      submitted: { text: item.submittedAt, kind: "text" as const },
      status: { text: item.statusLabel, kind: "badge" as const, tone: item.tone },
      score: { text: item.scoreLabel ?? "—", kind: "text" as const, align: "end" as const },
      incident: { text: item.incidentFlag ? "Flagged" : "—", kind: "text" as const, tone: item.incidentFlag ? ("warning" as const) : undefined },
      branch: { text: item.branchLabel, kind: "text" as const },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    queue,
    table: table(
      "Evaluation queue",
      [
        { key: "learner", label: "Learner", sortable: true, priority: "primary" },
        { key: "course", label: "Course / assessment" },
        { key: "submitted", label: "Submitted" },
        { key: "status", label: "Status" },
        { key: "score", label: "Score", align: "end" },
        { key: "incident", label: "Incident" },
        { key: "branch", label: "Branch", priority: "meta" },
      ],
      rows,
      "Nothing to evaluate in this scope",
      "A branch filter can hide every submission. Clear it or switch branch; the queue never borrows another branch's work.",
    ),
    detail,
    filters: {
      statuses: [
        { value: "all", label: "All statuses" },
        { value: "ungraded", label: "Ungraded" },
        { value: "in_review", label: "In review" },
        { value: "graded", label: "Graded" },
      ],
    },
    counts: {
      ungraded: queue.filter((item) => item.status === "ungraded").length,
      inReview: queue.filter((item) => item.status === "in_review").length,
      graded: queue.filter((item) => item.status === "graded").length,
      incidents: queue.filter((item) => item.incidentFlag).length,
    },
    policies: [
      "Correct answers are visible in this authorized review only; learners see them only after release.",
      "AI feedback is a draft suggestion. It never assigns a final high-stakes grade.",
      "A grade that already exists can only change with a recorded reason; the history is append-only.",
    ],
    gradeDisabledReason: grantsFor(ctx.roles).evaluation ? undefined : "Your role can read but not score submissions.",
    notices: cloneNotices("grading"),
    notes: ["Incident flags never produce an automatic cheating verdict; an authorized reviewer records a decision."],
  };
}

// ---------------------------------------------------------------------------
// LR-10 gradebook
// ---------------------------------------------------------------------------

export function buildGradebook(
  ctx: LearningContextInput,
  state: LearningState,
  _query?: { id?: string },
): import("@/lib/api/types").GradebookPayload {
  const fixture = fixtureFor(ctx.tenant);
  const rows = fixture.gradeRows.filter((row) => inBranchScope(ctx.activeBranchId, row.branchIds));
  const assessments = fixture.gradeAssessments;
  const gradeRows = rows.map((row) => {
    const cells: Record<string, GradeCellVM> = {};
    for (const assessment of assessments) {
      const cell = row.cells[assessment.id] ?? { state: "not_submitted" as const, stateLabel: "Not submitted", tone: "neutral" as const, scoreLabel: null };
      const publishedKey = `${assessment.id}:${row.id}`;
      cells[assessment.id] =
        state.publishedGrades.includes(publishedKey) && (cell.state === "graded" || cell.state === "revised" || cell.state === "submitted")
          ? { ...cell, state: "published", stateLabel: "Published", tone: "success" }
          : cell;
    }
    return { ...row, cells };
  });
  const tableRows = gradeRows.map((row) => ({
    id: row.id,
    cells: {
      learner: { text: row.learnerName, sub: row.learnerEmail, kind: "strong" as const },
      branch: { text: row.branchLabel, kind: "text" as const },
      ...Object.fromEntries(
        assessments.map((assessment) => {
          const cell = row.cells[assessment.id];
          return [
            assessment.id,
            {
              text: cell?.scoreLabel ?? cell?.stateLabel ?? "—",
              sub: cell?.stateLabel,
              kind: cell?.scoreLabel ? ("text" as const) : ("badge" as const),
              tone: cell?.tone,
            },
          ];
        }),
      ),
    },
  }));
  const cells = gradeRows.flatMap((row) => assessments.map((assessment) => row.cells[assessment.id]));
  const publishable = cells.filter((cell) => cell && (cell.state === "graded" || cell.state === "revised" || cell.state === "submitted"));
  return {
    scope: buildLearningScope(ctx),
    assessments,
    rows: gradeRows.map(({ branchIds: _branchIds, ...row }) => row),
    table: table(
      "Gradebook",
      [
        { key: "learner", label: "Learner", sortable: true, priority: "primary" },
        ...assessments.map((assessment) => ({ key: assessment.id, label: `${assessment.title} (${assessment.maxPoints})`, align: "end" as const })),
        { key: "branch", label: "Branch", priority: "meta" as const },
      ],
      tableRows,
      "No grade rows in this scope",
      "Clear the branch filter to see another permitted branch. Empty is not filled with invented learners.",
    ),
    summary: {
      graded: cells.filter((cell) => cell?.state === "graded").length,
      published: cells.filter((cell) => cell?.state === "published").length,
      withheld: cells.filter((cell) => cell?.state === "withheld").length,
      unpublished: publishable.length,
    },
    publish: {
      requirements: [
        "Every included submission is graded",
        "No open incident blocks release",
        "A reason is recorded for publication",
        "The Go API confirms the release before learners see a score",
      ],
      disabledReason:
        grantsFor(ctx.roles).gradesPublish === false
          ? "Your role cannot publish grades."
          : publishable.length === 0
            ? "There is no graded submission waiting for publication."
            : undefined,
      reasonRequired: true,
      policy: "Publishing and revising both require a reason. History is append-only and never edited.",
    },
    history: [
      {
        id: "grade_hist_1",
        actor: "Sari Wulandari",
        action: "revised a published grade",
        target: "Citra Dewi · Algebra final",
        at: "2026-12-02 16:10 (Asia/Jakarta)",
        reason: "Rubric re-check after a second reviewer agreed.",
        scope: "Jakarta Campus",
      },
      {
        id: "grade_hist_2",
        actor: "Sari Wulandari",
        action: "published grades",
        target: "Algebra check-in",
        at: "2026-12-02 09:30 (Asia/Jakarta)",
        reason: "Scores reviewed and released after the assessment window.",
        scope: "Jakarta Campus",
      },
    ],
    incidents: queueIncidents(ctx, fixture),
    statusLegend: [
      { state: "not_submitted", label: "Not submitted", meaning: "No attempt has been received.", tone: "neutral" },
      { state: "submitted", label: "Submitted", meaning: "Received but not graded.", tone: "info" },
      { state: "graded", label: "Graded", meaning: "Scored; not yet released.", tone: "success" },
      { state: "published", label: "Published", meaning: "Released to the learner under the policy.", tone: "success" },
      { state: "revised", label: "Revised", meaning: "Changed after release; a reason is recorded.", tone: "accent" },
      { state: "withheld", label: "Withheld", meaning: "Held by incident review or policy.", tone: "danger" },
    ],
    notes: [
      "The gradebook shows only permitted branches and never merges an inaccessible roster.",
      "Incident review links to EX-02 and never changes a score automatically.",
    ],
  };
}

function queueIncidents(ctx: LearningContextInput, fixture: TenantFixture) {
  return fixture.submissions
    .filter((submission) => inBranchScope(ctx.activeBranchId, submission.branchIds) && submission.item.incidentFlag)
    .map((submission) => ({
      id: submission.item.id,
      learnerName: submission.item.learnerName,
      detail: submission.detail.incident?.detail ?? "Incident review is open.",
      href: submission.detail.incident?.href ?? `/t/${ctx.tenant.slug}/exams/incidents`,
      tone: submission.detail.incident?.tone ?? ("warning" as const),
    }));
}

// ---------------------------------------------------------------------------
// LR-11 calendar
// ---------------------------------------------------------------------------

export function buildCalendar(
  ctx: LearningContextInput,
  _state: LearningState,
  _query?: { id?: string },
): import("@/lib/api/types").CalendarPayload {
  const fixture = fixtureFor(ctx.tenant);
  const events = fixture.calendar
    .filter((event) => inBranchScope(ctx.activeBranchId, event.branchIds))
    .map(({ branchIds: _branchIds, ...event }) => event);
  const agendaMap = new Map<string, CalendarEventVM[]>();
  for (const event of events) {
    const group = agendaMap.get(event.dateLabel) ?? [];
    group.push(event);
    agendaMap.set(event.dateLabel, group);
  }
  const _recipientCount = events.filter((event) => event.type !== "deadline").length * 8;
  return {
    scope: buildLearningScope(ctx),
    events,
    agenda: [...agendaMap.entries()].map(([date, items]) => ({ date, label: date, events: items })),
    announcement: {
      canAuthor: true,
      subject: "Algebra check-in opens Thursday",
      body: "Your check-in opens at 07:00 Asia/Jakarta and closes at 21:00. Bring a calculator and your formula sheet.",
      audience: "offering",
      audienceOptions: [
        { value: "offering", label: "Algebra foundations · JKT-2026-A", recipientCount: 24, note: "Enrolled learners only." },
        { value: "course", label: "Everyone enrolled in Algebra foundations", recipientCount: 48, note: "All permitted branches." },
        { value: "branch", label: "Jakarta Campus learners", recipientCount: 320, note: "Branch-scoped audience." },
      ],
      channels: [
        { value: "in_app", label: "In-app notification", available: true, note: "Queued after an explicit send." },
        { value: "email", label: "Email", available: false, note: "Email delivery needs a connected provider." },
      ],
      scheduledAt: "2026-12-08T07:00:00+07:00",
      preview: {
        subject: "Algebra check-in opens Thursday",
        body: "Your check-in opens at 07:00 Asia/Jakarta and closes at 21:00. Bring a calculator and your formula sheet.",
        audienceLabel: "Algebra foundations · JKT-2026-A",
        recipientCount: 24,
        sendState: "not_sent",
      },
      sendDisabledReason:
        "Sending is disabled in the demo: no scheduler or notification provider is connected, so no message is queued. Save the announcement draft instead.",
    },
    timezoneNote: "Every event is stored in UTC and displayed in the offering or workspace timezone. No relative-only due time is shown.",
    policies: [
      "Announcements are previewed against an eligible audience before an explicit send.",
      "No auto-send. AI and autosave can draft copy but cannot publish or send it.",
      "Canceled events keep their record and notify attendees only through a confirmed channel.",
    ],
    notices: [
      {
        id: "notice_announcement",
        tone: "info",
        title: "Announcement draft",
        description: "The audience preview counts only learners in your scope. Nothing is sent from this demo.",
      },
    ],
    notes: ["Recipient counts are synthetic and scoped; the Go API must recompute the audience at send time."],
  };
}

// ---------------------------------------------------------------------------
// LR-12 media
// ---------------------------------------------------------------------------

export function buildMedia(
  ctx: LearningContextInput,
  state: LearningState,
  query?: { id?: string },
): import("@/lib/api/types").MediaPayload {
  const fixture = fixtureFor(ctx.tenant);
  const assets = fixture.media
    .filter((asset) => inBranchScope(ctx.activeBranchId, asset.branchIds))
    .map(({ branchIds: _branchIds, ...asset }) => asset);
  const selectedSeed = fixture.media.find((asset) => asset.id === query?.id && inBranchScope(ctx.activeBranchId, asset.branchIds)) ?? fixture.media.find((asset) => asset.state === "processing" && inBranchScope(ctx.activeBranchId, asset.branchIds)) ?? fixture.media.find((asset) => inBranchScope(ctx.activeBranchId, asset.branchIds));
  const selected = selectedSeed
    ? {
        asset: (({ branchIds: _branchIds, ...asset }) => asset)(selectedSeed),
        steps: processingSteps(selectedSeed.state),
        detailNote:
          selectedSeed.state === "processing"
            ? "The provider reported processing. The demo never advances this to ready and never estimates a finish time."
            : selectedSeed.state === "failed"
              ? "The transcode failed. Retry needs a connected worker; no retry is simulated."
              : "State is shown as given. Playback or attachment requires a ready, authorized asset.",
        retryDisabledReason:
          selectedSeed.state === "failed" || selectedSeed.state === "quarantined"
            ? "Retry is disabled: no media worker is connected and a retry would claim progress that cannot happen."
            : "Retry is only available for a failed non-quarantined asset when a media worker is connected.",
      }
    : null;
  const rows = assets.map((asset) => ({
    id: asset.id,
    href: `/t/${ctx.tenant.slug}/learning/media?id=${asset.id}`,
    cells: {
      asset: { text: asset.name, sub: `${asset.kindLabel} · ${asset.sizeLabel}`, kind: "strong" as const },
      state: { text: asset.stateLabel, kind: "badge" as const, tone: asset.tone },
      captions: { text: asset.captions === "n/a" ? "—" : label(asset.captions), kind: "text" as const },
      transcript: { text: asset.transcript === "n/a" ? "—" : label(asset.transcript), kind: "text" as const },
      usage: { text: asset.usage, kind: "text" as const },
      uploaded: { text: asset.uploadedAt, kind: "text" as const, priority: "meta" as const },
      branch: { text: asset.branchLabel, kind: "text" as const },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    quota: {
      usedGb: 18.4,
      limitGb: 25,
      usedLabel: "18.4 GB",
      limitLabel: "25 GB",
      percent: 74,
      tone: "warning",
      note: "Quota is checked before an upload reservation. This demo reserves nothing and stores no file.",
    },
    assets,
    table: table(
      "Media assets",
      [
        { key: "asset", label: "Asset", sortable: true, priority: "primary" },
        { key: "state", label: "State" },
        { key: "captions", label: "Captions" },
        { key: "transcript", label: "Transcript" },
        { key: "usage", label: "Used in" },
        { key: "uploaded", label: "Uploaded", priority: "meta" },
        { key: "branch", label: "Branch" },
      ],
      rows,
      "No media in this scope",
      "Upload a file to reserve a slot. Nothing is transcoded, scanned or marked ready in this demo.",
    ),
    selected,
    upload: {
      acceptedTypes: "MP4, M4A, MP3, JPG, PNG, PDF",
      maxSizeLabel: "2 GB per file",
      disabledReason: undefined,
      requirements: [
        "A quota slot is reserved before the upload starts",
        "The file is scanned before any learner can access it",
        "Captions and transcripts are attached and reviewed separately",
        "Quarantined assets cannot be attached or played",
      ],
    },
    stateLegend: [
      { state: "uploading", label: "Uploading", meaning: "Bytes are still arriving; the provider has not confirmed the object.", tone: "info" },
      { state: "processing", label: "Processing", meaning: "Scan or transcode is running. No finish time is claimed.", tone: "info" },
      { state: "ready", label: "Ready", meaning: "Processed, authorized and attachable.", tone: "success" },
      { state: "failed", label: "Failed", meaning: "Processing failed; retry needs a worker.", tone: "danger" },
      { state: "quarantined", label: "Quarantined", meaning: "Blocked by a safety check; cannot attach or play.", tone: "warning" },
      { state: "archived", label: "Archived", meaning: "Retained for audit; not attachable to new drafts.", tone: "neutral" },
    ],
    notices: cloneNotices("media"),
    notes: [
      "This demo never fakes a completed upload. State changes require a connected provider.",
      "Deleting a referenced asset is out of scope; archival is non-destructive.",
    ],
  };
}

function processingSteps(state: MediaState): { label: string; state: "done" | "active" | "pending" | "blocked"; detail?: string }[] {
  const order = ["Upload", "Malware scan", "Transcode", "Captions / transcript", "Ready to attach"];
  if (state === "uploading") return order.map((label, index) => ({ label, state: index === 0 ? "active" : "pending" }));
  if (state === "processing") return order.map((label, index) => ({ label, state: index === 0 ? "done" : index === 1 ? "active" : "pending", detail: index === 1 ? "Provider reported processing; no completion is simulated." : undefined }));
  if (state === "ready") return order.map((label) => ({ label, state: "done" as const }));
  if (state === "failed") return order.map((label, index) => ({ label, state: index <= 1 ? "done" : index === 2 ? "blocked" : "pending", detail: index === 2 ? "Transcode failed on an unsupported audio track." : undefined }));
  if (state === "quarantined") return order.map((label, index) => ({ label, state: index === 1 ? "blocked" : index === 0 ? "done" : "pending", detail: index === 1 ? "Safety scan quarantined the file." : undefined }));
  return order.map((label) => ({ label, state: "done" as const }));
}

// ---------------------------------------------------------------------------
// LR-13 certificates
// ---------------------------------------------------------------------------

export function buildCertificates(
  ctx: LearningContextInput,
  _state: LearningState,
  _query?: { id?: string },
): import("@/lib/api/types").CertificatesPayload {
  const fixture = fixtureFor(ctx.tenant);
  const templates = fixture.certTemplates;
  const rows = fixture.certRows.filter((row) => inBranchScope(ctx.activeBranchId, row.branchIds));
  const tableRows = rows.map((row) => ({
    id: row.id,
    href: `/t/${ctx.tenant.slug}/learning/certificates?id=${row.id}`,
    cells: {
      learner: { text: row.learnerName, sub: row.offeringTitle, kind: "strong" as const },
      eligibility: { text: row.eligibilityLabel, kind: "badge" as const, tone: row.tone },
      certificate: { text: row.certificateId ?? "—", kind: "mono" as const },
      issued: { text: row.issuedAt ?? "—", sub: row.revokedReason, kind: "text" as const },
      branch: { text: row.branchLabel, kind: "text" as const },
    },
  }));
  return {
    scope: buildLearningScope(ctx),
    templates,
    rows: rows.map(({ branchIds: _branchIds, ...row }) => row),
    table: table(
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
      eligible: rows.filter((row) => row.eligibility === "eligible").length,
      pending: rows.filter((row) => row.eligibility === "pending").length,
      issued: rows.filter((row) => row.eligibility === "issued").length,
      revoked: rows.filter((row) => row.eligibility === "revoked").length,
    },
    policy:
      "Issuance is idempotent and audited. A certificate token is opaque; only minimum verification fields are public. Revocation keeps the record.",
    issueDisabledReason:
      "PDF generation needs a connected certificate provider. Issuance is requested here and only becomes real after server confirmation.",
    revokeRequiresReason: "Revoking a certificate requires a reason and keeps the issued record in history.",
    pdfDisabledReason:
      "No document provider is connected. Download and PDF generation are disabled rather than producing a fake certificate.",
    notes: [
      "Template fields are validated before eligibility is offered.",
      "The demo never represents a certificate as verified; public verification belongs to FE05/LE-12.",
    ],
  };
}

// ---------------------------------------------------------------------------
// LR-14 instructor overview
// ---------------------------------------------------------------------------

export function buildTeachOverview(
  ctx: LearningContextInput,
  state: LearningState,
  _query?: { id?: string },
): import("@/lib/api/types").TeachOverviewPayload {
  const fixture = fixtureFor(ctx.tenant);
  const courses = fixture.courses.filter((course) => inBranchScope(ctx.activeBranchId, course.branchIds)).map((course) => summaryFor(ctx, course, state));
  const queue = fixture.submissions.filter((submission) => inBranchScope(ctx.activeBranchId, submission.branchIds));
  const ungraded = queue.filter((submission) => submission.item.status !== "graded");
  const upcoming = fixture.live
    .filter((session) => inBranchScope(ctx.activeBranchId, session.branchIds))
    .map((session) => ({
      id: session.id,
      title: session.title,
      startAt: session.startAt,
      timezone: session.timezone,
      status: session.status,
      statusLabel: label(session.status),
      tone: TONE_BY_STATUS[session.status] ?? "neutral",
      href: `/t/${ctx.tenant.slug}/live/sessions/${session.id}/lobby`,
    }));
  const metrics: MetricVM[] = [
    {
      id: "teach_courses",
      label: "Assigned courses",
      value: `${courses.length}`,
      definition: "Courses visible in your branch and role scope.",
      period: "As of 3 Dec 2026",
    },
    {
      id: "teach_ungraded",
      label: "Awaiting evaluation",
      value: `${ungraded.length}`,
      definition: "Submitted attempts that are not graded yet in this scope.",
      period: "As of 3 Dec 2026",
    },
    {
      id: "teach_live",
      label: "Upcoming live sessions",
      value: `${upcoming.filter((session) => session.status === "upcoming").length}`,
      definition: "Sessions scheduled in the next 14 days in this branch.",
      period: "Next 14 days",
    },
    {
      id: "teach_closing",
      label: "Assessments closing soon",
      value: `${fixture.assessments.filter((assessment) => inBranchScope(ctx.activeBranchId, assessment.branchIds) && assessment.status === "published").length}`,
      definition: "Published assessments with a closing window in the next 14 days.",
      period: "Next 14 days",
    },
  ];
  const queues: DashboardQueueVM[] = [
    {
      id: "queue_ungraded",
      title: "Evaluation queue",
      description: "Submissions waiting for a human decision.",
      emptyText: "No submissions waiting in this scope.",
      items: ungraded.map((submission) => ({
        id: submission.item.id,
        title: `${submission.item.learnerName} · ${submission.item.assessmentTitle}`,
        meta: `${submission.item.courseTitle} · ${submission.item.submittedAt}`,
        due: submission.item.incidentFlag ? "Incident flag" : submission.item.statusLabel,
        tone: submission.item.incidentFlag ? "warning" : submission.item.tone,
        href: `/t/${ctx.tenant.slug}/learning/evaluation`,
        actionLabel: "Review",
      })),
      href: `/t/${ctx.tenant.slug}/learning/evaluation`,
      actionLabel: "Open evaluation",
    },
    {
      id: "queue_live",
      title: "Upcoming live",
      description: "Sessions you may host or attend in this branch.",
      emptyText: "No live session is scheduled in this scope.",
      items: upcoming
        .filter((session) => session.status !== "canceled")
        .map((session) => ({
          id: session.id,
          title: session.title,
          meta: `${session.startAt.replace("T", " ").slice(0, 16)} · ${session.timezone}`,
          due: session.statusLabel,
          tone: session.tone,
          href: session.href,
          actionLabel: "Lobby",
        })),
      href: `/t/${ctx.tenant.slug}/live/sessions`,
      actionLabel: "All sessions",
    },
    {
      id: "queue_closing",
      title: "Closing soon",
      description: "Assessments and deadlines that need attention.",
      emptyText: "Nothing closes in the next 14 days.",
      items: courses.slice(0, 2).map((course) => ({
        id: `closing_${course.id}`,
        title: course.title,
        meta: `Published ${course.versionLabel} · ${course.branchLabel}`,
        due: "Review",
        tone: course.tone,
        href: `/t/${ctx.tenant.slug}/learning/courses/${course.id}/versions`,
        actionLabel: "Versions",
      })),
      href: `/t/${ctx.tenant.slug}/learning/courses`,
      actionLabel: "All courses",
    },
    {
      id: "queue_messages",
      title: "Learner messages",
      description: "Count only. Conversation content belongs to the community/live modules.",
      emptyText: "No unread learner messages in this scope.",
      items: [
        {
          id: "messages_count",
          title: "Unread learner messages",
          meta: "Thread content is not shown here and is not marked read by this screen.",
          due: `${Math.min(ungraded.length, 3)} unread`,
          tone: "info",
        },
      ],
    },
  ];
  return {
    scope: buildLearningScope(ctx),
    greeting: `Good morning, ${ctx.actor}`,
    period: { label: "This week", from: "2026-12-01", to: "2026-12-07", timeZone: "Asia/Jakarta" },
    metrics,
    queues,
    courses,
    courseTable: table(
      "Assigned courses",
      [
        { key: "course", label: "Course", sortable: true, priority: "primary" },
        { key: "status", label: "Status" },
        { key: "version", label: "Version" },
        { key: "lessons", label: "Outline" },
        { key: "branch", label: "Branch" },
      ],
      courses.map((course) => ({
        id: course.id,
        href: `/t/${ctx.tenant.slug}/learning/courses?id=${course.id}`,
        actionLabel: `Open ${course.title}`,
        cells: {
          course: { text: course.title, sub: course.owner, kind: "strong" as const },
          status: { text: course.statusLabel, kind: "badge" as const, tone: course.tone },
          version: { text: course.versionLabel, kind: "mono" as const },
          lessons: { text: `${course.lessons} lessons`, kind: "text" as const },
          branch: { text: course.branchLabel, kind: "text" as const },
        },
      })),
      "No assigned courses in this scope",
      "A branch filter can hide every course. Clear it or ask an administrator for a grant.",
    ),
    upcoming,
    notices: [
      {
        id: "notice_scope",
        tone: "info",
        title: "Instructor scope",
        description: `Queues and courses are limited to ${ctx.activeBranchId === "all" ? "your permitted branches" : branchName(ctx)}. No branch you do not administer is merged in.`,
      },
    ],
    messagePolicy: "Learner message content is not shown on the instructor overview; only an unread count is exposed until the message module is implemented.",
    notes: ["No AI action is offered here; every grade or publish remains a human decision."],
  };
}

// ---------------------------------------------------------------------------
// Action helpers used by the demo adapter
// ---------------------------------------------------------------------------

export function learningCourseById(ctx: LearningContextInput, courseId: string): CourseSeed {
  return courseFor(ctx, courseId);
}

export function learningOfferingById(ctx: LearningContextInput, offeringId: string): OfferingSeed | undefined {
  const offering = fixtureFor(ctx.tenant).offerings.find((entry) => entry.id === offeringId);
  if (!offering) return undefined;
  if (!inBranchScope(ctx.activeBranchId, offering.branchIds)) return undefined;
  return offering;
}

export function learningOfferingExists(ctx: LearningContextInput, offeringId: string): OfferingSeed | undefined {
  return fixtureFor(ctx.tenant).offerings.find((entry) => entry.id === offeringId);
}

export function learningSubmissionById(ctx: LearningContextInput, submissionId: string): SubmissionSeed | undefined {
  const submission = fixtureFor(ctx.tenant).submissions.find((entry) => entry.item.id === submissionId);
  if (!submission) return undefined;
  if (!inBranchScope(ctx.activeBranchId, submission.branchIds)) return undefined;
  return submission;
}

export function learningSubmissionExists(ctx: LearningContextInput, submissionId: string): SubmissionSeed | undefined {
  return fixtureFor(ctx.tenant).submissions.find((entry) => entry.item.id === submissionId);
}

export function learningAssessmentById(ctx: LearningContextInput, assessmentId: string): AssessmentSeed | undefined {
  const assessment = fixtureFor(ctx.tenant).assessments.find((entry) => entry.id === assessmentId);
  if (!assessment) return undefined;
  if (!inBranchScope(ctx.activeBranchId, assessment.branchIds)) return undefined;
  return assessment;
}

export function learningAssignmentById(ctx: LearningContextInput, assignmentId: string): AssignmentSeed | undefined {
  const assignment = fixtureFor(ctx.tenant).assignments.find((entry) => entry.id === assignmentId);
  if (!assignment) return undefined;
  if (!inBranchScope(ctx.activeBranchId, assignment.branchIds)) return undefined;
  return assignment;
}

export function learningCertificateById(ctx: LearningContextInput, certificateId: string): CertificateRowSeed | undefined {
  const row = fixtureFor(ctx.tenant).certRows.find((entry) => entry.id === certificateId);
  if (!row) return undefined;
  if (!inBranchScope(ctx.activeBranchId, row.branchIds)) return undefined;
  return row;
}

export function learningTemplateFor(ctx: LearningContextInput, templateId: string): CertificateTemplateVM | undefined {
  return fixtureFor(ctx.tenant).certTemplates.find((entry) => entry.id === templateId);
}

export function learningVersionById(ctx: LearningContextInput, courseId: string, versionId: string, state: LearningState): CourseVersionVM | undefined {
  const course = learningCourseById(ctx, courseId);
  return versionsForTenant(ctx, course, state).find((version) => version.id === versionId);
}

export function learningHasBlockingValidation(ctx: LearningContextInput, courseId: string, state: LearningState): ChecklistItemVM[] {
  return detailFor(ctx, learningCourseById(ctx, courseId), state).validation.filter((item) => item.state === "blocked");
}

export function learningPublishedVersion(ctx: LearningContextInput, courseId: string, state: LearningState): number {
  const course = learningCourseById(ctx, courseId);
  if (state.publishedVersions[courseId]) return state.publishedVersions[courseId];
  return course.summary.status === "published" || course.summary.status === "archived" ? course.summary.version : 0;
}

export function validateRubric(rows: { criterion: string; weight: number }[]): { total: number; valid: boolean } {
  const total = rows.reduce((sum, row) => sum + (Number.isFinite(row.weight) ? row.weight : 0), 0);
  const named = rows.every((row) => row.criterion.trim().length > 0);
  return { total, valid: total === 100 && named && rows.length > 0 };
}

export function validationFields(items: ChecklistItemVM[]): string[] {
  return items.filter((item) => item.state === "blocked").map((item) => item.id);
}

export function contextForLearning(
  tenant: TenantSeed,
  roles: RoleKey[],
  activeBranchId: string | "all",
  actor: string,
): LearningContextInput {
  return { tenant, roles, activeBranchId, actor };
}

export function learningNowLabel(): string {
  return NOW_LABEL;
}
