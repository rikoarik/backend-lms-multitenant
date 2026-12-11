import { PortError } from "@/lib/api/errors";
import type {
  AutomationRuleVM,
  AutomationRulesPayload,
  AutomationRunsPayload,
  ExportJobsPayload,
  ExportJobVM,
  IntegrationsPayload,
  IntegrationVM,
  LearningScopeVM,
  PresetKey,
  ReportCatalogPayload,
  RoleKey,
  TableVM,
  TenantLifecycle,
  ImportMappingPayload,
  ImportMappingRowVM,
  ImportValidationVM,
  ImportJobVM,
  WebhookDeliveryVM,
  WebhookEndpointVM,
  WebhookSurfaceVM,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

/**
 * SYNTHETIC_FE12_FIXTURE
 *
 * Reporting read models, integration configuration and automation rules for the authorized local
 * demo only. No outbound HTTP request, provider SDK, webhook delivery, export worker or AI summary
 * exists here; every job stays queued and every credential is masked.
 */
export const REPORTING_FIXTURE_MARKER = "SYNTHETIC_FE12_FIXTURE";

export interface ReportingContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  actor: string;
  activeBranchId: string | "all";
  lifecycle: TenantLifecycle;
  preset: PresetKey;
  branchLabel: string;
  roleLabel: string;
}

export interface ReportingState {
  /**
   * Export jobs requested in this demo session, keyed by `${definitionId}:${format}`.
   * The composite key is the idempotency key: a repeat request returns "already queued"
   * instead of overwriting the original timestamp.
   */
  exports: Record<string, { definitionId: string; format: "csv" | "xlsx"; requestedAt: string }>;
  /** Automation toggles with the reason recorded for each change. */
  automation: Record<string, { state: "enabled" | "paused"; reason: string }>;
}

/** Idempotency key derivation for export requests. Shared by the port so queued jobs cannot be silently overwritten. */
export function exportRequestKey(definitionId: string, format: "csv" | "xlsx"): string {
  return `${definitionId}:${format}`;
}

export function createReportingState(): ReportingState {
  return { exports: {}, automation: {} };
}

const REPORTING_ROLES: Record<string, RoleKey[]> = {
  "RP-01": ["owner", "admin", "branch_admin", "instructor", "finance"],
  "RP-02": ["owner", "admin"],
  "IN-01": ["owner", "admin"],
  "IN-02": ["owner", "admin"],
  "AT-01": ["owner", "admin"],
  "AT-02": ["owner", "admin"],
};

export function assertReportingAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = REPORTING_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This reporting or automation area requires an administrator grant.");
  }
}

function scopeOf(ctx: ReportingContextInput): LearningScopeVM {
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.preset,
    lifecycle: ctx.lifecycle,
    roleLabel: ctx.roleLabel,
    branchLabel: ctx.branchLabel,
    branchScope: ctx.activeBranchId === "all" ? "all" : "single",
    grants: {
      author: false,
      publish: false,
      offerings: false,
      enrollments: false,
      questionBank: false,
      assessments: false,
      assignments: false,
      evaluation: false,
      grades: false,
      gradesPublish: false,
      calendar: false,
      media: false,
      certificates: false,
      teach: false,
    },
  };
}

function table(
  caption: string,
  columns: TableVM["columns"],
  rows: TableVM["rows"],
  emptyTitle: string,
  emptyDescription: string,
): TableVM {
  return { caption, columns, rows, total: rows.length, page: 1, pageSize: 20, emptyTitle, emptyDescription };
}

export const REPORTING_NOW = "2026-12-03 09:00 (Asia/Jakarta)";

/* ------------------------------------------------------------------ RP-01 */

/** Per-branch measurements so a single-branch scope is genuinely narrower than "all". */
const BRANCH_MEASUREMENTS = [
  { completion: "61.9%", scores: "70.4", attendance: "76.5%" },
  { completion: "73.2%", scores: "78.1", attendance: "84.3%" },
];

function hasReportingFixtures(ctx: ReportingContextInput): boolean {
  return ctx.tenant.slug === "nusantara";
}

export function buildReportCatalog(ctx: ReportingContextInput, _query?: { id?: string; period?: string }): ReportCatalogPayload {
  const fixtures = hasReportingFixtures(ctx);
  const branchIndex = ctx.tenant.branches.findIndex((branch) => branch.id === ctx.activeBranchId);
  const single = ctx.activeBranchId !== "all" && branchIndex >= 0;
  const measured = single ? BRANCH_MEASUREMENTS[branchIndex % BRANCH_MEASUREMENTS.length]! : null;
  const scopeLabel = single ? ctx.branchLabel : "All permitted branches";
  const measureNote = single
    ? `Measured from ${ctx.branchLabel} records only.`
    : "Measured from every permitted branch.";

  const definitions = [
    {
      id: "rep_completion",
      label: "Course completion",
      description: "Share of enrolled learners who completed every required lesson in the period.",
      metric: "Completed enrolments ÷ active enrolments",
      aggregation: "Ratio, rounded to one decimal",
      period: "Current term",
      scope: scopeLabel,
      exclusions: "Cancelled enrolments and staff previews are excluded.",
      value: fixtures ? (measured ? measured.completion : "68.4%") : null,
      valueNote: measureNote,
    },
    {
      id: "rep_attendance",
      label: "Live attendance",
      description: "Learners who joined a scheduled live session for at least half its duration.",
      metric: "Joined ≥ 50% ÷ invited",
      aggregation: "Ratio, per session",
      period: "Current term",
      scope: scopeLabel,
      exclusions: "Read-only fallback joins are counted separately.",
      value: fixtures ? (measured ? measured.attendance : "81.2%") : null,
      valueNote: measureNote,
    },
    {
      id: "rep_scores",
      label: "Assessment scores",
      description: "Mean released score per assessment, excluding withheld and voided attempts.",
      metric: "Mean released score",
      aggregation: "Mean, one attempt per learner",
      period: "Current term",
      scope: scopeLabel,
      exclusions: "Unreleased attempts and practice modes are excluded.",
      value: fixtures ? (measured ? measured.scores : "74.0") : null,
      valueNote: fixtures ? measureNote : "Not measured for this workspace.",
    },
    {
      id: "rep_engagement",
      label: "Weekly engagement",
      description: "Learners with at least one learning action in each of the last four weeks.",
      metric: "Active learners ÷ eligible learners",
      aggregation: "Ratio, weekly buckets",
      period: "Last 4 weeks",
      scope: scopeLabel,
      exclusions: "Community-only activity is not counted as learning.",
      value: null,
      valueNote: "Not measured: weekly activity requires the learning event store.",
    },
  ];

  return {
    scope: scopeOf(ctx),
    period: { label: "Term 1 · 13 Jul – 18 Dec 2026", from: "2026-07-13", to: "2026-12-18" },
    scopeOptions: [
      { value: "all", label: "All permitted branches" },
      { value: "branch", label: ctx.branchLabel },
    ],
    definitions,
    table: table(
      "Report definitions",
      [
        { key: "report", label: "Report", priority: "primary" },
        { key: "metric", label: "Metric" },
        { key: "value", label: "Value", align: "end" },
        { key: "scope", label: "Scope" },
      ],
      definitions.map((definition) => ({
        id: definition.id,
        cells: {
          report: { text: definition.label, sub: definition.description, kind: "strong" },
          metric: { text: definition.metric, kind: "text" },
          value: { text: definition.value ?? "Not measured", kind: "text", align: "end" },
          scope: { text: definition.scope, kind: "text" },
        },
      })),
      "No reports configured",
      "A report appears once its definition and period are configured.",
    ),
    savedViews: fixtures ? [
      {
        id: "view_term",
        label: "Term overview",
        scopeLabel: scopeLabel,
        periodLabel: "Current term",
        owner: "Rani Prameswari",
        tone: "accent",
      },
      { id: "view_branch", label: "My branch", scopeLabel: ctx.branchLabel, periodLabel: "Current term", owner: "Tari Wulandari", tone: "neutral" },
    ] : [],
    nullNote: "A blank value is a missing measurement. It reads “Not measured”, never zero.",
    notices: [],
    notes: ["Reporting is a read model: it never writes grades, completion or billing state."],
  };
}

/* ------------------------------------------------------------------ RP-02 */

export function buildExportJobs(ctx: ReportingContextInput, state: ReportingState): ExportJobsPayload {
  // No worker exists, so no job ever reaches a file. Nothing seeded may imply a produced file,
  // a signed link or an expiry.
  const seeded: ExportJobVM[] = [
    {
      id: "exp_1",
      label: "Course completion · Term 1",
      format: "csv",
      requestedBy: "Rani Prameswari",
      requestedAt: "2026-12-02 14:20",
      expiresAt: null,
      state: "queued",
      stateLabel: "Queued",
      tone: "info",
      detail: "Waiting for the export worker. No file exists yet.",
      downloadDisabledReason: "No worker is connected in this demo, so no file was produced.",
    },
    {
      id: "exp_2",
      label: "Assessment scores · Term 1",
      format: "xlsx",
      requestedBy: "Bagus Hartono",
      requestedAt: "2026-11-29 10:05",
      expiresAt: null,
      state: "failed",
      stateLabel: "Failed",
      tone: "danger",
      detail: "The score export failed at the aggregation step; nothing was written.",
      downloadDisabledReason: "The job failed, so there is nothing to download.",
    },
  ];
  const requested = Object.entries(state.exports).map<ExportJobVM>(([, request], index) => ({
    id: `exp_new_${index + 1}`,
    label: `${request.definitionId.replace("rep_", "").replaceAll("_", " ")} · ${request.format.toUpperCase()}`,
    format: request.format,
    requestedBy: ctx.actor,
    requestedAt: request.requestedAt,
    expiresAt: null,
    state: "queued",
    stateLabel: "Queued",
    tone: "info",
    detail: "Queued in this demo session. No worker is connected, so no file exists.",
    downloadDisabledReason: "No worker is connected in this demo, so no file was produced.",
  }));
  const jobs = [...requested, ...seeded];
  const catalog = buildReportCatalog(ctx);
  return {
    scope: scopeOf(ctx),
    jobs,
    table: table(
      "Export jobs",
      [
        { key: "job", label: "Job", priority: "primary" },
        { key: "format", label: "Format" },
        { key: "requested", label: "Requested" },
        { key: "state", label: "State" },
        { key: "expires", label: "Expires" },
      ],
      jobs.map((job) => ({
        id: job.id,
        cells: {
          job: { text: job.label, sub: job.requestedBy, kind: "strong" },
          format: { text: job.format.toUpperCase(), kind: "text" },
          requested: { text: job.requestedAt, kind: "text" },
          state: { text: job.stateLabel, kind: "badge", tone: job.tone },
          expires: { text: job.expiresAt ?? "No file yet", kind: "text" },
        },
      })),
      "No export jobs",
      "Request an export from a report; it is queued as a job, never produced synchronously.",
    ),
    options: catalog.definitions.map((definition) => ({ value: definition.id, label: definition.label })),
    formats: [
      { value: "csv", label: "CSV", note: "Comma separated. Queued only; no file is produced." },
      { value: "xlsx", label: "XLSX", note: "Workbook. Queued only; no file is produced." },
    ],
    worker: { connected: false, note: "No export worker is connected in this demo. Jobs stay queued." },
    expiryPolicy: "An export link would expire seven days after a file is produced. No file is produced here, so no link or expiry exists.",
    notices: [
      {
        id: "notice_export_synthetic",
        tone: "info",
        title: "No file is produced",
        description: "Without a worker every job stays queued or fails with a reason; no download link exists.",
      },
    ],
    notes: [
      `Export jobs are scoped to ${ctx.tenant.name} and ${ctx.activeBranchId === "all" ? "every permitted branch" : ctx.branchLabel}. A cross-tenant aggregate is never returned.`,
    ],
  };
}

/* ------------------------------------------------------------------ IN-01 */

function webhookEndpoints(): WebhookEndpointVM[] {
  return [
    {
      id: "wh_1",
      url: "https://example.invalid/hooks/enrolments",
      events: ["enrolment.created", "enrolment.completed"],
      state: "active",
      stateLabel: "Active",
      tone: "success",
      signing: { state: "configured" },
      lastDeliveryAt: null,
    },
    {
      id: "wh_2",
      url: "https://example.invalid/hooks/billing",
      events: ["invoice.paid"],
      state: "error",
      stateLabel: "Error",
      tone: "danger",
      signing: { state: "configured" },
      lastDeliveryAt: null,
    },
    {
      id: "wh_3",
      url: "https://example.invalid/hooks/legacy",
      events: [],
      state: "paused",
      stateLabel: "Paused",
      tone: "neutral",
      signing: { state: "missing" },
      lastDeliveryAt: null,
    },
  ];
}

function webhookDeliveries(): WebhookDeliveryVM[] {
  // Every row describes an event that was never sent: no worker exists, so nothing was attempted.
  return [
    {
      id: "dlv_1",
      endpointId: "wh_1",
      event: "enrolment.created",
      at: "2026-12-02 18:11",
      state: "not_attempted",
      stateLabel: "Not sent",
      tone: "warning",
      detail: "Recorded locally; no request was made because no delivery worker is connected.",
    },
    {
      id: "dlv_2",
      endpointId: "wh_2",
      event: "invoice.paid",
      at: "2026-11-30 09:02",
      state: "not_attempted",
      stateLabel: "Not sent",
      tone: "warning",
      detail: "The endpoint is in an error state; nothing was attempted and no response was received.",
    },
    {
      id: "dlv_3",
      endpointId: "wh_1",
      event: "enrolment.completed",
      at: "2026-11-29 13:40",
      state: "skipped",
      stateLabel: "Skipped",
      tone: "neutral",
      detail: "Skipped before sending: the enrolment was voided.",
    },
  ];
}

function webhookSurface(): WebhookSurfaceVM {
  const endpoints = webhookEndpoints();
  const deliveries = webhookDeliveries();
  return {
    endpoints,
    table: table(
      "Webhook endpoints",
      [
        { key: "endpoint", label: "Endpoint", priority: "primary" },
        { key: "events", label: "Events", align: "start" },
        { key: "state", label: "State" },
        { key: "signing", label: "Signing" },
        { key: "last", label: "Last delivery" },
      ],
      endpoints.map((endpoint) => ({
        id: endpoint.id,
        cells: {
          endpoint: { text: endpoint.url, kind: "strong" },
          events: { text: `${endpoint.events.length} subscribed`, kind: "text" },
          state: { text: endpoint.stateLabel, kind: "badge", tone: endpoint.tone },
          signing: {
            text: endpoint.signing.state === "configured" ? "Configured" : "Missing",
            kind: "badge",
            tone: endpoint.signing.state === "configured" ? "success" : "warning",
          },
          last: { text: endpoint.lastDeliveryAt ?? "Never", kind: "text" },
        },
      })),
      "No webhook endpoints",
      "An endpoint appears once an administrator registers a URL and its events.",
    ),
    deliveries,
    deliveryTable: table(
      "Delivery log",
      [
        { key: "event", label: "Event", priority: "primary" },
        { key: "at", label: "Recorded" },
        { key: "state", label: "Result" },
      ],
      deliveries.map((delivery) => ({
        id: delivery.id,
        cells: {
          event: { text: delivery.event, sub: delivery.detail, kind: "strong" },
          at: { text: delivery.at, kind: "text" },
          state: { text: delivery.stateLabel, kind: "badge", tone: delivery.tone },
        },
      })),
      "No deliveries",
      "No event has been recorded for these endpoints yet.",
    ),
    signatureNote:
      "A signing secret is never displayed, masked or compared to a fragment: an endpoint reports only configured or missing. No delivery is attempted in this demo.",
    retryDisabledReason: "Retry needs a delivery worker; none is connected, so nothing has been sent.",
  };
}

export function buildIntegrations(ctx: ReportingContextInput): IntegrationsPayload {
  const integrations: IntegrationVM[] = [
    {
      id: "int_sso",
      name: "Single sign-on (OIDC)",
      category: "Identity",
      state: "connected",
      stateLabel: "Connected",
      tone: "success",
      scopes: ["openid", "profile", "email"],
      credential: { state: "configured", masked: "configured" },
      lastSync: "2026-12-03 08:41",
      actionDisabledReason: "Changing the identity provider needs a provider and a signed configuration exchange.",
    },
    {
      id: "int_payment",
      name: "Payment gateway",
      category: "Billing",
      state: "error",
      stateLabel: "Error",
      tone: "danger",
      scopes: ["charges:read", "refunds:write"],
      credential: { state: "configured", masked: "configured" },
      lastSync: "2026-11-30 17:02",
      actionDisabledReason: "Verifying the gateway needs a provider call; no outbound request exists here.",
    },
    {
      id: "int_storage",
      name: "Object storage",
      category: "Media",
      state: "available",
      stateLabel: "Available",
      tone: "neutral",
      scopes: [],
      credential: { state: "missing", masked: null },
      lastSync: null,
      actionDisabledReason: "Connecting storage needs credentials and a provider; none is bundled in this demo.",
    },
  ];
  return {
    scope: scopeOf(ctx),
    integrations,
    table: table(
      "Integrations",
      [
        { key: "name", label: "Integration", priority: "primary" },
        { key: "category", label: "Category" },
        { key: "state", label: "State" },
        { key: "credential", label: "Credential" },
        { key: "sync", label: "Last sync" },
      ],
      integrations.map((integration) => ({
        id: integration.id,
        cells: {
          name: { text: integration.name, sub: integration.scopes.join(" · ") || "No scopes granted", kind: "strong" },
          category: { text: integration.category, kind: "text" },
          state: { text: integration.stateLabel, kind: "badge", tone: integration.tone },
          credential: {
            text: integration.credential.state === "configured" ? "Configured" : "Missing",
            kind: "badge",
            tone: integration.credential.state === "configured" ? "success" : "warning",
          },
          sync: { text: integration.lastSync ?? "Never", kind: "text" },
        },
      })),
      "No integrations",
      "Available integrations appear here once the plan includes them.",
    ),
    webhooks: webhookSurface(),
    credentialPolicy: "A credential value is never returned to the browser — only configured or missing. No mask fragment is exposed.",
    verifyDisabledReason: "Verification makes an outbound call to the provider, which is disabled in this demo.",
    notices: [
      {
        id: "notice_integration_synthetic",
        tone: "info",
        title: "Nothing is connected or verified",
        description: "These rows describe a synthetic configuration; no outbound request is made and no token is stored.",
      },
    ],
    notes: ["Scopes are shown so an administrator can review least privilege before enabling."],
  };
}

/* ------------------------------------------------------------------ IN-02 */

export function buildImportMapping(ctx: ReportingContextInput): ImportMappingPayload {
  const mapping: ImportMappingRowVM[] = [
    { column: "first_name", field: "Given name", required: true, note: "Trimmed; empty values fail validation.", tone: "success" },
    { column: "last_name", field: "Family name", required: true, note: "Trimmed; empty values fail validation.", tone: "success" },
    { column: "email", field: "Sign-in email", required: true, note: "Must be unique inside the tenant.", tone: "success" },
    { column: "branch_code", field: "Branch", required: false, note: "Unknown codes fall back to the default branch with a warning.", tone: "warning" },
    { column: "role", field: "Role", required: false, note: "Unknown roles are rejected, never guessed.", tone: "warning" },
  ];
  const validation: ImportValidationVM[] = [
    { id: "val_1", row: 14, column: "email", severity: "error", message: "Not a valid address.", tone: "danger" },
    { id: "val_2", row: 22, column: "branch_code", severity: "warning", message: "Unknown branch code; the default branch will be used.", tone: "warning" },
    { id: "val_3", row: 31, column: "email", severity: "error", message: "Duplicate of row 4 inside this tenant.", tone: "danger" },
  ];
  const jobs: ImportJobVM[] = [
    {
      id: "imp_1",
      fileName: "members-2026-12.csv",
      rows: 240,
      state: "queued",
      stateLabel: "Queued",
      tone: "info",
      detail: "Mapping accepted. No import worker is connected, so no row has been written.",
    },
    {
      id: "imp_2",
      fileName: "members-bad.csv",
      rows: 38,
      state: "blocked",
      stateLabel: "Blocked",
      tone: "danger",
      detail: "Blocked: two validation errors must be fixed before this file can be queued.",
    },
  ];
  return {
    scope: scopeOf(ctx),
    policy:
      "A CSV is mapped to explicit fields, validated against this tenant, then queued. Nothing is written until an import worker runs, and no worker is connected here.",
    mapping,
    table: table(
      "Column mapping",
      [
        { key: "column", label: "CSV column", priority: "primary" },
        { key: "field", label: "Maps to" },
        { key: "required", label: "Required" },
        { key: "note", label: "Rule" },
      ],
      mapping.map((row) => ({
        id: row.column,
        cells: {
          column: { text: row.column, kind: "strong" },
          field: { text: row.field, kind: "text" },
          required: { text: row.required ? "Required" : "Optional", kind: "badge", tone: row.required ? "info" : "neutral" },
          note: { text: row.note, kind: "text" },
        },
      })),
      "No mapping configured",
      "A mapping appears once a file header has been matched to tenant fields.",
    ),
    validation,
    validationTable: table(
      "Validation results",
      [
        { key: "row", label: "Row", align: "end" },
        { key: "column", label: "Column" },
        { key: "message", label: "Result", priority: "primary" },
      ],
      validation.map((entry) => ({
        id: entry.id,
        cells: {
          row: { text: `${entry.row}`, kind: "text", align: "end" },
          column: { text: entry.column, kind: "text" },
          message: { text: entry.message, sub: entry.severity === "error" ? "Error blocks the import" : "Warning does not block", kind: "strong" },
        },
      })),
      "No validation results",
      "Validation runs on the mapped file; an empty result means no problem was found.",
    ),
    jobs,
    jobsTable: table(
      "Import jobs",
      [
        { key: "file", label: "File", priority: "primary" },
        { key: "rows", label: "Rows", align: "end" },
        { key: "state", label: "State" },
      ],
      jobs.map((job) => ({
        id: job.id,
        cells: {
          file: { text: job.fileName, sub: job.detail, kind: "strong" },
          rows: { text: `${job.rows}`, kind: "text", align: "end" },
          state: { text: job.stateLabel, kind: "badge", tone: job.tone },
        },
      })),
      "No import jobs",
      "A file appears here after its mapping is validated; nothing is imported without a worker.",
    ),
    worker: { connected: false, note: "No import worker is connected in this demo, so no row is written." },
    retryDisabledReason: "Retry needs an import worker; none is connected.",
    notices: [
      {
        id: "notice_import_synthetic",
        tone: "info",
        title: "Nothing is uploaded",
        description: "No file is transferred and no row is written. Mapping, validation and job state are synthetic.",
      },
    ],
    notes: ["A blocked file stays blocked until its validation errors are fixed; errors are never auto-corrected."],
  };
}

/* ------------------------------------------------------------------ AT-01 */

export function buildAutomationRules(ctx: ReportingContextInput, state: ReportingState): AutomationRulesPayload {
  const seeded: AutomationRuleVM[] = [
    {
      id: "rule_1",
      name: "Nudge before a deadline",
      trigger: "Assignment due in 3 days",
      condition: "Learner has not started the assignment",
      action: "Record a reminder in the notification centre",
      state: "enabled",
      stateLabel: "Enabled",
      tone: "success",
      lastRunAt: "2026-12-03 06:00",
      runsToday: 2,
    },
    {
      id: "rule_2",
      name: "Escalate overdue compliance",
      trigger: "Compliance item overdue by 7 days",
      condition: "Learner is in a compliance group",
      action: "Flag the row for the supervisor dashboard",
      state: "paused",
      stateLabel: "Paused",
      tone: "warning",
      lastRunAt: "2026-11-28 06:00",
      runsToday: 0,
    },
    {
      id: "rule_3",
      name: "Welcome a new hire",
      trigger: "Member joins a team",
      condition: "Team has an onboarding path",
      action: "Create a draft assignment",
      state: "draft",
      stateLabel: "Draft",
      tone: "neutral",
      lastRunAt: null,
      runsToday: 0,
    },
  ];
  const rules = seeded.map((rule) => {
    const override = state.automation[rule.id];
    if (!override) return rule;
    return {
      ...rule,
      state: override.state,
      stateLabel: override.state === "enabled" ? "Enabled" : "Paused",
      tone: override.state === "enabled" ? ("success" as const) : ("warning" as const),
    };
  });
  return {
    scope: scopeOf(ctx),
    rules,
    table: table(
      "Automation rules",
      [
        { key: "rule", label: "Rule", priority: "primary" },
        { key: "trigger", label: "Trigger" },
        { key: "state", label: "State" },
        { key: "runs", label: "Runs today", align: "end" },
      ],
      rules.map((rule) => ({
        id: rule.id,
        cells: {
          rule: { text: rule.name, sub: `When: ${rule.condition}`, kind: "strong" },
          trigger: { text: rule.trigger, kind: "text" },
          state: { text: rule.stateLabel, kind: "badge", tone: rule.tone },
          runs: { text: `${rule.runsToday}`, kind: "text", align: "end" },
        },
      })),
      "No automation rules",
      "Rules stay drafts until an administrator enables one with a reason.",
    ),
    templates: [
      { id: "tpl_deadline", label: "Deadline reminder", description: "Notify before an assignment or compliance item is due." },
      { id: "tpl_escalate", label: "Overdue escalation", description: "Flag an overdue row for the assigned supervisor." },
      { id: "tpl_welcome", label: "Onboarding starter", description: "Create a draft onboarding assignment for a new member." },
    ],
    enableDisabledReason:
      "Enabling a rule records the intent and needs a reason. No delivery worker is connected, so nothing is sent.",
    dryRunNote: "Preview shows the matched rows only; it never sends or writes anything.",
    policy: "A rule is a draft until enabled. Enabling and pausing both require a reason of at least 8 characters.",
    notices: [
      {
        id: "notice_automation_synthetic",
        tone: "info",
        title: "No worker runs these rules",
        description: "Rules describe intended behaviour; nothing is scheduled and no notification is delivered.",
      },
    ],
    notes: ["Templates are configuration, never business data."],
  };
}

/* ------------------------------------------------------------------ AT-02 */

export function buildAutomationRuns(ctx: ReportingContextInput): AutomationRunsPayload {
  const runs = [
    {
      id: "run_1",
      ruleName: "Nudge before a deadline",
      startedAt: "2026-12-03 06:00",
      state: "succeeded" as const,
      stateLabel: "Succeeded",
      tone: "success" as const,
      failingStep: null,
      detail: "17 learners matched; no reminder was delivered because no worker is connected.",
    },
    {
      id: "run_2",
      ruleName: "Escalate overdue compliance",
      startedAt: "2026-12-02 06:00",
      state: "failed" as const,
      stateLabel: "Failed",
      tone: "danger" as const,
      failingStep: "Resolve supervisor",
      detail: "Two learners have no supervisor, so the escalation stopped before any notification.",
    },
    {
      id: "run_3",
      ruleName: "Welcome a new hire",
      startedAt: "2026-12-01 06:00",
      state: "skipped" as const,
      stateLabel: "Skipped",
      tone: "warning" as const,
      failingStep: null,
      detail: "Skipped: the rule is a draft and never enabled.",
    },
  ];
  return {
    scope: scopeOf(ctx),
    runs,
    table: table(
      "Automation runs",
      [
        { key: "run", label: "Rule", priority: "primary" },
        { key: "started", label: "Started" },
        { key: "state", label: "Result" },
        { key: "step", label: "Failing step" },
      ],
      runs.map((run) => ({
        id: run.id,
        cells: {
          run: { text: run.ruleName, sub: run.detail, kind: "strong" },
          started: { text: run.startedAt, kind: "text" },
          state: { text: run.stateLabel, kind: "badge", tone: run.tone },
          step: { text: run.failingStep ?? "—", kind: "text" },
        },
      })),
      "No automation runs",
      "Runs appear once a rule is enabled and a worker evaluates it.",
    ),
    counts: {
      succeeded: runs.filter((run) => run.state === "succeeded").length,
      failed: runs.filter((run) => run.state === "failed").length,
      skipped: runs.filter((run) => run.state === "skipped").length,
    },
    worker: { connected: false, note: "No automation worker is connected. Runs listed here are synthetic history." },
    retryDisabledReason: "Retry needs a worker; none is connected in this demo.",
    notices: [],
    notes: ["A failed run names the failing step; nothing is retried automatically."],
  };
}
