/**
 * Typed calls for the platform console surfaces this team owns (PL-07…PL-09).
 *
 * Source of truth: `contracts/openapi/v1.yaml` under `/platform/support/*`,
 * `/platform/white-label/*`, `/platform/settings` and the Go handlers in
 * `internal/privacy/transport/http` and `internal/platformconsole/transport/http`.
 *
 * Every route here is mounted behind httpauth.PlatformPolicy: a non-operator
 * session receives 403 and the adapter reports `denied` instead of a payload.
 * No DTO carries a secret value.
 */
import { api } from "../client";

export interface PlatformGrantsDTO {
  tenantLifecycle: boolean;
  planPublish: boolean;
  whiteLabelBuild: boolean;
  providerVerify: boolean;
  supportCaseWrite: boolean;
  supportApproval: boolean;
}

export interface PlatformAccessDTO {
  role: "platform_admin" | "support";
  grants: PlatformGrantsDTO;
}

// ---------------------------------------------------------------------------
// PL-07 support case queue
// ---------------------------------------------------------------------------

export type PlatformCaseStatusDTO = "open" | "pending" | "resolved";
export type PlatformCaseSeverityDTO = "low" | "normal" | "high";

/** Case metadata only; `summary` is present on the single-case read. */
export interface PlatformSupportCaseDTO {
  id: string;
  tenantId: string;
  tenantName: string;
  tenantSlug: string;
  subject: string;
  severity: PlatformCaseSeverityDTO;
  status: PlatformCaseStatusDTO;
  assignee: string;
  openedAt: string;
  updatedAt: string;
  summary?: string;
}

export interface PlatformSupportAuditDTO {
  id: string;
  actor: string;
  action: string;
  target: string;
  reason: string;
  at: string;
}

export interface PlatformSupportCasesDTO {
  asOf: string;
  access: PlatformAccessDTO;
  cases: PlatformSupportCaseDTO[];
  audit: PlatformSupportAuditDTO[];
}

export interface PlatformSupportCaseDetailDTO {
  asOf: string;
  access: PlatformAccessDTO;
  case: PlatformSupportCaseDTO;
}

// ---------------------------------------------------------------------------
// PL-08 white-label build queue
// ---------------------------------------------------------------------------

export type PlatformBuildStatusDTO =
  | "requested"
  | "building"
  | "review"
  | "rejected"
  | "released"
  | "blocked";

export interface PlatformWhiteLabelBuildDTO {
  id: string;
  tenantId: string;
  tenantName: string;
  tenantSlug: string;
  packageName: string;
  platform: "iOS" | "Android";
  status: PlatformBuildStatusDTO;
  note: string;
  submittedAt: string;
  updatedAt: string;
}

export interface PlatformWhiteLabelBuildsDTO {
  asOf: string;
  access: PlatformAccessDTO;
  builds: PlatformWhiteLabelBuildDTO[];
}

export interface PlatformBuildRequestDTO {
  tenantId: string;
  packageName: string;
  platform: "ios" | "android";
  reason: string;
}

/** `GET /platform/tenants` returns the Go `TenantRef` projection as-is. */
export interface PlatformTenantRefDTO {
  ID: string;
  Name: string;
  Slug: string;
}

export interface PlatformTenantOptionsDTO {
  tenants: PlatformTenantRefDTO[];
}

// ---------------------------------------------------------------------------
// PL-09 platform settings
// ---------------------------------------------------------------------------

export type PlatformConfigStateDTO = "configured" | "missing" | "degraded" | "expired";

export interface PlatformSettingsRowDTO {
  id: string;
  owner: string;
  state: PlatformConfigStateDTO;
  lastVerifiedAt: string | null;
  /** Presence only. The API never sends a value, prefix or hash. */
  secret: { configured: boolean } | null;
}

export interface PlatformSettingsGroupDTO {
  id: string;
  rows: PlatformSettingsRowDTO[];
}

export interface PlatformSettingsDTO {
  asOf: string;
  access: PlatformAccessDTO;
  groups: PlatformSettingsGroupDTO[];
}

export const platformApi = {
  /** GET /platform/support/cases — cross-tenant queue, metadata only. */
  supportCases: () => api.get<PlatformSupportCasesDTO>("/platform/support/cases"),
  /** GET /platform/support/cases/{caseId} — adds the support-authored summary. */
  supportCase: (caseId: string) =>
    api.get<PlatformSupportCaseDetailDTO>(`/platform/support/cases/${encodeURIComponent(caseId)}`),
  /** GET /platform/white-label/builds */
  builds: () => api.get<PlatformWhiteLabelBuildsDTO>("/platform/white-label/builds"),
  /** POST /platform/white-label/builds — queues a request and audits the reason. */
  requestBuild: (input: PlatformBuildRequestDTO) =>
    api.post<{ build: PlatformWhiteLabelBuildDTO }>("/platform/white-label/builds", input),
  /** GET /platform/settings — state only, never a credential value. */
  settings: () => api.get<PlatformSettingsDTO>("/platform/settings"),
  /** GET /platform/tenants — safe id/name/slug projection for the build form. */
  tenantOptions: () => api.get<PlatformTenantOptionsDTO>("/platform/tenants"),
};
