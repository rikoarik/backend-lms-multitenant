/**
 * School + Higher Education live adapter (SC-01..07, HE-01..03).
 *
 * Owner: Team Sectors. The composition root merges `loaders`/`actions` from
 * this module; no shared file needs editing.
 *
 * Source of truth: `shared/contracts/openapi/v1.yaml` under
 * `/tenants/{tenantSlug}/school/*` and `/higher-education/*`, and the Go
 * handlers in `internal/school/transport/http` and
 * `internal/highered/transport/http`.
 *
 * Every loader maps only fields the handler actually sends. Where the view
 * model needs something the API does not return (a learner name on a tuition
 * invoice, a per-subject comment, section enrolment counts) the adapter uses
 * `—` and records the gap in `notes` instead of guessing.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { getSession, mutationFailure, pickMembership, withSession } from "../session";
import { mapLearningScope, type ScopeDTO } from "../scope";
import { humanize, notice, notices, tableOf, toneFor } from "../shared";
import { ApiError, toPortError } from "../client";
import { tenantApi } from "./tenant.client";
import {
  schoolApi,
  type GuardianChildDTO,
  type HeSemesterDTO,
  type SchoolAcademicDTO,
  type SchoolAttendanceDTO,
  type SchoolClassDTO,
  type SchoolGuardianDTO,
  type SchoolInvoiceDTO,
  type SchoolReportCardDTO,
  type SchoolRosterMemberDTO,
  type SchoolTermDTO,
} from "./sectors.client";
import type {
  HeOfferingVM,
  HePeriodState,
  MembershipVM,
  MoneyVM,
  SchoolClassVM,
  SchoolTermVM,
  StatusTone,
} from "../../types";

const TERM_STATE: Record<string, SchoolTermVM["state"]> = {
  planned: "planned",
  active: "active",
  closed: "closed",
};

function asTermState(value: string): SchoolTermVM["state"] {
  return TERM_STATE[value] ?? "planned";
}

function mapTerm(term: SchoolAcademicDTO["terms"][number]): SchoolTermVM {
  return {
    id: term.id,
    name: term.name,
    startsAt: term.startsAt,
    endsAt: term.endsAt,
    state: asTermState(term.state),
    stateLabel: humanize(term.state),
    tone: toneFor(term.state),
  };
}

function mapClass(row: SchoolAcademicDTO["classes"][number]): SchoolClassVM {
  const subjects = row.subjects.map((subject) => subject.name).filter(Boolean);
  return {
    id: row.id,
    name: row.name,
    // The handler sends an empty string when no homeroom teacher is assigned.
    homeroomTeacher: row.homeroomTeacher || "—",
    room: row.room || "—",
    learners: row.learnerCount,
    capacity: row.capacity,
    subjects,
    tone: row.capacity > 0 && row.learnerCount >= row.capacity ? "warning" : "success",
  };
}

/**
 * Roster, attendance, report-card, guardian, tuition and higher-education
 * responses carry no `scope` block. Resolve it from the verified membership the
 * session already loaded, never from the route slug alone.
 */
function membershipScope(membership: MembershipVM): ScopeDTO {
  return {
    tenantName: membership.tenantName,
    slug: membership.slug,
    preset: membership.preset,
    lifecycle: membership.lifecycle,
    role: membership.roles[0] ?? "member",
  };
}

function scopeOf(
  session: Parameters<typeof mapLearningScope>[1],
  membership: MembershipVM,
) {
  return mapLearningScope(membershipScope(membership), session, membership);
}

function requireClass(classes: SchoolClassDTO[], requestedId?: string): string {
  if (requestedId) return requestedId;
  const first = classes[0];
  if (!first) {
    throw new PortError("not_found", "No class is configured for this workspace yet.", {
      retryable: false,
    });
  }
  return first.id;
}

function requireTerm(terms: SchoolTermDTO[], requestedId?: string): SchoolTermDTO {
  const chosen = requestedId
    ? terms.find((term) => term.id === requestedId)
    : (terms.find((term) => term.state === "active") ?? terms[0]);
  if (!chosen) {
    throw new PortError("not_found", "No academic term is configured for this workspace yet.", {
      retryable: false,
    });
  }
  return chosen;
}

function requireSemester(semesters: HeSemesterDTO[], requestedId?: string): HeSemesterDTO {
  const chosen = requestedId
    ? semesters.find((semester) => semester.id === requestedId)
    : (semesters.find((semester) => semester.state === "open") ?? semesters[0]);
  if (!chosen) {
    throw new PortError("not_found", "No semester is configured for this workspace yet.", {
      retryable: false,
    });
  }
  return chosen;
}

/** Integer minor units. A non-IDR currency is not silently relabelled. */
function moneyOf(amountMinor: number, currency: string): MoneyVM {
  if (currency !== "IDR") return { amount: amountMinor, currency: "IDR", label: "—" };
  return {
    amount: amountMinor,
    currency: "IDR",
    label: `Rp ${new Intl.NumberFormat("id-ID").format(amountMinor)}`,
  };
}

/**
 * SC-01 — School academic. The Go handler returns `{scope, years, terms,
 * classes}`; the view model needs a year label, a terms table, rules/policy
 * copy and notes. Only `terms` and `classes` are business data; the copy below
 * is UI text, not a fabricated record.
 */
function mapAcademic(
  dto: SchoolAcademicDTO,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["SC-01"] {
  const terms = dto.terms.map(mapTerm);
  const classes = dto.classes.map(mapClass);
  const activeYear = dto.years.find((year) => year.state === "active") ?? dto.years[0];
  return {
    scope: mapLearningScope(dto.scope, session, membership),
    yearLabel: activeYear ? activeYear.name : "No academic year configured",
    terms,
    classes,
    table: tableOf(
      "Terms",
      [
        { key: "term", label: "Term", priority: "primary" },
        { key: "window", label: "Window" },
        { key: "state", label: "State" },
      ],
      terms.map((term) => ({
        id: term.id,
        cells: {
          term: { text: term.name, kind: "strong" },
          window: { text: `${term.startsAt} → ${term.endsAt}` },
          state: { text: term.stateLabel, kind: "badge", tone: term.tone },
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
    policy:
      "Term dates and promotion rules are configuration. This screen does not compute promotion.",
    notices: [],
    notes: [
      "Class capacity is a warning threshold; enrollment still checks the plan learner quota.",
    ],
  };
}

const ROSTER_STATE: Record<string, "active" | "pending" | "transferred"> = {
  active: "active",
  transferred: "transferred",
};

const ATTENDANCE_STATES = ["present", "absent", "late", "excused"] as const;
type AttendanceState = (typeof ATTENDANCE_STATES)[number];

const ATTENDANCE_TONE: Record<AttendanceState, StatusTone> = {
  present: "success",
  absent: "danger",
  late: "warning",
  excused: "info",
};

const GUARDIAN_TONE: Record<string, StatusTone> = {
  verified: "success",
  pending: "warning",
  revoked: "danger",
};

const INVOICE_TONE: Record<string, StatusTone> = {
  draft: "neutral",
  issued: "info",
  paid: "success",
  overdue: "warning",
  void: "neutral",
};

const OFFERING_TONE: Record<HePeriodState, StatusTone> = {
  draft: "neutral",
  open: "success",
  closed: "neutral",
};

function hePeriodState(state: string): HePeriodState {
  if (state === "draft" || state === "open" || state === "closed") return state;
  throw new PortError("error", "The academic status could not be read.");
}

function isAttendanceState(value: string): value is AttendanceState {
  return (ATTENDANCE_STATES as readonly string[]).includes(value);
}

const REPORT_STATE: Record<string, "draft" | "published"> = {
  draft: "draft",
  published: "published",
};

const GUARDIAN_STATE: Record<string, "verified" | "pending" | "revoked"> = {
  verified: "verified",
  pending: "pending",
  revoked: "revoked",
};

const INVOICE_STATE: Record<string, "draft" | "issued" | "paid" | "overdue" | "void"> = {
  draft: "draft",
  issued: "issued",
  paid: "paid",
  overdue: "overdue",
  void: "void",
};

function mapRosterMember(
  member: SchoolRosterMemberDTO,
  classLabel: string,
): ScreenPayloads["SC-02"]["members"][number] {
  return {
    id: member.userId,
    name: member.displayName,
    roleLabel: humanize(member.role),
    classLabel,
    state: ROSTER_STATE[member.state] ?? "pending",
    // The label always carries the server's raw state, even when the coarse
    // badge bucket is one of the three the view model allows.
    stateLabel: humanize(member.state),
    tone: toneFor(member.state),
    note: member.email || undefined,
  };
}

function mapGuardian(guardian: SchoolGuardianDTO): ScreenPayloads["SC-05"]["links"][number] {
  return {
    id: guardian.id,
    guardianName: guardian.guardianName,
    learnerName: guardian.learnerName,
    state: GUARDIAN_STATE[guardian.state] ?? "pending",
    stateLabel: humanize(guardian.state),
    tone: GUARDIAN_TONE[guardian.state] ?? "neutral",
    consent: guardian.consentState === "granted",
    note: guardian.relationship || undefined,
  };
}

function mapInvoice(invoice: SchoolInvoiceDTO): ScreenPayloads["SC-06"]["invoices"][number] {
  const state = INVOICE_STATE[invoice.state] ?? "issued";
  return {
    id: invoice.id,
    // The tuition DTO carries no learner name; do not invent one.
    learnerName: "—",
    amount: moneyOf(invoice.amountMinor, invoice.currency),
    state,
    stateLabel: humanize(invoice.state),
    tone: INVOICE_TONE[invoice.state] ?? "neutral",
    dueAt: invoice.dueAt ?? "—",
    receiptRef: null,
  };
}

function mapReportCard(card: SchoolReportCardDTO): ScreenPayloads["SC-04"]["rows"][number] {
  const subjects = card.subjects.map((subject) => ({
    subject: subject.subject,
    grade: subject.grade || "—",
    // The report-card DTO has no per-subject comment field yet.
    comment: "—",
  }));
  const state = REPORT_STATE[card.state] ?? "draft";
  return {
    learnerId: card.learnerId,
    learnerName: card.learnerName,
    subjects,
    missing: card.subjects.some((subject) => subject.scorePercent === undefined),
    state,
    stateLabel: humanize(card.state),
    tone: toneFor(card.state),
    version: card.revision > 0 ? card.revision : null,
  };
}

function attendanceRows(dto: SchoolAttendanceDTO) {
  return dto.records.filter((record) => isAttendanceState(record.state));
}

function mapChildResult(
  result: GuardianChildDTO["results"][number],
): ScreenPayloads["SC-07"]["results"][number] {
  return {
    subject: result.subject,
    grade: result.grade || "—",
    // Only released results are returned by the server, so a score means the
    // grade is publishable. A missing score is withheld, never invented.
    published: result.scorePercent !== undefined,
  };
}

export const loaders: ScreenLoaderMap = {
  "SC-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the academic workspace.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await schoolApi.academic(membership.slug);
      return mapAcademic(dto, session, membership);
    }, "The academic workspace could not be loaded."),

  "SC-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the class roster.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const academic = await schoolApi.academic(membership.slug);
      const classId = requireClass(academic.classes, query?.id);
      const dto = await schoolApi.roster(membership.slug, classId);
      const members = dto.members.map((member) => mapRosterMember(member, dto.class.name));
      const learners = dto.members.filter((member) => member.role === "learner").length;
      const pending = members.filter((member) => member.state === "pending").length;
      const transferred = members.filter((member) => member.state === "transferred").length;
      return {
        scope: scopeOf(session, membership),
        members,
        table: tableOf(
          "Roster",
          [
            { key: "member", label: "Member", priority: "primary" },
            { key: "role", label: "Role" },
            { key: "state", label: "State" },
          ],
          members.map((member) => ({
            id: member.id,
            cells: {
              member: { text: member.name, sub: member.note, kind: "strong" },
              role: { text: member.roleLabel },
              state: { text: member.stateLabel, kind: "badge", tone: member.tone },
            },
          })),
          "No members",
          "Place learners in this class to build the roster.",
        ),
        counts: {
          learners,
          teachers: dto.members.length - learners,
          pending,
          transferred,
        },
        policy:
          "Roster changes are validated by the server. A transferred learner keeps their prior placement as history.",
        notices: notices(
          dto.class.capacity > 0 && dto.class.learnerCount >= dto.class.capacity
            ? notice(
                "roster-capacity",
                "warning",
                "Class at capacity",
                `${dto.class.learnerCount} of ${dto.class.capacity} seats are taken. Adding another learner may be refused by the plan quota.`,
              )
            : undefined,
        ),
        notes: [
          `Showing ${dto.class.name}. Open a class from the academic year to read another roster.`,
          "The roster email is the identity address the server has on file.",
        ],
      } satisfies ScreenPayloads["SC-02"];
    }, "The class roster could not be loaded."),

  "SC-03": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load attendance.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const academic = await schoolApi.academic(membership.slug);
      const classId = requireClass(academic.classes, query?.id);
      const dto = await schoolApi.attendance(membership.slug, classId, query?.filter);
      const known = attendanceRows(dto);
      const rows = known.map((record) => {
        const state = record.state as AttendanceState;
        return {
          id: record.learnerUserId,
          learnerName: record.learnerName,
          state,
          stateLabel: humanize(state),
          tone: ATTENDANCE_TONE[state],
          note: record.correctionReason || undefined,
        };
      });
      const recordedIds = new Set(dto.records.map((record) => record.learnerUserId));
      const learners = dto.roster.filter((member) => member.role === "learner" && member.state === "active" && !recordedIds.has(member.userId))
        .map((member) => ({ id: member.userId, name: member.displayName || member.email || member.userId }));
      const branchId = dto.class.branchId;
      const branch = membership.branches.find((item) => item.id === branchId);
      const dropped = dto.records.length - known.length;
      return {
        scope: {
          ...scopeOf(session, membership),
          branchLabel: branch?.name ?? (branchId ? "Class branch" : "No branch assigned"),
          branchScope: branchId ? "single" : "all",
          scopeNotice: undefined,
        },
        classId: dto.class.id,
        classLabel: dto.class.name,
        classOptions: academic.classes.map((entry) => ({ id: entry.id, label: entry.name })),
        date: dto.date,
        manualEntry: { learners, canRecord: dto.canRecord },
        rows,
        table: tableOf(
          "Attendance",
          [
            { key: "learner", label: "Learner", priority: "primary" },
            { key: "state", label: "State" },
            { key: "note", label: "Correction" },
          ],
          rows.map((row) => ({
            id: row.id,
            cells: {
              learner: { text: row.learnerName, kind: "strong" },
              state: { text: row.stateLabel, kind: "badge", tone: row.tone },
              note: { text: row.note ?? "—" },
            },
          })),
          "No attendance recorded",
          "Record attendance for this day to build the log.",
        ),
        counts: {
          present: dto.summary.present,
          absent: dto.summary.absent,
          late: dto.summary.late,
          excused: dto.summary.excused,
        },
        correctionPolicy: "Record one entry per learner and date. Changes to existing entries are not available.",
        notices: notices(
          dropped > 0
            ? notice(
                "attendance-unknown-state",
                "warning",
                "Unrecognised state",
                `${dropped} record(s) carry a state this screen does not render; they are not shown as a guess.`,
              )
            : undefined,
        ),
        notes: [],
      } satisfies ScreenPayloads["SC-03"];
    }, "Attendance could not be loaded."),

  "SC-04": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load report cards.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const academic = await schoolApi.academic(membership.slug);
      const term = requireTerm(academic.terms, query?.id);
      const dto = await schoolApi.reportCards(membership.slug, term.id);
      const rows = dto.cards.map(mapReportCard);
      return {
        scope: scopeOf(session, membership),
        termId: dto.term.id,
        termLabel: dto.term.name,
        termOptions: academic.terms.map((entry) => ({
          id: entry.id,
          label: `${entry.name} · ${humanize(entry.state)}`,
        })),
        rows,
        table: tableOf(
          "Report cards",
          [
            { key: "learner", label: "Learner", priority: "primary" },
            { key: "subjects", label: "Subjects" },
            { key: "state", label: "State" },
            { key: "version", label: "Revision", align: "end" },
          ],
          rows.map((row) => ({
            id: row.learnerId,
            cells: {
              learner: { text: row.learnerName, sub: row.missing ? "Ungraded subject" : undefined, kind: "strong" },
              subjects: {
                text: row.subjects.map((subject) => `${subject.subject} ${subject.grade}`).join(" · ") || "—",
              },
              state: { text: row.stateLabel, kind: "badge", tone: row.tone },
              version: { text: row.version === null ? "—" : `v${row.version}`, kind: "mono", align: "end" },
            },
          })),
          "No report cards",
          "Place learners in a class to compute cards for this term.",
        ),
        publish: {
          requirements: [
            "Every subject needs a released score; an unmeasured subject blocks publication.",
            "The card is recomputed from released results and attendance, then frozen with a new revision.",
            "A closed term must be reopened before a card can be published.",
          ],
          disabledReason:
            dto.term.state === "closed"
              ? `The term ${dto.term.name} is closed; the API refuses to publish until it is reopened.`
              : undefined,
          policy:
            "Publishing freezes a server-computed snapshot. The revision number comes from the server, not this screen.",
        },
        notices: notices(
          rows.length === 0
            ? notice(
                "report-cards-empty",
                "info",
                "No cards for this term",
                "No learner is placed in this term, so the server computed no report card.",
              )
            : undefined,
        ),
        notes: [
          "Per-subject comments are not part of the report-card response; the comment field shows —.",
          "The average and attendance summary are computed by the server and are not part of this table.",
        ],
      } satisfies ScreenPayloads["SC-04"];
    }, "Report cards could not be loaded."),

  "SC-05": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load guardian links.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await schoolApi.guardians(membership.slug);
      const links = dto.guardians.map(mapGuardian);
      return {
        scope: scopeOf(session, membership),
        links,
        table: tableOf(
          "Guardian links",
          [
            { key: "guardian", label: "Guardian", priority: "primary" },
            { key: "learner", label: "Learner" },
            { key: "consent", label: "Consent" },
            { key: "state", label: "State" },
          ],
          links.map((link) => ({
            id: link.id,
            cells: {
              guardian: { text: link.guardianName, sub: link.note, kind: "strong" },
              learner: { text: link.learnerName },
              consent: {
                text: link.consent ? "Granted" : "Not granted",
                kind: "badge",
                tone: link.consent ? "success" : "warning",
              },
              state: { text: link.stateLabel, kind: "badge", tone: link.tone },
            },
          })),
          "No guardian links",
          "Add a guardian to a learner to create the first link.",
        ),
        policy:
          "A link is usable only after the guardian is verified and consent is granted (or not required). The server enforces both.",
        notices: notices(
          links.some((link) => link.state === "pending")
            ? notice(
                "guardian-pending",
                "info",
                "Verification pending",
                "A pending link grants no access to the guardian portal until the server records verification.",
              )
            : undefined,
        ),
        notes: [
          `Server consent policy: ${dto.policy}.`,
          "Revocation is permanent for this link; a new link must be created to restore access.",
        ],
      } satisfies ScreenPayloads["SC-05"];
    }, "Guardian links could not be loaded."),

  "SC-06": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load tuition.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await schoolApi.tuition(membership.slug, query?.id);
      const invoices = dto.invoices.map(mapInvoice);
      const nonIdr = dto.invoices.some((invoice) => invoice.currency && invoice.currency !== "IDR");
      return {
        scope: scopeOf(session, membership),
        invoices,
        table: tableOf(
          "Invoices",
          [
            { key: "invoice", label: "Invoice", priority: "primary" },
            { key: "amount", label: "Amount", align: "end" },
            { key: "due", label: "Due" },
            { key: "state", label: "State" },
          ],
          invoices.map((invoice, index) => {
            const source = dto.invoices[index];
            return {
              id: invoice.id,
              cells: {
                invoice: {
                  text: source ? `${source.period} · ${humanize(source.kind)}` : invoice.id,
                  sub: invoice.learnerName === "—" ? undefined : invoice.learnerName,
                  kind: "strong" as const,
                },
                amount: { text: invoice.amount.label, align: "end" as const },
                due: { text: invoice.dueAt },
                state: { text: invoice.stateLabel, kind: "badge" as const, tone: invoice.tone },
              },
            };
          }),
          "No invoices",
          "No tuition invoice has been issued for this scope.",
        ),
        aging: [],
        policy:
          "Amounts and currency come from the commerce invoice adapter. This screen never computes a balance or a price.",
        notices: notices(
          !dto.providerReady
            ? notice(
                "tuition-provider",
                "warning",
                "Invoice provider not ready",
                "The school invoice adapter reports providerReady=false, so no balance is shown.",
              )
            : undefined,
          nonIdr
            ? notice(
                "tuition-currency",
                "warning",
                "Unsupported currency",
                "At least one invoice is not in IDR; its amount is shown as — rather than relabelled.",
              )
            : undefined,
        ),
        notes: [
          "The tuition DTO has no learner name and no receipt reference; those columns are not invented.",
          "Aging buckets are not computed by the API, so the aging chart is empty.",
        ],
      } satisfies ScreenPayloads["SC-06"];
    }, "Tuition could not be loaded."),

  "SC-07": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the guardian portal.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await schoolApi.guardianPortal(membership.slug);
      const child = dto.children[0];
      const outstanding = dto.tuitionReady
        ? moneyOf(dto.outstandingMinor, dto.currency)
        : { amount: 0, currency: "IDR" as const, label: "—" };
      return {
        scope: scopeOf(session, membership),
        child: child
          ? {
              name: child.learnerName,
              classLabel: child.term ? `${child.class} · ${child.term}` : child.class,
              tone: "success",
            }
          : null,
        attendance: {
          present: child ? child.attendance.present : 0,
          absent: child ? child.attendance.absent : 0,
          late: child ? child.attendance.late : 0,
          excused: child ? child.attendance.excused : 0,
        },
        results: child ? child.results.map(mapChildResult) : [],
        tuition: {
          outstanding,
          nextDueAt: "—",
          stateLabel: humanize(dto.tuitionState),
        },
        policy:
          "This portal returns only the signed-in guardian's verified and consented children. Unlinked callers see an empty list.",
        notices: notices(
          !dto.tuitionReady
            ? notice(
                "portal-tuition",
                "info",
                "Tuition unavailable",
                "The school invoice adapter is not configured, so no outstanding balance is shown.",
              )
            : undefined,
          dto.children.length > 1
            ? notice(
                "portal-children",
                "info",
                "Multiple linked children",
                `${dto.children.length} children are linked with consent; this screen shows the first one.`,
              )
            : undefined,
        ),
        notes: [
          `Server policy: ${dto.policy}.`,
          "Only released results are returned; a withheld grade shows — instead of a guess.",
          "The due date is not part of the tuition summary, so it is shown as —.",
        ],
      } satisfies ScreenPayloads["SC-07"];
    }, "The guardian portal could not be loaded."),

  "HE-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the academic programs.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await schoolApi.heAcademicSetup(membership.slug);
      const program = query?.id
        ? dto.programs.find((entry) => entry.id === query.id)
        : (dto.programs.find((entry) => entry.state === "active") ?? dto.programs[0]);
      if (query?.id && !program) {
        throw new PortError("not_found", "That program is not available in this workspace.", {
          retryable: false,
        });
      }
      // A semester belongs to one program; pairing a tenant-wide semester list
      // with the selected program would label the curriculum with another
      // program's term. Filter first, then prefer the open term.
      const programSemesters = program
        ? dto.semesters.filter((entry) => entry.programId === program.id)
        : [];
      const semester =
        programSemesters.find((entry) => entry.state === "open") ?? programSemesters[0];
      // Skip the curriculum read entirely when no program exists: the endpoint
      // needs a program id and there is nothing to show.
      const curriculum = program
        ? (await schoolApi.heCurriculum(membership.slug, program.id)).curriculum
        : [];
      const programs = dto.programs.map((entry) => ({
        id: entry.id,
        name: entry.name,
        semesters: entry.semesterCount,
        credits: entry.totalCredits,
        state: entry.state === "active" ? ("active" as const) : ("draft" as const),
        stateLabel: humanize(entry.state),
        tone: toneFor(entry.state),
      }));
      return {
        scope: scopeOf(session, membership),
        programs,
        semesterLabel: semester ? semester.name : "No semester configured for this program",
        curriculum: curriculum.map((course) => ({
          code: course.code,
          title: course.title,
          credits: course.sks,
          prerequisite: course.prerequisite || null,
        })),
        table: tableOf(
          "Curriculum",
          [
            { key: "code", label: "Code", priority: "primary" },
            { key: "course", label: "Course" },
            { key: "credits", label: "Credits", align: "end" },
            { key: "prerequisite", label: "Prerequisite" },
          ],
          curriculum.map((course) => ({
            id: course.id,
            cells: {
              code: { text: course.code, kind: "mono" },
              course: { text: course.title, kind: "strong" },
              credits: { text: `${course.sks}`, align: "end" },
              prerequisite: { text: course.prerequisite || "—" },
            },
          })),
          "No curriculum courses",
          "Add courses to the program curriculum to offer them.",
        ),
        policy:
          "Credit units and the prerequisite graph come from program configuration. This screen does not compute eligibility.",
        notices: notices(
          program
            ? undefined
            : notice(
                "no-programs",
                "info",
                "No program configured",
                "Add a degree program before a curriculum can be read; this screen has nothing to show yet.",
              ),
        ),
        notes: [
          program
            ? `Curriculum shown for ${program.name} (${program.code}).`
            : "No program is configured, so no curriculum could be read.",
          "Semester labels come from the API; the GPA scale is not hardcoded here.",
        ],
      } satisfies ScreenPayloads["HE-01"];
    }, "The academic programs could not be loaded."),

  "HE-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the sections.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const academic = await schoolApi.heAcademicSetup(membership.slug);
      const programNames = new Map(academic.programs.map((program) => [program.id, program.name]));
      const semesterOptions = academic.semesters.map((semester) => {
        const programName = programNames.get(semester.programId);
        if (programName === undefined) {
          throw new PortError("error", "The semester's study program could not be read.");
        }
        const state = hePeriodState(semester.state);
        return {
          id: semester.id,
          name: semester.name,
          programName,
          state,
          stateLabel: humanize(state),
        };
      });
      const semester = academic.semesters.find((entry) => entry.id === query?.id);
      if (query?.id && !semester) {
        throw new PortError("not_found", "That semester is not available in this workspace.", { retryable: false });
      }
      const offerings: HeOfferingVM[] = [];
      if (semester) {
        const dto = await schoolApi.heOfferings(membership.slug, semester.id);
        if (dto.semesterId !== semester.id || dto.offerings.some(
          (offering) => offering.semesterId !== semester.id || offering.programId !== semester.programId,
        )) {
          throw new PortError("error", "The sections did not match the selected semester.");
        }
        for (const offering of dto.offerings) {
          const state = hePeriodState(offering.state);
          offerings.push({
            id: offering.id,
            code: offering.code,
            title: offering.title,
            credits: offering.sks,
            capacity: offering.capacity,
            state,
            stateLabel: humanize(state),
            tone: OFFERING_TONE[state],
          });
        }
      }
      return {
        scope: {
          ...mapLearningScope(academic.scope, session, membership),
          branchLabel: "Workspace-wide academic records",
          branchScope: "all",
          scopeNotice: undefined,
        },
        semesterOptions,
        semesterId: semester?.id,
        offerings,
        table: tableOf(
          "Sections",
          [
            { key: "section", label: "Section", priority: "primary" },
            { key: "credits", label: "SKS", align: "end" },
            { key: "capacity", label: "Capacity", align: "end" },
            { key: "state", label: "State" },
          ],
          offerings.map((offering) => ({
            id: offering.id,
            cells: {
              section: { text: `${offering.code} · ${offering.title}`, kind: "strong" },
              credits: { text: `${offering.credits}`, align: "end" },
              capacity: { text: `${offering.capacity}`, align: "end" },
              state: { text: offering.stateLabel, kind: "badge", tone: offering.tone },
            },
          })),
          "No sections",
          "No sections have been configured for this semester.",
        ),
        policy: "View sections and SKS by semester.",
        notices: [],
        notes: ["Capacity is the seat limit, not the number of seats available."],
      } satisfies ScreenPayloads["HE-02"];
    }, "The sections could not be loaded."),

  "HE-03": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the semester grade report.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      // Staff can list semesters and every learner member; a plain learner
      // can only read their own report and cannot list either, so the
      // academic read is attempted first and its denial falls back to the
      // self-read path (semester id from the URL, learner = the actor).
      const isStaff = membership.roles.some((role) =>
        role === "owner" || role === "admin" || role === "branch_admin" || role === "instructor");
      let semesterOptions: { id: string; label: string }[] | undefined;
      let learnerOptions: { id: string; label: string }[] | undefined;
      let semesterId = query?.id;
      try {
        const academic = await schoolApi.heAcademic(membership.slug);
        const programNames = new Map(academic.programs.map((program) => [program.id, program.name]));
        semesterOptions = academic.semesters.map((semester) => ({
          id: semester.id,
          label: `${programNames.get(semester.programId) ?? "—"} · ${semester.name}`,
        }));
        semesterId = requireSemester(academic.semesters, query?.id).id;
      } catch (error) {
        if (!(error instanceof ApiError && error.status === 403)) throw error;
        if (isStaff || !semesterId) throw error;
      }
      let learnerId: string | undefined;
      if (isStaff) {
        const members = await tenantApi.members(membership.slug);
        learnerOptions = members.members
          .filter((member) => member.role === "learner" && member.status === "active")
          .map((member) => ({
            id: member.userId,
            label: member.displayName || member.email,
          }));
        learnerId = query?.secondId && learnerOptions.some((option) => option.id === query.secondId)
          ? query.secondId
          : (learnerOptions[0]?.id ?? session.user.id);
      } else {
        learnerId = session.user.id;
        learnerOptions = [{ id: session.user.id, label: session.user.name || session.user.email }];
      }
      const dto = await schoolApi.heKhs(membership.slug, semesterId!, learnerId);
      return {
        scope: scopeOf(session, membership),
        offeringId: dto.semester.id,
        offeringLabel: dto.semester.name,
        semesterOptions,
        learnerOptions,
        selectedLearnerId: dto.learnerId,
        // The KHS endpoint returns one learner's report; it is not an offering
        // picker, so no offering options are fabricated here.
        rows: [],
        table: tableOf(
          "Semester report",
          [
            { key: "course", label: "Course", priority: "primary" },
            { key: "sks", label: "SKS", align: "end" },
            { key: "score", label: "Score", align: "end" },
            { key: "grade", label: "Grade", align: "end" },
          ],
          dto.results.map((result) => ({
            id: result.offeringId,
            cells: {
              course: { text: `${result.code} · ${result.title}`, kind: "strong" },
              sks: { text: `${result.sks}`, align: "end" },
              score: {
                text: result.scorePercent === undefined ? "—" : `${result.scorePercent}`,
                align: "end",
              },
              grade: { text: result.grade || "—", kind: "mono", align: "end" },
            },
          })),
          "No results",
          "The approved study plan has no released result for this semester.",
        ),
        // The grading scale carries a minimum and a label only; grade points
        // are not in the response, so the points table stays empty.
        scale: [],
        lockPolicy:
          "The higher-education API does not expose a grade lock yet. This control cannot change a grade.",
        csvPreview: { fileName: "—", rows: 0, issues: 0 },
        notices: notices(
          dto.measured < dto.results.length
            ? notice(
                "khs-measured",
                "info",
                "Unmeasured results",
                `${dto.results.length - dto.measured} of ${dto.results.length} results have no released score; their grade shows —.`,
              )
            : undefined,
        ),
        notes: [
          `This is ${dto.learnerName}'s semester report (${dto.totalSks} SKS). The API returns one learner, not a class list.`,
          "Grade points and a CSV preview are not part of the KHS response.",
        ],
      } satisfies ScreenPayloads["HE-03"];
    }, "The semester grade report could not be loaded."),
};

export const actions: Partial<ActionPort> = {
  correctSchoolAttendance: async (input) => {
    const { tenantSlug, sessionDate, classId, learnerId, state } = input;
    if (!tenantSlug || !sessionDate || !/^\d{4}-\d{2}-\d{2}$/.test(sessionDate) || !classId || !learnerId) {
      return { status: "validation_error", message: "Choose a class, date, and learner.", fields: ["classId", "sessionDate", "learnerId"] };
    }
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session, tenantSlug);
      await schoolApi.recordAttendance(membership.slug, { classId, learnerUserId: learnerId, sessionDate, state, source: "manual" });
      return { status: "recorded", message: "Attendance recorded." };
    } catch (error) {
      const failure = mutationFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "Attendance could not be recorded.");
    }
  },

  publishReportCard: async (input) => {
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session);
      if (!input.termId || !input.learnerId) {
        return {
          status: "validation_error",
          message: "Choose a term and a learner before publishing.",
          fields: ["termId", "learnerId"],
        };
      }
      await schoolApi.publishReportCard(membership.slug, input.termId, input.learnerId);
      return {
        status: "published",
        message:
          "Report card published. The publish endpoint does not accept a free-text reason yet, so the text was not stored.",
      };
    } catch (error) {
      const failure = mutationFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "The report card could not be published.");
    }
  },

  revokeGuardianLink: async (input) => {
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session);
      if (!input.linkId) {
        return {
          status: "validation_error",
          message: "Choose a guardian link before revoking it.",
          fields: ["linkId"],
        };
      }
      if (!input.reason.trim()) {
        return {
          status: "validation_error",
          message: "A revocation reason is required.",
          fields: ["reason"],
        };
      }
      await schoolApi.revokeGuardian(membership.slug, input.linkId, input.reason);
      return { status: "recorded", message: "Guardian link revoked." };
    } catch (error) {
      const failure = mutationFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "The guardian link could not be revoked.");
    }
  },

  lockHeGrades: async () => {
    const session = await getSession();
    if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
    // No `POST .../grades/lock` exists in the higher-education handler.
    return {
      status: "blocked",
      message: "Grade locking has no API endpoint yet; nothing was changed.",
    };
  },
};
