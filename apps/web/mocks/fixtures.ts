/**
 * SYNTHETIC_FIXTURE_MARKER
 *
 * Deterministic synthetic data for the authorized local demo only. Every tenant, user,
 * course, price, metric and event below is invented and must never be presented as real.
 * This module is reachable only through the demo runtime.
 */
import {
  contrastRatio,
  validateAccent,
} from "@/lib/config/branding";
import type {
  AccountProfilePayload,
  AuthPayload,
  BranchVM,
  ChecklistItemVM,
  DemoAccountVM,
  MarketingPayload,
  MembershipVM,
  OnboardingSetupPayload,
  PresetKey,
  SessionVM,
  TemplateCardVM,
  TenantLifecycle,
  UserVM,
  WorkspaceMode,
  WorkspacesPayload,
} from "@/lib/api/types";

export const SYNTHETIC_FIXTURE_MARKER = "SYNTHETIC_FIXTURE_MARKER";

/** Fixed demo clock: no dates drift between runs or screenshots. */
export const DEMO_NOW = "2026-12-03T09:00:00+07:00";

export interface TenantSeed {
  id: string;
  name: string;
  slug: string;
  preset: PresetKey;
  lifecycle: TenantLifecycle;
  planName: string;
  branches: BranchVM[];
  accent: string | null;
  ownerName: string;
  ownerEmail: string;
  learners: number;
  seats: number;
  modules: string[];
  trialEndsAt?: string;
  region: string;
  createdAt: string;
}

export const PRESETS: TemplateCardVM[] = [
  {
    key: "school",
    label: "School",
    description: "Academic years, classes, attendance, report cards and guardian access.",
    bestFor: "K-12 schools and foundations",
    defaultModules: ["Learning", "Assessment", "Live", "School", "Guardians", "Reports"],
    terminology: {
      learner: "Student",
      instructor: "Teacher",
      course: "Subject",
      group: "Class",
      organization: "School",
    },
  },
  {
    key: "higher_ed",
    label: "Higher education",
    description: "Study programs, semesters, credit units, lecturers and semester grade reports.",
    bestFor: "Universities and faculties",
    defaultModules: ["Learning", "Assessment", "Live", "Higher education", "Reports"],
    terminology: {
      learner: "Student",
      instructor: "Lecturer",
      course: "Course",
      group: "Class",
      organization: "Campus",
    },
  },
  {
    key: "training_center",
    label: "Training center",
    description: "Batches, cohorts, practical sessions, certificates and trainer operations.",
    bestFor: "LPK, bootcamps and certification bodies",
    defaultModules: ["Learning", "Assessment", "Live", "Certificates", "Commerce", "Reports"],
    terminology: {
      learner: "Participant",
      instructor: "Trainer",
      course: "Course",
      group: "Batch",
      organization: "Academy",
    },
  },
  {
    key: "corporate",
    label: "Corporate",
    description: "Onboarding paths, SOP training, competencies and compliance evidence.",
    bestFor: "HR, L&D and operations teams",
    defaultModules: ["Learning", "Assessment", "Live", "Corporate", "Reports", "Automation"],
    terminology: {
      learner: "Employee",
      instructor: "Trainer",
      course: "Training",
      group: "Team",
      organization: "Company",
    },
  },
  {
    key: "creator",
    label: "Creator academy",
    description: "Storefront, paid courses, discounts and customer learning journeys.",
    bestFor: "Independent educators and academies",
    defaultModules: ["Learning", "Assessment", "Commerce", "Certificates", "Community", "Reports"],
    terminology: {
      learner: "Customer",
      instructor: "Mentor",
      course: "Course",
      group: "Cohort",
      organization: "Academy",
    },
  },
  {
    key: "community",
    label: "Community",
    description: "Groups, events, discussion, points and opt-in leaderboards.",
    bestFor: "Communities and member organizations",
    defaultModules: ["Learning", "Live", "Community", "Certificates", "Reports"],
    terminology: {
      learner: "Member",
      instructor: "Mentor",
      course: "Class",
      group: "Group",
      organization: "Community",
    },
  },
];

export const TENANTS: TenantSeed[] = [
  {
    id: "t_nusantara",
    name: "Nusantara Institute",
    slug: "nusantara",
    preset: "school",
    lifecycle: "active",
    planName: "Growth",
    branches: [
      { id: "b_jkt", name: "Jakarta Campus", code: "JKT", status: "active" },
      { id: "b_bdg", name: "Bandung Campus", code: "BDG", status: "active" },
    ],
    accent: "#1767C5",
    ownerName: "Rani Prameswari",
    ownerEmail: "rani@nusantara.example",
    learners: 1840,
    seats: 2000,
    modules: ["Learning", "Assessment", "Live", "School", "Guardians", "Community", "Reports", "AI"],
    region: "ID",
    createdAt: "2025-07-14T09:00:00+07:00",
  },
  {
    id: "t_aurora",
    name: "Aurora Skills Academy",
    slug: "aurora",
    preset: "training_center",
    lifecycle: "active",
    planName: "Starter",
    branches: [
      { id: "b_online", name: "Online", code: "ONL", status: "active" },
      { id: "b_sby", name: "Surabaya Studio", code: "SBY", status: "active" },
    ],
    accent: "#0F6B5C",
    ownerName: "Maya Anindita",
    ownerEmail: "maya@aurora.example",
    learners: 214,
    seats: 250,
    modules: ["Learning", "Assessment", "Live", "Certificates", "Commerce", "Community", "AI"],
    region: "ID",
    createdAt: "2026-01-09T09:00:00+07:00",
  },
  {
    id: "t_cendekia",
    name: "Cendekia University",
    slug: "cendekia",
    preset: "higher_ed",
    lifecycle: "trial",
    planName: "Scale",
    branches: [{ id: "b_main", name: "Main Campus", code: "MAIN", status: "active" }],
    accent: "#5B3E8E",
    ownerName: "Prof. Adi Nugroho",
    ownerEmail: "adi@cendekia.example",
    learners: 0,
    seats: 500,
    modules: ["Learning", "Assessment", "Live", "Higher education", "Reports"],
    trialEndsAt: "2026-12-11T23:59:59+07:00",
    region: "ID",
    createdAt: "2026-11-27T09:00:00+07:00",
  },
  {
    id: "t_rimba",
    name: "Rimba Labs",
    slug: "rimba",
    preset: "corporate",
    lifecycle: "past_due",
    planName: "Growth",
    branches: [{ id: "b_hq", name: "Headquarters", code: "HQ", status: "active" }],
    accent: null,
    ownerName: "Tika Suryani",
    ownerEmail: "tika@rimba.example",
    learners: 320,
    seats: 500,
    modules: ["Learning", "Assessment", "Corporate", "Reports", "Automation"],
    region: "ID",
    createdAt: "2025-11-02T09:00:00+07:00",
  },
  {
    id: "t_kolektif",
    name: "Kolektif Kreator",
    slug: "kolektif",
    preset: "creator",
    lifecycle: "active",
    planName: "Starter",
    branches: [{ id: "b_studio", name: "Studio", code: "STD", status: "active" }],
    accent: "#A13D5B",
    ownerName: "Bima Prakoso",
    ownerEmail: "bima@kolektif.example",
    learners: 96,
    seats: 250,
    modules: ["Learning", "Assessment", "Commerce", "Community", "Reports"],
    region: "ID",
    createdAt: "2026-03-18T09:00:00+07:00",
  },
  {
    id: "t_komunitas",
    name: "Komunitas Belajar",
    slug: "komunitas",
    preset: "community",
    lifecycle: "suspended",
    planName: "Starter",
    branches: [{ id: "b_public", name: "Public", code: "PUB", status: "active" }],
    accent: "#2F6F52",
    ownerName: "Laras Ayu",
    ownerEmail: "laras@komunitas.example",
    learners: 412,
    seats: 500,
    modules: ["Learning", "Live", "Community", "Reports"],
    region: "ID",
    createdAt: "2025-09-21T09:00:00+07:00",
  },
];

export interface UserSeed {
  id: string;
  name: string;
  email: string;
  initials: string;
  locale: "id" | "en";
  timeZone: string;
  platformAccess: boolean;
  persona: string;
  memberships: { tenantId: string; roles: MembershipVM["roles"]; modes: WorkspaceMode[] }[];
}

export const USERS: UserSeed[] = [
  {
    id: "u_rani",
    name: "Rani Prameswari",
    email: "rani@nusantara.example",
    initials: "RP",
    locale: "en",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Owner · Nusantara · Instructor at Aurora",
    memberships: [
      { tenantId: "t_nusantara", roles: ["owner", "admin"], modes: ["manage", "teach", "learn"] },
      { tenantId: "t_aurora", roles: ["instructor"], modes: ["teach", "learn"] },
    ],
  },
  {
    id: "u_bagus",
    name: "Bagus Hartono",
    email: "bagus@nusantara.example",
    initials: "BH",
    locale: "id",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Administrator & finance · Nusantara",
    memberships: [{ tenantId: "t_nusantara", roles: ["admin", "finance"], modes: ["manage"] }],
  },
  {
    id: "u_sari",
    name: "Sari Wulandari",
    email: "sari@nusantara.example",
    initials: "SW",
    locale: "en",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Instructor & evaluator · Nusantara",
    memberships: [
      { tenantId: "t_nusantara", roles: ["instructor", "evaluator", "moderator"], modes: ["teach", "learn"] },
      { tenantId: "t_aurora", roles: ["instructor"], modes: ["teach"] },
    ],
  },
  {
    id: "u_dimas",
    name: "Dimas Aryo",
    email: "dimas@student.example",
    initials: "DA",
    locale: "id",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Learner · both demo tenants",
    memberships: [
      { tenantId: "t_nusantara", roles: ["learner"], modes: ["learn"] },
      { tenantId: "t_aurora", roles: ["learner"], modes: ["learn"] },
    ],
  },
  {
    id: "u_nadia",
    name: "Nadia Kusuma",
    email: "nadia@guardian.example",
    initials: "NK",
    locale: "id",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Guardian · Nusantara",
    memberships: [{ tenantId: "t_nusantara", roles: ["guardian"], modes: ["learn"] }],
  },
  {
    id: "u_tari",
    name: "Tari Wulandari",
    email: "tari@nusantara.example",
    initials: "TW",
    locale: "id",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Branch administrator · Jakarta only",
    memberships: [{ tenantId: "t_nusantara", roles: ["branch_admin"], modes: ["manage"] }],
  },
  {
    id: "u_tika",
    name: "Tika Suryani",
    email: "tika@rimba.example",
    initials: "TS",
    locale: "en",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Owner & supervisor · Rimba Labs (corporate)",
    memberships: [{ tenantId: "t_rimba", roles: ["owner", "admin", "supervisor"], modes: ["manage"] }],
  },
  {
    id: "u_bima",
    name: "Bima Prakoso",
    email: "bima@kolektif.example",
    initials: "BP",
    locale: "id",
    timeZone: "Asia/Jakarta",
    platformAccess: false,
    persona: "Community owner & moderator · Kolektif Kreator",
    memberships: [{ tenantId: "t_kolektif", roles: ["owner", "admin", "moderator"], modes: ["manage", "learn"] }],
  },
  {
    id: "u_support",
    name: "Dewi Anggraini",
    email: "dewi@platform.example",
    initials: "DA",
    locale: "en",
    timeZone: "Asia/Jakarta",
    platformAccess: true,
    persona: "Platform support (read-only)",
    memberships: [],
  },
  {
    id: "u_yusuf",
    name: "Yusuf Maulana",
    email: "yusuf@platform.example",
    initials: "YM",
    locale: "en",
    timeZone: "Asia/Jakarta",
    platformAccess: true,
    persona: "Platform superadmin",
    memberships: [],
  },
];

export const DEMO_ACCOUNTS: DemoAccountVM[] = [
  {
    email: "rani@nusantara.example",
    label: "Rani Prameswari",
    persona: "Tenant owner · Nusantara Institute",
    password: "demo1234",
  },
  {
    email: "dimas@student.example",
    label: "Dimas Aryo",
    persona: "Learner · two memberships",
    password: "demo1234",
  },
  {
    email: "yusuf@platform.example",
    label: "Yusuf Maulana",
    persona: "Platform superadmin",
    password: "demo1234",
  },
];

export function tenantById(id: string): TenantSeed | undefined {
  return TENANTS.find((tenant) => tenant.id === id);
}

export function buildMembership(tenant: TenantSeed, roles: MembershipVM["roles"], modes: WorkspaceMode[]): MembershipVM {
  const accent = validateAccent(tenant.accent);
  return {
    tenantId: tenant.id,
    tenantName: tenant.name,
    slug: tenant.slug,
    preset: tenant.preset,
    lifecycle: tenant.lifecycle,
    roles,
    modes,
    branches: tenant.branches,
    modules: tenant.modules,
    brand: {
      accent: accent.valid ? tenant.accent : null,
      accentValid: accent.valid,
      foreground: accent.foreground,
      logoInitials: tenant.name
        .split(" ")
        .slice(0, 2)
        .map((part) => part[0] ?? "")
        .join(""),
    },
    planName: tenant.planName,
    trialEndsAt: tenant.trialEndsAt,
    unreadNotifications: tenant.id === "t_nusantara" ? 4 : 1,
  };
}

export function buildUser(seed: UserSeed): UserVM {
  return {
    id: seed.id,
    name: seed.name,
    email: seed.email,
    initials: seed.initials,
    locale: seed.locale,
    timeZone: seed.timeZone,
    platformAccess: seed.platformAccess,
  };
}

export function membershipsFor(userId: string): MembershipVM[] {
  const seed = USERS.find((user) => user.id === userId);
  if (!seed) return [];
  return seed.memberships.flatMap((membership) => {
    const tenant = tenantById(membership.tenantId);
    if (!tenant) return [];
    const built = buildMembership(tenant, membership.roles, membership.modes);
    const branchOnly =
      membership.roles.includes("branch_admin") &&
      !membership.roles.includes("owner") &&
      !membership.roles.includes("admin");
    if (branchOnly) built.branches = built.branches.slice(0, 1);
    return [built];
  });
}

export function buildSession(userId = "u_rani", activeTenantId?: string, branchId: string | "all" = "all", mode?: WorkspaceMode): SessionVM {
  const seed = USERS.find((user) => user.id === userId) ?? USERS[0]!;
  const memberships = membershipsFor(seed.id);
  const selected =
    memberships.find((membership) => membership.tenantId === activeTenantId) ?? memberships[0] ?? null;
  const selectedMode = selected && mode && selected.modes.includes(mode) ? mode : selected?.modes[0];
  return {
    user: buildUser(seed),
    memberships,
    activeTenantId: selected?.tenantId ?? null,
    activeBranchId: selected && selected.branches.some((branch) => branch.id === branchId) ? branchId : "all",
    mode: selectedMode ?? "learn",
  };
}

export const PLANS = [
  {
    id: "starter",
    name: "Starter",
    audience: "Small academies and pilot teams",
    priceLabel: "Rp 1.2 jt",
    priceNote: "per month · example price, pending approval",
    features: ["1 workspace template", "2 branches", "Core learning & assessment", "Basic reports"],
    limits: ["250 active learners", "20 GB media", "500 AI messages / month"],
    ctaLabel: "Start a 14-day trial",
    highlighted: false,
    trialDays: 14,
  },
  {
    id: "growth",
    name: "Growth",
    audience: "Multi-branch schools and growing academies",
    priceLabel: "Rp 3.4 jt",
    priceNote: "per month · example price, pending approval",
    features: ["All organization templates", "5 branches", "Live classes & certificates", "Commerce", "Advanced reports"],
    limits: ["2,000 active learners", "100 GB media", "5,000 AI messages / month"],
    ctaLabel: "Start a 14-day trial",
    highlighted: true,
    trialDays: 14,
  },
  {
    id: "scale",
    name: "Scale",
    audience: "Universities and enterprises",
    priceLabel: "Custom",
    priceNote: "quoted after discovery · not a final offer",
    features: ["Unlimited branches", "White-label add-on request", "SSO & integration review", "Priority support"],
    limits: ["10,000 active learners", "500 GB media", "25,000 AI messages / month"],
    ctaLabel: "Request a scoped trial",
    highlighted: false,
    trialDays: 14,
  },
];

export const MARKETING: MarketingPayload = {
  headline: "One learning platform for every kind of organization.",
  subhead:
    "Schools, universities, training centers, companies, creators and communities share one learning engine, with separate workspaces, roles and branding.",
  proofPoints: [
    { title: "Separate tenant workspaces", detail: "Branches, roles and data stay scoped; switching never leaks context." },
    { title: "Learning that fits the sector", detail: "Terminology and defaults follow a template without forking the product." },
    { title: "Evidence you can review", detail: "Completion, assessment and compliance states are explicit, not inferred from clicks." },
  ],
  plans: PLANS,
  templates: PRESETS,
  faqs: [
    {
      question: "Is the price shown final?",
      answer: "No. Every price in this frontend demonstration is an example. Commercial pricing is pending approval.",
    },
    {
      question: "Can one person belong to several organizations?",
      answer: "Yes. A global account can hold multiple memberships and switch between verified workspaces.",
    },
    {
      question: "Does a template change the data model?",
      answer: "No. Templates change defaults, terminology and default modules; canonical IDs and permissions stay the same.",
    },
    {
      question: "Are AI, payments and live classes connected here?",
      answer: "No. This is a frontend demonstration with synthetic data. Provider actions are shown as pending or disabled.",
    },
  ],
  pricingNote: "Example pricing only: commercial plans and taxes are not approved in this frontend demo.",
};

export const ONBOARDING_SETUP: OnboardingSetupPayload = {
  mode: "demo",
  steps: [
    { id: "organization", label: "Organization", status: "current" },
    { id: "template", label: "Template", status: "pending" },
    { id: "branch", label: "Branch & owner", status: "pending" },
    { id: "trial", label: "Trial & review", status: "pending" },
  ],
  templates: PRESETS,
  defaultTemplate: "school",
  slugSuggestion: "nusantara-institute",
  trialDays: 14,
  ownershipOptions: [
    { value: "owner", label: "I am the owner", detail: "Full billing and organization control." },
    { value: "admin", label: "I am setting up for an owner", detail: "Owner invitation is required before billing." },
    { value: "support", label: "Assisted by platform support", detail: "Support access is scoped, time-limited and audited." },
  ],
  branchSeed: ["Main campus"],
  requirements: [
    "A verified owner email",
    "At least one branch name",
    "A unique workspace slug",
    "Template selection (can be changed later)",
  ],
};

export const ACCOUNT_PROFILE: AccountProfilePayload = {
  user: buildUser(USERS[0]!),
  preferences: {
    locale: "en",
    timeZone: "Asia/Jakarta",
    emailNotifications: true,
    productUpdates: false,
  },
  sessions: [
    {
      id: "sess_current",
      device: "MacBook Pro",
      browser: "Chrome 132",
      location: "Jakarta, ID",
      lastActiveAt: "2026-12-03T08:58:00+07:00",
      current: true,
    },
    {
      id: "sess_phone",
      device: "iPhone 15",
      browser: "Safari",
      location: "Bandung, ID",
      lastActiveAt: "2026-12-02T20:14:00+07:00",
      current: false,
      risk: "new_location",
    },
    {
      id: "sess_shared",
      device: "Windows desktop",
      browser: "Edge 131",
      location: "Surabaya, ID",
      lastActiveAt: "2026-11-28T11:02:00+07:00",
      current: false,
      risk: "shared_device",
    },
  ],
  exportRequest: {
    id: "exp_01",
    status: "queued",
    requestedAt: "2026-11-30T10:00:00+07:00",
  },
  dataCategories: ["Profile and preferences", "Memberships and roles", "Learning activity", "Assessment attempts"],
};

export function buildInvitations() {
  return [
    {
      id: "inv_cendekia",
      tenantName: "Cendekia University",
      slug: "cendekia",
      preset: "higher_ed" as const,
      invitedBy: "Prof. Adi Nugroho",
      role: "Administrator",
      expiresAt: "2026-12-08T23:59:59+07:00",
      status: "pending" as const,
    },
    {
      id: "inv_komunitas",
      tenantName: "Komunitas Belajar",
      slug: "komunitas",
      preset: "community" as const,
      invitedBy: "Laras Ayu",
      role: "Moderator",
      expiresAt: "2026-11-29T23:59:59+07:00",
      status: "expired" as const,
    },
  ];
}

export function buildWorkspaces(userId: string): WorkspacesPayload {
  const memberships = membershipsFor(userId);
  return {
    memberships,
    invitations: userId === "u_rani" ? buildInvitations() : [],
    recentTenants: memberships.map((membership, index) => ({
      tenantId: membership.tenantId,
      name: membership.tenantName,
      slug: membership.slug,
      lastUsedAt: index === 0 ? "2026-12-03T08:40:00+07:00" : "2026-12-01T17:20:00+07:00",
    })),
    canCreate: true,
  };
}

export const AUTH_PAYLOAD: AuthPayload = {
  variant: "sign-in",
  productName: "DexSkill",
  supportEmail: "support@dexskill.example",
  mfaHint: "Demo code 246810. This simulated check never represents real identity verification.",
  demoResetToken: "demo-reset",
  demoAccounts: DEMO_ACCOUNTS,
  notice: "Synthetic demo accounts. No real authentication, email or identity provider is connected.",
};

export const CHECKLIST_ITEMS: ChecklistItemVM[] = [
  {
    id: "org_profile",
    label: "Complete organization profile",
    description: "Name, region, default locale and time zone.",
    state: "done",
  },
  {
    id: "org_branches",
    label: "Review branch structure",
    description: "Two branches configured: Jakarta and Bandung.",
    state: "done",
    href: "/t/nusantara/organization/branches",
  },
  {
    id: "org_branding",
    label: "Confirm branding and terminology",
    description: "School terms are active; accent contrast passed validation.",
    state: "active",
    href: "/t/nusantara/settings/branding",
  },
  {
    id: "people_admins",
    label: "Invite a second administrator",
    description: "One administrator accepted. A second is recommended before launch.",
    state: "done",
    href: "/t/nusantara/organization/members",
  },
  {
    id: "people_learners",
    label: "Import learner roster",
    description: "CSV import preview is ready; confirmation is required.",
    state: "pending",
    href: "/t/nusantara/organization/members",
  },
  {
    id: "learning_course",
    label: "Create the first course",
    description: "Draft exists with three lessons and one assessment.",
    state: "done",
    href: "/t/nusantara/learning/courses",
  },
  {
    id: "learning_offering",
    label: "Publish an offering",
    description: "The pilot cohort still needs a schedule and capacity.",
    state: "active",
    href: "/t/nusantara/learning/offerings",
  },
  {
    id: "learning_enroll",
    label: "Enroll the pilot group",
    description: "Enrollment opens after the offering is published.",
    state: "pending",
  },
  {
    id: "billing_trial",
    label: "Review trial and billing",
    description: "Trial ends 2026-12-17. No card is charged in this demo.",
    state: "done",
    href: "/t/nusantara/billing",
  },
];

export function checklistCompletion(): { done: number; total: number } {
  const done = CHECKLIST_ITEMS.filter((item) => item.state === "done").length;
  return { done, total: CHECKLIST_ITEMS.length };
}

export const CSV_PREVIEW = {
  fileName: "bina-cendekia-roster.csv",
  columns: ["name", "email", "role", "branch"],
  rows: [
    { name: "Ayu Lestari", email: "ayu@bina.example", role: "teacher", branch: "Main" },
    { name: "Budi Santoso", email: "budi@bina.example", role: "teacher", branch: "Main" },
    { name: "Citra Dewi", email: "citra@bina.example", role: "student", branch: "North" },
    { name: "Dadan Ramdan", email: "dadan.bina.example", role: "student", branch: "North" },
    { name: "Eka Putri", email: "eka@bina.example", role: "student", branch: "" },
    { name: "Fajar Nugraha", email: "fajar@bina.example", role: "admin", branch: "Main" },
  ],
  issues: [
    { row: 4, field: "email", message: "Email address is missing @.", severity: "error" as const },
    { row: 5, field: "branch", message: "Branch is empty; learner will be unassigned.", severity: "warning" as const },
  ],
  summary: { valid: 4, warnings: 1, errors: 1 },
};

export const ASSISTED_PAYLOAD = {
  caseId: "SUP-1042",
  customer: "Bina Cendekia Foundation",
  targetTenant: "bina-cendekia",
  assignedTo: "Platform support · Dwi",
  csvPreview: CSV_PREVIEW,
  provisioning: {
    id: "prov_1042",
    status: "running" as const,
    steps: [
      { label: "Tenant record created", state: "done" as const },
      { label: "Branch defaults applied", state: "done" as const },
      { label: "Roster validation", state: "active" as const, detail: "1 error, 1 warning need review." },
      { label: "Owner invitation", state: "pending" as const },
      { label: "Domain verification", state: "pending" as const },
    ],
    startedAt: "2026-12-03T08:32:00+07:00",
  },
  supportAccess: {
    caseId: "SUP-1042",
    scope: "Tenant settings (read)",
    expiresAt: "2026-12-03T12:00:00+07:00",
    approvedBy: "Rani Prameswari",
    reason: "Assisted onboarding review",
  },
  activity: [
    {
      id: "evt_1",
      actor: "Dwi (support)",
      action: "opened assisted onboarding case",
      target: "Bina Cendekia Foundation",
      at: "2026-12-03T08:30:00+07:00",
      scope: "case:SUP-1042",
    },
    {
      id: "evt_2",
      actor: "Dwi (support)",
      action: "uploaded roster CSV",
      target: "bina-cendekia-roster.csv",
      at: "2026-12-03T08:32:00+07:00",
      scope: "case:SUP-1042",
    },
    {
      id: "evt_3",
      actor: "System",
      action: "paused provisioning for validation",
      at: "2026-12-03T08:33:00+07:00",
      reason: "1 invalid email",
      scope: "case:SUP-1042",
    },
  ],
  allowedActions: ["Fix CSV and revalidate", "Skip invalid rows with owner approval", "Cancel case"],
};

export const LAST_SUPPORT_ACCESS = {
  caseId: "SUP-1042",
  scope: "Tenant settings (read)",
  expiresAt: "2026-12-03T12:00:00+07:00",
  approvedBy: "Rani Prameswari",
  reason: "Assisted onboarding review",
};

export function tenantAccentPreview(tenant: TenantSeed): { accent: string; contrast: number; valid: boolean } {
  if (!tenant.accent) return { accent: "#1767C5", contrast: 0, valid: false };
  return {
    accent: tenant.accent,
    contrast: contrastRatio(tenant.accent, "#FFFFFF"),
    valid: validateAccent(tenant.accent).valid,
  };
}
