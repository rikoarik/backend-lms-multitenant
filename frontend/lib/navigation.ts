import type { IconName, MembershipVM, PresetKey, RoleKey, WorkspaceMode } from "@/lib/api/types";
import { SCHOOL_ROLES } from "@/lib/config/school-roles";

export interface NavItem {
  label: string;
  href: string;
  icon: IconName;
  roles?: RoleKey[];
  module?: string;
}

export interface NavGroup {
  label: string;
  items: NavItem[];
}

export const PRESET_LABELS: Record<PresetKey, string> = {
  school: "School",
  higher_ed: "Higher education",
  training_center: "Training center",
  corporate: "Corporate",
  creator: "Creator",
  community: "Community",
};

export const TERMS: Record<PresetKey, { learner: string; instructor: string; course: string; group: string; organization: string }> = {
  school: { learner: "Student", instructor: "Teacher", course: "Subject", group: "Class", organization: "School" },
  higher_ed: { learner: "Student", instructor: "Lecturer", course: "Course", group: "Class", organization: "Campus" },
  training_center: { learner: "Participant", instructor: "Trainer", course: "Course", group: "Batch", organization: "Academy" },
  corporate: { learner: "Employee", instructor: "Trainer", course: "Training", group: "Team", organization: "Company" },
  creator: { learner: "Customer", instructor: "Mentor", course: "Course", group: "Cohort", organization: "Academy" },
  community: { learner: "Member", instructor: "Mentor", course: "Class", group: "Group", organization: "Community" },
};

export const MODE_LABEL: Record<WorkspaceMode, string> = {
  manage: "Manage",
  teach: "Teach",
  learn: "Learn",
};

const hasRole = (membership: MembershipVM, roles?: RoleKey[]) =>
  !roles || roles.some((role) => membership.roles.includes(role));

const hasModule = (membership: MembershipVM, module?: string) =>
  !module || membership.modules.includes(module);

function showsTenantLearningAdminScreen(
  membership: MembershipVM,
  isDemo: boolean,
  screen: "SC-03" | "HE-01" | "HE-02",
): boolean {
  return isDemo
    ? hasRole(membership, SCHOOL_ROLES[screen])
    : hasRole(membership, ["owner", "admin"]) && hasModule(membership, "learning");
}

function manageGroups(membership: MembershipVM, slug: string, isDemo: boolean): NavGroup[] {
  const t = TERMS[membership.preset];
  const base = `/t/${slug}`;
  const courseLabel = t.course;
  const learner = t.learner;
  const groups: NavGroup[] = [
    {
      label: "Workspace",
      items: [
        { label: "Overview", href: `${base}/overview`, icon: "home", roles: ["owner", "admin", "branch_admin"] },
        { label: "Branches", href: `${base}/organization/branches`, icon: "building", roles: ["owner", "admin", "branch_admin"] },
        { label: "Members", href: `${base}/organization/members`, icon: "users", roles: ["owner", "admin", "branch_admin"] },
        { label: "Roles & permissions", href: `${base}/organization/roles`, icon: "shield", roles: ["owner", "admin"] },
      ],
    },
    {
      label: "Learning",
      items: [
        { label: `${courseLabel}s`, href: `${base}/learning/courses`, icon: "book" },
        { label: "Offerings", href: `${base}/learning/offerings`, icon: "layers" },
        { label: "Question bank", href: `${base}/learning/question-bank`, icon: "database", roles: ["owner", "admin", "instructor"] },
        { label: "Assessments", href: `${base}/learning/assessments`, icon: "flag", roles: ["owner", "admin", "instructor"] },
        { label: "Assignments", href: `${base}/learning/assignments`, icon: "edit", roles: ["owner", "admin", "instructor"] },
        { label: "Evaluation", href: `${base}/learning/evaluation`, icon: "check", roles: ["owner", "admin", "instructor", "evaluator"] },
        { label: "Gradebook", href: `${base}/learning/grades`, icon: "chart", roles: ["owner", "admin", "instructor", "evaluator"] },
        { label: "Calendar", href: `${base}/learning/calendar`, icon: "calendar" },
        { label: "Media library", href: `${base}/learning/media`, icon: "image" },
        { label: "Certificates", href: `${base}/learning/certificates`, icon: "graduation", roles: ["owner", "admin"] },
      ],
    },
    {
      label: "Live & community",
      items: [
        { label: "Live sessions", href: `${base}/live/sessions`, icon: "video", module: "Live" },
      ],
    },
  ];

  if (membership.preset === "school") {
    groups.push({
      label: "School",
      items: [
        { label: "Academic structure", href: `${base}/school/academic`, icon: "calendar", roles: SCHOOL_ROLES["SC-01"] },
        { label: `${learner} roster`, href: `${base}/school/roster`, icon: "users", roles: SCHOOL_ROLES["SC-02"] },
        ...(showsTenantLearningAdminScreen(membership, isDemo, "SC-03")
          ? [{ label: "Attendance", href: `${base}/school/attendance`, icon: "check" as const }] : []),
        { label: "Report cards", href: `${base}/school/report-cards`, icon: "book", roles: SCHOOL_ROLES["SC-04"] },
        // SC-05 excludes guardians by design: guardians use the SC-07 portal (single source: SCHOOL_ROLES).
        { label: "Guardians", href: `${base}/school/guardians`, icon: "users", roles: SCHOOL_ROLES["SC-05"] },
        { label: "Tuition", href: `${base}/school/tuition`, icon: "credit-card", roles: SCHOOL_ROLES["SC-06"] },
      ],
    });
  }
  if (membership.preset === "higher_ed") {
    groups.push({
      label: "University",
      items: [
        ...(showsTenantLearningAdminScreen(membership, isDemo, "HE-01")
          ? [{ label: "Academic configuration", href: `${base}/university/academic`, icon: "calendar" as const }] : []),
        ...(showsTenantLearningAdminScreen(membership, isDemo, "HE-02")
          ? [{ label: "Study offerings", href: `${base}/university/offerings`, icon: "layers" as const }] : []),
        { label: "Semester grades", href: `${base}/university/grades`, icon: "book", roles: SCHOOL_ROLES["HE-03"] },
      ],
    });
  }
  if (membership.preset === "corporate") {
    groups.push({
      label: "Corporate",
      items: [
        { label: "Employee groups", href: `${base}/corporate/groups`, icon: "users" },
        { label: "Training assignments", href: `${base}/corporate/assignments`, icon: "flag" },
        { label: "Competencies", href: `${base}/corporate/competencies`, icon: "chart" },
        { label: "Team dashboard", href: `${base}/corporate/team`, icon: "grid", roles: ["owner", "admin", "supervisor"] },
      ],
    });
  }
  if (membership.preset === "community" || membership.preset === "creator") {
    groups.push({
      label: "Community",
      items: [
        { label: "Feed", href: `${base}/community`, icon: "globe" },
        { label: "Groups & events", href: `${base}/community/groups`, icon: "users" },
        { label: "Achievements", href: `${base}/community/achievements`, icon: "sparkles" },
        { label: "Moderation", href: `${base}/community/moderation`, icon: "shield", roles: ["owner", "admin", "moderator"] },
      ],
    });
  }

  if (!["community", "creator"].includes(membership.preset) && membership.modules.includes("Community")) {
    groups.push({
      label: "Community",
      items: [
        { label: "Community feed", href: `${base}/community`, icon: "globe", module: "Community" },
        { label: "Groups & events", href: `${base}/community/groups`, icon: "users", module: "Community" },
        { label: "Achievements", href: `${base}/community/achievements`, icon: "sparkles", module: "Community" },
      ],
    });
  }

  groups.push(
    {
      label: "Commerce",
      items: [
        { label: "Listings", href: `${base}/commerce/listings`, icon: "credit-card", roles: ["owner", "admin"], module: "Commerce" },
        { label: "Orders", href: `${base}/commerce/orders`, icon: "folder", roles: ["owner", "admin", "finance"], module: "Commerce" },
        { label: "Sales reports", href: `${base}/commerce/reports`, icon: "chart", roles: ["owner", "admin", "finance"], module: "Commerce" },
      ],
    },
    {
      label: "AI",
      items: [
        { label: "AI authoring", href: `${base}/ai/authoring`, icon: "sparkles", module: "AI" },
        { label: "AI review", href: `${base}/ai/review`, icon: "eye", module: "AI" },
        { label: "AI settings", href: `${base}/ai/settings`, icon: "settings", roles: ["owner", "admin"], module: "AI" },
      ],
    },
    {
      label: "Operations",
      items: [
        { label: "Reports", href: `${base}/reports`, icon: "chart" },
        { label: "Exports", href: `${base}/reports/exports`, icon: "download", roles: ["owner", "admin"] },
        { label: "Integrations", href: `${base}/integrations`, icon: "link", roles: ["owner", "admin"] },
        { label: "Automation", href: `${base}/automation`, icon: "workflow", roles: ["owner", "admin"], module: "Automation" },
      ],
    },
    {
      label: "Settings",
      items: [
        { label: "Branding", href: `${base}/settings/branding`, icon: "image", roles: ["owner", "admin"] },
        { label: "Modules", href: `${base}/modules`, icon: "grid", roles: ["owner", "admin"] },
        { label: "Subscription", href: `${base}/billing`, icon: "credit-card", roles: ["owner", "finance", "admin"] },
        { label: "Usage", href: `${base}/billing/usage`, icon: "activity", roles: ["owner", "admin"] },
        { label: "Privacy", href: `${base}/settings/privacy`, icon: "lock", roles: ["owner", "admin"] },
        { label: "Audit & support", href: `${base}/settings/audit`, icon: "shield", roles: ["owner", "admin"] },
        { label: "White-label", href: `${base}/settings/white-label`, icon: "globe", roles: ["owner"] },
      ],
    },
  );

  return groups
    .map((group) => ({ ...group, items: group.items.filter((item) => hasRole(membership, item.roles) && hasModule(membership, item.module)) }))
    .filter((group) => group.items.length > 0);
}

function teachGroups(membership: MembershipVM, slug: string, isDemo: boolean): NavGroup[] {
  const base = `/t/${slug}`;
  const t = TERMS[membership.preset];
  const schoolTeach: NavItem[] = [];
  // Instructors keep the same per-screen grants in teach mode as in manage mode.
  if (membership.preset === "school") {
    if (showsTenantLearningAdminScreen(membership, isDemo, "SC-03")) {
      schoolTeach.push({ label: "Attendance", href: `${base}/school/attendance`, icon: "check" });
    }
    if (SCHOOL_ROLES["SC-04"]!.includes("instructor")) {
      schoolTeach.push({ label: "Report cards", href: `${base}/school/report-cards`, icon: "book" });
    }
  }
  if (membership.preset === "higher_ed") {
    if (showsTenantLearningAdminScreen(membership, isDemo, "HE-02")) {
      schoolTeach.push({ label: "Study offerings", href: `${base}/university/offerings`, icon: "layers" });
    }
    if (SCHOOL_ROLES["HE-03"]!.includes("instructor")) {
      schoolTeach.push({ label: "Semester grades", href: `${base}/university/grades`, icon: "book" });
    }
  }
  const items = ([
        { label: "Overview", href: `${base}/teach`, icon: "home" },
        { label: `My ${t.course.toLowerCase()}s`, href: `${base}/learning/courses`, icon: "book" },
        { label: "Cohorts & roster", href: `${base}/learning/offerings`, icon: "users" },
        { label: "Evaluation", href: `${base}/learning/evaluation`, icon: "check" },
        { label: "Gradebook", href: `${base}/learning/grades`, icon: "chart" },
        { label: "Calendar", href: `${base}/learning/calendar`, icon: "calendar" },
        ...schoolTeach,
        { label: "Live sessions", href: `${base}/live/sessions`, icon: "video", module: "Live" },
        { label: "AI authoring", href: `${base}/ai/authoring`, icon: "sparkles", module: "AI" },
        { label: "Reports", href: `${base}/reports`, icon: "chart" },
   ] as NavItem[]).filter((item) => hasModule(membership, item.module));
  return [{ label: "Teaching", items }];
}

function learnGroups(membership: MembershipVM, slug: string): NavGroup[] {
  const base = `/t/${slug}`;
  const items = ([
    { label: "Home", href: `${base}/learn`, icon: "home" },
    { label: "My learning", href: `${base}/learn/courses`, icon: "book" },
    { label: "Schedule", href: `${base}/learn/schedule`, icon: "calendar" },
    { label: "Progress", href: `${base}/learn/progress`, icon: "chart" },
    { label: "Certificates", href: `${base}/learn/certificates`, icon: "graduation" },
    { label: "Notifications", href: `${base}/learn/notifications`, icon: "bell" },
    { label: "AI tutor", href: `${base}/learn/ai`, icon: "sparkles", module: "AI" },
    { label: "Community", href: `${base}/community`, icon: "globe", module: "Community" },
   ] as NavItem[]).filter((item) => hasModule(membership, item.module));
  return [{ label: "Learning", items }];
}

function guardianGroups(membership: MembershipVM, slug: string): NavGroup[] {
  const base = `/t/${slug}`;
  return [
    {
      label: "Guardian",
      items: ([
        { label: "Linked child", href: `${base}/guardian`, icon: "users" },
        { label: "Notifications", href: `${base}/learn/notifications`, icon: "bell" },
        { label: "AI tutor", href: `${base}/learn/ai`, icon: "sparkles", module: "AI" },
      ] satisfies NavItem[]).filter((item) => hasModule(membership, item.module)),
    },
  ];
}

export function tenantNavigation(membership: MembershipVM, slug: string, mode: WorkspaceMode, isDemo = false): NavGroup[] {
  if (membership.roles.includes("guardian") && !membership.roles.includes("learner")) {
    return guardianGroups(membership, slug);
  }
  if (mode === "learn") return learnGroups(membership, slug);
  if (mode === "teach") return teachGroups(membership, slug, isDemo);
  return manageGroups(membership, slug, isDemo);
}

export const platformGroups: NavGroup[] = [
  {
    label: "Platform",
    items: [
      { label: "Overview", href: "/platform/overview", icon: "home" },
      { label: "Tenants", href: "/platform/tenants", icon: "building" },
      { label: "Plans", href: "/platform/plans", icon: "layers" },
      { label: "Module catalog", href: "/platform/modules", icon: "grid" },
      { label: "Billing", href: "/platform/billing", icon: "credit-card" },
      { label: "Usage & health", href: "/platform/usage", icon: "activity" },
      { label: "Support", href: "/platform/support", icon: "help" },
      { label: "White-label", href: "/platform/white-label", icon: "globe" },
      { label: "Settings", href: "/platform/settings", icon: "settings" },
    ],
  },
];

export const accountGroups: NavGroup[] = [
  {
    label: "Account",
    items: [
      { label: "Profile & preferences", href: "/account/profile", icon: "user" },
      { label: "Workspaces", href: "/account/workspaces", icon: "grid" },
      { label: "Sign in & security", href: "/auth/sign-in", icon: "lock" },
    ],
  },
];

const segmentLabels: Record<string, string> = {
  t: "Workspace",
  platform: "Platform",
  account: "Account",
  onboarding: "Onboarding",
  learn: "Learning",
  learning: "Learning",
  organization: "Organization",
  settings: "Settings",
  overview: "Overview",
  branches: "Branches",
  members: "Members",
  roles: "Roles",
  courses: "Courses",
  offerings: "Offerings",
  builder: "Builder",
  versions: "Versions",
  enrollments: "Enrollments",
  assessments: "Assessments",
  assignments: "Assignments",
  evaluation: "Evaluation",
  grades: "Grades",
  calendar: "Calendar",
  media: "Media",
  certificates: "Certificates",
  teach: "Teaching",
  exams: "Examinations",
  ai: "AI",
  live: "Live",
  commerce: "Commerce",
  school: "School",
  university: "University",
  corporate: "Corporate",
  community: "Community",
  reports: "Reports",
  integrations: "Integrations",
  automation: "Automation",
  billing: "Billing",
  usage: "Usage",
  privacy: "Privacy",
  audit: "Audit & support",
  modules: "Modules",
  branding: "Branding",
  profile: "Profile",
  workspaces: "Workspaces",
  tenants: "Tenants",
  plans: "Plans",
  support: "Support",
  sessions: "Sessions",
  schedule: "Schedule",
  progress: "Progress",
  notifications: "Notifications",
  checklist: "Checklist",
  assisted: "Assisted onboarding",
  setup: "Setup",
  attendance: "Attendance",
  roster: "Roster",
  academic: "Academic structure",
  "report-cards": "Report cards",
  guardians: "Guardians",
  tuition: "Tuition",
  "question-bank": "Question bank",
  authoring: "AI authoring",
  review: "AI review",
  listings: "Listings",
  orders: "Orders",
  "my-orders": "My orders",
  exports: "Exports",
  imports: "Import mapping",
  runs: "Automation runs",
  groups: "Groups",
  competencies: "Competencies",
  team: "Team dashboard",
  achievements: "Achievements",
  moderation: "Moderation",
  "white-label": "White-label",
  guardian: "Guardian portal",
  incidents: "Exam incidents",
  recovery: "Recovery",
  access: "Access",
  storefront: "Storefront",
};

export function crumbs(pathname: string, tenantSlug?: string): { label: string; href?: string }[] {
  const segments = pathname.split("/").filter(Boolean);
  const output: { label: string; href?: string }[] = [];
  let accumulated = "";
  for (const segment of segments) {
    accumulated += `/${segment}`;
    if (segment === tenantSlug) continue;
    const label = segment === "review" && /^\/t\/[^/]+\/live\/sessions\/[^/]+\/review$/.test(accumulated)
      ? "Live review"
      : segmentLabels[segment] ?? (/^\[|^(?:[a-z0-9]{6,}|\d+)$/.test(segment) ? "Detail" : segment);
    output.push({ label, href: accumulated });
  }
  return output.slice(-3);
}
