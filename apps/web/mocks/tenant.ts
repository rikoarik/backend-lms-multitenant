/**
 * SYNTHETIC_FE02_FIXTURE
 *
 * Deterministic tenant-workspace fixtures for the authorized local demo only. Every branch,
 * member, invoice, quota, policy, module and audit event below is invented. This module is
 * reachable only through the demo runtime and must never be presented as real data.
 */
import type {
  AddOnVM,
  AuditPayload,
  BillingPayload,
  BranchRecordVM,
  BranchesPayload,
  BrandingPayload,
  ChartPointVM,
  ChecklistItemVM,
  ColumnVM,
  CsvPreviewVM,
  DepartmentMappingVM,
  ExportRequestVM,
  InvoiceVM,
  MemberStatus,
  MemberVM,
  MembersPayload,
  ModuleVM,
  ModulesPayload,
  NoticeVM,
  PermissionAreaVM,
  PlanChangeVM,
  PolicyFieldVM,
  PrivacyPayload,
  QueueItemVM,
  QuotaVM,
  RoleCardVM,
  RoleKey,
  RolesPayload,
  TableVM,
  TenantOverviewPayload,
  TenantScopeVM,
  TimelineEventVM,
  UsagePayload,
  WhiteLabelPayload,
  WhiteLabelStatus,
} from "@/lib/api/types";
import { CHECKLIST_ITEMS, DEMO_NOW, type TenantSeed } from "./fixtures";

export const TENANT_FIXTURE_MARKER = "SYNTHETIC_FE02_FIXTURE";

const NOW_LABEL = "2026-12-03 09:00 (Asia/Jakarta)";

export interface TenantContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  mode: string;
  activeBranchId: string | "all";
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

const number = (value: number): string => value.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",");

const roleLabel = (roles: RoleKey[]): string =>
  roles.length === 0 ? "No role" : roles.map((role) => ROLE_LABEL[role]).join(" · ");

function branchName(ctx: TenantContextInput): string {
  if (ctx.activeBranchId === "all") return "All permitted branches";
  return ctx.tenant.branches.find((branch) => branch.id === ctx.activeBranchId)?.name ?? "All permitted branches";
}

function grantsFor(roles: RoleKey[]): TenantScopeVM["grants"] {
  const owner = roles.includes("owner");
  const admin = roles.includes("admin");
  const branchAdmin = roles.includes("branch_admin");
  const finance = roles.includes("finance");
  return {
    organization: owner || admin || branchAdmin,
    roles: owner || admin,
    billing: owner || admin || finance,
    billingWrite: owner || finance,
    modules: owner || admin,
    privacy: owner || admin,
    audit: owner || admin,
    whiteLabel: owner,
  };
}

export function buildScope(ctx: TenantContextInput): TenantScopeVM {
  const branchScoped = ctx.activeBranchId !== "all";
  const branchAdminOnly = ctx.roles.includes("branch_admin") && !ctx.roles.includes("owner") && !ctx.roles.includes("admin");
  const notices: string[] = [];
  if (branchAdminOnly) {
    notices.push(
      `Branch administrator scope: ${branchName(ctx)} only. Other branches and organization-wide settings stay hidden.`,
    );
  } else if (branchScoped) {
    notices.push(
      `Branch filter active: branch tables, branch-level metrics and role grants are limited to ${branchName(ctx)}. Organization-wide operational queues remain visible with their own source labels. Branch-scoped metric values are synthetic proportional estimates; production aggregates come from the server.`,
    );
  }
  if (!grantsFor(ctx.roles).billingWrite && grantsFor(ctx.roles).billing) {
    notices.push("Billing is read-only for this role. Invoices and plan changes require the finance grant.");
  }
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.tenant.preset,
    lifecycle: ctx.tenant.lifecycle,
    planName: ctx.tenant.planName,
    roleLabel: roleLabel(ctx.roles),
    branchLabel: branchName(ctx),
    branchScope: branchScoped ? "single" : "all",
    scopeNotice: notices.length > 0 ? notices.join(" ") : undefined,
    grants: grantsFor(ctx.roles),
  };
}

function stateLabel(state: string): string {
  return state.replaceAll("_", " ").replace(/^\w/, (letter) => letter.toUpperCase());
}

// ---------------------------------------------------------------------------
// Shared data blocks
// ---------------------------------------------------------------------------

interface TenantProfile {
  branches: BranchRecordVM[];
  departments: DepartmentMappingVM[];
  members: MemberVM[];
  activity: number[];
  activitySummary: string;
  metricLearners: number;
  metricOfferings: number;
  metricCompletion: number;
  metricPending: number;
  ungraded: QueueItemVM[];
  live: QueueItemVM[];
  alerts: QueueItemVM[];
  invoices: InvoiceVM[];
  plans: PlanChangeVM[];
  quotas: QuotaVM[];
  addOns: AddOnVM[];
  liveCapacity: { label: string; value: string; detail: string }[];
  consentFields: PolicyFieldVM[];
  guardianFields: PolicyFieldVM[];
  exports: ExportRequestVM[];
  auditEvents: TimelineEventVM[];
  modules: ModuleVM[];
  roleMembers: Record<string, number>;
  domain: BrandingPayload["domain"];
  localeNote: string;
  whiteLabel: WhiteLabelPayload["request"];
  whiteLabelSteps: WhiteLabelPayload["steps"];
  whiteLabelQueue: WhiteLabelPayload["queue"];
  whiteLabelConfig: WhiteLabelPayload["config"];
}

function branch(
  id: string,
  name: string,
  code: string,
  status: BranchRecordVM["status"],
  capacity: number,
  learners: number,
  departments: number,
  groups: number,
  address: string,
  note?: string,
): BranchRecordVM {
  return {
    id,
    name,
    code,
    status,
    capacity,
    learners,
    departments,
    groups,
    timeZone: "Asia/Jakarta",
    address,
    selectable: status === "active",
    note,
  };
}

function member(
  id: string,
  name: string,
  email: string,
  initials: string,
  roleLabels: string[],
  branchLabels: string[],
  status: MemberStatus,
  lastActiveAt: string,
  note?: string,
): MemberVM {
  return { id, name, email, initials, roleLabels, branchLabels, status, lastActiveAt, note };
}

const SUSPEND_REASON = "Suspended by an administrator in the demo; sign-in, enrollment and grading are blocked in production.";

function tenantMembers(): MemberVM[] {
  return [
    member("m_rani", "Rani Prameswari", "rani@nusantara.example", "RP", ["Owner", "Administrator"], ["All branches"], "active", NOW_LABEL),
    member("m_bagus", "Bagus Hartono", "bagus@nusantara.example", "BH", ["Administrator", "Finance"], ["All branches"], "active", "2026-12-03 08:41 (Asia/Jakarta)"),
    member("m_sari", "Sari Wulandari", "sari@nusantara.example", "SW", ["Instructor", "Evaluator"], ["Jakarta Campus"], "active", "2026-12-03 08:12 (Asia/Jakarta)"),
    member("m_fajar", "Fajar Nugraha", "fajar@nusantara.example", "FN", ["Branch administrator"], ["Jakarta Campus"], "active", "2026-12-02 16:55 (Asia/Jakarta)"),
    member("m_ayu", "Ayu Lestari", "ayu@nusantara.example", "AL", ["Instructor"], ["Jakarta Campus"], "active", "2026-12-03 07:48 (Asia/Jakarta)"),
    member("m_budi", "Budi Santoso", "budi@nusantara.example", "BS", ["Instructor"], ["Bandung Campus"], "active", "2026-12-02 19:20 (Asia/Jakarta)"),
    member("m_citra", "Citra Dewi", "citra@student.example", "CD", ["Learner"], ["Jakarta Campus"], "active", "2026-12-03 08:02 (Asia/Jakarta)"),
    member("m_dimas", "Dimas Aryo", "dimas@student.example", "DA", ["Learner"], ["Jakarta Campus", "Bandung Campus"], "active", "2026-12-02 21:11 (Asia/Jakarta)"),
    member("m_eka", "Eka Putri", "eka@student.example", "EP", ["Learner"], ["Bandung Campus"], "invited", "—", "Invitation sent 2026-12-01; expires 2026-12-08."),
    member("m_gilang", "Gilang Ramadhan", "gilang@student.example", "GR", ["Learner"], ["Jakarta Campus"], "suspended", "2026-11-24 10:04 (Asia/Jakarta)", SUSPEND_REASON),
    member("m_hana", "Hana Safira", "hana@student.example", "HS", ["Learner"], ["Bandung Campus"], "expired", "—", "Invitation expired 2026-11-29; no membership was created."),
  ];
}

function tenantBranches(): BranchRecordVM[] {
  return [
    branch("b_jkt", "Jakarta Campus", "JKT", "active", 1200, 1120, 3, 18, "Jl. Sudirman 18, Jakarta"),
    branch("b_bdg", "Bandung Campus", "BDG", "active", 900, 720, 2, 12, "Jl. Dago 77, Bandung"),
    branch(
      "b_sby_annex",
      "Surabaya Annex",
      "SBY",
      "inactive",
      300,
      0,
      1,
      0,
      "Jl. Basuki Rahmat 4, Surabaya",
      "Retired branch. Historical records are retained; it is not offered in the branch switcher and cannot receive new learners.",
    ),
  ];
}

function tenantDepartments(): DepartmentMappingVM[] {
  return [
    {
      id: "d_sains",
      name: "Sains & Matematika",
      branchName: "Jakarta Campus",
      groups: [
        { id: "g_7a", name: "Kelas 7A", members: 32, lead: "Ayu Lestari" },
        { id: "g_7b", name: "Kelas 7B", members: 30, lead: "Ayu Lestari" },
        { id: "g_8a", name: "Kelas 8A", members: 28, lead: "Sari Wulandari" },
      ],
    },
    {
      id: "d_bahasa",
      name: "Bahasa",
      branchName: "Jakarta Campus",
      groups: [
        { id: "g_9c", name: "Kelas 9C", members: 26, lead: "Sari Wulandari" },
        { id: "g_10a", name: "Kelas 10A", members: 24, lead: "Ayu Lestari" },
      ],
    },
    {
      id: "d_vokasi",
      name: "Vokasi",
      branchName: "Bandung Campus",
      groups: [
        { id: "g_11v", name: "Kelas 11 Vokasi", members: 22, lead: "Budi Santoso" },
        { id: "g_12v", name: "Kelas 12 Vokasi", members: 20, lead: "Budi Santoso" },
      ],
    },
  ];
}

function tenantInvoices(): InvoiceVM[] {
  return [
    {
      id: "INV-2026-0114",
      period: "Nov 2026",
      issuedAt: "2026-11-01",
      dueAt: "2026-11-28",
      amountLabel: "Rp 3.400.000",
      status: "past_due",
      statusLabel: "Past due",
      note: "Payment is being verified. Grace period is a candidate policy; no restriction is applied yet.",
    },
    {
      id: "INV-2026-0101",
      period: "Oct 2026",
      issuedAt: "2026-10-01",
      dueAt: "2026-10-28",
      amountLabel: "Rp 3.400.000",
      status: "paid",
      statusLabel: "Paid",
    },
    {
      id: "INV-2026-0091",
      period: "Sep 2026",
      issuedAt: "2026-09-01",
      dueAt: "2026-09-28",
      amountLabel: "Rp 3.400.000",
      status: "paid",
      statusLabel: "Paid",
    },
    {
      id: "INV-2026-0078",
      period: "Aug 2026",
      issuedAt: "2026-08-01",
      dueAt: "2026-08-28",
      amountLabel: "Rp 850.000",
      status: "refunded",
      statusLabel: "Refunded",
      note: "Prorated credit recorded on 2026-08-14 after a plan change.",
    },
  ];
}

function tenantPlans(): PlanChangeVM[] {
  return [
    {
      id: "starter",
      name: "Starter",
      priceLabel: "Rp 1.200.000",
      billingPeriod: "per month · example price, pending approval",
      changeKind: "downgrade",
      effectiveDate: "2027-01-01 (next renewal)",
      taxNote: "Tax is recalculated by the billing provider; not shown as final here.",
      limits: ["250 active learners", "20 GB media", "500 AI messages / month", "2 branches"],
      impact: [
        "2,000 → 250 learner seats: 1,590 current learners would exceed the limit.",
        "3 of 8 enabled modules would need to be disabled.",
        "Paid learner access must be honoured until the paid term ends.",
      ],
      current: false,
    },
    {
      id: "growth",
      name: "Growth",
      priceLabel: "Rp 3.400.000",
      billingPeriod: "per month · example price, pending approval",
      changeKind: "none",
      effectiveDate: "Current plan · renews 2027-01-01",
      taxNote: "Current invoice tax follows the approved billing profile.",
      limits: ["2,000 active learners", "100 GB media", "5,000 AI messages / month", "5 branches"],
      impact: ["No change while this plan is current."],
      current: true,
    },
    {
      id: "scale",
      name: "Scale",
      priceLabel: "Quoted after discovery",
      billingPeriod: "annual contract · not a final offer",
      changeKind: "upgrade",
      effectiveDate: "After a signed quote and verified payment",
      taxNote: "Quote and tax depend on contract review, not on this preview.",
      limits: ["10,000 active learners", "500 GB media", "25,000 AI messages / month", "Unlimited branches"],
      impact: [
        "Adds white-label review, SSO review and priority support.",
        "Requires platform contract review before any entitlement changes.",
      ],
      current: false,
    },
  ];
}

function tenantQuotas(): QuotaVM[] {
  return [
    {
      id: "q_learners",
      label: "Active learners",
      definition: "Distinct learners with an enrollment that is active in the current period.",
      used: 1840,
      limit: 2000,
      usedLabel: "1,840",
      limitLabel: "2,000",
      unit: "learners",
      tone: "warning",
      resetAt: "2027-01-01 (Asia/Jakarta)",
      overageNote: "No automatic overage: new enrollments are refused at the limit.",
    },
    {
      id: "q_storage",
      label: "Media storage",
      definition: "Stored source media and generated renditions, excluding originals already archived.",
      used: 68,
      limit: 100,
      usedLabel: "68 GB",
      limitLabel: "100 GB",
      unit: "GB",
      tone: "accent",
      resetAt: "Monthly on the 1st (Asia/Jakarta)",
      overageNote: "Uploads are blocked before the quota is exceeded; nothing is deleted.",
    },
    {
      id: "q_ai",
      label: "AI messages",
      definition: "Learner and instructor AI messages answered by the tenant model policy.",
      used: 3120,
      limit: 5000,
      usedLabel: "3,120",
      limitLabel: "5,000",
      unit: "messages",
      tone: "accent",
      resetAt: "2027-01-01 (Asia/Jakarta)",
      overageNote: "Manual learning and grading stay available after the limit.",
    },
    {
      id: "q_live",
      label: "Concurrent live seats",
      definition: "Simultaneous participants allowed across live rooms for this plan.",
      used: 240,
      limit: 500,
      usedLabel: "240",
      limitLabel: "500",
      unit: "seats",
      tone: "success",
      resetAt: "No periodic reset; capacity is concurrent",
      overageNote: "Extra seats require an approved live add-on.",
    },
  ];
}

function tenantAddOns(): AddOnVM[] {
  return [
    {
      id: "addon_live",
      name: "Live 500",
      description: "Raises concurrent live seats from 250 to 500 for scheduled classes.",
      priceLabel: "Rp 600.000 / month · example",
      status: "active",
      statusLabel: "Active",
      requestDisabledReason: "Already active for this workspace.",
    },
    {
      id: "addon_ai",
      name: "AI boost",
      description: "Adds 5,000 AI messages per period for learner tutoring and authoring drafts.",
      priceLabel: "Rp 450.000 / month · example",
      status: "available",
      statusLabel: "Available",
      dependency: "Requires the AI module and a verified payment method.",
      requestDisabledReason: "Add-on purchase needs a verified payment provider; not connected in this demo.",
    },
    {
      id: "addon_storage",
      name: "Storage +100 GB",
      description: "Adds 100 GB of media storage for recorded sessions and source files.",
      priceLabel: "Rp 300.000 / month · example",
      status: "available",
      statusLabel: "Available",
      dependency: "Billed with the next SaaS invoice.",
      requestDisabledReason: "Add-on purchase needs a verified payment provider; not connected in this demo.",
    },
  ];
}

function tenantConsentFields(): PolicyFieldVM[] {
  return [
    {
      id: "pc_learner_basis",
      label: "Learner data processing basis",
      description: "How the organization records its lawful basis for learning records.",
      value: "Contract with the organization · reviewed by the owner",
      editable: false,
      disabledReason: "Legal basis is a server policy decision reviewed with counsel; not editable in the demo.",
    },
    {
      id: "pc_guardian_age",
      label: "Guardian consent age",
      description: "Learners below this age need a verified guardian before AI or community access.",
      value: "Under 17 (candidate policy)",
      editable: false,
      disabledReason: "Age thresholds are an unresolved policy decision (A07); the UI must not invent one.",
    },
    {
      id: "pc_marketing",
      label: "Marketing consent default",
      description: "Marketing messages are opt-in; the default cannot be pre-selected for minors.",
      value: "Off by default",
      editable: false,
      disabledReason: "Consent defaults are enforced server-side; this demo does not change them.",
    },
    {
      id: "pc_recording",
      label: "Live recording consent",
      description: "Recording starts only after each participant acknowledges the notice.",
      value: "Required per session · visible indicator",
      editable: false,
      disabledReason: "Recording consent is enforced by the live provider and cannot be relaxed here.",
    },
  ];
}

function tenantGuardianFields(): PolicyFieldVM[] {
  return [
    {
      id: "gp_link",
      label: "Guardian link verification",
      description: "A guardian sees only a verified linked child.",
      value: "Verified link required · reviewed by the school",
      editable: false,
      disabledReason: "Guardian link verification requires server records and is read-only in this demo.",
    },
    {
      id: "gp_visibility",
      label: "Guardian visibility",
      description: "Attendance, published results and tuition only when granted.",
      value: "Linked child only",
      editable: false,
      disabledReason: "Visibility is derived from grants; the demo does not widen it.",
    },
    {
      id: "gp_minor_ai",
      label: "AI access for minors",
      description: "AI tutor access follows the approved age and consent policy.",
      value: "Blocked until consent is verified",
      editable: false,
      disabledReason: "The age/consent policy is unresolved (A07); no bypass is offered.",
    },
  ];
}

function tenantExports(): ExportRequestVM[] {
  return [
    {
      id: "exp_2026_11",
      scope: "Member roster + learning summary",
      requestedBy: "Bagus Hartono",
      requestedAt: "2026-11-30 10:00 (Asia/Jakarta)",
      status: "ready",
      statusLabel: "Ready",
      expiresAt: "2026-12-07 10:00 (Asia/Jakarta)",
      note: "Signed, expiring download. Revoked automatically if the requester loses access.",
    },
    {
      id: "exp_2026_12",
      scope: "Assessment attempts · Grade 7",
      requestedBy: "Rani Prameswari",
      requestedAt: "2026-12-02 15:20 (Asia/Jakarta)",
      status: "queued",
      statusLabel: "Queued",
      note: "Scoped to the requester's authorized branches at execution time.",
    },
    {
      id: "exp_2026_09",
      scope: "Attendance history",
      requestedBy: "Fajar Nugraha",
      requestedAt: "2026-09-04 09:10 (Asia/Jakarta)",
      status: "expired",
      statusLabel: "Expired",
      expiresAt: "2026-09-11 09:10 (Asia/Jakarta)",
      note: "Expired links stay listed for audit; the file is no longer downloadable.",
    },
  ];
}

function tenantAuditEvents(): TimelineEventVM[] {
  return [
    {
      id: "ae_1",
      actor: "Rani Prameswari",
      action: "approved scoped support access",
      target: "Case SUP-1042",
      at: "2026-12-03 08:30 (Asia/Jakarta)",
      reason: "Assisted onboarding review",
      scope: "tenant:nusantara · settings read · 4h",
    },
    {
      id: "ae_2",
      actor: "Bagus Hartono",
      action: "downloaded member roster export",
      target: "exp_2026_11",
      at: "2026-12-02 15:22 (Asia/Jakarta)",
      scope: "branch:all · authorized export",
    },
    {
      id: "ae_3",
      actor: "Fajar Nugraha",
      action: "suspended a member",
      target: "Gilang Ramadhan",
      at: "2026-11-24 10:04 (Asia/Jakarta)",
      reason: "Duplicate enrollment review",
      scope: "branch:JKT",
    },
    {
      id: "ae_4",
      actor: "Rani Prameswari",
      action: "changed a role grant preview",
      target: "Branch administrator",
      at: "2026-11-20 13:40 (Asia/Jakarta)",
      reason: "Delegation review",
      scope: "tenant:nusantara",
    },
    {
      id: "ae_5",
      actor: "System",
      action: "refused an enrollment above the learner quota",
      target: "Kelas 8A",
      at: "2026-11-18 08:00 (Asia/Jakarta)",
      reason: "1,840 of 2,000 active learners",
      scope: "tenant:nusantara",
    },
    {
      id: "ae_6",
      actor: "Bagus Hartono",
      action: "updated the billing contact",
      target: "Finance contact",
      at: "2026-11-02 09:15 (Asia/Jakarta)",
      scope: "tenant:nusantara",
    },
  ];
}

function tenantModules(): ModuleVM[] {
  return [
    {
      id: "mod_learning",
      name: "Learning",
      category: "Core",
      description: "Courses, lessons, offerings, cohorts and enrollment.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: [],
      dependents: ["Assessment", "Live", "School", "Community", "Reports", "AI", "Certificates"],
      planRequirement: "Included in every plan",
      impact: ["Disabling stops new enrollments and hides learning navigation."],
    },
    {
      id: "mod_assessment",
      name: "Assessment",
      category: "Core",
      description: "Question banks, assessments, attempts and grading.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: ["Learning"],
      dependents: ["School"],
      planRequirement: "Included in Growth",
      impact: ["Existing attempts and published results remain readable."],
    },
    {
      id: "mod_live",
      name: "Live",
      category: "Core",
      description: "Scheduled live sessions, lobby, room and attendance review.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: ["Learning"],
      dependents: [],
      planRequirement: "Included in Growth",
      impact: ["Provider-dependent; disabling ends scheduled rooms after notice."],
    },
    {
      id: "mod_school",
      name: "School",
      category: "Industry",
      description: "Academic years, classes, attendance and report cards.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: ["Learning", "Assessment"],
      dependents: ["Guardians"],
      planRequirement: "Included in Growth · school template",
      impact: ["Report card periods and class placement stay read-only when disabled."],
    },
    {
      id: "mod_guardians",
      name: "Guardians",
      category: "Industry",
      description: "Verified guardian links, consent review and guardian portal.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: ["School"],
      dependents: [],
      planRequirement: "Included in Growth · school template",
      impact: ["Guardian portal access is revoked; consent records are retained."],
    },
    {
      id: "mod_community",
      name: "Community",
      category: "Engagement",
      description: "Feed, groups, discussion, points and moderation.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: ["Learning"],
      dependents: [],
      planRequirement: "Included in Growth",
      impact: ["Moderation queue is retained for audit."],
    },
    {
      id: "mod_reports",
      name: "Reports",
      category: "Operations",
      description: "Scoped analytics, exports and export job history.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: ["Learning"],
      dependents: ["Automation"],
      planRequirement: "Included in Growth",
      impact: ["Historical exports stay downloadable until they expire."],
    },
    {
      id: "mod_ai",
      name: "AI",
      category: "Engagement",
      description: "Contextual tutor, authoring drafts and review assistance.",
      state: "enabled",
      stateLabel: "Enabled",
      dependencies: ["Learning"],
      dependents: [],
      planRequirement: "Included in Growth · quota applies",
      impact: ["Disabling removes AI entry points; manual workflows remain."],
    },
    {
      id: "mod_certificates",
      name: "Certificates",
      category: "Core",
      description: "Certificate templates, eligibility and issuance.",
      state: "available",
      stateLabel: "Available",
      dependencies: ["Learning"],
      dependents: [],
      planRequirement: "Included in Growth",
      impact: ["Issued certificates remain verifiable; new issuance is paused until enabled."],
    },
    {
      id: "mod_commerce",
      name: "Commerce",
      category: "Revenue",
      description: "Storefront listings, checkout, orders and course sales.",
      state: "locked",
      stateLabel: "Locked · add-on",
      dependencies: ["Learning"],
      dependents: [],
      planRequirement: "Requires the Commerce add-on and a verified payment provider",
      impact: ["Activation is a paid add-on; existing orders and refunds remain readable."],
    },
    {
      id: "mod_automation",
      name: "Automation",
      category: "Operations",
      description: "Rule templates, preview, toggles and run history.",
      state: "available",
      stateLabel: "Available",
      dependencies: ["Reports"],
      dependents: [],
      planRequirement: "Included in Growth",
      impact: ["Disabled rules stop running; run history is retained."],
    },
    {
      id: "mod_white_label",
      name: "White-label",
      category: "Brand",
      description: "Tenant app packages, builds and store submission tracking.",
      state: "locked",
      stateLabel: "Locked · contract",
      dependencies: [],
      dependents: [],
      planRequirement: "Requires a Scaled contract review (owner only)",
      impact: ["Requires entitlement, configuration validation and platform build pipeline."],
      historyNote: "Requested packages keep their existing status; nothing is withdrawn automatically.",
    },
  ];
}

function nusantaraProfile(): TenantProfile {
  return {
    branches: tenantBranches(),
    departments: tenantDepartments(),
    members: tenantMembers(),
    activity: [214, 268, 132, 96, 305, 279, 241],
    activitySummary: "1,535 lesson completions",
    metricLearners: 1840,
    metricOfferings: 46,
    metricCompletion: 72,
    metricPending: 128,
    ungraded: [
      {
        id: "q_ungraded_1",
        title: "Algebra foundations · quiz 3",
        meta: "12 submissions · oldest 2 days",
        due: "Review by 2026-12-05",
        tone: "warning",
        href: "/t/nusantara/learning/evaluation",
        actionLabel: "Open queue",
      },
      {
        id: "q_ungraded_2",
        title: "Bahasa Indonesia · essay 2",
        meta: "7 submissions · oldest 1 day",
        tone: "info",
        href: "/t/nusantara/learning/evaluation",
        actionLabel: "Open queue",
      },
      {
        id: "q_ungraded_3",
        title: "Science practical report",
        meta: "1 submission · 4 days old · escalated",
        due: "Overdue",
        tone: "danger",
        href: "/t/nusantara/learning/evaluation",
        actionLabel: "Open queue",
      },
    ],
    live: [
      {
        id: "q_live_1",
        title: "Algebra foundations · Live 4",
        meta: "Sari Wulandari · Jakarta Campus · 42 enrolled",
        due: "Today 14:00 (WIB)",
        tone: "accent",
        href: "/t/nusantara/live/sessions",
        actionLabel: "Open sessions",
      },
      {
        id: "q_live_2",
        title: "Parent briefing · term 2",
        meta: "Rani Prameswari · All branches · 118 invited",
        due: "Tomorrow 09:00 (WIB)",
        tone: "info",
        href: "/t/nusantara/live/sessions",
        actionLabel: "Open sessions",
      },
    ],
    alerts: [
      {
        id: "q_alert_1",
        title: "Invoice INV-2026-0114 is past due",
        meta: "Rp 3.400.000 · grace period, no restriction yet",
        due: "Due 2026-11-28",
        tone: "warning",
        href: "/t/nusantara/billing",
        actionLabel: "Review billing",
      },
      {
        id: "q_alert_2",
        title: "3 learners have no verified guardian",
        meta: "AI and community access stays blocked for them",
        tone: "info",
        href: "/t/nusantara/settings/privacy",
        actionLabel: "Open privacy",
      },
    ],
    invoices: tenantInvoices(),
    plans: tenantPlans(),
    quotas: tenantQuotas(),
    addOns: tenantAddOns(),
    liveCapacity: [
      { label: "Concurrent seats", value: "240 of 500", detail: "Peak this period · Live 500 add-on active" },
      { label: "Recording storage", value: "18 GB of 100 GB", detail: "Replays retained per policy" },
      { label: "Provider status", value: "Not connected", detail: "Live and recording are simulated in this demo" },
    ],
    consentFields: tenantConsentFields(),
    guardianFields: tenantGuardianFields(),
    exports: tenantExports(),
    auditEvents: tenantAuditEvents(),
    modules: tenantModules(),
    roleMembers: { owner: 1, admin: 3, finance: 1, branch_admin: 1, instructor: 3, evaluator: 1, learner: 1781 },
    domain: {
      host: "learn.nusantara.example",
      status: "verified",
      dnsRecord: "CNAME learn.nusantara.example → edge.dexskill.example",
      checkedAt: "2026-12-01 10:12 (Asia/Jakarta)",
      note: "DNS and TLS verified by the platform. The canonical /t/nusantara route always remains available.",
    },
    localeNote: "Terminology is display-only. Canonical IDs and permissions never change.",
    whiteLabel: {
      id: "wl_nusantara_01",
      packageName: "Nusantara Learning",
      status: "submitted",
      statusLabel: "Submitted to stores",
      submittedAt: "2026-11-18 11:00 (Asia/Jakarta)",
      updatedAt: "2026-12-02 17:35 (Asia/Jakarta)",
      owner: "Rani Prameswari",
    },
    whiteLabelSteps: [
      { id: "requested", label: "Request submitted", state: "done" },
      { id: "review", label: "Entitlement & contract review", state: "done" },
      { id: "quoted", label: "Quote accepted", state: "done" },
      { id: "entitled", label: "Add-on entitled", state: "done" },
      { id: "config_validated", label: "Configuration validated", state: "done" },
      { id: "queued", label: "Build queued", state: "done" },
      { id: "built", label: "Artifacts built & signed", state: "done" },
      { id: "submission_ready", label: "Store submission checklist", state: "done", detail: "Metadata, screenshots and privacy answers prepared." },
      { id: "submitted", label: "Submitted for store review", state: "active", detail: "iOS submitted 2026-12-02; Android ready to submit." },
      { id: "approved", label: "Store approval", state: "pending", detail: "Decision is made by the store." },
      { id: "released", label: "Released to members", state: "pending" },
    ],
    whiteLabelQueue: [
      {
        id: "wq_ios",
        platform: "iOS",
        status: "submitted",
        statusLabel: "Submitted · awaiting review",
        updatedAt: "2026-12-02 17:35 (Asia/Jakarta)",
        note: "Store review timelines and outcomes are controlled by Apple, not by DexSkill.",
        tone: "info",
      },
      {
        id: "wq_android",
        platform: "Android",
        status: "submission_ready",
        statusLabel: "Submission ready",
        updatedAt: "2026-12-02 15:10 (Asia/Jakarta)",
        note: "Play Console submission is pending a store-policy check by the platform team.",
        tone: "warning",
      },
      {
        id: "wq_web",
        platform: "Web manifest",
        status: "released",
        statusLabel: "Released",
        updatedAt: "2026-11-29 09:20 (Asia/Jakarta)",
        note: "Tenant brand and domain applied to the responsive web app.",
        tone: "success",
      },
    ],
    whiteLabelConfig: {
      appName: "Nusantara Learning",
      bundleId: "id.example.nusantara.app",
      domain: "app.nusantara.example",
      themeAccent: "#1767C5",
      icon: {
        label: "App icon",
        value: "nusantara-icon-1024.png",
        status: "received",
        note: "Maskable variants validated. Store icon review is separate.",
      },
      storeMetadata: [
        { label: "Privacy answers", value: "Reviewed 2026-11-26", state: "ready" },
        { label: "Store screenshots", value: "6 per platform", state: "ready" },
        { label: "Signing ownership", value: "Owner-held signing keys", state: "ready" },
        { label: "Deep links", value: "app.nusantara.example → verified tenant", state: "ready" },
      ],
      fieldsDisabledReason: "Configuration is locked while a submitted build is in review.",
    },
  };
}

function auroraProfile(): TenantProfile {
  return {
    branches: [
      branch("b_online", "Online", "ONL", "active", 200, 148, 2, 6, "Remote · Asia/Jakarta"),
      branch("b_sby", "Surabaya Studio", "SBY", "active", 80, 66, 1, 4, "Jl. Raya Darmo 21, Surabaya"),
    ],
    departments: [
      {
        id: "d_data",
        name: "Data & Analytics",
        branchName: "Online",
        groups: [
          { id: "g_batch7", name: "Batch 7", members: 24, lead: "Maya Anindita" },
          { id: "g_batch8", name: "Batch 8", members: 21, lead: "Maya Anindita" },
        ],
      },
      {
        id: "d_ops",
        name: "Operations",
        branchName: "Surabaya Studio",
        groups: [{ id: "g_ops1", name: "Ops intensive 1", members: 18, lead: "Dewi Kartika" }],
      },
    ],
    members: [
      member("a_maya", "Maya Anindita", "maya@aurora.example", "MA", ["Owner"], ["All branches"], "active", NOW_LABEL),
      member("a_dewi", "Dewi Kartika", "dewi@aurora.example", "DK", ["Administrator", "Finance"], ["All branches"], "active", "2026-12-02 18:02 (Asia/Jakarta)"),
      member("a_rani", "Rani Prameswari", "rani@nusantara.example", "RP", ["Instructor"], ["Online"], "active", "2026-12-01 17:20 (Asia/Jakarta)"),
      member("a_tono", "Tono Wijaya", "tono@aurora.example", "TW", ["Instructor"], ["Surabaya Studio"], "active", "2026-12-03 07:10 (Asia/Jakarta)"),
      member("a_lina", "Lina Marlina", "lina@student.example", "LM", ["Learner"], ["Online"], "active", "2026-12-01 20:40 (Asia/Jakarta)"),
      member("a_rizky", "Rizky Pratama", "rizky@student.example", "RP2", ["Learner"], ["Online"], "invited", "—", "Invitation sent 2026-12-02; expires 2026-12-09."),
    ],
    activity: [38, 42, 19, 11, 47, 51, 44],
    activitySummary: "252 lesson completions",
    metricLearners: 214,
    metricOfferings: 9,
    metricCompletion: 64,
    metricPending: 18,
    ungraded: [
      {
        id: "q_ungraded_1",
        title: "SQL for analysts · practical 2",
        meta: "9 submissions · oldest 1 day",
        due: "Review by 2026-12-04",
        tone: "warning",
        href: "/t/aurora/learning/evaluation",
        actionLabel: "Open queue",
      },
    ],
    live: [
      {
        id: "q_live_1",
        title: "Dashboard storytelling · Live 2",
        meta: "Rani Prameswari · Online · 26 enrolled",
        due: "Today 19:00 (WIB)",
        tone: "accent",
        href: "/t/aurora/live/sessions",
        actionLabel: "Open sessions",
      },
    ],
    alerts: [
      {
        id: "q_alert_1",
        title: "Learner quota is at 86%",
        meta: "214 of 250 active learners on Starter",
        tone: "warning",
        href: "/t/aurora/billing/usage",
        actionLabel: "Review usage",
      },
    ],
    invoices: [
      {
        id: "INV-2026-0312",
        period: "Dec 2026",
        issuedAt: "2026-12-01",
        dueAt: "2026-12-28",
        amountLabel: "Rp 1.200.000",
        status: "pending",
        statusLabel: "Payment pending",
        note: "Payment verification is not connected in this demo.",
      },
      {
        id: "INV-2026-0301",
        period: "Nov 2026",
        issuedAt: "2026-11-01",
        dueAt: "2026-11-28",
        amountLabel: "Rp 1.200.000",
        status: "paid",
        statusLabel: "Paid",
      },
    ],
    plans: [
      {
        id: "starter",
        name: "Starter",
        priceLabel: "Rp 1.200.000",
        billingPeriod: "per month · example price, pending approval",
        changeKind: "none",
        effectiveDate: "Current plan · renews 2026-12-28",
        taxNote: "Tax follows the approved billing profile.",
        limits: ["250 active learners", "20 GB media", "500 AI messages / month", "2 branches"],
        impact: ["No change while this plan is current."],
        current: true,
      },
      {
        id: "growth",
        name: "Growth",
        priceLabel: "Rp 3.400.000",
        billingPeriod: "per month · example price, pending approval",
        changeKind: "upgrade",
        effectiveDate: "After verified payment",
        taxNote: "Tax is recalculated after the billing profile is confirmed.",
        limits: ["2,000 active learners", "100 GB media", "5,000 AI messages / month", "5 branches"],
        impact: ["Adds live 500 seats, Commerce and advanced reports.", "Existing term and paid learner access are preserved."],
        current: false,
      },
    ],
    quotas: [
      {
        id: "q_learners",
        label: "Active learners",
        definition: "Distinct learners with an enrollment that is active in the current period.",
        used: 214,
        limit: 250,
        usedLabel: "214",
        limitLabel: "250",
        unit: "learners",
        tone: "warning",
        resetAt: "2026-12-28 (Asia/Jakarta)",
        overageNote: "New enrollments are refused at the limit; nothing is deleted.",
      },
      {
        id: "q_storage",
        label: "Media storage",
        definition: "Stored source media and generated renditions.",
        used: 12,
        limit: 20,
        usedLabel: "12 GB",
        limitLabel: "20 GB",
        unit: "GB",
        tone: "accent",
        resetAt: "Monthly on the 1st (Asia/Jakarta)",
        overageNote: "Uploads stop before the quota is exceeded.",
      },
      {
        id: "q_ai",
        label: "AI messages",
        definition: "Learner and instructor AI messages answered by the tenant model policy.",
        used: 190,
        limit: 500,
        usedLabel: "190",
        limitLabel: "500",
        unit: "messages",
        tone: "accent",
        resetAt: "2026-12-28 (Asia/Jakarta)",
        overageNote: "Manual learning stays available after the limit.",
      },
      {
        id: "q_live",
        label: "Concurrent live seats",
        definition: "Simultaneous participants allowed across live rooms for this plan.",
        used: 38,
        limit: 120,
        usedLabel: "38",
        limitLabel: "120",
        unit: "seats",
        tone: "success",
        resetAt: "No periodic reset; capacity is concurrent",
        overageNote: "Extra seats require an approved live add-on.",
      },
    ],
    addOns: [
      {
        id: "addon_ai",
        name: "AI boost",
        description: "Adds 5,000 AI messages per period.",
        priceLabel: "Rp 450.000 / month · example",
        status: "available",
        statusLabel: "Available",
        dependency: "Requires the AI module and a verified payment method.",
        requestDisabledReason: "Add-on purchase needs a verified payment provider; not connected in this demo.",
      },
    ],
    liveCapacity: [
      { label: "Concurrent seats", value: "38 of 120", detail: "Peak this period" },
      { label: "Recording storage", value: "4 GB of 20 GB", detail: "Replays retained per policy" },
      { label: "Provider status", value: "Not connected", detail: "Live and recording are simulated in this demo" },
    ],
    consentFields: tenantConsentFields(),
    guardianFields: tenantGuardianFields(),
    exports: [
      {
        id: "exp_a_01",
        scope: "Participant roster",
        requestedBy: "Dewi Kartika",
        requestedAt: "2026-11-27 14:00 (Asia/Jakarta)",
        status: "expired",
        statusLabel: "Expired",
        expiresAt: "2026-12-04 14:00 (Asia/Jakarta)",
        note: "Expiring link; no file is stored in this demo.",
      },
    ],
    auditEvents: [
      {
        id: "ae_a1",
        actor: "Dewi Kartika",
        action: "enabled the Commerce module preview",
        target: "Commerce",
        at: "2026-11-28 11:20 (Asia/Jakarta)",
        scope: "tenant:aurora",
      },
      {
        id: "ae_a2",
        actor: "Maya Anindita",
        action: "invited a learner",
        target: "Rizky Pratama",
        at: "2026-12-02 10:05 (Asia/Jakarta)",
        scope: "branch:ONL",
      },
      {
        id: "ae_a3",
        actor: "System",
        action: "queued a scoped export",
        target: "exp_a_01",
        at: "2026-11-27 14:00 (Asia/Jakarta)",
        scope: "tenant:aurora",
      },
    ],
    modules: tenantModules().map((module) =>
      module.id === "mod_commerce"
        ? { ...module, state: "enabled", stateLabel: "Enabled" }
        : module.id === "mod_school" || module.id === "mod_guardians"
          ? { ...module, state: "locked", stateLabel: "Locked · template" }
          : module,
    ),
    roleMembers: { owner: 1, admin: 1, finance: 1, instructor: 2, learner: 210 },
    domain: {
      host: "learn.aurora.example",
      status: "pending",
      dnsRecord: "CNAME learn.aurora.example → edge.dexskill.example",
      checkedAt: "2026-12-03 08:05 (Asia/Jakarta)",
      note: "DNS record found; TLS certificate is still being issued. The canonical route remains available.",
    },
    localeNote: "Terminology follows the training-center template. Canonical IDs and permissions do not change.",
    whiteLabel: {
      id: "wl_aurora_01",
      packageName: "Aurora Skills",
      status: "quoted",
      statusLabel: "Quote issued",
      submittedAt: "2026-11-26 09:40 (Asia/Jakarta)",
      updatedAt: "2026-12-01 16:10 (Asia/Jakarta)",
      owner: "Maya Anindita",
    },
    whiteLabelSteps: [
      { id: "requested", label: "Request submitted", state: "done" },
      { id: "review", label: "Entitlement & contract review", state: "done" },
      { id: "quoted", label: "Quote issued", state: "active", detail: "Awaiting owner acceptance before entitlement." },
      { id: "entitled", label: "Add-on entitled", state: "pending" },
      { id: "config_validated", label: "Configuration validated", state: "pending" },
      { id: "queued", label: "Build queued", state: "pending" },
      { id: "built", label: "Artifacts built & signed", state: "pending" },
      { id: "submission_ready", label: "Store submission checklist", state: "pending" },
      { id: "submitted", label: "Submitted for store review", state: "pending" },
      { id: "approved", label: "Store approval", state: "pending" },
      { id: "released", label: "Released to members", state: "pending" },
    ],
    whiteLabelQueue: [],
    whiteLabelConfig: {
      appName: "Aurora Skills",
      bundleId: "Not assigned",
      domain: "Not assigned",
      themeAccent: "#0F6B5C",
      icon: { label: "App icon", value: "Not received", status: "pending", note: "Required before configuration validation." },
      storeMetadata: [
        { label: "Privacy answers", value: "Not started", state: "pending" },
        { label: "Store screenshots", value: "Not started", state: "pending" },
        { label: "Signing ownership", value: "Not decided", state: "pending" },
        { label: "Deep links", value: "Not assigned", state: "pending" },
      ],
      fieldsDisabledReason: "Configuration opens after the add-on is entitled and the quote is accepted.",
    },
  };
}

function fallbackProfile(seed: TenantSeed): TenantProfile {
  const slug = seed.slug.replace(/[^a-z0-9]/g, "");
  const learners = seed.learners;
  const firstBranch = seed.branches[0];
  const branchRecords = seed.branches.map((item, index) =>
    branch(
      item.id,
      item.name,
      item.code,
      item.status,
      index === 0 ? Math.max(learners, 50) : 100,
      index === 0 ? learners : 0,
      index === 0 ? 1 : 0,
      index === 0 ? 1 : 0,
      "Address withheld in demo",
    ),
  );
  const genericMember = (suffix: string, roles: string[], status: MemberStatus, last: string): MemberVM =>
    member(
      `g_${suffix}`,
      `Synthetic ${roles[0] ?? "member"} ${suffix}`,
      `${suffix}@${slug}.example`,
      suffix.slice(0, 2).toUpperCase(),
      roles,
      [firstBranch?.name ?? "Main"],
      status,
      last,
    );
  return {
    branches: branchRecords,
    departments: firstBranch
      ? [
          {
            id: "d_main",
            name: "General",
            branchName: firstBranch.name,
            groups: [{ id: "g_main", name: "Default group", members: learners, lead: "Not assigned" }],
          },
        ]
      : [],
    members: [
      genericMember("owner", ["Owner"], "active", NOW_LABEL),
      genericMember("admin", ["Administrator"], "active", "2026-12-01 12:00 (Asia/Jakarta)"),
      genericMember("learner", ["Learner"], "invited", "—"),
    ],
    activity: [12, 18, 9, 4, 21, 16, 13],
    activitySummary: "93 lesson completions",
    metricLearners: learners,
    metricOfferings: Math.max(1, Math.round(learners / 40)),
    metricCompletion: 61,
    metricPending: Math.max(1, Math.round(learners / 50)),
    ungraded: [
      {
        id: "q_ungraded_1",
        title: "Pending assessment queue",
        meta: `${Math.max(1, Math.round(learners / 50))} submissions waiting for review`,
        tone: "info",
        href: `/t/${seed.slug}/learning/evaluation`,
        actionLabel: "Open queue",
      },
    ],
    live: [
      {
        id: "q_live_1",
        title: "Upcoming live session",
        meta: `${firstBranch?.name ?? "Main"} · scheduled session`,
        tone: "accent",
        href: `/t/${seed.slug}/live/sessions`,
        actionLabel: "Open sessions",
      },
    ],
    alerts: [
      {
        id: "q_alert_1",
        title: "Review plan usage",
        meta: `${number(learners)} of ${number(seed.seats)} seats used`,
        tone: "warning",
        href: `/t/${seed.slug}/billing/usage`,
        actionLabel: "Review usage",
      },
    ],
    invoices: [
      {
        id: "INV-DEMO-0001",
        period: "Current period",
        issuedAt: "2026-12-01",
        dueAt: "2026-12-28",
        amountLabel: "Example amount",
        status: "pending",
        statusLabel: "Payment pending",
        note: "No billing provider is connected in this demo.",
      },
    ],
    plans: [
      {
        id: "current",
        name: seed.planName,
        priceLabel: "Example price",
        billingPeriod: "per month · example pricing, pending approval",
        changeKind: "none",
        effectiveDate: "Current plan",
        taxNote: "Tax is not calculated in this demo.",
        limits: [`${number(seed.seats)} active learners`, "Example storage and AI limits"],
        impact: ["No change while this plan is current."],
        current: true,
      },
    ],
    quotas: tenantQuotas().map((quota) => {
      const used =
        quota.id === "q_learners"
          ? learners
          : Math.max(0, Math.round(quota.used * (learners / Math.max(1840, 1))));
      const limit =
        quota.id === "q_learners"
          ? seed.seats
          : Math.max(used + 1, Math.round(quota.limit * (seed.seats / Math.max(2000, 1))));
      return {
        ...quota,
        used,
        limit,
        usedLabel: quota.unit === "GB" ? `${used} GB` : number(used),
        limitLabel: quota.unit === "GB" ? `${limit} GB` : number(limit),
        tone: used / Math.max(limit, 1) > 0.8 ? "warning" : "accent",
      };
    }),
    addOns: tenantAddOns().map((addOn) => ({
      ...addOn,
      requestDisabledReason: "Add-on purchase needs a verified payment provider; not connected in this demo.",
    })),
    liveCapacity: [
      { label: "Concurrent seats", value: "Not configured", detail: "Live provider is not connected" },
      { label: "Recording storage", value: "Not configured", detail: "Replays are not produced in this demo" },
      { label: "Provider status", value: "Not connected", detail: "Live and recording are simulated in this demo" },
    ],
    consentFields: tenantConsentFields(),
    guardianFields: tenantGuardianFields(),
    exports: [],
    auditEvents: [
      {
        id: "ae_f1",
        actor: "Synthetic owner",
        action: "opened the tenant overview",
        at: NOW_LABEL,
        scope: `tenant:${seed.slug}`,
      },
    ],
    modules: tenantModules(),
    roleMembers: { owner: 1, admin: 1, learner: learners },
    domain: {
      host: `learn.${slug}.example`,
      status: "unverified",
      dnsRecord: `CNAME learn.${slug}.example → edge.dexskill.example`,
      note: "No DNS record is configured for this synthetic tenant.",
    },
    localeNote: "Terminology follows the selected template. Canonical IDs do not change.",
    whiteLabel: {
      id: `wl_${slug}_01`,
      packageName: seed.name,
      status: "requested",
      statusLabel: "Requested",
      submittedAt: "2026-12-01 09:00 (Asia/Jakarta)",
      updatedAt: "2026-12-01 09:00 (Asia/Jakarta)",
      owner: seed.ownerName,
    },
    whiteLabelSteps: [
      { id: "requested", label: "Request submitted", state: "active" },
      { id: "review", label: "Entitlement & contract review", state: "pending" },
      { id: "quoted", label: "Quote issued", state: "pending" },
      { id: "entitled", label: "Add-on entitled", state: "pending" },
      { id: "config_validated", label: "Configuration validated", state: "pending" },
      { id: "queued", label: "Build queued", state: "pending" },
      { id: "built", label: "Artifacts built & signed", state: "pending" },
      { id: "submission_ready", label: "Store submission checklist", state: "pending" },
      { id: "submitted", label: "Submitted for store review", state: "pending" },
      { id: "approved", label: "Store approval", state: "pending" },
      { id: "released", label: "Released to members", state: "pending" },
    ],
    whiteLabelQueue: [],
    whiteLabelConfig: {
      appName: seed.name,
      bundleId: "Not assigned",
      domain: "Not assigned",
      themeAccent: seed.accent,
      icon: { label: "App icon", value: "Not received", status: "pending", note: "Required before validation." },
      storeMetadata: [
        { label: "Privacy answers", value: "Not started", state: "pending" },
        { label: "Store screenshots", value: "Not started", state: "pending" },
        { label: "Signing ownership", value: "Not decided", state: "pending" },
        { label: "Deep links", value: "Not assigned", state: "pending" },
      ],
      fieldsDisabledReason: "Configuration opens after entitlement.",
    },
  };
}

function profileFor(ctx: TenantContextInput): TenantProfile {
  if (ctx.tenant.slug === "nusantara") return nusantaraProfile();
  if (ctx.tenant.slug === "aurora") return auroraProfile();
  return fallbackProfile(ctx.tenant);
}

function scopedBranchFactor(ctx: TenantContextInput, profile: TenantProfile): { factor: number; label: string } {
  if (ctx.activeBranchId === "all") return { factor: 1, label: "All permitted branches" };
  const selected = profile.branches.find((item) => item.id === ctx.activeBranchId);
  const total = profile.branches.reduce((sum, item) => sum + item.learners, 0);
  if (!selected || total <= 0) return { factor: 1, label: "All permitted branches" };
  return { factor: selected.learners / total, label: selected.name };
}

const scale = (value: number, factor: number): number => Math.round(value * factor);

// ---------------------------------------------------------------------------
// Table helpers
// ---------------------------------------------------------------------------

function table(
  caption: string,
  columns: ColumnVM[],
  rows: TableVM["rows"],
  emptyTitle: string,
  emptyDescription: string,
): TableVM {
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

// ---------------------------------------------------------------------------
// TN-01 — tenant overview
// ---------------------------------------------------------------------------

const ACTIVITY_LABELS = ["Thu 27", "Fri 28", "Sat 29", "Sun 30", "Mon 1", "Tue 2", "Wed 3"];

function activityPoints(values: number[]): ChartPointVM[] {
  return values.flatMap((value, index) => {
    const label = ACTIVITY_LABELS[index];
    return label ? [{ label, value }] : [];
  });
}

function onboardingBlock(ctx: TenantContextInput): TenantOverviewPayload["onboarding"] {
  if (ctx.tenant.slug === "nusantara") {
    const items: ChecklistItemVM[] = CHECKLIST_ITEMS;
    const done = items.filter((item) => item.state === "done").length;
    return {
      visible: true,
      done,
      total: items.length,
      items,
      note: "Same activation checklist as onboarding; completing an item here is not a production write.",
      action: { label: "Open full checklist", href: "/onboarding/checklist", kind: "secondary" },
    };
  }
  const doneItems = ctx.tenant.lifecycle === "trial" ? 2 : 4;
  const items: ChecklistItemVM[] = [
    {
      id: "tn_setup_org",
      label: "Confirm organization details",
      description: "Name, region, locale and default time zone.",
      state: "done",
      href: `/t/${ctx.tenant.slug}/settings/branding`,
    },
    {
      id: "tn_setup_branch",
      label: "Review branches and groups",
      description: "At least one active branch is required before enrollment.",
      state: "done",
      href: `/t/${ctx.tenant.slug}/organization/branches`,
    },
    {
      id: "tn_setup_people",
      label: "Invite an administrator",
      description: "A second administrator is recommended before launch.",
      state: doneItems > 2 ? "done" : "active",
      href: `/t/${ctx.tenant.slug}/organization/members`,
    },
    {
      id: "tn_setup_modules",
      label: "Review enabled modules",
      description: "Confirm the module set and plan entitlements.",
      state: doneItems > 3 ? "done" : "pending",
      href: `/t/${ctx.tenant.slug}/modules`,
    },
  ];
  const done = items.filter((item) => item.state === "done").length;
  return {
    visible: true,
    done,
    total: items.length,
    items,
    note: "Synthetic setup checklist. Completion never grants access by itself.",
    action: { label: "Open module catalog", href: `/t/${ctx.tenant.slug}/modules`, kind: "secondary" },
  };
}

export function buildTenantOverview(ctx: TenantContextInput): TenantOverviewPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const { factor, label } = scopedBranchFactor(ctx, profile);
  const notices: NoticeVM[] = [];
  if (ctx.tenant.lifecycle === "trial") {
    notices.push({
      id: "n_trial",
      tone: "info",
      title: "Trial workspace",
      description: `Trial ends ${ctx.tenant.trialEndsAt ?? "when the trial period ends"}. Choose a plan before it expires; no card is charged in this demo.`,
    });
  }
  if (ctx.tenant.slug === "nusantara") {
    notices.push({
      id: "n_past_due",
      tone: "warning",
      title: "One invoice is past due (grace period)",
      description:
        "INV-2026-0114 is awaiting payment verification. Publishing and enrollment are not restricted yet; the restriction schedule is a candidate policy (A07).",
    });
  }
  const inactiveBranches = profile.branches
    .filter((item) => item.status === "inactive")
    .filter((item) => ctx.activeBranchId === "all" || item.id === ctx.activeBranchId);
  if (inactiveBranches.length > 0) {
    const first = inactiveBranches[0];
    notices.push({
      id: "n_inactive_branch",
      tone: "neutral",
      title: `${inactiveBranches.length} inactive branch${inactiveBranches.length === 1 ? "" : "es"}`,
      description: first
        ? `${first.name} (${first.code}) accepts no new learners. Historical records and reports are retained.`
        : "Historical records and reports are retained.",
    });
  }

  const activity = profile.activity.map((value) => scale(value, factor));
  const chartPoints = activityPoints(activity);
  const learners = ctx.activeBranchId === "all" ? profile.metricLearners : scale(profile.metricLearners, factor);
  const completionDelta = ctx.activeBranchId === "all" ? "+3.1 pts vs previous 7 days" : "Scoped to the selected branch";

  return {
    scope,
    period: {
      label: "Last 7 days",
      from: "2026-11-27",
      to: "2026-12-03",
      timeZone: "Asia/Jakarta",
    },
    metrics: [
      {
        id: "m_learners",
        label: "Active learners",
        value: number(learners),
        unit: "learners",
        delta:
          ctx.tenant.slug === "nusantara"
            ? "+4.2% vs 30 days ago"
            : ctx.tenant.slug === "rimba"
              ? "+2.8% vs 30 days ago"
              : "+6.5% vs 30 days ago",
        trend: "up",
        definition: "Distinct learners with an enrollment active in the period.",
        period: "Last 30 days",
      },
      {
        id: "m_offerings",
        label: "Active offerings",
        value: number(ctx.activeBranchId === "all" ? profile.metricOfferings : Math.max(1, scale(profile.metricOfferings, factor))),
        unit: "offerings",
        delta:
          ctx.tenant.slug === "nusantara"
            ? "2 published this week"
            : `${Math.max(1, Math.round(profile.metricOfferings / 6))} updated this week`,
        trend: "up",
        definition: "Published offerings with at least one enrollment and an open access window.",
        period: "As of 2026-12-03",
      },
      {
        id: "m_completion",
        label: "Completion rate",
        value: `${profile.metricCompletion}%`,
        delta: completionDelta,
        trend: "up",
        definition: "Completed required lessons divided by required lessons across active enrollments.",
        period: "Last 30 days",
      },
      {
        id: "m_pending",
        label: "Awaiting grading",
        value: number(
          ctx.activeBranchId === "all" ? profile.metricPending : Math.max(1, scale(profile.metricPending, factor)),
        ),
        unit: "submissions",
        delta: ctx.tenant.slug === "nusantara" ? "oldest 4 days" : "oldest 2 days",
        trend: "flat",
        definition: "Assessment attempts and assignment submissions submitted but not yet graded.",
        period: "As of 2026-12-03 09:00",
      },
    ],
    activity: {
      title: "Learning activity",
      description: `Lesson completions per day in ${label}, 7-day window. Unit: lesson completions. Time zone: Asia/Jakarta.`,
      unit: "lesson completions",
      kind: "bar",
      points: chartPoints,
      summary: `${number(activity.reduce((sum, value) => sum + value, 0))} total`,
      tableEquivalent: chartPoints.map((point) => ({ label: point.label, value: number(point.value) })),
    },
    queues: [
      {
        id: "queue_ungraded",
        title: "Awaiting grading",
        description: "Oldest first. Grading is never completed automatically by AI.",
        emptyText: "No submissions are waiting for a human grade.",
        items: profile.ungraded,
        href: `/t/${ctx.tenant.slug}/learning/evaluation`,
        actionLabel: "Open evaluation",
      },
      {
        id: "queue_live",
        title: "Upcoming live sessions",
        description: "Times use the workspace time zone; eligibility is checked at join.",
        emptyText: "No live sessions are scheduled.",
        items: profile.live,
        href: `/t/${ctx.tenant.slug}/live/sessions`,
        actionLabel: "Open live",
      },
      {
        id: "queue_alerts",
        title: "Operational alerts",
        description: "Each alert states the policy or record behind it.",
        emptyText: "No operational alerts in this scope.",
        items: profile.alerts,
      },
    ],
    onboarding: onboardingBlock(ctx),
    branchTable: table(
      "Branch scope summary",
      [
        { key: "branch", label: "Branch", priority: "primary" },
        { key: "status", label: "Status" },
        { key: "learners", label: "Learners", align: "end" },
        { key: "capacity", label: "Capacity", align: "end" },
      ],
      (ctx.activeBranchId === "all" ? profile.branches : profile.branches.filter((branch) => branch.id === ctx.activeBranchId)).map((item) => ({
        id: item.id,
        cells: {
          branch: { text: item.name, sub: item.code },
          status: {
            text: item.status === "active" ? "Active" : "Inactive",
            kind: "badge",
            tone: item.status === "active" ? "success" : "neutral",
          },
          learners: { text: number(item.learners) },
          capacity: { text: number(item.capacity) },
        },
      })),
      "No branches configured",
      "Create a branch before inviting members.",
    ),
    notices,
  };
}

// ---------------------------------------------------------------------------
// TN-02 — branches and groups
// ---------------------------------------------------------------------------

export function buildBranches(ctx: TenantContextInput): BranchesPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const visibleBranches =
    ctx.activeBranchId === "all" ? profile.branches : profile.branches.filter((branch) => branch.id === ctx.activeBranchId);
  const visibleBranchNames = new Set(visibleBranches.map((branch) => branch.name));
  const visibleDepartments = profile.departments.filter((department) => visibleBranchNames.has(department.branchName));
  const maxBranches = ctx.tenant.planName === "Scale" ? 99 : ctx.tenant.planName === "Growth" ? 5 : 2;
  const active = profile.branches.filter((item) => item.status === "active");
  const warnings: NoticeVM[] = [];
  const inactive = profile.branches.filter((item) => item.status === "inactive");
  if (inactive.length > 0) {
    warnings.push({
      id: "w_inactive",
      tone: "warning",
      title: "Inactive branches are read-only",
      description:
        "An inactive branch keeps its historical records and reports. It accepts no new learners, is hidden from the branch switcher, and cannot be the target of a new invitation or offering.",
    });
  }
  if (active.length >= maxBranches) {
    warnings.push({
      id: "w_limit",
      tone: "info",
      title: "Branch limit reached for the current plan",
      description: `The ${ctx.tenant.planName} plan includes ${maxBranches} active branches. Adding another requires a plan review.`,
    });
  }
  return {
    scope,
    branches: visibleBranches,
    table: table(
      "Branches",
      [
        { key: "branch", label: "Branch", priority: "primary", sortable: true },
        { key: "code", label: "Code" },
        { key: "status", label: "Status" },
        { key: "capacity", label: "Learners / capacity", align: "end" },
        { key: "structure", label: "Departments / groups", priority: "meta" },
      ],
      visibleBranches.map((item) => ({
        id: item.id,
        cells: {
          branch: { text: item.name, sub: item.address },
          code: { text: item.code, kind: "mono" },
          status: {
            text: item.status === "active" ? "Active" : "Inactive",
            kind: "badge",
            tone: item.status === "active" ? "success" : "neutral",
          },
          capacity: { text: `${number(item.learners)} / ${number(item.capacity)}` },
          structure: { text: `${item.departments} departments · ${item.groups} groups` },
        },
      })),
      "No branches yet",
      "Create the first branch before inviting members.",
    ),
    departments: visibleDepartments,
    warnings,
    limits: {
      maxBranches,
      used: visibleBranches.filter((branch) => branch.status === "active").length,
      note: active.length >= maxBranches
        ? "Limit reached. Confirm plan impact before adding a branch."
        : `${maxBranches - active.length} more active branch${maxBranches - active.length === 1 ? "" : "es"} allowed on ${ctx.tenant.planName}. Visible active branches in scope: ${visibleBranches.filter((branch) => branch.status === "active").length}.`,
    },
    createDisabledReason:
      ctx.roles.includes("branch_admin") && !ctx.roles.includes("owner") && !ctx.roles.includes("admin")
        ? "Branch administrators cannot create organization branches; request an organization administrator."
        : active.length >= maxBranches
          ? `The ${ctx.tenant.planName} plan already uses ${active.length} active branches. Review the plan before adding another.`
          : undefined,
    mappingDisabledReason:
      "Department and group mapping changes require server validation of member scope and cannot be saved in this demo.",
    note: "Capacity is a planning value; enrollment still checks the plan learner quota.",
  };
}

// ---------------------------------------------------------------------------
// TN-03 — members
// ---------------------------------------------------------------------------

function memberFilters(profile: TenantProfile): MembersPayload["filters"] {
  const roles = new Map<string, string>();
  for (const item of profile.members) {
    for (const role of item.roleLabels) roles.set(role.toLowerCase(), role);
  }
  const branches = new Map<string, string>();
  for (const item of profile.branches) branches.set(item.name, item.name);
  return {
    roles: [...roles].map(([value, label]) => ({ value, label })),
    branches: [...branches].map(([value, label]) => ({ value, label })),
    statuses: [
      { value: "active", label: "Active" },
      { value: "invited", label: "Invited" },
      { value: "suspended", label: "Suspended" },
      { value: "expired", label: "Expired invitation" },
    ],
  };
}

function memberCsv(ctx: TenantContextInput): CsvPreviewVM {
  return {
    fileName: `${ctx.tenant.slug}-members-2026-12.csv`,
    columns: ["name", "email", "role", "branch"],
    rows: [
      { name: "Indra Setiawan", email: "indra@student.example", role: "learner", branch: "Jakarta Campus" },
      { name: "Joko Susilo", email: "joko@student.example", role: "learner", branch: "Jakarta Campus" },
      { name: "Kartika Sari", email: "kartika.student.example", role: "learner", branch: "Bandung Campus" },
      { name: "Lukman Hakim", email: "lukman@student.example", role: "instructor", branch: "Jakarta Campus" },
      { name: "Mira Andini", email: "mira@student.example", role: "learner", branch: "" },
    ],
    issues: [
      { row: 3, field: "email", message: "Email address is missing @.", severity: "error" },
      { row: 5, field: "branch", message: "Branch is empty; the learner would be unassigned.", severity: "warning" },
    ],
    summary: { valid: 3, warnings: 1, errors: 1 },
  };
}

export function buildMembers(ctx: TenantContextInput): MembersPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const visibleMembers =
    ctx.activeBranchId === "all"
      ? profile.members
      : profile.members.filter(
          (item) =>
            item.branchLabels.includes("All branches") ||
            item.branchLabels.some(
              (label) => label === ctx.tenant.branches.find((branch) => branch.id === ctx.activeBranchId)?.name,
            ),
        );
  const notices: NoticeVM[] = [
    {
      id: "mn_scope",
      tone: "info",
      title: "Scoped administration",
      description:
        "Roles, branches and member records are shown only for this workspace. Removing a membership never deletes the person's global account.",
    },
  ];
  if (visibleMembers.some((item) => item.status === "suspended")) {
    notices.push({
      id: "mn_suspended",
      tone: "warning",
      title: "Suspended members keep their records",
      description: "Suspension blocks sign-in and enrollment; assessment history stays auditable and is never deleted.",
    });
  }
  const ownerRole = ctx.roles.includes("owner");
  const adminRole = ctx.roles.includes("admin");
  const branchOnlyRole = ctx.roles.includes("branch_admin") && !ownerRole && !adminRole;
  const allowedInviteRoles = ownerRole
    ? ["administrator", "branch_admin", "instructor", "learner"]
    : adminRole
      ? ["branch_admin", "instructor", "learner"]
      : branchOnlyRole
        ? ["instructor", "learner"]
        : [];
  const inviteBranchNames = new Set(
    profile.branches
      .filter((branch) => branch.status === "active")
      .filter((branch) => ctx.activeBranchId === "all" || branch.name === ctx.tenant.branches.find((item) => item.id === ctx.activeBranchId)?.name)
      .map((branch) => branch.name),
  );
  const inviteFilters = memberFilters(profile);
  inviteFilters.branches = inviteFilters.branches.filter((option) => inviteBranchNames.has(option.value));
  return {
    scope,
    members: visibleMembers,
    filters: inviteFilters,
    inviteAllBranches: ctx.roles.includes("owner") || ctx.roles.includes("admin"),
    inviteRoles: ((all) => {
      const branchOnly =
        ctx.roles.includes("branch_admin") && !ctx.roles.includes("owner") && !ctx.roles.includes("admin");
      const roles = {
        administrator: {
          value: "administrator",
          label: "Administrator",
          scope: "All permitted branches",
          note: "Owner-only controls stay reserved. Available to owners only.",
        },
        branch_admin: {
          value: "branch_admin",
          label: "Branch administrator",
          scope: branchOnly ? "Current branch only" : "Selected branches within your grant",
          note: "Members, offerings and reports inside the granted branch.",
        },
        instructor: {
          value: "instructor",
          label: "Instructor",
          scope: "Assigned offerings",
          note: "Authoring, grading and live sessions for assigned groups.",
        },
        learner: {
          value: "learner",
          label: "Learner",
          scope: "Enrolled offerings",
          note: "Learning access only; no organization data.",
        },
      } as Record<string, { value: string; label: string; scope: string; note: string }>;
      return Object.values(roles).filter((role) => all.includes(role.value));
    })(allowedInviteRoles),

    csvPreview: memberCsv(ctx),
    notices,
    inviteDisabledReason: undefined,
    importDisabledReason:
      "Import is previewed only in this demo. A production import validates rows server-side, never grants roles silently and keeps a traceable error report.",
    suspendDisabledReason: scope.grants.organization
      ? undefined
      : "Suspending a member requires organization administration.",
    note: "Invitations require email verification. No email is sent in this demo.",
  };
}

// ---------------------------------------------------------------------------
// TN-04 — roles and permissions
// ---------------------------------------------------------------------------

function roleCards(profile: TenantProfile, ctx: TenantContextInput): RoleCardVM[] {
  const counts = profile.roleMembers;
  const visibleBranchNames = ctx.tenant.branches
    .filter((branch) => ctx.activeBranchId === "all" || branch.id === ctx.activeBranchId)
    .map((branch) => branch.name);
  const primaryBranch = visibleBranchNames[0] ?? "No branch assigned";
  const cards: RoleCardVM[] = [
    {
      id: "owner",
      name: "Owner",
      summary: "Contract, billing, ownership transfer and every organization control.",
      system: true,
      members: counts.owner ?? 0,
      scopeLabel: "All branches",
      branchLabels: ["All branches"],
      grantSummary: "Full control including owner-only settings",
      highRisk: true,
    },
    {
      id: "admin",
      name: "Administrator",
      summary: "Organization, members, modules, privacy and reports; no ownership transfer.",
      system: true,
      members: counts.admin ?? 0,
      scopeLabel: "All permitted branches",
      branchLabels: ["All branches"],
      grantSummary: "Manage everything except owner-only and payment capture",
      highRisk: true,
    },
    {
      id: "branch_admin",
      name: "Branch administrator",
      summary: "Members, offerings and reports inside an assigned branch.",
      system: false,
      members: counts.branch_admin ?? 0,
      scopeLabel: "Assigned branch",
      branchLabels: [primaryBranch],
      grantSummary: "Branch-scoped organization and learning management",
      highRisk: false,
    },
    {
      id: "finance",
      name: "Finance",
      summary: "Invoices, payment records and reconciliation; no content or member editing.",
      system: false,
      members: counts.finance ?? 0,
      scopeLabel: "All branches",
      branchLabels: ["All branches"],
      grantSummary: "Billing read and payment-record actions only",
      highRisk: true,
    },
    {
      id: "instructor",
      name: "Instructor",
      summary: "Authoring, grading and live sessions for assigned offerings.",
      system: false,
      members: counts.instructor ?? 0,
      scopeLabel: "Assigned offerings",
      branchLabels: visibleBranchNames,
      grantSummary: "Teaching scope only",
      highRisk: false,
    },
    {
      id: "evaluator",
      name: "Evaluator",
      summary: "Review attempts and grade within an explicit grant.",
      system: false,
      members: counts.evaluator ?? 0,
      scopeLabel: "Assigned assessments",
      branchLabels: [primaryBranch],
      grantSummary: "Assessment review only",
      highRisk: false,
    },
  ];
  return cards;
}

function permissionMatrix(): RolesPayload["matrix"] {
  const columns = [
    { id: "owner", label: "Owner" },
    { id: "admin", label: "Admin" },
    { id: "branch_admin", label: "Branch admin" },
    { id: "finance", label: "Finance" },
    { id: "instructor", label: "Instructor" },
    { id: "evaluator", label: "Evaluator" },
  ];
  const full = "full" as const;
  const scoped = "scoped" as const;
  const none = "none" as const;
  const areas: PermissionAreaVM[] = [
    {
      id: "area_org",
      label: "Organization & branches",
      description: "Create or deactivate branches, departments and groups.",
      grants: { owner: full, admin: full, branch_admin: scoped, finance: none, instructor: none, evaluator: none },
    },
    {
      id: "area_members",
      label: "Members & invitations",
      description: "Invite, suspend and assign roles within the delegator's ceiling.",
      grants: { owner: full, admin: full, branch_admin: scoped, finance: none, instructor: none, evaluator: none },
    },
    {
      id: "area_roles",
      label: "Roles & grants",
      description: "Change role grants and branch scope.",
      grants: { owner: full, admin: scoped, branch_admin: none, finance: none, instructor: none, evaluator: none },
    },
    {
      id: "area_billing",
      label: "Subscription & invoices",
      description: "Review plan, invoices and payment records.",
      grants: { owner: full, admin: scoped, branch_admin: none, finance: full, instructor: none, evaluator: none },
    },
    {
      id: "area_modules",
      label: "Modules & entitlements",
      description: "Review and change module activation.",
      grants: { owner: full, admin: full, branch_admin: none, finance: none, instructor: none, evaluator: none },
    },
    {
      id: "area_privacy",
      label: "Privacy & consent policy",
      description: "Review consent, guardians and export requests.",
      grants: { owner: full, admin: full, branch_admin: none, finance: none, instructor: none, evaluator: none },
    },
    {
      id: "area_content",
      label: "Learning content",
      description: "Author and publish courses and offerings.",
      grants: { owner: scoped, admin: scoped, branch_admin: scoped, finance: none, instructor: scoped, evaluator: none },
    },
    {
      id: "area_grading",
      label: "Grading & results",
      description: "Grade attempts and publish results.",
      grants: { owner: scoped, admin: scoped, branch_admin: scoped, finance: none, instructor: scoped, evaluator: scoped },
    },
    {
      id: "area_white_label",
      label: "White-label package",
      description: "Request, configure and submit tenant app packages.",
      grants: { owner: full, admin: none, branch_admin: none, finance: none, instructor: none, evaluator: none },
    },
  ];
  return {
    columns,
    areas,
    legend: [
      { level: "full", label: "Full" },
      { level: "scoped", label: "Scoped / read-only" },
      { level: "none", label: "No grant" },
    ],
  };
}

export function buildRoles(ctx: TenantContextInput): RolesPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const visibleBranches =
    ctx.activeBranchId === "all" ? profile.branches : profile.branches.filter((branch) => branch.id === ctx.activeBranchId);
  const branchGrantRows = visibleBranches.map((branch) => {
    const holders = profile.members.filter((member) => member.branchLabels.includes(branch.name));
    return {
      id: `bg_${branch.id}`,
      cells: {
        branch: { text: branch.name, sub: branch.code },
        role: {
          text: holders.length > 0 ? holders[0]!.roleLabels.join(" · ") : "Not assigned",
        },
        members: { text: String(holders.length) },
        scope: {
          text: holders.length > 0 ? "Scoped to this branch only" : "No branch grant yet",
        },
      },
    };
  });
  const orgHolders = profile.members.filter((member) =>
    member.roleLabels.some((role) => role === "Owner" || role === "Administrator" || role === "Finance"),
  );
  branchGrantRows.push({
    id: "bg_all",
    cells: {
      branch: { text: "All branches", sub: "—" },
      role: { text: "Owner · Administrator · Finance" },
      members: { text: String(orgHolders.length) },
      scope: { text: "Organization-wide grants, still bounded by the delegator ceiling" },
    },
  });
  const branchGrantTable = table(
    "Role grants by branch",
    [
      { key: "branch", label: "Branch", priority: "primary" },
      { key: "role", label: "Role" },
      { key: "members", label: "Members", align: "end" },
      { key: "scope", label: "Scope note", priority: "meta" },
    ],
    branchGrantRows,
    "No branch grants",
    "Assign roles to a branch before delegating work.",
  );
  const transferCandidate = profile.members.find(
    (member) => member.roleLabels.includes("Administrator") && member.name !== ctx.tenant.ownerName,
  );

  return {
    scope,
    roles: roleCards(profile, ctx),
    matrix: permissionMatrix(),
    branchGrants: branchGrantTable,
    highRisk: {
      roleId: "owner",
      title: "High-risk role change",
      description:
        "Changing the owner grant or transferring ownership affects billing, data export and the ability to recover the workspace.",
      requirements: [
        "Re-authenticate within the last 10 minutes",
        "The recipient must accept the transfer explicitly",
        "The last owner cannot be removed",
        "The change is written to the tenant audit trail",
      ],
      confirmLabel: "Continue to re-authentication",
      recipientEmail: transferCandidate?.email ?? `owner@${ctx.tenant.slug}.example`,
      disabledReason:
        "Re-authentication and ownership checks require the Go API. This demo confirms nothing and changes no grant.",
      warning: "Never share a password or verification code to complete a role change.",
    },
    disclaimer:
      "Permission preview only. The server evaluates identity, membership, entitlement, branch scope and policy; hidden UI controls are never the enforcement.",
  };
}

// ---------------------------------------------------------------------------
// TN-05 — branding, terminology, locale, domain
// ---------------------------------------------------------------------------

export function buildBranding(ctx: TenantContextInput): BrandingPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const terminology = terminologyFor(ctx.tenant.preset);
  const accent = ctx.tenant.accent;
  return {
    scope,
    accent: {
      value: accent,
      fallback: "#1767C5",
      valid: Boolean(accent),
      note:
        "Only a 6-digit hex accent that keeps white or dark 14px text at 4.5:1 is accepted. Status colors are never tenant-recolored.",
    },
    terminology: [
      { key: "learner", label: "Learner label", value: terminology.learner, example: `Appears as “${terminology.learner}” in navigation and tables.` },
      { key: "instructor", label: "Instructor label", value: terminology.instructor, example: `Appears as “${terminology.instructor}” in teaching surfaces.` },
      { key: "course", label: "Course label", value: terminology.course, example: `Appears as “${terminology.course}s” in the learning menu.` },
      { key: "group", label: "Group label", value: terminology.group, example: `Appears as “${terminology.group}” for cohorts and classes.` },
      { key: "organization", label: "Organization label", value: terminology.organization, example: `Appears on setup and reporting pages.` },
    ],
    locale: {
      value: "en",
      options: [
        { value: "en", label: "English" },
        { value: "id", label: "Bahasa Indonesia" },
      ],
      note: "Locale changes display copy only. Canonical identifiers and permissions never change.",
    },
    timeZone: {
      value: "Asia/Jakarta",
      options: ["Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "UTC"],
      note: "Deadlines and live sessions display in this zone; storage remains UTC.",
    },
    domain: profile.domain,
    preview: {
      productName: ctx.tenant.name,
      courseLabel: terminology.course,
      navLabels: ["Overview", terminology.organization, terminology.course, "My learning"],
      mobileNavLabels: [terminology.course, terminology.group, `${terminology.learner} profile`],
      footerNote: "Preview only. Saved branding applies after server validation.",
    },
    savedAt: "2026-12-01 10:12 (Asia/Jakarta)",
    canEdit: scope.grants.organization,
    domainDisabledReason:
      "Domain changes require DNS and TLS verification by the platform; this demo does not modify DNS records.",
    terminologyDisabledReason:
      "Terminology is validated server-side against the template. Unsaved demo edits are not persisted.",
    note: scope.grants.organization
      ? "Branding is validated configuration, not arbitrary CSS or scripts."
      : "This role can view branding but not change it.",
  };
}

// ---------------------------------------------------------------------------
// TN-06 — module catalog
// ---------------------------------------------------------------------------

export function buildModules(ctx: TenantContextInput): ModulesPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const modules = profile.modules;
  return {
    scope,
    plan: {
      name: ctx.tenant.planName,
      included: ["Learning", "Assessment", "Live", "Reports", "AI quota", "Template industry modules"],
      note:
        "Module availability follows the plan version, add-ons and dependencies. The preview never enables a module on its own.",
    },
    modules,
    summary: {
      enabled: modules.filter((module) => module.state === "enabled").length,
      available: modules.filter((module) => module.state === "available").length,
      locked: modules.filter((module) => module.state === "locked" || module.state === "dependency").length,
    },
    activationDisabledReason:
      "Activation requires server entitlement checks, dependency validation and, for paid modules, a verified add-on. Nothing is enabled in this demo.",
    note: "Disabling a module never deletes history. Export and access obligations continue per policy.",
  };
}

// ---------------------------------------------------------------------------
// TN-07 — subscription and SaaS invoices
// ---------------------------------------------------------------------------

export function buildBilling(ctx: TenantContextInput): BillingPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const pastDueInvoice = profile.invoices.find((invoice) => invoice.status === "past_due");
  const hasCommerce = ctx.tenant.modules.includes("Commerce");
  return {
    scope,
    subscription: {
      planName: ctx.tenant.planName,
      status: ctx.tenant.lifecycle,
      statusLabel: stateLabel(ctx.tenant.lifecycle),
      renewalAt: ctx.tenant.slug === "nusantara" ? "2027-01-01" : "2026-12-28",
      trialEndsAt: ctx.tenant.trialEndsAt,
      seats: `${number(ctx.tenant.learners)} of ${number(ctx.tenant.seats)} active learners`,
      billingContact: ctx.tenant.slug === "nusantara" ? "Bagus Hartono · bagus@nusantara.example" : `${ctx.tenant.ownerName} · ${ctx.tenant.ownerEmail}`,
      currency: "IDR",
      note: "Every amount is an example. Commercial pricing and taxes are not approved in this demo.",
    },
    invoices: profile.invoices,
    invoiceTable: table(
      "SaaS invoices",
      [
        { key: "invoice", label: "Invoice", priority: "primary" },
        { key: "period", label: "Period" },
        { key: "amount", label: "Amount", align: "end" },
        { key: "due", label: "Due", priority: "meta" },
        { key: "status", label: "Status" },
      ],
      profile.invoices.map((invoice) => ({
        id: invoice.id,
        cells: {
          invoice: { text: invoice.id, sub: invoice.note },
          period: { text: invoice.period },
          amount: { text: invoice.amountLabel },
          due: { text: invoice.dueAt },
          status: {
            text: invoice.statusLabel,
            kind: "badge",
            tone:
              invoice.status === "paid"
                ? "success"
                : invoice.status === "past_due"
                  ? "danger"
                  : invoice.status === "refunded"
                    ? "neutral"
                    : "warning",
          },
        },
      })),
      "No SaaS invoices yet",
      "Invoices appear after the trial converts to a paid plan.",
    ),
    plans: profile.plans,
    pastDue: pastDueInvoice
      ? {
          invoiceId: pastDueInvoice.id,
          amountLabel: pastDueInvoice.amountLabel,
          dueAt: pastDueInvoice.dueAt,
          restriction: "Publishing and new enrollment are not restricted yet (grace period).",
          note: "Restriction, export and deletion windows are candidate policies (A07) and are not enforced by the UI.",
        }
      : undefined,
    commerce: {
      enabled: hasCommerce,
      title: "Course commerce",
      description: hasCommerce
        ? "Storefront sales, orders and refunds for this tenant are managed separately from the SaaS subscription."
        : "Course sales are not enabled for this workspace. The SaaS subscription is unaffected.",
      note: hasCommerce
        ? "Tenant commerce has its own ledger, permissions and order numbering; it is not part of the SaaS invoice list above."
        : "Enable the Commerce module (add-on) before listing paid courses.",
      metrics: hasCommerce
        ? [
            { label: "Paid orders this month", value: "0 (demo)" },
            { label: "Refunds pending", value: "0" },
            { label: "Payout status", value: "Not connected" },
          ]
        : [],
      href: `/t/${ctx.tenant.slug}/modules`,
      actionLabel: hasCommerce ? "Review listings" : "Open module catalog",
    },
    changeDisabledReason:
      scope.grants.billingWrite
        ? "Plan changes require a verified quote or payment and server-side entitlement recalculation. The preview does not commit."
        : "Only the owner or the finance grant can change the plan.",
    payDisabledReason: "No payment provider is connected; invoice status changes only after a verified webhook.",
    note: "SaaS subscription and course commerce are separate ledgers and separate permissions.",
  };
}

// ---------------------------------------------------------------------------
// TN-08 — usage and add-ons
// ---------------------------------------------------------------------------

export function buildUsage(ctx: TenantContextInput): UsagePayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  return {
    scope,
    period: { label: "Current billing period", resetAt: "2027-01-01 (Asia/Jakarta)", timeZone: "Asia/Jakarta" },
    quotas: profile.quotas,
    addOns: profile.addOns,
    liveCapacity: profile.liveCapacity,
    notes: [
      "Quota counts are server records with a definition and reset date; zero is shown as zero, never estimated.",
      "No silent overage: a hard limit refuses the action and keeps existing records readable.",
      "AI usage is metered per answered message; policy and model limits are configured separately.",
    ],
    overageDisabledReason:
      "Overage purchase needs a verified payment method and an approved plan policy; disabled in this demo.",
    purchaseDisabledReason: "Add-on purchase needs a verified payment provider; not connected in this demo.",
  };
}

// ---------------------------------------------------------------------------
// TN-09 — privacy, consent and export requests
// ---------------------------------------------------------------------------

export function buildPrivacy(ctx: TenantContextInput): PrivacyPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  return {
    scope,
    consent: {
      title: "Tenant consent policy",
      summary:
        "Consent, age thresholds and lawful basis are tenant policy decisions reviewed with legal counsel. The UI previews the current record and never invents a default.",
      fields: profile.consentFields,
      lastReviewedAt: "2026-11-12 14:00 (Asia/Jakarta)",
      saveDisabledReason:
        "Saving a policy requires an authorized owner, legal review and a server-side audit record. Disabled in this demo.",
    },
    guardian: {
      title: "Guardian and minor policy",
      summary: "A guardian sees only a verified linked child; AI and community access follow age and consent policy.",
      fields: profile.guardianFields,
    },
    retention: {
      title: "Retention and deletion",
      explanation:
        "Retention windows are candidate policies (A07). Removal of a tenant membership never deletes the global account, and legal hold can pause deletion.",
      rows: [
        { id: "r_learning", category: "Learning records and progress", period: "Until the membership ends + 24 months", basis: "Contract · learning evidence" },
        { id: "r_assessment", category: "Assessment attempts and grades", period: "7 years after the academic period closes", basis: "Accreditation evidence · candidate" },
        { id: "r_media", category: "Recorded live sessions", period: "90 days after the session", basis: "Default replay retention · candidate" },
        { id: "r_audit", category: "Tenant audit events", period: "24 months", basis: "Security and dispute review" },
        { id: "r_export", category: "Export files", period: "7 days after generation", basis: "Expiring signed link" },
      ],
    },
    exportRequests: profile.exports,
    exportTable: table(
      "Tenant export requests",
      [
        { key: "id", label: "Request", priority: "primary" },
        { key: "scope", label: "Scope" },
        { key: "requested", label: "Requested by" },
        { key: "status", label: "Status" },
        { key: "expires", label: "Expires", priority: "meta" },
      ],
      profile.exports.map((request) => ({
        id: request.id,
        cells: {
          id: { text: request.id, sub: request.note },
          scope: { text: request.scope },
          requested: { text: request.requestedBy, sub: request.requestedAt },
          status: {
            text: request.statusLabel,
            kind: "badge",
            tone:
              request.status === "ready"
                ? "success"
                : request.status === "queued" || request.status === "processing"
                  ? "info"
                  : request.status === "denied"
                    ? "danger"
                    : "neutral",
          },
          expires: { text: request.expiresAt ?? "—" },
        },
      })),
      "No export requests",
      "Request an export to review what would be included.",
    ),
    requestDisabledReason:
      scope.grants.privacy
        ? "A tenant export is executed by an authorized server job with an expiring signed link and audit entry. The job is not connected in this demo."
        : "Export requests require organization administration.",
    notes: [
      "No cross-tenant export exists; scope is recomputed at execution time.",
      "Guardian changes immediately re-evaluate the linked child's access.",
      "Legal hold prevents prohibited deletion and explains next steps without exposing unrelated data.",
    ],
  };
}

// ---------------------------------------------------------------------------
// TN-10 — audit, support access, owner transfer
// ---------------------------------------------------------------------------

export function buildAudit(ctx: TenantContextInput): AuditPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  const ownerCandidates = profile.members
    .filter(
      (item) =>
        item.name !== ctx.tenant.ownerName &&
        item.roleLabels.some((role) => role === "Administrator"),
    )
    .map((item) => ({
      id: item.id,
      name: item.name,
      email: item.email,
      role: item.roleLabels.join(" · "),
    }));
  const prefix = ctx.tenant.slug.slice(0, 3).toUpperCase();
  const caseOptions = [
    {
      id: `${prefix}-1042`,
      label: `${prefix}-1042 · assisted onboarding review`,
      subject: "Roster validation",
      severity: "normal" as const,
    },
    {
      id: `${prefix}-1061`,
      label: `${prefix}-1061 · invoice verification`,
      subject: `${prefix}-INV-0001 payment check`,
      severity: "high" as const,
    },
  ];
  const currentSupport =
    ctx.tenant.slug === "nusantara"
      ? {
          caseId: `${prefix}-1042`,
          scope: "Tenant settings (read)",
          expiresAt: "2026-12-03 12:00 (Asia/Jakarta)",
          approvedBy: ctx.tenant.ownerName,
          reason: "Assisted onboarding review",
          active: true,
        }
      : {
          caseId: `${prefix}-0000`,
          scope: "No scope granted",
          expiresAt: "—",
          approvedBy: "—",
          reason: "No active support session",
          active: false,
        };
  return {
    scope,
    events: profile.auditEvents,
    filterOptions: [
      { value: "all", label: "All events" },
      { value: "security", label: "Security & access" },
      { value: "billing", label: "Billing" },
      { value: "members", label: "Members" },
    ],
    supportAccess: {
      caseOptions,
      scopeOptions: [
        { id: "settings_read", label: "Tenant settings (read)", detail: "No member, grade or payment data." },
        { id: "members_read", label: "Member roster (read)", detail: "Names and roles only; no assessment records." },
        { id: "billing_read", label: "Billing records (read)", detail: "Invoice metadata; no payment instrument." },
      ],
      durationOptions: [
        { value: "2", label: "2 hours" },
        { value: "4", label: "4 hours" },
        { value: "8", label: "8 hours" },
      ],
      policy:
        "Support access is time-limited, scoped and visible. Platform staff cannot impersonate an owner or change grades, payments or permissions.",
      current: currentSupport,
    },
    ownerTransfer: {
      currentOwner: ctx.tenant.ownerName,
      candidates: ownerCandidates,
      requirements: [
        "Re-authenticate within the last 10 minutes",
        "Recipient accepts the transfer explicitly",
        "The last owner cannot be removed",
        "Billing and contract records are reviewed",
      ],
      steps: [
        { label: "Select a recipient", state: "active" },
        { label: "Re-authenticate", state: "pending" },
        { label: "Recipient accepts", state: "pending" },
        { label: "Audit record written", state: "pending" },
      ],
      confirmDisabledReason:
        "Owner transfer requires re-authentication, recipient acceptance and an audited server transaction. This demo does not execute it.",
      warning: "Ownership transfer changes billing and export authority. Never complete it over a shared device.",
    },
    notes: [
      "Audit rows are append-only server records; the UI never edits or deletes them.",
      "Scoped support sessions expire automatically and remain visible while active.",
      "No unrestricted impersonation exists in this product.",
    ],
  };
}

// ---------------------------------------------------------------------------
// TN-11 — white-label request, configuration and release queue
// ---------------------------------------------------------------------------

export function buildWhiteLabel(ctx: TenantContextInput): WhiteLabelPayload {
  const profile = profileFor(ctx);
  const scope = buildScope(ctx);
  return {
    scope,
    request: profile.whiteLabel,
    steps: profile.whiteLabelSteps,
    config: profile.whiteLabelConfig,
    queue: profile.whiteLabelQueue,
    approval: {
      note: `Current state: ${stateLabel(profile.whiteLabel.status)}.`,
      disclaimer:
        "Store approval is not promised. Review timelines, policy decisions and outcomes belong to Apple and Google, not to DexSkill.",
      storePolicyNote:
        "Each store validates its own metadata, privacy answers and purchase policy. A successful build is not an approval.",
    },
    requestDisabledReason:
      "The add-on request is already recorded. New requests, package changes and builds require contract review and the platform pipeline.",
    configDisabledReason: profile.whiteLabelConfig.fieldsDisabledReason,
    limitations: [
      "This demo has no store credentials, signing service or build pipeline.",
      "No tenant-specific fork is created; eligible screens share one codebase and the same backend contracts.",
      "Universal web and mobile access remain available if a store rejects a package.",
    ],
  };
}

// ---------------------------------------------------------------------------
// Terminology helper (kept local so mocks do not depend on navigation code)
// ---------------------------------------------------------------------------

function terminologyFor(preset: TenantSeed["preset"]): {
  learner: string;
  instructor: string;
  course: string;
  group: string;
  organization: string;
} {
  switch (preset) {
    case "school":
      return { learner: "Student", instructor: "Teacher", course: "Subject", group: "Class", organization: "School" };
    case "higher_ed":
      return { learner: "Student", instructor: "Lecturer", course: "Course", group: "Class", organization: "Campus" };
    case "training_center":
      return { learner: "Participant", instructor: "Trainer", course: "Course", group: "Batch", organization: "Academy" };
    case "corporate":
      return { learner: "Employee", instructor: "Trainer", course: "Training", group: "Team", organization: "Company" };
    case "creator":
      return { learner: "Customer", instructor: "Mentor", course: "Course", group: "Cohort", organization: "Academy" };
    case "community":
      return { learner: "Member", instructor: "Mentor", course: "Class", group: "Group", organization: "Community" };
  }
}

/** Deterministic status labels used by the module catalog and white-label queue. */
export const WHITE_LABEL_STAGE_LABEL: Record<WhiteLabelStatus, string> = {
  draft: "Draft",
  requested: "Requested",
  review: "Contract review",
  quoted: "Quote issued",
  entitled: "Entitled",
  config_validated: "Configuration validated",
  queued: "Build queued",
  built: "Artifacts built",
  submission_ready: "Submission ready",
  submitted: "Submitted",
  approved: "Approved",
  rejected: "Rejected",
  released: "Released",
  withdrawn: "Withdrawn",
};

/** Shared demo clock exported for tests and evidence notes. */
export const TENANT_NOW = DEMO_NOW;
