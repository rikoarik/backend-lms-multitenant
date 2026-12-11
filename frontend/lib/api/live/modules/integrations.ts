/**
 * Integration + automation live adapter (IN-01..02, AT-01..02).
 *
 * Owner: Team Integrations.
 *
 * Source of truth: `shared/contracts/openapi/v1.yaml` under
 * `/tenants/{tenantSlug}/integrations/*` and `/automations/*`, and the Go
 * handler in `internal/integration/transport/http/handler.go`.
 *
 * Fail-closed sinks (see `docs/backend/evidence/WAVE2-MERGE.md`): the CSV row
 * sink, the notification sink and the recipient resolver are not configured in
 * this build. Nothing here hides that:
 *  - `POST /integrations/csv-jobs/{id}/execute` records the job `failed` and
 *    each valid row `failed` with
 *    `unavailable: the csv import sink is not configured`; the loader renders
 *    the server's own state and error verbatim and never says "completed";
 *  - a webhook delivery row is only shown as "not sent" (state `pending`);
 *  - an automation run is shown as "Recorded", not "Delivered", because no
 *    notification is sent.
 *
 * Gap note: the reviewed view models (FE12) are narrower than the Go records.
 * Where the union cannot express a real server value, the adapter keeps the
 * visible label truthful and records the limitation in `notes`/`notices`
 * instead of inventing a value. Each case is commented at the mapping site.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { toPortError } from "../client";
import { getSession, mutationFailure, pickMembership, withSession } from "../session";
import { mapLearningScope } from "../scope";
import { dateTimeLabel, humanize, notice, notices, tableOf, toneFor } from "../shared";
import {
  integrationsApi,
  type AutomationRuleDTO,
  type AutomationRuleListDTO,
  type AutomationRunDTO,
  type IntegrationCredentialDTO,
  type IntegrationCredentialListDTO,
  type IntegrationDeliveryDTO,
  type IntegrationDeliveryListDTO,
  type IntegrationEndpointDTO,
  type IntegrationEndpointListDTO,
  type IntegrationJobDTO,
  type IntegrationJobListDTO,
  type IntegrationRowDTO,
} from "./integrations.client";
import type {
  AutomationRuleVM,
  AutomationRunVM,
  ImportJobVM,
  ImportValidationVM,
  IntegrationVM,
  MembershipVM,
  SessionVM,
  WebhookDeliveryVM,
  WebhookEndpointVM,
  WebhookSurfaceVM,
} from "../../types";

const DASH = "—";

/* ------------------------------------------------------------------ IN-01 */

/**
 * The credential DTO has no category, so the row label names the record kind
 * rather than inventing a provider taxonomy.
 */
const CREDENTIAL_CATEGORY = "Service credential";

function mapCredential(dto: IntegrationCredentialDTO): IntegrationVM {
  const revoked = dto.revoked;
  return {
    id: dto.id,
    name: dto.name,
    category: CREDENTIAL_CATEGORY,
    // No provider handshake is performed or observable, so a row never claims
    // "connected". `revoked` is the only lifecycle fact the API returns.
    state: revoked ? "missing" : "available",
    stateLabel: revoked ? "Revoked" : "Active",
    tone: revoked ? "danger" : "success",
    scopes: dto.scopes,
    // The list endpoint returns credential metadata only. The secret is shown
    // once at creation and is never returned again, so there is no fragment to
    // display and `masked` stays null.
    credential: { state: revoked ? "missing" : "configured", masked: null },
    // The API has no sync concept: leave it unknown instead of claiming a time.
    lastSync: null,
    actionDisabledReason:
      "Verifying would call the provider; no provider adapter is wired in this build.",
  };
}

function endpointState(status: string): Pick<WebhookEndpointVM, "state" | "stateLabel" | "tone"> {
  if (status === "active") return { state: "active", stateLabel: "Active", tone: "success" };
  if (status === "disabled") return { state: "paused", stateLabel: "Disabled", tone: "neutral" };
  return {
    state: "paused",
    stateLabel: status ? humanize(status) : "Unknown",
    tone: "neutral",
  };
}

function mapEndpoint(dto: IntegrationEndpointDTO, lastRecordAt: string | null): WebhookEndpointVM {
  return {
    id: dto.id,
    url: dto.url,
    events: dto.events,
    ...endpointState(dto.status),
    // The endpoint DTO never carries a signing indicator. The API rejects an
    // endpoint without a secret hash (domain invariant) and returns the secret
    // once at creation only, so signing is configured — no fragment is exposed.
    signing: { state: "configured" },
    // Most recent delivery RECORD for this endpoint, not a confirmed delivery.
    lastDeliveryAt: lastRecordAt,
  };
}

/**
 * `WebhookDeliveryVM` only allows `not_attempted | skipped`. `pending` is an
 * honest "recorded, nothing sent". Terminal records (`delivered`/`failed`)
 * cannot be expressed without mislabelling them, so the loader omits them and
 * discloses the count in a notice; nothing is ever rendered as a success.
 */
function mapDelivery(dto: IntegrationDeliveryDTO): WebhookDeliveryVM | null {
  if (dto.status !== "pending") return null;
  return {
    id: dto.id,
    endpointId: dto.endpointId,
    event: dto.eventType || dto.eventId,
    at: dto.updatedAt,
    state: "not_attempted",
    stateLabel: "Not sent",
    tone: "warning",
    detail: dto.lastError
      ? `Recorded; no delivery worker is connected. Last error: ${dto.lastError}`
      : "Recorded; no delivery worker is connected, so no request was made.",
  };
}

function mapWebhookSurface(
  endpoints: IntegrationEndpointDTO[],
  deliveries: IntegrationDeliveryDTO[],
): { surface: WebhookSurfaceVM; omittedTerminal: number } {
  const lastByEndpoint = new Map<string, string>();
  for (const delivery of deliveries) {
    const seen = lastByEndpoint.get(delivery.endpointId);
    if (!seen || delivery.updatedAt > seen) lastByEndpoint.set(delivery.endpointId, delivery.updatedAt);
  }

  const rows = endpoints.map((endpoint) => mapEndpoint(endpoint, lastByEndpoint.get(endpoint.id) ?? null));
  const mapped = deliveries.map(mapDelivery);
  const rowsShown = mapped.filter((row): row is WebhookDeliveryVM => row !== null);

  return {
    surface: {
      endpoints: rows,
      table: tableOf(
        "Webhook endpoints",
        [
          { key: "endpoint", label: "Endpoint", priority: "primary" },
          { key: "events", label: "Events" },
          { key: "state", label: "State" },
          { key: "signing", label: "Signing" },
          { key: "last", label: "Last record" },
        ],
        rows.map((endpoint) => ({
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
            last: {
              text: endpoint.lastDeliveryAt ? dateTimeLabel(endpoint.lastDeliveryAt) : "No record",
              kind: "text",
            },
          },
        })),
        "No webhook endpoints",
        "An endpoint appears once an administrator registers an https URL and its events.",
      ),
      deliveries: rowsShown,
      deliveryTable: tableOf(
        "Delivery log",
        [
          { key: "event", label: "Event", priority: "primary" },
          { key: "at", label: "Recorded" },
          { key: "state", label: "Result" },
        ],
        rowsShown.map((delivery) => ({
          id: delivery.id,
          cells: {
            event: { text: delivery.event, sub: delivery.detail, kind: "strong" },
            at: { text: dateTimeLabel(delivery.at), kind: "text" },
            state: { text: delivery.stateLabel, kind: "badge", tone: delivery.tone },
          },
        })),
        "No delivery records",
        "No event has been recorded for these endpoints yet.",
      ),
      signatureNote:
        "A webhook signing secret is returned once at creation and never again. It is never displayed, masked or compared to a fragment here.",
      retryDisabledReason:
        "Retry needs a delivery worker; none is connected, so no request is sent.",
    },
    omittedTerminal: deliveries.length - rowsShown.length,
  };
}

function mapIntegrations(
  credentials: IntegrationCredentialListDTO,
  endpoints: IntegrationEndpointListDTO,
  deliveries: IntegrationDeliveryListDTO,
  session: SessionVM,
  membership: MembershipVM,
): ScreenPayloads["IN-01"] {
  const integrations = credentials.credentials.map(mapCredential);
  const { surface, omittedTerminal } = mapWebhookSurface(endpoints.endpoints, deliveries.deliveries);

  return {
    scope: mapLearningScope(credentials.scope, session, membership),
    integrations,
    table: tableOf(
      "Service credentials",
      [
        { key: "credential", label: "Credential", priority: "primary" },
        { key: "scopes", label: "Scopes" },
        { key: "state", label: "State" },
      ],
      integrations.map((integration) => ({
        id: integration.id,
        cells: {
          credential: { text: integration.name, sub: integration.category, kind: "strong" },
          scopes: {
            text: integration.scopes.length > 0 ? integration.scopes.join(" · ") : "No scopes granted",
            kind: "text",
          },
          state: { text: integration.stateLabel, kind: "badge", tone: integration.tone },
        },
      })),
      "No service credentials",
      "A credential appears once an administrator issues one for an import, export or webhook integration.",
    ),
    webhooks: surface,
    credentialPolicy:
      "The API returns credential metadata only. A secret is returned once at creation and never again, so this screen never shows or masks a fragment.",
    verifyDisabledReason:
      "Verification would make an outbound provider call; no provider adapter is wired in this build, so the control is disabled.",
    notices: notices(
      notice(
        "integration_no_worker",
        "info",
        "Deliveries are recorded, not sent",
        "No outbound delivery worker is wired in this build: a delivery row proves an event was recorded, not that a request left the server.",
      ),
      omittedTerminal > 0
        ? notice(
            "integration_terminal_deliveries",
            "warning",
            "Some delivery records are not shown",
            `${omittedTerminal} delivery record(s) already carry a terminal status (delivered or failed). This log can only express "not attempted" and "skipped", so those rows are omitted rather than mislabelled.`,
          )
        : undefined,
    ),
    notes: [
      "A credential row reports Active or Revoked from the API's `revoked` flag; the API exposes no provider connection state, so no row claims “connected”.",
      "The credential and endpoint records carry no category or sync timestamp; the category names the record kind and the sync field is left empty.",
      "An endpoint record carries no signing indicator. Every endpoint is created with a signing secret (the API rejects one without), so the column reads Configured and never shows a fragment.",
    ],
  };
}

/* ------------------------------------------------------------------ IN-02 */

function mapJob(job: IntegrationJobDTO): ImportJobVM {
  const failed = job.state === "failed";
  return {
    id: job.id,
    // The job record stores kind and entity, not the uploaded file name.
    fileName: DASH,
    rows: job.totalRows,
    // `ImportJobVM.state` only allows queued|blocked: a failed job is blocked
    // from proceeding. `stateLabel` and `tone` always carry the server's own
    // state word, so nothing is rendered as queued when it failed.
    state: failed ? "blocked" : "queued",
    stateLabel: humanize(job.state),
    tone: toneFor(job.state),
    detail: failed
      ? job.error || "The job failed before any row was applied."
      : `${job.validRows} valid · ${job.invalidRows} invalid · ${job.appliedRows} applied.`,
  };
}

function mapValidation(jobId: string, rows: IntegrationRowDTO[]): ImportValidationVM[] {
  return rows
    .filter((row) => row.status === "invalid" || row.status === "failed")
    .map((row) => ({
      id: `${jobId}:${row.rowNo}`,
      row: row.rowNo,
      // The row DTO has no column field; the server's message names the problem.
      column: DASH,
      severity: "error" as const,
      message: row.error || `Row ${row.rowNo} was rejected.`,
      tone: "danger" as const,
    }));
}

function mapImportMapping(
  list: IntegrationJobListDTO,
  selected: IntegrationJobDTO | undefined,
  rows: IntegrationRowDTO[],
  session: SessionVM,
  membership: MembershipVM,
): ScreenPayloads["IN-02"] {
  const mappedJobs = list.jobs.map((job) => ({ raw: job, vm: mapJob(job) }));
  const jobs = mappedJobs.map((entry) => entry.vm);
  const validation = selected ? mapValidation(selected.id, rows) : [];
  const sinkRowError = rows.find(
    (row) => row.status === "failed" && /not configured/i.test(row.error ?? ""),
  )?.error;

  return {
    scope: mapLearningScope(list.scope, session, membership),
    policy:
      "A CSV job is created with an explicit column mapping, previewed row by row, then executed through the owning module's import sink. Nothing is written without that sink.",
    // The API accepts a mapping on create but does not return it on any read.
    mapping: [],
    table: tableOf(
      "Column mapping",
      [
        { key: "column", label: "CSV column", priority: "primary" },
        { key: "field", label: "Maps to" },
        { key: "required", label: "Required" },
        { key: "note", label: "Rule" },
      ],
      [],
      "No column mapping returned",
      "The job record stores the mapping but no read endpoint returns it, so the table stays empty instead of guessing columns.",
    ),
    validation,
    validationTable: tableOf(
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
          message: { text: entry.message, kind: "strong", tone: entry.tone },
        },
      })),
      "No rejected rows",
      "Rows are validated during preview; an empty list means the API reported no rejected row for the selected job.",
    ),
    jobs,
    jobsTable: tableOf(
      "Import jobs",
      [
        { key: "job", label: "Job", priority: "primary" },
        { key: "rows", label: "Rows", align: "end" },
        { key: "state", label: "State" },
      ],
      mappedJobs.map(({ raw, vm }) => ({
        id: vm.id,
        cells: {
          job: {
            text: `${humanize(raw.kind)} · ${raw.entity}`,
            sub: vm.detail,
            kind: "strong",
          },
          rows: { text: `${vm.rows}`, kind: "text", align: "end" },
          state: { text: vm.stateLabel, kind: "badge", tone: vm.tone },
        },
      })),
      "No import jobs",
      "A job appears after a mapping is submitted; nothing is imported without the import sink.",
    ),
    worker: {
      connected: false,
      note: "No CSV import sink is configured in this build: a job can be created and previewed, but execution fails closed.",
    },
    retryDisabledReason:
      "Retry needs a configured import sink. It is not configured, so a retry would fail the same way.",
    notices: notices(
      notice(
        "import_sink_unavailable",
        "info",
        "The import sink is not configured",
        "Executing a job fails closed with “the csv import sink is not configured”. No row is written, and the job is recorded as failed.",
      ),
      selected && selected.state === "failed"
        ? notice(
            "import_job_failed",
            "danger",
            "The last import job failed",
            sinkRowError || selected.error || "The API recorded a failed job.",
          )
        : undefined,
    ),
    notes: [
      "The API stores the mapping on create but no read endpoint returns it, so the mapping table is empty rather than reconstructed.",
      "The job record has no uploaded file name; the `fileName` view-model field is shown as — and the job is identified by kind and entity.",
      "`failed` is the server's honest record when the import sink refuses the write. It is never rendered as completed.",
    ],
  };
}

/* ------------------------------------------------------------------ AT-01 */

/**
 * The four template identifiers are enumerated by the contract
 * (`AutomationRuleInput.template` in `shared/contracts/openapi/v1.yaml`) and by
 * `domain.ValidTemplates`. The API publishes no template catalog, so the label
 * is the humanized identifier and the description states where it came from.
 */
const AUTOMATION_TEMPLATES = [
  "enrollment_reminder",
  "due_date_reminder",
  "completion_notice",
  "certificate_delivery",
] as const;

function filterLabel(filter: Record<string, string>): string {
  const parts = Object.entries(filter).map(([key, value]) => `${key}=${value}`);
  return parts.length > 0 ? parts.join(" · ") : "No filter";
}

function mapRule(rule: AutomationRuleDTO): AutomationRuleVM {
  return {
    id: rule.id,
    name: rule.name || humanize(rule.template),
    trigger: rule.triggerEvent,
    condition: filterLabel(rule.filter),
    action: rule.action,
    // The API exposes only `enabled`. It cannot distinguish a never-enabled
    // draft from a paused rule, so a disabled rule is shown as Disabled.
    state: rule.enabled ? "enabled" : "draft",
    stateLabel: rule.enabled ? "Enabled" : "Disabled",
    tone: rule.enabled ? "success" : "neutral",
    // Neither a last-run timestamp nor a per-day run count is part of the rule
    // record. Both are left empty; AT-02 is the run history of record.
    lastRunAt: null,
    runsToday: 0,
  };
}

function mapRules(
  list: AutomationRuleListDTO,
  session: SessionVM,
  membership: MembershipVM,
): ScreenPayloads["AT-01"] {
  const rules = list.rules.map(mapRule);
  return {
    scope: mapLearningScope(list.scope, session, membership),
    rules,
    table: tableOf(
      "Automation rules",
      [
        { key: "rule", label: "Rule", priority: "primary" },
        { key: "condition", label: "Condition" },
        { key: "state", label: "State" },
      ],
      rules.map((rule) => ({
        id: rule.id,
        cells: {
          rule: { text: rule.name, sub: `Trigger: ${rule.trigger}`, kind: "strong" },
          condition: { text: rule.condition, sub: rule.action, kind: "text" },
          state: { text: rule.stateLabel, kind: "badge", tone: rule.tone },
        },
      })),
      "No automation rules",
      "A rule stays disabled until an administrator enables it explicitly.",
    ),
    templates: AUTOMATION_TEMPLATES.map((template) => ({
      id: template,
      label: humanize(template),
      // The API publishes no template catalog; state where the id comes from.
      description: "Enumerated by the API contract (AutomationRuleInput.template).",
    })),
    enableDisabledReason:
      "Enabling records the rule flag only. The enable/disable endpoint accepts no reason body, and no notification sink is configured, so nothing is delivered.",
    dryRunNote:
      "Preview asks the recipient resolver for an estimate; it is not configured, so no count is resolved and nothing is scheduled.",
    policy:
      "A rule is created disabled. Enabling and disabling are explicit owner or administrator actions; the API stores only the enabled flag.",
    notices: notices(
      notice(
        "automation_no_sink",
        "info",
        "No notification sink is configured",
        "Rules describe intent. Enabling one stores the flag; no worker runs it and no message is sent in this build.",
      ),
    ),
    notes: [
      "The rule record carries no last-run timestamp or per-day run count, so those fields carry no measurement and are not rendered; AT-02 lists the recorded runs.",
      "Template ids come from the API contract enum; the API publishes no template labels or descriptions.",
      "The reason typed when enabling is not stored: the enable/disable endpoints accept no request body.",
    ],
  };
}

/* ------------------------------------------------------------------ AT-02 */

function runState(status: string): Pick<AutomationRunVM, "state" | "stateLabel" | "tone"> {
  // `delivered` is the server's stored status, but no notification sink exists,
  // so the badge never says "Delivered": it says Recorded with a warning tone.
  if (status === "delivered") return { state: "succeeded", stateLabel: "Recorded", tone: "warning" };
  if (status === "failed") return { state: "failed", stateLabel: "Failed", tone: "danger" };
  if (status === "skipped_opt_out")
    return { state: "skipped", stateLabel: "Skipped — opt-out", tone: "neutral" };
  if (status === "skipped_disabled")
    return { state: "skipped", stateLabel: "Skipped — rule disabled", tone: "neutral" };
  return {
    state: "skipped",
    stateLabel: status ? humanize(status) : "Unknown",
    tone: "neutral",
  };
}

function mapRun(run: AutomationRunDTO, ruleName: string): AutomationRunVM {
  const mapped = runState(run.status);
  return {
    id: run.id,
    ruleName,
    startedAt: run.createdAt,
    ...mapped,
    // The run DTO has no failing-step field; it stays null so the screen shows
    // a dash instead of an invented step name.
    failingStep: null,
    detail:
      run.status === "delivered"
        ? `Recorded as “delivered”; no notification sink is configured, so nothing was sent.${
            run.detail ? ` Rule action: ${run.detail}.` : ""
          }`
        : run.detail || `Recorded as “${run.status}”.`,
  };
}

function mapRuns(
  list: AutomationRuleListDTO,
  selected: AutomationRuleDTO | undefined,
  runs: AutomationRunDTO[],
  session: SessionVM,
  membership: MembershipVM,
): ScreenPayloads["AT-02"] {
  const ruleName = selected?.name || (selected ? humanize(selected.template) : DASH);
  const mappedRuns = runs.map((run) => ({ raw: run, vm: mapRun(run, ruleName) }));
  const mapped = mappedRuns.map((entry) => entry.vm);
  const counts = {
    succeeded: runs.filter((run) => run.status === "delivered").length,
    failed: runs.filter((run) => run.status === "failed").length,
    skipped: runs.filter((run) => run.status.startsWith("skipped")).length,
  };

  return {
    scope: mapLearningScope(list.scope, session, membership),
    runs: mapped,
    table: tableOf(
      "Automation runs",
      [
        { key: "run", label: "Rule", priority: "primary" },
        { key: "started", label: "Recorded" },
        { key: "status", label: "Server status" },
        { key: "state", label: "Result" },
      ],
      mappedRuns.map(({ raw, vm }) => ({
        id: vm.id,
        cells: {
          run: { text: vm.ruleName, sub: vm.detail, kind: "strong" },
          started: { text: dateTimeLabel(vm.startedAt), kind: "text" },
          status: { text: raw.status, kind: "mono" },
          state: { text: vm.stateLabel, kind: "badge", tone: vm.tone },
        },
      })),
      "No runs recorded",
      "A run appears when the API records an automation event for the selected rule.",
    ),
    counts,
    worker: {
      connected: false,
      note: "No automation worker or notification sink is configured. Counts are the API's stored run statuses; “succeeded” counts runs recorded as delivered, and no message was sent.",
    },
    retryDisabledReason:
      "Retry needs a delivery worker and a notification sink; neither is configured.",
    notices: notices(
      notice(
        "automation_runs_no_sink",
        "info",
        "Runs are records, not deliveries",
        "A run records what the rule evaluated. No notification is delivered in this build.",
      ),
    ),
    notes: [
      "The run record has no failing-step field; the column shows — instead of an invented step.",
      "A failed run reports the server's status only; nothing is retried automatically.",
    ],
  };
}

/* ------------------------------------------------------------------ loaders */

export const loaders: ScreenLoaderMap = {
  "IN-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the integration workspace.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [credentials, endpoints, deliveries] = await Promise.all([
        integrationsApi.credentials(membership.slug),
        integrationsApi.endpoints(membership.slug),
        integrationsApi.deliveries(membership.slug),
      ]);
      return mapIntegrations(credentials, endpoints, deliveries, session, membership);
    }, "The integration workspace could not be loaded."),

  "IN-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the import workspace.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const list = await integrationsApi.csvJobs(membership.slug);
      const selected =
        (query?.id ? list.jobs.find((job) => job.id === query.id) : undefined) ?? list.jobs[0];
      const rows = selected ? (await integrationsApi.csvRows(membership.slug, selected.id)).rows : [];
      return mapImportMapping(list, selected, rows, session, membership);
    }, "The import workspace could not be loaded."),

  "AT-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the automation rules.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const list = await integrationsApi.rules(membership.slug);
      return mapRules(list, session, membership);
    }, "The automation rules could not be loaded."),

  "AT-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load the run history.", {
          retryable: false,
        });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      // Runs are listed per rule; the rules list also supplies the rule name the
      // run DTO does not carry.
      const list = await integrationsApi.rules(membership.slug);
      const selected =
        (query?.id ? list.rules.find((rule) => rule.id === query.id) : undefined) ?? list.rules[0];
      const runs = selected ? (await integrationsApi.runs(membership.slug, selected.id)).runs : [];
      return mapRuns(list, selected, runs, session, membership);
    }, "The run history could not be loaded."),
};

/* ------------------------------------------------------------------ actions */

export const actions: Partial<ActionPort> = {
  toggleAutomationRule: async (input) => {
    try {
      if (input.reason.trim().length < 8) {
        return {
          status: "validation_error",
          message:
            "Record a reason of at least 8 characters. The API has no field to store it yet, so it is checked here only.",
          fields: ["reason"],
        };
      }
      const session = await getSession();
      if (!session) {
        return { status: "blocked", message: "Your session expired; sign in again." };
      }
      if (!input.ruleId) {
        return { status: "validation_error", message: "Select a rule to change.", fields: ["ruleId"] };
      }
      const membership = pickMembership(session);
      const result = input.enabled
        ? await integrationsApi.enableRule(membership.slug, input.ruleId)
        : await integrationsApi.disableRule(membership.slug, input.ruleId);
      return {
        status: "saved",
        // The API stores the enabled flag only; the reason is not persisted.
        message: result.rule.enabled
          ? "Rule enabled. The API stores the rule flag; the reason was not recorded because the endpoint accepts no reason."
          : "Rule paused. The API stores the rule flag; the reason was not recorded because the endpoint accepts no reason.",
      };
    } catch (error) {
      const failure = mutationFailure(error, "Your session expired; sign in again.");
      if (failure) return failure;
      throw toPortError(error, "The rule state could not be saved.");
    }
  },
};
