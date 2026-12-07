/**
 * Typed calls for the AI module (WP09).
 *
 * Each team owns its own call file so nobody contends on `live/client.ts`.
 * `api` is the shared transport (base URL, bearer token, error mapping); these
 * wrappers only bind a path + DTO. DTOs are byte-faithful to
 * `internal/ai/transport/http/handler.go` and the schemas in
 * `contracts/openapi/v1.yaml` under `/tenants/{tenantSlug}/ai/*`.
 *
 * There is deliberately no publish, grade, billing or permission call here:
 * the Go module exposes none, and AI must never change those.
 */
import { api } from "../client";

export interface AIScopeDTO {
  tenantName: string;
  slug: string;
  preset: string;
  lifecycle: string;
  role: string;
}

/** `AIPolicy` — tenant configuration. It never carries a provider credential. */
export interface AIPolicyDTO {
  enabled: boolean;
  allowedModels: string[];
  defaultModel: string;
  retentionDays: number;
  tutorInstructions: string;
  authoringInstructions: string;
  /** Empty string when the policy row has never been written. */
  updatedAt: string;
}

export interface AIPolicyEnvelopeDTO {
  scope: AIScopeDTO;
  policy: AIPolicyDTO;
}

/** `AIPolicyInput` — required: enabled, allowedModels, retentionDays. */
export interface AIPolicyInputDTO {
  enabled: boolean;
  allowedModels: string[];
  defaultModel: string;
  retentionDays: number;
  tutorInstructions: string;
  authoringInstructions: string;
}

/** `AIUsage` — `limit`/`remaining` are null when the plan publishes no cap. */
export interface AIUsageDTO {
  periodStart: string;
  periodEnd: string;
  limit: number | null;
  used: number;
  remaining: number | null;
  byFeature: Record<string, number>;
  refused: number;
  retentionDays: number;
  policyEnabled: boolean;
}

export interface AIUsageEnvelopeDTO {
  scope: AIScopeDTO;
  usage: AIUsageDTO;
}

export interface AICitationDTO {
  chunkRef: string;
  sourceTitle: string;
  sourceLocator: string;
  quote: string;
}

export interface AITutorAnswerDTO {
  text: string;
  refused: boolean;
  model: string;
  usageEventId: string;
  citations: AICitationDTO[];
  remaining: number | null;
}

export interface AITutorEnvelopeDTO {
  scope: AIScopeDTO;
  answer: AITutorAnswerDTO;
}

/** `AIDraft` — always a draft; publishing lives in the owning module. */
export interface AIDraftDTO {
  id: string;
  status: string;
  model: string;
  usageEventId: string;
  remaining: number | null;
}

export interface AIDraftEnvelopeDTO {
  scope: AIScopeDTO;
  draft: AIDraftDTO;
}

export interface AITutorInputDTO {
  /** UUID — the handler rejects anything else with 400. */
  courseId: string;
  question: string;
  model?: string;
}

export interface AICourseDraftInputDTO {
  brief: string;
  locale?: string;
  model?: string;
}

export interface AIQuestionDraftInputDTO {
  brief: string;
  kind?: string;
  difficulty?: string;
  subject?: string;
  model?: string;
}

const base = (slug: string) => `/tenants/${encodeURIComponent(slug)}/ai`;

export const aiApi = {
  policy: (slug: string) => api.get<AIPolicyEnvelopeDTO>(`${base(slug)}/policy`),
  updatePolicy: (slug: string, input: AIPolicyInputDTO) =>
    api.put<AIPolicyEnvelopeDTO>(`${base(slug)}/policy`, input),
  usage: (slug: string) => api.get<AIUsageEnvelopeDTO>(`${base(slug)}/usage`),
  tutor: (slug: string, input: AITutorInputDTO) => api.post<AITutorEnvelopeDTO>(`${base(slug)}/tutor`, input),
  authorCourse: (slug: string, input: AICourseDraftInputDTO) =>
    api.post<AIDraftEnvelopeDTO>(`${base(slug)}/authoring/courses`, input),
  authorQuestion: (slug: string, input: AIQuestionDraftInputDTO) =>
    api.post<AIDraftEnvelopeDTO>(`${base(slug)}/authoring/questions`, input),
};
