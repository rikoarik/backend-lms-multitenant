/**
 * Typed calls for the integration + automation module (IN-01..02, AT-01..02).
 *
 * Each team owns its own call file so nobody contends on `live/client.ts`.
 * `api` is the shared transport (base URL, bearer token, error mapping); these
 * wrappers only bind a path + DTO. Keep the DTOs byte-faithful to the Go
 * handler — `internal/integration/transport/http/handler.go` — and the schemas
 * in `shared/contracts/openapi/v1.yaml` under `/tenants/{tenantSlug}/integrations/*`
 * and `/automations/*`.
 *
 * Two response shapes are deliberately narrower than the Go records:
 *  - a credential list never carries the secret (only the one-time create
 *    response does), and
 *  - a webhook endpoint list never carries its signing secret.
 * Do not add a field the handler does not send. `secret` exists only on the
 * create envelopes and is intentionally not modelled here.
 */
import { api } from "../client";

export interface IntegrationScopeDTO {
  tenantName: string;
  slug: string;
  preset: string;
  lifecycle: string;
  role: string;
}

/** `IntegrationCredential` — secret material is never part of the list DTO. */
export interface IntegrationCredentialDTO {
  id: string;
  name: string;
  scopes: string[];
  revoked: boolean;
  idempotencyKey: string;
  createdAt: string;
}

export interface IntegrationCredentialListDTO {
  scope: IntegrationScopeDTO;
  credentials: IntegrationCredentialDTO[];
}

/** `IntegrationEndpoint` — the signing secret is never returned after create. */
export interface IntegrationEndpointDTO {
  id: string;
  name: string;
  url: string;
  events: string[];
  status: string;
  idempotencyKey: string;
  updatedAt: string;
}

export interface IntegrationEndpointListDTO {
  scope: IntegrationScopeDTO;
  endpoints: IntegrationEndpointDTO[];
}

/** `IntegrationDelivery` — status is pending | delivered | failed. */
export interface IntegrationDeliveryDTO {
  id: string;
  endpointId: string;
  eventId: string;
  eventType: string;
  status: string;
  attempt: number;
  nextRetryAt: string | null;
  lastError?: string;
  idempotencyKey: string;
  updatedAt: string;
}

export interface IntegrationDeliveryListDTO {
  scope: IntegrationScopeDTO;
  deliveries: IntegrationDeliveryDTO[];
}

/** `IntegrationJob` — state is draft | previewed | executing | completed | failed. */
export interface IntegrationJobDTO {
  id: string;
  kind: string;
  entity: string;
  state: string;
  totalRows: number;
  validRows: number;
  invalidRows: number;
  appliedRows: number;
  error?: string;
  idempotencyKey: string;
  updatedAt: string;
}

export interface IntegrationJobListDTO {
  scope: IntegrationScopeDTO;
  jobs: IntegrationJobDTO[];
}

export interface IntegrationJobEnvelopeDTO {
  scope: IntegrationScopeDTO;
  job: IntegrationJobDTO;
}

/** `IntegrationRow` — per-row preview/apply result. */
export interface IntegrationRowDTO {
  rowNo: number;
  status: string;
  error?: string;
  data: Record<string, string>;
}

export interface IntegrationRowListDTO {
  scope: IntegrationScopeDTO;
  rows: IntegrationRowDTO[];
}

/** `AutomationRule` — only `enabled` distinguishes a rule's lifecycle. */
export interface AutomationRuleDTO {
  id: string;
  template: string;
  name: string;
  triggerEvent: string;
  filter: Record<string, string>;
  action: string;
  enabled: boolean;
  respectOptOut: boolean;
  updatedAt: string;
}

export interface AutomationRuleListDTO {
  scope: IntegrationScopeDTO;
  rules: AutomationRuleDTO[];
}

export interface AutomationRuleEnvelopeDTO {
  scope: IntegrationScopeDTO;
  rule: AutomationRuleDTO;
}

/** `AutomationRun` — status is delivered | skipped_opt_out | skipped_disabled | failed. */
export interface AutomationRunDTO {
  id: string;
  ruleId: string;
  eventId: string;
  status: string;
  detail?: string;
  createdAt: string;
}

export interface AutomationRunListDTO {
  scope: IntegrationScopeDTO;
  runs: AutomationRunDTO[];
}

const base = (slug: string) => `/tenants/${encodeURIComponent(slug)}/integrations`;
const rulesBase = (slug: string) => `/tenants/${encodeURIComponent(slug)}/automations/rules`;

export const integrationsApi = {
  credentials: (slug: string) => api.get<IntegrationCredentialListDTO>(`${base(slug)}/credentials`),
  endpoints: (slug: string) => api.get<IntegrationEndpointListDTO>(`${base(slug)}/webhooks`),
  deliveries: (slug: string, endpointId?: string) =>
    api.get<IntegrationDeliveryListDTO>(
      `${base(slug)}/webhooks/deliveries${endpointId ? `?endpointId=${encodeURIComponent(endpointId)}` : ""}`,
    ),

  // There is no single-job GET in the contract: the loader selects a job from
  // the list and reads its rows. `kind`/`entity`/counts come from the list DTO.
  csvJobs: (slug: string) => api.get<IntegrationJobListDTO>(`${base(slug)}/csv-jobs`),
  csvRows: (slug: string, jobId: string) =>
    api.get<IntegrationRowListDTO>(`${base(slug)}/csv-jobs/${encodeURIComponent(jobId)}/rows`),
  createCsvJob: (
    slug: string,
    input: { kind: string; entity: string; mapping: Record<string, string>; idempotencyKey: string },
  ) => api.post<IntegrationJobEnvelopeDTO>(`${base(slug)}/csv-jobs`, input),
  previewCsvJob: (slug: string, jobId: string, rows: Record<string, string>[]) =>
    api.post<IntegrationJobEnvelopeDTO>(`${base(slug)}/csv-jobs/${encodeURIComponent(jobId)}/preview`, { rows }),
  /**
   * Applies the previewed rows through the owning module's import sink. The sink
   * is NOT configured in this build, so the server records the job `failed` and
   * every valid row `failed` with `unavailable: the csv import sink is not
   * configured`. Never translate that into a success.
   */
  executeCsvJob: (slug: string, jobId: string) =>
    api.post<IntegrationJobEnvelopeDTO>(`${base(slug)}/csv-jobs/${encodeURIComponent(jobId)}/execute`, {}),

  rules: (slug: string) => api.get<AutomationRuleListDTO>(rulesBase(slug)),
  runs: (slug: string, ruleId: string) =>
    api.get<AutomationRunListDTO>(`${rulesBase(slug)}/${encodeURIComponent(ruleId)}/runs`),
  enableRule: (slug: string, ruleId: string) =>
    api.post<AutomationRuleEnvelopeDTO>(`${rulesBase(slug)}/${encodeURIComponent(ruleId)}/enable`, {}),
  disableRule: (slug: string, ruleId: string) =>
    api.post<AutomationRuleEnvelopeDTO>(`${rulesBase(slug)}/${encodeURIComponent(ruleId)}/disable`, {}),
};
