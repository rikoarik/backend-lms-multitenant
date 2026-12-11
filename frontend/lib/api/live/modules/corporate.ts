/**
 * Corporate + Community live adapter (CP-01..04, CM-01..04).
 *
 * Owner: Team Sectors. The composition root merges `loaders`/`actions` from
 * this module; no shared file is edited.
 *
 * Source of truth: `shared/contracts/openapi/v1.yaml` under
 * `/tenants/{tenantSlug}/corporate/*` and `/community/*`, and the Go handlers
 * in `internal/corporate/transport/http` and
 * `internal/community/transport/http`.
 *
 * Honest gaps recorded here (not filled with guesses):
 * - there is no corporate "group" entity: the API exposes programs, paths,
 *   assignments and competency evidence;
 * - there is no `GET /corporate/assignments` or per-learner competency matrix;
 * - community posts carry no reaction count and no author excerpt on reports;
 * - achievements/leaderboard have no endpoint at all.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { getSession, mutationFailure, pickMembership, withSession } from "../session";
import { mapLearningScope, type ScopeDTO } from "../scope";
import { dateOnly, dateTimeLabel, humanize, notice, notices, tableOf, toneFor } from "../shared";
import { toPortError } from "../client";
import {
  corporateApi,
  type CommunityGroupDTO,
  type CommunityReportDTO,
  type CommunityReportState,
} from "./corporate.client";
import type { MembershipVM } from "../../types";

/** Overview responses carry no scope block; use the verified membership. */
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

/** The tenant-wide program catalogue is a management view, not a learner view. */
function canReadCatalogue(membership: MembershipVM): boolean {
  return membership.roles.some((role) => role === "owner" || role === "admin");
}

const ASSIGNMENT_STATE: Record<string, "active" | "overdue" | "complete"> = {
  pending: "active",
  overdue: "overdue",
  completed: "complete",
  waived: "complete",
  revoked: "overdue",
};

const VISIBILITY: Record<string, "public" | "private" | "invite"> = {
  tenant: "public",
  members: "private",
};

function visibilityOf(group: CommunityGroupDTO): "public" | "private" | "invite" {
  return VISIBILITY[group.visibility] ?? (group.joinPolicy === "invite" ? "invite" : "private");
}

const REPORT_STATE: Record<string, "open" | "upheld" | "dismissed"> = {
  open: "open",
  resolved: "upheld",
  dismissed: "dismissed",
};

function complianceTone(bucket: "compliant" | "at_risk" | "overdue") {
  return bucket === "overdue" ? ("danger" as const) : bucket === "at_risk" ? ("warning" as const) : ("success" as const);
}

function assignmentTone(compliance: string) {
  return compliance === "overdue"
    ? ("danger" as const)
    : compliance === "pending"
      ? ("warning" as const)
      : compliance === "completed" || compliance === "waived"
        ? ("success" as const)
        : ("neutral" as const);
}

function mapModerationItem(
  report: CommunityReportDTO,
): ScreenPayloads["CM-04"]["items"][number] {
  return {
    id: report.id,
    postId: report.targetId,
    // The report DTO carries no author name.
    author: "—",
    excerpt: report.note || "—",
    reason: humanize(report.reasonCode),
    state: REPORT_STATE[report.state] ?? "open",
    stateLabel: humanize(report.state),
    tone: report.state === "open" ? "warning" : report.state === "resolved" ? "success" : "neutral",
    appealNote: report.resolutionAction ? humanize(report.resolutionAction) : null,
  };
}

export const loaders: ScreenLoaderMap = {
  "CP-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the training catalogue.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      // The overview returns every program in the tenant with no branch filter,
      // so this management catalogue is limited to owners and admins.
      if (!canReadCatalogue(membership)) {
        throw new PortError(
          "denied",
          "Training program metadata is limited to workspace owners and admins.",
          { retryable: false },
        );
      }
      const dto = await corporateApi.overview(membership.slug);
      const pathsByProgram = new Map<string, typeof dto.paths>();
      for (const path of dto.paths) {
        const existing = pathsByProgram.get(path.programId);
        if (existing) existing.push(path);
        else pathsByProgram.set(path.programId, [path]);
      }
      const programNames = new Map(dto.programs.map((program) => [program.id, program.name]));
      const itemCount = dto.paths.reduce((total, path) => total + path.items.length, 0);
      // An item without a course is kept by the API but cannot be measured by completion.
      const unlinkedItems = dto.paths.reduce(
        (total, path) => total + path.items.filter((item) => !item.courseId).length,
        0,
      );
      return {
        variant: "catalogue",
        scope: {
          ...scopeOf(session, membership),
          // Programs and paths are tenant-wide; a branch notice would be false here.
          scopeNotice:
            "Tenant-wide program metadata: programs and paths are not filtered by the " +
            "active branch, and no group, manager or headcount is shown. This screen is " +
            "limited to owners and admins; the server also lets other corporate roles read it.",
        },
        // No group entity exists in the corporate API. Returning an empty list
        // is honest; the table below renders the real programs and paths.
        groups: [],
        paths: dto.paths.map((path) => ({
          id: path.id,
          name: path.name,
          // A path can outlive its program; a dash is honest, a guessed name is not.
          programName: programNames.get(path.programId) ?? "—",
          itemCount: path.items.length,
          requiredCount: path.items.filter((item) => item.required).length,
          validityDays: path.validityDays,
          stateLabel: humanize(path.state),
          tone: toneFor(path.state),
        })),
        table: tableOf(
          "Training programs",
          [
            { key: "program", label: "Program", priority: "primary" },
            { key: "paths", label: "Paths", align: "end" },
            { key: "items", label: "Path items", align: "end" },
            { key: "state", label: "State" },
          ],
          dto.programs.map((program) => {
            const paths = pathsByProgram.get(program.id) ?? [];
            return {
              id: program.id,
              cells: {
                program: {
                  text: program.name,
                  sub: program.description || undefined,
                  kind: "strong",
                },
                paths: { text: `${paths.length}`, align: "end" },
                items: {
                  text: `${paths.reduce((total, path) => total + path.items.length, 0)}`,
                  align: "end",
                },
                state: {
                  text: humanize(program.state),
                  kind: "badge",
                  tone: toneFor(program.state),
                },
              },
            };
          }),
          "No training programs",
          "An administrator creates a program before paths can be added.",
        ),
        onboarding: [],
        policy:
          "Tenant-wide program metadata: each program groups ordered learning paths, and " +
          "completion is derived from learning progress by the server.",
        notices: notices(),
        notes: [
          `${dto.programs.length} programs, ${dto.paths.length} paths and ` +
            `${itemCount} path items are configured in this workspace.`,
          ...(unlinkedItems > 0
            ? [`${unlinkedItems} path items have no linked course, so completion cannot measure them.`]
            : []),
          `${dto.competencies.length} competencies and ` +
            `${dto.assignments.length} assignments are configured in this workspace.`,
          "The corporate API does not model a 'group' with a manager or headcount; the table lists programs instead.",
          "Read access is limited to owners and admins in this screen; the server also " +
          "lets other corporate roles read the same metadata.",
        ],
      } satisfies ScreenPayloads["CP-01"];
    }, "The training programs could not be loaded."),

  "CP-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the training assignments.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await corporateApi.overview(membership.slug);
      const assignments = dto.assignments.map((assignment) => ({
        id: assignment.id,
        // The assignment DTO identifies the path by id, not by a title.
        title: "—",
        audience: assignment.learnerName,
        dueAt: assignment.dueAt,
        completed: assignment.completionPercent,
        total: 100,
        state: ASSIGNMENT_STATE[assignment.compliance] ?? "active",
        stateLabel: humanize(assignment.compliance),
        tone: assignmentTone(assignment.compliance),
      }));
      return {
        scope: scopeOf(session, membership),
        assignments,
        table: tableOf(
          "Assignments",
          [
            { key: "learner", label: "Learner", priority: "primary" },
            { key: "due", label: "Due" },
            { key: "completion", label: "Completion", align: "end" },
            { key: "compliance", label: "Compliance" },
          ],
          dto.assignments.map((assignment, index) => {
            const mapped = assignments[index];
            return {
              id: assignment.id,
              cells: {
                learner: { text: assignment.learnerName, kind: "strong" },
                due: { text: dateOnly(assignment.dueAt) },
                completion: { text: `${assignment.completionPercent}%`, align: "end" },
                compliance: {
                  text: mapped ? mapped.stateLabel : humanize(assignment.compliance),
                  kind: "badge",
                  tone: assignmentTone(assignment.compliance),
                },
              },
            };
          }),
          "No assignments",
          "Assign an active path to an employee to create the first assignment.",
        ),
        rules: [
          "Completion is computed from learning progress; this screen never sets a percentage.",
          "An extension moves the due date and is recorded by the server with a reason.",
          "A waived or revoked assignment is not a completion.",
        ],
        policy:
          "Compliance and completion come from the server projection. Missing training is shown, never hidden.",
        notices: notices(
          dto.assignments.some((assignment) => assignment.compliance === "overdue")
            ? notice(
                "assignments-overdue",
                "warning",
                "Overdue training",
                "At least one assignment is past its due date. The server computes overdue from its own clock.",
              )
            : undefined,
        ),
        notes: [
          "The assignment response has no path title; the table shows the learner and compliance instead of inventing a title.",
          "Completion is reported as a percentage (0–100), not a task count.",
        ],
      } satisfies ScreenPayloads["CP-02"];
    }, "The training assignments could not be loaded."),

  "CP-03": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the compliance matrix.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await corporateApi.overview(membership.slug);
      const byLearner = new Map<
        string,
        { learnerName: string; total: number; completed: number; overdue: boolean; pending: boolean }
      >();
      for (const assignment of dto.assignments) {
        const entry = byLearner.get(assignment.learnerUserId) ?? {
          learnerName: assignment.learnerName,
          total: 0,
          completed: 0,
          overdue: false,
          pending: false,
        };
        entry.total += 1;
        if (assignment.compliance === "completed" || assignment.compliance === "waived") {
          entry.completed += 1;
        }
        if (assignment.compliance === "overdue") entry.overdue = true;
        if (assignment.compliance === "pending") entry.pending = true;
        byLearner.set(assignment.learnerUserId, entry);
      }
      const matrix = [...byLearner.entries()].map(([id, entry]) => {
        const state = entry.overdue ? ("overdue" as const) : entry.pending ? ("at_risk" as const) : ("compliant" as const);
        return {
          id,
          row: {
            learnerName: entry.learnerName,
            groupLabel: "—",
            required: entry.total,
            completed: entry.completed,
            state,
            stateLabel: humanize(state),
            tone: complianceTone(state),
            evidence: null,
          },
        };
      });
      const rows = matrix.map((entry) => entry.row);
      const counts = {
        compliant: rows.filter((row) => row.state === "compliant").length,
        atRisk: rows.filter((row) => row.state === "at_risk").length,
        overdue: rows.filter((row) => row.state === "overdue").length,
      };
      return {
        scope: scopeOf(session, membership),
        rows,
        table: tableOf(
          "Compliance matrix",
          [
            { key: "learner", label: "Learner", priority: "primary" },
            { key: "required", label: "Required", align: "end" },
            { key: "completed", label: "Completed", align: "end" },
            { key: "state", label: "Compliance" },
          ],
          matrix.map((entry) => ({
            id: entry.id,
            cells: {
              learner: { text: entry.row.learnerName, kind: "strong" },
              required: { text: `${entry.row.required}`, align: "end" },
              completed: { text: `${entry.row.completed}`, align: "end" },
              state: { text: entry.row.stateLabel, kind: "badge", tone: entry.row.tone },
            },
          })),
          "No compliance rows",
          "Assign a path to an employee to build the compliance matrix.",
        ),
        counts,
        overrideDisabledReason:
          "Compliance overrides have no API endpoint yet, so nothing can be recorded here.",
        policy:
          "Required and completed counts are assignment totals grouped by learner. A degree of compliance is derived from the server's compliance field, never entered here.",
        notices: notices(
          dto.competencies.length > 0
            ? notice(
                "competency-framework",
                "info",
                "Competency framework configured",
                `${dto.competencies.length} competencies exist, but the API exposes no per-competency learner matrix. The table shows assignment compliance.`,
              )
            : undefined,
        ),
        notes: [
          "There is no `GET /corporate/competencies` or per-learner competency endpoint; scores live in `GET /corporate/evidence`.",
          "The competency reference group is not returned per learner, so the group column is not shown.",
        ],
      } satisfies ScreenPayloads["CP-03"];
    }, "The compliance matrix could not be loaded."),

  "CP-04": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load your team.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await corporateApi.overview(membership.slug);
      const byLearner = new Map<string, { name: string; due: number; overdue: number }>();
      for (const assignment of dto.assignments) {
        const entry = byLearner.get(assignment.learnerUserId) ?? {
          name: assignment.learnerName,
          due: 0,
          overdue: 0,
        };
        entry.due += 1;
        if (assignment.compliance === "overdue") entry.overdue += 1;
        byLearner.set(assignment.learnerUserId, entry);
      }
      const team = [...byLearner.entries()].map(([id, entry]) => ({
        id,
        name: entry.name,
        // The assignment projection carries no role or last-active timestamp.
        role: "—",
        dueCount: entry.due,
        overdueCount: entry.overdue,
        lastActive: "—",
        tone: entry.overdue > 0 ? ("danger" as const) : ("success" as const),
      }));
      return {
        scope: scopeOf(session, membership),
        team,
        table: tableOf(
          "Team",
          [
            { key: "member", label: "Member", priority: "primary" },
            { key: "due", label: "Assignments", align: "end" },
            { key: "overdue", label: "Overdue", align: "end" },
            { key: "state", label: "State" },
          ],
          team.map((member) => ({
            id: member.id,
            cells: {
              member: { text: member.name, kind: "strong" },
              due: { text: `${member.dueCount}`, align: "end" },
              overdue: { text: `${member.overdueCount}`, align: "end" },
              state: {
                text: member.overdueCount > 0 ? "Overdue" : "On track",
                kind: "badge",
                tone: member.overdueCount > 0 ? "danger" : "success",
              },
            },
          })),
          "No team assignments",
          "Assign a path to your team to see the workload.",
        ),
        metrics: [
          {
            id: "assignments",
            label: "Assignments",
            value: `${dto.assignments.length}`,
            definition: "Assignments visible in this workspace.",
          },
          {
            id: "overdue",
            label: "Overdue",
            value: `${dto.assignments.filter((assignment) => assignment.compliance === "overdue").length}`,
            definition: "Assignments the server marks overdue.",
          },
          {
            id: "completed",
            label: "Completed",
            value: `${dto.assignments.filter((assignment) => assignment.compliance === "completed").length}`,
            definition: "Assignments the server marks completed.",
          },
        ],
        policy:
          "Workload is grouped from the assignment projection. Role and last-active time are not exposed by the API and are shown as —.",
        notices: notices(),
        notes: [
          "Only learners with an assignment appear here; the API has no team roster endpoint.",
          "Overdue counts use the server's compliance field, not a client clock.",
        ],
      } satisfies ScreenPayloads["CP-04"];
    }, "Your team could not be loaded."),

  "CM-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the community feed.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const overview = await corporateApi.communityOverview(membership.slug);
      const requested = query?.id
        ? overview.groups.find((entry) => entry.id === query.id)
        : undefined;
      if (query?.id && !requested) {
        throw new PortError("not_found", "That community group is not available in this workspace.", {
          retryable: false,
        });
      }
      const group =
        requested ?? (overview.groups.find((entry) => entry.state === "active") ?? overview.groups[0]);
      if (!group) {
        throw new PortError("not_found", "No community group is configured for this workspace yet.", {
          retryable: false,
        });
      }
      const [posts, openReports] = await Promise.all([
        corporateApi.communityPosts(membership.slug, group.id),
        corporateApi.communityReports(membership.slug, "open"),
      ]);
      const reportedPostIds = new Set(
        openReports.filter((report) => report.targetType === "post").map((report) => report.targetId),
      );
      return {
        scope: scopeOf(session, membership),
        spaceLabel: group.name,
        visibility: visibilityOf(group),
        visibilityLabel: humanize(group.visibility),
        posts: posts.map((post) => ({
          id: post.id,
          author: post.authorName,
          body: post.body,
          at: dateTimeLabel(post.createdAt),
          space: group.name,
          // The community post DTO has no reaction count.
          reactions: 0,
          reported: reportedPostIds.has(post.id),
        })),
        reportReasons: [
          { value: "harassment", label: "Harassment" },
          { value: "spam", label: "Spam" },
          { value: "unsafe", label: "Unsafe content" },
        ],
        policy:
          "Reporting a post files a report for a moderator. It does not hide the post or judge the report.",
        notices: notices(
          posts.length === 0
            ? notice(
                "feed-empty",
                "info",
                "No posts",
                `${group.name} has no visible post yet. Nothing is invented to fill the feed.`,
              )
            : undefined,
        ),
        notes: [
          "Reactions are not returned by the post API, so the feed does not show a count.",
          "Report reason codes are free-form in the API; the options above are the screen's provisional list.",
          `Showing ${group.name} (${humanize(group.visibility)}).`,
        ],
      } satisfies ScreenPayloads["CM-01"];
    }, "The community feed could not be loaded."),

  "CM-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load community groups.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await corporateApi.communityOverview(membership.slug);
      const joinedIds = new Set(
        dto.myMembership.filter((member) => member.state === "active").map((member) => member.groupId),
      );
      const groups = dto.groups.map((group) => ({
        id: group.id,
        name: group.name,
        visibility: visibilityOf(group),
        visibilityLabel: humanize(group.visibility),
        // The overview carries group metadata but no member count.
        members: 0,
        events: dto.events
          .filter((event) => event.groupId === group.id)
          .map((event) => ({ id: event.id, title: event.title, at: event.startsAt })),
        joined: joinedIds.has(group.id),
        tone: group.state === "active" ? ("success" as const) : ("neutral" as const),
      }));
      return {
        scope: scopeOf(session, membership),
        groups,
        table: tableOf(
          "Groups",
          [
            { key: "group", label: "Group", priority: "primary" },
            { key: "visibility", label: "Visibility" },
            { key: "join", label: "Join policy" },
            { key: "events", label: "Events", align: "end" },
            { key: "membership", label: "Membership" },
          ],
          dto.groups.map((group, index) => {
            const mapped = groups[index];
            return {
              id: group.id,
              cells: {
                group: { text: group.name, sub: group.description || undefined, kind: "strong" },
                visibility: {
                  text: mapped ? mapped.visibilityLabel : humanize(group.visibility),
                },
                join: { text: humanize(group.joinPolicy) },
                events: { text: `${mapped ? mapped.events.length : 0}`, align: "end" },
                membership: {
                  text: mapped && mapped.joined ? "Joined" : "Not joined",
                  kind: "badge",
                  tone: mapped && mapped.joined ? "success" : "neutral",
                },
              },
            };
          }),
          "No groups",
          "Create a group to let members gather around a topic.",
        ),
        policy:
          "Visibility and join policy come from the group record. This screen does not admit or remove a member.",
        notices: notices(
          dto.groups.length === 0
            ? notice(
                "groups-empty",
                "info",
                "No groups",
                "The workspace has no community group yet.",
              )
            : undefined,
        ),
        notes: [
          "Member counts are not returned by the community overview, so no count column is shown.",
          "An event shows its start timestamp from the API; RSVP state is not part of this screen.",
        ],
      } satisfies ScreenPayloads["CM-02"];
    }, "Community groups could not be loaded."),

  "CM-03": () =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load achievements.", {
          retryable: false,
        });
      }
      // There is no achievements or leaderboard endpoint. Fail closed with a
      // clear message instead of rendering 0 points and an empty badge list.
      throw new PortError(
        "unavailable",
        "Achievements and the leaderboard have no API endpoint yet; nothing is shown rather than a placeholder score.",
        { retryable: false },
      );
    }, "Achievements could not be loaded."),

  "CM-04": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the moderation queue.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const states: CommunityReportState[] = ["open", "resolved", "dismissed"];
      const lists = await Promise.all(
        states.map((state) => corporateApi.communityReports(membership.slug, state)),
      );
      const open = lists[0] ?? [];
      const resolved = lists[1] ?? [];
      const dismissed = lists[2] ?? [];
      const allReports = [...open, ...resolved, ...dismissed];
      const items = allReports.map(mapModerationItem);
      return {
        scope: scopeOf(session, membership),
        items,
        table: tableOf(
          "Report queue",
          [
            { key: "report", label: "Report", priority: "primary" },
            { key: "reason", label: "Reason" },
            { key: "note", label: "Note" },
            { key: "state", label: "State" },
            { key: "created", label: "Filed" },
          ],
          items.map((item, index) => {
            const source = allReports[index];
            return {
              id: item.id,
              cells: {
                report: { text: item.id, kind: "mono" },
                reason: { text: item.reason },
                note: { text: item.excerpt },
                state: { text: item.stateLabel, kind: "badge", tone: item.tone },
                created: { text: source ? dateOnly(source.createdAt) : "—" },
              },
            };
          }),
          "No reports",
          "The moderation queue is empty.",
        ),
        counts: {
          open: open.length,
          upheld: resolved.length,
          dismissed: dismissed.length,
        },
        decisionDisabledReason:
          open.length === 0
            ? "There is no open report to decide. Resolved and dismissed reports cannot be decided again."
            : undefined,
        policy:
          "A moderation decision is applied to the reported target and recorded with the reason. The server refuses self-moderation.",
        notices: notices(),
        notes: [
          "The report DTO has no author name and no post excerpt; the author column shows — and the note is the reporter's text.",
          "Upholding a post report applies the `hide` action; dismissing applies `dismiss`.",
          "Member reports need a group id the report DTO does not expose, and are refused here honestly instead of guessing.",
        ],
      } satisfies ScreenPayloads["CM-04"];
    }, "The moderation queue could not be loaded."),
};

export const actions: Partial<ActionPort> = {
  reportCommunityPost: async (input) => {
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session);
      if (!input.postId || !input.reason.trim()) {
        return {
          status: "validation_error",
          message: "Choose a post and a reason before filing a report.",
          fields: ["postId", "reason"],
        };
      }
      await corporateApi.createCommunityReport(membership.slug, {
        targetType: "post",
        targetId: input.postId,
        reasonCode: input.reason.trim(),
      });
      return {
        status: "recorded",
        message: "Report filed. A moderator will review it; the post is not hidden automatically.",
      };
    } catch (error) {
      const failure = mutationFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "The report could not be filed.");
    }
  },

  decideModerationItem: async (input) => {
    try {
      const session = await getSession();
      if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
      const membership = pickMembership(session);
      if (!input.itemId || !input.reason.trim()) {
        return {
          status: "validation_error",
          message: "Choose a report and enter a reason before recording a decision.",
          fields: ["itemId", "reason"],
        };
      }
      const open = await corporateApi.communityReports(membership.slug, "open");
      const report = open.find((candidate) => candidate.id === input.itemId);
      if (!report) {
        return {
          status: "blocked",
          message: "That report is no longer open; it cannot be decided again.",
        };
      }
      if (report.targetType === "member") {
        return {
          status: "blocked",
          message:
            "A member report needs a group id, which the report response does not expose; nothing was changed.",
        };
      }
      await corporateApi.moderateCommunity(membership.slug, {
        reportId: report.id,
        targetType: report.targetType,
        targetId: report.targetId,
        action: input.decision === "uphold" ? "hide" : "dismiss",
        reason: input.reason.trim(),
      });
      return {
        status: "recorded",
        message:
          input.decision === "uphold"
            ? "Report upheld; the target was hidden."
            : "Report dismissed; the target was left unchanged.",
      };
    } catch (error) {
      const failure = mutationFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "The moderation decision could not be recorded.");
    }
  },

  overrideCompliance: async () => {
    const session = await getSession();
    if (!session) return { status: "blocked", message: "Your session expired; sign in again." };
    // No compliance override endpoint exists in the corporate handler.
    return {
      status: "blocked",
      message: "Compliance overrides have no API endpoint yet; counts are unchanged.",
    };
  },
};
