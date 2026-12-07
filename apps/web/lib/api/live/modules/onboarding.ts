/**
 * ON-03 — assisted onboarding (platform support case).
 *
 * The screen is an operator view of one real case: the customer, the target
 * tenant slug, the parsed roster preview and the provisioning state. There is
 * no mutation here: the case was opened through `POST /platform/onboarding/cases`
 * by a platform operator, and this loader only reads it.
 *
 * Honesty rules:
 * - the list endpoint is read first so the screen has a case to show without a
 *   hardcoded reference; no case at all is a `not_found` state, never a sample;
 * - the provisioning steps come from the API verbatim, so a queued case is never
 *   presented as complete just because the screen has a status control in demo
 *   mode (that control is demo-only);
 * - `supportAccess` is passed through as returned. The API returns empty fields
 *   because no support-grant system exists; the screen renders "not granted".
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ScreenPayloads } from "../../ports";
import { withSession } from "../session";
import {
  onboardingApi,
  type OnboardingActivityDTO,
  type OnboardingCaseDTO,
  type OnboardingCaseStatus,
  type OnboardingCsvIssueDTO,
  type OnboardingStepState,
} from "./onboarding.client";

const CASE_STATUSES: OnboardingCaseStatus[] = ["queued", "running", "succeeded", "failed", "needs_attention"];
const STEP_STATES: OnboardingStepState[] = ["done", "active", "pending", "failed"];

function asCaseStatus(value: string): OnboardingCaseStatus {
  if ((CASE_STATUSES as string[]).includes(value)) return value as OnboardingCaseStatus;
  throw new PortError("error", `The API returned an unknown case status "${value}".`, { retryable: false });
}

function asStepState(value: string): OnboardingStepState {
  if ((STEP_STATES as string[]).includes(value)) return value as OnboardingStepState;
  throw new PortError("error", `The API returned an unknown provisioning step state "${value}".`, {
    retryable: false,
  });
}

function asIssue(issue: OnboardingCsvIssueDTO) {
  // The API only emits the two severities; anything else is a contract break.
  if (issue.severity !== "error" && issue.severity !== "warning") {
    throw new PortError("error", `The API returned an unknown CSV issue severity "${issue.severity}".`, {
      retryable: false,
    });
  }
  return {
    row: issue.row,
    field: issue.field,
    message: issue.message,
    severity: issue.severity,
  };
}

function asActivity(event: OnboardingActivityDTO) {
  return {
    id: event.id,
    actor: event.actor,
    action: event.action,
    ...(event.target ? { target: event.target } : {}),
    at: event.at,
    ...(event.reason ? { reason: event.reason } : {}),
    ...(event.scope ? { scope: event.scope } : {}),
  };
}

function mapCase(dto: OnboardingCaseDTO): ScreenPayloads["ON-03"] {
  const status = asCaseStatus(dto.status);
  if (dto.provisioning.status !== dto.status) {
    // Two different states on one case would let the screen contradict itself.
    throw new PortError("error", "The case status and the provisioning status disagree.", {
      retryable: false,
    });
  }
  return {
    caseId: dto.caseId,
    customer: dto.customer,
    targetTenant: dto.targetTenant,
    assignedTo: dto.assignedTo,
    csvPreview: {
      fileName: dto.csvPreview.fileName,
      columns: dto.csvPreview.columns ?? [],
      rows: dto.csvPreview.rows ?? [],
      issues: (dto.csvPreview.issues ?? []).map(asIssue),
      summary: dto.csvPreview.summary,
    },
    provisioning: {
      id: dto.provisioning.id,
      status,
      steps: (dto.provisioning.steps ?? []).map((step) => ({
        label: step.label,
        state: asStepState(step.state),
        ...(step.detail ? { detail: step.detail } : {}),
      })),
      ...(dto.provisioning.startedAt ? { startedAt: dto.provisioning.startedAt } : {}),
    },
    supportAccess: {
      caseId: dto.supportAccess.caseId,
      scope: dto.supportAccess.scope,
      expiresAt: dto.supportAccess.expiresAt,
      approvedBy: dto.supportAccess.approvedBy,
      reason: dto.supportAccess.reason,
    },
    activity: (dto.activity ?? []).map(asActivity),
    allowedActions: dto.allowedActions ?? [],
  };
}

export const loaders: ScreenLoaderMap = {
  "ON-03": (query) =>
    withSession(async (): Promise<ScreenPayloads["ON-03"]> => {
      const list = await onboardingApi.listCases();
      const requested = query?.id?.trim();
      const caseId = requested || list.cases?.[0]?.caseId;
      if (!caseId) {
        throw new PortError(
          "not_found",
          "No assisted onboarding case exists yet. A platform operator opens one from a roster CSV.",
          { retryable: false },
        );
      }
      const found = await onboardingApi.getCase(caseId);
      return mapCase(found.case);
    }, "The assisted onboarding case could not be loaded."),
};
