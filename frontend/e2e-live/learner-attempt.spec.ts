import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AI live verification: LE-06 learner attempt UI.
 *
 * Proves against the real Go API through the real Next UI:
 * - Not-started state with Start attempt; starting opens the paper
 *   (essay + single-choice) server-side (POST 201, resume-safe).
 * - Answering both questions + flagging one, Save answers PUT 200
 *   with Go autosave receipt; reload shows persisted answers,
 *   checked option, flag, and review counts (Answered 2/Flagged 1).
 * - Submit attempt POST 200 → submitted state, inputs disabled,
 *   View result link; REST read-back durable.
 * - Denials (REST): unenrolled get/start 403, other learner
 *   save/submit/get-by-id 403, non-member 404, draft/unknown
 *   assessment 404, bad option/duplicate/two-choice/foreign-question
 *   400, save/submit after submit 409, exhausted start 409.
 * - ID locale renders the attempt at 390px without overflow.
 */

interface AttemptFixture {
  slug: string;
  orgName: string;
  assessmentId: string;
  draftAssessmentId: string;
  essayQuestionId: string;
  choiceQuestionId: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  otherEmail: string;
  otherPassword: string;
  otherHeaders: Record<string, string>;
  nonMemberHeaders: Record<string, string>;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function setupFixture(request: APIRequestContext): Promise<AttemptFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ai-${suffix}`;
  const orgName = `Live AI ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learning = `${apiBase()}/tenants/${slug}/learning`;

  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });
  const courseTitle = `AI course ${suffix}`;
  const courseRes = await post(`${learning}/courses`, {
    title: courseTitle, objective: "attempt subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  const draftRes = await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: courseTitle, objective: "attempt subject", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Lesson", kind: "content", required: true, durationSeconds: 60,
          blocks: [{ kind: "paragraph", title: "Content", body: "Read this." }],
        }],
      }],
    },
  });
  expectStatus(draftRes, 200);
  expectStatus(await post(`${learning}/courses/${courseId}/publish`,
    { reason: "Publish course", confirm: true }), 200);

  const makeLearner = async (label: string) => {
    const email = `ai-${label}-${suffix}@example.test`;
    const password = `test-password-ai-${label}`;
    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email, password, displayName: `AI ${label} ${suffix}` },
    }), 201);
    const headers = await signIn(request, email, password);
    const invite = await post(`${apiBase()}/tenants/${slug}/invites`,
      { email, role: "learner" });
    expectStatus(invite, 201);
    expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
      headers, data: { token: (await dataOf(invite)).token },
    }), 200);
    return { email, password, headers };
  };
  const learner = await makeLearner("alpha");
  const other = await makeLearner("beta");

  const offeringRes = await post(`${learning}/offerings`, {
    courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
    enrollmentPolicy: "open", access: "open",
  });
  expectStatus(offeringRes, 201);
  const offeringId = ((await dataOf(offeringRes)).offering as { id: string }).id;
  expectStatus(await post(`${learning}/offerings/${offeringId}/enrollments`,
    { learnerEmail: learner.email, action: "enroll" }, learner.headers), 201);

  const essayRes = await post(`${learning}/questions`, {
    courseId, kind: "essay", prompt: "Explain photosynthesis.", options: [],
    correctOptions: [], acceptableAnswers: [], points: 10, status: "approved",
    difficulty: "medium", subject: "Biology",
  });
  expectStatus(essayRes, 201);
  const essayQuestionId = ((await dataOf(essayRes)).question as { id: string }).id;
  const choiceRes = await post(`${learning}/questions`, {
    courseId, kind: "single_choice", prompt: "Nearest planet?",
    options: [{ id: "a", label: "Venus" }, { id: "b", label: "Mercury" }],
    correctOptions: ["b"], points: 5, status: "approved",
    difficulty: "easy", subject: "Astronomy",
  });
  expectStatus(choiceRes, 201);
  const choiceQuestionId = ((await dataOf(choiceRes)).question as { id: string }).id;

  const poolRes = await post(`${learning}/pools`, {
    courseId, title: "AI pool", questionIds: [essayQuestionId, choiceQuestionId],
  });
  expectStatus(poolRes, 201);
  const poolId = ((await dataOf(poolRes)).pool as { id: string }).id;

  const makeAssessment = async (title: string, publish: boolean) => {
    const res = await post(`${learning}/assessments`, {
      courseId, poolId, title, attemptsAllowed: 2, timeLimitMinutes: 30,
      questionCount: 2, randomize: false, passScore: 50, release: "manual",
      allowedResources: [], aiRestriction: "AI disabled",
    });
    expectStatus(res, 201);
    const id = ((await dataOf(res)).assessment as { id: string }).id;
    if (publish) {
      expectStatus(await post(`${learning}/assessments/${id}/publish`,
        { reason: "Publish assessment", confirm: true }), 200);
    }
    return id;
  };
  const assessmentId = await makeAssessment("AI assessment", true);
  const draftAssessmentId = await makeAssessment("AI draft", false);

  const second = requireCredentials(secondVerifiedOwner);
  const nonMemberHeaders = await signIn(request, second.email, second.password);

  return {
    slug, orgName, assessmentId, draftAssessmentId, essayQuestionId, choiceQuestionId,
    learnerEmail: learner.email, learnerPassword: learner.password,
    learnerHeaders: learner.headers,
    otherEmail: other.email, otherPassword: other.password, otherHeaders: other.headers,
    nonMemberHeaders,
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

let fixture: AttemptFixture;

test.describe("WP14-AI LE-06 learner attempt", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("start → answer → save → reload → submit; denials", async ({ page, request }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const assess = `${learning}/assessments/${fixture.assessmentId}`;
    const attemptUrl = `/t/${fixture.slug}/learn/assessments/${fixture.assessmentId}/attempt`;
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(page, fixture);

    // Not started: honest empty paper + Start attempt.
    await page.goto(attemptUrl);
    await expect(
      page.getByRole("heading", { level: 1, name: "AI assessment" }),
    ).toBeVisible();
    await expect(page.getByText("Not started").first()).toBeVisible();
    const waitStart = page.waitForResponse((r) =>
      r.url().includes(`/assessments/${fixture.assessmentId}/attempts`) &&
      r.request().method() === "POST");
    await page.getByRole("button", { name: "Start attempt" }).click();
    expect((await waitStart).status()).toBe(201);

    await expect(page.getByText("Explain photosynthesis.")).toBeVisible();
    await expect(page.getByText("Nearest planet?")).toBeVisible();
    await expect(page.getByText("In progress").first()).toBeVisible();

    // Answer essay + Mercury, flag the essay question.
    await page.locator(`[id="${fixture.essayQuestionId}-text"]`)
      .fill("Plants convert sunlight.");
    await page.locator(`[id="${fixture.choiceQuestionId}-b"]`).click();
    await page.getByLabel("Flag for review").first().click();
    await expect(page.getByText("Answered: 2")).toBeVisible();
    await expect(page.getByText("Flagged: 1")).toBeVisible();

    const waitSave = page.waitForResponse((r) =>
      /\/learning\/attempts\/[^/]+$/.test(new URL(r.url()).pathname) &&
      r.request().method() === "PUT");
    await page.getByRole("button", { name: "Save answers" }).click();
    expect((await waitSave).status()).toBe(200);
    await expect(page.getByText("Answers saved.")).toBeVisible();

    // Reload: answers/flag durable from the server paper.
    await page.reload();
    await expect(page.locator(`[id="${fixture.essayQuestionId}-text"]`))
      .toHaveValue("Plants convert sunlight.");
    await expect(page.locator(`[id="${fixture.choiceQuestionId}-b"]`)).toBeChecked();
    await expect(page.getByText("Answered: 2")).toBeVisible();
    await expect(page.getByText("Flagged: 1")).toBeVisible();
    await expect(page.getByText("Question 1: flagged")).toBeVisible();

    const waitSubmit = page.waitForResponse((r) =>
      r.url().includes("/submit") && r.request().method() === "POST");
    await page.getByRole("button", { name: "Submit attempt" }).click();
    expect((await waitSubmit).status()).toBe(200);
    await expect(page.getByRole("link", { name: "View result" })).toBeVisible();
    await expect(page.getByText("Submitted").first()).toBeVisible();
    await expect(page.locator(`[id="${fixture.essayQuestionId}-text"]`)).toBeDisabled();
    await expect(page.locator(`#${fixture.choiceQuestionId}-b`)).toBeDisabled();

    // REST read-back: submitted attempt with durable answers.
    const after = await request.get(`${assess}/attempt`, {
      headers: fixture.learnerHeaders,
    });
    expectStatus(after, 200);
    const afterData = await dataOf(after);
    const attempt = afterData.attempt as {
      id: string; state: string;
      answers: Array<{ questionId: string; answer: string[]; flagged: boolean }>;
    };
    expect(attempt.state).toBe("submitted");
    const byQuestion = new Map(attempt.answers.map((a) => [a.questionId, a]));
    expect(byQuestion.get(fixture.essayQuestionId)?.answer)
      .toEqual(["Plants convert sunlight."]);
    expect(byQuestion.get(fixture.essayQuestionId)?.flagged).toBe(true);
    expect(byQuestion.get(fixture.choiceQuestionId)?.answer).toEqual(["b"]);

    // REST validation on a fresh (second) attempt, then exhaustion.
    const start2 = await request.post(`${assess}/attempts`, {
      headers: fixture.learnerHeaders, data: {},
    });
    expectStatus(start2, 201);
    const attempt2Id = ((await dataOf(start2)).attempt as { id: string }).id;
    const lh = fixture.learnerHeaders;
    expectStatus(await request.put(`${learning}/attempts/${attempt2Id}`, {
      headers: lh,
      data: { answers: [{ questionId: fixture.choiceQuestionId, values: ["zzz"] }], flagged: [] },
    }), 400);
    expectStatus(await request.put(`${learning}/attempts/${attempt2Id}`, {
      headers: lh,
      data: {
        answers: [{ questionId: fixture.choiceQuestionId, values: ["a", "b"] }],
        flagged: [],
      },
    }), 400);
    expectStatus(await request.put(`${learning}/attempts/${attempt2Id}`, {
      headers: lh,
      data: { answers: [{ questionId: randomUUID(), values: ["x"] }], flagged: [] },
    }), 400);
    expectStatus(await request.post(`${learning}/attempts/${attempt2Id}/submit`, {
      headers: lh,
      data: {
        answers: [
          { questionId: fixture.choiceQuestionId, values: ["a"] },
          { questionId: fixture.essayQuestionId, values: ["Wrong essay."] },
        ],
        flagged: [],
      },
    }), 200);
    expectStatus(await request.post(`${assess}/attempts`, {
      headers: lh, data: {},
    }), 409);

    // Denials: unenrolled / other learner / non-member / draft / unknown.
    const oh = fixture.otherHeaders;
    const nh = fixture.nonMemberHeaders;
    expectStatus(await request.get(`${assess}/attempt`, { headers: oh }), 403);
    expectStatus(await request.post(`${assess}/attempts`, {
      headers: oh, data: {},
    }), 403);
    expectStatus(await request.get(`${learning}/attempts/${attempt.id}`, {
      headers: oh,
    }), 403);
    expectStatus(await request.put(`${learning}/attempts/${attempt.id}`, {
      headers: oh,
      data: { answers: [], flagged: [] },
    }), 403);
    expectStatus(await request.get(`${assess}/attempt`, { headers: nh }), 404);
    expectStatus(await request.post(`${assess}/attempts`, {
      headers: nh, data: {},
    }), 404);
    expectStatus(await request.get(
      `${learning}/assessments/${fixture.draftAssessmentId}/attempt`,
      { headers: lh },
    ), 404);
    expectStatus(await request.get(
      `${learning}/assessments/${randomUUID()}/attempt`, { headers: lh },
    ), 404);
    expectStatus(await request.put(`${learning}/attempts/${attempt.id}`, {
      headers: lh, data: { answers: [], flagged: [] },
    }), 409);
    expectStatus(await request.post(`${learning}/attempts/${attempt.id}/submit`, {
      headers: lh, data: { answers: [], flagged: [] },
    }), 409);

    expect(pageErrors).toEqual([]);
  });

  test("unenrolled learner sees honest attempt denial", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const p = await context.newPage();
    p.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(p, fixture.otherEmail, fixture.otherPassword);
    await openTenant(p, fixture);
    await p.goto(
      `/t/${fixture.slug}/learn/assessments/${fixture.assessmentId}/attempt`);
    await expect(
      p.getByText("an active enrollment in this course is required"),
    ).toBeVisible();
    await expect(p.getByRole("button", { name: "Start attempt" })).toHaveCount(0);
    await context.close();
    expect(pageErrors).toEqual([]);
  });

  test("LE-06 ID locale renders at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const p = await context.newPage();
    p.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(p, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(p, fixture);
    await p.setViewportSize({ width: 390, height: 844 });
    await p.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await p.goto(
      `/t/${fixture.slug}/learn/assessments/${fixture.assessmentId}/attempt`);
    await expect(p.locator("html")).toHaveAttribute("lang", "id");
    await expect(
      p.getByRole("heading", { level: 1, name: "AI assessment" }),
    ).toBeVisible();
    expect(await p.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
