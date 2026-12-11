/**
 * LR-14 — teaching overview. Owner: Lead (unassigned in the team split).
 *
 * There is no aggregate dashboard endpoint. This composes the real surfaces:
 *   - `/learning/courses`          → assigned-course count + course table
 *   - `/learning/calendar`         → upcoming live sessions and deadlines
 * Every metric states what it actually measures. Anything not derivable from
 * those two reads (ungraded backlog, revenue, completion rates) is reported as
 * not measured instead of being seeded with a plausible number.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { getSession, pickMembership, withSession } from "../session";
import { mapLearningScope } from "../scope";
import { dateOnly, humanize, tableOf, toneFor } from "../shared";
import { liveApi, type EngagementCalendarDTO, type LearningCoursesDTO } from "../client";
import type { CourseSummaryVM, MetricVM, StatusTone } from "../../types";

function mapCourse(
  dto: LearningCoursesDTO["courses"][number],
  branchLabel: string,
): CourseSummaryVM {
  const version = dto.currentVersion > 0 ? dto.currentVersion : 0;
  return {
    id: dto.id,
    title: dto.title,
    status: dto.status as CourseSummaryVM["status"],
    statusLabel: humanize(dto.status),
    tone: toneFor(dto.status),
    version,
    versionLabel: version > 0 ? `v${version}` : "Unpublished",
    sections: dto.sectionCount,
    lessons: dto.lessonCount,
    owner: dto.ownerName || "—",
    branchLabel,
    updatedAt: dateOnly(dto.updatedAt),
    visibility: dto.visibility as CourseSummaryVM["visibility"],
    visibilityLabel: dto.visibility === "tenant" ? "Tenant" : humanize(dto.visibility),
  };
}

function upcomingOf(
  calendar: EngagementCalendarDTO,
  slug: string,
): ScreenPayloads["LR-14"]["upcoming"] {
  const now = Date.now();
  return calendar.events
    .filter((event) => event.status === "scheduled")
    .filter((event) => {
      const at = new Date(event.startsAt).getTime();
      return Number.isNaN(at) || at >= now;
    })
    .sort((a, b) => a.startsAt.localeCompare(b.startsAt))
    .slice(0, 6)
    .map((event) => {
      const status: ScreenPayloads["LR-14"]["upcoming"][number]["status"] =
        event.type === "live" ? "upcoming" : "upcoming";
      return {
        id: event.id,
        title: event.title,
        startAt: event.startsAt,
        timezone: event.timezone,
        status,
        statusLabel: "Upcoming",
        tone: "info" as StatusTone,
        href:
          event.type === "live"
            ? `/t/${slug}/live/sessions/${event.id}/lobby`
            : `/t/${slug}/teach/calendar`,
      };
    });
}

function metricsFor(courses: CourseSummaryVM[], upcoming: number): MetricVM[] {
  const published = courses.filter((course) => course.status === "published").length;
  return [
    {
      id: "teach_courses",
      label: "Assigned courses",
      value: String(courses.length),
      definition: "Courses returned by /learning/courses for this branch and role scope.",
      period: "Current",
    },
    {
      id: "teach_published",
      label: "Published courses",
      value: String(published),
      definition: "Courses whose current status is published.",
      period: "Current",
    },
    {
      id: "teach_upcoming",
      label: "Upcoming sessions",
      value: String(upcoming),
      definition: "Scheduled calendar events from now onward, capped at six.",
      period: "Next events",
    },
    {
      id: "teach_ungraded",
      label: "Awaiting evaluation",
      value: "—",
      // There is no cross-course ungraded-count endpoint; the gradebook is
      // per assessment. Reporting a number here would be a guess.
      definition: "Not measured: the API exposes no cross-course ungraded count; open the gradebook per assessment.",
      period: "Not metered",
    },
  ];
}

export const loaders: ScreenLoaderMap = {
  "LR-14": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the teaching overview.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [coursesDto, calendar] = await Promise.all([
        liveApi.learningCourses(membership.slug),
        liveApi.learningCalendar(membership.slug),
      ]);
      const scope = mapLearningScope(coursesDto.scope, session, membership);
      const branchLabel = scope.branchLabel;
      const courses = coursesDto.courses.map((course) => mapCourse(course, branchLabel));
      const upcoming = upcomingOf(calendar, membership.slug);
      const firstName = session.user.name.split(/\s+/)[0] ?? "teacher";

      return {
        scope,
        greeting: `Welcome back, ${firstName}.`,
        period: {
          label: "Current view",
          from: dateOnly(new Date().toISOString()),
          to: "—",
          timeZone: "Asia/Jakarta",
        },
        metrics: metricsFor(courses, upcoming.length),
        queues: [
          {
            id: "teach_review",
            title: "Evaluation backlog",
            description: "Submissions awaiting your evaluation in this scope.",
            // The queue needs a per-assessment read; do not invent rows.
            emptyText: "Open an assessment gradebook to see submissions awaiting evaluation.",
            items: [],
            href: `/t/${membership.slug}/teach/assessments`,
            actionLabel: "Open assessments",
          },
        ],
        courses,
        courseTable: tableOf(
          "Courses",
          [
            { key: "course", label: "Course", priority: "primary" },
            { key: "state", label: "State" },
            { key: "version", label: "Version" },
            { key: "content", label: "Sections / lessons", align: "end" },
            { key: "updated", label: "Updated", priority: "meta" },
          ],
          courses.map((course) => ({
            id: course.id,
            href: `/t/${membership.slug}/teach/courses/${course.id}`,
            cells: {
              course: { text: course.title, sub: course.owner },
              state: { text: course.statusLabel, kind: "badge", tone: course.tone },
              version: { text: course.versionLabel, kind: "mono" },
              content: { text: `${course.sections} / ${course.lessons}` },
              updated: { text: course.updatedAt },
            },
          })),
          "No courses in scope",
          "Courses you can author appear here once the API returns them.",
        ),
        upcoming,
        notices: [],
        messagePolicy:
          "Learner messaging is not implemented; this screen never shows a message it cannot send.",
        notes: [
          "Only counts the API returns are shown. Ungraded backlog is not metered across courses.",
          "Upcoming items come from the learning calendar; canceled events stay out of this list and remain visible in the calendar.",
        ],
      };
    }, "The teaching overview could not be loaded."),
};
export const actions: Partial<ActionPort> = {};
