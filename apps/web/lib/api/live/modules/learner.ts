/**
 * Learner + account screens that no domain team owned (LE-01, LE-05, LE-12).
 *
 * Owner: Lead. These three were unassigned in the team split and each has a
 * real backing source:
 *   - LE-12 certificate verification → public `GET /certificates/verify/{token}`
 *     (unauthenticated; `not_found` is still a 200 projection).
 *   - LE-05 learner schedule → `GET /learning/calendar` (same projection the
 *     teach calendar uses).
 *   - LE-01 learner home → composed from `/learning/my-learning` (enrollments +
 *     progress) and `/learning/calendar` (upcoming tasks). No aggregate home
 *     endpoint exists, so the activity histogram is reported as not metered
 *     rather than seeded with fake counts.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { getSession, pickMembership, withSession } from "../session";
import { mapLearnerScope } from "../scope";
import { dateOnly, humanize, toneFor } from "../shared";
import {
  liveApi,
  type CertificateVerificationDTO,
  type EngagementCalendarDTO,
  type LearnerMyLearningDTO,
} from "../client";
import type {
  CalendarEventType,
  CalendarEventVM,
  ContinueCourseVM,
  LearnerCourseVM,
  LearnerScopeVM,
  LearnerTaskVM,
  StatusTone,
} from "../../types";

// ---------------------------------------------------------------------------
// LE-12 — public certificate verification
// ---------------------------------------------------------------------------

function verificationState(state: string): ScreenPayloads["LE-12"]["state"] {
  return state === "valid" || state === "expired" || state === "revoked" ? state : "not_found";
}

function verificationTone(state: ScreenPayloads["LE-12"]["state"]): StatusTone {
  if (state === "valid") return "success";
  if (state === "expired") return "warning";
  if (state === "revoked") return "danger";
  return "neutral";
}

function mapVerification(dto: CertificateVerificationDTO, token: string): ScreenPayloads["LE-12"] {
  const state = verificationState(dto.state);
  return {
    state,
    stateLabel: humanize(state),
    tone: verificationTone(state),
    holderName: dto.holderName ?? null,
    courseTitle: dto.courseTitle ?? null,
    issuedAt: dto.issuedAt ?? null,
    statusLabel: state === "valid" ? "Valid" : humanize(state),
    issuer: dto.issuer ?? null,
    message:
      state === "not_found"
        ? "No certificate matches this token. Check the link or ask the issuer for a new one."
        : "This page reads the issuer's public projection. It never exposes private learner data.",
    tokenLabel: token ? `${token.slice(0, 4)}…` : "—",
    privacyNote:
      "Only the holder name, course title and issuer are shown. Scores, email and internal identifiers are never published here.",
  };
}

// ---------------------------------------------------------------------------
// Shared calendar mapping (LE-05, LE-01)
// ---------------------------------------------------------------------------

const CALENDAR_TYPE: Record<string, CalendarEventType> = {
  class: "class",
  assessment: "assessment",
  live: "live",
  deadline: "deadline",
};

function mapCalendarEvent(event: EngagementCalendarDTO["events"][number]): CalendarEventVM {
  const type = CALENDAR_TYPE[event.type] ?? "class";
  const status =
    event.status === "canceled" || event.status === "completed" ? event.status : "scheduled";
  const start = new Date(event.startsAt);
  const valid = !Number.isNaN(start.getTime());
  return {
    id: event.id,
    title: event.title,
    type,
    typeLabel: humanize(type),
    startAt: event.startsAt,
    endAt: event.endsAt,
    dateLabel: valid ? start.toISOString().slice(0, 10) : event.startsAt.slice(0, 10),
    timeLabel: valid ? start.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) : "",
    timezone: event.timezone,
    status,
    statusLabel: humanize(status),
    tone: toneFor(status),
    note: event.note,
  };
}

function agendaOf(events: CalendarEventVM[]): ScreenPayloads["LE-05"]["agenda"] {
  const byDate = new Map<string, CalendarEventVM[]>();
  for (const event of events) {
    const group = byDate.get(event.dateLabel) ?? [];
    group.push(event);
    byDate.set(event.dateLabel, group);
  }
  return [...byDate.entries()]
    .sort((a, b) => a[0].localeCompare(b[0]))
    .map(([date, items]) => ({
      date,
      label: date,
      events: items.sort((a, b) => a.startAt.localeCompare(b.startAt)),
    }));
}

// ---------------------------------------------------------------------------
// LE-01 — learner home (composed; no aggregate endpoint exists)
// ---------------------------------------------------------------------------

function learnerCourseStatus(percent: number): Pick<LearnerCourseVM, "status" | "statusLabel" | "tone"> {
  if (percent >= 100) return { status: "completed", statusLabel: "Completed", tone: "success" };
  if (percent > 0) return { status: "in_progress", statusLabel: "In progress", tone: "info" };
  return { status: "not_started", statusLabel: "Not started", tone: "neutral" };
}

function mapHomeCourses(
  dto: LearnerMyLearningDTO,
  scope: LearnerScopeVM,
): { courses: LearnerCourseVM[]; resumes: ContinueCourseVM[] } {
  const byOffering = new Map<string, LearnerMyLearningDTO["offerings"][number]>();
  for (const offering of dto.offerings) byOffering.set(offering.id, offering);

  const enrolled = dto.enrollments.filter((item) => item.state === "enrolled");
  const courses: LearnerCourseVM[] = enrolled.map((enrollment) => {
    const offering = byOffering.get(enrollment.offeringId);
    const percent = enrollment.progress?.percent ?? 0;
    return {
      id: offering?.courseId ?? enrollment.offeringId,
      title: offering?.courseTitle ?? "Course",
      offeringTitle: offering?.cohort ?? (offering ? humanize(offering.mode) : "Offering"),
      ...learnerCourseStatus(percent),
      enrolledAt: dateOnly(enrollment.enrolledAt ?? enrollment.createdAt),
      progressPercent: percent,
      gradeLabel: null,
      gradeNote: "Grades appear only after an authorized release.",
      href: `/t/${scope.slug}/learn/offerings/${enrollment.offeringId}`,
    };
  });

  // "Continue" needs a next-lesson id/title, which the enrollment progress
  // projection does not send ({completed,total,percent,label} only). Rather than
  // fabricate a lesson, the resume list stays empty and the screen explains why.
  const resumes: ContinueCourseVM[] = [];

  return { courses, resumes };
}

function mapUpcomingTasks(
  dto: EngagementCalendarDTO,
  scope: LearnerScopeVM,
): LearnerTaskVM[] {
  const now = Date.now();
  return dto.events
    .filter((event) => event.status === "scheduled")
    .filter((event) => {
      const at = new Date(event.startsAt).getTime();
      return Number.isNaN(at) || at >= now;
    })
    .sort((a, b) => a.startsAt.localeCompare(b.startsAt))
    .slice(0, 5)
    .map((event) => {
      const type = CALENDAR_TYPE[event.type] ?? "class";
      return {
        id: event.id,
        title: event.title,
        detail: event.note || humanize(type),
        dueAt: dateOnly(event.startsAt),
        kind: type === "deadline" ? "assignment" : type === "assessment" ? "assessment" : type === "live" ? "live" : "assessment",
        kindLabel: humanize(type),
        tone: toneFor(type),
        href: `/t/${scope.slug}/learn/schedule`,
      };
    });
}

export const loaders: ScreenLoaderMap = {
  "LE-12": (query) =>
    withSession(async () => {
      const token = query?.id?.trim();
      if (!token) {
        throw new PortError("not_found", "A certificate token is required.", { retryable: false });
      }
      // Public projection: no session needed, `not_found` is a 200 response.
      const dto = await liveApi.verifyCertificate(token);
      return mapVerification(dto, token);
    }, "The certificate could not be verified."),

  "LE-05": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load your schedule.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await liveApi.learningCalendar(membership.slug);
      const scope = mapLearnerScope(dto.scope, session, membership);
      const events = dto.events.map(mapCalendarEvent);
      return {
        scope,
        agenda: agendaOf(events),
        timezoneNote: "Times follow the workspace time zone; the server owns every date.",
        policies: [
          "A canceled event keeps its record and is shown as canceled.",
          "Only events visible to your membership are returned.",
        ],
        notices: [],
        notes: ["An empty schedule means the API returned no events in this window."],
      };
    }, "Your schedule could not be loaded."),

  "LE-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load your home.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [learning, calendar] = await Promise.all([
        liveApi.myLearning(membership.slug),
        liveApi.learningCalendar(membership.slug),
      ]);
      const scope = mapLearnerScope(learning.scope, session, membership);
      const { courses, resumes } = mapHomeCourses(learning, scope);
      return {
        scope,
        greeting: `Welcome back, ${session.user.name.split(/\s+/)[0] ?? "learner"}.`,
        resumes,
        tasks: mapUpcomingTasks(calendar, scope),
        activity: {
          // No learning-event store exists, so this is not measured.
          labels: [],
          values: [],
          unit: "actions",
          timeZone: membership.branches[0]?.id ? "Asia/Jakarta" : "Asia/Jakarta",
          summary: "Weekly activity is not metered by this API, so no trend is drawn.",
        },
        courses,
        empty: {
          noEnrollment: "You are not enrolled in an offering yet. Browse the catalogue to start.",
          noTasks: "No upcoming sessions or deadlines were returned.",
        },
        notices: [],
        notes: [
          "Progress comes from the server's enrollment projection; this screen never estimates it.",
          "Weekly activity is not metered yet, so the chart is empty by design.",
          "Resume cards are hidden: the enrollment projection does not include the next lesson, so none is invented.",
        ],
      };
    }, "Your home could not be loaded."),
};

export const actions: Partial<ActionPort> = {};
