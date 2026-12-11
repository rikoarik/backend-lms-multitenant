import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * Live adapter tests for the AI module (AI-01..04 + 8 actions).
 *
 * They import the *live* modules directly (never the demo runtime) and stub
 * `fetch` with payloads copied from `internal/ai/transport/http/handler.go`.
 * Each screen proves:
 *  1. the adapter calls a documented API path;
 *  2. the mapped view model carries the server's values;
 *  3. a field the API did not send is rendered as `—` or an honest note;
 *  4. no session fails closed and a 403 becomes `denied`.
 * The two provider tests prove the honest provider-absent path: a 503 is
 * reported as-is, never replaced by a generated answer.
 */

const TOKEN = "test-token";

interface Route {
  match: (path: string) => boolean;
  method?: string;
  body: unknown;
  status?: number;
  /** When true the body is sent verbatim (error envelopes), not wrapped in `data`. */
  raw?: boolean;
}

interface Call {
  method: string;
  path: string;
  body: unknown;
}

function stubApi(routes: Route[]): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const path = url.pathname;
    const method = (init?.method ?? "GET").toUpperCase();
    const body = init?.body ? (JSON.parse(String(init.body)) as unknown) : undefined;
    calls.push({ method, path, body });
    const route = routes.find(
      (candidate) => candidate.match(path) && (!candidate.method || candidate.method === method),
    );
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), {
        status: 404,
      });
    }
    const payload = route.raw ? route.body : { data: route.body };
    return new Response(JSON.stringify(payload), { status: route.status ?? 200 });
  });
  return calls;
}

const ME = {
  user: { id: "u1", email: "owner@school.test", displayName: "Sari Wulandari", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

const WORKSPACES = {
  memberships: [
    {
      tenantId: "t1",
      tenantName: "SMA Nusantara",
      slug: "sma-nusantara",
      preset: "school",
      lifecycle: "active",
      planName: "Growth",
      role: "owner",
      modes: ["manage", "teach", "learn"],
      modules: ["school", "AI"],
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
  invitations: [],
  canCreate: true,
};

const BRANCHES = {
  tenantSlug: "sma-nusantara",
  branches: [{ id: "b1", code: "MAIN", name: "Main Campus", status: "active", timeZone: "Asia/Jakarta", address: "" }],
};

const SCOPE = {
  tenantName: "SMA Nusantara",
  slug: "sma-nusantara",
  preset: "school",
  lifecycle: "active",
  role: "owner",
};

/** GET /ai/usage — exact `usageDTO` from the Go handler. */
const USAGE = {
  periodStart: "2026-12-01T00:00:00Z",
  periodEnd: "2027-01-01T00:00:00Z",
  limit: 100,
  used: 12,
  remaining: 88,
  byFeature: { tutor: 10, course_draft: 2 },
  refused: 2,
  retentionDays: 45,
  policyEnabled: true,
};

/** GET /ai/policy — exact `policyDTO` from the Go handler. */
const POLICY = {
  enabled: true,
  allowedModels: [],
  defaultModel: "",
  retentionDays: 45,
  tutorInstructions: "",
  authoringInstructions: "",
  updatedAt: "",
};

const MY_LEARNING = {
  scope: SCOPE,
  enrollments: [
    {
      id: "e1",
      offeringId: "off1",
      learnerEmail: "dimas@school.test",
      learnerName: "Dimas Aryo",
      state: "enrolled",
      waitlistPosition: null,
      createdAt: "2026-11-01T00:00:00Z",
      updatedAt: "2026-11-01T00:00:00Z",
    },
  ],
  offerings: [
    {
      id: "off1",
      courseId: "3f1c2b7e-1111-4a2b-9c3d-000000000001",
      courseTitle: "Algebra foundations",
      mode: "self_paced",
      cohort: null,
      startAt: null,
      endAt: null,
      timezone: "Asia/Jakarta",
      capacity: 30,
      enrolled: 12,
      seatsLeft: 18,
      status: "active",
      enrollmentPolicy: "open",
      access: "included",
      accessDuration: "unlimited",
      createdAt: "2026-11-01T00:00:00Z",
      updatedAt: "2026-11-01T00:00:00Z",
    },
  ],
  discovery: [],
};

function sessionRoutes(extra: Route[] = []): Route[] {
  return [
    { match: (path) => path.endsWith("/auth/me"), body: ME },
    { match: (path) => path.endsWith("/account/workspaces"), body: WORKSPACES },
    { match: (path) => path.includes("/branches"), body: BRANCHES },
    ...extra,
  ];
}

const usageRoute = (usage: unknown = USAGE): Route => ({
  match: (path) => path.endsWith("/ai/usage"),
  body: { scope: SCOPE, usage },
});

const policyRoute = (policy: unknown = POLICY): Route => ({
  match: (path) => path.endsWith("/ai/policy"),
  method: "GET",
  body: { scope: SCOPE, policy },
});

const learningRoute = (): Route => ({
  match: (path) => path.endsWith("/learning/my-learning"),
  body: MY_LEARNING,
});

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("AI-04 live loader — tenant AI settings", () => {
  it("calls the documented policy and usage paths and maps server values", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        policyRoute({
          ...POLICY,
          allowedModels: ["model-a", "model-b"],
          defaultModel: "model-a",
          retentionDays: 45,
        }),
        usageRoute(),
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/ai");
    const payload = await loaders["AI-04"]!();

    expect(calls.some((call) => call.path.endsWith("/tenants/sma-nusantara/ai/policy"))).toBe(true);
    expect(calls.some((call) => call.path.endsWith("/tenants/sma-nusantara/ai/usage"))).toBe(true);
    expect(payload.scope.slug).toBe("sma-nusantara");
    expect(payload.scope.roleLabel).toBe("Owner");
    expect(payload.retention.days).toBe(45);
    expect(payload.quota.used).toBe(12);
    expect(payload.quota.limit).toBe(100);
    expect(payload.quota.remainingLabel).toBe("88 of 100 left this period");
    expect(payload.quota.resetsAt).toBe("2027-01-01");
    // Allowlisted models are shown, but a provider connection is never claimed.
    expect(payload.providers.map((provider) => provider.name)).toEqual(["model-a", "model-b"]);
    expect(payload.providers.every((provider) => provider.state === "missing")).toBe(true);
    expect(payload.providers.every((provider) => provider.stateLabel.includes("not verified"))).toBe(true);
    // No consent record is exposed: the screen says so and never claims consent.
    expect(payload.consent.granted).toBe(false);
    expect(payload.consent.note).toContain("no AI consent record");
    expect(payload.verifyDisabledReason).toContain("G1");
  });

  it("renders a missing field as a dash instead of inventing one", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        policyRoute({ ...POLICY, allowedModels: [] }),
        // No published cap and no periodEnd in the payload.
        usageRoute({
          ...USAGE,
          periodEnd: "",
          limit: null,
          remaining: null,
        }),
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/ai");
    const payload = await loaders["AI-04"]!();

    // periodEnd was not sent, so the resets line is an honest dash.
    expect(payload.quota.resetsAt).toBe("—");
    // limit === null is never shown as a real cap of zero.
    expect(payload.quota.remainingLabel).toContain("No AI message limit is published");
    // No allowlist: an explicit "not configured" row, not a fake provider.
    expect(payload.providers).toHaveLength(1);
    expect(payload.providers[0]).toMatchObject({ state: "missing", stateLabel: "Not configured" });
  });

  it("fails closed without a session instead of returning a fixture", async () => {
    stubApi(sessionRoutes([policyRoute(), usageRoute()]));
    const { loaders } = await import("@/lib/api/live/modules/ai");

    await expect(loaders["AI-04"]!()).rejects.toMatchObject({ code: "unavailable" });
  });

  it("surfaces a server denial as a typed denied error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/ai/policy"),
          method: "GET",
          body: { error: { code: "denied", message: "AI policy requires a tenant administrator grant" } },
          status: 403,
          raw: true,
        },
        usageRoute(),
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/ai");
    await expect(loaders["AI-04"]!()).rejects.toMatchObject({ code: "denied" });
  });

  it("reports an unconfigured AI service as unavailable, not as a generic error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        policyRoute(),
        {
          match: (path) => path.endsWith("/ai/usage"),
          body: { error: { code: "unavailable", message: "the AI usage catalog is not configured" } },
          status: 503,
          raw: true,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/ai");
    await expect(loaders["AI-04"]!()).rejects.toMatchObject({
      code: "unavailable",
      message: "the AI usage catalog is not configured",
    });
  });
});

describe("AI-01 live loader — contextual tutor", () => {
  it("maps usage and the enrolled course, and invents no conversation", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([usageRoute(), learningRoute()]));

    const { loaders } = await import("@/lib/api/live/modules/ai");
    const payload = await loaders["AI-01"]!();

    expect(calls.some((call) => call.path.endsWith("/ai/usage"))).toBe(true);
    expect(calls.some((call) => call.path.endsWith("/learning/my-learning"))).toBe(true);
    // The policy read is admin-only; the tutor screen must not call it.
    expect(calls.some((call) => call.path.endsWith("/ai/policy"))).toBe(false);
    expect(payload.contextLabel).toBe("Algebra foundations");
    // No history endpoint and no source-list endpoint: both stay empty.
    expect(payload.messages).toEqual([]);
    expect(payload.sources).toEqual([]);
    expect(payload.composerDisabledReason).toBeUndefined();
    expect(payload.quota.remainingLabel).toBe("88 of 100 left this period");
    expect(payload.policy).toContain("grounded in authorized course content");
  });

  it("disables the composer with an honest reason when no cap is published", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([usageRoute({ ...USAGE, limit: null, remaining: null }), learningRoute()]),
    );

    const { loaders } = await import("@/lib/api/live/modules/ai");
    const payload = await loaders["AI-01"]!();

    expect(payload.composerDisabledReason).toContain("No AI message limit is published");
  });

  it("disables the composer when the policy is off or the cap is reached", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([usageRoute({ ...USAGE, remaining: 0 }), learningRoute()]));
    const { loaders } = await import("@/lib/api/live/modules/ai");
    expect((await loaders["AI-01"]!()).composerDisabledReason).toContain("cap for this period");

    vi.unstubAllGlobals();
    vi.resetModules();
    stubApi(sessionRoutes([usageRoute({ ...USAGE, policyEnabled: false }), learningRoute()]));
    const again = await import("@/lib/api/live/modules/ai");
    expect((await again.loaders["AI-01"]!()).composerDisabledReason).toContain("disabled by the tenant AI policy");
  });

  it("keeps the page loadable when the learner has no enrolled course", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        usageRoute(),
        { match: (path) => path.endsWith("/learning/my-learning"), body: { scope: SCOPE, enrollments: [], offerings: [], discovery: [] } },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/ai");
    const payload = await loaders["AI-01"]!();

    expect(payload.contextLabel).toBe("No course context");
    expect(payload.composerDisabledReason).toContain("No enrolled course");
  });

  it("fails closed without a session", async () => {
    stubApi(sessionRoutes([usageRoute(), learningRoute()]));
    const { loaders } = await import("@/lib/api/live/modules/ai");
    await expect(loaders["AI-01"]!()).rejects.toMatchObject({ code: "unavailable" });
  });
});

describe("AI-02 live loader — authoring", () => {
  it("shows an idle job and no drafts because the API exposes neither", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([usageRoute()]));

    const { loaders } = await import("@/lib/api/live/modules/ai");
    const payload = await loaders["AI-02"]!();

    expect(payload.job.state).toBe("idle");
    expect(payload.drafts).toEqual([]);
    expect(payload.preview).toBeNull();
    expect(payload.quota.used).toBe(12);
    expect(payload.insertDisabledReason).toContain("no read or insert endpoint");
  });
});

describe("AI-03 live loader — review queue", () => {
  it("reports the missing queue instead of seeding suggestions", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([usageRoute()]));

    const { loaders } = await import("@/lib/api/live/modules/ai");
    const payload = await loaders["AI-03"]!();

    expect(payload.suggestions).toEqual([]);
    expect(payload.counts).toEqual({ pending: 0, accepted: 0, rejected: 0 });
    expect(payload.decisionDisabledReason).toContain("no suggestion queue");
    expect(payload.notices[0]?.title).toContain("not exposed");
    // Real usage counter, read from the server.
    expect(payload.notes[0]).toContain("2 answer(s) were refused");
  });
});

describe("AI actions", () => {
  it("sendTutorMessage posts to /ai/tutor and returns only the server answer", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        learningRoute(),
        {
          match: (path) => path.endsWith("/ai/tutor"),
          method: "POST",
          body: {
            scope: SCOPE,
            answer: {
              text: "A grounded answer from the server.",
              refused: false,
              model: "model-a",
              usageEventId: "5c1f2b7e-1111-4a2b-9c3d-000000000009",
              citations: [{ chunkRef: "ch1", sourceTitle: "Lesson 2", sourceLocator: "p.4", quote: "quote" }],
              remaining: 87,
            },
          },
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.sendTutorMessage!({ message: "Why does it balance?" });

    const post = calls.find((call) => call.method === "POST" && call.path.endsWith("/ai/tutor"));
    expect(post).toBeDefined();
    expect((post?.body as { courseId: string }).courseId).toBe("3f1c2b7e-1111-4a2b-9c3d-000000000001");
    expect(result).toMatchObject({ status: "recorded" });
    expect("message" in result && result.message).toContain("A grounded answer from the server.");
    expect("message" in result && result.message).toContain("Lesson 2");
  });

  it("sendTutorMessage reports a missing provider instead of fabricating a reply", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        learningRoute(),
        {
          match: (path) => path.endsWith("/ai/tutor"),
          method: "POST",
          body: {
            error: { code: "unavailable", message: "no AI model provider is configured", retryable: true },
          },
          status: 503,
          raw: true,
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.sendTutorMessage!({ message: "Explain the balance model." });

    expect(result.status).toBe("blocked");
    expect("message" in result && result.message).toBe("no AI model provider is configured");
    // Nothing that looks like an answer was produced locally.
    expect(JSON.stringify(result)).not.toMatch(/grounded answer|balance model is|synthetic/i);
  });

  it("sendTutorMessage returns a server refusal verbatim and keeps it honest", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        learningRoute(),
        {
          match: (path) => path.endsWith("/ai/tutor"),
          method: "POST",
          body: {
            scope: SCOPE,
            answer: {
              text: "No authorized course source covers this question, so I cannot give a grounded answer.",
              refused: true,
              model: "model-a",
              usageEventId: "5c1f2b7e-1111-4a2b-9c3d-000000000009",
              citations: [],
              remaining: 88,
            },
          },
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.sendTutorMessage!({ message: "Something outside the course" });

    expect(result.status).toBe("recorded");
    expect("message" in result && result.message).toContain("No authorized course source covers this question");
  });

  it("sendTutorMessage validates an empty question before calling the API", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([learningRoute()]));

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.sendTutorMessage!({ message: "   " });

    expect(result.status).toBe("validation_error");
    expect(calls.some((call) => call.path.endsWith("/ai/tutor"))).toBe(false);
  });

  it("runAuthoringJob posts a question draft to the questions endpoint", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/ai/authoring/questions"),
          method: "POST",
          body: {
            scope: SCOPE,
            draft: {
              id: "9a1f2b7e-1111-4a2b-9c3d-00000000000a",
              status: "draft",
              model: "model-a",
              usageEventId: "5c1f2b7e-1111-4a2b-9c3d-000000000009",
              remaining: 87,
            },
          },
          status: 201,
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.runAuthoringJob!({ prompt: "One question on fractions", kind: "question" });

    expect(calls.some((call) => call.method === "POST" && call.path.endsWith("/ai/authoring/questions"))).toBe(true);
    expect(result).toMatchObject({ status: "recorded" });
    expect("message" in result && result.message).toContain("Nothing was published");
  });

  it("runAuthoringJob reports the provider-absent 503 honestly", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (path) => path.endsWith("/ai/authoring/courses"),
          method: "POST",
          body: { error: { code: "unavailable", message: "no AI model provider is configured" } },
          status: 503,
          raw: true,
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.runAuthoringJob!({ prompt: "Draft a lesson on fractions", kind: "lesson" });

    expect(result).toEqual({ status: "blocked", message: "no AI model provider is configured" });
  });

  it("runAuthoringJob refuses a rubric because the API has no rubric endpoint", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([usageRoute()]));

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.runAuthoringJob!({ prompt: "Rubric for the fractions essay", kind: "rubric" });

    expect(result).toMatchObject({ status: "blocked" });
    expect("message" in result && result.message).toContain("no rubric draft endpoint");
    expect(calls.some((call) => call.method === "POST")).toBe(false);
  });

  it("actions without an endpoint stay blocked and never write", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([policyRoute()]));

    const { actions } = await import("@/lib/api/live/modules/ai");
    const insert = await actions.insertDraft!({ draftId: "d1" });
    const decide = await actions.decideSuggestion!({ suggestionId: "s1", decision: "accept", reason: "" });
    const provider = await actions.updateAIProvider!({ providerId: "prov", enabled: false });
    const consent = await actions.updateAIConsent!({ granted: true });
    const stop = await actions.stopTutorMessage!({ messageId: "m1" });

    for (const result of [insert, decide, provider, consent, stop]) {
      expect(result.status).toBe("blocked");
    }
    expect(provider.message).toContain("G1");
    expect(consent.message).toContain("no consent endpoint");
    // None of these invented a private endpoint.
    expect(
      calls.some((call) => /\/(insert|suggestions?|provider|consent|cancel)/.test(call.path)),
    ).toBe(false);
  });

  it("updateAIRetention writes just the new days without replaying the policy", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi([
      { match: (path) => path.endsWith("/auth/me"), body: { ...ME, workspace: { ...ME.workspace, activeTenantId: "t2" } } },
      { match: (path) => path.endsWith("/account/workspaces"), body: {
        ...WORKSPACES,
        memberships: [...WORKSPACES.memberships, { ...WORKSPACES.memberships[0], tenantId: "t2", slug: "other-workspace" }],
      } },
      ...sessionRoutes([
        {
          match: (path) => path.endsWith("/ai/policy"),
          method: "PATCH",
          body: {
            scope: SCOPE,
            policy: { ...POLICY, allowedModels: ["model-a"], defaultModel: "model-a", retentionDays: 14 },
          },
        },
      ]),
    ]);

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.updateAIRetention!({ days: 14, tenantSlug: SCOPE.slug });

    expect(result).toMatchObject({ status: "saved" });
    const policyCalls = calls.filter((call) => call.path.endsWith("/ai/policy"));
    expect(policyCalls).toHaveLength(1);
    expect(policyCalls[0]).toMatchObject({
      path: expect.stringMatching(`/tenants/${SCOPE.slug}/ai/policy$`),
      method: "PATCH",
      body: { retentionDays: 14 },
    });
    expect(policyCalls[0]?.body).toEqual({ retentionDays: 14 });
  });

  it("updateAIRetention rejects an out-of-contract value before writing", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([policyRoute()]));

    const { actions } = await import("@/lib/api/live/modules/ai");
    const result = await actions.updateAIRetention!({ days: 0 });

    expect(result).toMatchObject({ status: "validation_error", fields: ["days"] });
    expect(calls.some((call) => call.path.endsWith("/ai/policy"))).toBe(false);
  });

  it("actions fail closed without a session", async () => {
    stubApi(sessionRoutes([learningRoute()]));
    const { actions } = await import("@/lib/api/live/modules/ai");

    const result = await actions.sendTutorMessage!({ message: "Anything" });
    expect(result).toEqual({ status: "blocked", message: "Your session expired; sign in again." });
  });
});
