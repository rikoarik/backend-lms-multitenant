/**
 * Typed calls for the School + Higher Education module.
 *
 * Each team owns its own call file so nobody contends on `live/client.ts`.
 * `api` is the shared transport (base URL, bearer token, error mapping); these
 * wrappers only bind a path + DTO. Keep DTOs byte-faithful to the Go handler —
 * `internal/school/transport/http/handler.go`,
 * `internal/highered/transport/http/handler.go` and
 * `shared/contracts/openapi/v1.yaml`.
 *
 * Note: the roster, attendance, report-card, guardian, tuition, portal and
 * higher-education responses do **not** carry a `scope` block. The adapter
 * therefore resolves scope from the verified session membership; nothing is
 * copied from a route param.
 */
import { api } from "../client";

export interface SchoolScopeDTO {
  tenantName: string;
  slug: string;
  preset: string;
  lifecycle: string;
  role: string;
}

export interface SchoolGradeBandDTO {
  min: number;
  label: string;
}

export interface SchoolYearDTO {
  id: string;
  name: string;
  startsAt: string;
  endsAt: string;
  state: string;
  gradingScale: SchoolGradeBandDTO[];
}

export interface SchoolTermDTO {
  id: string;
  academicYearId: string;
  name: string;
  sequence: number;
  startsAt: string;
  endsAt: string;
  state: string;
  gradingScale: SchoolGradeBandDTO[];
}

export interface SchoolSubjectDTO {
  name: string;
  courseId?: string;
}

export interface SchoolClassDTO {
  id: string;
  termId: string;
  branchId?: string;
  name: string;
  homeroomTeacherId?: string;
  homeroomTeacher: string;
  room: string;
  capacity: number;
  learnerCount: number;
  subjects: SchoolSubjectDTO[];
}

export interface SchoolAcademicDTO {
  scope: SchoolScopeDTO;
  years: SchoolYearDTO[];
  terms: SchoolTermDTO[];
  classes: SchoolClassDTO[];
}

export interface SchoolRosterMemberDTO {
  userId: string;
  displayName: string;
  email: string;
  role: string;
  state: string;
}

/** `GET /school/classes/{classId}/roster` — `{class, members}`. */
export interface SchoolRosterDTO {
  class: SchoolClassDTO;
  members: SchoolRosterMemberDTO[];
}

export interface SchoolAttendanceSummaryDTO {
  present: number;
  absent: number;
  late: number;
  excused: number;
  total: number;
}

export interface SchoolAttendanceRecordDTO {
  id: string;
  classId: string;
  learnerUserId: string;
  learnerName: string;
  sessionDate: string;
  state: string;
  source: string;
  minutes: number;
  correctionReason: string;
}

/** `GET /school/classes/{classId}/attendance` — `{class, date, records, roster, summary}`. */
export interface SchoolAttendanceDTO {
  class: SchoolClassDTO;
  date: string;
  records: SchoolAttendanceRecordDTO[];
  roster: SchoolRosterMemberDTO[];
  summary: SchoolAttendanceSummaryDTO;
  canRecord: boolean;
}

export interface SchoolReportSubjectDTO {
  subject: string;
  courseId?: string;
  scorePercent?: number;
  grade: string;
}

export interface SchoolReportCardDTO {
  learnerId: string;
  learnerName: string;
  class: string;
  state: string;
  revision: number;
  subjects: SchoolReportSubjectDTO[];
  attendance: SchoolAttendanceSummaryDTO;
  average?: number;
  publishedAt?: string;
  computedAt: string;
}

/** `GET /school/terms/{termId}/report-cards` — `{term, cards}`. */
export interface SchoolReportCardsDTO {
  term: SchoolTermDTO;
  cards: SchoolReportCardDTO[];
}

export interface SchoolGuardianDTO {
  id: string;
  guardianUserId: string;
  guardianName: string;
  learnerUserId: string;
  learnerName: string;
  relationship: string;
  state: string;
  consentState: string;
  consentPolicy: string;
  verifiedAt?: string;
  createdAt: string;
}

export interface SchoolGuardiansDTO {
  policy: string;
  guardians: SchoolGuardianDTO[];
}

export interface SchoolInvoiceDTO {
  id: string;
  period: string;
  kind: string;
  state: string;
  amountMinor: number;
  currency: string;
  dueAt?: string;
}

export interface SchoolTuitionDTO {
  providerReady: boolean;
  invoices: SchoolInvoiceDTO[];
}

export interface GuardianChildDTO {
  learnerId: string;
  learnerName: string;
  class: string;
  term: string;
  attendance: SchoolAttendanceSummaryDTO;
  results: SchoolReportSubjectDTO[];
  consent: string;
}

export interface GuardianPortalDTO {
  policy: string;
  children: GuardianChildDTO[];
  tuitionReady: boolean;
  tuitionState: string;
  outstandingMinor: number;
  currency: string;
}

// ---------------------------------------------------------------------------
// Higher education
// ---------------------------------------------------------------------------

export interface HeProgramDTO {
  id: string;
  branchId?: string;
  code: string;
  name: string;
  degreeLevel: string;
  totalCredits: number;
  semesterCount: number;
  state: string;
}

export interface HeSemesterDTO {
  id: string;
  programId: string;
  code: string;
  name: string;
  startsAt: string;
  endsAt: string;
  maxSks: number;
  gradingScale: SchoolGradeBandDTO[];
  state: string;
  reopenedReason: string;
}

export interface HeAcademicDTO {
  scope: SchoolScopeDTO;
  programs: HeProgramDTO[];
  semesters: HeSemesterDTO[];
}

export interface HeCurriculumCourseDTO {
  id: string;
  programId: string;
  code: string;
  title: string;
  sks: number;
  semesterIndex: number;
  prerequisite: string;
  required: boolean;
}

/** `GET /higher-education/programs/{programId}/curriculum` — `{programId, curriculum}`. */
export interface HeCurriculumDTO {
  programId: string;
  curriculum: HeCurriculumCourseDTO[];
}

export interface HeOfferingDTO {
  id: string;
  semesterId: string;
  programId: string;
  curriculumCourseId?: string;
  courseId?: string;
  code: string;
  title: string;
  sks: number;
  lecturerUserId?: string;
  capacity: number;
  state: string;
}

/** `GET /higher-education/semesters/{semesterId}/offerings` — `{semesterId, offerings}`. */
export interface HeOfferingsDTO {
  semesterId: string;
  offerings: HeOfferingDTO[];
}

export interface HeResultDTO {
  offeringId: string;
  code: string;
  title: string;
  sks: number;
  scorePercent?: number;
  grade: string;
}

/** `GET /higher-education/semesters/{semesterId}/khs` — one learner's semester report. */
export interface HeKhsDTO {
  semester: HeSemesterDTO;
  learnerId: string;
  learnerName: string;
  state: string;
  totalSks: number;
  measured: number;
  results: HeResultDTO[];
}

const base = (slug: string) => `/tenants/${encodeURIComponent(slug)}/school`;
const heBase = (slug: string) => `/tenants/${encodeURIComponent(slug)}/higher-education`;

export const schoolApi = {
  academic: (slug: string) => api.get<SchoolAcademicDTO>(`${base(slug)}/academic`),
  roster: (slug: string, classId: string) =>
    api.get<SchoolRosterDTO>(`${base(slug)}/classes/${encodeURIComponent(classId)}/roster`),
  attendance: (slug: string, classId: string, date?: string) =>
    api.get<SchoolAttendanceDTO>(
      `${base(slug)}/classes/${encodeURIComponent(classId)}/attendance${date ? `?date=${encodeURIComponent(date)}` : ""}`,
    ),
  recordAttendance: (
    slug: string,
    input: {
      classId: string;
      learnerUserId: string;
      sessionDate: string;
      state: string;
      source: "manual";
    },
  ) => api.post<SchoolAttendanceRecordDTO>(`${base(slug)}/attendance`, input),
  reportCards: (slug: string, termId: string) =>
    api.get<SchoolReportCardsDTO>(`${base(slug)}/terms/${encodeURIComponent(termId)}/report-cards`),
  publishReportCard: (slug: string, termId: string, learnerId: string) =>
    api.post<SchoolReportCardDTO>(
      `${base(slug)}/terms/${encodeURIComponent(termId)}/report-cards/${encodeURIComponent(learnerId)}/publish`,
      {},
    ),
  guardians: (slug: string) => api.get<SchoolGuardiansDTO>(`${base(slug)}/guardians`),
  revokeGuardian: (slug: string, guardianId: string, reason: string) =>
    api.post<{ state: string }>(
      `${base(slug)}/guardians/${encodeURIComponent(guardianId)}/revoke`,
      { reason },
    ),
  tuition: (slug: string, learnerId?: string) =>
    api.get<SchoolTuitionDTO>(
      `${base(slug)}/tuition${learnerId ? `?learnerId=${encodeURIComponent(learnerId)}` : ""}`,
    ),
  guardianPortal: (slug: string) => api.get<GuardianPortalDTO>(`${base(slug)}/guardian-portal`),

  heAcademic: (slug: string) => api.get<HeAcademicDTO>(`${heBase(slug)}/academic`),
  heAcademicSetup: (slug: string) => api.get<HeAcademicDTO>(`${heBase(slug)}/academic/setup`),
  heCurriculum: (slug: string, programId: string) =>
    api.get<HeCurriculumDTO>(`${heBase(slug)}/programs/${encodeURIComponent(programId)}/curriculum`),
  heOfferings: (slug: string, semesterId: string) =>
    api.get<HeOfferingsDTO>(`${heBase(slug)}/semesters/${encodeURIComponent(semesterId)}/offerings`),
  heKhs: (slug: string, semesterId: string, learnerId?: string) =>
    api.get<HeKhsDTO>(
      `${heBase(slug)}/semesters/${encodeURIComponent(semesterId)}/khs${learnerId ? `?learnerId=${encodeURIComponent(learnerId)}` : ""}`,
    ),
};
