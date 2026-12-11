import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AH live verification: LE-04 lesson player completion path.
 *
 * WP14-AF completed lesson 1 via a REST fixture step and left the
 * player itself NOT_RUN. This proof drives the real player UI:
 * - Enrolled learner opens Lesson one (via lessons/start), clicks
 *   "Mark lesson complete" → real progress POST 200; reload shows
 *   the lesson Completed with the button disabled and progress
 *   "In progress".
 * - Completes Lesson two through the UI → REST my-learning durable
 *   at 2 of 3 (66%).
 * - Quiz-kind lesson shows the verified-activity note and no
 *   complete button (Go self-complete gate mirrors the FE gate).
 * - Unenrolled learner opening the player sees the honest error
 *   state carrying Go's "you are not enrolled in this offering".
 * - Denials (REST): unenrolled player/progress 404, non-member 404,
 *   missing lessonId 400, unknown lesson 404, quiz complete 403.
 * - ID locale renders the player at 390px without overflow.
 */

interface PlayerFixture {
  slug: string;
  orgName: string;
  offeringId: string;
  lessonOneId: string;
  lessonTwoId: string;
  quizLessonId: string;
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

async function setupFixture(request: APIRequestContext): Promise<PlayerFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ah-${suffix}`;
  const orgName = `Live AH ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learning = `${apiBase()}/tenants/${slug}/learning`;

  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });
  const courseTitle = `AH course ${suffix}`;
  const courseRes = await post(`${learning}/courses`, {
    title: courseTitle, objective: "player subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  const text = (title: string) => ({
    title, kind: "content", required: true, durationSeconds: 60,
    blocks: [{ kind: "paragraph", title: "Content", body: "Read this." }],
  });
  const quiz = {
    title: "Quiz lesson", kind: "quiz", required: true, durationSeconds: 60,
    blocks: [{ kind: "paragraph", title: "Content", body: "Answer later." }],
  };
  const draftRes = await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: courseTitle, objective: "player subject", visibility: "tenant",
      sections: [{ title: "Module", lessons: [text("Lesson one"), text("Lesson two"), quiz] }],
    },
  });
  expectStatus(draftRes, 200);
  const lessons = (await dataOf(draftRes)).course as {
    sections: Array<{ lessons: Array<{ id: string }> }>;
  };
  const [lessonOneId, lessonTwoId, quizLessonId] = lessons.sections[0]!.lessons.map((l) => l.id);
  expectStatus(await post(`${learning}/courses/${courseId}/publish`,
    { reason: "Publish course", confirm: true }), 200);

  const makeLearner = async (label: string) => {
    const email = `ah-${label}-${suffix}@example.test`;
    const password = `test-password-ah-${label}`;
    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email, password, displayName: `AH ${label} ${suffix}` },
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

  const second = requireCredentials(secondVerifiedOwner);
  const nonMemberHeaders = await signIn(request, second.email, second.password);

  return {
    slug, orgName, offeringId,
    lessonOneId: lessonOneId!, lessonTwoId: lessonTwoId!, quizLessonId: quizLessonId!,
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

let fixture: PlayerFixture;

test.describe("WP14-AH LE-04 lesson player", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("complete text lessons via UI; quiz gate; unenrolled denial", async ({
    page, request,
  }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const player = `${learning}/offerings/${fixture.offeringId}/player`;
    const progress = `${learning}/offerings/${fixture.offeringId}/progress`;
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(page, fixture);

    // lessons/start resolves to the first incomplete lesson (Lesson one).
    await page.goto(
      `/t/${fixture.slug}/learn/offerings/${fixture.offeringId}/lessons/start`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Lesson one" }),
    ).toBeVisible();
    await expect(page.getByText("Read this.").first()).toBeVisible();
    await expect(page.getByText("Not started").first()).toBeVisible();

    const waitComplete = page.waitForResponse((r) =>
      r.url().includes(`/offerings/${fixture.offeringId}/progress`) &&
      r.request().method() === "POST");
    await page.getByRole("button", { name: "Mark lesson complete" }).click();
    expect((await waitComplete).status()).toBe(200);

    // Reload on the explicit lesson: completed, button disabled.
    await page.goto(
      `/t/${fixture.slug}/learn/offerings/${fixture.offeringId}` +
      `/lessons/${fixture.lessonOneId}`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Lesson one" }),
    ).toBeVisible();
    await expect(page.getByText("Completed").first()).toBeVisible();
    await expect(page.getByText("In progress").first()).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Mark lesson complete" }),
    ).toBeDisabled();

    // Lesson two through the outline link, then complete via UI.
    await page.goto(
      `/t/${fixture.slug}/learn/offerings/${fixture.offeringId}` +
      `/lessons/${fixture.lessonTwoId}`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Lesson two" }),
    ).toBeVisible();
    const waitComplete2 = page.waitForResponse((r) =>
      r.url().includes(`/offerings/${fixture.offeringId}/progress`) &&
      r.request().method() === "POST");
    await page.getByRole("button", { name: "Mark lesson complete" }).click();
    expect((await waitComplete2).status()).toBe(200);

    const mine = await request.get(`${learning}/my-learning`, {
      headers: fixture.learnerHeaders,
    });
    expectStatus(mine, 200);
    const enrollment = ((await dataOf(mine)).enrollments as Array<{
      progress: { completed: number; total: number; percent: number; label: string };
    }>)[0];
    expect(enrollment?.progress).toMatchObject({
      completed: 2, total: 3, percent: 66, label: "In progress",
    });

    // Quiz lesson: honest verified-activity note, no complete button.
    await page.goto(
      `/t/${fixture.slug}/learn/offerings/${fixture.offeringId}` +
      `/lessons/${fixture.quizLessonId}`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Quiz lesson" }),
    ).toBeVisible();
    await expect(page.getByText(
      "Lesson completion requires verified activity for this lesson.",
    )).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Mark lesson complete" }),
    ).toHaveCount(0);

    // REST denials.
    expectStatus(await request.get(player, { headers: fixture.otherHeaders }), 404);
    expectStatus(await request.post(progress, {
      headers: fixture.otherHeaders,
      data: { lessonId: fixture.lessonOneId, seconds: 0, complete: true },
    }), 404);
    expectStatus(await request.get(player, { headers: fixture.nonMemberHeaders }), 404);
    expectStatus(await request.post(progress, {
      headers: fixture.nonMemberHeaders,
      data: { lessonId: fixture.lessonOneId, seconds: 0, complete: true },
    }), 404);
    expectStatus(await request.post(progress, {
      headers: fixture.learnerHeaders, data: { seconds: 0, complete: true },
    }), 400);
    expectStatus(await request.post(progress, {
      headers: fixture.learnerHeaders,
      data: { lessonId: randomUUID(), seconds: 0, complete: true },
    }), 404);
    expectStatus(await request.post(progress, {
      headers: fixture.learnerHeaders,
      data: { lessonId: fixture.quizLessonId, seconds: 0, complete: true },
    }), 403);
    expectStatus(await request.get(
      `${player}?lessonId=${randomUUID()}`, { headers: fixture.learnerHeaders },
    ), 404);

    expect(pageErrors).toEqual([]);
  });

  test("unenrolled learner sees honest player error state", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const p = await context.newPage();
    p.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(p, fixture.otherEmail, fixture.otherPassword);
    await openTenant(p, fixture);
    await p.goto(
      `/t/${fixture.slug}/learn/offerings/${fixture.offeringId}/lessons/start`);
    await expect(
      p.getByText("you are not enrolled in this offering"),
    ).toBeVisible();
    await expect(p.getByRole("button", { name: "Mark lesson complete" }))
      .toHaveCount(0);
    await context.close();
    expect(pageErrors).toEqual([]);
  });

  test("LE-04 ID locale renders at 390px without overflow", async ({ browser }) => {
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
      `/t/${fixture.slug}/learn/offerings/${fixture.offeringId}` +
      `/lessons/${fixture.lessonTwoId}`);
    await expect(p.locator("html")).toHaveAttribute("lang", "id");
    await expect(
      p.getByRole("heading", { level: 1, name: "Lesson two" }),
    ).toBeVisible();
    expect(await p.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
