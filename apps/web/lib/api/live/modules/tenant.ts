/**
 * Tenant workspace + platform console live adapter (TN-01..11, PL-01..09).
 *
 * Owner: Team Tenant. Fill `loaders`/`actions` below; the composition root
 * already imports this module, so no shared file needs editing.
 *
 * Source of truth: `contracts/openapi/v1.yaml` (`/tenants/{tenantSlug}/members`,
 * `/branches`, `/subscription`, `/change-log`, `/privacy/*`, `/support/*`,
 * `/platform/tenants`, `/platform/security-incidents`) and the Go handlers in
 * `internal/tenancy`, `internal/entitlements` and `internal/privacy`.
 *
 * Honesty rules applied here:
 * - a field the DTO does not carry is rendered as `—` or explained in a note;
 * - counts come from the records actually returned, never from a plan table;
 * - billing/usage/metering screens render an explicit "not metered" state
 *   instead of fabricated invoices, quotas or cost signals;
 * - a screen whose only data has no endpoint (white-label builds, platform
 *   billing, platform support queue, provider config) is left unregistered so
 *   it keeps the honest `unavailable` state.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import {
  getSession,
  initialsOf,
  mutationFailure,
  pickMembership,
  scopeFrom,
  withSession,
} from "../session";
import { dateOnly, humanize, notice, notices, tableOf } from "../shared";
import { toPortError } from "../client";
import {
  tenantApi,
  type ChangeEntryDTO,
  type PrivacyRequestDTO,
  type RetentionPoliciesDTO,
  type SecurityIncidentDTO,
  type SupportTicketDTO,
  type TenantBranchDTO,
  type TenantMemberDTO,
} from "./tenant.client";
import type {
  AuditPayload,
  BillingPayload,
  BranchRecordVM,
  BranchesPayload,
  ExportRequestVM,
  MemberStatus,
  MemberVM,
  MembersPayload,
  MetricVM,
  PlatformAccessVM,
  PlatformBillingPayload,
  PlatformIncidentVM,
  PlatformOverviewPayload,
  PlatformTenantsPayload,
  PlatformUsagePayload,
  PrivacyPayload,
  RolesPayload,
  TenantMutationResult,
  TenantOverviewPayload,
  UsagePayload,
  WhiteLabelPayload,
  WhiteLabelStatus,
} from "../../types";

const UNKNOWN = "—";

/** Fields the API cannot answer are rendered as an em dash, never as a guess. */
const dash = (value?: string | null): string => (value && value.trim().length > 0 ? value : UNKNOWN);

// ---------------------------------------------------------------------------
// Shared mappings
// ---------------------------------------------------------------------------

/** Membership states are exactly `active|invited|revoked` in the Go domain. */
const MEMBER_STATUS: Record<string, MemberStatus> = {
  active: "active",
  invited: "invited",
  revoked: "revoked",
};

function mapMember(dto: TenantMemberDTO): MemberVM {
  const name = dto.displayName || dto.email;
  return {
    id: dto.id,
    name,
    email: dto.email,
    initials: initialsOf(name),
    roleLabels: dto.role ? [humanize(dto.role)] : [],
    // GET /members does not return a branch assignment.
    branchLabels: [],
    status: MEMBER_STATUS[dto.status] ?? "expired",
    // The roster endpoint does not return a last-active timestamp.
    lastActiveAt: UNKNOWN,
    note: undefined,
  };
}

function mapBranch(dto: TenantBranchDTO): BranchRecordVM {
  const active = dto.status === "active";
  return {
    id: dto.id,
    name: dto.name,
    code: dto.code,
    status: active ? "active" : "inactive",
    // The branches endpoint returns no capacity, learner or structure counts.
    // They are never rendered; the note explains the gap.
    capacity: 0,
    learners: 0,
    departments: 0,
    groups: 0,
    timeZone: dash(dto.timeZone),
    address: dash(dto.address),
    selectable: active,
    note: "Capacity, learner count, departments and groups are not returned by GET /branches.",
  };
}

function branchTableOf(branches: BranchRecordVM[]) {
  return tableOf(
    "Branches",
    [
      { key: "branch", label: "Branch", priority: "primary" },
      { key: "code", label: "Code" },
      { key: "status", label: "Status" },
      { key: "timeZone", label: "Time zone", priority: "meta" },
    ],
    branches.map((branch) => ({
      id: branch.id,
      cells: {
        branch: { text: branch.name, sub: branch.address },
        code: { text: branch.code, kind: "mono" },
        status: {
          text: branch.status === "active" ? "Active" : "Inactive",
          kind: "badge",
          tone: branch.status === "active" ? "success" : "neutral",
        },
        timeZone: { text: branch.timeZone },
      },
    })),
    "No branches yet",
    "Create the first branch before inviting members.",
  );
}

// ---------------------------------------------------------------------------
// TN-11 — white-label request mapping
// ---------------------------------------------------------------------------

/**
 * The tenant contract uses `in_review`; the view model keeps its historical
 * `review` value. An unknown status is a contract break, never a guess.
 */
const WHITE_LABEL_STATUS: Record<string, WhiteLabelStatus> = {
  draft: "draft",
  requested: "requested",
  in_review: "review",
  approved: "approved",
  rejected: "rejected",
  withdrawn: "withdrawn",
};

/** Steps are derived from the recorded status; no build stage is ever implied. */
function whiteLabelSteps(
  status: WhiteLabelStatus,
  decisionNote: string,
): WhiteLabelPayload["steps"] {
  const stage = (
    requested: "done" | "active" | "pending" | "blocked",
    review: "done" | "active" | "pending" | "blocked",
    decision: "done" | "active" | "pending" | "blocked",
  ): WhiteLabelPayload["steps"] => [
    { id: "requested", label: "Request submitted", state: requested },
    { id: "review", label: "Platform review", state: review },
    {
      id: "decision",
      label: "Platform decision",
      state: decision,
      detail: decisionNote ? decisionNote : undefined,
    },
  ];
  switch (status) {
    case "draft":
      return stage("pending", "pending", "pending");
    case "requested":
      return stage("done", "active", "pending");
    case "review":
      return stage("done", "active", "pending");
    case "approved":
      return stage("done", "done", "done");
    case "rejected":
      return stage("done", "done", "blocked");
    default:
      return stage("pending", "pending", "pending");
  }
}

// ---------------------------------------------------------------------------
// TN-01 — workspace overview (aggregate of members, branches, change log)
// ---------------------------------------------------------------------------

function sevenDaySeries(changes: ChangeEntryDTO[]) {
  const days: string[] = [];
  const now = new Date();
  for (let offset = 6; offset >= 0; offset -= 1) {
    const day = new Date(now);
    day.setDate(now.getDate() - offset);
    days.push(day.toISOString().slice(0, 10));
  }
  const counts = new Map(days.map((day) => [day, 0]));
  for (const change of changes) {
    const day = change.createdAt.slice(0, 10);
    if (counts.has(day)) counts.set(day, (counts.get(day) ?? 0) + 1);
  }
  return days.map((day) => ({ label: day, value: counts.get(day) ?? 0 }));
}

export const loaders: ScreenLoaderMap = {
  "TN-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the workspace overview.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [members, branches, changeLog] = await Promise.all([
        tenantApi.members(membership.slug),
        tenantApi.branches(membership.slug),
        tenantApi.changeLog(membership.slug),
      ]);
      const scope = scopeFrom(session, membership);
      const branchRecords = branches.branches.map(mapBranch);
      const activeBranches = branchRecords.filter((branch) => branch.status === "active");
      const invited = members.members.filter((member) => member.status === "invited");
      const inactive = branchRecords.filter((branch) => branch.status === "inactive");
      const points = sevenDaySeries(changeLog.changes);
      const today = dateOnly(new Date().toISOString());

      const metrics: MetricVM[] = [
        {
          id: "m_members",
          label: "Workspace members",
          value: String(members.members.length),
          unit: "members",
          definition: "Membership records returned by GET /tenants/{slug}/members.",
          period: `As of ${today}`,
        },
        {
          id: "m_members_active",
          label: "Active members",
          value: String(members.members.filter((member) => member.status === "active").length),
          unit: "members",
          definition: "Memberships whose server status is active.",
          period: `As of ${today}`,
        },
        {
          id: "m_branches",
          label: "Branches",
          value: String(branchRecords.length),
          unit: "branches",
          definition: "Branch records returned by GET /tenants/{slug}/branches.",
          period: `As of ${today}`,
        },
        {
          id: "m_branches_active",
          label: "Active branches",
          value: String(activeBranches.length),
          unit: "branches",
          definition: "Branches whose server status is active.",
          period: `As of ${today}`,
        },
      ];

      const onboardingItems = [
        {
          id: "setup_branch",
          label: "Configure at least one branch",
          description: "A workspace needs one active branch before members can be enrolled.",
          state: branchRecords.length > 0 ? ("done" as const) : ("active" as const),
          href: `/t/${membership.slug}/organization/branches`,
        },
        {
          id: "setup_team",
          label: "Invite a second member",
          description: "A second administrator is recommended before launch.",
          state: members.members.length > 1 ? ("done" as const) : ("active" as const),
          href: `/t/${membership.slug}/organization/members`,
        },
      ];
      const doneItems = onboardingItems.filter((item) => item.state === "done").length;

      const payload: TenantOverviewPayload = {
        scope,
        period: {
          label: "Current records",
          from: today,
          to: today,
          timeZone: session.user.timeZone,
        },
        metrics,
        activity: {
          title: "Configuration activity",
          description:
            "Change-log entries per day for the last 7 days, counted from the most recent entries returned by GET /change-log. The API exposes no learning-activity series, so none is estimated here.",
          unit: "changes",
          kind: "bar",
          points,
          summary: `${changeLog.changes.length} recorded change${changeLog.changes.length === 1 ? "" : "s"}`,
          tableEquivalent: points.map((point) => ({ label: point.label, value: String(point.value) })),
        },
        queues: [
          {
            id: "queue_invitations",
            title: "Pending invitations",
            description: "Memberships the server reports as invited, pending acceptance.",
            emptyText: "No invitation is waiting for a response.",
            items: invited.map((member) => ({
              id: member.id,
              title: member.displayName || member.email,
              meta: `${member.email} · ${member.role ? humanize(member.role) : UNKNOWN}`,
              tone: "info" as const,
              href: `/t/${membership.slug}/organization/members`,
            })),
            href: `/t/${membership.slug}/organization/members`,
            actionLabel: "Open members",
          },
          {
            id: "queue_changes",
            title: "Recent configuration changes",
            description: "Append-only change-log rows for modules, branding, domains and subscription.",
            emptyText: "No configuration change has been recorded.",
            items: changeLog.changes.slice(0, 5).map((change) => ({
              id: change.id,
              title: humanize(change.action),
              meta: `${humanize(change.area)} · ${dash(change.target)}`,
              due: dateOnly(change.createdAt),
              tone: "neutral" as const,
              href: `/t/${membership.slug}/settings/audit`,
            })),
            href: `/t/${membership.slug}/settings/audit`,
            actionLabel: "Open audit",
          },
        ],
        onboarding: {
          visible: true,
          done: doneItems,
          total: onboardingItems.length,
          items: onboardingItems,
          note: "Derived from the branch and member records on this page; the API stores no activation checklist.",
          action: {
            label: "Manage branches",
            href: `/t/${membership.slug}/organization/branches`,
            kind: "secondary",
          },
        },
        branchTable: branchTableOf(branchRecords),
        notices: notices(
          scope.lifecycle === "trial"
            ? notice(
                "n_trial",
                "info",
                "Trial workspace",
                "This workspace is in its trial period. The billing screen shows the current subscription status returned by the API.",
              )
            : null,
          scope.lifecycle === "past_due"
            ? notice(
                "n_past_due",
                "warning",
                "Subscription past due",
                "The API reports this subscription as past due. Invoice detail is not exposed by this build.",
              )
            : null,
          inactive.length > 0
            ? notice(
                "n_inactive",
                "neutral",
                `${inactive.length} inactive branch${inactive.length === 1 ? "" : "es"}`,
                "Inactive branches keep their records and accept no new enrollment.",
              )
            : null,
        ),
      };
      return payload satisfies ScreenPayloads["TN-01"];
    }, "The workspace overview could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-02 — branches
  // -------------------------------------------------------------------------
  "TN-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load branches.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await tenantApi.branches(membership.slug);
      const scope = scopeFrom(session, membership);
      const branches = dto.branches.map(mapBranch);
      const active = branches.filter((branch) => branch.status === "active");
      const inactive = branches.filter((branch) => branch.status === "inactive");

      const payload: BranchesPayload = {
        scope,
        branches,
        table: branchTableOf(branches),
        departments: [],
        warnings: notices(
          inactive.length > 0
            ? notice(
                "w_inactive",
                "warning",
                "Inactive branches are read-only",
                "An inactive branch keeps its history and reports, accepts no new learners and is hidden from the branch switcher.",
              )
            : null,
          notice(
            "w_structure",
            "info",
            "Departments and groups are not exposed",
            "This build has no department or group projection; the mapping card is empty rather than filled with a guess.",
          ),
        ),
        limits: {
          // The API does not return the plan's branch limit.
          maxBranches: 0,
          used: active.length,
          note: "The plan branch limit is not returned by the API; the active-branch count is live.",
        },
        createDisabledReason: scope.grants.organization
          ? undefined
          : "Creating a branch requires organization administration.",
        mappingDisabledReason:
          "Departments and groups have no API endpoint yet, so no mapping can be edited here.",
        note: "Branch records are live from GET /branches. Capacity and structure counts are not part of this API and are shown as —.",
      };
      return payload satisfies ScreenPayloads["TN-02"];
    }, "Branches could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-03 — members
  // -------------------------------------------------------------------------
  "TN-03": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load members.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await tenantApi.members(membership.slug);
      const scope = scopeFrom(session, membership);
      const members = dto.members.map(mapMember);

      const roles = new Map<string, string>();
      for (const member of dto.members) {
        if (member.role) roles.set(member.role, humanize(member.role));
      }
      const revoked = members.filter((member) => member.status === "revoked");

      const payload: MembersPayload = {
        scope,
        members,
        filters: {
          roles: [...roles].map(([value, label]) => ({ value, label })),
          // The roster endpoint returns no branch assignment, so a branch filter
          // would silently match nobody.
          branches: [],
          statuses: [
            { value: "active", label: "Active" },
            { value: "invited", label: "Invited" },
            { value: "suspended", label: "Suspended" },
            { value: "expired", label: "Expired invitation" },
            { value: "revoked", label: "Revoked" },
          ],
        },
        // Roles the reviewed contract accepts for POST /invites. The server
        // still rejects anything above the caller's delegation ceiling.
        inviteRoles: [
          { value: "admin", label: "Administrator", scope: "Workspace-wide", note: "Owner-only controls stay reserved; the server enforces the ceiling." },
          { value: "branch_admin", label: "Branch administrator", scope: "Workspace-wide", note: "The invitation endpoint accepts no branch scope." },
          { value: "instructor", label: "Instructor", scope: "Assigned offerings", note: "Authoring, grading and live sessions." },
          { value: "evaluator", label: "Evaluator", scope: "Assigned assessments", note: "Review and grade within an explicit grant." },
          { value: "learner", label: "Learner", scope: "Enrolled offerings", note: "Learning access only." },
          { value: "guardian", label: "Guardian", scope: "Verified linked child", note: "Only the linked child's data." },
          { value: "finance", label: "Finance", scope: "Workspace-wide", note: "Billing read only." },
          { value: "supervisor", label: "Supervisor", scope: "Assigned team", note: "Team oversight." },
          { value: "moderator", label: "Moderator", scope: "Assigned community", note: "Community moderation." },
        ],
        inviteAllBranches: true,
        csvPreview: {
          fileName: "",
          columns: [],
          rows: [],
          issues: [],
          summary: { valid: 0, warnings: 0, errors: 0 },
        },
        notices: notices(
          notice(
            "mn_scope",
            "info",
            "Scoped administration",
            "Roles and member records are shown only for this workspace. Removing a membership never deletes the person's global account.",
          ),
          notice(
            "mn_branch",
            "info",
            "Branch assignment is not exposed",
            "GET /members returns no branch per member, so the branch column and filter are empty instead of guessing.",
          ),
          revoked.length > 0
            ? notice(
                "mn_revoked",
                "warning",
                `${revoked.length} revoked membership${revoked.length === 1 ? "" : "s"}`,
                "The API reports these memberships as revoked. They keep their records and cannot sign in; a revoked membership is not the same as a suspension.",
              )
            : null,
        ),
        inviteDisabledReason: scope.grants.organization
          ? undefined
          : "Inviting members requires organization administration.",
        importDisabledReason:
          "CSV preview is not wired in this build: no file is parsed in the browser, so the preview is empty and no row is sent. POST /members/import accepts parsed rows and reports each one.",
        suspendDisabledReason: "Suspending a member has no API endpoint yet.",
        note: "Roles and status come from GET /members. The endpoint returns no branch assignment or last-active time, so both are shown as —.",
      };
      return payload satisfies ScreenPayloads["TN-03"];
    }, "Members could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-04 — roles (member counts live; grant matrix is not exposed)
  // -------------------------------------------------------------------------
  "TN-04": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load roles.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [membersDto, branchesDto] = await Promise.all([
        tenantApi.members(membership.slug),
        tenantApi.branches(membership.slug),
      ]);
      const scope = scopeFrom(session, membership);

      const counts = new Map<string, number>();
      for (const member of membersDto.members) {
        if (!member.role) continue;
        counts.set(member.role, (counts.get(member.role) ?? 0) + 1);
      }
      const roles = [...counts.entries()].map(([role, count]) => ({
        id: role,
        name: humanize(role),
        summary: "Role description is not exposed by the API.",
        system: false,
        members: count,
        scopeLabel: UNKNOWN,
        branchLabels: [] as string[],
        grantSummary: "Grants are evaluated by the server and are not exposed by this API.",
        highRisk: false,
      }));

      const payload: RolesPayload = {
        scope,
        roles,
        matrix: {
          columns: roles.map((role) => ({ id: role.id, label: role.name })),
          // No endpoint returns role grants; an empty matrix is honest.
          areas: [],
          legend: [
            { level: "full", label: "Full" },
            { level: "scoped", label: "Scoped / read-only" },
            { level: "none", label: "No grant" },
          ],
        },
        branchGrants: tableOf(
          "Role grants by branch",
          [
            { key: "branch", label: "Branch", priority: "primary" },
            { key: "code", label: "Code" },
            { key: "grant", label: "Role grant" },
          ],
          branchesDto.branches.map((branch) => ({
            id: branch.id,
            cells: {
              branch: { text: branch.name },
              code: { text: branch.code, kind: "mono" },
              grant: { text: UNKNOWN },
            },
          })),
          "No branch grants returned",
          "The API returns branches but no member-to-branch grant records.",
        ),
        highRisk: {
          roleId: "owner",
          title: "High-risk role change",
          description:
            "Changing the owner grant or transferring ownership affects billing, data export and workspace recovery.",
          requirements: [
            "The server requires re-authentication and an audited transaction.",
            "A role or ownership-change endpoint does not exist in this build.",
            "Never share a password or verification code to complete a role change.",
          ],
          confirmLabel: "Unavailable",
          recipientEmail: "",
          disabledReason: "Role and ownership changes have no API endpoint; nothing can be changed from this screen.",
          warning: "This page previews role membership only. The Go API remains the only authority for grants.",
        },
        disclaimer:
          "Role names and member counts come from GET /members. The API exposes no permission matrix, so no grant level is displayed rather than guessed.",
      };
      return payload satisfies ScreenPayloads["TN-04"];
    }, "Roles could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-07 — subscription (plan, status, trial; no invoices or pricing)
  // -------------------------------------------------------------------------
  "TN-07": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the subscription.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await tenantApi.subscription(membership.slug);
      const scope = scopeFrom(session, membership);
      const subscription = dto.subscription;

      const payload: BillingPayload = {
        scope,
        subscription: {
          planName: membership.planName || "No plan assigned",
          status: scope.lifecycle,
          statusLabel: subscription ? humanize(subscription.status) : "No subscription record",
          renewalAt: UNKNOWN,
          trialEndsAt: subscription?.trialEndsAt ? dateOnly(subscription.trialEndsAt) : undefined,
          seats: UNKNOWN,
          billingContact: UNKNOWN,
          currency: UNKNOWN,
          note: "GET /subscription returns the plan version id, status and trial end only; renewal date, seats, contact and currency are not exposed.",
        },
        invoices: [],
        invoiceTable: tableOf(
          "SaaS invoices",
          [
            { key: "invoice", label: "Invoice", priority: "primary" },
            { key: "period", label: "Period" },
            { key: "amount", label: "Amount", align: "end" },
            { key: "status", label: "Status" },
          ],
          [],
          "No invoice source",
          "This build exposes no invoice or payment-record endpoint, so no invoice is listed or estimated.",
        ),
        plans: [],
        commerce: {
          enabled: membership.modules.includes("commerce"),
          title: "Course commerce",
          description: membership.modules.includes("commerce")
            ? "Course sales keep their own ledger, permissions and order numbering."
            : "Course sales are not enabled for this workspace.",
          note: "Commerce figures are not part of the subscription endpoint and are not shown here.",
          metrics: [],
          actionLabel: membership.modules.includes("commerce") ? "Open commerce" : "Open module catalog",
        },
        changeDisabledReason:
          "A plan change requires a verified quote or payment and a server-side entitlement recalculation; no such endpoint exists in this build.",
        payDisabledReason:
          "No payment provider is connected and no invoice endpoint exists; the UI never marks an invoice paid.",
        note: "Amounts are never estimated: the API returns no price, invoice or payment data for this tenant yet.",
      };
      return payload satisfies ScreenPayloads["TN-07"];
    }, "The subscription could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-08 — usage (no metering endpoint)
  // -------------------------------------------------------------------------
  "TN-08": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load usage.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const payload: UsagePayload = {
        scope: scopeFrom(session, membership),
        period: { label: "Usage metering", resetAt: UNKNOWN, timeZone: session.user.timeZone },
        quotas: [],
        addOns: [],
        liveCapacity: [],
        notes: [
          "This build has no usage or metering endpoint, so no quota counter is displayed rather than showing a zero.",
          "Quota definitions, reset dates and overage policy belong to the server; nothing is estimated in the UI.",
          "AI, live and storage metering remain unconnected until the metering work package lands.",
        ],
        overageDisabledReason:
          "Overage purchase needs a verified payment method and an approved plan policy; no usage endpoint exists in this build.",
        purchaseDisabledReason: "Add-on purchase needs a verified payment provider; not connected in this build.",
      };
      return payload satisfies ScreenPayloads["TN-08"];
    }, "Usage could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-09 — privacy: retention windows and export requests are live
  // -------------------------------------------------------------------------
  "TN-09": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the privacy record.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [requests, retention]: [PrivacyRequestDTO[], RetentionPoliciesDTO] = await Promise.all([
        tenantApi.privacyRequests(membership.slug),
        tenantApi.retentionPolicies(membership.slug),
      ]);
      const scope = scopeFrom(session, membership);

      const exportRequests: ExportRequestVM[] = requests
        .filter((request) => request.kind === "export")
        .map((request) => ({
          id: request.id,
          scope: humanize(request.kind),
          requestedBy: request.requestedBy,
          requestedAt: dateOnly(request.createdAt),
          status:
            request.state === "completed"
              ? "ready"
              : request.state === "rejected"
                ? "denied"
                : request.state === "requested" || request.state === "verifying"
                  ? "queued"
                  : "processing",
          statusLabel: humanize(request.state),
          expiresAt: undefined,
          note: request.note || undefined,
        }));

      const retentionRows = Object.entries(retention).map(([category, days]) => ({
        id: category,
        category: RETENTION_CATEGORY[category] ?? humanize(category),
        period: `${days} days`,
        basis: "Retention window returned by the server for this workspace.",
        note: undefined,
      }));

      const otherRequests = requests.filter((request) => request.kind !== "export");

      const payload: PrivacyPayload = {
        scope,
        consent: {
          title: "Tenant consent policy",
          summary:
            "The API exposes no consent-policy record in this build, so no lawful basis, age threshold or default is displayed.",
          fields: [],
          lastReviewedAt: UNKNOWN,
          saveDisabledReason: "Saving a consent policy requires a dedicated endpoint; none exists in this build.",
        },
        guardian: {
          title: "Guardian and minor policy",
          summary: "The API exposes no guardian-policy record; nothing is inferred from the tenant preset.",
          fields: [],
        },
        retention: {
          title: "Retention and deletion",
          explanation:
            "Effective retention windows per data category, as returned by GET /privacy/retention-policies. Legal hold can pause a deletion.",
          rows: retentionRows,
        },
        exportRequests,
        exportTable: tableOf(
          "Tenant export requests",
          [
            { key: "id", label: "Request", priority: "primary" },
            { key: "scope", label: "Kind" },
            { key: "requested", label: "Requested by" },
            { key: "status", label: "Status" },
            { key: "requestedAt", label: "Requested", priority: "meta" },
          ],
          exportRequests.map((request) => ({
            id: request.id,
            cells: {
              id: { text: request.id, sub: request.note },
              scope: { text: request.scope },
              requested: { text: request.requestedBy },
              status: {
                text: request.statusLabel,
                kind: "badge",
                tone:
                  request.status === "ready"
                    ? "success"
                    : request.status === "denied"
                      ? "danger"
                      : request.status === "queued" || request.status === "processing"
                        ? "info"
                        : "neutral",
              },
              requestedAt: { text: request.requestedAt },
            },
          })),
          "No export requests",
          "No data-subject export request has been recorded for this workspace.",
        ),
        requestDisabledReason: scope.grants.privacy
          ? "A tenant export request needs a subject user id and the verification workflow (POST /privacy/requests); it cannot be created from this panel."
          : "Export requests require organization administration.",
        notes: [
          "Requests are tenant-scoped: a deletion never crosses tenants and legal hold can block it.",
          "Only export requests are listed in the table; delete, rectify and guardian-change requests stay in the privacy workflow.",
          otherRequests.length > 0
            ? `${otherRequests.length} non-export request${otherRequests.length === 1 ? "" : "s"} recorded for this workspace are not shown here.`
            : "No delete, rectify or guardian-change request is recorded.",
          "Requester and subject identifiers are shown exactly as the API returns them; names are not exposed.",
        ],
      };
      return payload satisfies ScreenPayloads["TN-09"];
    }, "The privacy record could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-10 — audit trail, support tickets and owner transfer
  // -------------------------------------------------------------------------
  "TN-10": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the audit trail.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [changeLog, tickets, membersDto] = await Promise.all([
        tenantApi.changeLog(membership.slug),
        tenantApi.supportTickets(membership.slug),
        tenantApi.members(membership.slug),
      ]);
      const scope = scopeFrom(session, membership);

      const changeEvents = changeLog.changes.map((change) => ({
        id: change.id,
        // The change-log DTO carries no actor.
        actor: UNKNOWN,
        action: humanize(change.action),
        target: dash(change.target),
        at: change.createdAt,
        reason: change.reason || undefined,
        scope: humanize(change.area),
      }));
      const ticketEvents = tickets.map((ticket) => ({
        id: `ticket_${ticket.id}`,
        actor: UNKNOWN,
        action: `Support case ${humanize(ticket.state)}`,
        target: ticket.subject,
        at: ticket.updatedAt,
        reason: undefined,
        scope: "Support",
      }));
      const owner = membersDto.members.find((member) => member.role === "owner");
      const candidates = membersDto.members
        .filter((member) => member.role === "admin" && member.id !== owner?.id)
        .map((member) => ({
          id: member.id,
          name: member.displayName || member.email,
          email: member.email,
          role: humanize(member.role),
        }));
      const areas = [...new Set(changeLog.changes.map((change) => change.area))];

      const payload: AuditPayload = {
        scope,
        events: [...changeEvents, ...ticketEvents],
        filterOptions: [
          { value: "all", label: "All events" },
          ...areas.map((area) => ({ value: area, label: humanize(area) })),
        ],
        supportAccess: {
          caseOptions: tickets.map((ticket: SupportTicketDTO) => ({
            id: ticket.id,
            label: `${ticket.id.slice(0, 8)} · ${humanize(ticket.state)}`,
            subject: ticket.subject,
            // The ticket DTO exposes no severity.
            severity: UNKNOWN,
          })),
          scopeOptions: [],
          durationOptions: [],
          policy:
            "Scoped support access has no API endpoint in this build. The tenant can read the support queue but cannot request or grant access from this screen.",
          confirmDisabledReason: "No support-access endpoint exists; nothing can be requested here.",
        },
        ownerTransfer: {
          currentOwner: owner ? owner.displayName || owner.email : UNKNOWN,
          candidates,
          requirements: [
            "Owner transfer requires re-authentication, recipient acceptance and an audited server transaction.",
            "No ownership-transfer endpoint exists in this build.",
            "Never complete an ownership change over a shared device.",
          ],
          steps: [
            { label: "Select a recipient", state: "pending" },
            { label: "Re-authenticate", state: "pending" },
            { label: "Recipient accepts", state: "pending" },
            { label: "Audit record written", state: "pending" },
          ],
          confirmDisabledReason: "Ownership transfer has no API endpoint; nothing can be started from this screen.",
          warning: "Ownership transfer changes billing and export authority. Never share a password or verification code.",
        },
        notes: [
          "Audit rows come from GET /change-log (module, branding, domain, subscription) and GET /support/tickets.",
          "The change-log DTO carries no actor identity, so the actor column shows —.",
          "Audit rows are append-only server records; the UI never edits or deletes them.",
        ],
      };
      return payload satisfies ScreenPayloads["TN-10"];
    }, "The audit trail could not be loaded."),

  // -------------------------------------------------------------------------
  // TN-11 — white-label request (request record only; no build pipeline)
  // -------------------------------------------------------------------------
  "TN-11": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the white-label request.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const dto = await tenantApi.whiteLabel(membership.slug);
      const scope = scopeFrom(session, membership);
      const request = dto.request;
      let status: WhiteLabelStatus = "draft";
      if (request) {
        const mapped = WHITE_LABEL_STATUS[request.status];
        if (!mapped) {
          throw new PortError(
            "unavailable",
            `The API returned an unrecognised white-label status (${request.status}); this screen will not guess what it means.`,
            { retryable: false },
          );
        }
        status = mapped;
      }
      const statusLabel = request ? dash(request.statusLabel) : "No request submitted";
      const steps = whiteLabelSteps(status, request?.decisionNote ?? "");

      const payload: WhiteLabelPayload = {
        scope,
        request: {
          // The API returns null until a submission exists; the screen renders
          // that as a draft state with no id rather than inventing a record.
          id: request ? request.id : UNKNOWN,
          packageName: request ? dash(request.packageName) : UNKNOWN,
          status,
          statusLabel,
          submittedAt: request?.submittedAt ? dateOnly(request.submittedAt) : UNKNOWN,
          updatedAt: request ? dateOnly(request.updatedAt) : UNKNOWN,
          owner: request ? dash(request.submittedBy) : UNKNOWN,
        },
        steps,
        config: {
          appName: request ? dash(request.appName) : UNKNOWN,
          bundleId: request ? dash(request.bundleId) : UNKNOWN,
          domain: request?.domain ? request.domain : UNKNOWN,
          themeAccent: request?.themeAccent ?? null,
          icon: {
            label: "App icon",
            value: request?.iconRef ? request.iconRef : UNKNOWN,
            status: request?.iconRef ? "received" : "pending",
            note:
              "The icon reference is stored with the request. Upload validation and maskable variants need the media pipeline.",
          },
          storeMetadata: [
            {
              label: "Store metadata",
              value: "Not collected: this build has no store-metadata endpoint. Store review happens outside Dexotic.",
              state: "pending",
            },
          ],
          fieldsDisabledReason:
            "Configuration is read-only: no white-label configuration endpoint exists in this build, so a submitted request keeps the values it was created with.",
        },
        // No build, signing or store queue exists; an empty queue is the truth.
        queue: [],
        approval: {
          note: request
            ? `Recorded request state: ${statusLabel}. Entitlement review and any decision belong to the platform operator.`
            : "No white-label request has been submitted for this workspace.",
          disclaimer:
            "Store approval is not promised. Review timelines, policy decisions and outcomes belong to Apple and Google, not to Dexotic.",
          storePolicyNote:
            "Each store validates its own metadata, privacy answers and purchase policy. A successful build is not an approval.",
        },
        // The screen has no request form wired to the endpoint, so the button
        // stays disabled with the server's own reason instead of pretending.
        requestDisabledReason: dto.submitAllowed
          ? "Submitting from this screen is not wired in this build. The reviewed API records a request; this form does not send one."
          : dash(dto.submitBlockedReason) || "A new request cannot be submitted in the current state.",
        configDisabledReason:
          "No white-label configuration endpoint exists in this build; values come from the recorded request.",
        limitations: [
          "No store credentials, signing service or build pipeline is connected; this screen records a request only.",
          "No tenant-specific fork is created: eligible screens share one codebase and the same backend contracts.",
          "Universal web and mobile access remain available if a store rejects a package.",
        ],
      };
      return payload satisfies ScreenPayloads["TN-11"];
    }, "The white-label request could not be loaded."),

  // -------------------------------------------------------------------------
  // PL-01 — platform overview (tenant refs + security incidents only)
  // -------------------------------------------------------------------------
  "PL-01": () =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the platform overview.", { retryable: false });
      }
      const [tenantsDto, incidents] = await Promise.all([
        tenantApi.platformTenants(),
        tenantApi.platformIncidents(),
      ]);
      const open = incidents.filter((incident) => incident.state === "open");
      const contained = incidents.filter((incident) => incident.state === "contained");
      const resolved = incidents.filter((incident) => incident.state === "resolved");

      const payload: PlatformOverviewPayload = {
        access: platformOperatorAccess(),
        asOf: new Date().toISOString(),
        metrics: [
          {
            id: "pm_tenants",
            label: "Tenants",
            value: String(tenantsDto.tenants.length),
            unit: "tenants",
            definition: "Tenant references returned by GET /platform/tenants.",
          },
          {
            id: "pm_incidents_open",
            label: "Open security incidents",
            value: String(open.length),
            unit: "incidents",
            definition: "Incidents whose server state is open.",
          },
          {
            id: "pm_incidents_contained",
            label: "Contained incidents",
            value: String(contained.length),
            unit: "incidents",
            definition: "Incidents whose server state is contained.",
          },
          {
            id: "pm_incidents_resolved",
            label: "Resolved incidents",
            value: String(resolved.length),
            unit: "incidents",
            definition: "Incidents whose server state is resolved.",
          },
        ],
        // No lifecycle, service-health or usage projection exists.
        lifecycleSummary: [],
        alerts: [...open, ...contained].map((incident) => ({
          id: incident.id,
          title: incident.title,
          meta: `${humanize(incident.severity)} severity · ${humanize(incident.state)} · ${dash(incident.summary)}`,
          due: dateOnly(incident.createdAt),
          tone: incidentSeverity(incident.severity) === "critical" ? ("danger" as const) : ("warning" as const),
        })),
        services: [],
        tenants: [],
        tenantTable: tableOf(
          "Tenants",
          [
            { key: "name", label: "Tenant", priority: "primary" },
            { key: "slug", label: "Slug" },
            { key: "lifecycle", label: "Lifecycle" },
            { key: "plan", label: "Plan" },
          ],
          tenantsDto.tenants.map((tenant) => ({
            id: tenant.ID,
            cells: {
              name: { text: tenant.Name },
              slug: { text: tenant.Slug, kind: "mono" },
              lifecycle: { text: UNKNOWN },
              plan: { text: UNKNOWN },
            },
          })),
          "No tenants returned",
          "GET /platform/tenants returned no tenant reference.",
        ),
        notes: [
          "GET /platform/tenants returns only the tenant id, name and slug; lifecycle, plan, owner, seats, MRR and usage are not exposed, so no lifecycle summary is computed.",
          "No platform service-health endpoint exists; the health card is empty rather than estimated.",
          "Security incidents are read from GET /platform/security-incidents; tenant-private content is never shown.",
        ],
      };
      return payload satisfies ScreenPayloads["PL-01"];
    }, "The platform overview could not be loaded."),

  // -------------------------------------------------------------------------
  // PL-02 — platform tenants (safe refs only)
  // -------------------------------------------------------------------------
  "PL-02": () =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load platform tenants.", { retryable: false });
      }
      const dto = await tenantApi.platformTenants();
      const payload: PlatformTenantsPayload = {
        access: platformOperatorAccess(),
        asOf: new Date().toISOString(),
        // PlatformTenantVM needs lifecycle, plan, owner and usage; the endpoint
        // returns none of them, so no tenant VM is fabricated.
        tenants: [],
        table: tableOf(
          "Tenants",
          [
            { key: "name", label: "Tenant", priority: "primary" },
            { key: "slug", label: "Slug" },
            { key: "id", label: "Tenant id", priority: "meta" },
            { key: "lifecycle", label: "Lifecycle" },
            { key: "plan", label: "Plan" },
            { key: "owner", label: "Owner" },
          ],
          dto.tenants.map((tenant) => ({
            id: tenant.ID,
            cells: {
              name: { text: tenant.Name },
              slug: { text: tenant.Slug, kind: "mono" },
              id: { text: tenant.ID, kind: "mono" },
              lifecycle: { text: UNKNOWN },
              plan: { text: UNKNOWN },
              owner: { text: UNKNOWN },
            },
          })),
          "No tenants returned",
          "GET /platform/tenants returned no tenant reference.",
        ),
        filters: {
          lifecycles: [{ value: "all", label: "All lifecycles" }],
          presets: [{ value: "all", label: "All presets" }],
        },
        detail: null,
        lifecycle: {
          suspendRequirements: [],
          suspendConsequences: [],
          resumeConsequences: [],
          reauthNote:
            "No tenant lifecycle endpoint exists in this build. The Go API remains the authority; nothing is executed from the console.",
          suspendDisabledReason: "No lifecycle endpoint exists; suspend is unavailable.",
          resumeDisabledReason: "No lifecycle endpoint exists; resume is unavailable.",
        },
        supportAccess: {
          caseOptions: [],
          scopeOptions: [],
          expiryOptions: [],
          policy:
            "A support grant has no platform endpoint in this build. The tenant ticket queue is read through its own tenant scope.",
          grants: [],
          requestDisabledReason: "No support-grant endpoint exists.",
          approvalDisabledReason: "No support-grant approval endpoint exists.",
        },
        notes: [
          "GET /platform/tenants returns only id, name and slug. Lifecycle, plan, owner, seats and usage are not exposed, so those columns show —.",
          "The filters list only “all” because the API returns no lifecycle or preset per tenant.",
          "Owner email is never unmasked here: the platform console has no support grant in this build.",
        ],
      };
      return payload satisfies ScreenPayloads["PL-02"];
    }, "Platform tenants could not be loaded."),

  // -------------------------------------------------------------------------
  // PL-05 — platform billing (no reconciliation endpoint)
  // -------------------------------------------------------------------------
  "PL-05": () =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load platform billing.", { retryable: false });
      }
      const payload: PlatformBillingPayload = {
        access: platformOperatorAccess(),
        asOf: new Date().toISOString(),
        metrics: [],
        rows: [],
        table: tableOf(
          "Platform subscription reconciliation",
          [
            { key: "invoice", label: "Invoice", priority: "primary" },
            { key: "tenant", label: "Tenant" },
            { key: "amount", label: "Amount", align: "end" },
            { key: "status", label: "Status" },
          ],
          [],
          "No reconciliation source",
          "This build has no platform invoice or reconciliation endpoint, so no invoice row is listed or estimated.",
        ),
        // Every count below is the count of an empty ledger, not a billing fact.
        summary: { pending: 0, verified: 0, failed: 0, refunded: 0 },
        currencyNote:
          "No provider ledger is connected: the counts above are the size of an empty list, not a statement of pending or paid invoices.",
        ledger: {
          title: "Subscription ledger",
          description: "Platform subscription invoices are separate from tenant course commerce.",
          points: [
            "A row is reconciled only against a verified provider reference.",
            "Refunds, failures and disputes stay visible instead of disappearing.",
            "No payment instrument is ever stored or displayed in the console.",
          ],
        },
        disputeNotes: [],
        cardNote: "No card or payment instrument is returned by the API and none is displayed.",
        exportDisabledReason: "Reconciliation export has no endpoint in this build.",
        notes: [
          "GET /platform/billing does not exist. This screen renders an explicit empty ledger instead of inventing invoices or counters.",
          "Plan prices and versions live on the platform plan catalogue (PL-03), not here.",
        ],
      };
      return payload satisfies ScreenPayloads["PL-05"];
    }, "Platform billing could not be loaded."),

  // -------------------------------------------------------------------------
  // PL-06 — platform usage: health incidents live, metering and cost not
  // -------------------------------------------------------------------------
  "PL-06": () =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load platform usage.", { retryable: false });
      }
      const incidents = await tenantApi.platformIncidents();
      const payload: PlatformUsagePayload = {
        access: platformOperatorAccess(),
        asOf: new Date().toISOString(),
        usage: [],
        usageTable: tableOf(
          "Usage by tenant",
          [
            { key: "tenant", label: "Tenant", priority: "primary" },
            { key: "learners", label: "Learners", align: "end" },
            { key: "storage", label: "Storage", align: "end" },
            { key: "ai", label: "AI messages", align: "end" },
          ],
          [],
          "No metering source",
          "No per-tenant usage endpoint exists in this build, so no learners, storage or AI counter is displayed.",
        ),
        chart: {
          title: "Platform usage",
          description:
            "No metering series is exposed by the API. The chart is intentionally blank rather than an estimated line.",
          unit: "units",
          kind: "line",
          points: [],
          tableEquivalent: [],
        },
        health: {
          services: [],
          incidents: incidents.map(mapIncident),
          costSignals: [],
          costNote:
            "No provider usage feed is connected, so no cost estimate is shown. An estimate would never replace a verified invoice.",
        },
        nullNote:
          "Null means not reported. This build reports no usage counter at all, so nothing is rendered as zero.",
        overQuotaNote:
          "Over-quota policy belongs to the server plan configuration; no over-quota state can be computed without a metering source.",
        notes: [
          "Security incidents are live from GET /platform/security-incidents.",
          "There is no service-health or per-tenant usage endpoint; both cards stay empty rather than estimated.",
        ],
      };
      return payload satisfies ScreenPayloads["PL-06"];
    }, "Platform usage could not be loaded."),
};

// ---------------------------------------------------------------------------
// Helpers used above (declared after use is fine for hoisted functions)
// ---------------------------------------------------------------------------

const RETENTION_CATEGORY: Record<string, string> = {
  ai_chat: "AI chat transcripts",
  recording: "Recorded live sessions",
  export_artifact: "Export files",
  audit: "Tenant audit events",
};

/**
 * The API gates the platform console by operator email allowlist and returns no
 * platform role model (ADR-004). Every write grant stays disabled: the console
 * fails closed instead of assuming administrator rights.
 */
function platformOperatorAccess(): PlatformAccessVM {
  return {
    role: "support",
    roleLabel: "Platform operator (allowlist)",
    grants: {
      tenantLifecycle: false,
      planPublish: false,
      whiteLabelBuild: false,
      providerVerify: false,
      supportCaseWrite: false,
      supportApproval: false,
    },
    readOnlyReason:
      "The API returns no platform role or grant model, so this console presents read-only operator access. Every action is decided by the Go API.",
  };
}

function incidentSeverity(severity: string): PlatformIncidentVM["severity"] {
  if (severity === "critical") return "critical";
  if (severity === "high" || severity === "medium") return "major";
  return "minor";
}

function mapIncident(incident: SecurityIncidentDTO): PlatformIncidentVM {
  return {
    id: incident.id,
    // The incident DTO has a title, not a service name.
    service: incident.title,
    severity: incidentSeverity(incident.severity),
    severityLabel: humanize(incident.severity),
    startedAt: incident.createdAt,
    // updatedAt is the transition time; it is used only when the state is resolved.
    resolvedAt: incident.state === "resolved" ? incident.updatedAt : null,
    scope: incident.tenantId ? "A single tenant" : "Platform-wide",
    summary: dash(incident.summary),
  };
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

/**
 * `mutationFailure` speaks the learning vocabulary (which also allows
 * published/issued/revoked). The tenant action port only accepts
 * saved|queued|recorded|validation_error|blocked, so narrow it here.
 */
function tenantFailure(error: unknown, expiredMessage: string): TenantMutationResult | null {
  const failure = mutationFailure(error, expiredMessage);
  if (!failure) return null;
  if (failure.status === "validation_error" || failure.status === "blocked") return failure;
  return { status: "blocked", message: failure.message };
}

export const actions: Partial<ActionPort> = {
  /**
   * POST /tenants/{slug}/branches. The handler accepts code, name, timeZone and
   * address only (unknown fields are rejected), and there is no branch update
   * endpoint — an edit is reported instead of silently creating a duplicate.
   */
  saveBranch: async (input) => {
    try {
      const session = await getSession();
      if (!session) {
        return { status: "blocked", message: "Your session expired; sign in again." };
      }
      if (input.id) {
        return {
          status: "blocked",
          message:
            "Editing an existing branch has no API endpoint in this build. Create a new branch instead; nothing was saved.",
        };
      }
      const membership = pickMembership(session);
      const result = await tenantApi.createBranch(membership.slug, {
        code: input.code,
        name: input.name,
        timeZone: input.timeZone,
        address: "",
      });
      return {
        status: "saved",
        message: `${result.branch.name} (${result.branch.code}) was created.`,
        requestId: result.branch.id,
      };
    } catch (error) {
      const failure = tenantFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "The branch could not be saved.");
    }
  },

  /**
   * POST /tenants/{slug}/privacy/requests with kind=export for the signed-in
   * user. This is the server's data-subject export workflow, so the message
   * states the exact scope and the state it starts in.
   */
  requestAccountExport: async () => {
    try {
      const session = await getSession();
      if (!session) {
        return { status: "error", message: "Your session expired; sign in again." };
      }
      const membership = pickMembership(session);
      const created = await tenantApi.createPrivacyRequest(membership.slug, {
        kind: "export",
        subjectUserId: session.user.id,
        idempotencyKey: `account-export-${session.user.id}-${Date.now()}`,
        note: "Requested from the account screen.",
      });
      return {
        status: "queued",
        message: `Export request recorded for ${membership.tenantName}. It stays "${created.state}" until the tenant privacy workflow verifies and executes it.`,
      };
    } catch (error) {
      const failure = mutationFailure(error, "Your session expired; sign in again.");
      if (failure) return { status: "error", message: failure.message };
      throw toPortError(error, "The export request could not be created.");
    }
  },

  /**
   * POST /tenants/{slug}/members/import — one invitation per valid CSV row with
   * a per-row report. The action refuses to post row counts: without parsed rows
   * the server would record nothing, so that is reported instead of faked.
   */
  importMembers: async (input) => {
    try {
      const session = await getSession();
      if (!session) {
        return { status: "blocked", message: "Your session expired; sign in again." };
      }
      const rows = (input.rows ?? []).map((row) => ({
        name: row.name?.trim() ? row.name.trim() : undefined,
        email: row.email,
        role: row.role,
        branch: row.branch?.trim() ? row.branch.trim() : undefined,
      }));
      if (rows.length === 0) {
        return {
          status: "validation_error",
          message:
            "No CSV rows reached the server: this build does not parse the file, so the preview is empty. Nothing was imported.",
          fields: ["file"],
        };
      }
      const membership = pickMembership(session);
      const result = await tenantApi.importMembers(membership.slug, {
        fileName: input.fileName || "members.csv",
        rows,
      });
      const { created, skipped, failed, total } = result.summary;
      const detail = result.results
        .filter((row) => row.status !== "created")
        .slice(0, 3)
        .map((row) => `row ${row.row} (${row.email || "no email"}): ${row.message}`)
        .join("; ");
      const message =
        `${created} of ${total} row${total === 1 ? "" : "s"} recorded as pending invitations, ` +
        `${skipped} skipped, ${failed} failed.` +
        (detail ? ` ${detail}.` : "") +
        " No email was sent: the mail provider is not connected.";
      if (created === 0) {
        return { status: "validation_error", message, fields: [] };
      }
      return { status: "queued", message };
    } catch (error) {
      const failure = tenantFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "The member import could not be completed.");
    }
  },
};
