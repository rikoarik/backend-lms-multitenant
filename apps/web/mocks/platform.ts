/**
 * SYNTHETIC_FE03_FIXTURE
 *
 * Deterministic platform-console fixtures for the authorized local demo only. Every tenant,
 * plan, invoice, usage number, incident, case, build and provider state below is invented.
 * This module is reachable only through the demo runtime and must never be presented as real.
 *
 * Privacy boundary: platform data never includes tenant-private grades, messages, media or AI
 * content. Owner emails are masked unless an active support grant authorizes the detail view.
 * Secrets are represented by a configured/missing state and a masked placeholder only.
 */
import type {
  ChartVM,
  CostSignalVM,
  MetricVM,
  PlatformAccessVM,
  PlatformBillingPayload,
  PlatformIncidentVM,
  PlatformModuleVM,
  PlatformModulesPayload,
  PlatformOverviewPayload,
  PlatformPlansPayload,
  PlatformServiceVM,
  PlatformSettingsPayload,
  PlatformSupportPayload,
  PlatformTenantDetailVM,
  PlatformTenantVM,
  PlatformTenantsPayload,
  PlatformUsagePayload,
  PlatformWhiteLabelPayload,
  PlatformRole,
  PlanLimitVM,
  PlanVersionVM,
  QueueItemVM,
  ReconciliationVM,
  RowVM,
  SupportAccessPanelVM,
  SupportCaseVM,
  SupportGrantVM,
  SupportScope,
  TableVM,
  TenantUsageVM,
  TimelineEventVM,
  UsageHealthVM,
  WhiteLabelBuildVM,
} from "@/lib/api/types";
import {
  formatMoneyMinor,
  isGrantExpired,
  lifecycleLabel,
  lifecycleTone,
  moduleLabel,
  platformAccess,
} from "@/lib/platform";

export const PLATFORM_FIXTURE_MARKER = "SYNTHETIC_FE03_FIXTURE";

/** Fixed demo clock: no dates drift between runs or screenshots. */
export const PLATFORM_NOW = "2026-12-03T09:00:00+07:00";
export const PLATFORM_NOW_LABEL = "2026-12-03 09:00 (Asia/Jakarta)";

/** Demo identities granted platform access and their presentation role. */
export const PLATFORM_ROLE_BY_USER: Record<string, PlatformRole> = {
  u_yusuf: "platform_admin",
  u_support: "support",
};

export function platformRoleFor(userId: string): PlatformRole | null {
  return PLATFORM_ROLE_BY_USER[userId] ?? null;
}

export const SUPPORT_SCOPE_OPTIONS: { value: SupportScope; label: string; detail: string }[] = [
  {
    value: "settings_read",
    label: "Tenant settings (read)",
    detail: "Organization name, branches, modules and branding configuration. Never learner records.",
  },
  {
    value: "members_read",
    label: "Member directory (read)",
    detail: "Names, roles and branch assignment. Contact details stay masked in the platform console.",
  },
  {
    value: "billing_read",
    label: "Billing records (read)",
    detail: "Invoices, plan version and renewal dates. No card data and no payment action.",
  },
];

export const SUPPORT_SCOPE_LABEL: Record<SupportScope, string> = {
  settings_read: "Tenant settings (read)",
  members_read: "Member directory (read)",
  billing_read: "Billing records (read)",
};

export const SUPPORT_EXPIRY_OPTIONS = [
  { value: "2", label: "2 hours" },
  { value: "4", label: "4 hours" },
  { value: "8", label: "8 hours (maximum)" },
];

export const SUPPORT_POLICY =
  "Support access needs an open case, a recorded reason, one bounded scope and an expiry of 2–8 hours. It is approved by the tenant owner or a second platform administrator, is visible to the tenant while active, and never grants impersonation, grading, payment or content editing.";

const masked = (email: string): string => {
  const [local = "", domain = ""] = email.split("@");
  return `${local.slice(0, 1)}***@${domain}`;
};

const number = (value: number): string => new Intl.NumberFormat("en-GB").format(value);

interface TenantSeed {
  id: string;
  name: string;
  slug: string;
  preset: PlatformTenantVM["preset"];
  lifecycle: PlatformTenantVM["lifecycle"];
  planName: string;
  ownerName: string;
  ownerEmail: string;
  learners: number;
  seats: number;
  renewalAt: string | null;
  renewalLabel: string;
  mrrMinor: number;
  storageGb: number | null;
  aiMessages: number | null;
  liveMinutes: number | null;
  exportJobs: number | null;
  moduleKeys: string[];
  note?: string;
}

const TENANT_SEEDS: TenantSeed[] = [
  {
    id: "t_nusantara",
    name: "Nusantara Institute",
    slug: "nusantara",
    preset: "school",
    lifecycle: "active",
    planName: "Growth",
    ownerName: "Rani Prameswari",
    ownerEmail: "rani@nusantara.example",
    learners: 1840,
    seats: 2000,
    renewalAt: "2027-01-14T23:59:59+07:00",
    renewalLabel: "2027-01-14",
    mrrMinor: 3400000,
    storageGb: 74,
    aiMessages: 5240,
    liveMinutes: 1860,
    exportJobs: 12,
    moduleKeys: ["learning", "assessment", "live", "school", "reports", "ai", "community"],
  },
  {
    id: "t_aurora",
    name: "Aurora Skills Academy",
    slug: "aurora",
    preset: "training_center",
    lifecycle: "active",
    planName: "Starter",
    ownerName: "Maya Anindita",
    ownerEmail: "maya@aurora.example",
    learners: 214,
    seats: 250,
    renewalAt: "2026-12-19T23:59:59+07:00",
    renewalLabel: "2026-12-19",
    mrrMinor: 1200000,
    storageGb: 18,
    aiMessages: 486,
    liveMinutes: 320,
    exportJobs: 4,
    moduleKeys: ["learning", "assessment", "live", "commerce", "reports", "ai"],
    note: "Media processing is degraded for this tenant.",
  },
  {
    id: "t_cendekia",
    name: "Cendekia University",
    slug: "cendekia",
    preset: "higher_ed",
    lifecycle: "trial",
    planName: "Scale",
    ownerName: "Prof. Adi Nugroho",
    ownerEmail: "adi@cendekia.example",
    learners: 0,
    seats: 500,
    renewalAt: "2026-12-11T23:59:59+07:00",
    renewalLabel: "Trial ends 2026-12-11",
    mrrMinor: 0,
    storageGb: 0,
    aiMessages: 0,
    liveMinutes: 0,
    exportJobs: 0,
    moduleKeys: ["learning", "assessment", "live", "higher_ed", "reports"],
    note: "Trial with no learners yet; assisted onboarding case SUP-1042 is open.",
  },
  {
    id: "t_rimba",
    name: "Rimba Labs",
    slug: "rimba",
    preset: "corporate",
    lifecycle: "past_due",
    planName: "Growth",
    ownerName: "Tika Suryani",
    ownerEmail: "tika@rimba.example",
    learners: 320,
    seats: 500,
    renewalAt: "2026-11-28T23:59:59+07:00",
    renewalLabel: "Overdue 2026-11-28",
    mrrMinor: 3400000,
    storageGb: 41,
    aiMessages: 902,
    liveMinutes: 240,
    exportJobs: 2,
    moduleKeys: ["learning", "assessment", "corporate", "reports", "automation"],
    note: "Invoice INV-PL-2026-0043 is pending verification.",
  },
  {
    id: "t_kolektif",
    name: "Kolektif Kreator",
    slug: "kolektif",
    preset: "creator",
    lifecycle: "active",
    planName: "Starter",
    ownerName: "Bima Prakoso",
    ownerEmail: "bima@kolektif.example",
    learners: 96,
    seats: 250,
    renewalAt: "2027-03-18T23:59:59+07:00",
    renewalLabel: "2027-03-18",
    mrrMinor: 1200000,
    storageGb: 12,
    aiMessages: 0,
    liveMinutes: 0,
    exportJobs: 0,
    moduleKeys: ["learning", "assessment", "commerce", "community", "reports"],
    note: "Android white-label build is awaiting platform review.",
  },
  {
    id: "t_komunitas",
    name: "Komunitas Belajar",
    slug: "komunitas",
    preset: "community",
    lifecycle: "suspended",
    planName: "Starter",
    ownerName: "Laras Ayu",
    ownerEmail: "laras@komunitas.example",
    learners: 412,
    seats: 500,
    renewalAt: null,
    renewalLabel: "Suspended 2026-11-30",
    mrrMinor: 1200000,
    storageGb: null,
    aiMessages: null,
    liveMinutes: 0,
    exportJobs: null,
    moduleKeys: ["learning", "live", "community", "reports"],
    note: "Suspended after an unresolved invoice dispute; usage feed stopped at suspension.",
  },
];

const LEARNER_QUOTA: Record<string, number> = { Starter: 250, Growth: 2000, Scale: 5000 };
const STORAGE_QUOTA: Record<string, number> = { Starter: 20, Growth: 100, Scale: 500 };
const AI_QUOTA: Record<string, number> = { Starter: 500, Growth: 5000, Scale: 25000 };

function tenantVM(seed: TenantSeed): PlatformTenantVM {
  return {
    id: seed.id,
    name: seed.name,
    slug: seed.slug,
    preset: seed.preset,
    lifecycle: seed.lifecycle,
    lifecycleLabel: lifecycleLabel(seed.lifecycle),
    planName: seed.planName,
    ownerName: seed.ownerName,
    ownerEmail: masked(seed.ownerEmail),
    learners: seed.learners,
    seats: seed.seats,
    seatsLabel: `${number(seed.learners)} / ${number(seed.seats)}`,
    renewalAt: seed.renewalAt,
    renewalLabel: seed.renewalLabel,
    mrrLabel: seed.mrrMinor === 0 ? "Trial · no invoice" : `${formatMoneyMinor(seed.mrrMinor, "IDR")} / month · example`,
    storageGb: seed.storageGb,
    aiMessages: seed.aiMessages,
    note: seed.note,
  };
}

export const PLATFORM_TENANTS: PlatformTenantVM[] = TENANT_SEEDS.map(tenantVM);

function tenantTable(rows: PlatformTenantVM[]): TableVM {
  return {
    caption: "Tenant records with lifecycle, plan, renewal and seat usage.",
    columns: [
      { key: "tenant", label: "Tenant", priority: "primary" },
      { key: "plan", label: "Plan" },
      { key: "lifecycle", label: "Lifecycle" },
      { key: "seats", label: "Learners / seats", align: "end" },
      { key: "renewal", label: "Renewal", priority: "meta" },
    ],
    rows: rows.map(
      (tenant): RowVM => ({
        id: tenant.id,
        href: `/platform/tenants?tenant=${tenant.slug}`,
        cells: {
          tenant: { text: tenant.name, sub: `/t/${tenant.slug}`, href: `/platform/tenants?tenant=${tenant.slug}` },
          plan: { text: tenant.planName },
          lifecycle: {
            text: tenant.lifecycleLabel,
            kind: "badge",
            tone: lifecycleTone(tenant.lifecycle),
          },
          seats: { text: tenant.seatsLabel },
          renewal: { text: tenant.renewalLabel },
        },
      }),
    ),
    total: rows.length,
    page: 1,
    pageSize: 25,
    emptyTitle: "No tenants match this filter",
    emptyDescription: "Change the lifecycle or preset filter to widen the list. No private tenant content is stored here.",
  };
}

// ---------------------------------------------------------------------------
// Support access grants
// ---------------------------------------------------------------------------

function seedGrant(
  input: Omit<SupportGrantVM, "active" | "state" | "stateLabel" | "scopeLabel" | "scopeNote">,
): SupportGrantVM {
  return {
    ...input,
    scopeLabel: SUPPORT_SCOPE_LABEL[input.scope],
    state: "requested",
    stateLabel: "Requested",
    active: false,
    scopeNote: SUPPORT_SCOPE_OPTIONS.find((option) => option.value === input.scope)?.detail ?? "",
  };
}

/** Deterministic grant seed; grants are cloned per runtime so an action never leaks across runs. */
export function seedSupportGrants(): SupportGrantVM[] {
  const grants: SupportGrantVM[] = [
    seedGrant({
      id: "sg_1042",
      caseId: "SUP-1042",
      tenantName: "Cendekia University",
      tenantSlug: "cendekia",
      scope: "settings_read",
      reason: "Assisted onboarding review of branch defaults.",
      requestedAt: "2026-12-03T08:42:00+07:00",
      expiresAt: "2026-12-03T12:42:00+07:00",
      approvedBy: "Prof. Adi Nugroho (tenant owner)",
    }),
    seedGrant({
      id: "sg_1044",
      caseId: "SUP-1044",
      tenantName: "Nusantara Institute",
      tenantSlug: "nusantara",
      scope: "members_read",
      reason: "Verify SSO directory group mapping.",
      requestedAt: "2026-12-03T08:50:00+07:00",
      expiresAt: "2026-12-03T16:50:00+07:00",
    }),
    seedGrant({
      id: "sg_1038",
      caseId: "SUP-1038",
      tenantName: "Kolektif Kreator",
      tenantSlug: "kolektif",
      scope: "billing_read",
      reason: "Reconcile a refunded invoice.",
      requestedAt: "2026-12-02T13:00:00+07:00",
      expiresAt: "2026-12-02T17:00:00+07:00",
      approvedBy: "Bima Prakoso (tenant owner)",
    }),
  ];
  return refreshGrants(
    grants.map((grant) => (grant.approvedBy ? { ...grant, state: "approved" as const } : grant)),
    PLATFORM_NOW,
  );
}

function refreshGrant(grant: SupportGrantVM, now: string): SupportGrantVM {
  if (grant.state === "requested" || grant.state === "denied") return { ...grant, active: false };
  if (grant.stateLabel === "Ended by operator") return { ...grant, active: false };
  const expired = isGrantExpired(grant.expiresAt, now);
  return {
    ...grant,
    active: !expired,
    state: expired ? "expired" : "active",
    stateLabel: expired ? "Expired" : "Active",
  };
}

export function refreshGrants(grants: SupportGrantVM[], now = PLATFORM_NOW): SupportGrantVM[] {
  return grants.map((grant) => refreshGrant(grant, now));
}

// ---------------------------------------------------------------------------
// Support cases and audit
// ---------------------------------------------------------------------------

export const SUPPORT_CASES: SupportCaseVM[] = [
  {
    id: "SUP-1042",
    tenantName: "Cendekia University",
    tenantSlug: "cendekia",
    subject: "Trial onboarding: roster CSV rejected",
    severity: "high",
    severityLabel: "High",
    status: "open",
    statusLabel: "Open",
    openedAt: "2026-12-03T08:30:00+07:00",
    updatedAt: "2026-12-03T08:52:00+07:00",
    assignee: "Dwi (support)",
    summary:
      "Roster import rejects rows whose branch column is empty. The tenant owner has been asked to re-export the CSV with branch codes.",
    scopeNote: "Case metadata only. Learner rows are never copied into the platform console.",
  },
  {
    id: "SUP-1043",
    tenantName: "Rimba Labs",
    tenantSlug: "rimba",
    subject: "Invoice past due — billing contact unreachable",
    severity: "normal",
    severityLabel: "Normal",
    status: "pending",
    statusLabel: "Pending tenant",
    openedAt: "2026-12-01T14:10:00+07:00",
    updatedAt: "2026-12-02T09:15:00+07:00",
    assignee: "Yusuf (platform admin)",
    summary: "Invoice INV-PL-2026-0043 is pending provider verification. Billing contact has not replied.",
    scopeNote: "Finance metadata only. No card data or bank details are shown.",
  },
  {
    id: "SUP-1044",
    tenantName: "Nusantara Institute",
    tenantSlug: "nusantara",
    subject: "SSO domain verification loop",
    severity: "normal",
    severityLabel: "Normal",
    status: "open",
    statusLabel: "Open",
    openedAt: "2026-12-02T16:05:00+07:00",
    updatedAt: "2026-12-03T08:50:00+07:00",
    assignee: "Dwi (support)",
    summary: "Domain verification returns to the DNS instructions page after a successful check.",
    scopeNote: "Configuration metadata only. Directory credentials are never displayed.",
  },
  {
    id: "SUP-1040",
    tenantName: "Komunitas Belajar",
    tenantSlug: "komunitas",
    subject: "Suspension appeal — export request",
    severity: "high",
    severityLabel: "High",
    status: "pending",
    statusLabel: "Pending approval",
    openedAt: "2026-11-30T10:20:00+07:00",
    updatedAt: "2026-12-01T11:00:00+07:00",
    assignee: "Yusuf (platform admin)",
    summary: "The tenant asks for a read-only export of its own data before the suspension review completes.",
    scopeNote: "Export scope is decided by the tenant owner and the platform; no content is previewed here.",
  },
  {
    id: "SUP-1038",
    tenantName: "Kolektif Kreator",
    tenantSlug: "kolektif",
    subject: "White-label build rejected by store metadata",
    severity: "normal",
    severityLabel: "Normal",
    status: "resolved",
    statusLabel: "Resolved",
    openedAt: "2026-11-26T09:40:00+07:00",
    updatedAt: "2026-11-28T15:30:00+07:00",
    assignee: "Dwi (support)",
    summary: "Store review rejected a listing claim. The tenant rewrote the description; a new build is queued.",
    scopeNote: "Store metadata only. App binaries and signing keys stay outside the platform console.",
  },
];

const PLATFORM_AUDIT: TimelineEventVM[] = [
  {
    id: "pa_01",
    actor: "Yusuf (platform admin)",
    action: "approved support access",
    target: "SUP-1042 · Cendekia University · tenant settings (read)",
    at: "2026-12-03T08:42:00+07:00",
    scope: "case:SUP-1042",
    reason: "Assisted onboarding review requested by the tenant owner.",
  },
  {
    id: "pa_02",
    actor: "Dwi (support)",
    action: "requested support access",
    target: "SUP-1044 · Nusantara Institute · member directory (read)",
    at: "2026-12-03T08:50:00+07:00",
    scope: "case:SUP-1044",
    reason: "Verify SSO directory group mapping.",
  },
  {
    id: "pa_03",
    actor: "System",
    action: "expired support access",
    target: "SUP-1038 · Kolektif Kreator · billing records (read)",
    at: "2026-12-02T17:00:00+07:00",
    scope: "case:SUP-1038",
    reason: "Expiry reached; the grant is no longer active.",
  },
  {
    id: "pa_04",
    actor: "Yusuf (platform admin)",
    action: "recorded a lifecycle review",
    target: "Komunitas Belajar · suspended",
    at: "2026-12-01T11:05:00+07:00",
    scope: "tenant:komunitas",
    reason: "Unresolved invoice dispute; suspension recorded after tenant notice.",
  },
  {
    id: "pa_05",
    actor: "System",
    action: "opened a reconciliation follow-up",
    target: "INV-PL-2026-0043 · Rimba Labs",
    at: "2026-11-29T08:00:00+07:00",
    scope: "billing:platform",
    reason: "Provider verification is still pending.",
  },
];

// ---------------------------------------------------------------------------
// Plans
// ---------------------------------------------------------------------------

const LIMITS = {
  starter: [
    { key: "learners", label: "Active learners", value: 250, valueLabel: "250" },
    { key: "storage_gb", label: "Media storage", value: 20, valueLabel: "20 GB" },
    { key: "ai_messages", label: "AI messages / month", value: 500, valueLabel: "500" },
  ] satisfies PlanLimitVM[],
  growth5: [
    { key: "learners", label: "Active learners", value: 2000, valueLabel: "2,000" },
    { key: "storage_gb", label: "Media storage", value: 100, valueLabel: "100 GB" },
    { key: "ai_messages", label: "AI messages / month", value: 5000, valueLabel: "5,000" },
  ] satisfies PlanLimitVM[],
  growth6: [
    { key: "learners", label: "Active learners", value: 2000, valueLabel: "2,000" },
    { key: "storage_gb", label: "Media storage", value: 100, valueLabel: "100 GB" },
    { key: "ai_messages", label: "AI messages / month", value: 7500, valueLabel: "7,500" },
  ] satisfies PlanLimitVM[],
  scale: [
    { key: "learners", label: "Active learners", value: 10000, valueLabel: "10,000" },
    { key: "storage_gb", label: "Media storage", value: 500, valueLabel: "500 GB" },
    { key: "ai_messages", label: "AI messages / month", value: 25000, valueLabel: "25,000" },
  ] satisfies PlanLimitVM[],
};

export const PLATFORM_PLANS: PlanVersionVM[] = [
  {
    id: "plan_starter_v3",
    planId: "starter",
    planName: "Starter",
    version: 3,
    versionLabel: "Starter v3",
    status: "published",
    statusLabel: "Published",
    effectiveAt: "2026-04-01T00:00:00+07:00",
    effectiveLabel: "2026-04-01",
    limits: LIMITS.starter,
    modules: ["learning", "assessment", "live", "commerce", "reports"],
    note: "Entry plan for pilots and small academies.",
  },
  {
    id: "plan_growth_v5",
    planId: "growth",
    planName: "Growth",
    version: 5,
    versionLabel: "Growth v5",
    status: "published",
    statusLabel: "Published",
    effectiveAt: "2026-06-01T00:00:00+07:00",
    effectiveLabel: "2026-06-01",
    limits: LIMITS.growth5,
    modules: ["learning", "assessment", "live", "commerce", "reports", "school", "corporate", "ai"],
    note: "Current published Growth version for Nusantara and Rimba.",
  },
  {
    id: "plan_growth_v6",
    planId: "growth",
    planName: "Growth",
    version: 6,
    versionLabel: "Growth v6",
    status: "draft",
    statusLabel: "Draft",
    effectiveAt: "2027-02-01T00:00:00+07:00",
    effectiveLabel: "2027-02-01",
    limits: LIMITS.growth6,
    modules: ["learning", "assessment", "live", "commerce", "reports", "school", "corporate", "ai", "automation"],
    note: "Draft: adds Automation and raises the AI message allowance.",
  },
  {
    id: "plan_scale_v2",
    planId: "scale",
    planName: "Scale",
    version: 2,
    versionLabel: "Scale v2",
    status: "draft",
    statusLabel: "Draft",
    effectiveAt: "2027-01-01T00:00:00+07:00",
    effectiveLabel: "2027-01-01",
    limits: LIMITS.scale,
    modules: ["learning", "assessment", "live", "commerce", "reports", "higher_ed", "white_label"],
    note: "Draft: higher-education and white-label review entitlements.",
  },
];

function planTable(plans: PlanVersionVM[]): TableVM {
  return {
    caption: "Plan versions with status, effective date and core limits.",
    columns: [
      { key: "plan", label: "Plan version", priority: "primary" },
      { key: "status", label: "Status" },
      { key: "effective", label: "Effective" },
      { key: "learners", label: "Learners", align: "end" },
      { key: "storage", label: "Storage", align: "end" },
      { key: "ai", label: "AI messages", align: "end", priority: "meta" },
    ],
    rows: plans.map((plan) => ({
      id: plan.id,
      cells: {
        plan: { text: plan.versionLabel, sub: plan.note },
        status: {
          text: plan.statusLabel,
          kind: "badge",
          tone: plan.status === "published" ? "success" : plan.status === "draft" ? "info" : "neutral",
        },
        effective: { text: plan.effectiveLabel },
        learners: { text: plan.limits.find((limit) => limit.key === "learners")?.valueLabel ?? "—" },
        storage: { text: plan.limits.find((limit) => limit.key === "storage_gb")?.valueLabel ?? "—" },
        ai: { text: plan.limits.find((limit) => limit.key === "ai_messages")?.valueLabel ?? "—" },
      },
    })),
    total: plans.length,
    page: 1,
    pageSize: 25,
    emptyTitle: "No plan versions",
    emptyDescription: "No plan version is defined yet. Plans come from server configuration, never from the UI.",
  };
}

// ---------------------------------------------------------------------------
// Modules
// ---------------------------------------------------------------------------

const MODULE_SEEDS: {
  key: string;
  category: string;
  description: string;
  status: PlatformModuleVM["status"];
  dependencies: string[];
  activationImpact: string[];
}[] = [
  {
    key: "learning",
    category: "Core learning",
    description: "Courses, offerings, enrollment, content delivery and progress.",
    status: "enabled",
    dependencies: [],
    activationImpact: ["Core module; every other module depends on it."],
  },
  {
    key: "assessment",
    category: "Core learning",
    description: "Question bank, assessments, attempts, grading and grade publication.",
    status: "enabled",
    dependencies: [],
    activationImpact: ["Assessment history is retained if the module is later disabled."],
  },
  {
    key: "live",
    category: "Delivery",
    description: "Scheduled live sessions, rooms and attendance review.",
    status: "enabled",
    dependencies: [],
    activationImpact: ["Requires a live provider connection before any room can open."],
  },
  {
    key: "media",
    category: "Delivery",
    description: "Uploaded media, processing pipeline, captions and protected playback.",
    status: "enabled",
    dependencies: [],
    activationImpact: ["White-label builds read store assets from this module."],
  },
  {
    key: "commerce",
    category: "Revenue",
    description: "Tenant course sales, pricing, orders and refunds.",
    status: "enabled",
    dependencies: ["learning"],
    activationImpact: ["Course commerce is separate from platform subscription billing."],
  },
  {
    key: "ai",
    category: "Assistance",
    description: "AI authoring, learner tutor and review assistance under tenant policy.",
    status: "enabled",
    dependencies: ["learning"],
    activationImpact: ["AI usage is metered per tenant; provider cost is estimated, not invoiced here."],
  },
  {
    key: "school",
    category: "Preset",
    description: "Academic years, classes, attendance, report cards and guardians.",
    status: "available",
    dependencies: ["learning", "assessment"],
    activationImpact: ["Enabling adds preset-specific navigation for school tenants only."],
  },
  {
    key: "higher_ed",
    category: "Preset",
    description: "Study programs, semesters, credit units and semester grade reports.",
    status: "available",
    dependencies: ["learning", "assessment"],
    activationImpact: ["Enabling adds semester configuration and credit-unit reporting."],
  },
  {
    key: "corporate",
    category: "Preset",
    description: "Employee groups, training assignments and competency evidence.",
    status: "available",
    dependencies: ["learning"],
    activationImpact: ["Enabling adds supervisor views and compliance reports."],
  },
  {
    key: "community",
    category: "Preset",
    description: "Groups, events, discussion and opt-in leaderboards.",
    status: "available",
    dependencies: ["learning"],
    activationImpact: ["Moderation policy must be configured before members can post."],
  },
  {
    key: "automation",
    category: "Operations",
    description: "Scheduled rules, reminders and event-driven tasks.",
    status: "available",
    dependencies: ["learning"],
    activationImpact: ["Automation jobs run under the tenant's quota and are audited."],
  },
  {
    key: "white_label",
    category: "Operations",
    description: "Tenant-branded app packaging, build and release tracking.",
    status: "locked",
    dependencies: ["media"],
    activationImpact: ["Requires a signed contract and store metadata review; never self-serve."],
  },
  {
    key: "reports",
    category: "Operations",
    description: "Operational, learning and compliance reporting with export jobs.",
    status: "enabled",
    dependencies: [],
    activationImpact: ["Exports need an authorized server job and a signed link."],
  },
  {
    key: "integrations",
    category: "Operations",
    description: "SSO, directory sync, webhooks and approved third-party connections.",
    status: "available",
    dependencies: [],
    activationImpact: ["Each integration needs a provider review and a tenant-bound secret."],
  },
];

const MODULES: PlatformModuleVM[] = MODULE_SEEDS.map((seed) => {
  const name = moduleLabel(seed.key);
  const dependents = MODULE_SEEDS.filter((node) => node.dependencies.includes(seed.key)).map((node) => node.key);
  const using = TENANT_SEEDS.filter((tenant) => tenant.moduleKeys.includes(seed.key));
  return {
    key: seed.key,
    name,
    category: seed.category,
    description: seed.description,
    status: seed.status,
    statusLabel: seed.status === "enabled" ? "Enabled" : seed.status === "available" ? "Available" : "Locked",
    dependencies: seed.dependencies,
    dependents,
    tenantsUsing: using.length,
    tenantSlugs: using.map((tenant) => tenant.slug),
    activationImpact: [
      ...seed.activationImpact,
      using.length === 0
        ? "No tenant currently uses this module."
        : `${using.length} tenant${using.length === 1 ? "" : "s"} already use this module: ${using.map((tenant) => tenant.name).join(", ")}.`,
      dependents.length === 0
        ? "No other module depends on it."
        : `Disabling it would block: ${dependents.map(moduleLabel).join(", ")}.`,
    ],
  };
});

// ---------------------------------------------------------------------------
// Billing reconciliation
// ---------------------------------------------------------------------------

const RECONCILIATION: ReconciliationVM[] = [
  {
    invoiceId: "INV-PL-2026-0041",
    tenantName: "Nusantara Institute",
    tenantSlug: "nusantara",
    period: "2026-11",
    amountMinor: 3400000,
    currency: "IDR",
    amountLabel: formatMoneyMinor(3400000, "IDR"),
    status: "verified",
    statusLabel: "Verified",
    providerRef: "prov_syn_9f21",
    dueAt: "2026-11-14",
  },
  {
    invoiceId: "INV-PL-2026-0042",
    tenantName: "Aurora Skills Academy",
    tenantSlug: "aurora",
    period: "2026-11",
    amountMinor: 1200000,
    currency: "IDR",
    amountLabel: formatMoneyMinor(1200000, "IDR"),
    status: "verified",
    statusLabel: "Verified",
    providerRef: "prov_syn_7c02",
    dueAt: "2026-11-14",
  },
  {
    invoiceId: "INV-PL-2026-0043",
    tenantName: "Rimba Labs",
    tenantSlug: "rimba",
    period: "2026-11",
    amountMinor: 3400000,
    currency: "IDR",
    amountLabel: formatMoneyMinor(3400000, "IDR"),
    status: "pending",
    statusLabel: "Pending verification",
    providerRef: null,
    dueAt: "2026-11-28",
    note: "Provider verification has not returned. This is not a payment confirmation.",
  },
  {
    invoiceId: "INV-PL-2026-0044",
    tenantName: "Cendekia University",
    tenantSlug: "cendekia",
    period: "2026-12",
    amountMinor: 8900000,
    currency: "IDR",
    amountLabel: formatMoneyMinor(8900000, "IDR"),
    status: "pending",
    statusLabel: "Pending verification",
    providerRef: null,
    dueAt: "2026-12-11",
    note: "Quoted trial conversion. Commercial pricing is not approved.",
  },
  {
    invoiceId: "INV-PL-2026-0039",
    tenantName: "Kolektif Kreator",
    tenantSlug: "kolektif",
    period: "2026-10",
    amountMinor: 1200000,
    currency: "IDR",
    amountLabel: formatMoneyMinor(1200000, "IDR"),
    status: "failed",
    statusLabel: "Failed",
    providerRef: "prov_syn_31ab",
    dueAt: "2026-10-14",
    note: "Provider declined. The tenant was asked to retry; no charge is shown here.",
  },
  {
    invoiceId: "INV-PL-2026-0036",
    tenantName: "Komunitas Belajar",
    tenantSlug: "komunitas",
    period: "2026-09",
    amountMinor: 1200000,
    currency: "IDR",
    amountLabel: formatMoneyMinor(1200000, "IDR"),
    status: "refunded",
    statusLabel: "Refunded",
    providerRef: "prov_syn_55de",
    dueAt: "2026-09-14",
    note: "Refund confirmed before the suspension review opened.",
  },
];

function billingTable(rows: ReconciliationVM[]): TableVM {
  return {
    caption: "Platform subscription invoices with reconciliation status.",
    columns: [
      { key: "invoice", label: "Invoice", priority: "primary" },
      { key: "tenant", label: "Tenant" },
      { key: "period", label: "Period" },
      { key: "amount", label: "Amount", align: "end" },
      { key: "status", label: "Status" },
      { key: "provider", label: "Provider entry", priority: "meta" },
    ],
    rows: rows.map((row) => ({
      id: row.invoiceId,
      cells: {
        invoice: { text: row.invoiceId, kind: "mono", sub: `Due ${row.dueAt}` },
        tenant: { text: row.tenantName, sub: `/t/${row.tenantSlug}` },
        period: { text: row.period },
        amount: { text: row.amountLabel },
        status: {
          text: row.statusLabel,
          kind: "badge",
          tone:
            row.status === "verified"
              ? "success"
              : row.status === "pending"
                ? "warning"
                : row.status === "failed"
                  ? "danger"
                  : "neutral",
        },
        provider: { text: row.providerRef ?? "Not recorded", kind: row.providerRef ? "mono" : "text" },
      },
    })),
    total: rows.length,
    page: 1,
    pageSize: 25,
    emptyTitle: "No reconciliation rows",
    emptyDescription: "No invoice has been issued for this period. Nothing is invented when the ledger is empty.",
  };
}

// ---------------------------------------------------------------------------
// Usage and health
// ---------------------------------------------------------------------------

function quotaFor(planName: string, key: "learners" | "storage" | "ai"): number {
  if (key === "learners") return LEARNER_QUOTA[planName] ?? 0;
  if (key === "storage") return STORAGE_QUOTA[planName] ?? 0;
  return AI_QUOTA[planName] ?? 0;
}

const USAGE: TenantUsageVM[] = TENANT_SEEDS.map((seed) => {
  const overQuota: string[] = [];
  if (seed.storageGb !== null && seed.storageGb > quotaFor(seed.planName, "storage")) overQuota.push("Media storage");
  if (seed.aiMessages !== null && seed.aiMessages > quotaFor(seed.planName, "ai")) overQuota.push("AI messages");
  return {
    tenantId: seed.id,
    tenantName: seed.name,
    slug: seed.slug,
    learners: seed.learners,
    storageGb: seed.storageGb,
    aiMessages: seed.aiMessages,
    liveMinutes: seed.liveMinutes,
    exportJobs: seed.exportJobs,
    quota: {
      learners: quotaFor(seed.planName, "learners"),
      storageGb: quotaFor(seed.planName, "storage"),
      aiMessages: quotaFor(seed.planName, "ai"),
    },
    overQuota,
    note:
      seed.storageGb === null
        ? "Usage feed stopped at suspension. The value is unknown, not zero."
        : seed.lifecycle === "trial"
          ? "Trial tenant with no consumption yet: the zeros are reported values."
          : undefined,
  };
});

function usageTable(rows: TenantUsageVM[]): TableVM {
  return {
    caption: "Per-tenant usage. A dash means the value is not reported; zero is a reported zero.",
    columns: [
      { key: "tenant", label: "Tenant", priority: "primary" },
      { key: "learners", label: "Learners", align: "end" },
      { key: "storage", label: "Storage", align: "end" },
      { key: "ai", label: "AI messages", align: "end" },
      { key: "live", label: "Live minutes", align: "end", priority: "meta" },
      { key: "exports", label: "Export jobs", align: "end", priority: "meta" },
    ],
    rows: rows.map((row) => ({
      id: row.tenantId,
      cells: {
        tenant: {
          text: row.tenantName,
          sub: row.overQuota.length > 0 ? `Over quota: ${row.overQuota.join(", ")}` : undefined,
        },
        learners: { text: row.learners === null ? "Not reported" : number(row.learners) },
        storage: {
          text: row.storageGb === null ? "Not reported" : `${row.storageGb} / ${row.quota.storageGb} GB`,
        },
        ai: {
          text: row.aiMessages === null ? "Not reported" : `${number(row.aiMessages)} / ${number(row.quota.aiMessages)}`,
          kind: row.overQuota.includes("AI messages") ? "badge" : "text",
          tone: row.overQuota.includes("AI messages") ? "warning" : "neutral",
        },
        live: { text: row.liveMinutes === null ? "Not reported" : number(row.liveMinutes) },
        exports: { text: row.exportJobs === null ? "Not reported" : number(row.exportJobs) },
      },
    })),
    total: rows.length,
    page: 1,
    pageSize: 25,
    emptyTitle: "No usage reported",
    emptyDescription: "No metering feed is connected for this period. Missing values are not rendered as zero.",
  };
}

const SERVICES: PlatformServiceVM[] = [
  {
    id: "svc_api",
    name: "API",
    status: "operational",
    statusLabel: "Operational",
    checkedAt: "2026-12-03T08:58:00+07:00",
  },
  {
    id: "svc_identity",
    name: "Identity",
    status: "operational",
    statusLabel: "Operational",
    checkedAt: "2026-12-03T08:58:00+07:00",
  },
  {
    id: "svc_media",
    name: "Media",
    status: "degraded",
    statusLabel: "Degraded",
    checkedAt: "2026-12-03T08:58:00+07:00",
    scopeNote: "Affected scope: Aurora Skills Academy media processing only. Playback is unaffected.",
  },
  {
    id: "svc_live",
    name: "Live",
    status: "operational",
    statusLabel: "Operational",
    checkedAt: "2026-12-03T08:58:00+07:00",
  },
  {
    id: "svc_ai",
    name: "AI",
    status: "operational",
    statusLabel: "Operational",
    checkedAt: "2026-12-03T08:58:00+07:00",
  },
  {
    id: "svc_exports",
    name: "Exports",
    status: "operational",
    statusLabel: "Operational",
    checkedAt: "2026-12-03T08:58:00+07:00",
  },
];

const INCIDENTS: PlatformIncidentVM[] = [
  {
    id: "inc_media_01",
    service: "Media",
    severity: "minor",
    severityLabel: "Minor",
    startedAt: "2026-12-03T07:40:00+07:00",
    resolvedAt: null,
    scope: "Aurora Skills Academy — media processing",
    summary: "Thumbnail generation is delayed; publishing and playback continue to work.",
  },
  {
    id: "inc_live_02",
    service: "Live",
    severity: "major",
    severityLabel: "Major",
    startedAt: "2026-11-28T19:10:00+07:00",
    resolvedAt: "2026-11-28T19:52:00+07:00",
    scope: "Nusantara Institute — Jakarta campus live rooms",
    summary: "Two rooms reconnected automatically; attendance was reconciled from the server log.",
  },
  {
    id: "inc_ai_03",
    service: "AI",
    severity: "minor",
    severityLabel: "Minor",
    startedAt: "2026-11-30T10:00:00+07:00",
    resolvedAt: "2026-11-30T10:20:00+07:00",
    scope: "All tenants — AI queue",
    summary: "Queue latency recovered without data loss.",
  },
];

const COST_SIGNALS: CostSignalVM[] = [
  {
    id: "cost_ai",
    label: "AI message cost (all tenants)",
    valueLabel: formatMoneyMinor(1850000, "IDR"),
    estimated: true,
    methodNote:
      "Estimated from the synthetic message count and a placeholder per-message rate. Not a provider invoice.",
  },
  {
    id: "cost_media",
    label: "Media storage cost (all tenants)",
    valueLabel: formatMoneyMinor(920000, "IDR"),
    estimated: true,
    methodNote: "Estimated from reported storage and a placeholder per-GB rate. Not a provider invoice.",
  },
  {
    id: "cost_live",
    label: "Live minute cost (all tenants)",
    valueLabel: null,
    estimated: true,
    methodNote: "The live provider usage feed is not connected, so no amount is shown. This is not zero.",
  },
];

// ---------------------------------------------------------------------------
// White-label builds
// ---------------------------------------------------------------------------

const BUILDS: WhiteLabelBuildVM[] = [
  {
    id: "WL-3001",
    tenantName: "Kolektif Kreator",
    tenantSlug: "kolektif",
    packageName: "Kolektif Kreator iOS",
    platform: "iOS",
    status: "review",
    statusLabel: "Store review",
    submittedAt: "2026-11-26",
    updatedAt: "2026-12-02",
    note: "Metadata review in progress. Store approval is external and not promised.",
    tone: "info",
  },
  {
    id: "WL-3002",
    tenantName: "Kolektif Kreator",
    tenantSlug: "kolektif",
    packageName: "Kolektif Kreator Android",
    platform: "Android",
    status: "requested",
    statusLabel: "Requested",
    submittedAt: "2026-12-01",
    updatedAt: "2026-12-01",
    note: "Queued behind the iOS review. No build has started.",
    tone: "neutral",
  },
  {
    id: "WL-2998",
    tenantName: "Nusantara Institute",
    tenantSlug: "nusantara",
    packageName: "Nusantara Institute iOS",
    platform: "iOS",
    status: "released",
    statusLabel: "Released",
    submittedAt: "2026-10-02",
    updatedAt: "2026-11-15",
    note: "Version 1.4.2 released to the store by the account holder.",
    tone: "success",
  },
  {
    id: "WL-2995",
    tenantName: "Rimba Labs",
    tenantSlug: "rimba",
    packageName: "Rimba Labs Android",
    platform: "Android",
    status: "blocked",
    statusLabel: "Blocked",
    submittedAt: "2026-10-20",
    updatedAt: "2026-11-28",
    note: "Blocked: entitlement lapsed while the invoice is past due. Contract review is required.",
    tone: "warning",
  },
  {
    id: "WL-2992",
    tenantName: "Aurora Skills Academy",
    tenantSlug: "aurora",
    packageName: "Aurora Skills Android",
    platform: "Android",
    status: "rejected",
    statusLabel: "Store rejected",
    submittedAt: "2026-09-18",
    updatedAt: "2026-10-04",
    note: "Store rejected a listing claim. A new request is required after the metadata is corrected.",
    tone: "danger",
  },
];

function buildTable(rows: WhiteLabelBuildVM[]): TableVM {
  return {
    caption: "White-label request, build and release queue.",
    columns: [
      { key: "package", label: "Package", priority: "primary" },
      { key: "tenant", label: "Tenant" },
      { key: "platform", label: "Platform" },
      { key: "status", label: "Status" },
      { key: "updated", label: "Last update", priority: "meta" },
    ],
    rows: rows.map((row) => ({
      id: row.id,
      cells: {
        package: { text: row.packageName, sub: row.id },
        tenant: { text: row.tenantName, sub: `/t/${row.tenantSlug}` },
        platform: { text: row.platform },
        status: { text: row.statusLabel, kind: "badge", tone: row.tone },
        updated: { text: row.updatedAt },
      },
    })),
    total: rows.length,
    page: 1,
    pageSize: 25,
    emptyTitle: "No white-label requests",
    emptyDescription: "No request is queued. A request needs a signed contract before any build starts.",
  };
}

// ---------------------------------------------------------------------------
// Settings (secrets are never carried)
// ---------------------------------------------------------------------------

const CONFIG_GROUPS: PlatformSettingsPayload["groups"] = [
  {
    id: "identity",
    label: "Identity",
    description: "SSO metadata, signing certificates and directory sync.",
    rows: [
      {
        id: "cfg_sso",
        label: "SSO signing certificate",
        description: "Used to verify SAML assertions for platform staff.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-01T10:20:00+07:00",
        lastVerifiedLabel: "2026-12-01 10:20",
        owner: "Identity owner",
        secret: { state: "configured", masked: "•••• 8a1c" },
        actionLabel: "Rotate certificate",
        actionDisabledReason:
          "Rotation needs the certificate store and a maintenance window; not connected in this demo.",
        rotationDisabledReason:
          "Rotation is disabled: no secret store is connected and no certificate can be issued.",
      },
      {
        id: "cfg_directory",
        label: "Directory sync",
        description: "Scheduled group and membership import from the identity provider.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-02T02:00:00+07:00",
        lastVerifiedLabel: "2026-12-02 02:00",
        owner: "Identity owner",
        secret: null,
        actionLabel: "Run verification",
        actionDisabledReason: "Verification needs the identity provider connection; not connected in this demo.",
      },
    ],
  },
  {
    id: "email",
    label: "Email",
    description: "Transactional email credentials and sender authentication.",
    rows: [
      {
        id: "cfg_smtp",
        label: "SMTP credential",
        description: "Sends invitations, resets and receipts.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-11-29T09:10:00+07:00",
        lastVerifiedLabel: "2026-11-29 09:10",
        owner: "Platform operations",
        secret: { state: "configured", masked: "•••• 4f2a" },
        actionLabel: "Rotate credential",
        actionDisabledReason: "Rotation requires the secret store; not connected in this demo.",
        rotationDisabledReason:
          "Rotation is disabled: the demo has no secret store and never receives a credential value.",
      },
      {
        id: "cfg_dmarc",
        label: "DMARC record",
        description: "Sender policy published for the platform domain.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-11-20T12:00:00+07:00",
        lastVerifiedLabel: "2026-11-20 12:00",
        owner: "Platform operations",
        secret: null,
        actionLabel: "Re-check DNS",
        actionDisabledReason: "DNS verification needs a public resolver check; not connected in this demo.",
      },
    ],
  },
  {
    id: "payments",
    label: "Payments",
    description: "Subscription billing provider credentials. Tenant course commerce is a separate ledger.",
    rows: [
      {
        id: "cfg_pay_key",
        label: "Payment provider key",
        description: "Authorizes subscription invoice and refund calls.",
        state: "missing",
        stateLabel: "Not configured",
        lastVerifiedAt: null,
        lastVerifiedLabel: "Never verified",
        owner: "Finance systems",
        secret: { state: "missing", masked: null },
        actionLabel: "Configure provider",
        actionDisabledReason:
          "A provider key requires an approved contract and a secret store; not available in this demo.",
        rotationDisabledReason: "Rotation is disabled: no key is configured.",
      },
      {
        id: "cfg_pay_webhook",
        label: "Webhook signing secret",
        description: "Verifies invoice and refund events before they touch entitlements.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-01T16:40:00+07:00",
        lastVerifiedLabel: "2026-12-01 16:40",
        owner: "Finance systems",
        secret: { state: "configured", masked: "•••• 9b3d" },
        actionLabel: "Rotate secret",
        actionDisabledReason: "Rotation needs the secret store and a replay-protection review; not connected.",
        rotationDisabledReason: "Rotation is disabled: the demo never reads or writes a webhook secret.",
      },
    ],
  },
  {
    id: "ai",
    label: "AI",
    description: "Provider credentials and tenant budget policy.",
    rows: [
      {
        id: "cfg_ai_key",
        label: "AI provider key",
        description: "Used for authoring and learner assistance under tenant policy.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-03T07:30:00+07:00",
        lastVerifiedLabel: "2026-12-03 07:30",
        owner: "AI operations",
        secret: { state: "configured", masked: "•••• 2c7e" },
        actionLabel: "Verify provider",
        actionDisabledReason:
          "Verification needs a live provider connection and a credential; this demo has neither, so nothing is read.",
        rotationDisabledReason: "Rotation is disabled: the demo never receives a provider credential value.",
      },
      {
        id: "cfg_ai_budget",
        label: "Tenant budget policy",
        description: "Per-tenant message allowance and overage behaviour.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-02T18:10:00+07:00",
        lastVerifiedLabel: "2026-12-02 18:10",
        owner: "AI operations",
        secret: null,
        actionLabel: "Edit policy",
        actionDisabledReason: "Policy changes require a server diff and audit; the console is read-only in this demo.",
      },
    ],
  },
  {
    id: "media",
    label: "Media",
    description: "Object storage, processing pipeline and protected playback.",
    rows: [
      {
        id: "cfg_media_store",
        label: "Storage credential",
        description: "Signs private media uploads and playback URLs.",
        state: "expired",
        stateLabel: "Expired",
        lastVerifiedAt: "2026-11-18T08:00:00+07:00",
        lastVerifiedLabel: "2026-11-18 08:00",
        owner: "Media operations",
        secret: { state: "configured", masked: "•••• 6d10" },
        actionLabel: "Rotate credential",
        actionDisabledReason: "Rotation needs the secret store; not connected in this demo.",
        rotationDisabledReason: "Rotation is disabled: an expired credential cannot be replaced from the console.",
      },
      {
        id: "cfg_media_cdn",
        label: "CDN playback token",
        description: "Scopes expiring playback links per tenant.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-01T09:45:00+07:00",
        lastVerifiedLabel: "2026-12-01 09:45",
        owner: "Media operations",
        secret: { state: "configured", masked: "•••• 5e08" },
        actionLabel: "Rotate token",
        actionDisabledReason: "Rotation needs the secret store; not connected in this demo.",
        rotationDisabledReason: "Rotation is disabled: the demo never handles a playback token.",
      },
    ],
  },
  {
    id: "live",
    label: "Live",
    description: "Real-time signaling and TURN credentials.",
    rows: [
      {
        id: "cfg_live_signaling",
        label: "Signaling key",
        description: "Issues short-lived room tokens after an access check.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-02T11:15:00+07:00",
        lastVerifiedLabel: "2026-12-02 11:15",
        owner: "Live operations",
        secret: { state: "configured", masked: "•••• 0e55" },
        actionLabel: "Rotate key",
        actionDisabledReason: "Rotation needs the secret store; not connected in this demo.",
        rotationDisabledReason: "Rotation is disabled: the demo never receives a signaling key.",
      },
      {
        id: "cfg_live_turn",
        label: "TURN credential",
        description: "Relays media when a direct connection fails.",
        state: "degraded",
        stateLabel: "Degraded",
        lastVerifiedAt: "2026-12-03T06:20:00+07:00",
        lastVerifiedLabel: "2026-12-03 06:20",
        owner: "Live operations",
        secret: { state: "configured", masked: "•••• 3a91" },
        actionLabel: "Verify relay",
        actionDisabledReason: "Verification needs the relay endpoint; not connected in this demo.",
        rotationDisabledReason: "Rotation is disabled: a degraded relay needs vendor investigation first.",
      },
    ],
  },
  {
    id: "exports",
    label: "Exports",
    description: "Signed export jobs for tenants and platform reporting.",
    rows: [
      {
        id: "cfg_export_key",
        label: "Export signing key",
        description: "Signs expiring download links for authorized exports.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-11-25T14:00:00+07:00",
        lastVerifiedLabel: "2026-11-25 14:00",
        owner: "Platform operations",
        secret: { state: "configured", masked: "•••• 7a44" },
        actionLabel: "Rotate key",
        actionDisabledReason: "Rotation needs the secret store and a job-drain plan; not connected.",
        rotationDisabledReason: "Rotation is disabled: active export jobs must drain before a key change.",
      },
      {
        id: "cfg_export_job",
        label: "Export worker",
        description: "Executes authorized export jobs outside the request path.",
        state: "missing",
        stateLabel: "Not configured",
        lastVerifiedAt: null,
        lastVerifiedLabel: "Never verified",
        owner: "Platform operations",
        secret: null,
        actionLabel: "Verify worker",
        actionDisabledReason: "No export worker is connected in this demo, so export actions stay disabled.",
      },
    ],
  },
  {
    id: "security",
    label: "Security",
    description: "Audit delivery and platform recovery controls.",
    rows: [
      {
        id: "cfg_audit_sink",
        label: "Audit log sink",
        description: "Append-only delivery of platform and tenant audit events.",
        state: "configured",
        stateLabel: "Configured",
        lastVerifiedAt: "2026-12-03T08:00:00+07:00",
        lastVerifiedLabel: "2026-12-03 08:00",
        owner: "Security",
        secret: null,
        actionLabel: "Verify sink",
        actionDisabledReason: "Verification needs the log endpoint; not connected in this demo.",
      },
      {
        id: "cfg_recovery",
        label: "Recovery codes",
        description: "Break-glass recovery for platform administrators.",
        state: "missing",
        stateLabel: "Not configured",
        lastVerifiedAt: null,
        lastVerifiedLabel: "Never verified",
        owner: "Security",
        secret: { state: "missing", masked: null },
        actionLabel: "Generate codes",
        actionDisabledReason:
          "Generating recovery codes needs an approved identity provider; not connected in this demo.",
      },
    ],
  },
];

// ---------------------------------------------------------------------------
// Builders
// ---------------------------------------------------------------------------

export interface PlatformContext {
  role: PlatformRole;
  grants: SupportGrantVM[];
  /** Fixed clock for deterministic states. */
  now?: string;
  /** Session-local audit events appended by the adapter (newest first). */
  audit?: TimelineEventVM[];
}

function contextAccess(ctx: PlatformContext): PlatformAccessVM {
  return platformAccess(ctx.role);
}

function supportPanel(ctx: PlatformContext): SupportAccessPanelVM {
  const grants = refreshGrants(ctx.grants, ctx.now ?? PLATFORM_NOW);
  const active = grants
    .filter((grant) => grant.active)
    .sort((left, right) => new Date(right.expiresAt).getTime() - new Date(left.expiresAt).getTime())[0];
  const openCases = SUPPORT_CASES.filter((item) => item.status !== "resolved");
  return {
    caseOptions: openCases.map((item) => ({
      id: item.id,
      label: `${item.id} · ${item.tenantName}`,
      tenantName: item.tenantName,
      severity: item.severityLabel,
    })),
    scopeOptions: SUPPORT_SCOPE_OPTIONS,
    expiryOptions: SUPPORT_EXPIRY_OPTIONS,
    policy: SUPPORT_POLICY,
    grants,
    current: active,
    approvalDisabledReason:
      ctx.role === "support" ? "Only a platform administrator can approve a support grant." : undefined,
  };
}

function metric(
  id: string,
  label: string,
  value: string,
  definition: string,
  period = "As of 2026-12-03 09:00 WIB",
): MetricVM {
  return { id, label, value, definition, period };
}

export function buildOverview(ctx: PlatformContext): PlatformOverviewPayload {
  const activeTenants = PLATFORM_TENANTS.filter(
    (tenant) => tenant.lifecycle === "trial" || tenant.lifecycle === "active" || tenant.lifecycle === "past_due",
  ).length;
  const trialsExpiring = PLATFORM_TENANTS.filter(
    (tenant) => tenant.lifecycle === "trial" && tenant.renewalLabel.includes("2026-12-11"),
  ).length;
  const degraded = SERVICES.filter((service) => service.status !== "operational");
  const pendingInvoices = RECONCILIATION.filter((row) => row.status === "pending").length;

  const alerts: QueueItemVM[] = [
    {
      id: "alert_past_due",
      title: "Rimba Labs is past due",
      meta: "Invoice INV-PL-2026-0043 is pending provider verification · overdue 5 days",
      due: "2026-11-28",
      tone: "danger",
      href: "/platform/billing",
      actionLabel: "Open reconciliation",
    },
    {
      id: "alert_trial",
      title: "Cendekia University trial ending soon",
      meta: "Assisted onboarding case SUP-1042 is open · 8 days remaining",
      due: "2026-12-11",
      tone: "warning",
      href: "/platform/tenants?tenant=cendekia",
      actionLabel: "Review tenant",
    },
    {
      id: "alert_build",
      title: "White-label build awaiting platform review",
      meta: "WL-3001 Kolektif Kreator iOS · store approval is external",
      tone: "info",
      href: "/platform/white-label",
      actionLabel: "Open queue",
    },
    {
      id: "alert_usage",
      title: "Nusantara Institute exceeded its AI message allowance",
      meta: "5,240 of 5,000 messages in the current period · the hard limit applies to new requests",
      tone: "warning",
      href: "/platform/usage",
      actionLabel: "Review usage",
    },
  ];

  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    metrics: [
      {
        ...metric(
          "overview_tenants",
          "Active tenants",
          String(activeTenants),
          "Tenant records not suspended or archived. Past due is included until restricted.",
        ),
        delta: "3 active · 1 trial · 1 past due",
      },
      metric(
        "overview_trials",
        "Trials expiring in 14 days",
        String(trialsExpiring),
        "Trial tenants whose trial end date falls within 14 days of the report clock.",
      ),
      metric(
        "overview_invoices",
        "Invoices due or pending",
        String(pendingInvoices),
        "Platform subscription rows whose status is pending verification.",
      ),
      metric(
        "overview_services",
        "Services degraded",
        String(degraded.length),
        "Platform services whose status is degraded or outage at the checked-at time.",
        "Checked 2026-12-03 08:58 WIB",
      ),
    ],
    lifecycleSummary: (["active", "trial", "past_due", "suspended"] as const).map((lifecycle) => ({
      lifecycle,
      label: lifecycleLabel(lifecycle),
      count: PLATFORM_TENANTS.filter((tenant) => tenant.lifecycle === lifecycle).length,
      tone: lifecycleTone(lifecycle),
    })),
    alerts,
    services: SERVICES,
    tenants: PLATFORM_TENANTS,
    tenantTable: tenantTable(PLATFORM_TENANTS),
    notes: [
      "Platform data never includes tenant-private grades, messages, media or AI conversation content.",
      "Owner email is masked in list views; detail requires an active support grant for the tenant.",
      "All lifecycle counts state their definition and reporting clock.",
    ],
  };
}

function tenantDetail(slug: string, grants: SupportGrantVM[]): PlatformTenantDetailVM | null {
  const seed = TENANT_SEEDS.find((tenant) => tenant.slug === slug || tenant.id === slug);
  if (!seed) return null;
  const tenant = tenantVM(seed);
  const activeGrant = grants.find((grant) => grant.active && grant.tenantSlug === seed.slug);
  const contactGrant = grants.find(
    (grant) => grant.active && grant.tenantSlug === seed.slug && grant.scope === "members_read",
  );
  const ownerVisible = Boolean(contactGrant);
  return {
    tenant,
    ownerEmail: ownerVisible ? seed.ownerEmail : masked(seed.ownerEmail),
    ownerEmailVisible: ownerVisible,
    plan: {
      name: seed.planName,
      version:
        PLATFORM_PLANS.find(
          (plan) => plan.planId.toLowerCase() === seed.planName.toLowerCase() && plan.status === "published",
        )?.versionLabel ?? seed.planName,
      modules: seed.moduleKeys.map(moduleLabel),
      limits: [
        `${number(LEARNER_QUOTA[seed.planName] ?? 0)} active learners`,
        `${number(STORAGE_QUOTA[seed.planName] ?? 0)} GB media`,
        `${number(AI_QUOTA[seed.planName] ?? 0)} AI messages / month`,
      ],
    },
    usage: [
      { label: "Learners / seats", value: tenant.seatsLabel },
      { label: "Media storage", value: seed.storageGb === null ? "Not reported" : `${seed.storageGb} GB` },
      { label: "AI messages this period", value: seed.aiMessages === null ? "Not reported" : number(seed.aiMessages) },
      { label: "Live minutes", value: seed.liveMinutes === null ? "Not reported" : number(seed.liveMinutes) },
    ],
    supportGrant: activeGrant,
    authorizationNote: ownerVisible
      ? `Owner contact is visible because member-directory grant ${contactGrant?.id} is active until ${contactGrant?.expiresAt}. A settings-only or billing-only grant never reveals contact details.`
      : "Owner contact is masked. An approved, unexpired member-directory grant scoped to this tenant is required to reveal it.",
    permittedAreas: [
      { label: "Tenant settings", detail: "Name, branches, modules and branding configuration.", available: true },
      { label: "Member directory", detail: "Names, roles and branch assignment only.", available: true },
      {
        label: "Learning records",
        detail: "Grades, attempts and messages are not exposed in the platform console.",
        available: false,
      },
      { label: "Media and AI content", detail: "Never shown on any platform screen.", available: false },
    ],
  };
}

export function buildTenants(ctx: PlatformContext, selected?: string): PlatformTenantsPayload {
  const grants = refreshGrants(ctx.grants, ctx.now ?? PLATFORM_NOW);
  const slug = selected ?? "nusantara";
  const detail = tenantDetail(slug, grants);
  const canWrite = contextAccess(ctx).grants.tenantLifecycle;
  const readOnly =
    "Support role is read-only outside the case queue. Lifecycle actions require a platform administrator.";
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    tenants: PLATFORM_TENANTS,
    table: tenantTable(PLATFORM_TENANTS),
    filters: {
      lifecycles: [
        { value: "all", label: "All lifecycles" },
        { value: "active", label: "Active" },
        { value: "trial", label: "Trial" },
        { value: "past_due", label: "Past due" },
        { value: "suspended", label: "Suspended" },
      ],
      presets: [
        { value: "all", label: "All presets" },
        { value: "school", label: "School" },
        { value: "higher_ed", label: "Higher education" },
        { value: "training_center", label: "Training center" },
        { value: "corporate", label: "Corporate" },
        { value: "creator", label: "Creator" },
        { value: "community", label: "Community" },
      ],
    },
    detail,
    lifecycle: {
      suspendRequirements: [
        "A written reason that is stored with the audit entry.",
        "Re-authentication of the acting platform administrator.",
        "A second approver before the server applies the lifecycle change.",
      ],
      suspendConsequences: [
        "Owners and administrators lose publishing, enrollment and billing actions.",
        "Learners keep read-only access to completed learning records during a suspension window unless policy says otherwise.",
        "Exports, live rooms and AI requests are disabled for the tenant.",
        "Media and learning records are retained; suspension never deletes tenant data.",
      ],
      resumeConsequences: [
        "Plan entitlements are re-checked before the workspace reopens.",
        "Outstanding invoices remain payable; resuming does not settle the balance.",
        "Members with revoked sessions must sign in again.",
      ],
      reauthNote:
        "Nothing is executed in this frontend. The server requires re-authentication, a second approver and an audit entry before any lifecycle change.",
      suspendDisabledReason: canWrite ? undefined : readOnly,
      resumeDisabledReason: canWrite ? undefined : readOnly,
    },
    supportAccess: supportPanel(ctx),
    notes: [
      "Lifecycle, plan and entitlement changes are server decisions with audit and re-authentication.",
      "A support grant is scoped, time-limited and visible to the tenant; approval cannot be self-granted.",
      "Owner contact details are masked unless an active grant covers this tenant.",
    ],
  };
}

export function buildPlans(ctx: PlatformContext): PlatformPlansPayload {
  const canPublish = contextAccess(ctx).grants.planPublish;
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    plans: PLATFORM_PLANS,
    table: planTable(PLATFORM_PLANS),
    defaultFromId: "plan_growth_v5",
    defaultToId: "plan_growth_v6",
    effectiveRule:
      "A published version applies to new subscriptions from its effective date. Existing tenants keep their current version until renewal; no entitlement changes retroactively.",
    publishRequirements: [
      "Review the entitlement diff and the affected tenant list.",
      "Record a reason and confirm the effective date.",
      "Re-authenticate; a second administrator approves the publish.",
      "The server recalculates entitlements; this console never writes an entitlement.",
    ],
    publishDisabledReason: canPublish
      ? undefined
      : "Support role is read-only outside the case queue. Publishing a plan version requires a platform administrator.",
    notes: [
      "Plan prices, limits and trials are synthetic examples. Commercial pricing is not approved.",
      "A draft version is never visible to tenants until the server publishes it.",
      "Every publish requires a diff, an effective date, a reason and re-authentication.",
    ],
  };
}

export function buildModules(ctx: PlatformContext): PlatformModulesPayload {
  const canActivate = contextAccess(ctx).grants.tenantLifecycle;
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    modules: MODULES,
    summary: {
      enabled: MODULES.filter((module) => module.status === "enabled").length,
      available: MODULES.filter((module) => module.status === "available").length,
      locked: MODULES.filter((module) => module.status === "locked").length,
    },
    tenantUsage: TENANT_SEEDS.map((seed) => ({
      tenantId: seed.id,
      tenantName: seed.name,
      slug: seed.slug,
      moduleKeys: seed.moduleKeys,
    })),
    activation: {
      confirmLabel: "Request activation review",
      disabledReason: canActivate
        ? "Activation needs a server entitlement check, a dependency check and an audit entry; nothing is enabled from this console."
        : "Support role is read-only outside the case queue. Module activation requires a platform administrator.",
      policy:
        "First-party modules only. Activating a module pulls in its dependency closure and never rewrites history or widens a role grant.",
    },
    dependencyRule:
      "Dependency closure: school → learning + assessment; higher education → learning + assessment; commerce → learning; AI → learning; white-label → media.",
    notes: [
      "The catalog is first-party only; no third-party or tenant-authored module can appear here.",
      "Tenant usage counts come from the platform tenant record, not from tenant-private content.",
      "Disabling a dependency is blocked while a dependent module is active.",
    ],
  };
}

export function buildBilling(ctx: PlatformContext): PlatformBillingPayload {
  const summary = {
    pending: RECONCILIATION.filter((row) => row.status === "pending").length,
    verified: RECONCILIATION.filter((row) => row.status === "verified").length,
    failed: RECONCILIATION.filter((row) => row.status === "failed").length,
    refunded: RECONCILIATION.filter((row) => row.status === "refunded").length,
  };
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    metrics: [
      metric(
        "billing_pending",
        "Pending verification",
        String(summary.pending),
        "Platform subscription rows waiting for a provider result. Pending is not paid.",
      ),
      metric(
        "billing_verified",
        "Verified this period",
        String(summary.verified),
        "Rows whose provider reference and amount were confirmed by the payment provider.",
      ),
      metric(
        "billing_failed",
        "Failed",
        String(summary.failed),
        "Rows the provider declined. No entitlement change is applied automatically.",
      ),
      metric(
        "billing_refunded",
        "Refunded",
        String(summary.refunded),
        "Rows refunded before the suspension review. Refunds never touch tenant course sales.",
      ),
    ],
    rows: RECONCILIATION,
    table: billingTable(RECONCILIATION),
    summary,
    currencyNote:
      "Amounts are integer minor units in IDR and are presented with the currency. These are synthetic examples, not a quote or an invoice.",
    ledger: {
      title: "Two separate ledgers",
      description:
        "Platform subscription billing is reconciled here. Tenant course commerce (student payments, refunds and payouts) is a different ledger with different permissions.",
      points: [
        "This console shows platform subscription invoices only.",
        "Tenant course sales, tuition and refunds never appear in these rows.",
        "No card number, CVV, bank account or provider credential is stored or displayed.",
        "A provider reference is a synthetic placeholder; it is not a real transaction identifier.",
      ],
    },
    disputeNotes: [
      {
        id: "dn_01",
        invoiceId: "INV-PL-2026-0043",
        note: "Tenant disputes the overdue status; provider verification has not returned.",
        owner: "Yusuf (platform admin)",
        at: "2026-11-29T08:00:00+07:00",
      },
      {
        id: "dn_02",
        invoiceId: "INV-PL-2026-0039",
        note: "Retry requested after the provider declined. No charge is recorded twice.",
        owner: "Dwi (support)",
        at: "2026-10-16T10:30:00+07:00",
      },
    ],
    cardNote: "No card data is present in this payload. The console never accepts or renders a payment instrument.",
    exportDisabledReason:
      "Export needs an authorized server job and a signed link; the export worker is not configured in this demo.",
    notes: [
      "Pending and verified are separate states; a pending row is never presented as paid.",
      "Verification is a provider + server result, not a UI action.",
      "This reconciliation never mutates a tenant's course commerce ledger.",
    ],
  };
}

export function buildUsage(ctx: PlatformContext): PlatformUsagePayload {
  const chartRows = USAGE.filter((row) => row.storageGb !== null);
  const chart: ChartVM = {
    title: "Media storage by tenant",
    description:
      "Reported storage only. Tenants without a metering feed are omitted instead of being charted as zero.",
    unit: "GB",
    kind: "bar",
    points: chartRows.map((row) => ({
      label: row.tenantName.split(" ")[0] ?? row.tenantName,
      value: row.storageGb ?? 0,
    })),
    summary: `${chartRows.length} of ${USAGE.length} tenants report storage.`,
    tableEquivalent: chartRows.map((row) => ({
      label: row.tenantName,
      value: `${row.storageGb} GB of ${row.quota.storageGb} GB`,
    })),
  };
  const health: UsageHealthVM = {
    services: SERVICES,
    incidents: INCIDENTS,
    costSignals: COST_SIGNALS,
    costNote:
      "Cost signals are ESTIMATED from synthetic usage and a placeholder rate. They are not invoices and must never be treated as billed amounts.",
  };
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    usage: USAGE,
    usageTable: usageTable(USAGE),
    chart,
    health,
    nullNote: "“Not reported” means no metering value exists for the period. It is never the same as a reported zero.",
    overQuotaNote:
      "An over-quota row states the hard limit: new requests are refused at the limit, but existing content and history stay available.",
    notes: [
      "Usage is per tenant and per service; the platform never reads tenant-private content to compute it.",
      "Cost figures are estimates with a stated method, not provider invoices.",
      "No SLA is invented: service rows only state the checked-at status and the affected scope.",
    ],
  };
}

export function buildSupport(ctx: PlatformContext, selectedCase?: string): PlatformSupportPayload {
  const caseId = selectedCase ?? SUPPORT_CASES[0]?.id;
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    cases: SUPPORT_CASES,
    table: {
      caption: "Support case queue with severity, status and assignee.",
      columns: [
        { key: "case", label: "Case", priority: "primary" },
        { key: "tenant", label: "Tenant" },
        { key: "severity", label: "Severity" },
        { key: "status", label: "Status" },
        { key: "assignee", label: "Assignee", priority: "meta" },
        { key: "opened", label: "Opened", priority: "meta" },
      ],
      rows: SUPPORT_CASES.map((item) => ({
        id: item.id,
        href: `/platform/support?case=${item.id}`,
        cells: {
          case: { text: item.id, sub: item.subject, href: `/platform/support?case=${item.id}` },
          tenant: { text: item.tenantName, sub: `/t/${item.tenantSlug}` },
          severity: {
            text: item.severityLabel,
            kind: "badge",
            tone: item.severity === "high" ? "danger" : item.severity === "normal" ? "warning" : "neutral",
          },
          status: {
            text: item.statusLabel,
            kind: "badge",
            tone: item.status === "resolved" ? "success" : item.status === "pending" ? "info" : "accent",
          },
          assignee: { text: item.assignee },
          opened: { text: item.openedAt.slice(0, 10) },
        },
      })),
      total: SUPPORT_CASES.length,
      page: 1,
      pageSize: 25,
      emptyTitle: "No support cases",
      emptyDescription: "No case matches this filter. A platform console never opens a case silently.",
    },
    detail: SUPPORT_CASES.find((item) => item.id === caseId) ?? null,
    filters: {
      statuses: [
        { value: "all", label: "All statuses" },
        { value: "open", label: "Open" },
        { value: "pending", label: "Pending" },
        { value: "resolved", label: "Resolved" },
      ],
      severities: [
        { value: "all", label: "All severities" },
        { value: "high", label: "High" },
        { value: "normal", label: "Normal" },
        { value: "low", label: "Low" },
      ],
    },
    supportAccess: supportPanel(ctx),
    audit: [...(ctx.audit ?? []), ...PLATFORM_AUDIT],
    boundaries: [
      "A case shows metadata and a summary written by support; it never copies learner rows, messages, media or AI content.",
      "Restricted access needs a case, a reason, one scope and a bounded expiry — and an approval by the tenant or a second administrator.",
      "Every platform action writes an audit event with actor, target, time and reason.",
      "An expired grant is shown as expired and is never treated as active.",
    ],
    notes: [
      "Support role sees the case queue and may request access for a case; approval needs a platform administrator.",
      "No impersonation, grading or payment action is available from the platform console.",
    ],
  };
}

export function buildWhiteLabel(ctx: PlatformContext): PlatformWhiteLabelPayload {
  const canBuild = contextAccess(ctx).grants.whiteLabelBuild;
  const counts = [
    { label: "Requested", tone: "neutral" as const },
    { label: "Building", tone: "info" as const },
    { label: "Store review", tone: "info" as const },
    { label: "Released", tone: "success" as const },
    { label: "Blocked", tone: "warning" as const },
    { label: "Store rejected", tone: "danger" as const },
  ];
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    builds: BUILDS,
    table: buildTable(BUILDS),
    summary: counts.map((entry) => ({
      label: entry.label,
      tone: entry.tone,
      count: BUILDS.filter((build) => build.statusLabel === entry.label).length,
    })),
    request: {
      tenantOptions: TENANT_SEEDS.filter((seed) => seed.lifecycle !== "archived").map((seed) => ({
        value: seed.id,
        label: seed.name,
      })),
      platformOptions: [
        { value: "iOS", label: "iOS" },
        { value: "Android", label: "Android" },
      ],
      confirmLabel: "Queue build request",
      disabledReason: canBuild
        ? "A request needs a signed contract, validated branding and store metadata. The demo never creates a build."
        : "Support role is read-only outside the case queue. A build request requires a platform administrator.",
      requirements: [
        "Signed white-label contract and entitlement on the plan version.",
        "Validated tenant branding: accessible accent, icon and app name.",
        "Complete store metadata owned by the tenant.",
        "Platform build pipeline connected; not available in this demo.",
      ],
    },
    disclaimer: {
      title: "Store approval is not promised",
      body:
        "A successful build is not store approval. Apple and Google review the listing independently and can reject it for reasons outside DexSkill's control.",
      points: [
        "A build can be queued, built and submitted while store review is still pending.",
        "A rejected listing needs a corrected request; it is never retried silently.",
        "No release date is invented: dates below are the last update recorded by the pipeline.",
      ],
    },
    notes: [
      "Queue rows are platform-level metadata only; no tenant content or signing key is shown.",
      "Blocked rows state why: entitlement, contract or store policy.",
      "The console never promises release timing or store approval.",
    ],
  };
}

export function buildSettings(ctx: PlatformContext): PlatformSettingsPayload {
  return {
    access: contextAccess(ctx),
    asOf: PLATFORM_NOW_LABEL,
    groups: CONFIG_GROUPS,
    secretNote:
      "Secrets are never displayed. Each row shows only a configured/missing state and a masked placeholder; the demo has no credential store.",
    rotationDisabledReason:
      "Rotation is disabled for every row: this build has no secret store, no provider connection and no maintenance window.",
    verificationDisabledReason:
      "Verification is disabled for every row: provider verification needs a live connection, which this demo deliberately does not have.",
    security: {
      title: "Security boundaries for this console",
      points: [
        "No credential value is ever rendered, logged or copied to the clipboard.",
        "High-risk changes require re-authentication, a diff and a reason before the server acts.",
        "Platform access requires a privileged session; every action is audited.",
        "Tenant course commerce and tenant learning content are out of scope for this settings area.",
      ],
    },
    notes: [
      "Grouped configuration mirrors the server settings contract; the console is read-only in this demo.",
      "A missing provider key keeps dependent actions disabled instead of simulating success.",
      "Every row names an owner so a stale integration has an accountable team.",
    ],
  };
}

// ---------------------------------------------------------------------------
// Lookups used by the demo adapter (never by a feature screen)
// ---------------------------------------------------------------------------

export function platformTenantById(idOrSlug: string): PlatformTenantVM | undefined {
  return PLATFORM_TENANTS.find((tenant) => tenant.id === idOrSlug || tenant.slug === idOrSlug);
}

export function platformPlanById(id: string): PlanVersionVM | undefined {
  return PLATFORM_PLANS.find((plan) => plan.id === id);
}

export function supportCaseById(id: string): SupportCaseVM | undefined {
  return SUPPORT_CASES.find((item) => item.id === id);
}

/** Activate a requested grant and let the caller re-read the derived state. */
export function activateSupportGrant(grant: SupportGrantVM, expiresAt: string, approvedBy: string): SupportGrantVM {
  return refreshGrants([{ ...grant, state: "approved", expiresAt, approvedBy }])[0]!;
}
