/**
 * AI learning live adapter (AI-01..04).
 *
 * Owner: Team AI. Fill `loaders`/`actions` below.
 *
 * Source of truth: `contracts/openapi/v1.yaml` under
 * `/tenants/{tenantSlug}/ai/*` and `internal/ai/transport/http`.
 *
 * Honest boundary of this API (recorded in `_team-integration/ai/REPORT.md`):
 * - there is no provider endpoint, no consent endpoint, no suggestion/queue
 *   endpoint and no tutor-history endpoint;
 * - generation (`/ai/tutor`, `/ai/authoring/*`) reaches Go, but Go answers 503
 *   `unavailable` until G1 selects a model vendor — the UI shows that reason and
 *   never renders an answer that did not come from the server.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import type { AIProviderVM, LearningMutationResult } from "../../types";
import { ApiError, liveApi, toPortError } from "../client";
import { getSession, mutationFailure, pickMembership, withSession } from "../session";
import { mapLearningScope } from "../scope";
import { dateOnly, humanize, toneFor } from "../shared";
import { aiApi, type AIUsageDTO } from "./ai.client";

/**
 * The usage DTO marks `limit`/`remaining` nullable ("no message cap is
 * published for this plan"). The AI view models carry a plain number, so 0 is
 * the documented sentinel for "not published"; the UI renders that as `—` and
 * never as a real cap of zero. Changing this needs a Lead-owned VM change.
 */
const NO_CAP = 0;

/** Resets line for the quota card: the period end, or `—` when Go sent none. */
function resetsAt(usage: AIUsageDTO): string {
  return dateOnly(usage.periodEnd);
}

function remainingLabel(usage: AIUsageDTO): string {
  if (usage.limit === null) return "No AI message limit is published for this plan";
  if (usage.remaining === null) return `${usage.used} of ${usage.limit} used this period`;
  return `${usage.remaining} of ${usage.limit} left this period`;
}

function limitOf(usage: AIUsageDTO): number {
  return usage.limit ?? NO_CAP;
}

/**
 * A 503 from the AI module means the provider or the usage catalog is not
 * configured. Surface it as `unavailable` (the honest reason) instead of the
 * generic `error` the shared transport would produce for an unmapped status.
 */
function aiPortError(error: unknown, fallback: string): PortError {
  if (error instanceof PortError) return error;
  if (error instanceof ApiError && error.status === 503) {
    return new PortError("unavailable", error.message || fallback, {
      retryable: true,
      requestId: error.correlationId,
    });
  }
  return toPortError(error, fallback);
}

/** Run one read and normalise its failure to the AI vocabulary. */
function read<T>(fn: () => Promise<T>, fallback: string): Promise<T> {
  return fn().catch((error: unknown) => {
    throw aiPortError(error, fallback);
  });
}

/**
 * Map a write failure to an honest mutation result. A 503 is the
 * provider-absent path: it must read as blocked with the server's reason — never
 * as a success and never with a generated answer.
 */
function writeFailure(error: unknown, expired: string, fallback: string): LearningMutationResult {
  const failure = mutationFailure(error, expired);
  if (failure) return failure;
  if (error instanceof ApiError && error.status === 503) {
    return {
      status: "blocked",
      message: error.message || "The AI service is unavailable; nothing was generated.",
    };
  }
  if (error instanceof PortError) {
    return { status: "blocked", message: error.message };
  }
  throw toPortError(error, fallback);
}

interface TutorCourse {
  courseId: string;
  title: string;
}

/**
 * The tutor endpoint is course-scoped (`courseId` is a required UUID) but this
 * API has no "current course" endpoint and no course picker on the screen. The
 * only context the API can prove is one of the caller's own enrollments, so the
 * adapter uses the first enrolled offering and the screen labels it — the
 * client never invents a course id.
 */
async function resolveTutorCourse(slug: string): Promise<TutorCourse | null> {
  const learning = await read(
    () => liveApi.myLearning(slug),
    "The enrolled courses for this account could not be read.",
  );
  const offering = learning.offerings[0];
  if (!offering) return null;
  return { courseId: offering.courseId, title: offering.courseTitle };
}

/**
 * AI-04 — tenant AI settings. Reads the real policy and current usage.
 *
 * The API returns no provider connection state and no consent record, so this
 * screen must not claim either. Rows are derived from the policy allowlist and
 * labelled as unverified; the consent control is disabled with the reason.
 */
function mapSettings(
  policyEnvelope: Awaited<ReturnType<typeof aiApi.policy>>,
  usageEnvelope: Awaited<ReturnType<typeof aiApi.usage>>,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["AI-04"] {
  const { policy } = policyEnvelope;
  const { usage } = usageEnvelope;

  const providers: AIProviderVM[] =
    policy.allowedModels.length > 0
      ? policy.allowedModels.map((model) => ({
          id: model,
          name: model,
          // The allowlist says "permitted", not "connected". No endpoint reports
          // a live provider connection, so this stays unverified.
          state: "missing",
          stateLabel: "Allowlisted · connection not verified",
          tone: "warning",
          maskedPlaceholder: "No credential is returned by this API",
        }))
      : [
          {
            id: "no-provider",
            name: "No AI model provider is selected",
            state: "missing",
            stateLabel: "Not configured",
            tone: "warning",
            maskedPlaceholder: "—",
          },
        ];

  const defaultModel = policy.defaultModel || "—";

  return {
    scope: mapLearningScope(policyEnvelope.scope, session, membership),
    providers,
    quota: {
      used: usage.used,
      limit: limitOf(usage),
      remainingLabel: remainingLabel(usage),
      resetsAt: resetsAt(usage),
    },
    retention: {
      days: policy.retentionDays,
      note: "Retention is tenant policy (days). Saving it here does not delete conversations that already exist.",
    },
    consent: {
      // No AI consent record is exposed by this API. Report it as not granted
      // rather than implying a learner consented.
      required: true,
      granted: false,
      note: "This API exposes no AI consent record, so consent is not read or granted here. Nothing on this screen implies a learner has consented.",
    },
    verifyDisabledReason:
      "Selecting the model provider is a G1 decision. This API returns no provider connection or credential, so the control stays disabled and no secret is read.",
    policy: `AI is ${policy.enabled ? "enabled" : "disabled"} by tenant policy. Default model: ${defaultModel}. Retention: ${policy.retentionDays} days.`,
    notices: [],
    notes: [
      "Provider rows come from the tenant allowlist; the API cannot verify a live connection.",
      "Retention is written through PUT /ai/policy, which replaces the whole policy.",
    ],
  };
}

/**
 * AI-01 — contextual tutor. Shows real usage and the enrolled course context.
 *
 * The API keeps no readable tutor history (POST /ai/tutor returns one answer),
 * so `messages` stays empty and the screen says so instead of seeding a thread.
 */
function mapTutor(
  usageEnvelope: Awaited<ReturnType<typeof aiApi.usage>>,
  course: TutorCourse | null,
  courseError: string,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["AI-01"] {
  const { usage } = usageEnvelope;
  const exhausted = usage.remaining !== null && usage.remaining <= 0;

  let composerDisabledReason: string | undefined;
  if (!usage.policyEnabled) {
    composerDisabledReason =
      "AI is disabled by the tenant AI policy. An administrator must enable it before the tutor can answer.";
  } else if (usage.limit === null) {
    composerDisabledReason =
      "No AI message limit is published for this plan, so a metered question fails closed.";
  } else if (exhausted) {
    composerDisabledReason = "The workspace AI message cap for this period has been reached.";
  } else if (courseError) {
    composerDisabledReason = courseError;
  } else if (!course) {
    composerDisabledReason =
      "No enrolled course was found, so the tutor has no course content to ground an answer in.";
  }

  return {
    scope: mapLearningScope(usageEnvelope.scope, session, membership),
    // The API has no lesson endpoint for this screen; the enrolled course is the
    // only context it can prove.
    contextLabel: course ? course.title || "—" : "No course context",
    // Consent, exam and live restriction are not exposed by the AI API, so this
    // screen does not claim a restriction it cannot read.
    restriction: "none",
    quota: {
      used: usage.used,
      limit: limitOf(usage),
      remainingLabel: remainingLabel(usage),
      resetsAt: resetsAt(usage),
    },
    // Citations arrive with a single answer; there is no endpoint that lists
    // retrievable sources, so none are invented here.
    sources: [],
    // No tutor-history endpoint exists: the thread starts empty every load.
    messages: [],
    composerDisabledReason,
    policy:
      "Answers come from the Go tutor endpoint and are grounded in authorized course content. The tutor never grades, changes progress or sends a message on its own.",
    notices: [],
    notes: [
      "The AI API stores no readable conversation history, so this screen shows no previous messages.",
      "If no model provider is configured, sending reports that reason and shows no answer.",
    ],
  };
}

/** AI-02 — authoring. There is no job-status or draft-list endpoint. */
function mapAuthoring(
  usageEnvelope: Awaited<ReturnType<typeof aiApi.usage>>,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["AI-02"] {
  const { usage } = usageEnvelope;
  return {
    scope: mapLearningScope(usageEnvelope.scope, session, membership),
    job: {
      // No job resource is exposed; the authoring call is synchronous and
      // returns one draft id. Nothing is claimed about progress.
      id: "—",
      state: "idle",
      stateLabel: "Not started",
      tone: toneFor("idle"),
      progress: 0,
    },
    prompt: "",
    drafts: [],
    preview: null,
    insertDisabledReason:
      "The AI API returns a draft id only and has no read or insert endpoint, so a draft cannot be previewed or inserted from this screen.",
    quota: {
      used: usage.used,
      limit: limitOf(usage),
      remainingLabel: remainingLabel(usage),
    },
    policy:
      "Authoring output is a draft created through the learning/assessment module. The API never publishes, grades or enrolls anyone.",
    notices: [],
    notes: [
      "A completed authoring call returns the model and the draft id; there is no endpoint that lists drafts afterwards.",
    ],
  };
}

/**
 * AI-03 — review queue. The AI module exposes no suggestion endpoint at all, so
 * this screen shows real usage counters and an explicit empty queue with the
 * reason. No synthetic suggestion is ever seeded.
 */
function mapReview(
  usageEnvelope: Awaited<ReturnType<typeof aiApi.usage>>,
  session: Parameters<typeof mapLearningScope>[1],
  membership: Parameters<typeof mapLearningScope>[2],
): ScreenPayloads["AI-03"] {
  const { usage } = usageEnvelope;
  return {
    scope: mapLearningScope(usageEnvelope.scope, session, membership),
    suggestions: [],
    counts: { pending: 0, accepted: 0, rejected: 0 },
    policy:
      "A suggestion never applies itself. The AI API does not expose a suggestion queue or a decision endpoint, so no decision can be recorded from this screen.",
    decisionDisabledReason:
      "The AI API has no suggestion queue or decision endpoint, so accept and reject stay disabled.",
    notices: [
      {
        id: "ai-review-queue-unavailable",
        tone: "warning",
        title: "Review queue is not exposed by the API",
        description:
          "The AI module implements no suggestion resource. This screen shows the usage numbers it can read instead of inventing a queue.",
      },
    ],
    notes: [
      `${usage.refused} answer(s) were refused by the tutor this period (server usage).`,
      "Accepting or rejecting here can never change a grade, a bill or a permission.",
    ],
  };
}

export const loaders: ScreenLoaderMap = {
  "AI-04": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to load AI settings.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const [policyEnvelope, usageEnvelope] = await Promise.all([
        read(() => aiApi.policy(membership.slug), "The tenant AI policy could not be loaded."),
        read(() => aiApi.usage(membership.slug), "The tenant AI usage could not be loaded."),
      ]);
      return mapSettings(policyEnvelope, usageEnvelope, session, membership);
    }, "AI settings could not be loaded."),

  "AI-01": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to use the AI tutor.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const usageEnvelope = await read(
        () => aiApi.usage(membership.slug),
        "The tenant AI usage could not be loaded.",
      );
      let course: TutorCourse | null = null;
      let courseError = "";
      try {
        course = await resolveTutorCourse(membership.slug);
      } catch (error) {
        // The tutor screen still renders without a course; it says why the
        // composer is disabled instead of failing the whole page.
        courseError =
          error instanceof PortError
            ? error.message
            : "The enrolled courses for this account could not be read.";
      }
      return mapTutor(usageEnvelope, course, courseError, session, membership);
    }, "The AI tutor could not be loaded."),

  "AI-02": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to use AI authoring.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const usageEnvelope = await read(
        () => aiApi.usage(membership.slug),
        "The tenant AI usage could not be loaded.",
      );
      return mapAuthoring(usageEnvelope, session, membership);
    }, "AI authoring could not be loaded."),

  "AI-03": (query) =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to review AI suggestions.", { retryable: false });
      }
      const membership = pickMembership(session, query?.tenantSlug);
      const usageEnvelope = await read(
        () => aiApi.usage(membership.slug),
        "The tenant AI usage could not be loaded.",
      );
      return mapReview(usageEnvelope, session, membership);
    }, "The AI review queue could not be loaded."),
};

/** Resolve session + workspace for a write; returns the reason when it cannot. */
async function workspace(): Promise<{ slug: string } | { blocked: LearningMutationResult }> {
  const session = await getSession();
  if (!session) {
    return { blocked: { status: "blocked", message: "Your session expired; sign in again." } };
  }
  const membership = pickMembership(session);
  return { slug: membership.slug };
}

export const actions: Partial<ActionPort> = {
  /**
   * POST /ai/tutor. The answer is rendered only from the server response. A 503
   * (no provider configured) comes back as `blocked` with the server's reason.
   */
  sendTutorMessage: async (input) => {
    try {
      const resolved = await workspace();
      if ("blocked" in resolved) return resolved.blocked;
      const question = input.message.trim();
      if (question.length === 0) {
        return { status: "validation_error", message: "Write a question before sending.", fields: ["message"] };
      }
      const course = await resolveTutorCourse(resolved.slug);
      if (!course) {
        return {
          status: "blocked",
          message: "No enrolled course was found, so the tutor has nothing authorized to answer from.",
        };
      }
      const envelope = await aiApi.tutor(resolved.slug, { courseId: course.courseId, question });
      const answer = envelope.answer;
      const sources = answer.citations
        .map((citation) => citation.sourceTitle || citation.sourceLocator)
        .filter(Boolean);
      const suffix = sources.length > 0 ? ` Sources: ${sources.join(", ")}.` : "";
      if (answer.refused) {
        // A refusal is a real server answer, not a failure: return its own text
        // and leave the composer enabled so the learner can ask again.
        return { status: "recorded", message: `The tutor declined to answer: ${answer.text}` };
      }
      return {
        status: "recorded",
        message: `${answer.text}${suffix}`,
      };
    } catch (error) {
      return writeFailure(error, "Your session expired; sign in again.", "The question could not be sent.");
    }
  },

  /** The tutor call is a single request; there is no streaming job to stop. */
  stopTutorMessage: async () => {
    const resolved = await workspace();
    if ("blocked" in resolved) return resolved.blocked;
    return {
      status: "blocked",
      message: "The tutor answers in one request and the API exposes no cancellation endpoint, so there is nothing to stop.",
    };
  },

  /**
   * POST /ai/authoring/courses or /questions. A draft id comes back; publishing
   * stays in the owning module. A 503 reports the missing provider honestly.
   */
  runAuthoringJob: async (input) => {
    try {
      const resolved = await workspace();
      if ("blocked" in resolved) return resolved.blocked;
      const brief = input.prompt.trim();
      if (brief.length === 0) {
        return {
          status: "validation_error",
          message: "Describe the draft you want before running the job.",
          fields: ["prompt"],
        };
      }
      // The API has exactly two authoring endpoints (course, question). There is
      // no rubric draft endpoint, so a rubric request is refused rather than
      // written as a course draft with a misleading shape.
      if (input.kind === "rubric") {
        return {
          status: "blocked",
          message:
            "The AI API has course and question draft endpoints only; there is no rubric draft endpoint, so nothing was generated.",
        };
      }
      const envelope =
        input.kind === "question"
          ? await aiApi.authorQuestion(resolved.slug, { brief })
          : await aiApi.authorCourse(resolved.slug, { brief });
      const { draft } = envelope;
      const remaining = draft.remaining === null ? "unknown remaining" : `${draft.remaining} remaining`;
      return {
        status: "recorded",
        message: `${humanize(draft.status)} ${draft.id} created with model ${draft.model} (${remaining}). Nothing was published.`,
      };
    } catch (error) {
      return writeFailure(error, "Your session expired; sign in again.", "The authoring job could not be run.");
    }
  },

  /** No insert endpoint exists; nothing is ever written into a course here. */
  insertDraft: async () => {
    const resolved = await workspace();
    if ("blocked" in resolved) return resolved.blocked;
    return {
      status: "blocked",
      message: "The AI API has no insert endpoint; a draft stays a draft and no course content was changed.",
    };
  },

  /** No suggestion endpoint exists; no decision can be recorded. */
  decideSuggestion: async () => {
    const resolved = await workspace();
    if ("blocked" in resolved) return resolved.blocked;
    return {
      status: "blocked",
      message: "The AI API exposes no suggestion queue or decision endpoint, so no decision was recorded.",
    };
  },

  /**
   * Selecting the model vendor is a G1 decision. There is no provider endpoint,
   * so this stays disabled with an honest reason.
   */
  updateAIProvider: async () => {
    const resolved = await workspace();
    if ("blocked" in resolved) return resolved.blocked;
    return {
      status: "blocked",
      message: "Selecting the AI model provider is a G1 decision and the API exposes no provider endpoint, so nothing was changed.",
    };
  },

  /**
   * PUT /ai/policy replaces the whole policy, so the current policy is read
   * first and only `retentionDays` is changed. Go validates 1..3650.
   */
  updateAIRetention: async (input) => {
    try {
      const resolved = await workspace();
      if ("blocked" in resolved) return resolved.blocked;
      if (!Number.isInteger(input.days) || input.days < 1 || input.days > 3650) {
        return {
          status: "validation_error",
          message: "Retention must be a whole number of days between 1 and 3650.",
          fields: ["days"],
        };
      }
      const current = await read(
        () => aiApi.policy(resolved.slug),
        "The tenant AI policy could not be loaded.",
      );
      const saved = await aiApi.updatePolicy(resolved.slug, {
        enabled: current.policy.enabled,
        allowedModels: current.policy.allowedModels,
        defaultModel: current.policy.defaultModel,
        retentionDays: input.days,
        tutorInstructions: current.policy.tutorInstructions,
        authoringInstructions: current.policy.authoringInstructions,
      });
      return {
        status: "saved",
        message: `Retention is now ${saved.policy.retentionDays} days. Existing conversations are not deleted by this call.`,
      };
    } catch (error) {
      return writeFailure(error, "Your session expired; sign in again.", "Retention could not be saved.");
    }
  },

  /** No consent endpoint exists in the AI module. */
  updateAIConsent: async () => {
    const resolved = await workspace();
    if ("blocked" in resolved) return resolved.blocked;
    return {
      status: "blocked",
      message: "The AI API exposes no consent endpoint, so consent was neither read nor changed.",
    };
  },
};
