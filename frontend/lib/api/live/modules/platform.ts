/**
 * Platform console live adapter for PL-07 (support cases), PL-08 (white-label
 * provisioning) and PL-09 (platform settings). Owner: Team B.
 *
 * Source of truth: `shared/contracts/openapi/v1.yaml` and the Go handlers in
 * `internal/privacy/transport/http` and `internal/platformconsole/transport/http`.
 *
 * Rules applied here:
 * - every request needs a verified operator session; a 403 maps to `denied`,
 *   never to an empty but plausible payload;
 * - only fields the handler sends are rendered. Severity, assignee and the
 *   case summary are platform triage metadata; where the API has no value the
 *   adapter states that instead of inventing one;
 * - no secret value is ever displayed. PL-09 renders a literal mask next to the
 *   configured/missing state the API sent.
 */
import { ApiError, liveApi, readToken, toPortError } from "../client";
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { withSession } from "../session";
import { dateOnly, dateTimeLabel, humanize, tableOf, toneFor } from "../shared";
import { platformAccess } from "../../../platform";
import type {
  ConfigState,
  PlatformAccessVM,
  PlatformBuildStatus,
  PlatformConfigVM,
  SupportCaseStatus,
  PlatformSupportPayload,
  SupportSeverity,
  StatusTone,
  SupportAccessPanelVM,
  SupportCaseVM,
  TimelineEventVM,
  WhiteLabelBuildVM,
} from "../../types";
import {
  platformApi,
  type PlatformAccessDTO,
  type PlatformConfigStateDTO,
  type PlatformSupportCaseDTO,
  type PlatformWhiteLabelBuildDTO,
} from "./platform.client";

function requireToken(): void {
  if (!readToken()) {
    throw new PortError(
      "unavailable",
      "Sign in with a platform operator account to load this console.",
      { retryable: false },
    );
  }
}

/** Server grants are authoritative; the role only supplies its display label. */
function accessOf(dto: PlatformAccessDTO, readOnlyReason?: string): PlatformAccessVM {
  const base = platformAccess(dto.role);
  return {
    role: dto.role,
    roleLabel: base.roleLabel,
    grants: { ...base.grants, ...dto.grants },
    readOnlyReason,
  };
}

/** `white_label.build.requested` → `White label build requested`. */
function actionLabel(action: string): string {
  return humanize(action.replaceAll(".", " "));
}

// ---------------------------------------------------------------------------
// PL-07 — support & restricted access
// ---------------------------------------------------------------------------

const CASE_SEVERITY_TONE: Record<SupportSeverity, StatusTone> = {
  high: "danger",
  normal: "warning",
  low: "neutral",
};

const CASE_STATUS_TONE: Record<SupportCaseStatus, StatusTone> = {
  open: "accent",
  pending: "info",
  resolved: "success",
};

const CASE_SCOPE_NOTE =
  "Case metadata only. Learner rows, messages, media and AI content are never copied into the platform console.";

function mapCase(dto: PlatformSupportCaseDTO, summary: string): SupportCaseVM {
  return {
    id: dto.id,
    tenantName: dto.tenantName,
    tenantSlug: dto.tenantSlug,
    subject: dto.subject,
    severity: dto.severity,
    severityLabel: humanize(dto.severity),
    status: dto.status,
    statusLabel: dto.status === "resolved" ? "Resolved" : humanize(dto.status),
    openedAt: dto.openedAt,
    updatedAt: dto.updatedAt,
    assignee: dto.assignee || "Unassigned",
    summary,
    scopeNote: CASE_SCOPE_NOTE,
  };
}

function mapAudit(
  rows: { id: string; actor: string; action: string; target: string; reason: string; at: string }[],
): TimelineEventVM[] {
  return rows.map((row) => ({
    id: row.id,
    actor: row.actor,
    action: actionLabel(row.action),
    target: row.target,
    at: row.at,
    reason: row.reason,
    scope: "platform",
  }));
}

/**
 * The support-grant workflow has no endpoint in this build. The panel is shown
 * read-only with a stated reason; no scope or expiry option is fabricated for
 * an action the server cannot honour.
 */
function supportAccessPanel(cases: SupportCaseVM[]): SupportAccessPanelVM {
  return {
    caseOptions: cases
      .filter((item) => item.status !== "resolved")
      .map((item) => ({
        id: item.id,
        label: `${item.id} · ${item.tenantName}`,
        tenantName: item.tenantName,
        severity: item.severityLabel,
      })),
    scopeOptions: [],
    expiryOptions: [],
    policy:
      "Support access needs an open case, a recorded reason, one bounded scope and a short expiry, approved by a second administrator. This build has no grant endpoint, so none can be requested or approved.",
    grants: [],
    requestDisabledReason:
      "Support-grant requests are not enabled in this build (G1 platform role model, ADR-004).",
    approvalDisabledReason:
      "Support-grant approval needs a second platform administrator and is not enabled in this build.",
  };
}

// ---------------------------------------------------------------------------
// PL-08 — white-label provisioning
// ---------------------------------------------------------------------------

const BUILD_TONE: Record<PlatformBuildStatus, StatusTone> = {
  requested: "neutral",
  building: "info",
  review: "info",
  rejected: "danger",
  released: "success",
  blocked: "warning",
};

const BUILD_SUMMARY: { label: string; tone: StatusTone; status: PlatformBuildStatus }[] = [
  { label: "Requested", tone: "neutral", status: "requested" },
  { label: "Building", tone: "info", status: "building" },
  { label: "Store review", tone: "info", status: "review" },
  { label: "Released", tone: "success", status: "released" },
  { label: "Blocked", tone: "warning", status: "blocked" },
  { label: "Store rejected", tone: "danger", status: "rejected" },
];

function mapBuild(dto: PlatformWhiteLabelBuildDTO): WhiteLabelBuildVM {
  return {
    id: dto.id,
    tenantName: dto.tenantName,
    tenantSlug: dto.tenantSlug,
    packageName: dto.packageName,
    platform: dto.platform,
    status: dto.status,
    statusLabel: dto.status === "review" ? "Store review" : humanize(dto.status),
    submittedAt: dto.submittedAt,
    updatedAt: dto.updatedAt,
    note: dto.note,
    tone: BUILD_TONE[dto.status] ?? toneFor(dto.status),
  };
}

// ---------------------------------------------------------------------------
// PL-09 — platform settings (state only, never a value)
// ---------------------------------------------------------------------------

const STATE_LABEL: Record<ConfigState, string> = {
  configured: "Configured",
  missing: "Not configured",
  degraded: "Degraded",
  expired: "Expired",
};

const GROUP_COPY: Record<string, { label: string; description: string }> = {
  platform: {
    label: "Platform services",
    description: "Database, operator access and browser origin policy.",
  },
  media: {
    label: "Media",
    description: "Object storage used for uploads and derived media.",
  },
  identity: {
    label: "Identity",
    description: "SSO metadata and directory sync for platform staff.",
  },
  email: {
    label: "Email",
    description: "Transactional email delivery for invitations, resets and receipts.",
  },
  payments: {
    label: "Payments",
    description: "Subscription billing provider. Tenant course commerce is a separate ledger.",
  },
  ai: {
    label: "AI",
    description: "Model provider used under tenant AI policy.",
  },
  live: {
    label: "Live",
    description: "Real-time audio/video provider for live sessions.",
  },
  privacy: {
    label: "Privacy & exports",
    description: "Export job pipeline and delete anonymization adapter.",
  },
};

interface RowCopy {
  label: string;
  description: string;
  action: string;
  actionReason: string;
}

const ROW_COPY: Record<string, RowCopy> = {
  database: {
    label: "Primary database",
    description: "PostgreSQL used by the API and workers. The credential is deployment configuration.",
    action: "No console action",
    actionReason: "A connection change is a deployment change, not a console action.",
  },
  operator_allowlist: {
    label: "Platform operator allowlist",
    description: "Explicit email allowlist for platform routes. Only the configured state and count are reported.",
    action: "No console action",
    actionReason: "Changing the operator allowlist requires a reviewed deployment change (ADR-004).",
  },
  cors_origins: {
    label: "Browser origin policy",
    description: "Comma-separated origin allowlist for local development. Empty means same-origin only.",
    action: "No console action",
    actionReason: "Origin changes are deployment configuration.",
  },
  media_storage: {
    label: "Media storage root",
    description: "Local storage root used until an object-store adapter is approved (ADR-005).",
    action: "No console action",
    actionReason: "The storage adapter is selected at deployment time.",
  },
  identity_sso: {
    label: "SSO provider",
    description: "SAML/OIDC connection for staff sign-in.",
    action: "Configure SSO",
    actionReason: "No identity provider is selected (G1), so nothing can be configured from here.",
  },
  transactional_email: {
    label: "Transactional email",
    description: "Delivery provider for invitations, password resets and receipts.",
    action: "Configure email",
    actionReason: "No email provider is wired in this build; dependent actions stay disabled.",
  },
  payment_provider: {
    label: "Subscription payment provider",
    description: "Verifies invoice and refund events before they touch entitlements.",
    action: "Verify provider",
    actionReason: "Verification needs a live provider connection; this build has none.",
  },
  ai_provider: {
    label: "AI model provider",
    description: "Used for grounded authoring and learner assistance under tenant policy.",
    action: "Verify provider",
    actionReason: "Verification needs a live provider connection and a credential.",
  },
  live_rtc: {
    label: "Live real-time provider",
    description: "Issues scoped room tokens for live sessions.",
    action: "Verify provider",
    actionReason: "No live provider contract is selected (G1); the room adapter fails closed.",
  },
  export_pipeline: {
    label: "Privacy export pipeline",
    description: "Enqueues verified data-subject exports.",
    action: "Verify pipeline",
    actionReason: "The export sink is not connected in this build.",
  },
  anonymizer: {
    label: "Delete anonymizer",
    description: "Masks personal data when a verified delete request executes.",
    action: "Verify pipeline",
    actionReason: "The anonymizer adapter is not connected in this build.",
  },
};

function asConfigState(value: PlatformConfigStateDTO): ConfigState {
  switch (value) {
    case "configured":
    case "missing":
    case "degraded":
    case "expired":
      return value;
    default:
      return "missing";
  }
}

function mapConfigRow(
  row: {
    id: string;
    owner: string;
    state: PlatformConfigStateDTO;
    lastVerifiedAt: string | null;
    secret: { configured: boolean } | null;
  },
): PlatformConfigVM {
  const copy = ROW_COPY[row.id];
  const state = asConfigState(row.state);
  return {
    id: row.id,
    label: copy?.label ?? humanize(row.id),
    description: copy?.description ?? "",
    state,
    stateLabel: STATE_LABEL[state],
    lastVerifiedAt: row.lastVerifiedAt,
    lastVerifiedLabel: row.lastVerifiedAt ? dateTimeLabel(row.lastVerifiedAt) : "Never verified",
    owner: row.owner,
    // The API sends presence only. The mask is a literal, not a server value.
    secret: row.secret
      ? {
          state: row.secret.configured ? "configured" : "missing",
          masked: row.secret.configured ? "••••" : null,
        }
      : null,
    actionLabel: copy?.action ?? "No console action",
    actionDisabledReason:
      copy?.actionReason ?? "This row has no console action in this build.",
  };
}

// ---------------------------------------------------------------------------
// Loaders
// ---------------------------------------------------------------------------

export const loaders: ScreenLoaderMap = {
  "PL-07": (query) =>
    withSession(async () => {
      requireToken();
      const list = await platformApi.supportCases();
      const cases = list.cases.map((dto) => mapCase(dto, ""));

      let detail: SupportCaseVM | null = null;
      // The queue's open-case selector defaults to the first row, so the panel
      // shows that case instead of an empty detail beside a filled select.
      const detailId = query?.id ?? cases[0]?.id;
      if (detailId) {
        try {
          const extra = await platformApi.supportCase(detailId);
          const summary =
            extra.case.summary?.trim() || "No support summary has been recorded for this case.";
          detail = mapCase(extra.case, summary);
        } catch (error) {
          // A stale ?case= link must not break the queue; the API decides
          // whether the case exists and a 404 means it does not.
          if (!(error instanceof ApiError && error.status === 404)) throw error;
        }
      }

      const payload: PlatformSupportPayload = {
        access: accessOf(
          list.access,
          "The support surface is read-only in this build: case metadata is shown, but support-grant request and approval have no endpoint yet (G1 platform role model, ADR-004).",
        ),
        asOf: dateTimeLabel(list.asOf),
        cases,
        table: tableOf(
          "Support case queue with severity, status and assignee.",
          [
            { key: "case", label: "Case", priority: "primary" },
            { key: "tenant", label: "Tenant" },
            { key: "severity", label: "Severity" },
            { key: "status", label: "Status" },
            { key: "assignee", label: "Assignee", priority: "meta" },
            { key: "opened", label: "Opened", priority: "meta" },
          ],
          cases.map((item) => ({
            id: item.id,
            href: `/platform/support?case=${item.id}`,
            cells: {
              case: { text: item.id, sub: item.subject, href: `/platform/support?case=${item.id}` },
              tenant: { text: item.tenantName, sub: `/t/${item.tenantSlug}` },
              severity: {
                text: item.severityLabel,
                kind: "badge",
                tone: CASE_SEVERITY_TONE[item.severity] ?? "neutral",
              },
              status: {
                text: item.statusLabel,
                kind: "badge",
                tone: CASE_STATUS_TONE[item.status] ?? "neutral",
              },
              assignee: { text: item.assignee },
              opened: { text: dateOnly(item.openedAt) },
            },
          })),
          "No support cases",
          "No tenant has opened a support case yet. The console does not open one silently.",
        ),
        detail,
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
        supportAccess: supportAccessPanel(cases),
        audit: mapAudit(list.audit),
        boundaries: [
          "A case shows metadata and a support-authored summary; it never copies learner rows, messages, media or AI content.",
          "Restricted access needs a case, a reason, one scope and a bounded expiry, approved by a second administrator.",
          "Every platform action writes an audit event with actor, target, time and reason.",
          "Support access cannot be requested or approved in this build; the console shows the panel as unavailable instead of simulating a grant.",
        ],
        notes: [
          "Cases are read from the tenant support tickets in this database; the queue is not seeded with demo data.",
          "Severity defaults to normal and the assignee is unassigned until a platform triage endpoint exists.",
          "Only support-authored internal notes can become the case summary; tenant message bodies are excluded by a database policy.",
        ],
      };
      return payload satisfies ScreenPayloads["PL-07"];
    }, "The support case queue could not be loaded."),

  "PL-08": () =>
    withSession(async () => {
      requireToken();
      const [queue, directory] = await Promise.all([
        platformApi.builds(),
        platformApi.tenantOptions(),
      ]);
      const builds = queue.builds.map(mapBuild);
      const access = accessOf(queue.access);

      const payload: ScreenPayloads["PL-08"] = {
        access,
        asOf: dateTimeLabel(queue.asOf),
        builds,
        table: tableOf(
          "White-label build queue with tenant, platform and pipeline state.",
          [
            { key: "package", label: "Package", priority: "primary" },
            { key: "tenant", label: "Tenant" },
            { key: "platform", label: "Platform" },
            { key: "status", label: "Status" },
            { key: "updated", label: "Updated", priority: "meta" },
          ],
          builds.map((row) => ({
            id: row.id,
            cells: {
              package: { text: row.packageName, sub: row.id },
              tenant: { text: row.tenantName, sub: `/t/${row.tenantSlug}` },
              platform: { text: row.platform },
              status: { text: row.statusLabel, kind: "badge", tone: row.tone },
              updated: { text: dateOnly(row.updatedAt) },
            },
          })),
          "No white-label requests",
          "No request is queued. A request needs a signed contract before any build starts.",
        ),
        summary: BUILD_SUMMARY.map((entry) => ({
          label: entry.label,
          tone: entry.tone,
          count: builds.filter((row) => row.status === entry.status).length,
        })),
        request: {
          tenantOptions: directory.tenants.map((tenant) => ({
            value: tenant.ID,
            label: tenant.Name,
          })),
          platformOptions: [
            { value: "iOS", label: "iOS" },
            { value: "Android", label: "Android" },
          ],
          confirmLabel: "Queue build request",
          disabledReason: access.grants.whiteLabelBuild
            ? undefined
            : "Support scope is read-only; a build request requires a platform administrator.",
          requirements: [
            "Signed white-label contract and the entitlement on the plan version.",
            "Validated tenant branding: accessible accent, icon and app name.",
            "Complete store metadata owned by the tenant.",
            "A connected platform build pipeline; not available in this build.",
          ],
        },
        disclaimer: {
          title: "Store approval is not promised",
          body: "A queued request is not store approval. Apple and Google review the listing independently and can reject it for reasons outside our control.",
          points: [
            "A build can be queued while store review is still pending.",
            "A rejected listing needs a corrected request; it is never retried silently.",
            "No release date is invented: dates shown are the last recorded update.",
          ],
        },
        notes: [
          "Queue rows are platform pipeline metadata; no binary or signing key is stored or shown.",
          "A queued request does not start a build in this build: the pipeline is not connected.",
          "Tenant options come from GET /platform/tenants; the request is refused if the tenant does not exist.",
        ],
      };
      return payload;
    }, "The white-label queue could not be loaded."),

  "PL-09": () =>
    withSession(async () => {
      requireToken();
      const dto = await platformApi.settings();
      const groups = dto.groups.map((group) => {
        const copy = GROUP_COPY[group.id];
        return {
          id: group.id,
          label: copy?.label ?? humanize(group.id),
          description: copy?.description ?? "",
          rows: group.rows.map(mapConfigRow),
        };
      });
      const payload: ScreenPayloads["PL-09"] = {
        access: accessOf(
          dto.access,
          "Provider configuration is read-only: no verified rotation or verification endpoint exists in this build.",
        ),
        asOf: dateTimeLabel(dto.asOf),
        groups,
        secretNote:
          "Secrets are never returned. Each row reports only a configured/missing state; the mask beside it is a literal placeholder, not a value from the server.",
        rotationDisabledReason:
          "Rotation is disabled for every row: this build has no secret store and no maintenance window.",
        verificationDisabledReason:
          "Verification is disabled for every row: no live provider connection is configured.",
        security: {
          title: "Security boundaries for this console",
          points: [
            "No credential value is ever returned, logged or copied to the clipboard.",
            "A row reports presence only; the mask is a literal, never a fragment of the secret.",
            "Tenant course commerce and tenant learning content are out of scope for this settings area.",
            "There is no write endpoint: settings change through reviewed deployment configuration.",
          ],
        },
        notes: [
          "Readiness is derived from the process configuration when the API started, not from a live provider probe.",
          "A deterministic simulator is reported as degraded; an absent provider is reported as missing.",
          "A missing provider keeps dependent actions disabled instead of simulating success.",
        ],
      };
      return payload;
    }, "Platform settings could not be loaded."),
};

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

/**
 * `requestPlatformChange` is one action port shared by the platform screens.
 * Only the white-label queue and plan publishing have an endpoint behind them;
 * support access, suspend/resume and provider verification stay blocked with a
 * stated reason instead of a fake success.
 */
async function requestPlatformChange(
  input: Parameters<ActionPort["requestPlatformChange"]>[0],
): ReturnType<ActionPort["requestPlatformChange"]> {
  switch (input.kind) {
    case "white_label_build":
      try {
        const { build } = await platformApi.requestBuild({
          tenantId: input.tenantId,
          packageName: input.packageName,
          platform: input.platform === "Android" ? "android" : "ios",
          reason: input.reason,
        });
        return {
          status: "queued",
          message: `Build request ${build.id} queued for ${build.tenantName}. No build starts until the pipeline is connected.`,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400) {
            return { status: "validation_error", message: error.message, fields: [] };
          }
          if (error.status === 403 || error.status === 404 || error.status === 409) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "requires_reauth", message: error.message };
          }
        }
        throw toPortError(error, "The build request could not be queued.");
      }
    case "support_access":
      return {
        status: "blocked",
        message:
          "Support access has no grant endpoint in this build. Nothing was requested or approved (G1 platform role model, ADR-004).",
      };
    case "suspend":
    case "resume":
      return {
        status: "blocked",
        message: "Tenant lifecycle changes have no platform endpoint in this build.",
      };
    case "provider_verify":
      return {
        status: "blocked",
        message: "Provider verification needs a live provider connection; this build has none.",
      };
    case "plan_publish":
      try {
        const { plan } = await liveApi.publishPlan(input.planId);
        return {
          status: "recorded",
          message: `${plan.planName} v${plan.version} is now ${plan.status}.`,
          requestId: plan.id,
        };
      } catch (error) {
        if (error instanceof ApiError) {
          if (error.status === 400 || error.status === 409) {
            return { status: "validation_error", message: error.message, fields: [] };
          }
          if (error.status === 403) {
            return { status: "blocked", message: error.message };
          }
          if (error.status === 401) {
            return { status: "requires_reauth", message: error.message };
          }
        }
        throw toPortError(error, "The publish request could not be completed.");
      }
  }
}

export const actions: Partial<ActionPort> = {
  requestPlatformChange,
};
