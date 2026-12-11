import { PortError } from "../errors";
import type { PortErrorCode, RegisterInput } from "../types";
import { isResourceId } from "./shared";

/**
 * Typed transport for the Go API. This module contains no business rules: it
 * serialises requests, attaches the bearer token and maps transport failures to
 * port errors. Base URL is public, non-secret configuration.
 */
const DEFAULT_BASE_URL = "/api/v1";
const TOKEN_KEY = "lms.session.token";

export interface ApiErrorBody {
  error?: {
    code?: string;
    message?: string;
    correlationId?: string;
    retryable?: boolean;
  };
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly correlationId?: string;
  readonly retryable: boolean;

  constructor(status: number, body: ApiErrorBody | null) {
    const info = body?.error;
    super(info?.message ?? `Request failed with status ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.code = info?.code ?? "error";
    this.correlationId = info?.correlationId;
    this.retryable = info?.retryable ?? false;
  }
}

function baseUrl(): string {
  const configured = process.env.NEXT_PUBLIC_LMS_API_URL?.trim();
  return (configured && configured.length > 0 ? configured : DEFAULT_BASE_URL).replace(/\/$/, "");
}

export function readToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem(TOKEN_KEY);
}

export function writeToken(token: string): void {
  if (typeof window === "undefined") return;
  window.localStorage.setItem(TOKEN_KEY, token);
}

export function clearToken(): void {
  if (typeof window === "undefined") return;
  window.localStorage.removeItem(TOKEN_KEY);
}

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

async function call<T>(
  method: Method,
  path: string,
  body?: unknown,
  options?: { auth?: boolean; signal?: AbortSignal; expectedStatus?: number },
): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (options?.auth !== false) {
    const token = readToken();
    if (token) headers.Authorization = `Bearer ${token}`;
  }
  let response: Response;
  try {
    response = await fetch(`${baseUrl()}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: options?.signal,
    });
  } catch {
    throw new PortError("offline", "The API is unreachable. Nothing was submitted.");
  }
  if (response.ok && options?.expectedStatus !== undefined && response.status !== options.expectedStatus) {
    throw new ApiError(response.status, { error: { code: "error", message: "Unexpected API response status" } });
  }
  return readResponse<T>(response);
}

async function readResponse<T>(response: Response): Promise<T> {
  if (response.status === 204) {
    return undefined as T;
  }
  let payload: unknown = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok) {
    throw new ApiError(response.status, payload as ApiErrorBody | null);
  }
  const envelope = payload as { data?: T } | null;
  if (!envelope || envelope.data === undefined) {
    throw new ApiError(response.status, { error: { code: "error", message: "Malformed API response" } });
  }
  return envelope.data;
}

export const api = {
  get: <T>(path: string, auth = true) => call<T>("GET", path, undefined, { auth }),
  post: <T>(path: string, body: unknown, auth = true) => call<T>("POST", path, body, { auth }),
  create: <T>(path: string, body: unknown) => call<T>("POST", path, body, { expectedStatus: 201 }),
  put: <T>(path: string, body: unknown, auth = true) => call<T>("PUT", path, body, { auth }),
  patch: <T>(path: string, body: unknown, auth = true) => call<T>("PATCH", path, body, { auth }),
  del: <T>(path: string, auth = true) => call<T>("DELETE", path, undefined, { auth }),
};

/** Map an ApiError to the typed port vocabulary used by screens. */
export function toPortError(error: unknown, fallback: string): PortError {
  if (error instanceof PortError) return error;
  if (error instanceof ApiError) {
    const code: PortErrorCode =
      error.status === 401 || error.status === 403
        ? "denied"
        : error.status === 404
          ? "not_found"
          : error.status === 409
            ? "error"
            : "error";
    return new PortError(code, error.message || fallback, {
      retryable: error.retryable,
      requestId: error.correlationId,
    });
  }
  return new PortError("error", fallback);
}

export interface UserDTO {
  id: string;
  email: string;
  displayName: string;
  emailVerified: boolean;
  /** Server-reported operator allowlist result; absent on older API builds reads as false. */
  platformAccess?: boolean;
  [key: string]: unknown;
}

export interface WorkspaceStateDTO {
  activeTenantId: string;
  activeBranchId: string;
  mode: string;
}

export interface MeDTO {
  user: UserDTO;
  workspace: WorkspaceStateDTO;
}

export interface WorkspaceDTO {
  tenantId: string;
  tenantName: string;
  slug: string;
  preset: string;
  lifecycle: string;
  planName: string;
  role: string;
  modes: string[];
  modules: string[] | null;
  unreadNotifications: number;
  joinedAt: string;
  [key: string]: unknown;
}

export interface WorkspacesDTO {
  memberships: WorkspaceDTO[];
  invitations: AccountInvitationDTO[];
  canCreate: boolean;
  [key: string]: unknown;
}

export interface AccountPreferencesDTO {
  locale: string;
  timeZone: string;
  emailNotifications: boolean;
  productUpdates: boolean;
  updatedAt: string;
  stored: boolean;
  [key: string]: unknown;
}

export interface AccountPreferencesDataDTO {
  preferences: AccountPreferencesDTO;
  [key: string]: unknown;
}

export interface AccountSessionDTO {
  id: string;
  device: string;
  browser: string;
  location: string;
  current: boolean;
  lastActiveAt: string;
  createdAt: string;
  expiresAt: string;
  [key: string]: unknown;
}

export interface AccountSessionsDataDTO {
  sessions: AccountSessionDTO[];
  [key: string]: unknown;
}

export interface AccountDeletionRequestDTO {
  id: string;
  status: "pending_verification" | "scheduled";
  requestedAt: string;
  [key: string]: unknown;
}

export interface AccountDeletionRequestDataDTO {
  request: AccountDeletionRequestDTO | null;
  [key: string]: unknown;
}

export interface AccountInvitationDTO {
  id: string;
  tenantName: string;
  slug: string;
  preset: string;
  role: string;
  invitedBy: string;
  expiresAt: string;
  status: "pending" | "expired";
  [key: string]: unknown;
}

export interface AccountInvitationsDataDTO {
  invitations: AccountInvitationDTO[];
  [key: string]: unknown;
}

export interface DeclineInvitationDTO {
  status: string;
  invitationId: string;
  [key: string]: unknown;
}

export interface BranchDTO {
  id: string;
  code: string;
  name: string;
  status: string;
  timeZone: string;
  address: string;
  [key: string]: unknown;
}

export interface BranchesDTO {
  tenantSlug: string;
  branches: BranchDTO[];
  [key: string]: unknown;
}

export interface SignInDTO {
  token: string;
  expiresAt: string;
  user: UserDTO;
  [key: string]: unknown;
}

export interface SlugCheckDTO {
  slug: string;
  available: boolean;
  status: string;
  message: string;
  [key: string]: unknown;
}

export interface ProvisionDTO {
  tenant: {
    id: string;
    slug: string;
    name: string;
    preset: string;
    lifecycle: string;
    planName: string;
    [key: string]: unknown;
  };
  branch?: BranchDTO;
  [key: string]: unknown;
}

export interface InviteDTO {
  invitationId: string;
  email: string;
  role: string;
  expiresAt: string;
  token?: string;
  [key: string]: unknown;
}

export interface AcceptDTO {
  status: string;
  tenantId: string;
  tenantSlug: string;
  tenantName: string;
  role: string;
  [key: string]: unknown;
}

export interface StatusDTO {
  status: string;
  [key: string]: unknown;
}

export interface TenantModuleDTO {
  key: string;
  name: string;
  category: string;
  description: string;
  state: "enabled" | "available" | "locked" | "dependency";
  source: "" | "core" | "plan" | "addon";
  includedInPlan: boolean;
  activated: boolean;
  dependencies: string[];
  dependents: string[];
  [key: string]: unknown;
}

export interface TenantModulesDTO {
  tenantSlug: string;
  role: string;
  canManage: boolean;
  plan: { name: string; included: string[]; status: string; trialEndsAt: string | null };
  modules: TenantModuleDTO[];
  summary: { enabled: number; available: number; locked: number; dependency: number };
  [key: string]: unknown;
}

export interface BrandingDTO {
  accent: string;
  onAccent: string;
  terminology: Record<string, string>;
  locale: string;
  timeZone: string;
  productName: string;
  updatedAt: string;
  [key: string]: unknown;
}

type BrandingWriteDTO = Pick<BrandingDTO, "accent" | "locale" | "timeZone" | "productName"> & {
  terminology: { key: string; value: string }[];
};

export interface CustomDomainDTO {
  id: string;
  host: string;
  status: "verified" | "pending" | "unverified";
  verified: boolean;
  recordName: string;
  recordValue: string;
  checkedAt: string | null;
  lastError: string;
  createdAt: string;
  [key: string]: unknown;
}

export interface TenantBrandingDTO {
  tenantSlug: string;
  role: string;
  canEdit: boolean;
  branding: BrandingDTO;
  domains: CustomDomainDTO[];
  [key: string]: unknown;
}

export interface PlatformPlanDTO {
  id: string;
  planKey: string;
  planName: string;
  version: number;
  status: "draft" | "published" | "retired";
  currency: string;
  priceMonthMinor: number | null;
  priceYearMinor: number | null;
  trialDays: number | null;
  effectiveAt: string | null;
  publishedAt: string | null;
  modules: string[];
  limits: { key: string; label: string; value: number | null; unit: string }[];
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface PlatformModuleDTO {
  key: string;
  name: string;
  category: string;
  description: string;
  status: "enabled" | "available" | "locked";
  core: boolean;
  dependencies: string[];
  dependents: string[];
  tenants: { ID: string; Name: string; Slug: string }[];
  [key: string]: unknown;
}

export interface PlatformTenantRefDTO {
  ID: string;
  Name: string;
  Slug: string;
  [key: string]: unknown;
}

/**
 * Media library payload mirrors the reviewed LR-12 web contract. Optional
 * fields are carried through so the adapter does not invent values.
 */
export interface MediaLibraryDTO {
  scope: Record<string, unknown>;
  quota: Record<string, unknown>;
  assets: Record<string, unknown>[];
  table: Record<string, unknown>;
  selected: Record<string, unknown> | null;
  upload: Record<string, unknown>;
  stateLegend: Record<string, unknown>[];
  notices: Record<string, unknown>[];
  notes: string[];
  [key: string]: unknown;
}

export interface MediaUploadDTO {
  assetId: string;
  uploadUrl: string;
  expiresAt: string;
  maxBytes: number;
  [key: string]: unknown;
}

async function sendMediaUpload(upload: MediaUploadDTO, file: File, signal?: AbortSignal): Promise<void> {
  // Only accept the provisional Go upload path, rebased onto the configured API.
  const match = typeof upload?.uploadUrl === "string" && /^\/api\/v1(\/media\/uploads\/[\da-f-]+\.[\da-f]+)$/.exec(upload.uploadUrl);
  if (!match || !isResourceId(upload.assetId) || !Number.isSafeInteger(upload.maxBytes) || file.size > upload.maxBytes) {
    throw new PortError("error", "The API returned an invalid upload reservation.");
  }
  let response: Response;
  try {
    response = await fetch(`${baseUrl()}${match[1]}`, {
      method: "PUT",
      headers: { Accept: "application/json", "Content-Type": "application/octet-stream" },
      body: file,
      credentials: "omit",
      redirect: "error",
      signal,
    });
  } catch {
    throw new PortError("offline", "Upload could not be confirmed. Check the media library before trying again.");
  }
  if (!response.ok) await readResponse<never>(response);
  const result = await readResponse<{ id: string; state: string }>(response).catch(() => undefined);
  if (response.status !== 202 || result?.id !== upload.assetId || result?.state !== "processing") {
    throw new PortError("error", "Upload could not be confirmed. Check the media library before trying again.");
  }
}

export interface LearningScopeDTO {
  tenantName: string;
  slug: string;
  preset: string;
  lifecycle: string;
  role: string;
  [key: string]: unknown;
}

export interface LearningBlockDTO {
  id: string;
  kind: string;
  title: string;
  body?: string;
  alt?: string;
  captions?: string;
  mediaAssetId?: string;
  embedUrl?: string;
  required: boolean;
  note?: string;
  [key: string]: unknown;
}

export interface LearningLessonDTO {
  id: string;
  title: string;
  kind: string;
  required: boolean;
  durationSeconds: number;
  note?: string;
  blocks: LearningBlockDTO[];
  [key: string]: unknown;
}

export interface LearningSectionDTO {
  id: string;
  title: string;
  lessons: LearningLessonDTO[];
  [key: string]: unknown;
}

export interface LearningSectionWrite {
  id?: string;
  title: string;
  lessons: {
    id?: string;
    title: string;
    kind: string;
    required: boolean;
    durationSeconds: number;
    note?: string;
    blocks: {
      id?: string;
      kind: string;
      title: string;
      body?: string;
      alt?: string;
      captions?: string;
      mediaAssetId?: string;
      embedUrl?: string;
      required: boolean;
      note?: string;
    }[];
  }[];
}

export interface LearningCourseDTO {
  id: string;
  title: string;
  objective: string;
  locale: string;
  visibility: string;
  prerequisite: string;
  completionRule: string;
  status: string;
  ownerName: string;
  draftRevision: number;
  sectionCount: number;
  lessonCount: number;
  currentVersionId?: string;
  currentVersion: number;
  createdAt: string;
  updatedAt: string;
  publishedAt?: string;
  archivedAt?: string;
  sections: LearningSectionDTO[];
  [key: string]: unknown;
}

export interface LearningCoursesDTO {
  scope: LearningScopeDTO;
  courses: LearningCourseDTO[];
  [key: string]: unknown;
}

export interface LearningVersionDTO {
  id: string;
  courseId: string;
  version: number;
  status: string;
  authorName: string;
  changeSummary: string[];
  publishedAt: string;
  content: {
    title: string;
    objective: string;
    locale: string;
    visibility: string;
    prerequisite: string;
    completionRule: string;
    sections: LearningSectionDTO[];
  };
  [key: string]: unknown;
}

export interface LearningVersionsDTO {
  scope: LearningScopeDTO;
  course: LearningCourseDTO;
  versions: LearningVersionDTO[];
  [key: string]: unknown;
}

export interface LearningOfferingDTO {
  id: string;
  courseId: string;
  courseTitle: string;
  courseObjective?: string;
  courseVisibility?: string;
  coursePrerequisite?: string;
  mode: "instructor_led" | "self_paced" | "cohort";
  cohort: string | null;
  startAt: string | null;
  endAt: string | null;
  timezone: string;
  capacity: number;
  enrolled: number;
  seatsLeft: number;
  status: "draft" | "scheduled" | "active" | "full" | "canceled" | "closed";
  enrollmentPolicy: string;
  access: string;
  accessDuration: string;
  branchId?: string;
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface LearningOfferingsDTO {
  scope: LearningScopeDTO;
  offerings: LearningOfferingDTO[];
  courses: { id: string; title: string }[];
  [key: string]: unknown;
}

export interface LearningEnrollmentDTO {
  id: string;
  offeringId: string;
  learnerUserId?: string;
  learnerEmail: string;
  learnerName: string;
  state: "invited" | "waitlisted" | "enrolled" | "withdrawn" | "revoked" | "expired";
  waitlistPosition: number | null;
  note?: string;
  invitedAt?: string;
  enrolledAt?: string;
  endedAt?: string;
  progress?: { completed: number; total: number; percent: number; label: string };
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface LearningEnrollmentsDTO {
  scope: LearningScopeDTO;
  offering: LearningOfferingDTO;
  enrollments: LearningEnrollmentDTO[];
  counts: { enrolled: number; waitlisted: number; invited: number; revoked: number; capacity: number };
  [key: string]: unknown;
}

export interface LearnerMyLearningDTO {
  scope: LearningScopeDTO;
  enrollments: LearningEnrollmentDTO[];
  offerings: LearningOfferingDTO[];
  discovery: LearningOfferingDTO[];
  [key: string]: unknown;
}

export interface LearnerPlayerDTO {
  scope: LearningScopeDTO;
  offering: { id: string; courseTitle: string; startAt: string | null; endAt: string | null; timezone: string; mode: string; instructor?: string };
  course: { id: string; title: string; objective: string };
  version: { id: string; version: number };
  section: string;
  lesson: { id: string; title: string; kind: string; blocks: (LearningBlockDTO & { sourceStatus?: string })[]; note: string };
  outline: { id: string; title: string; kind: string; required: boolean; durationSeconds: number; blocks?: number; completed: boolean }[];
  progress: { completed: number; total: number; percent: number; label: string };
  ai: { state: string; restrictionReason?: string; policy?: string; [key: string]: unknown };
  [key: string]: unknown;
}

export interface LearnerProgressDTO {
  progress: { completed: number; total: number; percent: number; label: string };
  [key: string]: unknown;
}

// ---------------------------------------------------------------------------
// WP05 assessment / evaluation / CBT transport shapes
// ---------------------------------------------------------------------------

export interface AssessmentOptionDTO {
  id: string;
  label: string;
  [key: string]: unknown;
}

export interface AssessmentQuestionDTO {
  id: string;
  kind: string;
  prompt: string;
  options: AssessmentOptionDTO[];
  correctOptions?: string[];
  acceptableAnswers?: string[];
  points: number;
  subject: string;
  difficulty: string;
  status: string;
  explanation: string;
  poolIds: string[];
  courseId?: string;
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface QuestionBankDTO {
  scope: LearningScopeDTO;
  questions: AssessmentQuestionDTO[];
  pools: AssessmentPoolDTO[];
  [key: string]: unknown;
}

export interface AssessmentPoolDTO {
  id: string;
  title: string;
  description: string;
  courseId?: string;
  questionCount: number;
  approvedCount: number;
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface AssessmentPoolsDTO {
  scope: LearningScopeDTO;
  pools: AssessmentPoolDTO[];
  [key: string]: unknown;
}

export interface AssessmentDTO {
  id: string;
  courseId: string;
  courseTitle: string;
  poolId?: string;
  title: string;
  status: string;
  attemptsAllowed: number;
  timeLimitMinutes: number;
  questionCount: number;
  randomize: boolean;
  passScore: number;
  totalPoints: number;
  release: string;
  allowedResources: string[];
  aiRestriction: string;
  poolSize: number;
  approvedCount: number;
  publishedAt?: string;
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface AssessmentListDTO {
  scope: LearningScopeDTO;
  assessments: AssessmentDTO[];
  [key: string]: unknown;
}

export interface AttemptAnswerDTO {
  id: string;
  questionId: string;
  prompt: string;
  kind: string;
  options: AssessmentOptionDTO[];
  answer: string[];
  flagged: boolean;
  maxPoints: number;
  awarded?: number;
  feedback: string;
  correctAnswer?: string[];
  acceptableAnswers?: string[];
  [key: string]: unknown;
}

export interface AttemptDTO {
  id: string;
  assessmentId: string;
  learnerUserId: string;
  attemptNumber: number;
  state: string;
  startedAt: string;
  deadlineAt?: string;
  submittedAt?: string;
  autosavedAt?: string;
  objectiveScore: number | null;
  manualScore: number | null;
  totalScore: number | null;
  incidentFlag: boolean;
  releasedAt?: string;
  answers: AttemptAnswerDTO[];
  [key: string]: unknown;
}

export interface LearnerAttemptDTO {
  scope: LearningScopeDTO;
  assessment: AssessmentDTO;
  paper: AttemptAnswerDTO[];
  attempt: AttemptDTO | null;
  secondsRemaining: number;
  [key: string]: unknown;
}

export interface LearnerResultDTO {
  scope: LearningScopeDTO;
  assessment: AssessmentDTO;
  state: string;
  attempt: AttemptDTO;
  answers: AttemptAnswerDTO[];
  history: AttemptDTO[];
  [key: string]: unknown;
}

export interface EvaluationItemDTO {
  attempt: AttemptDTO;
  learnerName: string;
  assessmentTitle: string;
  courseTitle: string;
  courseId: string;
  [key: string]: unknown;
}

export interface EvaluationListDTO {
  scope: LearningScopeDTO;
  items: EvaluationItemDTO[];
  [key: string]: unknown;
}

export interface EvaluationDetailDTO {
  scope: LearningScopeDTO;
  item: EvaluationItemDTO;
  answers: AttemptAnswerDTO[];
  totalPoints: number;
  feedback: string;
  gradeChanged: boolean;
  [key: string]: unknown;
}

export interface GradebookCellDTO {
  state: string;
  score?: number;
  [key: string]: unknown;
}

export interface GradebookRowDTO {
  learnerUserId: string;
  learnerName: string;
  learnerEmail: string;
  cells: Record<string, GradebookCellDTO>;
  [key: string]: unknown;
}

export interface GradebookRevisionDTO {
  id: string;
  learnerUserId: string;
  previousScore: number;
  newScore: number;
  reason: string;
  at: string;
  [key: string]: unknown;
}

export interface GradebookDTO {
  scope: LearningScopeDTO;
  assessments: AssessmentDTO[];
  rows: GradebookRowDTO[];
  history: GradebookRevisionDTO[];
  [key: string]: unknown;
}

export interface AssignmentDTO {
  id: string;
  courseId: string;
  courseTitle: string;
  title: string;
  instructions: string;
  status: string;
  dueAt?: string;
  timezone: string;
  latePolicy: string;
  feedbackMode: string;
  rubric: { id: string; criterion: string; weight: number; levels: { label: string; descriptor: string }[] }[];
  submitted: number;
  graded: number;
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface AssignmentListDTO {
  scope: LearningScopeDTO;
  assignments: AssignmentDTO[];
  [key: string]: unknown;
}

export interface LearnerSubmissionDTO {
  id: string;
  state: string;
  text: string;
  submittedAt?: string;
  gradeScore?: number;
  gradeFeedback?: string;
  gradedAt?: string;
  gradeRevisionReason: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface LearnerAssignmentDTO {
  scope: LearningScopeDTO;
  assignment: AssignmentDTO;
  submission: LearnerSubmissionDTO | null;
  [key: string]: unknown;
}

export interface SubmissionListDTO {
  scope: LearningScopeDTO;
  assignment: AssignmentDTO;
  submissions: {
    id: string;
    learnerUserId: string;
    learnerName: string;
    state: string;
    text: string;
    submittedAt?: string;
    gradeScore?: number;
    gradeFeedback?: string;
    gradedAt?: string;
    gradeRevisionReason: string;
    updatedAt: string;
  }[];
  [key: string]: unknown;
}

export interface ExamSessionDTO {
  id: string;
  title: string;
  courseId: string;
  courseTitle: string;
  poolId?: string;
  questionCount: number;
  capacity: number;
  registered: number;
  windowStart: string;
  windowEnd: string;
  timezone: string;
  state: string;
  eligibilityNote: string;
  createdAt: string;
  updatedAt: string;
  [key: string]: unknown;
}

export interface ExamSessionListDTO {
  scope: LearningScopeDTO;
  sessions: ExamSessionDTO[];
  [key: string]: unknown;
}

export interface ExamIncidentDTO {
  id: string;
  sessionId: string;
  sessionName: string;
  learnerUserId: string;
  learnerName: string;
  signal: string;
  occurredAt: string;
  durationSeconds: number;
  state: string;
  accommodationMinutes: number;
  accommodationGrantedAt?: string;
  accommodationExpiresAt?: string;
  decision?: string;
  decisionReason: string;
  decidedAt?: string;
  createdAt: string;
  [key: string]: unknown;
}

export interface ExamIncidentEventDTO {
  id: string;
  action: string;
  detail: string;
  at: string;
  actorUserId?: string;
  [key: string]: unknown;
}

export interface ExamIncidentItemDTO {
  incident: ExamIncidentDTO;
  history: ExamIncidentEventDTO[];
  [key: string]: unknown;
}

export interface ExamIncidentListDTO {
  scope: LearningScopeDTO;
  incidents: ExamIncidentItemDTO[];
  [key: string]: unknown;
}

export interface ExamIncidentMutationDTO {
  scope: LearningScopeDTO;
  incident: ExamIncidentDTO;
  history?: ExamIncidentEventDTO[];
  [key: string]: unknown;
}

// ---------------------------------------------------------------------------
// WP06 communication, reporting and certification
// ---------------------------------------------------------------------------

export interface EngagementCalendarEventDTO {
  id: string;
  title: string;
  type: string;
  startsAt: string;
  endsAt: string;
  timezone: string;
  status: string;
  courseTitle?: string;
  note?: string;
  [key: string]: unknown;
}

export interface AnnouncementDTO {
  id: string;
  subject: string;
  body: string;
  audience: string;
  status: string;
  scheduledAt: string | null;
  publishedAt: string | null;
  [key: string]: unknown;
}

export interface EngagementCalendarDTO {
  scope: LearningScopeDTO;
  events: EngagementCalendarEventDTO[];
  announcement: AnnouncementDTO | null;
  audiences: { value: string; recipientCount: number }[];
  timezone: string;
  from: string;
  to: string;
  [key: string]: unknown;
}

export interface CertificateTemplateDTO {
  id: string;
  name: string;
  issuer: string;
  criteria: string[];
  validityMonths: number;
  status: string;
  [key: string]: unknown;
}

export interface CertificateRowDTO {
  id: string;
  templateId: string;
  learnerName: string;
  offeringTitle: string;
  branchName: string;
  completedAt: string | null;
  eligibility: string;
  certificateId: string | null;
  issuedAt: string | null;
  revokedReason?: string;
  completionPercent: number;
  [key: string]: unknown;
}

export interface CertificatesDTO {
  scope: LearningScopeDTO;
  templates: CertificateTemplateDTO[];
  rows: CertificateRowDTO[];
  counts: { eligible: number; pending: number; issued: number; revoked: number };
  templateReady: boolean;
  issueBlocked?: string;
  revokeNeedsText: string;
  [key: string]: unknown;
}

export interface LearnerCertificateDTO {
  id: string;
  courseTitle: string;
  state: string;
  issuedAt: string | null;
  verificationToken?: string;
  revokedReason?: string;
  [key: string]: unknown;
}

export interface LearnerCertificatesDTO {
  scope: LearningScopeDTO;
  certificates: LearnerCertificateDTO[];
  pending: { offeringId: string; courseTitle: string }[];
  policy: string;
  [key: string]: unknown;
}

export interface NotificationDTO {
  id: string;
  title: string;
  body: string;
  category: string;
  href?: string;
  readAt: string | null;
  createdAt: string;
  [key: string]: unknown;
}

export interface NotificationPreferenceDTO {
  category: string;
  inApp: boolean;
  email: boolean;
  updatedAt?: string;
  [key: string]: unknown;
}

export interface NotificationsDTO {
  scope: LearningScopeDTO;
  notifications: NotificationDTO[];
  preferences: NotificationPreferenceDTO[];
  quietHours: { from: string; to: string; timeZone: string };
  [key: string]: unknown;
}

export interface ReportDefinitionDTO {
  id: string;
  label: string;
  description: string;
  metric: string;
  aggregation: string;
  period: string;
  exclusions: string;
  unit: string;
  value: number | null;
  note?: string;
  [key: string]: unknown;
}

export interface ReportCatalogDTO {
  scope: LearningScopeDTO;
  period: { label: string; from: string; to: string };
  definitions: ReportDefinitionDTO[];
  [key: string]: unknown;
}

export interface ExportJobDTO {
  id: string;
  definitionId: string;
  definitionLabel: string;
  format: string;
  state: string;
  rowCount: number;
  requestedBy?: string;
  requestedAt: string;
  completedAt: string | null;
  expiresAt: string | null;
  error?: string;
  [key: string]: unknown;
}

export interface ExportJobsDTO {
  scope: LearningScopeDTO;
  jobs: ExportJobDTO[];
  definitions: ReportDefinitionDTO[];
  [key: string]: unknown;
}

export interface CertificateVerificationDTO {
  state: "valid" | "expired" | "revoked" | "not_found";
  holderName: string | null;
  courseTitle: string | null;
  issuer: string | null;
  issuedAt: string | null;
  expiresAt: string | null;
  [key: string]: unknown;
}

export function toIdentityPortError(error: unknown, fallback: string): PortError {
  if (error instanceof ApiError && (error.status === 429 || error.status === 503)) {
    return new PortError(error.status === 429 ? "quota" : "unavailable", fallback, {
      retryable: true,
      requestId: error.correlationId,
    });
  }
  return toPortError(error, fallback);
}

/** API surface used by the live adapter. */
export const liveApi = {
  me: () => api.get<MeDTO>("/auth/me"),
  workspaces: () => api.get<WorkspacesDTO>("/account/workspaces"),
  branches: (slug: string) => api.get<BranchesDTO>(`/tenants/${encodeURIComponent(slug)}/branches`),
  register: (input: RegisterInput) => api.post<{ user: UserDTO }>("/auth/register", input, false),
  signIn: (email: string, password: string) => api.post<SignInDTO>("/auth/sign-in", { email, password }, false),
  signOut: () => api.post<void>("/auth/sign-out", {}),
  requestEmailVerification: (email: string) =>
    api.post<{ status: "sent_generic" }>("/auth/email-verification/request", { email }, false),
  confirmEmailVerification: (token: string) =>
    api.post<{ status: "done" }>("/auth/email-verification/confirm", { token }, false),
  requestPasswordReset: (email: string) => api.post<{ status: "sent_generic" }>("/auth/password-reset/request", { email }, false),
  completePasswordReset: (token: string, password: string, confirm: string) =>
    api.post<{ status: "done" }>("/auth/password-reset/complete", { token, password, confirm }, false),
  checkSlug: (slug: string) => api.get<SlugCheckDTO>(`/tenants/check-slug?slug=${encodeURIComponent(slug)}`, false),
  provision: (input: {
    organizationName: string;
    slug: string;
    preset: string;
    ownerEmail: string;
    branchName: string;
  }) => api.post<ProvisionDTO>("/tenants/provision", input),
  invite: (slug: string, input: { email: string; role: string }) =>
    api.post<InviteDTO>(`/tenants/${encodeURIComponent(slug)}/invites`, input),
  acceptInvitation: (invitationId: string) =>
    api.post<AcceptDTO>("/tenant-invitations/accept", { invitationId }),
  declineInvitation: (invitationId: string) =>
    api.post<DeclineInvitationDTO>(`/tenant-invitations/${encodeURIComponent(invitationId)}/decline`, {}),
  accountInvitations: () => api.get<AccountInvitationsDataDTO>("/account/invitations"),
  accountPreferences: () => api.get<AccountPreferencesDataDTO>("/account/preferences"),
  updateAccountPreferences: (input: {
    locale: string;
    timeZone: string;
    emailNotifications: boolean;
    productUpdates: boolean;
  }) => api.put<AccountPreferencesDataDTO>("/account/preferences", input),
  accountSessions: () => api.get<AccountSessionsDataDTO>("/account/sessions"),
  revokeAccountSession: (sessionId: string) => api.del<void>(`/account/sessions/${encodeURIComponent(sessionId)}`),
  accountDeletionRequest: () => api.get<AccountDeletionRequestDataDTO>("/account/deletion-request"),
  requestAccountDeletion: (confirmation: string) =>
    api.post<AccountDeletionRequestDataDTO>("/account/deletion-request", { confirmation }),
  setWorkspace: (input: { tenantId?: string; branchId?: string; mode?: string }) =>
    api.patch<StatusDTO>("/account/workspace", input),
  tenantModules: (slug: string) => api.get<TenantModulesDTO>(`/tenants/${encodeURIComponent(slug)}/modules`),
  tenantBranding: (slug: string, signal?: AbortSignal) =>
    call<TenantBrandingDTO>("GET", `/tenants/${encodeURIComponent(slug)}/branding`, undefined, { signal }),
  saveBranding: (slug: string, input: BrandingWriteDTO, signal?: AbortSignal) =>
    call<{ branding: BrandingDTO }>("PUT", `/tenants/${encodeURIComponent(slug)}/branding`, input, { signal }),
  requestDomain: (slug: string, host: string) =>
    api.post<{ domain: CustomDomainDTO }>(`/tenants/${encodeURIComponent(slug)}/domains`, { host }),
  verifyDomain: (slug: string, domainId: string) =>
    api.post<{ domain: CustomDomainDTO; matched: boolean; message: string }>(
      `/tenants/${encodeURIComponent(slug)}/domains/${encodeURIComponent(domainId)}/verify`,
      {},
    ),
  activateModule: (slug: string, key: string, reason: string) =>
    api.post<{ moduleKey: string; state: string }>(
      `/tenants/${encodeURIComponent(slug)}/modules/${encodeURIComponent(key)}/activate`,
      { reason },
    ),
  deactivateModule: (slug: string, key: string, reason: string) =>
    api.post<{ moduleKey: string; state: string }>(
      `/tenants/${encodeURIComponent(slug)}/modules/${encodeURIComponent(key)}/deactivate`,
      { reason },
    ),
  platformModules: () => api.get<{ modules: PlatformModuleDTO[]; summary: { enabled: number; available: number; locked: number } }>("/platform/modules"),
  platformPlans: () => api.get<{ plans: PlatformPlanDTO[] }>("/platform/plans"),
  platformTenants: () => api.get<{ tenants: PlatformTenantRefDTO[] }>("/platform/tenants"),
  publishPlan: (planId: string) => api.post<{ plan: PlatformPlanDTO }>(`/platform/plans/${encodeURIComponent(planId)}/publish`, {}),
  learningCourses: (slug: string, branchId?: string) =>
    api.get<LearningCoursesDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/courses${branchId ? `?branchId=${encodeURIComponent(branchId)}` : ""}`,
    ),
  learningCourse: (slug: string, courseId: string) =>
    api.get<{ scope: LearningScopeDTO; course: LearningCourseDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/courses/${encodeURIComponent(courseId)}`,
    ),
  createLearningCourse: (slug: string, input: { title: string; objective?: string; visibility?: string; branchId?: string }) =>
    api.post<{ scope: LearningScopeDTO; course: LearningCourseDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/courses`,
      input,
    ),
  updateLearningDraftMetadata: (slug: string, courseId: string, input: { title: string; objective: string }) =>
    api.patch<{ scope: LearningScopeDTO; course: LearningCourseDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/courses/${encodeURIComponent(courseId)}/draft`, input,
    ),
  saveLearningDraft: (
    slug: string,
    courseId: string,
    input: {
      title: string;
      objective?: string;
      locale?: string;
      visibility?: string;
      prerequisite?: string;
      completionRule?: string;
      baseVersionId?: string;
      expectedDraftRevision?: number;
      sections?: LearningSectionWrite[];
    },
  ) =>
    api.put<{ scope: LearningScopeDTO; course: LearningCourseDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/courses/${encodeURIComponent(courseId)}/draft`,
      input,
    ),
  publishLearningVersion: (slug: string, courseId: string, input: { reason: string; confirm: boolean }) =>
    api.post<{ scope: LearningScopeDTO; course: LearningCourseDTO; version: LearningVersionDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/courses/${encodeURIComponent(courseId)}/publish`,
      input,
    ),
  archiveLearningCourse: (slug: string, courseId: string) =>
    api.post<void>(`/tenants/${encodeURIComponent(slug)}/learning/courses/${encodeURIComponent(courseId)}/archive`, {}),
  learningVersions: (slug: string, courseId: string) =>
    api.get<LearningVersionsDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/courses/${encodeURIComponent(courseId)}/versions`,
    ),
  learningOfferings: (slug: string, courseId?: string) =>
    api.get<LearningOfferingsDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/offerings${courseId ? `?courseId=${encodeURIComponent(courseId)}` : ""}`,
    ),
  createLearningOffering: (
    slug: string,
    input: {
      courseId: string;
      mode: string;
      cohort?: string;
      startAt?: string;
      endAt?: string;
      timezone: string;
      capacity: number;
      enrollmentPolicy: string;
      access?: string;
      accessDuration?: string;
      branchId?: string;
    },
  ) => api.post<{ offering: LearningOfferingDTO }>(`/tenants/${encodeURIComponent(slug)}/learning/offerings`, input),
  updateLearningOffering: (
    slug: string,
    offeringId: string,
    input: {
      mode: string;
      cohort?: string;
      startAt?: string;
      endAt?: string;
      timezone: string;
      capacity: number;
      enrollmentPolicy: string;
      access: string;
      accessDuration?: string;
      status?: string;
    },
  ) =>
    api.put<{ offering: LearningOfferingDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/offerings/${encodeURIComponent(offeringId)}`,
      input,
    ),
  learningEnrollments: (slug: string, offeringId: string) =>
    api.get<LearningEnrollmentsDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/offerings/${encodeURIComponent(offeringId)}/enrollments`,
    ),
  applyLearningEnrollment: (
    slug: string,
    offeringId: string,
    input: { learnerEmail: string; action: string; note?: string },
  ) =>
    api.post<{ enrollment: LearningEnrollmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/offerings/${encodeURIComponent(offeringId)}/enrollments`,
      input,
    ),
  myLearning: (slug: string) =>
    api.get<LearnerMyLearningDTO>(`/tenants/${encodeURIComponent(slug)}/learning/my-learning`),
  learningPlayer: (slug: string, offeringId: string, lessonId?: string) =>
    api.get<LearnerPlayerDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/offerings/${encodeURIComponent(offeringId)}/player` +
        (lessonId ? `?lessonId=${encodeURIComponent(lessonId)}` : ""),
    ),
  saveLearningProgress: (
    slug: string,
    offeringId: string,
    input: { lessonId: string; seconds: number; complete: boolean; bookmarked?: boolean },
  ) =>
    api.post<LearnerProgressDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/offerings/${encodeURIComponent(offeringId)}/progress`,
      input,
    ),
  mediaLibrary: (slug: string, assetId?: string) =>
    api.get<MediaLibraryDTO>(
      `/tenants/${encodeURIComponent(slug)}/media${assetId ? `?id=${encodeURIComponent(assetId)}` : ""}`,
    ),
  createMediaUpload: (slug: string, input: { fileName: string; sizeBytes: number; kind: string }, signal?: AbortSignal) =>
    call<MediaUploadDTO>("POST", `/tenants/${encodeURIComponent(slug)}/media/uploads`, input, { signal }),
  sendMediaUpload,
  retryMedia: (slug: string, assetId: string) =>
    api.post<{ id: string; state: string }>(
      `/tenants/${encodeURIComponent(slug)}/media/${encodeURIComponent(assetId)}/retry`,
      {},
    ),
  mediaEmbedHosts: (slug: string) =>
    api.get<{ hosts: { host: string; createdAt: string }[]; canManage: boolean }>(
      `/tenants/${encodeURIComponent(slug)}/media/embed-hosts`,
    ),
  addMediaEmbedHost: (slug: string, host: string) =>
    api.post<{ hosts: { host: string; createdAt: string }[]; canManage: boolean }>(
      `/tenants/${encodeURIComponent(slug)}/media/embed-hosts`,
      { host },
    ),
  removeMediaEmbedHost: (slug: string, host: string) =>
    api.del<{ hosts: { host: string; createdAt: string }[]; canManage: boolean }>(
      `/tenants/${encodeURIComponent(slug)}/media/embed-hosts/${encodeURIComponent(host)}`,
    ),
  learningQuestionBank: (slug: string, courseId?: string) =>
    api.get<QuestionBankDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/question-bank${courseId ? `?courseId=${encodeURIComponent(courseId)}` : ""}`,
    ),
  learningPools: (slug: string, courseId?: string) =>
    api.get<AssessmentPoolsDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/pools${courseId ? `?courseId=${encodeURIComponent(courseId)}` : ""}`,
    ),
  createLearningQuestion: (slug: string, input: Record<string, unknown>) =>
    api.post<{ scope: LearningScopeDTO; question: AssessmentQuestionDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/questions`,
      input,
    ),
  updateLearningQuestion: (slug: string, questionId: string, input: Record<string, unknown>) =>
    api.put<{ scope: LearningScopeDTO; question: AssessmentQuestionDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/questions/${encodeURIComponent(questionId)}`,
      input,
    ),
  createLearningPool: (slug: string, input: Record<string, unknown>) =>
    api.post<{ scope: LearningScopeDTO; pool: AssessmentPoolDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/pools`,
      input,
    ),
  replaceLearningPoolMembers: (slug: string, poolId: string, questionIds: string[]) =>
    api.put<{ scope: LearningScopeDTO; pool: AssessmentPoolDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/pools/${encodeURIComponent(poolId)}/questions`,
      { questionIds },
    ),
  learningAssessments: (slug: string, courseId?: string) =>
    api.get<AssessmentListDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments${courseId ? `?courseId=${encodeURIComponent(courseId)}` : ""}`,
    ),
  learningAssessment: (slug: string, assessmentId: string) =>
    api.get<{ scope: LearningScopeDTO; assessment: AssessmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}`,
    ),
  createLearningAssessment: (slug: string, input: Record<string, unknown>) =>
    api.post<{ scope: LearningScopeDTO; assessment: AssessmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments`,
      input,
    ),
  saveLearningAssessmentRules: (slug: string, assessmentId: string, input: Record<string, unknown>) =>
    api.put<{ scope: LearningScopeDTO; assessment: AssessmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}/rules`,
      input,
    ),
  publishLearningAssessment: (slug: string, assessmentId: string, input: { reason: string; confirm: boolean }) =>
    api.post<{ scope: LearningScopeDTO; assessment: AssessmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}/publish`,
      input,
    ),
  learningAttempt: (slug: string, assessmentId: string) =>
    api.get<LearnerAttemptDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}/attempt`,
    ),
  startLearningAttempt: (slug: string, assessmentId: string) =>
    api.post<LearnerAttemptDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}/attempts`,
      {},
    ),
  saveLearningAttempt: (slug: string, attemptId: string, input: { answers: ({ questionId: string; value: string; values?: never } | { questionId: string; values: string[]; value?: never })[]; flagged: string[] }) =>
    api.put<LearnerAttemptDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/attempts/${encodeURIComponent(attemptId)}`,
      input,
    ),
  submitLearningAttempt: (slug: string, attemptId: string, input: { answers: ({ questionId: string; value: string; values?: never } | { questionId: string; values: string[]; value?: never })[]; flagged: string[] }) =>
    api.post<LearnerAttemptDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/attempts/${encodeURIComponent(attemptId)}/submit`,
      input,
    ),
  learningResult: (slug: string, assessmentId: string) =>
    api.get<LearnerResultDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}/result`,
    ),
  learningEvaluation: (slug: string, assessmentId: string) =>
    api.get<EvaluationListDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}/evaluation`,
    ),
  learningEvaluationDetail: (slug: string, attemptId: string) =>
    api.get<EvaluationDetailDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/attempts/${encodeURIComponent(attemptId)}/evaluation`,
    ),
  gradeLearningAttempt: (
    slug: string,
    attemptId: string,
    input: { answers: { questionId: string; awarded: number; feedback: string }[]; feedback: string; reason?: string },
  ) =>
    api.post<EvaluationDetailDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/attempts/${encodeURIComponent(attemptId)}/grade`,
      input,
    ),
  publishLearningGrades: (slug: string, assessmentId: string, input: { learnerIds: string[]; reason: string }) =>
    api.post<{ scope: LearningScopeDTO; published: { id: string; learnerUserId: string; reason: string; publishedAt: string }[]; count: number }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assessments/${encodeURIComponent(assessmentId)}/grades/publish`,
      input,
    ),
  learningGradebook: (slug: string, courseId?: string) =>
    api.get<GradebookDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/gradebook${courseId ? `?courseId=${encodeURIComponent(courseId)}` : ""}`,
    ),
  learningAssignments: (slug: string, courseId?: string) =>
    api.get<AssignmentListDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assignments${courseId ? `?courseId=${encodeURIComponent(courseId)}` : ""}`,
    ),
  learningAssignment: (slug: string, assignmentId: string) =>
    api.get<{ scope: LearningScopeDTO; assignment: AssignmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assignments/${encodeURIComponent(assignmentId)}`,
    ),
  createLearningAssignment: (slug: string, input: Record<string, unknown>) =>
    api.post<{ scope: LearningScopeDTO; assignment: AssignmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assignments`,
      input,
    ),
  saveLearningAssignment: (slug: string, assignmentId: string, input: Record<string, unknown>) =>
    api.put<{ scope: LearningScopeDTO; assignment: AssignmentDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/assignments/${encodeURIComponent(assignmentId)}`,
      input,
    ),
  learnerAssignment: (slug: string, assignmentId: string) =>
    api.get<LearnerAssignmentDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assignments/${encodeURIComponent(assignmentId)}/learner`,
    ),
  saveLearnerSubmission: (slug: string, assignmentId: string, text: string) =>
    api.post<LearnerAssignmentDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assignments/${encodeURIComponent(assignmentId)}/submissions`,
      { text },
    ),
  learningSubmissions: (slug: string, assignmentId: string) =>
    api.get<SubmissionListDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/assignments/${encodeURIComponent(assignmentId)}/submissions`,
    ),
  gradeLearningSubmission: (slug: string, submissionId: string, input: { score: number; feedback: string; reason?: string }) =>
    api.post<{ scope: LearningScopeDTO; submission: Record<string, unknown> }>(
      `/tenants/${encodeURIComponent(slug)}/learning/submissions/${encodeURIComponent(submissionId)}/grade`,
      input,
    ),
  learningExamSessions: (slug: string) =>
    api.get<ExamSessionListDTO>(`/tenants/${encodeURIComponent(slug)}/learning/exam-sessions`),
  scheduleLearningExamSession: (slug: string, input: Record<string, unknown>) =>
    api.post<{ scope: LearningScopeDTO; session: ExamSessionDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/exam-sessions`,
      input,
    ),
  recordExamIncident: (
    slug: string,
    sessionId: string,
    input: { signal: string; durationSeconds: number; occurredAt: string },
  ) =>
    api.post<ExamIncidentMutationDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/exam-sessions/${encodeURIComponent(sessionId)}/incidents`,
      input,
    ),
  learningExamIncidents: (slug: string) =>
    api.get<ExamIncidentListDTO>(`/tenants/${encodeURIComponent(slug)}/learning/exam-incidents`),
  decideLearningExamIncident: (slug: string, incidentId: string, input: { decision: string; reason: string }) =>
    api.post<ExamIncidentMutationDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/exam-incidents/${encodeURIComponent(incidentId)}/decision`,
      input,
    ),
  grantLearningExamAccommodation: (
    slug: string,
    incidentId: string,
    input: { extraMinutes: number; expiresAt: string; reason: string },
  ) =>
    api.post<ExamIncidentMutationDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/exam-incidents/${encodeURIComponent(incidentId)}/accommodation`,
      input,
    ),
  learningCalendar: (slug: string, branchId?: string) =>
    api.get<EngagementCalendarDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/calendar${branchId ? `?branchId=${encodeURIComponent(branchId)}` : ""}`,
    ),
  saveAnnouncement: (
    slug: string,
    input: { subject: string; body: string; audience: string; scheduledAt?: string | null },
  ) =>
    api.post<{ scope: LearningScopeDTO; announcement: AnnouncementDTO }>(
      `/tenants/${encodeURIComponent(slug)}/learning/announcements`,
      input,
    ),
  publishAnnouncement: (slug: string, announcementId: string) =>
    api.post<{ scope: LearningScopeDTO; status: string; recipients: number }>(
      `/tenants/${encodeURIComponent(slug)}/learning/announcements/${encodeURIComponent(announcementId)}/publish`,
      {},
    ),
  learningCertificates: (slug: string, branchId?: string) =>
    api.get<CertificatesDTO>(
      `/tenants/${encodeURIComponent(slug)}/learning/certificates${branchId ? `?branchId=${encodeURIComponent(branchId)}` : ""}`,
    ),
  changeCertificate: (slug: string, input: { rowId: string; intent: string; reason?: string }) =>
    api.post<{ scope: LearningScopeDTO; rowId: string; certificateId: string; status: string; message: string }>(
      `/tenants/${encodeURIComponent(slug)}/learning/certificates`,
      input,
    ),
  myCertificates: (slug: string) =>
    api.get<LearnerCertificatesDTO>(`/tenants/${encodeURIComponent(slug)}/learning/my-certificates`),
  learnerNotifications: (slug: string) =>
    api.get<NotificationsDTO>(`/tenants/${encodeURIComponent(slug)}/learning/notifications`),
  markNotificationRead: (slug: string, notificationId: string) =>
    api.post<{ scope: LearningScopeDTO; status: string }>(
      `/tenants/${encodeURIComponent(slug)}/learning/notifications/${encodeURIComponent(notificationId)}/read`,
      {},
    ),
  updateNotificationPreference: (
    slug: string,
    category: string,
    input: { inApp: boolean; email: boolean },
  ) =>
    api.put<{ scope: LearningScopeDTO; category: string; inApp: boolean; email: boolean }>(
      `/tenants/${encodeURIComponent(slug)}/learning/notifications/preferences/${encodeURIComponent(category)}`,
      input,
    ),
  reportCatalog: (slug: string, branchId?: string) =>
    api.get<ReportCatalogDTO>(
      `/tenants/${encodeURIComponent(slug)}/reports/catalog${branchId ? `?branchId=${encodeURIComponent(branchId)}` : ""}`,
    ),
  reportExports: (slug: string) => api.get<ExportJobsDTO>(`/tenants/${encodeURIComponent(slug)}/reports/exports`),
  requestReportExport: (slug: string, input: { definitionId: string; format: string }) =>
    api.post<{ scope: LearningScopeDTO; jobId: string; definitionId: string; format: string; created: boolean; status: string; message: string }>(
      `/tenants/${encodeURIComponent(slug)}/reports/exports`,
      input,
    ),
  verifyCertificate: (token: string) =>
    api.get<CertificateVerificationDTO>(`/certificates/verify/${encodeURIComponent(token)}`, false),
};
