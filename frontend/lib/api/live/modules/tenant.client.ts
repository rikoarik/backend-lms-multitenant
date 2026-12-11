/**
 * Typed calls for the tenant workspace + platform console (TN-01..11, PL-01..09).
 *
 * Each team owns its own call file so nobody contends on `live/client.ts`.
 * `api` is the shared transport (base URL, bearer token, envelope unwrapping,
 * error mapping); these wrappers only bind a path + DTO. Keep every DTO
 * byte-faithful to the Go handler — `internal/tenancy`, `internal/entitlements`
 * and `internal/privacy` `transport/http/handler.go`.
 *
 * Endpoints deliberately absent here (no handler exists yet, so no call may be
 * invented): branch update/delete, member suspension, invitation decline,
 * account preferences/sessions/export/deletion, platform billing/reconciliation,
 * platform usage metering, platform support queue, white-label builds/signing/
 * store submission, provider configuration.
 */
import { api, type InviteDTO } from "../client";

// ---------------------------------------------------------------------------
// Tenancy — members and branches (internal/tenancy/transport/http)
// ---------------------------------------------------------------------------

/** `memberDTO`: membership id plus the safe user projection. */
export interface TenantMemberDTO {
  id: string;
  userId: string;
  email: string;
  displayName: string;
  role: string;
  status: string;
  createdAt: string;
}

export interface TenantMembersDTO {
  tenantSlug: string;
  members: TenantMemberDTO[];
}

/** `branchDTO`: no capacity, learner count or department/group projection. */
export interface TenantBranchDTO {
  id: string;
  code: string;
  name: string;
  status: string;
  timeZone: string;
  address: string;
}

export interface TenantBranchesDTO {
  tenantSlug: string;
  branches: TenantBranchDTO[];
}

export interface CreateBranchInput {
  code: string;
  name: string;
  timeZone: string;
  address: string;
}

// ---------------------------------------------------------------------------
// Tenancy — bulk member import (internal/tenancy/transport/http)
// ---------------------------------------------------------------------------

export interface MemberImportRowDTO {
  name?: string;
  email: string;
  role: string;
  branch?: string;
}

export interface MemberImportRequestDTO {
  fileName: string;
  rows: MemberImportRowDTO[];
}

/**
 * One row of the server report. `code` is empty for a created row and otherwise
 * a stable reason: invalid_email, invalid_role, duplicate_in_file,
 * already_member, invitation_pending, branch_not_supported,
 * role_exceeds_ceiling, invitation_not_created.
 */
export interface MemberImportRowResultDTO {
  row: number;
  email: string;
  name: string;
  status: "created" | "skipped" | "failed";
  code: string;
  message: string;
  invitationId?: string;
}

export interface MemberImportDTO {
  tenantSlug: string;
  fileName: string;
  summary: { total: number; created: number; skipped: number; failed: number };
  results: MemberImportRowResultDTO[];
  notes: string[];
}

// ---------------------------------------------------------------------------
// Tenancy — white-label request (internal/tenancy/transport/http)
// ---------------------------------------------------------------------------

/** `whiteLabelDTO`. Status: draft|requested|in_review|approved|rejected. */
export interface WhiteLabelRequestDTO {
  id: string;
  status: string;
  statusLabel: string;
  packageName: string;
  appName: string;
  bundleId: string;
  domain: string;
  themeAccent: string | null;
  iconRef: string;
  note: string;
  submittedBy: string;
  submittedAt: string | null;
  decidedAt: string | null;
  decisionNote: string;
  createdAt: string;
  updatedAt: string;
}

/** `request` is null until the tenant submits one; nothing is fabricated. */
export interface TenantWhiteLabelDTO {
  tenantSlug: string;
  request: WhiteLabelRequestDTO | null;
  submitAllowed: boolean;
  submitBlockedReason: string;
}

export interface WhiteLabelSubmitInput {
  packageName: string;
  appName: string;
  bundleId: string;
  domain?: string;
  themeAccent?: string;
  iconRef?: string;
  note?: string;
}

// ---------------------------------------------------------------------------
// Entitlements — subscription, change log (internal/entitlements/transport/http)
// ---------------------------------------------------------------------------

/** `subscriptionDTO`: plan version id + status + trial end only. */
export interface SubscriptionDTO {
  id: string;
  planVersionId: string;
  status: string;
  trialEndsAt: string | null;
  cancelAtPeriodEnd: boolean;
}

export interface TenantSubscriptionDTO {
  subscription: SubscriptionDTO | null;
}

/** `ChangeLog` entry: area/action/target/reason/detail/createdAt — no actor. */
export interface ChangeEntryDTO {
  id: string;
  area: string;
  action: string;
  target: string;
  reason: string;
  detail: unknown;
  createdAt: string;
}

export interface ChangeLogDTO {
  changes: ChangeEntryDTO[];
}

// ---------------------------------------------------------------------------
// Privacy, support and incidents (internal/privacy/transport/http)
// ---------------------------------------------------------------------------

/** `requestDTO`. States: requested|verifying|in_review|executing|completed|rejected|blocked_legal_hold. */
export interface PrivacyRequestDTO {
  id: string;
  kind: string;
  state: string;
  subjectUserId: string;
  idempotencyKey: string;
  requestedBy: string;
  verifiedAt: string | null;
  verifiedBy: string | null;
  executedAt: string | null;
  exportJobRef: string;
  note: string;
  createdAt: string;
  updatedAt: string;
}

export interface CreatePrivacyRequestInput {
  kind: string;
  subjectUserId: string;
  idempotencyKey: string;
  note?: string;
}

/** `verifyInput` in the Go handler. Method stays membership in WP14-B. */
export interface VerifyPrivacyRequestInput {
  decision: string;
  method?: string;
  guardianEvidence?: string;
  reason?: string;
}

/** `holdDTO`. Scope is tenant|user; subject is null for tenant-wide holds. */
export interface LegalHoldDTO {
  id: string;
  scope: string;
  subjectUserId: string | null;
  reason: string;
  active: boolean;
  createdBy: string | null;
  revokedBy: string | null;
  revokeReason: string;
  createdAt: string;
  revokedAt: string | null;
}

export interface CreateLegalHoldInput {
  scope: string;
  subjectUserId?: string;
  reason: string;
}

/** `RetentionPolicies` returns the effective day count per category. */
export type RetentionPoliciesDTO = Record<string, number>;

/** `ticketDTO`: no severity, assignee or summary projection. */
export interface SupportTicketDTO {
  id: string;
  requesterId: string;
  subject: string;
  state: string;
  idempotencyKey: string;
  createdAt: string;
  updatedAt: string;
}

/** `ticketEventDTO`. */
export interface SupportTicketEventDTO {
  id: string;
  kind: string;
  body: string;
  fromState: string;
  toState: string;
  actorId: string | null;
  createdAt: string;
}

/** `GetTicket` returns `{ticket, events}`. */
export interface SupportTicketDetailDTO {
  ticket: SupportTicketDTO;
  events: SupportTicketEventDTO[];
}

export interface CreateSupportTicketInput {
  subject: string;
  body: string;
  idempotencyKey: string;
}

export interface ReplySupportTicketInput {
  body: string;
  internal?: boolean;
}

/** `incidentDTO` from the platform-only security incident surface. */
export interface SecurityIncidentDTO {
  id: string;
  tenantId: string | null;
  title: string;
  severity: string;
  state: string;
  summary: string;
  accessReason: string;
  accessBy: string | null;
  accessedAt: string | null;
  createdBy: string | null;
  createdAt: string;
  updatedAt: string;
}

// ---------------------------------------------------------------------------
// Platform console (internal/entitlements, internal/privacy)
// ---------------------------------------------------------------------------

/** `TenantRef` — the safe projection; json tags use the exported Go field names. */
export interface PlatformTenantRefDTO {
  ID: string;
  Name: string;
  Slug: string;
}

export interface PlatformTenantsDTO {
  tenants: PlatformTenantRefDTO[];
}

const tenantBase = (slug: string) => `/tenants/${encodeURIComponent(slug)}`;

export const tenantApi = {
  /** GET /tenants/{slug}/members */
  members: (slug: string) => api.get<TenantMembersDTO>(`${tenantBase(slug)}/members`),
  /** POST /tenants/{slug}/invites — email and role only; no branch or note field. */
  invite: (slug: string, input: { email: string; role: string }) =>
    api.post<InviteDTO>(`${tenantBase(slug)}/invites`, input),
  /** GET /tenants/{slug}/branches */
  branches: (slug: string) => api.get<TenantBranchesDTO>(`${tenantBase(slug)}/branches`),
  /** POST /tenants/{slug}/branches — code, name, timeZone, address only. */
  createBranch: (slug: string, input: CreateBranchInput) =>
    api.post<{ branch: TenantBranchDTO }>(`${tenantBase(slug)}/branches`, input),
  /** POST /tenants/{slug}/members/import — per-row report, invitations only. */
  importMembers: (slug: string, input: MemberImportRequestDTO) =>
    api.post<MemberImportDTO>(`${tenantBase(slug)}/members/import`, input),
  /** GET /tenants/{slug}/white-label — latest request or an explicit null. */
  whiteLabel: (slug: string) => api.get<TenantWhiteLabelDTO>(`${tenantBase(slug)}/white-label`),
  /** POST /tenants/{slug}/white-label — records a request; never builds an app. */
  submitWhiteLabel: (slug: string, input: WhiteLabelSubmitInput) =>
    api.post<{ request: WhiteLabelRequestDTO }>(`${tenantBase(slug)}/white-label`, input),
  /** GET /tenants/{slug}/subscription */
  subscription: (slug: string) => api.get<TenantSubscriptionDTO>(`${tenantBase(slug)}/subscription`),
  /** GET /tenants/{slug}/change-log */
  changeLog: (slug: string) => api.get<ChangeLogDTO>(`${tenantBase(slug)}/change-log`),
  /** GET /tenants/{slug}/privacy/requests — the handler returns the array itself. */
  privacyRequests: (slug: string) =>
    api.get<PrivacyRequestDTO[]>(`${tenantBase(slug)}/privacy/requests`),
  /** POST /tenants/{slug}/privacy/requests */
  createPrivacyRequest: (slug: string, input: CreatePrivacyRequestInput) =>
    api.post<PrivacyRequestDTO>(`${tenantBase(slug)}/privacy/requests`, input),
  /** POST /tenants/{slug}/privacy/requests/{id}/verify — begin|approve|reject. */
  verifyPrivacyRequest: (slug: string, id: string, input: VerifyPrivacyRequestInput) =>
    api.post<PrivacyRequestDTO>(
      `${tenantBase(slug)}/privacy/requests/${encodeURIComponent(id)}/verify`,
      input,
    ),
  /** POST /tenants/{slug}/privacy/requests/{id}/execute — export only in WP14-B UI. */
  executePrivacyRequest: (slug: string, id: string) =>
    api.post<PrivacyRequestDTO>(
      `${tenantBase(slug)}/privacy/requests/${encodeURIComponent(id)}/execute`,
      {},
    ),
  /** GET /tenants/{slug}/privacy/legal-holds — the handler returns the array itself. */
  legalHolds: (slug: string) =>
    api.get<LegalHoldDTO[]>(`${tenantBase(slug)}/privacy/legal-holds`),
  /** POST /tenants/{slug}/privacy/legal-holds */
  createLegalHold: (slug: string, input: CreateLegalHoldInput) =>
    api.post<LegalHoldDTO>(`${tenantBase(slug)}/privacy/legal-holds`, input),
  /** POST /tenants/{slug}/privacy/legal-holds/{id}/revoke — row kept for audit. */
  revokeLegalHold: (slug: string, id: string, input: { reason: string }) =>
    api.post<LegalHoldDTO>(
      `${tenantBase(slug)}/privacy/legal-holds/${encodeURIComponent(id)}/revoke`,
      input,
    ),
  /** GET /tenants/{slug}/privacy/retention-policies — category → days. */
  retentionPolicies: (slug: string) =>
    api.get<RetentionPoliciesDTO>(`${tenantBase(slug)}/privacy/retention-policies`),
  /** GET /tenants/{slug}/support/tickets */
  supportTickets: (slug: string) => api.get<SupportTicketDTO[]>(`${tenantBase(slug)}/support/tickets`),
  /** POST /tenants/{slug}/support/tickets — idempotent per key. */
  createSupportTicket: (slug: string, input: CreateSupportTicketInput) =>
    api.post<SupportTicketDTO>(`${tenantBase(slug)}/support/tickets`, input),
  /** GET /tenants/{slug}/support/tickets/{id} — events filtered by Go for the caller. */
  supportTicket: (slug: string, id: string) =>
    api.get<SupportTicketDetailDTO>(`${tenantBase(slug)}/support/tickets/${encodeURIComponent(id)}`),
  /** POST .../support/tickets/{id}/reply — staff reply may be an internal note. */
  replySupportTicket: (slug: string, id: string, input: ReplySupportTicketInput) =>
    api.post<SupportTicketDTO>(
      `${tenantBase(slug)}/support/tickets/${encodeURIComponent(id)}/reply`,
      input,
    ),
  /** POST .../support/tickets/{id}/close — owner/admin only on the server. */
  closeSupportTicket: (slug: string, id: string) =>
    api.post<SupportTicketDTO>(
      `${tenantBase(slug)}/support/tickets/${encodeURIComponent(id)}/close`,
      {},
    ),

  /** GET /platform/tenants — id, name and slug only. */
  platformTenants: () => api.get<PlatformTenantsDTO>("/platform/tenants"),
  /** GET /platform/security-incidents */
  platformIncidents: () => api.get<SecurityIncidentDTO[]>("/platform/security-incidents"),
};
