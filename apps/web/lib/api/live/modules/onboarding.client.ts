/**
 * ON-03 assisted onboarding — typed calls for the platform support workflow.
 *
 * Assisted onboarding is a platform-support operation, not a tenant operation:
 * every path below sits behind the platform operator policy in the Go API. A
 * tenant user receives 403, which the loader maps to a `denied` port error
 * rather than an empty page.
 *
 * No DTO here invents a field. `supportAccess` is deliberately all-empty
 * strings because this release has no time-limited support-grant system; the
 * screen renders "not granted" instead of a fabricated approver or expiry.
 */
import { api } from "../client";

export type OnboardingCaseStatus = "queued" | "running" | "succeeded" | "failed" | "needs_attention";
export type OnboardingStepState = "done" | "active" | "pending" | "failed";

export interface OnboardingCsvIssueDTO {
  row: number;
  field: string;
  message: string;
  severity: "error" | "warning";
}

export interface OnboardingCsvPreviewDTO {
  fileName: string;
  columns: string[];
  rows: Record<string, string>[];
  issues: OnboardingCsvIssueDTO[];
  summary: { valid: number; warnings: number; errors: number };
}

export interface OnboardingStepDTO {
  label: string;
  state: OnboardingStepState;
  detail?: string;
}

export interface OnboardingProvisioningDTO {
  id: string;
  status: OnboardingCaseStatus;
  steps: OnboardingStepDTO[];
  startedAt?: string;
  finishedAt?: string;
}

export interface OnboardingSupportAccessDTO {
  caseId: string;
  scope: string;
  expiresAt: string;
  approvedBy: string;
  reason: string;
}

export interface OnboardingActivityDTO {
  id: string;
  actor: string;
  action: string;
  target?: string;
  at: string;
  reason?: string;
  scope?: string;
}

export interface OnboardingCaseDTO {
  caseId: string;
  customer: string;
  targetTenant: string;
  preset: string;
  assignedTo: string;
  status: OnboardingCaseStatus;
  statusReason: string;
  csvPreview: OnboardingCsvPreviewDTO;
  provisioning: OnboardingProvisioningDTO;
  supportAccess: OnboardingSupportAccessDTO;
  activity: OnboardingActivityDTO[];
  allowedActions: string[];
  createdAt: string;
  updatedAt: string;
}

export interface OnboardingCaseSummaryDTO {
  caseId: string;
  customer: string;
  targetTenant: string;
  preset: string;
  assignedTo: string;
  status: OnboardingCaseStatus;
  statusReason: string;
  csvFileName: string;
  summary: { valid: number; warnings: number; errors: number };
  createdAt: string;
  updatedAt: string;
}

export interface OnboardingCaseListDTO {
  cases: OnboardingCaseSummaryDTO[];
}

export interface CreateOnboardingCaseInput {
  customerName: string;
  targetTenant: string;
  preset: string;
  assignedTo?: string;
  csvFileName: string;
  csv: string;
}

export interface ProvisionRequestDTO {
  case: OnboardingCaseDTO;
  execution: { status: OnboardingCaseStatus; workerConfigured: boolean; message: string };
}

export const onboardingApi = {
  listCases: () => api.get<OnboardingCaseListDTO>("/platform/onboarding/cases"),
  getCase: (caseId: string) =>
    api.get<{ case: OnboardingCaseDTO }>(`/platform/onboarding/cases/${encodeURIComponent(caseId)}`),
  createCase: (input: CreateOnboardingCaseInput) =>
    api.post<{ case: OnboardingCaseDTO }>("/platform/onboarding/cases", input),
  requestProvision: (caseId: string) =>
    api.post<ProvisionRequestDTO>(`/platform/onboarding/cases/${encodeURIComponent(caseId)}/provision`, {}),
};
