import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AD live verification: LR-07 assessment rules.
 *
 * Proves against the real Go API through the real Next UI:
 * - The owner edits a draft assessment's rules (attempts, time limit,
 *   question count, pass score, release) and saves them; the saved
 *   values are durable in a REST read-back.
 * - Invalid saves (question count over the approved pool, pass score
 *   0) surface Go's own validation messages — the live adapter no
 *   longer masks the 400 behind a generic failure — and change nothing.
 * - After the assessment is published (REST fixture step: this screen
 *   has no publish control), reloading shows the immutable state and a
 *   further save is refused with Go's 409 message; values unchanged.
 * - Learner reads/saves are denied (403 REST + UI error state),
 *   non-members 404.
 * - ID locale renders the screen at 390px without overflow.
 */

interface RulesFixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  learnerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  courseId: string;
  poolId: string;
  assessmentId: string;
  assessmentTitle: string;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function setupFixture(request: APIRequestContext): Promise<RulesFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ad-${suffix}`;
  const orgName = `Live AD ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learning = `${apiBase()}/tenants/${slug}/learning`;

  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });
  const courseRes = await post(`${learning}/courses`, {
    title: `AD course ${suffix}`, objective: "rules subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  expectStatus(await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: `AD course ${suffix}`, objective: "rules subject", visibility: "tenant",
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
    courseId, title: "AD pool", questionIds: [essayId, choiceId],
  });
  expectStatus(pool, 201);
  const poolId = ((await dataOf(pool)).pool as { id: string }).id;

  const assessmentTitle = `AD assessment ${suffix}`;
  const assessment = await post(`${learning}/assessments`, {
    courseId, poolId, title: assessmentTitle, attemptsAllowed: 1,
    timeLimitMinutes: 30, questionCount: 2, randomize: false, passScore: 50,
    release: "manual", allowedResources: [], aiRestriction: "AI disabled",
  });
  expectStatus(assessment, 201);
  const assessmentId = ((await dataOf(assessment)).assessment as { id: string }).id;

  const learnerEmail = `ad-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-assessment-rules";
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: `AD learner ${suffix}` },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  const invite = await post(`${apiBase()}/tenants/${slug}/invites`,
    { email: learnerEmail, role: "learner" });
  expectStatus(invite, 201);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await dataOf(invite)).token },
  }), 200);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    learnerHeaders, learnerEmail, learnerPassword,
    courseId, poolId, assessmentId, assessmentTitle,
  };
}

async function savedRules(request: APIRequestContext, fixture: RulesFixture) {
  const response = await request.get(
    `${apiBase()}/tenants/${fixture.slug}/learning/assessments/${fixture.assessmentId}`,
    { headers: fixture.ownerHeaders },
  );
  expectStatus(response, 200);
  return (await dataOf(response)).assessment as {
    status: string; attemptsAllowed: number; timeLimitMinutes: number;
    questionCount: number; passScore: number; release: string;
  };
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

async function pickOption(page: Page, selector: string, name: RegExp) {
  await page.locator(selector).click();
  await page.getByRole("option", { name }).click();
}

let fixture: RulesFixture;

test.describe("WP14-AD assessment rules LR-07", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("owner saves rules; Go validation surfaces; published rules immutable; denials", async ({
    page, request, browser,
  }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const second = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, second.email, second.password);
    const rulesURL = `${learning}/assessments/${fixture.assessmentId}/rules`;
    const validBody = {
      courseId: fixture.courseId, poolId: fixture.poolId, title: fixture.assessmentTitle,
      attemptsAllowed: 3, timeLimitMinutes: 60, questionCount: 2, randomize: false,
      passScore: 70, release: "manual", allowedResources: [], aiRestriction: "AI disabled",
    };
    const publishURL = `${learning}/assessments/${fixture.assessmentId}/publish`;
    const publishBody = { reason: "Publish assessment", confirm: true };
    expectStatus(await request.get(`${learning}/assessments?courseId=${fixture.courseId}`, {
      headers: fixture.learnerHeaders,
    }), 403);
    expectStatus(await request.get(`${learning}/assessments?courseId=${fixture.courseId}`, {
      headers: secondHeaders,
    }), 404);
    expectStatus(await request.get(`${learning}/pools?courseId=${fixture.courseId}`, {
      headers: fixture.learnerHeaders,
    }), 403);
    expectStatus(await request.put(rulesURL, {
      headers: fixture.learnerHeaders, data: validBody,
    }), 403);
    expectStatus(await request.put(rulesURL, {
      headers: secondHeaders, data: validBody,
    }), 404);
    expectStatus(await request.post(publishURL, {
      headers: fixture.learnerHeaders, data: publishBody,
    }), 403);
    expectStatus(await request.post(publishURL, {
      headers: secondHeaders, data: publishBody,
    }), 404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    const assessmentsPath = `/t/${fixture.slug}/learning/assessments?id=${fixture.assessmentId}`;
    await page.goto(assessmentsPath);
    await expect(page.getByRole("heading", { level: 1, name: "Assessments" })).toBeVisible();
    await expect(page.getByText(fixture.assessmentTitle).first()).toBeVisible();

    const waitForSave = () => page.waitForResponse((response) =>
      response.url().includes(`/assessments/${fixture.assessmentId}/rules`)
      && response.request().method() === "PUT");

    await pickOption(page, "#assessment-attempts", /^2$/);
    await page.locator("#assessment-time").fill("45");
    await page.locator("#assessment-count").fill("1");
    await page.locator("#assessment-pass").fill("60");
    await pickOption(page, "#assessment-release", /after close/i);
    const saved = waitForSave();
    await page.getByRole("button", { name: "Save rules" }).click();
    expect((await saved).status()).toBe(200);
    await expect(
      page.getByText(`Rules saved for ${fixture.assessmentTitle}.`),
    ).toBeVisible();
    expect(await savedRules(request, fixture)).toMatchObject({
      status: "draft", attemptsAllowed: 2, timeLimitMinutes: 45,
      questionCount: 1, passScore: 60, release: "after_close",
    });

    // Go validation is no longer masked: the exact 400 messages show and
    // nothing changes.
    await page.locator("#assessment-count").fill("3");
    const refusedCount = waitForSave();
    await page.getByRole("button", { name: "Save rules" }).click();
    expect((await refusedCount).status()).toBe(400);
    await expect(
      page.getByText(/the question count exceeds the approved pool/),
    ).toBeVisible();
    await page.locator("#assessment-count").fill("1");
    await page.locator("#assessment-pass").fill("0");
    const refusedPass = waitForSave();
    await page.getByRole("button", { name: "Save rules" }).click();
    expect((await refusedPass).status()).toBe(400);
    await expect(
      page.getByText(/the pass score must be a percentage between 1 and 100/),
    ).toBeVisible();
    expect(await savedRules(request, fixture)).toMatchObject({
      status: "draft", questionCount: 1, passScore: 60,
    });

    // Published rules are immutable: publish (REST fixture step — this
    // screen exposes no publish control), reload, and a further save is
    // refused with Go's 409 while the stored rules stay put.
    expectStatus(await request.post(publishURL, {
      headers: fixture.ownerHeaders, data: publishBody,
    }), 200);
    await page.reload();
    await expect(page.getByText(/published rules are immutable/i).first()).toBeVisible();
    await expect(page.locator("#assessment-time")).toHaveValue("45");
    await page.locator("#assessment-time").fill("90");
    const refusedPublish = waitForSave();
    await page.getByRole("button", { name: "Save rules" }).click();
    expect((await refusedPublish).status()).toBe(409);
    await expect(
      page.getByText(/published assessment rules are immutable/),
    ).toBeVisible();
    expect(await savedRules(request, fixture)).toMatchObject({
      status: "published", timeLimitMinutes: 45,
    });

    const learnerContext = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const learnerPage = await learnerContext.newPage();
    learnerPage.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(learnerPage, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(learnerPage, fixture);
    await learnerPage.goto(assessmentsPath);
    await expect(
      learnerPage.getByRole("heading", { name: "You do not have access to this area" }),
    ).toBeVisible();
    await expect(
      learnerPage.getByText(
        /assessments require an authoring or evaluation role|the question bank requires an authoring role/,
      ),
    ).toBeVisible();
    await learnerContext.close();
    expect(pageErrors).toEqual([]);
  });

  test("LR-07 ID locale renders at 390px without overflow", async ({ browser }) => {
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
    await ownerPage.goto(`/t/${fixture.slug}/learning/assessments?id=${fixture.assessmentId}`);
    await expect(ownerPage.locator("html")).toHaveAttribute("lang", "id");
    await expect(ownerPage.getByText("Asesmen").first()).toBeVisible();
    expect(await ownerPage.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
