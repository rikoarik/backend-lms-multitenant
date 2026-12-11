import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AC live verification: learning records LR-06/09/10 (+ learner LE-07).
 *
 * Proves against the real Go API through the real Next UI:
 * - LR-06: the owner sees the seeded essay + choice questions and pool in the
 *   question bank; CSV import stays disabled with its honest reason. Learner
 *   reads are denied (403 REST + UI error state), non-members 404.
 * - LR-09: the evaluation screen records a per-answer grade (essay 8/10)
 *   through the fixed per-answer contract (POST .../attempts/{id}/grade,
 *   never the old .../submissions/{id}/grade 404), then revises it to 9 only
 *   with a recorded reason (no-reason revision is a 400 validation error).
 * - LR-10: the gradebook publishes the graded score with a release reason;
 *   a revision returns the cell to graded until it is re-published.
 * - LE-07: the learner sees only the pending note before release, then the
 *   released score ("8 / 15", later "9 / 15") with per-question feedback.
 * - ID locale renders the evaluation screen at 390px without overflow.
 */

interface LearningFixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  learnerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerId: string;
  learnerName: string;
  courseId: string;
  essayId: string;
  assessmentId: string;
  attemptId: string;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function makeLearner(
  request: APIRequestContext,
  slug: string,
  ownerHeaders: Record<string, string>,
  displayName: string,
) {
  const email = `ac-learner-${randomUUID().slice(0, 8)}@example.test`;
  const password = "test-password-learning-records";
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName },
  }), 201);
  const headers = await signIn(request, email, password);
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role: "learner" },
  });
  expectStatus(invite, 201);
  const inviteData = await dataOf(invite);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers, data: { token: inviteData.token },
  }), 200);
  const me = await request.get(`${apiBase()}/auth/me`, { headers });
  expectStatus(me, 200);
  const user = (await dataOf(me)).user as { id: string };
  return { email, password, headers, userId: user.id };
}

async function setupFixture(request: APIRequestContext): Promise<LearningFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ac-${suffix}`;
  const orgName = `Live AC ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learning = `${apiBase()}/tenants/${slug}/learning`;

  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });
  const courseRes = await post(`${learning}/courses`, {
    title: `AC course ${suffix}`, objective: "eval subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  expectStatus(await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: `AC course ${suffix}`, objective: "eval subject", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Lesson", kind: "content", required: true, durationSeconds: 60,
          blocks: [{ kind: "paragraph", title: "Content", body: "Read this." }],
        }],
      }],
    },
  }), 200);
  expectStatus(await post(`${learning}/courses/${courseId}/publish`,
    { reason: "Publish course", confirm: true }), 200);
  const offering = await post(`${learning}/offerings`, {
    courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
    enrollmentPolicy: "open", access: "open",
  });
  expectStatus(offering, 201);
  const offeringId = ((await dataOf(offering)).offering as { id: string }).id;

  const learnerName = `AC learner ${suffix}`;
  const learner = await makeLearner(request, slug, ownerHeaders, learnerName);
  expectStatus(await post(`${learning}/offerings/${offeringId}/enrollments`,
    { learnerEmail: learner.email, action: "enroll" }, learner.headers), 201);

  const essay = await post(`${learning}/questions`, {
    courseId, kind: "essay", prompt: "Explain photosynthesis.",
    options: [], correctOptions: [], acceptableAnswers: [], points: 10,
    status: "approved", difficulty: "medium", subject: "Biology",
  });
  expectStatus(essay, 201);
  const essayId = ((await dataOf(essay)).question as { id: string }).id;
  const choice = await post(`${learning}/questions`, {
    courseId, kind: "single_choice", prompt: "Nearest planet?",
    options: [{ id: "a", label: "Venus" }, { id: "b", label: "Mercury" }],
    correctOptions: ["b"], points: 5, status: "approved", difficulty: "easy",
    subject: "Astronomy",
  });
  expectStatus(choice, 201);
  const choiceId = ((await dataOf(choice)).question as { id: string }).id;
  const pool = await post(`${learning}/pools`, {
    courseId, title: "AC pool", questionIds: [essayId, choiceId],
  });
  expectStatus(pool, 201);
  const poolId = ((await dataOf(pool)).pool as { id: string }).id;
  const assessment = await post(`${learning}/assessments`, {
    courseId, poolId, title: "AC assessment", attemptsAllowed: 1,
    timeLimitMinutes: 30, questionCount: 2, randomize: false, passScore: 50,
    release: "manual", allowedResources: [], aiRestriction: "AI disabled",
  });
  expectStatus(assessment, 201);
  const assessmentId = ((await dataOf(assessment)).assessment as { id: string }).id;
  expectStatus(await post(`${learning}/assessments/${assessmentId}/publish`,
    { reason: "Publish assessment", confirm: true }), 200);

  const started = await post(`${learning}/assessments/${assessmentId}/attempts`,
    {}, learner.headers);
  expectStatus(started, 201);
  const attemptId = ((await dataOf(started)).attempt as { id: string }).id;
  expectStatus(await post(`${learning}/attempts/${attemptId}/submit`, {
    answers: [
      { questionId: essayId, value: "Plants convert sunlight into energy." },
      { questionId: choiceId, value: "a" },
    ],
  }, learner.headers), 200);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    learnerHeaders: learner.headers,
    learnerEmail: learner.email, learnerPassword: learner.password,
    learnerId: learner.userId, learnerName,
    courseId, essayId, assessmentId, attemptId,
  };
}

async function gradebookCell(request: APIRequestContext, fixture: LearningFixture) {
  const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
  const response = await request.get(`${learning}/gradebook?courseId=${fixture.courseId}`, {
    headers: fixture.ownerHeaders,
  });
  expectStatus(response, 200);
  const rows = (await dataOf(response)).rows as Array<{
    learnerUserId: string;
    cells: Record<string, { state: string; score?: number }>;
  }>;
  return rows.find((row) => row.learnerUserId === fixture.learnerId)
    ?.cells[fixture.assessmentId];
}

async function evaluationAwarded(request: APIRequestContext, fixture: LearningFixture) {
  const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
  const response = await request.get(
    `${learning}/attempts/${fixture.attemptId}/evaluation`,
    { headers: fixture.ownerHeaders },
  );
  expectStatus(response, 200);
  const answers = (await dataOf(response)).answers as Array<{
    questionId: string; awarded?: number;
  }>;
  return answers.find((answer) => answer.questionId === fixture.essayId)?.awarded;
}

async function signInUi(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openTenant(page: Page, fixture: { slug: string; orgName: string }) {
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

let fixture: LearningFixture;

test.describe("WP14-AC learning records LR-06/09/10", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("LR-06 bank shows seeded questions; learner and non-member denied", async ({
    page, request, browser,
  }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const second = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, second.email, second.password);
    const bankURL = `${learning}/question-bank?courseId=${fixture.courseId}`;
    expectStatus(await request.get(bankURL, { headers: fixture.learnerHeaders }), 403);
    expectStatus(await request.get(bankURL, { headers: secondHeaders }), 404);
    expectStatus(await request.get(
      `${learning}/assessments/${fixture.assessmentId}/evaluation`,
      { headers: fixture.learnerHeaders },
    ), 403);
    expectStatus(await request.get(
      `${learning}/assessments/${fixture.assessmentId}/evaluation`,
      { headers: secondHeaders },
    ), 404);
    expectStatus(await request.get(
      `${learning}/gradebook?courseId=${fixture.courseId}`,
      { headers: fixture.learnerHeaders },
    ), 403);
    expectStatus(await request.get(
      `${learning}/gradebook?courseId=${fixture.courseId}`,
      { headers: secondHeaders },
    ), 404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/learning/question-bank?id=${fixture.courseId}`);
    await expect(page.getByRole("heading", { level: 1, name: "Question bank" })).toBeVisible();
    await expect(page.getByText("Explain photosynthesis.").first()).toBeVisible();
    await expect(page.getByText("Nearest planet?").first()).toBeVisible();
    await expect(page.getByText("AC pool")).toBeVisible();
    await expect(page.getByText(/CSV import is not enabled in this build/)).toBeVisible();

    const learnerContext = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const learnerPage = await learnerContext.newPage();
    learnerPage.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(learnerPage, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(learnerPage, fixture);
    await learnerPage.goto(`/t/${fixture.slug}/learning/question-bank?id=${fixture.courseId}`);
    await expect(
      learnerPage.getByRole("heading", { name: "You do not have access to this area" }),
    ).toBeVisible();
    await expect(
      learnerPage.getByText(/the question bank requires an authoring role/),
    ).toBeVisible();
    await learnerContext.close();
    expect(pageErrors).toEqual([]);
  });

  test("LR-09 grades and revises per-answer; LR-10 publishes; LE-07 releases", async ({
    page, request, browser,
  }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const second = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, second.email, second.password);
    const gradeURL = `${learning}/attempts/${fixture.attemptId}/grade`;
    const gradeBody = {
      answers: [{ questionId: fixture.essayId, awarded: 1, feedback: "x" }],
      feedback: "", reason: "",
    };
    expectStatus(await request.post(gradeURL, {
      headers: fixture.learnerHeaders, data: gradeBody,
    }), 403);
    expectStatus(await request.post(gradeURL, {
      headers: secondHeaders, data: gradeBody,
    }), 404);
    const publishURL = `${learning}/assessments/${fixture.assessmentId}/grades/publish`;
    expectStatus(await request.post(publishURL, {
      headers: fixture.learnerHeaders,
      data: { learnerIds: [fixture.learnerId], reason: "Release result" },
    }), 403);
    expect(await gradebookCell(request, fixture)).toEqual({ state: "submitted" });

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);

    const evaluationPath = `/t/${fixture.slug}/learning/evaluation?id=${fixture.assessmentId}`;
    await page.goto(evaluationPath);
    await expect(page.getByRole("heading", { level: 1, name: "Evaluation" })).toBeVisible();
    const essayItem = page.locator("li").filter({ hasText: "Explain photosynthesis." });
    await essayItem.getByLabel(/Awarded points/).fill("8");
    await expect(page.getByText("Recorded total: 8 / 15")).toBeVisible();
    await page.getByLabel(/Feedback/).fill("Solid explanation");
    const graded = page.waitForResponse((response) =>
      response.url().includes(`/attempts/${fixture.attemptId}/grade`)
      && response.request().method() === "POST");
    await page.getByRole("button", { name: "Record grade" }).click();
    expect((await graded).status()).toBe(200);
    await expect(page.getByText("Grade 8 recorded.")).toBeVisible();
    expect(await evaluationAwarded(request, fixture)).toBe(8);
    expect(await gradebookCell(request, fixture)).toEqual({ state: "graded", score: 8 });

    const learnerContext = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const learnerPage = await learnerContext.newPage();
    learnerPage.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(learnerPage, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(learnerPage, fixture);
    const resultPath = `/t/${fixture.slug}/learn/assessments/${fixture.assessmentId}/results`;
    await learnerPage.goto(resultPath);
    await expect(
      learnerPage.getByRole("heading", { level: 1, name: /AC assessment result/ }),
    ).toBeVisible();
    await expect(learnerPage.getByText(/not shown as zero/)).toBeVisible();
    await expect(learnerPage.getByText("8 / 15")).toHaveCount(0);
    await expect(
      learnerPage.locator("li").filter({ hasText: "Explain photosynthesis." }),
    ).toContainText("— / 10");

    await page.goto(`/t/${fixture.slug}/learning/grades`);
    await expect(page.getByRole("heading", { level: 1, name: "Gradebook" })).toBeVisible();
    await page.locator("#gradebook-reason").fill("Release result");
    const published = page.waitForResponse((response) =>
      response.url().includes(`/assessments/${fixture.assessmentId}/grades/publish`)
      && response.request().method() === "POST");
    await page.getByRole("button", { name: "Publish grades" }).click();
    expect((await published).status()).toBe(200);
    await expect(
      page.locator("xpath=//div[span[normalize-space()='published'] and span[normalize-space()='1']]"),
    ).toBeVisible();
    expect(await gradebookCell(request, fixture)).toEqual({ state: "published", score: 8 });

    await learnerPage.reload();
    await expect(learnerPage.getByText("8 / 15").first()).toBeVisible();
    const releasedEssay = learnerPage.locator("li")
      .filter({ hasText: "Explain photosynthesis." });
    await expect(releasedEssay).toContainText("8 / 10");
    await expect(releasedEssay).toContainText("Solid explanation");

    // Revision: without a reason Go refuses (400); with one it records 9 and
    // the gradebook cell returns to graded until it is re-published.
    await page.goto(evaluationPath);
    const reasonField = page.locator("#grade-reason");
    await expect(reasonField).toBeVisible();
    const revisedEssay = page.locator("li").filter({ hasText: "Explain photosynthesis." });
    await revisedEssay.getByLabel(/Awarded points/).fill("9");
    await page.getByLabel(/Feedback/).fill("Even better");
    const refused = page.waitForResponse((response) =>
      response.url().includes(`/attempts/${fixture.attemptId}/grade`)
      && response.request().method() === "POST");
    await page.getByRole("button", { name: "Record grade" }).click();
    expect((await refused).status()).toBe(400);
    await expect(
      page.getByText(/a reason is required to change a recorded grade/),
    ).toBeVisible();
    expect(await evaluationAwarded(request, fixture)).toBe(8);

    await reasonField.fill("Second review after moderation");
    const revised = page.waitForResponse((response) =>
      response.url().includes(`/attempts/${fixture.attemptId}/grade`)
      && response.request().method() === "POST");
    await page.getByRole("button", { name: "Record grade" }).click();
    expect((await revised).status()).toBe(200);
    await expect(page.getByText("Grade 9 recorded.")).toBeVisible();
    expect(await evaluationAwarded(request, fixture)).toBe(9);
    expect(await gradebookCell(request, fixture)).toEqual({ state: "graded", score: 9 });

    await learnerPage.reload();
    await expect(learnerPage.getByText(/not shown as zero/)).toBeVisible();
    await expect(learnerPage.getByText("9 / 15")).toHaveCount(0);

    await page.goto(`/t/${fixture.slug}/learning/grades`);
    await page.locator("#gradebook-reason").fill("Release revised result");
    const republished = page.waitForResponse((response) =>
      response.url().includes(`/assessments/${fixture.assessmentId}/grades/publish`)
      && response.request().method() === "POST");
    await page.getByRole("button", { name: "Publish grades" }).click();
    expect((await republished).status()).toBe(200);
    await expect(
      page.locator("xpath=//div[span[normalize-space()='published'] and span[normalize-space()='1']]"),
    ).toBeVisible();
    expect(await gradebookCell(request, fixture)).toEqual({ state: "published", score: 9 });

    await learnerPage.reload();
    await expect(learnerPage.getByText("9 / 15").first()).toBeVisible();
    const finalEssay = learnerPage.locator("li")
      .filter({ hasText: "Explain photosynthesis." });
    await expect(finalEssay).toContainText("9 / 10");
    await expect(finalEssay).toContainText("Even better");
    await learnerContext.close();
    expect(pageErrors).toEqual([]);
  });

  test("LR-09 ID locale renders at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const ownerPage = await context.newPage();
    ownerPage.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(ownerPage, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(ownerPage, fixture);
    await ownerPage.setViewportSize({ width: 390, height: 844 });
    await ownerPage.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await ownerPage.goto(`/t/${fixture.slug}/learning/evaluation?id=${fixture.assessmentId}`);
    await expect(ownerPage.locator("html")).toHaveAttribute("lang", "id");
    await expect(ownerPage.getByLabel(/Poin yang diberikan/).first()).toBeVisible();
    expect(await ownerPage.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
