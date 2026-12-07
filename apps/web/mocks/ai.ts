import { PortError } from "@/lib/api/errors";
import type {
  AIAuthoringPayload,
  AIAuthoringDraftVM,
  AIJobState,
  AIProviderVM,
  AIReviewPayload,
  AISettingsPayload,
  AISuggestionVM,
  AITutorPayload,
  LearningScopeVM,
  PresetKey,
  RoleKey,
  TenantLifecycle,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

export const AI_FIXTURE_MARKER = "SYNTHETIC_FE07_FIXTURE";
export const AI_NOW = "2026-12-03T09:00:00+07:00";

export interface AIContextInput {
  tenant: TenantSeed;
  roles: RoleKey[];
  actor: string;
  activeBranchId: string | "all";
  lifecycle: TenantLifecycle;
  preset: PresetKey;
  branchLabel: string;
  roleLabel: string;
  /** Derived from server-side learner state, never from a client-supplied flag. */
  examInProgress?: boolean;
  liveInProgress?: boolean;
}

export interface TutorMessage {
  id: string;
  content: string;
  state: "draft" | "streaming" | "stopped" | "failed";
  author: string;
}

export interface AIState {
  /** Keyed by message id; each message records its author so threads stay per learner. */
  tutorMessages: Record<string, TutorMessage>;
  authoring: { state: AIJobState; prompt: string; drafts: AIAuthoringDraftVM[]; inserted: string[] };
  suggestions: Record<string, "accepted" | "rejected">;
  providerEnabled: Record<string, boolean>;
  retentionDays: number;
  consentGranted: boolean;
  /** Quota counters, consumed by sends/jobs so the limit is real. */
  tutorUsed: number;
  authoringUsed: number;
}

export const AI_TUTOR_LIMIT = 10;
export const AI_AUTHORING_LIMIT = 5;

export function createAIState(): AIState {
  return {
    tutorMessages: {},
    authoring: { state: "idle", prompt: "", drafts: [], inserted: [] },
    suggestions: {},
    providerEnabled: {},
    retentionDays: 30,
    consentGranted: false,
    tutorUsed: 3,
    authoringUsed: 2,
  };
}

const AI_SCREEN_ROLES: Record<string, RoleKey[]> = {
  "AI-01": ["owner", "admin", "branch_admin", "instructor", "learner"],
  "AI-02": ["owner", "admin", "branch_admin", "instructor"],
  "AI-03": ["owner", "admin", "branch_admin", "instructor", "evaluator"],
  "AI-04": ["owner", "admin"],
};

export function assertAIAccess(screenId: string, roles: RoleKey[]): void {
  const allowed = AI_SCREEN_ROLES[screenId];
  if (!allowed) return;
  if (!roles.some((role) => allowed.includes(role))) {
    throw new PortError("denied", "This AI area requires a teaching, review or administrator grant.");
  }
}

function scopeOf(ctx: AIContextInput): LearningScopeVM {
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.preset,
    lifecycle: ctx.lifecycle,
    roleLabel: ctx.roleLabel,
    branchLabel: ctx.branchLabel,
    branchScope: ctx.activeBranchId === "all" ? "all" : "single",
    grants: {
      author: ctx.roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role)),
      publish: false,
      offerings: false,
      enrollments: false,
      questionBank: false,
      assessments: true,
      assignments: false,
      evaluation: true,
      grades: true,
      gradesPublish: false,
      calendar: false,
      media: false,
      certificates: false,
      teach: true,
    },
  };
}

function isNusantara(ctx: AIContextInput): boolean {
  return ctx.tenant.slug === "nusantara";
}

function courseTitle(ctx: AIContextInput): string {
  if (isNusantara(ctx)) return "Algebra foundations";
  if (ctx.tenant.slug === "aurora") return "Workplace safety";
  return "Getting started";
}

function quota(ctx: AIContextInput, used: number, limit: number) {
  return {
    used,
    limit,
    remainingLabel: `${Math.max(limit - used, 0)} of ${limit} left today`,
    resetsAt: "2026-12-04 00:00 (Asia/Jakarta)",
  };
}

/**
 * Exam and live suppression are derived from the learner's session state (`activeAttempts` /
 * `activeRooms` in the demo adapter), not from a client flag. The FE shell only mirrors the
 * resulting restriction; the authoritative gate (including the live-room and exam state) is
 * owned by the server.
 */
function restrictionFor(
  ctx: AIContextInput,
  state: AIState,
  screenId: string,
): { restriction: "none" | "consent" | "exam" | "live"; reason?: string } {
  if (screenId !== "AI-01") return { restriction: "none" };
  if (!ctx.roles.includes("learner") && !ctx.roles.includes("instructor") && !ctx.roles.includes("owner") && !ctx.roles.includes("admin")) {
    return { restriction: "consent", reason: "A verified learner or teaching grant is required before the tutor can be used." };
  }
  // Safety restrictions are derived from the learner's server-side session state and take precedence.
  if (ctx.examInProgress) {
    return {
      restriction: "exam",
      reason: "AI help is disabled while an assessment attempt is open. Submit or leave the attempt first.",
    };
  }
  if (ctx.liveInProgress) {
    return {
      restriction: "live",
      reason: "AI help is paused while you are in a live session. Leave the room to use the tutor.",
    };
  }
  if (!state.consentGranted && ctx.roles.includes("learner")) {
    return { restriction: "consent", reason: "AI study help is off until the learner (or guardian) grants consent." };
  }
  return { restriction: "none" };
}

export function buildTutor(ctx: AIContextInput, state: AIState, query?: { id?: string }): AITutorPayload {
  const restriction = restrictionFor(ctx, state, "AI-01");
  const messages = Object.entries(state.tutorMessages)
    .filter(([, message]) => message.author === ctx.actor)
    .filter(([key]) => !query?.id || key.startsWith(query.id))
    .map(([key, message]) => ({
      id: key,
      role: key.includes("assistant") ? ("assistant" as const) : ("learner" as const),
      content: message.content,
      at: "2026-12-03 09:02",
      state: message.state,
    }));
  const used = state.tutorUsed;
  return {
    scope: scopeOf(ctx),
    contextLabel: `${courseTitle(ctx)} · Lesson 2`,
    restriction: restriction.restriction,
    restrictionReason: restriction.reason,
    quota: quota(ctx, used, 10),
    sources: [
      { id: "src_lesson", label: "Current lesson", kind: "lesson", snippet: "Only the lesson the learner has open is retrievable." },
      { id: "src_course", label: "Course outline", kind: "course", snippet: "Section titles and published objectives only." },
      { id: "src_policy", label: "AI usage policy", kind: "policy", snippet: "No answer keys, no grading, no exam content." },
    ],
    messages,
    composerDisabledReason:
      restriction.restriction !== "none"
        ? restriction.reason
        : used >= 10
          ? "Daily question quota reached. It resets at midnight Asia/Jakarta."
          : undefined,
    policy:
      "Answers are grounded in authorized course content only. The tutor never grades, never changes progress and never sends a message on its own.",
    notices: [
      {
        id: "notice_ai_synthetic",
        tone: "info",
        title: "No model is connected",
        description:
          "This is a synthetic shell. No request leaves the browser, no tokens are billed and no answer is generated by a provider.",
      },
    ],
    notes: ["Sources are listed so the learner can see what the answer may be based on."],
  };
}

export function buildAuthoring(ctx: AIContextInput, state: AIState): AIAuthoringPayload {
  const canAuthor = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role));
  const jobState: AIJobState = state.authoring.state;
  const stateLabel =
    jobState === "idle"
      ? "Not started"
      : jobState === "queued"
        ? "Queued"
        : jobState === "running"
          ? "Running"
          : jobState === "complete"
            ? "Complete"
            : jobState === "quota"
              ? "Quota reached"
              : "Failed";
  const tone =
    jobState === "complete" ? "success" : jobState === "failed" ? "danger" : jobState === "quota" ? "warning" : "info";
  return {
    scope: scopeOf(ctx),
    job: {
      id: "job_authoring_1",
      state: jobState,
      stateLabel,
      tone,
      progress: jobState === "complete" ? 100 : jobState === "running" ? 45 : jobState === "failed" ? 30 : 0,
      error: jobState === "failed" ? "The synthetic job stopped before producing a draft. Nothing was inserted." : undefined,
    },
    prompt: state.authoring.prompt,
    drafts: state.authoring.drafts.map((draft) => ({
      ...draft,
      inserted: state.authoring.inserted.includes(draft.title) || draft.inserted,
    })),
    preview:
      state.authoring.drafts.length > 0
        ? { title: state.authoring.drafts[0]!.title, body: state.authoring.drafts[0]!.body }
        : null,
    insertDisabledReason: !canAuthor
      ? "Your role can preview drafts but not insert them into a course."
      : jobState !== "complete"
        ? "A completed draft is required before anything can be inserted."
        : state.authoring.drafts.every((draft) => state.authoring.inserted.includes(draft.title))
          ? "Every draft in this job has already been inserted."
          : undefined,
    quota: { used: state.authoringUsed, limit: AI_AUTHORING_LIMIT, remainingLabel: `${Math.max(AI_AUTHORING_LIMIT - state.authoringUsed, 0)} of ${AI_AUTHORING_LIMIT} authoring jobs left today` },
    policy:
      "Authoring output is a draft. Insertion is an explicit human action and never publishes, grades or enrolls anyone.",
    notices: [
      {
        id: "notice_authoring_synthetic",
        tone: "info",
        title: "Drafts are synthetic",
        description: "No model produced these drafts and no content was written to a course.",
      },
    ],
    notes: ["The preview is read-only until a human inserts a draft."],
  };
}

function suggestionSeeds(): AISuggestionVM[] {
  return [
    {
      id: "sug_1",
      title: "Tighten the learning objective",
      rationale: "The objective mixes two skills; splitting it makes the completion check fairer.",
      proposedChange: "Replace the objective with a single measurable outcome.",
      state: "pending",
      stateLabel: "Pending",
      tone: "warning",
    },
    {
      id: "sug_2",
      title: "Add a caption note",
      rationale: "One video has auto-draft captions that need human review.",
      proposedChange: "Attach a review reminder to the lesson.",
      state: "pending",
      stateLabel: "Pending",
      tone: "info",
    },
    {
      id: "sug_3",
      title: "Reuse an existing rubric",
      rationale: "A published rubric already covers the same criteria.",
      proposedChange: "Link the existing rubric instead of authoring a new one.",
      state: "accepted",
      stateLabel: "Accepted",
      tone: "success",
    },
  ];
}

export function buildReview(ctx: AIContextInput, state: AIState): AIReviewPayload {
  const suggestions = suggestionSeeds().map((suggestion) => {
    const decision = state.suggestions[suggestion.id];
    if (!decision) return suggestion;
    return {
      ...suggestion,
      state: decision,
      stateLabel: decision === "accepted" ? "Accepted" : "Rejected",
      tone: decision === "accepted" ? ("success" as const) : ("neutral" as const),
    };
  });
  const canDecide = ctx.roles.some((role) => ["owner", "admin", "branch_admin", "instructor", "evaluator"].includes(role));
  return {
    scope: scopeOf(ctx),
    suggestions,
    counts: {
      pending: suggestions.filter((suggestion) => suggestion.state === "pending").length,
      accepted: suggestions.filter((suggestion) => suggestion.state === "accepted").length,
      rejected: suggestions.filter((suggestion) => suggestion.state === "rejected").length,
    },
    policy:
      "A suggestion never applies itself. Accepting records a human decision; rejecting requires a reason. No grade is changed by this screen.",
    decisionDisabledReason: canDecide ? undefined : "Your role can read the queue but not decide suggestions.",
    notices: [
      {
        id: "notice_review_synthetic",
        tone: "info",
        title: "Suggestions are synthetic",
        description: "No model generated these suggestions and no content was changed by accepting one.",
      },
    ],
    notes: ["Rejections are append-only; the suggestion stays in the queue with its reason."],
  };
}

export function buildSettings(ctx: AIContextInput, state: AIState): AISettingsPayload {
  const providers: AIProviderVM[] = [
    {
      id: "prov_primary",
      name: "Primary text model",
      state: state.providerEnabled.prov_primary === false ? "missing" : "configured",
      stateLabel: state.providerEnabled.prov_primary === false ? "Disabled" : "Configured",
      tone: state.providerEnabled.prov_primary === false ? "neutral" : "success",
      maskedPlaceholder: "sk-… configured (value never returned)",
    },
    {
      id: "prov_embeddings",
      name: "Embedding provider",
      state: "missing",
      stateLabel: "Missing",
      tone: "warning",
      maskedPlaceholder: "not configured",
    },
  ];
  const canConfigure = ctx.roles.some((role) => ["owner", "admin"].includes(role));
  return {
    scope: scopeOf(ctx),
    providers,
    quota: { ...quota(ctx, state.tutorUsed, AI_TUTOR_LIMIT), resetsAt: "2026-12-04 00:00 (Asia/Jakarta)" },
    retention: {
      days: state.retentionDays,
      note: "Conversation retention is bounded; an expired conversation is deleted, not archived.",
    },
    consent: {
      required: true,
      granted: state.consentGranted,
      note: "AI study help stays off until consent is recorded. Consent can be withdrawn at any time.",
    },
    verifyDisabledReason: canConfigure
      ? "Provider verification needs a live credential and an outbound connection. This demo has neither, so no secret is read or displayed."
      : "Only an owner or administrator can change AI settings.",
    policy:
      "Provider credentials are never returned. Only configured/missing state and a masked placeholder are shown.",
    notices: [
      {
        id: "notice_ai_settings_synthetic",
        tone: "info",
        title: "No provider is contacted",
        description: "Saving a setting here changes only the demo session. No network request is made.",
      },
    ],
    notes: ["Retention and consent are configuration, not hardcoded product rules."],
  };
}