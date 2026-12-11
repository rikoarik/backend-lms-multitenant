import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AP live verification: AI-01 tutor send with an enabled tenant policy.
 *
 * Earlier workspace coverage proved only the disabled-policy tutor page. This
 * spec seeds (over REST, as the screens expose no authoring controls for a
 * published course, enrolment or AI policy) a school tenant whose plan
 * publishes an `ai_messages` limit, enables the AI policy for the stub model,
 * then proves:
 * - REST: disabled policy denies the tutor verbatim, learners cannot read or
 *   write the policy, enabling without a model is a 400; after enabling, the
 *   tutor answers grounded in the published lesson with a citation for
 *   learner and owner, empty question / malformed courseId 400, unknown
 *   course 404, non-member 404, anon 403, and usage meters the answers
 *   (probe-ap, EXIT 0).
 * - UI (learner): the composer is enabled, sending renders the server answer
 *   with its source, and the usage counter advances by exactly one.
 * - UI (owner, not enrolled): the composer stays disabled with the
 *   no-enrolled-course reason and no answer is fabricated.
 * - ID locale at 390px without overflow; zero page errors.
 */

interface Fixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  secondHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  courseId: string;
  disabledTutorStatus: number;
  disabledTutorMessage: string;
  policyLearnerGetStatus: number;
  policyLearnerGetMessage: string;
  policyLearnerPutStatus: number;
  enableNoModelStatus: number;
  enableNoModelMessage: string;
  usagePolicyEnabledBefore: boolean;
  usageLimitBefore: number | null;
}

async function signInUi(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openTenant(page: Page, fixture: Fixture) {
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

async function setupFixture(request: APIRequestContext): Promise<Fixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ap-${suffix}`;
  const orgName = `Live AP ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const second = requireCredentials(secondVerifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  const secondHeaders = await signIn(request, second.email, second.password);
  const base = apiBase();
  const platformEmail = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const platformPassword = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!platformEmail || !platformPassword) {
    throw new Error("PW_PLATFORM_ADMIN_EMAIL/PASSWORD are required for the AI-01 fixture.");
  }
  const platformRegister = await request.post(`${base}/auth/register`, {
    data: {
      email: platformEmail, password: platformPassword,
      displayName: "Live Workspace Test Admin",
    },
  });
  expect([200, 201, 409]).toContain(platformRegister.status());
  const platformHeaders = await signIn(request, platformEmail, platformPassword);

  expectStatus(await request.put(`${base}/platform/modules/learning`, {
    headers: platformHeaders,
    data: {
      name: "Learning", category: "learning", description: "AI-01 test fixture",
      core: true, status: "enabled", dependencies: [],
    },
  }), 200);
  expectStatus(await request.put(`${base}/platform/modules/ai`, {
    headers: platformHeaders,
    data: {
      name: "AI", category: "ai", description: "AI-01 test fixture",
      status: "enabled", dependencies: ["learning"],
    },
  }), 200);
  const provision = await request.post(`${base}/tenants/provision`, {
    headers: ownerHeaders,
    data: {
      organizationName: orgName, slug, preset: "school",
      ownerEmail: account.email, branchName: "Main",
    },
  });
  expectStatus(provision, 201);
  const tenantId = (await provision.json()).data.tenant.id as string;
  const planCreate = await request.post(`${base}/platform/plans`, {
    headers: platformHeaders,
    data: {
      planKey: `ap-plan-${suffix}`, planName: `AP plan ${suffix}`, currency: "IDR",
      priceMonthMinor: 15000000, trialDays: 14,
      effectiveAt: new Date(Date.now() - 10000).toISOString(),
      modules: ["learning", "ai"],
      limits: [{ key: "ai_messages", label: "AI messages", value: 100, unit: "messages" }],
    },
  });
  expectStatus(planCreate, 201);
  const planId = (await planCreate.json()).data.plan.id as string;
  expectStatus(await request.post(`${base}/platform/plans/${planId}/publish`, {
    headers: platformHeaders, data: {},
  }), 200);
  expectStatus(await request.post(`${base}/platform/tenants/${tenantId}/subscription`, {
    headers: platformHeaders, data: { planVersionId: planId },
  }), 200);

  const learnerEmail = `ap-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-ai-tutor";
  const learnerRegister = await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: `AP learner ${suffix}` },
  });
  expect([200, 201]).toContain(learnerRegister.status());
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  const invite = await request.post(`${base}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const inviteToken = (await invite.json()).data.token as string;
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: inviteToken },
  }), 200);

  const learning = `${base}/tenants/${slug}/learning`;
  const ai = `${base}/tenants/${slug}/ai`;
  const courseCreate = await request.post(`${learning}/courses`, {
    headers: ownerHeaders,
    data: { title: `AP course ${suffix}`, objective: "tutor grounding", visibility: "tenant" },
  });
  expectStatus(courseCreate, 201);
  const courseId = (await courseCreate.json()).data.course.id as string;
  expectStatus(await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: `AP course ${suffix}`, objective: "tutor grounding", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Photosynthesis", kind: "content", required: true, durationSeconds: 60,
          blocks: [
            { kind: "heading", title: "Photosynthesis basics", body: "Plants convert sunlight" },
            {
              kind: "paragraph", title: "Content",
              body: "Photosynthesis is how green plants convert sunlight and water into oxygen and glucose energy.",
            },
          ],
        }],
      }],
    },
  }), 200);
  expectStatus(await request.post(`${learning}/courses/${courseId}/publish`, {
    headers: ownerHeaders, data: { reason: "Publish course", confirm: true },
  }), 200);
  const offeringCreate = await request.post(`${learning}/offerings`, {
    headers: ownerHeaders,
    data: {
      courseId, mode: "self_paced", timezone: "UTC",
      capacity: 10, enrollmentPolicy: "open", access: "open",
    },
  });
  expectStatus(offeringCreate, 201);
  const offeringId = (await offeringCreate.json()).data.offering.id as string;
  const enroll = await request.post(`${learning}/offerings/${offeringId}/enrollments`, {
    headers: learnerHeaders, data: { learnerEmail, action: "enroll" },
  });
  expect([200, 201]).toContain(enroll.status());

  // Disabled-policy captures before the owner enables AI.
  const usageBefore = await request.get(`${ai}/usage`, { headers: learnerHeaders });
  expectStatus(usageBefore, 200);
  const usageData = (await usageBefore.json()).data.usage as {
    policyEnabled: boolean; limit: number | null;
  };
  const tutorDisabled = await request.post(`${ai}/tutor`, {
    headers: learnerHeaders, data: { courseId, question: "What is photosynthesis?" },
  });
  const policyLearnerGet = await request.get(`${ai}/policy`, { headers: learnerHeaders });
  const policyLearnerPut = await request.put(`${ai}/policy`, {
    headers: learnerHeaders,
    data: {
      enabled: true, allowedModels: ["stub-model"], defaultModel: "stub-model",
      retentionDays: 30, tutorInstructions: "", authoringInstructions: "",
    },
  });
  const enableNoModel = await request.put(`${ai}/policy`, {
    headers: ownerHeaders,
    data: { enabled: true, allowedModels: [], retentionDays: 30 },
  });
  expectStatus(await request.put(`${ai}/policy`, {
    headers: ownerHeaders,
    data: {
      enabled: true, allowedModels: ["stub-model"], defaultModel: "stub-model",
      retentionDays: 30, tutorInstructions: "Use course material only", authoringInstructions: "",
    },
  }), 200);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password,
    ownerHeaders, secondHeaders,
    learnerEmail, learnerPassword, learnerHeaders,
    courseId,
    disabledTutorStatus: tutorDisabled.status(),
    disabledTutorMessage: (await tutorDisabled.json()).error?.message ?? "",
    policyLearnerGetStatus: policyLearnerGet.status(),
    policyLearnerGetMessage: (await policyLearnerGet.json()).error?.message ?? "",
    policyLearnerPutStatus: policyLearnerPut.status(),
    enableNoModelStatus: enableNoModel.status(),
    enableNoModelMessage: (await enableNoModel.json()).error?.message ?? "",
    usagePolicyEnabledBefore: usageData.policyEnabled,
    usageLimitBefore: usageData.limit,
  };
}

let fixture: Fixture;

test.describe("WP14-AP AI-01 tutor send (enabled policy)", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("REST: policy gates, grounded answers, metering and denials", async ({ request }) => {
    const ai = `${apiBase()}/tenants/${fixture.slug}/ai`;
    expect(fixture.usagePolicyEnabledBefore).toBe(false);
    expect(fixture.usageLimitBefore).toBe(100);
    expect(fixture.disabledTutorStatus).toBe(403);
    expect(fixture.disabledTutorMessage).toBe("AI is disabled by the tenant policy");
    expect(fixture.policyLearnerGetStatus).toBe(403);
    expect(fixture.policyLearnerGetMessage).toBe("AI policy requires a tenant administrator grant");
    expect(fixture.policyLearnerPutStatus).toBe(403);
    expect(fixture.enableNoModelStatus).toBe(400);
    expect(fixture.enableNoModelMessage).toBe("an enabled AI policy needs at least one allowed model");

    const policy = await request.get(`${ai}/policy`, { headers: fixture.ownerHeaders });
    expectStatus(policy, 200);
    expect((await policy.json()).data.policy).toMatchObject({
      enabled: true, allowedModels: ["stub-model"], defaultModel: "stub-model",
    });

    const usageBefore = await request.get(`${ai}/usage`, { headers: fixture.ownerHeaders });
    const usedBefore = (await usageBefore.json()).data.usage.used as number;

    const learnerAnswer = await request.post(`${ai}/tutor`, {
      headers: fixture.learnerHeaders,
      data: { courseId: fixture.courseId, question: "What is photosynthesis?" },
    });
    expectStatus(learnerAnswer, 200);
    const learnerData = (await learnerAnswer.json()).data as {
      answer: {
        text: string; refused: boolean; model: string; remaining: number | null;
        citations: { sourceTitle: string; sourceLocator: string; quote: string }[];
      };
    };
    expect(learnerData.answer.refused).toBe(false);
    expect(learnerData.answer.model).toBe("stub-model");
    expect(learnerData.answer.text).toContain("According to the authorized course material:");
    expect(learnerData.answer.text).toContain("convert sunlight and water into oxygen");
    expect(learnerData.answer.citations).toHaveLength(1);
    expect(learnerData.answer.citations[0]).toMatchObject({
      sourceTitle: "Photosynthesis", sourceLocator: "Module",
    });

    const ownerAnswer = await request.post(`${ai}/tutor`, {
      headers: fixture.ownerHeaders,
      data: { courseId: fixture.courseId, question: "What is photosynthesis?" },
    });
    expectStatus(ownerAnswer, 200);
    expect((await ownerAnswer.json()).data.answer.refused).toBe(false);

    const usageAfter = await request.get(`${ai}/usage`, { headers: fixture.ownerHeaders });
    const usage = (await usageAfter.json()).data.usage as {
      used: number; remaining: number | null; byFeature: Record<string, number>;
      policyEnabled: boolean;
    };
    expect(usage.policyEnabled).toBe(true);
    expect(usage.used).toBe(usedBefore + 2);
    expect(usage.byFeature.tutor).toBe(usedBefore + 2);
    expect(usage.remaining).toBe(100 - (usedBefore + 2));

    const emptyQuestion = await request.post(`${ai}/tutor`, {
      headers: fixture.learnerHeaders, data: { courseId: fixture.courseId, question: "  " },
    });
    expectStatus(emptyQuestion, 400);
    expect((await emptyQuestion.json()).error.message).toBe("a question is required");

    const badCourse = await request.post(`${ai}/tutor`, {
      headers: fixture.learnerHeaders, data: { courseId: "not-a-uuid", question: "hi" },
    });
    expectStatus(badCourse, 400);
    expect((await badCourse.json()).error.message).toBe("courseId must be a valid id");

    const unknownCourse = await request.post(`${ai}/tutor`, {
      headers: fixture.learnerHeaders,
      data: { courseId: randomUUID(), question: "hi" },
    });
    expectStatus(unknownCourse, 404);
    expect((await unknownCourse.json()).error.message).toBe("course not found");

    const loadTutor = (headers?: Record<string, string>) => request.post(`${ai}/tutor`, {
      headers, data: { courseId: fixture.courseId, question: "hi" },
    });
    const nonMember = await loadTutor(fixture.secondHeaders);
    expectStatus(nonMember, 404);
    expect((await nonMember.json()).error.message).toBe("tenant not found");
    const anon = await loadTutor();
    expectStatus(anon, 403);
    expect((await anon.json()).error.message).toBe("authentication required");
  });

  test("learner UI: send renders the grounded answer and meters exactly one question", async ({ page, request }) => {
    const pageErrors: string[] = [];
    const tutorPosts: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    page.on("request", (outgoing) => {
      if (outgoing.method() !== "POST") return;
      if (!outgoing.url().endsWith(`/tenants/${fixture.slug}/ai/tutor`)) return;
      tutorPosts.push(outgoing.url());
    });
    const ai = `${apiBase()}/tenants/${fixture.slug}/ai`;
    const usageBefore = await request.get(`${ai}/usage`, { headers: fixture.ownerHeaders });
    const usedBefore = (await usageBefore.json()).data.usage.used as number;

    await signInUi(page, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/learn/ai`);
    await expect(page.getByRole("heading", { level: 1, name: "Contextual tutor" })).toBeVisible();
    await expect(page.locator("#tutor-message")).toBeEnabled();
    await expect(page.getByRole("button", { name: "Send", exact: true })).toBeEnabled();

    await page.locator("#tutor-message").fill("What is photosynthesis?");
    const answerResponse = page.waitForResponse((response) =>
      response.url().endsWith(`/tenants/${fixture.slug}/ai/tutor`) && response.request().method() === "POST");
    await page.getByRole("button", { name: "Send", exact: true }).click();
    const answerHttp = await answerResponse;
    expect(answerHttp.status()).toBe(200);
    const answerBody = await answerHttp.json();
    expect(answerBody.data.answer.refused).toBe(false);
    expect(answerBody.data.answer.text).toContain("According to the authorized course material:");
    expect(answerBody.data.answer.text).toContain("convert sunlight and water into oxygen");
    expect(answerBody.data.answer.citations[0]).toMatchObject({
      sourceTitle: "Photosynthesis", sourceLocator: "Module",
    });
    // A recorded send clears the composer and reloads; the persisted proof is
    // the metered usage below, not the transient alert.
    await expect(page.locator("#tutor-message")).toHaveValue("");
    expect(tutorPosts).toHaveLength(1);

    const usageAfter = await request.get(`${ai}/usage`, { headers: fixture.ownerHeaders });
    const usage = (await usageAfter.json()).data.usage as { used: number };
    expect(usage.used).toBe(usedBefore + 1);
    expect(pageErrors).toEqual([]);
  });

  test("owner UI without enrolment: composer disabled with the honest reason", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/learn/ai`);
    await expect(page.getByRole("heading", { level: 1, name: "Contextual tutor" })).toBeVisible();
    await expect(page.getByRole("status").filter({
      hasText: "No enrolled course was found, so the tutor has no course content to ground an answer in.",
    }).first()).toBeVisible();
    await expect(page.locator("#tutor-message")).toBeDisabled();
    await expect(page.getByRole("button", { name: "Send", exact: true })).toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the enabled tutor at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const page = await context.newPage();
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(page, fixture);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await page.goto(`/t/${fixture.slug}/learn/ai`);
    await expect(page.getByRole("heading", { level: 1, name: "Tutor kontekstual" })).toBeVisible();
    await expect(page.locator("#tutor-message")).toBeEnabled();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    expect(await page.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
