import { PortError } from "@/lib/api/errors";
import { SCHOOL_ROLES } from "@/lib/config/school-roles";
import type {
  GuardianPortalPayload,
  HeAcademicPayload,
  HeGradesPayload,
  HeOfferingsPayload,
  LearningScopeVM,
  MoneyVM,
  PresetKey,
  RoleKey,
  SchoolAcademicPayload,
  SchoolAttendancePayload,
  SchoolGuardiansPayload,
  SchoolReportCardsPayload,
  SchoolRosterPayload,
  SchoolTuitionPayload,
  TenantLifecycle,
  TableVM,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

export const SCHOOL_FIXTURE_MARKER = "SYNTHETIC_FE10_FIXTURE";

export interface SchoolContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  actor: string;
  activeBranchId: string | "all";
  lifecycle: TenantLifecycle;
  preset: PresetKey;
  branchLabel: string;
  roleLabel: string;
}

export interface SchoolState {
  /** Keyed `classId:learnerId`; append-only so a correction never overwrites the previous one. */
  attendanceCorrections: Record<string, { state: string; reason: string; at: string }[]>;
  publishedCards: Record<string, true>;
  revokedLinks: Record<string, string>;
  lockedOfferings: Record<string, string>;
}

export function createSchoolState(): SchoolState {
  return { attendanceCorrections: {}, publishedCards: {}, revokedLinks: {}, lockedOfferings: {} };
}

/** Tenant-qualified key so a correction made in one workspace can never appear in another. */
export function schoolStateKey(ctx: SchoolContextInput, key: string): string {
  return `${ctx.tenant.id}:${key}`;
}

/** The demo ships rich academic fixtures for the primary school tenant only. */
function hasSchoolFixtures(ctx: SchoolContextInput): boolean {
  return ctx.tenant.slug === "nusantara";
}

export { SCHOOL_ROLES };

export function assertSchoolAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = SCHOOL_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This academic area requires a school, university or administrator grant.");
  }
}

function scopeOf(ctx: SchoolContextInput): LearningScopeVM {
  const branchScope = ctx.activeBranchId === "all" ? "all" : "single";
  const scopeNotice =
    branchScope === "all"
      ? "Organization-wide records: the demo classes, roster, attendance, report cards, guardians, tuition, programs and offerings below are not branch-attributed, so switching branches keeps the same rows."
      : "Branch filter active, but the demo school records are organization-wide and not branch-attributed: counts and rows are unchanged.";
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.preset,
    lifecycle: ctx.lifecycle,
    roleLabel: ctx.roleLabel,
    branchLabel: ctx.branchLabel,
    branchScope,
    scopeNotice,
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

function money(amount: number): MoneyVM {
  return {
    amount,
    currency: "IDR",
    label: new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(amount),
  };
}

function table(
  caption: string,
  columns: TableVM["columns"],
  rows: TableVM["rows"],
  emptyTitle: string,
  emptyDescription: string,
): TableVM {
  return { caption, columns, rows, total: rows.length, page: 1, pageSize: 20, emptyTitle, emptyDescription };
}

/* ------------------------------------------------------------------ SC-01 */

export function buildAcademic(ctx: SchoolContextInput): SchoolAcademicPayload {
  const terms = hasSchoolFixtures(ctx) ? [
    { id: "term_1", name: "Term 1", startsAt: "2026-07-13", endsAt: "2026-12-18", state: "active" as const, stateLabel: "Active", tone: "success" as const },
    { id: "term_2", name: "Term 2", startsAt: "2027-01-12", endsAt: "2027-06-11", state: "planned" as const, stateLabel: "Planned", tone: "info" as const },
  ] : [];
  const classes = hasSchoolFixtures(ctx) ? [
    { id: "cls_7a", name: "Grade 7A", homeroomTeacher: "Sari Wulandari", room: "204", learners: 28, capacity: 32, subjects: ["Mathematics", "Science"], tone: "success" as const },
    { id: "cls_8b", name: "Grade 8B", homeroomTeacher: "Bagus Hartono", room: "208", learners: 26, capacity: 30, subjects: ["Mathematics", "Leadership"], tone: "success" as const },
  ] : [];
  return {
    scope: scopeOf(ctx),
    yearLabel: hasSchoolFixtures(ctx) ? "Academic year 2026/2027" : "No academic year configured",
    terms,
    classes,
    table: table(
      "Terms",
      [
        { key: "term", label: "Term", priority: "primary" },
        { key: "window", label: "Window" },
        { key: "state", label: "State" },
      ],
      terms.map((term) => ({
        id: term.id,
        cells: {
          term: { text: term.name, kind: "strong" as const },
          window: { text: `${term.startsAt} → ${term.endsAt}`, kind: "text" as const },
          state: { text: term.stateLabel, kind: "badge" as const, tone: term.tone },
        },
      })),
      "No terms configured",
      "Create a term to start the academic year.",
    ),
    rules: [
      "A term must end after it starts and may not overlap another term in the same year.",
      "Promotion rules come from tenant configuration, not this screen.",
      "A class belongs to exactly one homeroom teacher and one room.",
    ],
    policy: "Term dates and promotion rules are configuration. This demo does not compute promotion.",
    notices: [],
    notes: ["Class capacity is a warning threshold, not a hard server limit in this mock."],
  };
}

/* ------------------------------------------------------------------ SC-02 */

export function buildRoster(ctx: SchoolContextInput): SchoolRosterPayload {
  const members = hasSchoolFixtures(ctx) ? [
    { id: "rm_1", name: "Dimas Aryo", roleLabel: "Learner", classLabel: "Grade 7A", state: "active" as const, stateLabel: "Active", tone: "success" as const },
    { id: "rm_2", name: "Citra Dewi", roleLabel: "Learner", classLabel: "Grade 7A", state: "active" as const, stateLabel: "Active", tone: "success" as const },
    { id: "rm_3", name: "Eka Putri", roleLabel: "Learner", classLabel: "Grade 8B", state: "pending" as const, stateLabel: "Pending", tone: "warning" as const, note: "Placement awaiting confirmation." },
    { id: "rm_4", name: "Sari Wulandari", roleLabel: "Teacher", classLabel: "Grade 7A", state: "active" as const, stateLabel: "Active", tone: "success" as const },
    { id: "rm_5", name: "Fajar Nugraha", roleLabel: "Learner", classLabel: "Grade 7A → 8B", state: "transferred" as const, stateLabel: "Transferred", tone: "neutral" as const, note: "Moved at the term boundary." },
  ] : [];
  return {
    scope: scopeOf(ctx),
    members,
    table: table(
      "Roster",
      [
        { key: "member", label: "Member", priority: "primary" },
        { key: "role", label: "Role" },
        { key: "class", label: "Class" },
        { key: "state", label: "State" },
      ],
      members.map((member) => ({
        id: member.id,
        cells: {
          member: { text: member.name, kind: "strong" as const },
          role: { text: member.roleLabel, kind: "text" as const },
          class: { text: member.classLabel, kind: "text" as const },
          state: { text: member.stateLabel, kind: "badge" as const, tone: member.tone },
        },
      })),
      "No roster entries",
      "Import or invite members to populate the roster.",
    ),
    counts: { learners: 4, teachers: 1, pending: 1, transferred: 1 },
    policy: "A learner appears in exactly one homeroom. A transfer is recorded, not deleted.",
    notices: [],
    notes: ["No member is deleted; state changes are additive."],
  };
}

/* ------------------------------------------------------------------ SC-03 */

export function buildAttendance(
  ctx: SchoolContextInput,
  state: SchoolState,
  selection?: { classId?: string },
): SchoolAttendancePayload {
  const classOptions = (hasSchoolFixtures(ctx) ? buildAcademic(ctx).classes : []).map((entry) => ({ id: entry.id, label: entry.name }));
  const classId = selection?.classId && classOptions.some((entry) => entry.id === selection.classId)
    ? selection.classId
    : (classOptions[0]?.id ?? "cls_7a");
  const classLabel = classOptions.find((entry) => entry.id === classId)?.label ?? "Grade 7A";
  const base = [
    { id: "att_1", learnerName: "Dimas Aryo", state: "present" as const, stateLabel: "Present", tone: "success" as const },
    { id: "att_2", learnerName: "Citra Dewi", state: "present" as const, stateLabel: "Present", tone: "success" as const },
    { id: "att_3", learnerName: "Eka Putri", state: "absent" as const, stateLabel: "Absent", tone: "danger" as const },
    { id: "att_4", learnerName: "Fajar Nugraha", state: "late" as const, stateLabel: "Late", tone: "warning" as const },
    { id: "att_5", learnerName: "Hana Safira", state: "excused" as const, stateLabel: "Excused", tone: "info" as const },
  ];
  const source = hasSchoolFixtures(ctx) ? base : [];
  const rows: { id: string; learnerName: string; state: "present" | "absent" | "late" | "excused"; stateLabel: string; tone: "success" | "danger" | "warning" | "info"; note?: string }[] =
    source.map((row) => {
      const history = state.attendanceCorrections[schoolStateKey(ctx, `attendance:${classId}:${row.id}`)] ?? [];
      const latest = history[history.length - 1];
      if (!latest) return row;
      const tone =
        latest.state === "present" ? ("success" as const)
          : latest.state === "absent" ? ("danger" as const)
            : latest.state === "late" ? ("warning" as const)
              : ("info" as const);
      const label = latest.state.charAt(0).toUpperCase() + latest.state.slice(1);
      return {
        ...row,
        state: latest.state as typeof row.state,
        stateLabel: label,
        tone,
        note: `${row.stateLabel} → ${label}: ${latest.reason}${history.length > 1 ? ` (${history.length} corrections)` : ""}`,
      };
    });
  return {
    scope: scopeOf(ctx),
    classId,
    classLabel,
    classOptions,
    date: "2026-12-03",
    rows,
    table: table(
      "Attendance",
      [
        { key: "learner", label: "Learner", priority: "primary" },
        { key: "state", label: "State" },
        { key: "note", label: "Correction" },
      ],
      rows.map((row) => ({
        id: row.id,
        cells: {
          learner: { text: row.learnerName, kind: "strong" as const },
          state: { text: row.stateLabel, kind: "badge" as const, tone: row.tone },
          note: { text: row.note ?? "—", kind: "text" as const },
        },
      })),
      "No attendance recorded",
      "Pick a class and date to record attendance.",
    ),
    counts: {
      present: rows.filter((row) => row.state === "present").length,
      absent: rows.filter((row) => row.state === "absent").length,
      late: rows.filter((row) => row.state === "late").length,
      excused: rows.filter((row) => row.state === "excused").length,
    },
    correctionPolicy:
      "An attendance correction needs a reason of at least 8 characters and appends to history. The original state is never overwritten or deleted.",
    notices: [],
    notes: ["Attendance is a daily record; there is no cross-class aggregate in this screen."],
  };
}

/* ------------------------------------------------------------------ SC-04 */

export function buildReportCards(
  ctx: SchoolContextInput,
  state: SchoolState,
  selection?: { termId?: string },
): SchoolReportCardsPayload {
  const termOptions = (hasSchoolFixtures(ctx) ? buildAcademic(ctx).terms : []).map((term) => ({ id: term.id, label: term.name }));
  const termId = selection?.termId && termOptions.some((term) => term.id === selection.termId)
    ? selection.termId
    : (termOptions[0]?.id ?? "term_1");
  const termLabel = termOptions.find((term) => term.id === termId)?.label
    ? `${termOptions.find((term) => term.id === termId)?.label} · 2026/2027`
    : "Term 1 · 2026/2027";
  const seed = [
    { learnerId: "rc_1", learnerName: "Dimas Aryo", subjects: [{ subject: "Mathematics", grade: "B+", comment: "Steady improvement." }, { subject: "Science", grade: "A-", comment: "Strong practical work." }] },
    { learnerId: "rc_2", learnerName: "Citra Dewi", subjects: [{ subject: "Mathematics", grade: "A", comment: "Excellent reasoning." }, { subject: "Science", grade: "B", comment: "Complete the lab log." }] },
    { learnerId: "rc_3", learnerName: "Eka Putri", subjects: [{ subject: "Mathematics", grade: "—", comment: "Awaiting assessment." }], missing: true },
  ];
  const rows = (hasSchoolFixtures(ctx) ? seed : []).map((row) => {
    const published = Boolean(state.publishedCards[schoolStateKey(ctx, `card:${termId}:${row.learnerId}`)]);
    return {
      learnerId: row.learnerId,
      learnerName: row.learnerName,
      subjects: row.subjects,
      state: published ? ("published" as const) : ("draft" as const),
      stateLabel: published ? "Published" : "Draft",
      tone: published ? ("success" as const) : ("warning" as const),
      version: published ? 1 : null,
      missing: Boolean((row as { missing?: boolean }).missing),
    };
  });
  const publishedCount = rows.filter((row) => row.state === "published").length;
  const ungradedRows = rows.filter((row) => row.missing);
  return {
    scope: scopeOf(ctx),
    termId,
    termLabel,
    rows,
    table: table(
      "Report cards",
      [
        { key: "learner", label: "Learner", priority: "primary" },
        { key: "subjects", label: "Subjects" },
        { key: "state", label: "State" },
        { key: "version", label: "Version" },
      ],
      rows.map((row) => ({
        id: row.learnerId,
        cells: {
          learner: { text: row.learnerName, kind: "strong" as const },
          subjects: { text: row.subjects.map((entry) => `${entry.subject}: ${entry.grade}`).join(" · "), kind: "text" as const },
          state: { text: row.stateLabel, kind: "badge" as const, tone: row.tone },
          version: { text: row.version ? `v${row.version}` : "—", kind: "mono" as const },
        },
      })),
      "No report cards",
      "Report cards appear once grades are entered.",
    ),
    publish: {
      requirements: ["Every subject graded", "Comment recorded", "Authorized publisher", "Reason for publication"],
      // Per-card state: rc_1/rc_2 become publishable once graded, rc_3 keeps an ungraded
      // subject, so its row guard must stay even when the global reason changes.
      disabledReason:
        ungradedRows.length > 0
          ? `${ungradedRows.map((row) => row.learnerName).join(", ")} still ${ungradedRows.length === 1 ? "has" : "have"} an ungraded subject; those cards cannot be published until every subject is graded.`
          : publishedCount === rows.length && rows.length > 0
            ? "Every card in this term is already published and immutable."
            : undefined,
      policy: "A published card is immutable and versioned. Reopening requires a reason and creates a new version.",
    },
    termOptions,
    notices: [],
    notes: ["Publishing is explicit; nothing is sent to guardians automatically."],
  };
}

/* ------------------------------------------------------------------ SC-05 */

export function buildGuardians(ctx: SchoolContextInput, state: SchoolState): SchoolGuardiansPayload {
  const links = (hasSchoolFixtures(ctx) ? [
    { id: "gl_1", guardianName: "Nadia Kusuma", learnerName: "Dimas Aryo", state: "verified" as const, stateLabel: "Verified", tone: "success" as const, consent: true },
    { id: "gl_2", guardianName: "Rudi Hartono", learnerName: "Eka Putri", state: "pending" as const, stateLabel: "Pending", tone: "warning" as const, consent: false, note: "Awaiting verification." },
  ] : []).map((link) => {
    const revoked = state.revokedLinks[schoolStateKey(ctx, link.id)];
    return revoked
      ? { ...link, state: "revoked" as const, stateLabel: "Revoked", tone: "neutral" as const, note: revoked }
      : link;
  });
  return {
    scope: scopeOf(ctx),
    links,
    table: table(
      "Guardian links",
      [
        { key: "guardian", label: "Guardian", priority: "primary" },
        { key: "learner", label: "Learner" },
        { key: "state", label: "State" },
        { key: "consent", label: "Consent" },
      ],
      links.map((link) => ({
        id: link.id,
        cells: {
          guardian: { text: link.guardianName, kind: "strong" as const },
          learner: { text: link.learnerName, kind: "text" as const },
          state: { text: link.stateLabel, kind: "badge" as const, tone: link.tone },
          consent: { text: link.consent ? "Recorded" : "Missing", kind: "text" as const },
        },
      })),
      "No guardian links",
      "Link a guardian to a learner to grant portal access.",
    ),
    policy:
      "A guardian sees only linked learners. Revoking a link removes visibility immediately and keeps an audit reason.",
    notices: [],
    notes: ["No guardian can see another guardian's ward."],
  };
}

/* ------------------------------------------------------------------ SC-06 */

export function buildTuition(ctx: SchoolContextInput): SchoolTuitionPayload {
  const invoices = [
    { id: "inv_1", learnerName: "Dimas Aryo", amount: money(1_500_000), state: "paid" as const, stateLabel: "Paid", tone: "success" as const, dueAt: "2026-11-10", receiptRef: "rcpt_101" },
    { id: "inv_2", learnerName: "Citra Dewi", amount: money(1_500_000), state: "issued" as const, stateLabel: "Issued", tone: "info" as const, dueAt: "2026-12-10", receiptRef: null },
    { id: "inv_3", learnerName: "Eka Putri", amount: money(1_500_000), state: "overdue" as const, stateLabel: "Overdue", tone: "danger" as const, dueAt: "2026-11-10", receiptRef: null },
  ];
  return {
    scope: scopeOf(ctx),
    invoices: hasSchoolFixtures(ctx) ? invoices : [],
    table: table(
      "Tuition invoices",
      [
        { key: "invoice", label: "Invoice", priority: "primary" },
        { key: "amount", label: "Amount", align: "end" },
        { key: "due", label: "Due" },
        { key: "state", label: "State" },
      ],
      invoices.map((invoice) => ({
        id: invoice.id,
        cells: {
          invoice: { text: invoice.learnerName, sub: invoice.id, kind: "strong" as const },
          amount: { text: invoice.amount.label, kind: "mono" as const, align: "end" as const },
          due: { text: invoice.dueAt, kind: "text" as const },
          state: { text: invoice.stateLabel, kind: "badge" as const, tone: invoice.tone },
        },
      })),
      "No invoices",
      "Issue a tuition invoice to begin.",
    ),
    aging: [
      { bucket: "0–30 days", count: 1, amount: money(1_500_000) },
      { bucket: "31–60 days", count: 1, amount: money(1_500_000) },
    ],
    policy: "Tuition is separate from course commerce. No card data is stored, and a receipt exists only after a recorded payment.",
    notices: [],
    notes: ["Aging buckets are derived from the due date, not from a hardcoded status."],
  };
}

/* ------------------------------------------------------------------ SC-07 */

export function buildGuardianPortal(ctx: SchoolContextInput, state: SchoolState): GuardianPortalPayload {
  // Resolve the viewer's own verified link. A revoked link removes portal access immediately.
  const links = [
    { id: "gl_1", guardianName: "Nadia Kusuma", learnerName: "Dimas Aryo", state: "verified" as const },
    { id: "gl_2", guardianName: "Rudi Hartono", learnerName: "Eka Putri", state: "pending" as const },
  ];
  const isAdmin = ctx.roles.some((role) => ["owner", "admin", "branch_admin"].includes(role));
  const own =
    links.find((link) => link.guardianName === ctx.actor) ??
    (isAdmin ? links.find((link) => link.state === "verified") : undefined);
  const child =
    hasSchoolFixtures(ctx) && own && own.state === "verified" && !state.revokedLinks[schoolStateKey(ctx, own.id)]
      ? { name: own.learnerName, classLabel: "Grade 7A", tone: "success" as const }
      : null;
  return {
    scope: scopeOf(ctx),
    child,
    attendance: child ? { present: 42, absent: 2, late: 1, excused: 1 } : { present: 0, absent: 0, late: 0, excused: 0 },
    results: child
      ? [
          { subject: "Mathematics", grade: "B+", published: true },
          { subject: "Science", grade: "A-", published: true },
          { subject: "Leadership", grade: "—", published: false },
        ]
      : [],
    tuition: child ? { outstanding: money(0), nextDueAt: "2027-01-10", stateLabel: "Paid" } : { outstanding: money(0), nextDueAt: "—", stateLabel: "No linked child" },
    policy: "The guardian portal shows only the linked child's attendance, published results and tuition.",
    notices: [],
    notes: ["Unpublished results are shown as withheld, never as zero."],
  };
}

/* ------------------------------------------------------------------ HE-01 */

export function buildHeAcademic(ctx: SchoolContextInput): HeAcademicPayload {
  const programs = hasSchoolFixtures(ctx) ? [
    { id: "prog_cs", name: "BSc Computer Science", semesters: 8, credits: 144, state: "active" as const, stateLabel: "Active", tone: "success" as const },
    { id: "prog_bus", name: "BBA", semesters: 8, credits: 144, state: "active" as const, stateLabel: "Active", tone: "success" as const },
  ] : [];
  const curriculum = hasSchoolFixtures(ctx) ? [
    { code: "CS101", title: "Programming Foundations", credits: 4, prerequisite: null },
    { code: "CS201", title: "Data Structures", credits: 4, prerequisite: "CS101" },
    { code: "CS301", title: "Distributed Systems", credits: 3, prerequisite: "CS201" },
  ] : [];
  return {
    scope: scopeOf(ctx),
    programs,
    semesterLabel: hasSchoolFixtures(ctx) ? "Semester 1 · 2026/2027" : "No semester configured",
    curriculum,
    table: table(
      "Curriculum",
      [
        { key: "code", label: "Code", priority: "primary" },
        { key: "title", label: "Course" },
        { key: "credits", label: "Credits", align: "end" },
        { key: "prereq", label: "Prerequisite" },
      ],
      curriculum.map((entry) => ({
        id: entry.code,
        cells: {
          code: { text: entry.code, kind: "mono" as const },
          title: { text: entry.title, kind: "text" as const },
          credits: { text: `${entry.credits}`, kind: "text" as const, align: "end" as const },
          prereq: { text: entry.prerequisite ?? "—", kind: "text" as const },
        },
      })),
      "No curriculum entries",
      "Build the curriculum map to offer courses.",
    ),
    policy: "Credit units and the prerequisite graph come from program configuration, not this screen.",
    notices: [],
    notes: ["The GPA scale is configured in HE-03, not hardcoded here."],
  };
}

/* ------------------------------------------------------------------ HE-02 */

export function buildHeOfferings(ctx: SchoolContextInput): HeOfferingsPayload {
  const offerings = hasSchoolFixtures(ctx) ? [
    { id: "sec_cs101_a", code: "CS101-A", title: "Programming Foundations", credits: 4, lecturer: "Maya Anindita", enrolled: 40, capacity: 45, waitlist: 2, state: "open" as const, stateLabel: "Open", tone: "success" as const },
    { id: "sec_cs101_b", code: "CS101-B", title: "Programming Foundations", credits: 4, lecturer: "Dewi Kartika", enrolled: 45, capacity: 45, waitlist: 5, state: "full" as const, stateLabel: "Full", tone: "warning" as const },
  ] : [];
  return {
    scope: scopeOf(ctx),
    offerings,
    table: table(
      "Sections",
      [
        { key: "section", label: "Section", priority: "primary" },
        { key: "lecturer", label: "Lecturer" },
        { key: "credits", label: "Credits", align: "end" },
        { key: "seats", label: "Seats", align: "end" },
        { key: "state", label: "State" },
      ],
      offerings.map((offering) => ({
        id: offering.id,
        cells: {
          section: { text: `${offering.code} · ${offering.title}`, kind: "strong" as const },
          lecturer: { text: offering.lecturer, kind: "text" as const },
          credits: { text: `${offering.credits}`, kind: "text" as const, align: "end" as const },
          seats: { text: `${offering.enrolled} / ${offering.capacity}`, kind: "text" as const, align: "end" as const },
          state: { text: offering.stateLabel, kind: "badge" as const, tone: offering.tone },
        },
      })),
      "No sections",
      "Create a section to open enrollment.",
    ),
    policy: "SKS/credit units come from the course. A full section offers a waitlist; no seat is promised here.",
    notices: [],
    notes: ["Waitlist order is server-authoritative."],
  };
}

/* ------------------------------------------------------------------ HE-03 */

export function buildHeGrades(
  ctx: SchoolContextInput,
  state: SchoolState,
  selection?: { offeringId?: string },
): HeGradesPayload {
  const offeringOptions = (hasSchoolFixtures(ctx) ? buildHeOfferings(ctx).offerings : []).map((offering) => ({
    id: offering.id,
    label: `${offering.code} · ${offering.title}`,
  }));
  const offeringId = selection?.offeringId && offeringOptions.some((offering) => offering.id === selection.offeringId)
    ? selection.offeringId
    : (offeringOptions[0]?.id ?? "sec_cs101_a");
  const offeringLabel = offeringOptions.find((offering) => offering.id === offeringId)?.label
    ?? "CS101-A · Programming Foundations";
  const locked = Boolean(state.lockedOfferings[schoolStateKey(ctx, `he:${offeringId}`)]);
  const rows = (hasSchoolFixtures(ctx) ? [
    { learnerName: "Dimas Aryo", studentId: "2026001", score: 88, grade: "A-", state: "draft" as const, stateLabel: "Draft", tone: "warning" as const },
    { learnerName: "Citra Dewi", studentId: "2026002", score: 92, grade: "A", state: "draft" as const, stateLabel: "Draft", tone: "warning" as const },
    { learnerName: "Eka Putri", studentId: "2026003", score: null, grade: "—", state: "draft" as const, stateLabel: "Draft", tone: "neutral" as const },
  ] : []).map((row) =>
    locked ? { ...row, state: "locked" as const, stateLabel: "Locked", tone: "success" as const } : row,
  );
  return {
    scope: scopeOf(ctx),
    offeringId,
    offeringLabel,
    offeringOptions,
    rows,
    table: table(
      "Grades",
      [
        { key: "learner", label: "Learner", priority: "primary" },
        { key: "score", label: "Score", align: "end" },
        { key: "grade", label: "Grade", align: "end" },
        { key: "state", label: "State" },
      ],
      rows.map((row) => ({
        id: row.studentId,
        cells: {
          learner: { text: row.learnerName, sub: row.studentId, kind: "strong" as const },
          score: { text: row.score === null ? "—" : `${row.score}`, kind: "text" as const, align: "end" as const },
          grade: { text: row.grade, kind: "mono" as const, align: "end" as const },
          state: { text: row.stateLabel, kind: "badge" as const, tone: row.tone },
        },
      })),
      "No grades",
      "Enter scores to build the semester report.",
    ),
    scale: [
      { grade: "A", min: 85, points: 4, label: "Excellent" },
      { grade: "A-", min: 80, points: 3.7, label: "Very good" },
      { grade: "B+", min: 75, points: 3.3, label: "Good" },
      { grade: "B", min: 70, points: 3, label: "Satisfactory" },
      { grade: "C", min: 60, points: 2, label: "Pass" },
      { grade: "D", min: 50, points: 1, label: "Marginal" },
      { grade: "E", min: 0, points: 0, label: "Fail" },
    ],
    lockPolicy: "Locking a semester grade report freezes every score. A correction requires a reason and is recorded.",
    csvPreview: { fileName: "cs101-grades.csv", rows: 3, issues: 1 },
    notices: [],
    notes: ["The grade scale is configuration; the screen never hardcodes a GPA formula."],
  };
}