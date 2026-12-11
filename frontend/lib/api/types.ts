/**
 * Provisional web view-model contracts.
 *
 * These types are derived from PRD FR/BR requirements, DESIGN.md and app-flow.md.
 * They are NOT approved API endpoints. The future Go API must be mapped through the
 * ports in `lib/api/ports.ts` after contract review (see docs/frontend/handoff.md).
 */

export type Locale = "id" | "en";

export type PresetKey =
  | "school"
  | "higher_ed"
  | "corporate"
  | "training_center"
  | "creator"
  | "community";

export type RoleKey =
  | "owner"
  | "admin"
  | "branch_admin"
  | "instructor"
  | "evaluator"
  | "learner"
  | "guardian"
  | "finance"
  | "supervisor"
  | "moderator"
  | "platform_admin"
  | "support";

export type WorkspaceMode = "manage" | "teach" | "learn";

export type TenantLifecycle =
  | "provisioning"
  | "trial"
  | "active"
  | "past_due"
  | "restricted"
  | "suspended"
  | "archived";

export type StatusTone = "neutral" | "accent" | "success" | "warning" | "danger" | "info";

export type IconName =
  | "activity"
  | "alert"
  | "arrow-left"
  | "arrow-right"
  | "bell"
  | "book"
  | "database"
  | "building"
  | "calendar"
  | "chart"
  | "chat"
  | "check"
  | "chevron-down"
  | "chevron-right"
  | "clock"
  | "close"
  | "copy"
  | "credit-card"
  | "download"
  | "edit"
  | "external"
  | "eye"
  | "filter"
  | "flag"
  | "folder"
  | "globe"
  | "graduation"
  | "grid"
  | "help"
  | "home"
  | "image"
  | "info"
  | "layers"
  | "link"
  | "lock"
  | "logout"
  | "mail"
  | "menu"
  | "minus"
  | "monitor"
  | "moon"
  | "play"
  | "plus"
  | "refresh"
  | "search"
  | "settings"
  | "shield"
  | "sparkles"
  | "sun"
  | "upload"
  | "user"
  | "users"
  | "video"
  | "workflow"
  | "warning"
  | "wifi-off"
  | "x";

// ---------------------------------------------------------------------------
// Session and workspace context
// ---------------------------------------------------------------------------

export interface TenantBrandVM {
  accent: string | null;
  accentValid: boolean;
  foreground: string;
  logoInitials: string;
}

export interface BranchVM {
  id: string;
  name: string;
  code: string;
  status: "active" | "inactive";
}

export interface MembershipVM {
  tenantId: string;
  tenantName: string;
  slug: string;
  preset: PresetKey;
  lifecycle: TenantLifecycle;
  roles: RoleKey[];
  modes: WorkspaceMode[];
  branches: BranchVM[];
  brand: TenantBrandVM;
  modules: string[];
  planName: string;
  trialEndsAt?: string;
  unreadNotifications: number;
}

export interface UserVM {
  id: string;
  name: string;
  email: string;
  initials: string;
  locale: Locale;
  timeZone: string;
  platformAccess: boolean;
}

export interface SessionVM {
  user: UserVM;
  canCreateWorkspace?: boolean;
  memberships: MembershipVM[];
  activeTenantId: string | null;
  activeBranchId: string | "all";
  mode: WorkspaceMode;
}

export type Scenario =
  | "success"
  | "loading"
  | "empty"
  | "error"
  | "denied"
  | "timeout"
  | "offline"
  | "quota"
  | "suspended"
  | "pending";

export type PortErrorCode =
  | "session_expired"
  | "denied"
  | "not_found"
  | "timeout"
  | "offline"
  | "error"
  | "quota"
  | "suspended"
  | "unavailable";

// ---------------------------------------------------------------------------
// Shared presentation blocks (composed by screen payloads, not a generic page)
// ---------------------------------------------------------------------------

export interface MetricVM {
  id: string;
  label: string;
  value: string;
  unit?: string;
  delta?: string;
  trend?: "up" | "down" | "flat";
  definition: string;
  period?: string;
}

export type CellAlignment = "start" | "end";

export interface ColumnVM {
  key: string;
  label: string;
  align?: CellAlignment;
  sortable?: boolean;
  priority?: "primary" | "secondary" | "meta";
}

export interface CellVM {
  text: string;
  textVars?: Record<string, string | number>;
  sub?: string;
  kind?: "text" | "badge" | "mono" | "link" | "strong";
  tone?: StatusTone;
  href?: string;
}

export interface RowVM {
  id: string;
  href?: string;
  actionLabel?: string;
  cells: Record<string, CellVM>;
}

export interface TableVM {
  caption: string;
  columns: ColumnVM[];
  rows: RowVM[];
  total: number;
  page: number;
  pageSize: number;
  emptyTitle: string;
  emptyDescription: string;
  bulkActions?: string[];
}

export interface ChartPointVM {
  label: string;
  value: number;
}

export interface ChartVM {
  title: string;
  description: string;
  unit: string;
  kind: "bar" | "line";
  points: ChartPointVM[];
  summary?: string;
  tableEquivalent: { label: string; value: string }[];
}

export interface QueueItemVM {
  id: string;
  title: string;
  meta: string;
  due?: string;
  tone: StatusTone;
  href?: string;
  actionLabel?: string;
}

export interface ChecklistItemVM {
  id: string;
  label: string;
  description: string;
  state: "done" | "active" | "pending" | "blocked";
  href?: string;
  help?: string;
}

export interface TimelineEventVM {
  id: string;
  actor: string;
  action: string;
  target?: string;
  at: string;
  reason?: string;
  scope?: string;
}

export interface TabVM {
  id: string;
  label: string;
  href?: string;
  count?: number;
}

export interface StatusSummaryVM {
  label: string;
  tone: StatusTone;
  detail?: string;
}

export interface ActionLinkVM {
  label: string;
  href?: string;
  kind: "primary" | "secondary" | "danger";
  disabledReason?: string;
}

// ---------------------------------------------------------------------------
// FE00 — system states (SY-01, SY-02)
// ---------------------------------------------------------------------------

export type SystemReason =
  | "no_access"
  | "module_disabled"
  | "quota"
  | "restricted"
  | "suspended"
  | "not_found"
  | "offline"
  | "error"
  | "reconnect"
  | "update_required";

export interface SystemStatePayload {
  reason: SystemReason;
  eyebrow: string;
  title: string;
  description: string;
  tone: StatusTone;
  contextLabel: string;
  tenantName?: string;
  details: { label: string; value: string }[];
  primary: ActionLinkVM;
  secondary?: ActionLinkVM;
  helpText: string;
  requestId?: string;
  lastSyncedAt?: string;
}

export interface RecoveryPayload extends SystemStatePayload {
  steps: { label: string; state: "done" | "active" | "pending" }[];
  checkedAt: string;
}

// ---------------------------------------------------------------------------
// FE01 — authentication, global account, onboarding
// ---------------------------------------------------------------------------

export type AuthVariant = "sign-in" | "mfa" | "reset-request" | "reset-confirm" | "expired";

export interface DemoAccountVM {
  email: string;
  label: string;
  persona: string;
  password: string;
}

export interface AuthPayload {
  variant: AuthVariant;
  productName: string;
  tenantName?: string;
  supportEmail: string;
  mfaHint?: string;
  demoResetToken: string;
  demoAccounts: DemoAccountVM[];
  notice?: string;
}

export interface SessionDeviceVM {
  id: string;
  device: string;
  browser: string;
  location: string;
  lastActiveAt: string;
  current: boolean;
  risk?: "new_location" | "shared_device";
}

export interface AccountProfilePayload {
  user: UserVM;
  preferences: {
    locale: Locale;
    timeZone: string;
    emailNotifications: boolean;
    productUpdates: boolean;
  };
  sessions: SessionDeviceVM[];
  exportRequest?: {
    id: string;
    status: "queued" | "ready" | "expired" | "denied";
    requestedAt: string;
  };
  deletionRequest?: { status: "pending_verification" | "scheduled"; requestedAt: string };
  dataCategories: string[];
}

export interface InvitationVM {
  id: string;
  tenantName: string;
  slug: string;
  preset: PresetKey;
  invitedBy: string;
  role: string;
  expiresAt: string;
  status: "pending" | "expired" | "accepted";
}

export interface WorkspacesPayload {
  memberships: MembershipVM[];
  invitations: InvitationVM[];
  recentTenants: { tenantId: string; name: string; slug: string; lastUsedAt: string }[];
  canCreate: boolean;
}

export interface PlanCardVM {
  id: string;
  name: string;
  audience: string;
  priceLabel: string;
  priceNote: string;
  features: string[];
  limits: string[];
  ctaLabel: string;
  highlighted: boolean;
  trialDays: number;
}

export interface TemplateCardVM {
  key: PresetKey;
  label: string;
  description: string;
  bestFor: string;
  defaultModules: string[];
  terminology: Record<string, string>;
}

export interface MarketingPayload {
  headline: string;
  subhead: string;
  proofPoints: { title: string; detail: string }[];
  plans: PlanCardVM[];
  templates: TemplateCardVM[];
  faqs: { question: string; answer: string }[];
  pricingNote: string;
}

export interface SetupStepVM {
  id: string;
  label: string;
  status: "done" | "current" | "pending";
}

interface OnboardingSetupContent {
  steps: SetupStepVM[];
  templates: (Pick<TemplateCardVM, "key" | "label" | "terminology"> & { description?: string })[];
  requirements: string[];
}

export type OnboardingSetupPayload = OnboardingSetupContent & ({
  mode: "demo";
  defaultTemplate: PresetKey;
  slugSuggestion: string;
  trialDays: number;
  ownershipOptions: { value: string; label: string; detail: string }[];
  branchSeed: string[];
} | {
  mode: "live";
});

export interface CsvIssueVM {
  row: number;
  field: string;
  message: string;
  severity: "error" | "warning";
}

export interface CsvPreviewVM {
  fileName: string;
  columns: string[];
  rows: Record<string, string>[];
  issues: CsvIssueVM[];
  summary: { valid: number; warnings: number; errors: number };
}

export interface AssistedOnboardingPayload {
  caseId: string;
  customer: string;
  targetTenant: string;
  assignedTo: string;
  csvPreview: CsvPreviewVM;
  provisioning: {
    id: string;
    status: "queued" | "running" | "succeeded" | "failed" | "needs_attention";
    steps: { label: string; state: "done" | "active" | "pending" | "failed"; detail?: string }[];
    startedAt?: string;
  };
  supportAccess: {
    caseId: string;
    scope: string;
    expiresAt: string;
    approvedBy: string;
    reason: string;
  };
  activity: TimelineEventVM[];
  allowedActions: string[];
}

export interface ActivationChecklistPayload {
  completion: { done: number; total: number };
  sections: { id: string; title: string; items: ChecklistItemVM[] }[];
  nextAction: { label: string; href: string };
  blockers: string[];
}

// ---------------------------------------------------------------------------
// FE02 — tenant workspace, organization and tenant settings (TN-01 … TN-11)
// ---------------------------------------------------------------------------

/**
 * Verified scope shown on every tenant screen. Role and branch differences are visible
 * presentation state only; the future Go API remains the authorization authority.
 */
export interface TenantScopeVM {
  tenantName: string;
  slug: string;
  preset: PresetKey;
  lifecycle: TenantLifecycle;
  planName: string;
  roleLabel: string;
  branchLabel: string;
  branchScope: "all" | "single";
  scopeNotice?: string;
  grants: {
    organization: boolean;
    roles: boolean;
    billing: boolean;
    billingWrite: boolean;
    modules: boolean;
    privacy: boolean;
    audit: boolean;
    whiteLabel: boolean;
  };
}

/** A dashboard queue: title, purpose and a bounded set of source-derived items. */
export interface DashboardQueueVM {
  id: string;
  title: string;
  description: string;
  emptyText: string;
  items: QueueItemVM[];
  href?: string;
  actionLabel?: string;
}

export interface NoticeVM {
  id: string;
  tone: StatusTone;
  title: string;
  description: string;
}

export interface TenantOverviewPayload {
  scope: TenantScopeVM;
  period: { label: string; from: string; to: string; timeZone: string };
  metrics: MetricVM[];
  activity: ChartVM;
  queues: DashboardQueueVM[];
  onboarding: {
    visible: boolean;
    done: number;
    total: number;
    items: ChecklistItemVM[];
    note: string;
    action: ActionLinkVM;
  };
  branchTable: TableVM;
  notices: NoticeVM[];
}

export interface BranchRecordVM {
  id: string;
  name: string;
  code: string;
  status: "active" | "inactive";
  capacity: number;
  learners: number;
  departments: number;
  groups: number;
  timeZone: string;
  address: string;
  /** False when the branch is not offered in the workspace branch switcher. */
  selectable: boolean;
  note?: string;
}

export interface DepartmentMappingVM {
  id: string;
  name: string;
  branchName: string;
  groups: { id: string; name: string; members: number; lead: string }[];
}

export interface BranchesPayload {
  scope: TenantScopeVM;
  branches: BranchRecordVM[];
  table: TableVM;
  departments: DepartmentMappingVM[];
  warnings: NoticeVM[];
  limits: { maxBranches: number; used: number; note: string };
  createDisabledReason?: string;
  mappingDisabledReason: string;
  note: string;
}

export type MemberStatus = "active" | "invited" | "suspended" | "expired" | "revoked";

export interface MemberVM {
  id: string;
  name: string;
  email: string;
  initials: string;
  roleLabels: string[];
  branchLabels: string[];
  status: MemberStatus;
  lastActiveAt: string;
  note?: string;
}

export interface MembersPayload {
  scope: TenantScopeVM;
  members: MemberVM[];
  filters: {
    roles: { value: string; label: string }[];
    branches: { value: string; label: string }[];
    statuses: { value: MemberStatus; label: string }[];
  };
  inviteRoles: { value: string; label: string; scope: string; note: string }[];
  inviteAllBranches: boolean;
  csvPreview: CsvPreviewVM;
  notices: NoticeVM[];
  inviteDisabledReason?: string;
  importDisabledReason?: string;
  suspendDisabledReason?: string;
  note: string;
}

export type GrantLevel = "full" | "scoped" | "none";

export interface RoleCardVM {
  id: string;
  name: string;
  summary: string;
  system: boolean;
  members: number;
  scopeLabel: string;
  branchLabels: string[];
  grantSummary: string;
  highRisk: boolean;
}

export interface PermissionAreaVM {
  id: string;
  label: string;
  description: string;
  /** Role id → grant level. Missing keys are treated as "none". */
  grants: Record<string, GrantLevel>;
}

export interface RolesPayload {
  scope: TenantScopeVM;
  roles: RoleCardVM[];
  matrix: {
    columns: { id: string; label: string }[];
    areas: PermissionAreaVM[];
    legend: { level: GrantLevel; label: string }[];
  };
  branchGrants: TableVM;
  highRisk: {
    roleId: string;
    title: string;
    description: string;
    requirements: string[];
    confirmLabel: string;
    recipientEmail: string;
    disabledReason: string;
    warning: string;
  };
  disclaimer: string;
}

export interface BrandingPayload {
  scope: TenantScopeVM;
  accent: { value: string | null; fallback: string; valid: boolean; note: string };
  terminology: { key: string; label: string; value: string; example: string }[];
  locale: { value: Locale; options: { value: Locale; label: string }[]; note: string };
  timeZone: { value: string; options: string[]; note: string };
  domain: {
    host: string;
    status: "verified" | "pending" | "unverified";
    dnsRecord: string;
    checkedAt?: string;
    note: string;
  };
  preview: { productName: string; courseLabel: string; navLabels: string[]; mobileNavLabels: string[]; footerNote: string };
  savedAt: string;
  canEdit: boolean;
  domainDisabledReason: string;
  terminologyDisabledReason: string;
  note: string;
}

export type ModuleState = "enabled" | "available" | "locked" | "dependency";

export interface ModuleVM {
  id: string;
  name: string;
  category: string;
  description: string;
  state: ModuleState;
  stateLabel: string;
  dependencies: string[];
  dependents: string[];
  planRequirement: string;
  impact: string[];
  historyNote?: string;
}

export interface ModulesPayload {
  scope: TenantScopeVM;
  plan: { name: string; included: string[]; note: string };
  modules: ModuleVM[];
  summary: { enabled: number; available: number; locked: number };
  activationDisabledReason: string;
  note: string;
}

export type InvoiceStatus = "paid" | "pending" | "past_due" | "refunded";

export interface InvoiceVM {
  id: string;
  period: string;
  issuedAt: string;
  dueAt: string;
  amountLabel: string;
  status: InvoiceStatus;
  statusLabel: string;
  note?: string;
}

export interface PlanChangeVM {
  id: string;
  name: string;
  priceLabel: string;
  billingPeriod: string;
  changeKind: "upgrade" | "downgrade" | "none";
  effectiveDate: string;
  taxNote: string;
  limits: string[];
  impact: string[];
  current: boolean;
}

export interface BillingPayload {
  scope: TenantScopeVM;
  subscription: {
    planName: string;
    status: TenantLifecycle;
    statusLabel: string;
    renewalAt: string;
    trialEndsAt?: string;
    seats: string;
    billingContact: string;
    currency: string;
    note: string;
  };
  invoices: InvoiceVM[];
  invoiceTable: TableVM;
  plans: PlanChangeVM[];
  pendingChange?: { planName: string; effectiveDate: string; note: string };
  pastDue?: { invoiceId: string; amountLabel: string; dueAt: string; restriction: string; note: string };
  commerce: {
    enabled: boolean;
    title: string;
    description: string;
    note: string;
    metrics: { label: string; value: string }[];
    href?: string;
    actionLabel: string;
  };
  changeDisabledReason: string;
  payDisabledReason: string;
  note: string;
}

export interface QuotaVM {
  id: string;
  label: string;
  definition: string;
  used: number;
  limit: number;
  usedLabel: string;
  limitLabel: string;
  unit: string;
  tone: StatusTone;
  resetAt: string;
  overageNote: string;
}

export interface AddOnVM {
  id: string;
  name: string;
  description: string;
  priceLabel: string;
  status: "active" | "available" | "requested";
  statusLabel: string;
  dependency?: string;
  requestDisabledReason: string;
}

export interface UsagePayload {
  scope: TenantScopeVM;
  period: { label: string; resetAt: string; timeZone: string };
  quotas: QuotaVM[];
  addOns: AddOnVM[];
  liveCapacity: { label: string; value: string; detail: string }[];
  notes: string[];
  overageDisabledReason: string;
  purchaseDisabledReason: string;
}

export interface PolicyFieldVM {
  id: string;
  label: string;
  description: string;
  value: string;
  editable: boolean;
  disabledReason?: string;
}

export interface ExportRequestVM {
  id: string;
  scope: string;
  /** Raw Go kind (export|delete|rectify|guardian-change); `scope` is its humanized label. */
  kind?: string;
  /** Raw Go state (requested|verifying|in_review|executing|completed|rejected|blocked_legal_hold). */
  state?: string;
  subjectUserId?: string;
  requestedBy: string;
  requestedAt: string;
  status: "queued" | "processing" | "ready" | "expired" | "denied";
  statusLabel: string;
  canBegin?: boolean;
  canApprove?: boolean;
  canReject?: boolean;
  canExecute?: boolean;
  executeDisabledReason?: string;
  expiresAt?: string;
  note?: string;
}

export interface PrivacyPayload {
  scope: TenantScopeVM;
  consent: { title: string; summary: string; fields: PolicyFieldVM[]; lastReviewedAt: string; saveDisabledReason: string };
  guardian: { title: string; summary: string; fields: PolicyFieldVM[] };
  retention: {
    title: string;
    explanation: string;
    rows: { id: string; category: string; period: string; basis: string; note?: string }[];
  };
  exportRequests: ExportRequestVM[];
  exportTable: TableVM;
  requestDisabledReason: string;
  notes: string[];
  /** WP14-C legal holds; absent in older demo payloads renders no card. */
  legalHolds?: LegalHoldVM[];
  legalHoldsUnavailable?: boolean;
  legalHoldDisabledReason?: string;
}

export interface AuditPayload {
  scope: TenantScopeVM;
  events: TimelineEventVM[];
  filterOptions: { value: string; label: string }[];
  supportAccess: {
    caseOptions: { id: string; label: string; subject: string; severity: string }[];
    scopeOptions: { id: string; label: string; detail: string }[];
    durationOptions: { value: string; label: string }[];
    policy: string;
    current?: { caseId: string; scope: string; expiresAt: string; approvedBy: string; reason: string; active: boolean };
    confirmDisabledReason?: string;
  };
  ownerTransfer: {
    currentOwner: string;
    candidates: { id: string; name: string; email: string; role: string }[];
    requirements: string[];
    steps: { label: string; state: "done" | "active" | "pending" }[];
    confirmDisabledReason: string;
    warning: string;
  };
  notes: string[];
  /** WP14-D support tickets; absent in demo payloads renders no card. */
  supportTickets?: SupportTicketVM[];
  supportTicketsUnavailable?: boolean;
}

export type WhiteLabelStatus =
  | "draft"
  | "requested"
  | "review"
  | "quoted"
  | "entitled"
  | "config_validated"
  | "queued"
  | "built"
  | "submission_ready"
  | "submitted"
  | "approved"
  | "rejected"
  | "released"
  | "withdrawn";

export interface WhiteLabelPayload {
  scope: TenantScopeVM;
  request: {
    id: string;
    packageName: string;
    status: WhiteLabelStatus;
    statusLabel: string;
    submittedAt: string;
    updatedAt: string;
    owner: string;
  };
  steps: { id: string; label: string; state: "done" | "active" | "pending" | "blocked"; detail?: string }[];
  config: {
    appName: string;
    bundleId: string;
    domain: string;
    themeAccent: string | null;
    icon: { label: string; value: string; status: "received" | "pending" | "rejected"; note: string };
    storeMetadata: { label: string; value: string; state: "ready" | "pending" }[];
    fieldsDisabledReason: string;
  };
  queue: {
    id: string;
    platform: string;
    status: string;
    statusLabel: string;
    updatedAt: string;
    note: string;
    tone: StatusTone;
  }[];
  approval: { note: string; disclaimer: string; storePolicyNote: string };
  /** Server submission policy (Go `SubmissionPolicy`); present only on live payloads. */
  submitAllowed?: boolean;
  requestDisabledReason?: string;
  configDisabledReason: string;
  limitations: string[];
}

/** TN-11: submit one white-label request (Go `submitWhiteLabelReq`). Records a request only; never builds an app. */
export interface WhiteLabelSubmitInput {
  packageName: string;
  appName: string;
  bundleId: string;
  /** Optional hostname without scheme/port/path; sent lowercased/trimmed. */
  domain?: string;
  /** Optional `#RRGGBB` accent; sent trimmed/uppercased. */
  themeAccent?: string;
  /** Optional file reference, not a path. */
  iconRef?: string;
  note?: string;
}

// ---------------------------------------------------------------------------
// FE03 — platform console (PL-01 … PL-09)
//
// The platform console is a separate neutral-branded control plane. These view models carry
// platform-level tenant metadata only: never tenant-private grades, messages, media or AI
// content, and never a credential value.
// ---------------------------------------------------------------------------

export type PlatformRole = "platform_admin" | "support";

/** Effective platform role for the signed-in user. Presentation intent only; the Go API decides. */
export interface PlatformAccessVM {
  role: PlatformRole;
  roleLabel: string;
  grants: {
    tenantLifecycle: boolean;
    planPublish: boolean;
    whiteLabelBuild: boolean;
    providerVerify: boolean;
    supportCaseWrite: boolean;
    supportApproval: boolean;
  };
  readOnlyReason?: string;
}

export interface PlatformTenantVM {
  id: string;
  name: string;
  slug: string;
  preset: PresetKey;
  lifecycle: TenantLifecycle;
  lifecycleLabel: string;
  planName: string;
  ownerName: string;
  /** Masked in every platform list view; only unmasked in detail with an active support grant. */
  ownerEmail: string;
  learners: number;
  seats: number;
  seatsLabel: string;
  renewalAt: string | null;
  renewalLabel: string;
  mrrLabel: string;
  storageGb: number | null;
  aiMessages: number | null;
  note?: string;
}

export interface PlatformTenantDetailVM {
  tenant: PlatformTenantVM;
  ownerEmail: string;
  ownerEmailVisible: boolean;
  plan: { name: string; version: string; modules: string[]; limits: string[] };
  usage: { label: string; value: string }[];
  supportGrant?: SupportGrantVM;
  authorizationNote: string;
  permittedAreas: { label: string; detail: string; available: boolean }[];
}

export type PlanVersionStatus = "published" | "draft" | "retired";

export interface PlanLimitVM {
  key: string;
  label: string;
  /** Null means the administrator has not published this limit; never rendered as zero. */
  value: number | null;
  valueLabel: string;
}

export interface PlanVersionVM {
  id: string;
  planId: string;
  planName: string;
  version: number;
  versionLabel: string;
  status: PlanVersionStatus;
  statusLabel: string;
  effectiveAt: string;
  effectiveLabel: string;
  limits: PlanLimitVM[];
  modules: string[];
  note: string;
}

export interface PlanDiffVM {
  from: { id: string; label: string };
  to: { id: string; label: string };
  effectiveAt: string;
  effectiveRule: string;
  modulesAdded: string[];
  modulesRemoved: string[];
  limitChanges: { key: string; label: string; from: string; to: string; direction: "increase" | "decrease" }[];
  impacts: string[];
  publishable: boolean;
  publishBlockedReason?: string;
}

export type PlatformModuleStatus = "enabled" | "available" | "locked";

export interface PlatformModuleVM {
  key: string;
  name: string;
  category: string;
  description: string;
  status: PlatformModuleStatus;
  statusLabel: string;
  dependencies: string[];
  dependents: string[];
  tenantsUsing: number;
  tenantSlugs: string[];
  activationImpact: string[];
}

export type ReconciliationStatus = "pending" | "verified" | "failed" | "refunded";

export interface ReconciliationVM {
  invoiceId: string;
  tenantName: string;
  tenantSlug: string;
  period: string;
  amountMinor: number;
  currency: "IDR";
  amountLabel: string;
  status: ReconciliationStatus;
  statusLabel: string;
  providerRef: string | null;
  dueAt: string;
  note?: string;
}

export type ServiceStatus = "operational" | "degraded" | "outage";

export interface PlatformServiceVM {
  id: string;
  name: string;
  status: ServiceStatus;
  statusLabel: string;
  checkedAt: string;
  scopeNote?: string;
}

export type IncidentSeverity = "minor" | "major" | "critical";

export interface PlatformIncidentVM {
  id: string;
  service: string;
  severity: IncidentSeverity;
  severityLabel: string;
  startedAt: string;
  resolvedAt: string | null;
  scope: string;
  summary: string;
}

export interface TenantUsageVM {
  tenantId: string;
  tenantName: string;
  slug: string;
  /** Null means "not reported"; it is never rendered as zero. */
  learners: number | null;
  storageGb: number | null;
  aiMessages: number | null;
  liveMinutes: number | null;
  exportJobs: number | null;
  quota: { learners: number; storageGb: number; aiMessages: number };
  overQuota: string[];
  note?: string;
}

/**
 * Cost signals are synthetic estimates. `estimated` is always separate from a verified invoice
 * and `valueLabel: null` means the provider usage feed is not connected.
 */
export interface CostSignalVM {
  id: string;
  label: string;
  valueLabel: string | null;
  estimated: boolean;
  methodNote: string;
}

export interface UsageHealthVM {
  services: PlatformServiceVM[];
  incidents: PlatformIncidentVM[];
  costSignals: CostSignalVM[];
  costNote: string;
}

export type SupportCaseStatus = "open" | "pending" | "resolved";
export type SupportSeverity = "low" | "normal" | "high";

export interface SupportCaseVM {
  id: string;
  tenantName: string;
  tenantSlug: string;
  subject: string;
  severity: SupportSeverity;
  severityLabel: string;
  status: SupportCaseStatus;
  statusLabel: string;
  openedAt: string;
  updatedAt: string;
  assignee: string;
  summary: string;
  scopeNote: string;
}

export type SupportScope = "settings_read" | "members_read" | "billing_read";
export type SupportGrantState = "requested" | "approved" | "active" | "expired" | "denied";

export interface SupportGrantVM {
  id: string;
  caseId: string;
  tenantName: string;
  tenantSlug: string;
  scope: SupportScope;
  scopeLabel: string;
  reason: string;
  requestedAt: string;
  expiresAt: string;
  approvedBy?: string;
  requestedBy?: string;
  state: SupportGrantState;
  stateLabel: string;
  /** Recomputed from the expiry: an expired grant is never shown as active. */
  active: boolean;
  scopeNote: string;
}

export interface SupportAccessPanelVM {
  caseOptions: { id: string; label: string; tenantName: string; severity: string }[];
  scopeOptions: { value: SupportScope; label: string; detail: string }[];
  expiryOptions: { value: string; label: string }[];
  policy: string;
  grants: SupportGrantVM[];
  current?: SupportGrantVM;
  requestDisabledReason?: string;
  approvalDisabledReason?: string;
}

export type PlatformBuildStatus = "requested" | "building" | "review" | "rejected" | "released" | "blocked";

export interface WhiteLabelBuildVM {
  id: string;
  tenantName: string;
  tenantSlug: string;
  packageName: string;
  platform: "iOS" | "Android";
  status: PlatformBuildStatus;
  statusLabel: string;
  submittedAt: string;
  updatedAt: string;
  note: string;
  tone: StatusTone;
}

export type ConfigState = "configured" | "missing" | "expired" | "degraded";

export interface PlatformConfigVM {
  id: string;
  label: string;
  description: string;
  state: ConfigState;
  stateLabel: string;
  lastVerifiedAt: string | null;
  lastVerifiedLabel: string;
  owner: string;
  /** Secrets are never carried, only their configured/missing state and a masked placeholder. */
  secret: { state: "configured" | "missing"; masked: string | null } | null;
  actionLabel: string;
  actionDisabledReason: string;
  rotationDisabledReason?: string;
}

export interface PlatformOverviewPayload {
  access: PlatformAccessVM;
  asOf: string;
  metrics: MetricVM[];
  lifecycleSummary: { lifecycle: TenantLifecycle; label: string; count: number; tone: StatusTone }[];
  alerts: QueueItemVM[];
  services: PlatformServiceVM[];
  tenants: PlatformTenantVM[];
  tenantTable: TableVM;
  notes: string[];
}

export interface PlatformTenantsPayload {
  access: PlatformAccessVM;
  asOf: string;
  tenants: PlatformTenantVM[];
  table: TableVM;
  filters: { lifecycles: { value: string; label: string }[]; presets: { value: string; label: string }[] };
  detail: PlatformTenantDetailVM | null;
  lifecycle: {
    suspendRequirements: string[];
    suspendConsequences: string[];
    resumeConsequences: string[];
    reauthNote: string;
    suspendDisabledReason?: string;
    resumeDisabledReason?: string;
  };
  supportAccess: SupportAccessPanelVM;
  notes: string[];
}

export interface PlatformPlansPayload {
  access: PlatformAccessVM;
  asOf: string;
  plans: PlanVersionVM[];
  table: TableVM;
  defaultFromId: string;
  defaultToId: string;
  effectiveRule: string;
  publishRequirements: string[];
  publishDisabledReason?: string;
  notes: string[];
}

export interface PlatformModulesPayload {
  access: PlatformAccessVM;
  asOf: string;
  modules: PlatformModuleVM[];
  summary: { enabled: number; available: number; locked: number };
  tenantUsage: { tenantId: string; tenantName: string; slug: string; moduleKeys: string[] }[];
  activation: { confirmLabel: string; disabledReason: string; policy: string };
  dependencyRule: string;
  notes: string[];
}

export interface PlatformBillingPayload {
  access: PlatformAccessVM;
  asOf: string;
  metrics: MetricVM[];
  rows: ReconciliationVM[];
  table: TableVM;
  summary: { pending: number; verified: number; failed: number; refunded: number };
  currencyNote: string;
  ledger: { title: string; description: string; points: string[] };
  disputeNotes: { id: string; invoiceId: string; note: string; owner: string; at: string }[];
  cardNote: string;
  exportDisabledReason: string;
  notes: string[];
}

export interface PlatformUsagePayload {
  access: PlatformAccessVM;
  asOf: string;
  usage: TenantUsageVM[];
  usageTable: TableVM;
  chart: ChartVM;
  health: UsageHealthVM;
  nullNote: string;
  overQuotaNote: string;
  notes: string[];
}

export interface PlatformSupportPayload {
  access: PlatformAccessVM;
  asOf: string;
  cases: SupportCaseVM[];
  table: TableVM;
  detail: SupportCaseVM | null;
  filters: { statuses: { value: string; label: string }[]; severities: { value: string; label: string }[] };
  supportAccess: SupportAccessPanelVM;
  audit: TimelineEventVM[];
  boundaries: string[];
  notes: string[];
}

export interface PlatformWhiteLabelPayload {
  access: PlatformAccessVM;
  asOf: string;
  builds: WhiteLabelBuildVM[];
  table: TableVM;
  summary: { label: string; count: number; tone: StatusTone }[];
  request: {
    tenantOptions: { value: string; label: string }[];
    platformOptions: { value: string; label: string }[];
    confirmLabel: string;
    disabledReason?: string;
    requirements: string[];
  };
  disclaimer: { title: string; body: string; points: string[] };
  notes: string[];
}

export interface PlatformSettingsPayload {
  access: PlatformAccessVM;
  asOf: string;
  groups: { id: string; label: string; description: string; rows: PlatformConfigVM[] }[];
  secretNote: string;
  rotationDisabledReason: string;
  verificationDisabledReason: string;
  security: { title: string; points: string[] };
  notes: string[];
}

// ---------------------------------------------------------------------------
// FE04 — learning management & instructor tools (LR-01 … LR-14)
//
// Authoring surfaces keep draft/publish separation, published versions immutable and every
// grading change reasoned. These contracts carry no approved endpoint path: the demo adapter
// returns synthetic records only and the future Go API must map through the same ports.
// ---------------------------------------------------------------------------

/** Verified scope shown on learning screens. Presentation only; Go remains the authority. */
export interface LearningScopeVM {
  tenantName: string;
  slug: string;
  preset: PresetKey;
  lifecycle: TenantLifecycle;
  roleLabel: string;
  branchLabel: string;
  branchScope: "all" | "single";
  scopeNotice?: string;
  grants: {
    author: boolean;
    publish: boolean;
    offerings: boolean;
    enrollments: boolean;
    questionBank: boolean;
    assessments: boolean;
    assignments: boolean;
    evaluation: boolean;
    grades: boolean;
    gradesPublish: boolean;
    calendar: boolean;
    media: boolean;
    certificates: boolean;
    teach: boolean;
  };
}

export type CourseStatus = "draft" | "published" | "archived";
export type CourseVisibility = "private" | "tenant" | "public";

export interface CourseSummaryVM {
  id: string;
  title: string;
  status: CourseStatus;
  statusLabel: string;
  tone: StatusTone;
  version: number;
  versionLabel: string;
  sections: number;
  lessons: number;
  owner: string;
  branchLabel: string;
  updatedAt: string;
  visibility: CourseVisibility;
  visibilityLabel: string;
}

export interface CourseDetailVM {
  id: string;
  title: string;
  objective: string;
  locale: Locale;
  visibility: CourseVisibility;
  visibilityLabel: string;
  prerequisite: string;
  completionRule: string;
  owner: string;
  branchLabel: string;
  status: CourseStatus;
  statusLabel: string;
  tone: StatusTone;
  lastSavedAt: string;
  publishedVersion: number | null;
  draftVersion: number | null;
  validation: ChecklistItemVM[];
}

export interface CourseCatalogPayload {
  scope: LearningScopeVM;
  courses: CourseSummaryVM[];
  table: TableVM;
  filters: { statuses: { value: string; label: string }[]; branches: { value: string; label: string }[] };
  selected: CourseDetailVM | null;
  createDisabledReason?: string;
  notices: NoticeVM[];
  notes: string[];
}

export type LessonBlockKind = "heading" | "paragraph" | "image" | "video" | "pdf" | "audio" | "embed" | "quiz";
export type MediaReadiness = "ready" | "processing" | "missing" | "quarantined";

export interface LessonBlockVM {
  id: string;
  kind: LessonBlockKind;
  kindLabel: string;
  title: string;
  body?: string;
  alt?: string;
  captions?: string;
  sourceStatus?: MediaReadiness;
  sourceStatusLabel?: string;
  embedAllowlisted?: boolean;
  required: boolean;
  note: string;
}

export type LessonState = "ready" | "missing_media" | "missing_caption" | "empty";

export interface LessonOutlineVM {
  id: string;
  title: string;
  kind: "content" | "quiz" | "assignment";
  kindLabel: string;
  required: boolean;
  durationLabel: string;
  blocksCount: number;
  state: LessonState;
  stateLabel: string;
  tone: StatusTone;
}

export interface BuilderSectionVM {
  id: string;
  title: string;
  lessons: LessonOutlineVM[];
}

export interface BuilderPayload {
  scope: LearningScopeVM;
  course: {
    id: string;
    title: string;
    status: CourseStatus;
    statusLabel: string;
    versionLabel: string;
    objective: string;
    locale: Locale;
    visibility: CourseVisibility;
    lastSavedAt: string;
  };
  draft: {
    baseVersion: number | null;
    baseVersionId: string | null;
    locked: boolean;
    lockedReason?: string;
    autosaveNote: string;
    revision?: number;
  };
  sections: BuilderSectionVM[];
  lesson: { id: string; title: string; blocks: LessonBlockVM[]; note: string } | null;
  preview: { readOnly: boolean; note: string };
  validation: ChecklistItemVM[];
  blockTypes: { value: LessonBlockKind; label: string; note: string }[];
  notices: NoticeVM[];
  notes: string[];
}

export type CourseVersionStatus = "published" | "draft" | "superseded" | "archived";

export interface CourseVersionVM {
  id: string;
  courseId: string;
  version: number;
  versionLabel: string;
  status: CourseVersionStatus;
  statusLabel: string;
  tone: StatusTone;
  publishedAt: string | null;
  author: string;
  immutable: boolean;
  changeSummary: string[];
}

export interface MigrationImpactVM {
  offerings: { id: string; label: string; branchLabel: string; learners: number; note: string }[];
  inProgressLearners: number;
  notes: string[];
}

export interface CourseVersionsPayload {
  scope: LearningScopeVM;
  course: { id: string; title: string; statusLabel: string };
  versions: CourseVersionVM[];
  migration: MigrationImpactVM;
  validation: ChecklistItemVM[];
  publish: { requirements: string[]; disabledReason?: string; policy: string };
  audit: TimelineEventVM[];
  notes: string[];
}

export type OfferingMode = "instructor_led" | "self_paced" | "cohort";
export type OfferingStatus = "draft" | "scheduled" | "active" | "full" | "canceled" | "closed";

export interface OfferingVM {
  id: string;
  courseId: string;
  courseTitle: string;
  mode: OfferingMode;
  modeLabel: string;
  cohort: string | null;
  scheduleLabel: string;
  startAt: string | null;
  endAt: string | null;
  timezone: string;
  capacity: number;
  enrolled: number;
  seatsLeft: number;
  status: OfferingStatus;
  statusLabel: string;
  tone: StatusTone;
  branchLabel: string;
  enrollmentPolicy: string;
  access?: OfferingAccess;
  accessDuration: string;
  rosterHref: string;
}

export interface OfferingsPayload {
  scope: LearningScopeVM;
  offerings: OfferingVM[];
  courses: { id: string; title: string }[];
  selected: OfferingVM | null;
  defaults: { enrollmentPolicy: string; accessDuration: string; timezone: string };
  table: TableVM;
  filters: { modes: { value: string; label: string }[]; statuses: { value: string; label: string }[] };
  scheduleNote: string;
  savePolicy: string;
  createDisabledReason?: string;
  notices: NoticeVM[];
  notes: string[];
}

export type EnrollmentState = "invited" | "waitlisted" | "enrolled" | "withdrawn" | "revoked" | "expired";

export interface EnrollmentVM {
  id: string;
  learnerName: string;
  learnerEmail: string;
  state: EnrollmentState;
  stateLabel: string;
  tone: StatusTone;
  waitlistPosition: number | null;
  invitedAt: string;
  note?: string;
}

export interface EnrollmentsPayload {
  scope: LearningScopeVM;
  offering: {
    id: string;
    courseTitle: string;
    cohort: string | null;
    scheduleLabel: string;
    timezone: string;
    capacity: number;
    branchLabel: string;
    statusLabel: string;
  };
  enrollments: EnrollmentVM[];
  table: TableVM;
  counts: { enrolled: number; waitlisted: number; invited: number; revoked: number; capacity: number };
  policies: string[];
  inviteDisabledReason?: string;
  revokePolicy: string;
  notices: NoticeVM[];
  notes: string[];
}

export type QuestionType = "single_choice" | "multi_choice" | "numeric" | "short_answer";
export type QuestionDifficulty = "easy" | "medium" | "hard";

export interface QuestionVM {
  id: string;
  type: QuestionType;
  typeLabel: string;
  subject: string;
  difficulty: QuestionDifficulty;
  difficultyLabel: string;
  usageLabel: string;
  usageCount: number;
  prompt: string;
  answer: string | null;
  answerVisible: boolean;
  answerHiddenReason?: string;
  points: number;
  poolIds: string[];
  branchLabel: string;
}

export interface QuestionPoolVM {
  id: string;
  label: string;
  subject: string;
  questionCount: number;
  note: string;
}

export interface QuestionBankPayload {
  scope: LearningScopeVM;
  questions: QuestionVM[];
  table: TableVM;
  selected: QuestionVM | null;
  pools: QuestionPoolVM[];
  importPreview: CsvPreviewVM;
  importDisabledReason: string;
  answerPolicy: string;
  emptyPoolNote: string;
  notices: NoticeVM[];
  notes: string[];
}

export type ResultRelease = "immediate" | "after_close" | "manual";

export interface AssessmentSummaryVM {
  id: string;
  title: string;
  courseTitle: string;
  attempts: number;
  timeLimitMinutes: number;
  poolSize: number;
  questionCount: number;
  passScore: number;
  totalPoints: number;
  release: ResultRelease;
  releaseLabel: string;
  status: "draft" | "published";
  statusLabel: string;
  tone: StatusTone;
}

export interface AssessmentRulesVM {
  attempts: number;
  attemptsOptions: number[];
  timeLimitMinutes: number;
  poolId: string;
  poolOptions: { value: string; label: string; size: number }[];
  questionCount: number;
  randomize: boolean;
  passScore: number;
  totalPoints: number;
  release: ResultRelease;
  releaseOptions: { value: ResultRelease; label: string; note: string }[];
  allowedResources: string[];
  aiRestriction: string;
}

export interface AssessmentsPayload {
  scope: LearningScopeVM;
  assessments: AssessmentSummaryVM[];
  table: TableVM;
  selected: {
    id: string;
    title: string;
    rules: AssessmentRulesVM;
    validation: ChecklistItemVM[];
    preview: { questionCount: number; answersShown: boolean; note: string };
  } | null;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export type AssignmentStatus = "draft" | "open" | "closed";

export interface RubricRowVM {
  id: string;
  criterion: string;
  weight: number;
  levels: { label: string; descriptor: string }[];
}

export interface AssignmentSummaryVM {
  id: string;
  title: string;
  courseTitle: string;
  status: AssignmentStatus;
  statusLabel: string;
  tone: StatusTone;
  dueAt: string;
  timezone: string;
  submitted: number;
  graded: number;
}

export interface AssignmentEditorVM {
  id: string;
  title: string;
  courseId: string;
  instructions: string;
  status: AssignmentStatus;
  dueAt: string;
  timezone: string;
  latePolicy: string;
  feedbackMode: string;
  rubric: RubricRowVM[];
  weightsTotal: number;
  weightsValid: boolean;
}

export interface AssignmentsPayload {
  scope: LearningScopeVM;
  assignments: AssignmentSummaryVM[];
  table: TableVM;
  editor: AssignmentEditorVM | null;
  statuses: { value: AssignmentStatus; label: string; note: string }[];
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export type EvaluationStatus = "ungraded" | "in_review" | "graded";

export interface EvaluationItemVM {
  id: string;
  attemptId: string;
  learnerName: string;
  courseTitle: string;
  assessmentTitle: string;
  submittedAt: string;
  status: EvaluationStatus;
  statusLabel: string;
  tone: StatusTone;
  incidentFlag: boolean;
  scoreLabel: string | null;
  branchLabel: string;
}

export interface EvaluationAnswerVM {
  id: string;
  questionId: string;
  prompt: string;
  answer: string;
  correctAnswer: string;
  points: number;
  awarded: number | null;
  flag: "objective" | "manual" | "incident";
  flagLabel: string;
}

export interface EvaluationDetailVM {
  id: string;
  attemptId: string;
  learnerName: string;
  courseTitle: string;
  assessmentTitle: string;
  submittedAt: string;
  status: EvaluationStatus;
  statusLabel: string;
  incident: { label: string; detail: string; href: string; tone: StatusTone } | null;
  answers: EvaluationAnswerVM[];
  rubric: { criterion: string; max: number; awarded: number; note: string }[];
  feedbackDraft: string;
  totalPoints: number;
  gradeChangeReasonRequired: boolean;
  reviewPolicy: string;
}

export interface EvaluationPayload {
  scope: LearningScopeVM;
  queue: EvaluationItemVM[];
  table: TableVM;
  detail: EvaluationDetailVM | null;
  filters: { statuses: { value: string; label: string }[] };
  counts: { ungraded: number; inReview: number; graded: number; incidents: number };
  policies: string[];
  gradeDisabledReason?: string;
  notices: NoticeVM[];
  notes: string[];
}

export type GradeCellState = "not_submitted" | "submitted" | "graded" | "published" | "revised" | "withheld";

export interface GradeCellVM {
  state: GradeCellState;
  stateLabel: string;
  tone: StatusTone;
  scoreLabel: string | null;
  note?: string;
}

export interface GradeRowVM {
  id: string;
  learnerName: string;
  learnerEmail: string;
  branchLabel: string;
  cells: Record<string, GradeCellVM>;
}

export interface GradebookPayload {
  scope: LearningScopeVM;
  assessments: { id: string; title: string; maxPoints: number }[];
  rows: GradeRowVM[];
  table: TableVM;
  summary: { graded: number; published: number; withheld: number; unpublished: number };
  publish: { requirements: string[]; disabledReason?: string; reasonRequired: boolean; policy: string };
  history: TimelineEventVM[];
  incidents: { id: string; learnerName: string; detail: string; href: string; tone: StatusTone }[];
  statusLegend: { state: GradeCellState; label: string; meaning: string; tone: StatusTone }[];
  notes: string[];
}

export type CalendarEventType = "class" | "assessment" | "live" | "deadline";
export type CalendarEventStatus = "scheduled" | "canceled" | "completed";

export interface CalendarEventVM {
  id: string;
  title: string;
  type: CalendarEventType;
  typeLabel: string;
  startAt: string;
  endAt: string;
  dateLabel: string;
  timeLabel: string;
  timezone: string;
  status: CalendarEventStatus;
  statusLabel: string;
  tone: StatusTone;
  href?: string;
  note?: string;
}

export interface AnnouncementDraftVM {
  id?: string;
  canAuthor: boolean;
  subject: string;
  body: string;
  audience: string;
  audienceOptions: { value: string; label: string; recipientCount: number; note: string }[];
  channels: { value: string; label: string; available: boolean; note: string }[];
  scheduledAt: string;
  preview: { subject: string; body: string; audienceLabel: string; recipientCount: number; sendState: "not_sent" };
  sendDisabledReason: string;
}

export interface CalendarPayload {
  scope: LearningScopeVM;
  events: CalendarEventVM[];
  agenda: { date: string; label: string; events: CalendarEventVM[] }[];
  announcement: AnnouncementDraftVM;
  timezoneNote: string;
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export type MediaState = "uploading" | "processing" | "ready" | "failed" | "quarantined" | "archived";
export type MediaKind = "video" | "audio" | "image" | "pdf";

export interface MediaAssetVM {
  id: string;
  name: string;
  kind: MediaKind;
  kindLabel: string;
  state: MediaState;
  stateLabel: string;
  tone: StatusTone;
  sizeLabel: string;
  uploadedAt: string;
  owner: string;
  captions: "ready" | "processing" | "missing" | "n/a";
  transcript: "ready" | "processing" | "missing" | "n/a";
  usage: string;
  branchLabel: string;
  note: string;
}

export interface MediaPayload {
  scope: LearningScopeVM;
  quota: { usedGb: number; limitGb: number; usedLabel: string; limitLabel: string; percent: number; tone: StatusTone; note: string };
  assets: MediaAssetVM[];
  table: TableVM;
  selected: {
    asset: MediaAssetVM;
    steps: { label: string; state: "done" | "active" | "pending" | "blocked"; detail?: string }[];
    detailNote: string;
    retryDisabledReason: string;
  } | null;
  upload: { acceptedTypes: string; maxSizeLabel: string; disabledReason?: string; requirements: string[] };
  stateLegend: { state: MediaState; label: string; meaning: string; tone: StatusTone }[];
  notices: NoticeVM[];
  notes: string[];
}

export type CertificateState = "eligible" | "pending" | "issued" | "revoked";

export interface CertificateTemplateVM {
  id: string;
  name: string;
  issuer: string;
  criteria: string[];
  validity: string;
  state: "configured" | "missing_fields";
  stateLabel: string;
  tone: StatusTone;
  missingFields: string[];
}

export interface CertificateRowVM {
  id: string;
  templateId: string;
  learnerName: string;
  offeringTitle: string;
  completedAt: string | null;
  eligibility: CertificateState;
  eligibilityLabel: string;
  tone: StatusTone;
  certificateId: string | null;
  issuedAt: string | null;
  revokedReason?: string;
  branchLabel: string;
}

export interface CertificatesPayload {
  scope: LearningScopeVM;
  templates: CertificateTemplateVM[];
  rows: CertificateRowVM[];
  table: TableVM;
  counts: { eligible: number; pending: number; issued: number; revoked: number };
  policy: string;
  issueDisabledReason: string;
  revokeRequiresReason: string;
  pdfDisabledReason: string;
  notes: string[];
}

export interface TeachOverviewPayload {
  scope: LearningScopeVM;
  greeting: string;
  period: { label: string; from: string; to: string; timeZone: string };
  metrics: MetricVM[];
  queues: DashboardQueueVM[];
  courses: CourseSummaryVM[];
  courseTable: TableVM;
  upcoming: {
    id: string;
    title: string;
    startAt: string;
    timezone: string;
    status: "upcoming" | "live" | "canceled";
    statusLabel: string;
    tone: StatusTone;
    href: string;
  }[];
  notices: NoticeVM[];
  messagePolicy: string;
  notes: string[];
}

// ---------------------------------------------------------------------------
// Action contracts (mutations requested by the UI; authoritative result comes from the port)
// ---------------------------------------------------------------------------

export interface RegisterInput {
  email: string;
  displayName: string;
  password: string;
}

export type RegisterResult = "created" | "conflict" | "invalid";

export interface SignInInput {
  email: string;
  password: string;
  tenantSlug?: string;
}

export type SignInResult =
  | { status: "ok"; redirectTo: string }
  | { status: "mfa_required"; challengeId: string; hint: string }
  | { status: "invalid"; message: string }
  | { status: "locked"; message: string };

export type VerifyMfaResult =
  | { status: "ok"; redirectTo: string }
  | { status: "invalid"; message: string; attemptsLeft: number }
  | { status: "expired"; message: string };

export type PasswordResetResult =
  | { status: "sent"; message: string }
  | { status: "sent_generic"; message: string }
  | { status: "invalid_token"; message: string }
  | { status: "weak_password"; message: string }
  | { status: "done"; message: string };

export interface SlugCheckResult {
  status: "available" | "taken" | "reserved" | "invalid";
  slug: string;
  message: string;
  suggestions?: string[];
}

export type ProvisionResult =
  | { status: "queued"; caseId: string; message: string }
  | { status: "created"; tenantSlug: string; tenantName: string; message: string }
  | { status: "validation_error"; message: string; fields: string[] }
  | { status: "denied"; message: string };

export type InvitationResult =
  | { status: "accepted"; tenantSlug: string; message: string }
  | { status: "declined"; message: string }
  | { status: "expired"; message: string };

// ---------------------------------------------------------------------------
// FE02 tenant action contracts (synthetic results; no backend or provider is connected)
// ---------------------------------------------------------------------------

export interface BranchInput {
  /** Omit to create; present to edit an existing branch. */
  id?: string;
  name: string;
  code: string;
  capacity: number;
  status: "active" | "inactive";
  timeZone: string;
}

export interface InviteMemberInput {
  email: string;
  role: string;
  /** "all" defers to the invitation default; otherwise a permitted branch id. */
  branchId: string;
  message?: string;
}

export interface ImportMemberRowInput {
  name?: string;
  email: string;
  role: string;
  /** CSV branch value. The API rejects it: an invitation carries no branch. */
  branch?: string;
}

export interface ImportMembersInput {
  fileName: string;
  validRows: number;
  skippedRows: number;
  /**
   * Parsed CSV rows exactly as previewed. Absent when the client has no file to
   * send yet, in which case the action reports that instead of posting counts.
   */
  rows?: ImportMemberRowInput[];
}

export interface BrandingInput {
  tenantSlug: string;
  accent: string;
  demoSettings?: { terminology: Record<string, string>; locale: Locale; timeZone: string };
}

export type BrandingSaveResult =
  | { status: "saved"; message: string; accent: string; savedAt: string }
  | Extract<TenantMutationResult, { status: "validation_error" | "blocked" | "requires_reauth" }>;

export type TenantChangeInput =
  | { kind: "module_activation"; moduleId: string; reason: string }
  | { kind: "plan_change"; planId: string; reason: string }
  | { kind: "privacy_export"; scope: string; reason: string }
  | { kind: "support_access"; caseId: string; scope: string; durationHours: number; reason: string }
  | { kind: "white_label"; packageId: string; reason: string }
  | { kind: "owner_transfer"; recipientEmail: string; reason: string }
  | { kind: "member_suspend"; memberId: string; reason: string };

/** WP14-B: one step of the Go privacy verification workflow (begin|approve|reject). */
export interface PrivacyVerifyInput {
  requestId: string;
  decision: "begin" | "approve" | "reject";
  /** Required client-side for reject; recorded on the Go request event. */
  reason?: string;
}

export interface PrivacyExecuteInput {
  requestId: string;
}

/** WP14-C: place a tenant-wide or per-user legal hold (Go `LegalHoldInput`). */
export interface LegalHoldCreateInput {
  scope: "tenant" | "user";
  subjectUserId?: string;
  reason: string;
}

/** WP14-C: revoke a legal hold with a reason; the row is kept for audit. */
export interface LegalHoldRevokeInput {
  holdId: string;
  reason: string;
}

/** WP14-D: open a tenant support ticket (Go `ticketInput`). */
export interface SupportTicketCreateInput {
  subject: string;
  body: string;
}

/** WP14-D: reply or add a staff internal note (internal notes never reach the requester). */
export interface SupportTicketReplyInput {
  ticketId: string;
  body: string;
  internal?: boolean;
}

/** WP14-D: close a ticket (owner/admin only on the server). */
export interface SupportTicketCloseInput {
  ticketId: string;
}

/** WP14-D: one entry in a ticket's append-only history (Go `ticketEventDTO`). */
export interface SupportTicketEventVM {
  id: string;
  /** Raw Go kind (message|internal_note|state). */
  kind: string;
  body: string;
  fromState?: string;
  toState?: string;
  actorId?: string;
  createdAt: string;
}

/** TN-10 support-ticket row as returned by the Go privacy API. */
export interface SupportTicketVM {
  id: string;
  requesterId: string;
  subject: string;
  /** Raw Go state (open|pending|closed). */
  state: string;
  createdAt: string;
  updatedAt: string;
  closed: boolean;
  /** Staff (owner/admin) may close and write internal notes; server rechecks. */
  canCloseSupport: boolean;
  canReply: boolean;
  canInternalNote: boolean;
  closeDisabledReason?: string;
  /** Visible history as filtered by Go (internal notes staff-only); absent → not loaded. */
  events?: SupportTicketEventVM[];
}

/** TN-09 legal-hold row as returned by the Go privacy API. */
export interface LegalHoldVM {
  id: string;
  /** Raw Go scope (tenant|user). */
  scope: string;
  subjectUserId?: string;
  reason: string;
  active: boolean;
  createdAt: string;
  createdBy?: string;
  revokedBy?: string;
  revokeReason?: string;
  revokedAt?: string;
  canRevoke?: boolean;
}

export type TenantMutationResult =
  | { status: "saved" | "queued" | "recorded"; message: string; requestId?: string }
  | { status: "validation_error"; message: string; fields: string[] }
  | { status: "blocked"; message: string }
  | { status: "requires_reauth"; message: string };

// ---------------------------------------------------------------------------
// FE03 platform action contracts (synthetic results; no tenant, provider or billing change)
// ---------------------------------------------------------------------------

export type PlatformChangeInput =
  | {
      kind: "support_access";
      /** request records intent; approve activates a requested grant; exit ends an active grant. */
      intent: "request" | "approve" | "exit";
      caseId: string;
      reason: string;
      scope: string;
      expiryHours: number;
    }
  | { kind: "suspend"; tenantId: string; reason: string; confirmation: string }
  | { kind: "resume"; tenantId: string; reason: string }
  | { kind: "plan_publish"; planId: string; reason: string; effectiveAt: string }
  | { kind: "white_label_build"; tenantId: string; packageName: string; platform: "iOS" | "Android"; reason: string }
  | { kind: "provider_verify"; provider: string };

export type PlatformChangeResult =
  | { status: "recorded"; message: string; requestId?: string }
  | { status: "approved"; message: string; expiresAt: string }
  | { status: "ended"; message: string }
  | { status: "queued"; message: string }
  | { status: "validation_error"; message: string; fields: string[] }
  | { status: "blocked"; message: string }
  | { status: "requires_reauth"; message: string };

// ---------------------------------------------------------------------------
// FE04 learning action contracts (synthetic results; no course, grade, media or certificate
// is written outside the demo session, and no provider work is simulated)
// ---------------------------------------------------------------------------

export interface CourseDraftInput {
  /** Empty for a new draft request; the demo validates but does not create a course. */
  courseId: string;
  title?: string;
  objective?: string;
  /** The client's base version; a published version id is always rejected. */
  baseVersionId?: string;
  autosave: boolean;
  outlineEdit?: {
    expectedDraftRevision: number;
    visibility: CourseVisibility;
    textLesson?: { sectionId?: string; sectionTitle: string; title: string; body: string };
  };
}

export interface PublishCourseVersionInput {
  courseId: string;
  versionId: string;
  reason: string;
  confirm: boolean;
}

export type OfferingAccess = "invite" | "open" | "paid";

export interface OfferingInput {
  /** Omit to create; present to edit an existing offering. */
  id?: string;
  courseId: string;
  mode: OfferingMode;
  cohort: string;
  startAt: string;
  endAt: string;
  capacity: number;
  enrollmentPolicy: string;
  access?: OfferingAccess;
  accessDuration: string;
  timezone: string;
}

export interface EnrollmentInput {
  offeringId: string;
  learnerEmail: string;
  intent: "invite" | "waitlist" | "withdraw" | "revoke";
  reason?: string;
}

export interface AssessmentRulesInput {
  assessmentId: string;
  attempts: number;
  timeLimitMinutes: number;
  poolId: string;
  questionCount: number;
  passScore: number;
  release: ResultRelease;
  reason?: string;
}

export interface AssignmentRubricInput {
  id?: string;
  criterion: string;
  weight: number;
  levels: string[];
}

export interface AssignmentInput {
  assignmentId: string;
  title: string;
  instructions: string;
  dueAt: string;
  timezone: string;
  latePolicy: string;
  feedbackMode?: string;
  rubric: AssignmentRubricInput[];
}

export interface GradeInput {
  submissionId: string;
  score: number;
  answers?: { questionId: string; awarded: number; feedback?: string }[];
  feedback: string;
  /** Required when the submission already has a released or recorded grade. */
  reason?: string;
}

export interface PublishGradesInput {
  assessmentId: string;
  learnerIds: string[];
  reason: string;
}

export interface AnnouncementInput {
  tenantSlug?: string;
  subject: string;
  body: string;
  audience: string;
  scheduledAt?: string;
}

export type MediaUploadInput =
  | { fileName: string; sizeMb: number; kind: MediaKind }
  | { file: File; tenantSlug: string; kind: MediaKind; signal?: AbortSignal };

export interface CertificateInput {
  certificateId: string;
  tenantSlug?: string;
  intent: "issue" | "revoke";
  reason?: string;
}

/**
 * Server receipt returned by actions that create a durable record. Fields are
 * only what the API actually returned; `amount` is a server-formatted label.
 */
export interface MutationReceipt {
  id: string;
  amount: string;
  recordStatus: string;
  paymentStatus: string;
  reused: boolean;
}

export type LearningMutationResult =
  | {
      status: "saved" | "published" | "queued" | "recorded" | "issued" | "revoked";
      message: string;
      requestId?: string;
      receipt?: MutationReceipt;
    }
  | { status: "validation_error"; message: string; fields: string[] }
  | { status: "blocked"; message: string };

// ---------------------------------------------------------------------------
// FE05 learner experience (web mock contracts)
// ---------------------------------------------------------------------------

export interface LearnerScopeVM {
  tenantName: string;
  slug: string;
  preset: PresetKey;
  lifecycle: TenantLifecycle;
  roleLabel: string;
  branchLabel: string;
  locale: Locale;
  timeZone: string;
}

export interface LearnerTaskVM {
  id: string;
  title: string;
  detail: string;
  dueAt: string;
  kind: "assessment" | "assignment" | "live" | "certificate";
  kindLabel: string;
  tone: StatusTone;
  href: string;
}

export interface ContinueCourseVM {
  courseId: string;
  courseTitle: string;
  offeringTitle: string;
  lessonsDone: number;
  lessonsTotal: number;
  progressPercent: number;
  nextLessonId: string;
  nextLessonTitle: string;
  href: string;
  stateLabel: string;
  tone: StatusTone;
}

export interface LearnerCourseVM {
  id: string;
  title: string;
  offeringTitle: string;
  status: "not_started" | "in_progress" | "completed";
  statusLabel: string;
  tone: StatusTone;
  enrolledAt: string;
  progressPercent: number;
  gradeLabel: string | null;
  gradeNote: string;
  href: string;
}

export interface LearnerHomePayload {
  scope: LearnerScopeVM;
  greeting: string;
  resumes: ContinueCourseVM[];
  tasks: LearnerTaskVM[];
  activity: { labels: string[]; values: number[]; unit: string; timeZone: string; summary: string };
  courses: LearnerCourseVM[];
  empty: { noEnrollment: string; noTasks: string };
  notices: NoticeVM[];
  notes: string[];
}

export type DiscoveryState = "enrolled" | "eligible" | "invitation" | "locked" | "full";

export interface DiscoveryCourseVM {
  id: string;
  title: string;
  summary: string;
  visibilityLabel: string;
  priceLabel: string;
  state: DiscoveryState;
  stateLabel: string;
  tone: StatusTone;
  prerequisite: string | null;
  actionLabel: string;
  href: string;
  disabledReason?: string;
}

export interface MyLearningPayload {
  scope: LearnerScopeVM;
  enrolled: LearnerCourseVM[];
  discovery: DiscoveryCourseVM[];
  filters: { states: { value: string; label: string }[] };
  notices: NoticeVM[];
  notes: string[];
}

export type LearnerEnrollState = "not_enrolled" | "enrolled" | "invitation_required" | "full" | "denied";

export interface LearnerOfferingPayload {
  scope: LearnerScopeVM;
  course: {
    id: string;
    title: string;
    summary: string;
    instructor: string;
    modeLabel: string;
    scheduleLabel: string;
    durationLabel: string;
    capacity: number;
    enrolled: number;
    accessDuration: string;
    priceLabel: string;
    visibilityLabel: string;
    refundPolicy: string;
    outcomes: string[];
  };
  state: LearnerEnrollState;
  stateLabel: string;
  tone: StatusTone;
  enroll: {
    disabledReason?: string;
    requirements: string[];
    policy: string;
    waitlistPosition: number | null;
    confirmLabel: string;
  };
  notices: NoticeVM[];
  notes: string[];
}

export interface PlayerBlockVM {
  id: string;
  kind: LessonBlockKind;
  kindLabel: string;
  title: string;
  body?: string;
  captions?: string;
  transcript?: string;
  sourceStatusLabel?: string;
  required: boolean;
  note: string;
}

export interface AIShellVM {
  contextLabel: string;
  quotaLabel: string;
  sources: { id: string; label: string; kind: string }[];
  state: "available" | "restricted";
  restrictionReason?: string;
  disabledReason?: string;
  policy: string;
  feedbackEnabled: boolean;
}

export interface LessonPlayerPayload {
  scope: LearnerScopeVM;
  offering: { id: string; courseTitle: string; scheduleLabel: string; instructor: string };
  lesson: { id: string; title: string; blocks: PlayerBlockVM[]; note: string };
  outline: LessonOutlineVM[];
  progress: { completed: number; total: number; percent: number; label: string };
  offline: { lastSyncedAt: string; pendingCompletion: boolean; message: string };
  ai: AIShellVM;
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export interface LearnerSchedulePayload {
  scope: LearnerScopeVM;
  agenda: { date: string; label: string; events: CalendarEventVM[] }[];
  timezoneNote: string;
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export type AttemptState = "not_started" | "in_progress" | "reconnecting" | "expired" | "submitting" | "submitted";

export interface AttemptQuestionVM {
  id: string;
  number: number;
  prompt: string;
  typeLabel: string;
  options: { value: string; label: string }[];
  points: number;
  answered: boolean;
  flagged: boolean;
  savedValues?: string[];
  kind?: string;
}

export interface LearnerAttemptPayload {
  scope: LearnerScopeVM;
  assessment: {
    id: string;
    title: string;
    courseTitle: string;
    instructions: string;
    questionCount: number;
    timeLimitMinutes: number;
    attemptsAllowed: number;
    allowedResources: string[];
    aiRestriction: string;
    serverTimeNote: string;
  };
  attemptId?: string;
  state: AttemptState;
  stateLabel: string;
  tone: StatusTone;
  timer: { label: string; secondsRemaining: number; authoritativeNote: string };
  autosavedAt: string | null;
  questions: AttemptQuestionVM[];
  review: {
    answered: number;
    unanswered: number;
    flagged: number;
    items: { id: string; label: string; state: "answered" | "unanswered" | "flagged" }[];
  } | null;
  reconnectNote?: string;
  submitPolicy: string;
  notices: NoticeVM[];
  notes: string[];
}

export type LearnerResultState = "released" | "withheld" | "pending";

export interface LearnerResultPayload {
  scope: LearnerScopeVM;
  assessment: { id: string; title: string; courseTitle: string };
  state: LearnerResultState;
  stateLabel: string;
  tone: StatusTone;
  scoreLabel: string | null;
  scoreNote: string;
  releasePolicy: string;
  questions: {
    id: string;
    prompt: string;
    answer: string;
    correctAnswer: string | null;
    points: number;
    awarded: number | null;
    feedback: string;
  }[];
  history: { attempt: number; submittedAt: string; scoreLabel: string | null; stateLabel: string }[];
  notices: NoticeVM[];
  notes: string[];
}

export type LearnerAssignmentState = "draft" | "submitted" | "returned" | "resubmitted" | "late";

export interface LearnerAssignmentPayload {
  scope: LearnerScopeVM;
  assignment: {
    id: string;
    title: string;
    courseTitle: string;
    prompt: string;
    deadline: string;
    timezone: string;
    rubric: RubricRowVM[];
    fileRules: string[];
    feedback: string | null;
    gradeLabel: string | null;
  };
  submissionText: string;
  state: LearnerAssignmentState;
  stateLabel: string;
  tone: StatusTone;
  upload: { disabledReason: string; acceptedTypes: string; maxSizeLabel: string };
  history: { at: string; action: string; note: string }[];
  notices: NoticeVM[];
  notes: string[];
}

export interface LearnerProgressPayload {
  scope: LearnerScopeVM;
  summary: { courses: number; completed: number; inProgress: number; certificates: number };
  courses: {
    id: string;
    title: string;
    progressPercent: number;
    completedLessons: number;
    totalLessons: number;
    statusLabel: string;
    tone: StatusTone;
    gradeLabel: string | null;
    gradeNote: string;
    certificateState: "eligible" | "pending" | "issued" | "revoked";
    certificateLabel: string;
  }[];
  emptyNote: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface LearnerCertificateVM {
  id: string;
  courseTitle: string;
  state: "issued" | "pending" | "revoked";
  stateLabel: string;
  tone: StatusTone;
  issuedAt: string | null;
  verificationToken: string | null;
  revokedReason?: string;
  downloadDisabledReason: string;
}

export interface LearnerCertificatesPayload {
  scope: LearnerScopeVM;
  certificates: LearnerCertificateVM[];
  counts: { issued: number; pending: number; revoked: number };
  policy: string;
  notes: string[];
}

export interface NotificationVM {
  id: string;
  title: string;
  body: string;
  category: string;
  categoryLabel: string;
  at: string;
  read: boolean;
  href?: string;
}

export interface LearnerNotificationsPayload {
  scope: LearnerScopeVM;
  notifications: NotificationVM[];
  preferences: {
    id: string;
    label: string;
    email: boolean;
    inApp: boolean;
    locked: boolean;
    note: string;
  }[];
  quietHours: { from: string; to: string; timeZone: string; note: string };
  emptyNote: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface VerificationPayload {
  state: "valid" | "expired" | "revoked" | "not_found";
  stateLabel: string;
  tone: StatusTone;
  holderName: string | null;
  courseTitle: string | null;
  issuedAt: string | null;
  statusLabel: string | null;
  issuer: string | null;
  message: string;
  tokenLabel: string;
  privacyNote: string;
}

export interface EnrollOfferingInput {
  offeringId: string;
  intent: "enroll" | "waitlist";
}

export interface SubmitAttemptInput {
  assessmentId: string;
  attemptId?: string;
  tenantSlug?: string;
  answers: ({ questionId: string; value: string; values?: never } | { questionId: string; values: string[]; value?: never })[];
  flagged: string[];
}

export interface SaveLearnerAssignmentInput {
  assignmentId: string;
  text: string;
}

export interface NotificationPreferenceInput {
  id: string;
  email: boolean;
  inApp: boolean;
}

export interface MarkNotificationReadInput {
  id: string;
}

// ---------------------------------------------------------------------------
// FE06 advanced examination / CBT (web mock contracts)
// ---------------------------------------------------------------------------

export type ExamSessionState = "scheduled" | "live" | "closed" | "canceled";

export interface ExamSessionVM {
  id: string;
  title: string;
  courseTitle: string;
  windowStart: string;
  windowEnd: string;
  timezone: string;
  poolId: string;
  poolLabel: string;
  poolSize: number;
  questionCount: number;
  capacity: number;
  registered: number;
  state: ExamSessionState;
  stateLabel: string;
  tone: StatusTone;
  eligibilityLabel: string;
  accommodations: number;
  note: string;
}

export interface ExamEligibilityVM {
  id: string;
  label: string;
  description: string;
  state: "met" | "unmet" | "unknown";
}

export interface ExamSessionsPayload {
  scope: LearningScopeVM;
  sessions: ExamSessionVM[];
  table: TableVM;
  selected: ExamSessionVM | null;
  pools: { value: string; label: string; size: number }[];
  eligibility: ExamEligibilityVM[];
  defaults: { timezone: string; capacity: number; questionCount: number; poolId: string };
  createDisabledReason?: string;
  rules: string[];
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export type ExamSignalKind = "connection_loss" | "focus_change" | "network_flap";
export type ExamIncidentState = "open" | "reviewed" | "dismissed";

export interface ExamIncidentVM {
  id: string;
  learnerName: string;
  sessionTitle: string;
  signal: ExamSignalKind;
  signalLabel: string;
  at: string;
  durationLabel: string;
  state: ExamIncidentState;
  stateLabel: string;
  tone: StatusTone;
  accommodation: string | null;
  accommodationExpired: boolean;
}

export interface ExamIncidentDetailVM {
  id: string;
  learnerName: string;
  sessionTitle: string;
  signalLabel: string;
  nonBiometricNote: string;
  at: string;
  durationLabel: string;
  state: ExamIncidentState;
  stateLabel: string;
  accommodation: { label: string; grantedAt: string; expiresAt: string; expired: boolean } | null;
  history: TimelineEventVM[];
  decisionReason: string | null;
}

export interface ExamIncidentsPayload {
  scope: LearningScopeVM;
  incidents: ExamIncidentVM[];
  table: TableVM;
  detail: ExamIncidentDetailVM | null;
  counts: { open: number; reviewed: number; dismissed: number };
  accommodationPolicy: string;
  decisionPolicy: string;
  grantDisabledReason?: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface ScheduleExamSessionInput {
  title: string;
  courseTitle: string;
  windowStart: string;
  windowEnd: string;
  timezone: string;
  poolId: string;
  questionCount: number;
  capacity: number;
}

export interface ExamDecisionInput {
  incidentId: string;
  decision: "dismiss" | "uphold";
  reason: string;
}

export interface ExamAccommodationInput {
  incidentId: string;
  extraMinutes: number;
  expiresAt: string;
  reason: string;
}

// ---------------------------------------------------------------------------
// FE07 AI learning (web mock contracts)
// ---------------------------------------------------------------------------

export type AIJobState = "idle" | "queued" | "running" | "complete" | "failed" | "quota";
export type AIRestriction = "none" | "consent" | "exam" | "live";

export interface AISourceVM {
  id: string;
  label: string;
  kind: "lesson" | "course" | "policy";
  snippet: string;
}

export interface AIThreadMessageVM {
  id: string;
  role: "learner" | "assistant" | "system";
  content: string;
  at: string;
  state: "draft" | "streaming" | "stopped" | "failed";
}

export interface AITutorPayload {
  scope: LearningScopeVM;
  contextLabel: string;
  restriction: AIRestriction;
  restrictionReason?: string;
  quota: { used: number; limit: number; remainingLabel: string; resetsAt: string };
  sources: AISourceVM[];
  messages: AIThreadMessageVM[];
  composerDisabledReason?: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface AIAuthoringDraftVM {
  kind: "outline" | "lesson" | "question" | "rubric";
  kindLabel: string;
  title: string;
  body: string;
  inserted: boolean;
}

export interface AIAuthoringPayload {
  scope: LearningScopeVM;
  job: { id: string; state: AIJobState; stateLabel: string; tone: StatusTone; progress: number; error?: string };
  prompt: string;
  drafts: AIAuthoringDraftVM[];
  preview: { title: string; body: string } | null;
  insertDisabledReason?: string;
  quota: { used: number; limit: number; remainingLabel: string };
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface AISuggestionVM {
  id: string;
  title: string;
  rationale: string;
  proposedChange: string;
  state: "pending" | "accepted" | "rejected";
  stateLabel: string;
  tone: StatusTone;
}

export interface AIReviewPayload {
  scope: LearningScopeVM;
  suggestions: AISuggestionVM[];
  counts: { pending: number; accepted: number; rejected: number };
  policy: string;
  decisionDisabledReason?: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface AIProviderVM {
  id: string;
  name: string;
  state: "configured" | "missing" | "error";
  stateLabel: string;
  tone: StatusTone;
  maskedPlaceholder: string;
}

export interface AISettingsPayload {
  scope: LearningScopeVM;
  providers: AIProviderVM[];
  quota: { used: number; limit: number; remainingLabel: string; resetsAt: string };
  retention: { days: number; note: string };
  consent: { required: boolean; granted: boolean; note: string };
  verifyDisabledReason: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface SendTutorInput {
  message: string;
}

export interface StopTutorInput {
  messageId: string;
}

export interface RunAuthoringInput {
  prompt: string;
  kind: AIAuthoringDraftVM["kind"];
}

export interface InsertDraftInput {
  draftId: string;
}

export interface DecideSuggestionInput {
  suggestionId: string;
  decision: "accept" | "reject";
  reason: string;
}

// ---------------------------------------------------------------------------
// FE08 live learning (web mock contracts)
// ---------------------------------------------------------------------------

export type LiveSessionState = "scheduled" | "live" | "ended" | "canceled";

export interface LiveSessionVM {
  id: string;
  title: string;
  host: string;
  startAt: string;
  timezone: string;
  capacity: number;
  registered: number;
  state: LiveSessionState;
  stateLabel: string;
  tone: StatusTone;
  recordingState: "none" | "processing" | "ready" | "failed";
  recordingLabel: string;
  branchLabel: string;
  note: string;
}

export interface LiveSessionsPayload {
  scope: LearningScopeVM;
  sessions: LiveSessionVM[];
  table: TableVM;
  selected: LiveSessionVM | null;
  reviewHref?: string;
  createDisabledReason?: string;
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export type LiveDeviceState = "granted" | "denied" | "unsupported";

export interface LiveLobbyPayload {
  scope: LearningScopeVM;
  session: { id: string; title: string; host: string; scheduleLabel: string; timezone: string };
  checks: { id: string; label: string; state: LiveDeviceState; note: string }[];
  consent: { required: boolean; granted: boolean; note: string; canGrant?: boolean; canRevoke?: boolean };
  joinDisabledReason?: string;
  fallbackNote: string;
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export type LiveRoomState = "live" | "reconnecting" | "token_failed" | "ended";
export type LiveRole = "host" | "participant" | "moderator";

export interface LiveRoomPayload {
  scope: LearningScopeVM;
  session: { id: string; title: string; host: string; scheduleLabel: string };
  role: LiveRole;
  roleLabel: string;
  state: LiveRoomState;
  stateLabel: string;
  tone: StatusTone;
  tokenNote: string;
  participants: { id: string; name: string; roleLabel: string; mic: "on" | "muted" | "blocked"; handRaised: boolean }[];
  chat: { id: string; author: string; body: string; at: string; localOnly: boolean }[];
  recording: { state: "idle" | "requested" | "active" | "blocked"; label: string; note: string };
  controls: { id: string; label: string; disabledReason?: string }[];
  reconnectNote?: string;
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export interface LiveReviewAttendanceVM {
  id: string;
  name: string;
  joinedAt: string | null;
  leftAt: string | null;
  note?: string;
}

export interface LiveReviewPayload {
  scope: LearningScopeVM;
  session: { id: string; title: string; startedAt: string | null; timezone?: string; branchLabel?: string | null };
  attendance: (LiveReviewAttendanceVM & (
    | { minutes: number | null; durationLabel?: never }
    | { minutes?: never; durationLabel: string }
  ))[];
  counts: { joined: number; absent: number | null; corrected: number | null };
  correctionPolicy: string;
  correctionDisabledReason?: string;
  recording: { state: "processing" | "ready" | "failed"; label: string; tone: StatusTone; retryDisabledReason: string };
  history: TimelineEventVM[];
  notices: NoticeVM[];
  notes: string[];
}

export interface LiveReplayPayload {
  scope: LearningScopeVM;
  session: { id: string; title: string; endedAt: string };
  state: "available" | "expired" | "processing";
  stateLabel: string;
  tone: StatusTone;
  retentionNote: string;
  transcript: { id: string; at: string; speaker: string; text: string }[];
  playerDisabledReason: string;
  consentNote: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CorrectAttendanceInput {
  sessionId: string;
  attendanceId: string;
  minutes: number;
  reason: string;
}

// ---------------------------------------------------------------------------
// FE09 course commerce (web mock contracts)
// ---------------------------------------------------------------------------

export type CommerceCurrency = "IDR";

export interface MoneyVM {
  /** Integer minor units. Never a float. */
  amount: number;
  currency: CommerceCurrency;
  label: string;
}

export type StorefrontState = "public" | "restricted";

export interface StorefrontListingVM {
  id: string;
  title: string;
  summary: string;
  price: MoneyVM;
  visibility: StorefrontState;
  visibilityLabel: string;
  seller: string;
  refundPolicy: string;
  entitlementRequired: boolean;
  actionDisabledReason?: string;
  tone: StatusTone;
}

export interface StorefrontPayload {
  scope: LearningScopeVM;
  listings: StorefrontListingVM[];
  selected: StorefrontListingVM | null;
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export type QuoteState = "quote" | "reserved" | "pending" | "expired";

export interface CheckoutPayload {
  scope: LearningScopeVM;
  cart: { listingId: string; title: string; quantity: number; unitPrice: MoneyVM; lineTotal: MoneyVM }[];
  quote: {
    id: string;
    /**
     * Opaque server cart revision captured when this screen was rendered.
     * Checkout is rejected unless it still matches the locked cart.
     */
    revision: string;
    state: QuoteState;
    stateLabel: string;
    tone: StatusTone;
    expiresAt: string;
    subtotal: MoneyVM;
    tax: MoneyVM;
    total: MoneyVM;
    expired: boolean;
  };
  reservation: { id: string; expiresAt: string; note: string } | null;
  payment: {
    state: "not_started" | "pending" | "expired";
    stateLabel: string;
    note: string;
    disabledReason?: string;
  };
  requirements: string[];
  policies: string[];
  notices: NoticeVM[];
  notes: string[];
}

export type CommerceOrderState = "pending" | "paid" | "fulfilled" | "refunded" | "expired";

export interface CommerceOrderVM {
  id: string;
  listingTitle: string;
  state: CommerceOrderState;
  stateLabel: string;
  tone: StatusTone;
  total: MoneyVM;
  placedAt: string;
  receiptRef: string | null;
  refundReason?: string;
}

export interface MyOrdersPayload {
  scope: LearningScopeVM;
  orders: CommerceOrderVM[];
  table: TableVM;
  receiptNote: string;
  emptyNote: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface ListingManagerPayload {
  scope: LearningScopeVM;
  listings: {
    id: string;
    title: string;
    state: "draft" | "active" | "ended";
    stateLabel: string;
    tone: StatusTone;
    price: MoneyVM;
    channel: StorefrontState;
    channelLabel: string;
    discountNote: string | null;
  }[];
  table: TableVM;
  selected: ListingManagerPayload["listings"][number] | null;
  saveDisabledReason?: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CommerceOpsPayload {
  scope: LearningScopeVM;
  orders: CommerceOrderVM[];
  table: TableVM;
  disputes: { id: string; orderId: string; state: "open" | "under_review" | "resolved"; stateLabel: string; tone: StatusTone; note: string }[];
  reconciliation: {
    id: string;
    ledger: "commerce" | "saas";
    label: string;
    reference?: string;
    amount: MoneyVM;
    state: string;
    tone: StatusTone;
  }[];
  reconciliationStatus: "ready" | "denied" | "unavailable";
  counts: { pending: number; paid: number; partiallyRefunded?: number; refunded: number; disputed?: number };
  disputesUnavailable?: boolean;
  refundQuotes?: Record<string, { paymentId: string; amount: MoneyVM; simulated: boolean }>;
  settlementLimit?: number;
  refundDisabledReason?: string;
  refundPolicy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CommerceReportPayload {
  scope: LearningScopeVM;
  period: { label: string; from: string; to: string } | null;
  snapshotNote?: string;
  settlementLimit?: number;
  metrics: { id: string; label: string; definition: string; value: string }[];
  export: {
    state: "ready" | "empty" | "pending" | "unavailable";
    stateLabel: string;
    tone: StatusTone;
  } & ({ description: string; disabledReason?: never } | { disabledReason: string; description?: never });
  emptyNote: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CheckoutInput {
  listingId: string;
  quoteId: string;
  /**
   * Workspace shown on the checkout screen. Required by the live adapter so the
   * order is written to the workspace the buyer is looking at.
   */
  tenantSlug?: string;
  /**
   * Cart revision shown to the buyer. Required by the live adapter; the demo
   * keeps its own quote semantics.
   */
  cartRevision?: string;
}

export interface RefreshCheckoutInput {
  /** Order shown on the receipt. */
  orderId: string;
  /** Workspace whose order is being read; resolved by slug. */
  tenantSlug?: string;
}

export interface RefundInput {
  orderId: string;
  reason: string;
  tenantSlug?: string;
  /** Expected selected payment (must match the refund receipt). */
  paymentId?: string;
  /** Expected remaining refundable amount in minor units, shown before submit. */
  expectedAmountMinor?: number;
  simulated?: boolean;
}

export type RefundResult = LearningMutationResult & {
  refund?: { amount: MoneyVM; remaining: MoneyVM; orderStatus: string };
};

export interface SaveListingInput {
  listingId: string;
  priceMinor: number;
  reason?: string;
}

export interface ExportCommerceInput {
  format: "csv" | "xlsx";
}

// ---------------------------------------------------------------------------
// FE10 school & higher education (web mock contracts)
// ---------------------------------------------------------------------------

export interface SchoolTermVM {
  id: string;
  name: string;
  startsAt: string;
  endsAt: string;
  state: "planned" | "active" | "closed";
  stateLabel: string;
  tone: StatusTone;
}

export interface SchoolClassVM {
  id: string;
  name: string;
  homeroomTeacher: string;
  room: string;
  learners: number;
  capacity: number;
  subjects: string[];
  tone: StatusTone;
}

export interface SchoolAcademicPayload {
  scope: LearningScopeVM;
  yearLabel: string;
  terms: SchoolTermVM[];
  classes: SchoolClassVM[];
  table: TableVM;
  rules: string[];
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface RosterMemberVM {
  id: string;
  name: string;
  roleLabel: string;
  classLabel: string;
  state: "active" | "pending" | "transferred";
  stateLabel: string;
  tone: StatusTone;
  note?: string;
}

export interface SchoolRosterPayload {
  scope: LearningScopeVM;
  members: RosterMemberVM[];
  table: TableVM;
  counts: { learners: number; teachers: number; pending: number; transferred: number };
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface AttendanceRowVM {
  id: string;
  learnerName: string;
  state: "present" | "absent" | "late" | "excused";
  stateLabel: string;
  tone: StatusTone;
  note?: string;
}

export interface SchoolAttendancePayload {
  scope: LearningScopeVM;
  classId: string;
  classLabel: string;
  classOptions?: { id: string; label: string }[];
  date: string;
  manualEntry?: { learners: { id: string; name: string }[]; canRecord: boolean };
  rows: AttendanceRowVM[];
  table: TableVM;
  counts: { present: number; absent: number; late: number; excused: number };
  correctionPolicy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface ReportCardRowVM {
  learnerId: string;
  learnerName: string;
  subjects: { subject: string; grade: string; comment: string }[];
  missing?: boolean;
  state: "draft" | "published";
  stateLabel: string;
  tone: StatusTone;
  version: number | null;
}

export interface SchoolReportCardsPayload {
  scope: LearningScopeVM;
  termId: string;
  termLabel: string;
  termOptions?: { id: string; label: string }[];
  rows: ReportCardRowVM[];
  table: TableVM;
  publish: { requirements: string[]; disabledReason?: string; policy: string };
  notices: NoticeVM[];
  notes: string[];
}

export interface GuardianLinkVM {
  id: string;
  guardianName: string;
  learnerName: string;
  state: "verified" | "pending" | "revoked";
  stateLabel: string;
  tone: StatusTone;
  consent: boolean;
  note?: string;
}

export interface SchoolGuardiansPayload {
  scope: LearningScopeVM;
  links: GuardianLinkVM[];
  table: TableVM;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface SchoolInvoiceVM {
  id: string;
  learnerName: string;
  amount: MoneyVM;
  state: "draft" | "issued" | "paid" | "overdue" | "void";
  stateLabel: string;
  tone: StatusTone;
  dueAt: string;
  receiptRef: string | null;
}

export interface SchoolTuitionPayload {
  scope: LearningScopeVM;
  invoices: SchoolInvoiceVM[];
  table: TableVM;
  aging: { bucket: string; count: number; amount: MoneyVM }[];
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface GuardianPortalPayload {
  scope: LearningScopeVM;
  child: { name: string; classLabel: string; tone: StatusTone } | null;
  attendance: { present: number; absent: number; late: number; excused: number };
  results: { subject: string; grade: string; published: boolean }[];
  tuition: { outstanding: MoneyVM; nextDueAt: string; stateLabel: string };
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface HeProgramVM {
  id: string;
  name: string;
  semesters: number;
  credits: number;
  state: "active" | "draft";
  stateLabel: string;
  tone: StatusTone;
}

export interface HeAcademicPayload {
  scope: LearningScopeVM;
  programs: HeProgramVM[];
  semesterLabel: string;
  curriculum: { code: string; title: string; credits: number; prerequisite: string | null }[];
  table: TableVM;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export type HePeriodState = "draft" | "open" | "closed";

export interface HeOfferingVM {
  id: string;
  code: string;
  title: string;
  credits: number;
  lecturer?: string;
  enrolled?: number;
  capacity: number;
  waitlist?: number;
  state: HePeriodState | "full";
  stateLabel: string;
  tone: StatusTone;
}

export interface HeOfferingSemesterVM {
  id: string;
  name: string;
  programName: string;
  state: HePeriodState;
  stateLabel: string;
}

export interface HeOfferingsPayload {
  scope: LearningScopeVM;
  offerings: HeOfferingVM[];
  semesterOptions?: HeOfferingSemesterVM[];
  semesterId?: string;
  table: TableVM;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface HeGradeRowVM {
  learnerName: string;
  studentId: string;
  score: number | null;
  grade: string;
  state: "draft" | "locked" | "corrected";
  stateLabel: string;
  tone: StatusTone;
  note?: string;
}

export interface HeGradesPayload {
  scope: LearningScopeVM;
  offeringId: string;
  offeringLabel: string;
  offeringOptions?: { id: string; label: string }[];
  semesterOptions?: { id: string; label: string }[];
  learnerOptions?: { id: string; label: string }[];
  selectedLearnerId?: string;
  rows: HeGradeRowVM[];
  table: TableVM;
  scale: { grade: string; min: number; points: number; label: string }[];
  lockPolicy: string;
  csvPreview: { fileName: string; rows: number; issues: number };
  notices: NoticeVM[];
  notes: string[];
}

export interface SchoolAttendanceInput {
  tenantSlug?: string;
  sessionDate?: string;
  classId: string;
  learnerId: string;
  state: "present" | "absent" | "late" | "excused";
  reason: string;
}

export interface PublishReportCardInput {
  termId: string;
  learnerId: string;
  reason: string;
}

export interface RevokeGuardianLinkInput {
  linkId: string;
  reason: string;
}

export interface LockHeGradesInput {
  offeringId: string;
  reason: string;
}

// ---------------------------------------------------------------------------
// FE11 corporate & community (web mock contracts)
// ---------------------------------------------------------------------------

export interface CorporateGroupVM {
  id: string;
  name: string;
  manager: string;
  headcount: number;
  requiredCourses: number;
  completedPercent: number;
  tone: StatusTone;
}

export interface CorporatePathVM {
  id: string;
  name: string;
  programName: string;
  itemCount: number;
  requiredCount: number;
  validityDays: number;
  stateLabel: string;
  tone: StatusTone;
}

export interface CorporateGroupsPayload {
  /** `catalogue` is the live tenant-wide program list; the demo models employee groups. */
  variant?: "groups" | "catalogue";
  scope: LearningScopeVM;
  groups: CorporateGroupVM[];
  /** Live only: the real learning paths, flattened for the catalogue list. */
  paths?: CorporatePathVM[];
  table: TableVM;
  onboarding: { id: string; label: string; owner: string; state: "done" | "active" | "blocked"; note: string }[];
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface TrainingAssignmentVM {
  id: string;
  title: string;
  audience: string;
  dueAt: string;
  completed: number;
  total: number;
  state: "active" | "overdue" | "complete";
  stateLabel: string;
  tone: StatusTone;
}

export interface CorporateAssignmentsPayload {
  scope: LearningScopeVM;
  assignments: TrainingAssignmentVM[];
  table: TableVM;
  rules: string[];
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CompetencyRowVM {
  learnerName: string;
  groupLabel: string;
  required: number;
  completed: number;
  state: "compliant" | "at_risk" | "overdue";
  stateLabel: string;
  tone: StatusTone;
  evidence: string | null;
}

export interface CorporateCompetenciesPayload {
  scope: LearningScopeVM;
  rows: CompetencyRowVM[];
  table: TableVM;
  counts: { compliant: number; atRisk: number; overdue: number };
  overrideDisabledReason?: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface SupervisorTeamPayload {
  scope: LearningScopeVM;
  team: { id: string; name: string; role: string; dueCount: number; overdueCount: number; lastActive: string; tone: StatusTone }[];
  table: TableVM;
  metrics: { id: string; label: string; value: string; definition: string }[];
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CommunityPostVM {
  id: string;
  author: string;
  body: string;
  at: string;
  space: string;
  reactions: number;
  reported: boolean;
}

export interface CommunityFeedPayload {
  scope: LearningScopeVM;
  spaceLabel: string;
  visibility: "public" | "private" | "invite";
  visibilityLabel: string;
  posts: CommunityPostVM[];
  reportReasons: { value: string; label: string }[];
  postDisabledReason?: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CommunityGroupVM {
  id: string;
  name: string;
  visibility: "public" | "private" | "invite";
  visibilityLabel: string;
  members: number;
  events: { id: string; title: string; at: string }[];
  joined: boolean;
  tone: StatusTone;
}

export interface CommunityGroupsPayload {
  scope: LearningScopeVM;
  groups: CommunityGroupVM[];
  table: TableVM;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface CommunityAchievementsPayload {
  scope: LearningScopeVM;
  points: number;
  badges: { id: string; label: string; earnedAt: string | null; tone: StatusTone }[];
  leaderboard: { rank: number; name: string; points: number; isSelf: boolean }[];
  optIn: { enabled: boolean; note: string };
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface ModerationItemVM {
  id: string;
  postId: string;
  author: string;
  excerpt: string;
  reason: string;
  state: "open" | "upheld" | "dismissed";
  stateLabel: string;
  tone: StatusTone;
  appealNote: string | null;
}

export interface CommunityModerationPayload {
  scope: LearningScopeVM;
  items: ModerationItemVM[];
  table: TableVM;
  counts: { open: number; upheld: number; dismissed: number };
  decisionDisabledReason?: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface ReportPostInput {
  postId: string;
  reason: string;
}

export interface ModerationDecisionInput {
  itemId: string;
  decision: "uphold" | "dismiss";
  reason: string;
}

export interface ComplianceOverrideInput {
  learnerId: string;
  reason: string;
}

// ---------------------------------------------------------------------------
// FE12 reporting, integrations & automation (web mock contracts)
// ---------------------------------------------------------------------------

export interface ReportDefinitionVM {
  id: string;
  label: string;
  description: string;
  metric: string;
  aggregation: string;
  period: string;
  scope: string;
  exclusions: string;
  value: string | null;
  valueNote: string;
}

export interface SavedViewVM {
  id: string;
  label: string;
  scopeLabel: string;
  periodLabel: string;
  owner: string;
  tone: StatusTone;
}

export interface ReportCatalogPayload {
  scope: LearningScopeVM;
  period: { label: string; from: string; to: string };
  scopeOptions: { value: string; label: string }[];
  definitions: ReportDefinitionVM[];
  table: TableVM;
  savedViews: SavedViewVM[];
  nullNote: string;
  notices: NoticeVM[];
  notes: string[];
}

export type ExportJobState = "queued" | "running" | "ready" | "failed";

export interface ExportJobVM {
  id: string;
  label: string;
  format: "csv" | "xlsx";
  requestedBy: string;
  requestedAt: string;
  expiresAt: string | null;
  state: ExportJobState;
  stateLabel: string;
  tone: StatusTone;
  detail: string;
  downloadDisabledReason?: string;
}

export interface ExportJobsPayload {
  scope: LearningScopeVM;
  jobs: ExportJobVM[];
  table: TableVM;
  options: { value: string; label: string }[];
  formats: { value: "csv" | "xlsx"; label: string; note: string }[];
  worker: { connected: boolean; note: string };
  expiryPolicy: string;
  notices: NoticeVM[];
  notes: string[];
}

export type IntegrationState = "connected" | "available" | "error" | "missing";

export interface IntegrationVM {
  id: string;
  name: string;
  category: string;
  state: IntegrationState;
  stateLabel: string;
  tone: StatusTone;
  scopes: string[];
  credential: { state: "configured" | "missing"; masked: string | null };
  lastSync: string | null;
  actionDisabledReason?: string;
}

export interface WebhookSurfaceVM {
  endpoints: WebhookEndpointVM[];
  table: TableVM;
  deliveries: WebhookDeliveryVM[];
  deliveryTable: TableVM;
  signatureNote: string;
  retryDisabledReason: string;
}

export interface IntegrationsPayload {
  scope: LearningScopeVM;
  integrations: IntegrationVM[];
  table: TableVM;
  webhooks: WebhookSurfaceVM;
  credentialPolicy: string;
  verifyDisabledReason: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface WebhookEndpointVM {
  id: string;
  url: string;
  events: string[];
  state: "active" | "paused" | "error";
  stateLabel: string;
  tone: StatusTone;
  signing: { state: "configured" | "missing" };
  lastDeliveryAt: string | null;
}

export interface WebhookDeliveryVM {
  id: string;
  endpointId: string;
  event: string;
  at: string;
  state: "not_attempted" | "skipped";
  stateLabel: string;
  tone: StatusTone;
  detail: string;
}

export interface ImportMappingRowVM {
  column: string;
  field: string;
  required: boolean;
  note: string;
  tone: StatusTone;
}

export interface ImportValidationVM {
  id: string;
  row: number;
  column: string;
  severity: "error" | "warning";
  message: string;
  tone: StatusTone;
}

export interface ImportJobVM {
  id: string;
  fileName: string;
  rows: number;
  state: "queued" | "blocked";
  stateLabel: string;
  tone: StatusTone;
  detail: string;
}

export interface ImportMappingPayload {
  scope: LearningScopeVM;
  policy: string;
  mapping: ImportMappingRowVM[];
  table: TableVM;
  validation: ImportValidationVM[];
  validationTable: TableVM;
  jobs: ImportJobVM[];
  jobsTable: TableVM;
  worker: { connected: boolean; note: string };
  retryDisabledReason: string;
  notices: NoticeVM[];
  notes: string[];
}

export type AutomationRuleState = "draft" | "enabled" | "paused";

export interface AutomationRuleVM {
  id: string;
  name: string;
  trigger: string;
  condition: string;
  action: string;
  state: AutomationRuleState;
  stateLabel: string;
  tone: StatusTone;
  lastRunAt: string | null;
  runsToday: number;
}

export interface AutomationRulesPayload {
  scope: LearningScopeVM;
  rules: AutomationRuleVM[];
  table: TableVM;
  templates: { id: string; label: string; description: string }[];
  enableDisabledReason?: string;
  dryRunNote: string;
  policy: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface AutomationRunVM {
  id: string;
  ruleName: string;
  startedAt: string;
  state: "succeeded" | "failed" | "skipped";
  stateLabel: string;
  tone: StatusTone;
  failingStep: string | null;
  detail: string;
}

export interface AutomationRunsPayload {
  scope: LearningScopeVM;
  runs: AutomationRunVM[];
  table: TableVM;
  counts: { succeeded: number; failed: number; skipped: number };
  worker: { connected: boolean; note: string };
  retryDisabledReason: string;
  notices: NoticeVM[];
  notes: string[];
}

export interface RequestExportInput {
  definitionId: string;
  format: "csv" | "xlsx";
  tenantSlug?: string;
}

export interface ToggleAutomationInput {
  ruleId: string;
  enabled: boolean;
  reason: string;
}
