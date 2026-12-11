import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AF live verification: LE-02 catalog, LE-03 offering/enroll,
 * LE-09 learner progress.
 *
 * Proves against the real Go API through the real Next UI, all three
 * screens composing only `GET .../learning/my-learning`:
 * - LE-02 lists enrolled courses (server progress percent) and open
 *   discovery offerings; the status filter hides rows honestly.
 * - LE-03 is not-enrolled for a discovery offering; clicking Enroll
 *   self-enrolls via the real enrollment POST (201) and the screen
 *   reloads to the enrolled state with an "Open course" link.
 * - After the learner completes one of two lessons (REST fixture
 *   step: the player completion path is LE-04, out of scope here),
 *   LE-02 shows 50% / In progress and LE-09 summarizes courses 1,
 *   in-progress 1, completed 0 with the course row "1 of 2 lessons".
 * - Denials (REST): enrolling another learner 403, self-invite 403,
 *   bad action 400, non-member 404 (enroll, progress, my-learning),
 *   unenrolled/bad-lesson progress 404, duplicate enroll 409.
 * - ID locale renders LE-02 at 390px without overflow.
 */

interface CatalogFixture {
  slug: string;
  orgName: string;
  courseTitle: string;
  courseId: string;
  enrollOfferingId: string;
  discoveryOfferingId: string;
  firstLessonId: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  otherEmail: string;
  otherHeaders: Record<string, string>;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function setupFixture(request: APIRequestContext): Promise<CatalogFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-af-${suffix}`;
  const orgName = `Live AF ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learning = `${apiBase()}/tenants/${slug}/learning`;

  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });
  const courseTitle = `AF course ${suffix}`;
  const courseRes = await post(`${learning}/courses`, {
    title: courseTitle, objective: "catalog subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  const lesson = (title: string) => ({
    title, kind: "content", required: true, durationSeconds: 60,
    blocks: [{ kind: "paragraph", title: "Content", body: "Read this." }],
  });
  const draftRes = await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: courseTitle, objective: "catalog subject", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [lesson("Lesson one"), lesson("Lesson two")],
      }],
    },
  });
  expectStatus(draftRes, 200);
  const draft = (await dataOf(draftRes)).course as {
    sections: Array<{ lessons: Array<{ id: string }> }>;
  };
  const firstLessonId = draft.sections[0]!.lessons[0]!.id;
  expectStatus(await post(`${learning}/courses/${courseId}/publish`,
    { reason: "Publish course", confirm: true }), 200);

  const makeLearner = async (label: string) => {
    const email = `af-${label}-${suffix}@example.test`;
    const password = `test-password-af-${label}`;
    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email, password, displayName: `AF ${label} ${suffix}` },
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

  const makeOffering = async () => {
    const res = await post(`${learning}/offerings`, {
      courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
      enrollmentPolicy: "open", access: "open",
    });
    expectStatus(res, 201);
    return ((await dataOf(res)).offering as { id: string }).id;
  };
  const enrollOfferingId = await makeOffering();
  const discoveryOfferingId = await makeOffering();

  return {
    slug, orgName, courseTitle, courseId,
    enrollOfferingId, discoveryOfferingId, firstLessonId,
    learnerEmail: learner.email, learnerPassword: learner.password,
    learnerHeaders: learner.headers,
    otherEmail: other.email, otherHeaders: other.headers,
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

let fixture: CatalogFixture;

test.describe("WP14-AF learner catalog LE-02/03/09", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("discovery → self-enroll → 50% progress on LE-02 and LE-09; denials", async ({
    page, request,
  }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const second = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, second.email, second.password);
    const enrollmentsURL =
      `${learning}/offerings/${fixture.enrollOfferingId}/enrollments`;
    const progressURL =
      `${learning}/offerings/${fixture.enrollOfferingId}/progress`;

    // REST text: enrollment is self-service only, progress requires
    // an enrollment in a real published lesson, non-members 404.
    expectStatus(await request.post(enrollmentsURL, {
      headers: fixture.otherHeaders,
      data: { learnerEmail: fixture.learnerEmail, action: "enroll" },
    }), 403);
    expectStatus(await request.post(enrollmentsURL, {
      headers: fixture.otherHeaders,
      data: { learnerEmail: fixture.otherEmail, action: "invite" },
    }), 403);
    expectStatus(await request.post(enrollmentsURL, {
      headers: fixture.otherHeaders,
      data: { learnerEmail: fixture.otherEmail, action: "dance" },
    }), 400);
    expectStatus(await request.post(enrollmentsURL, {
      headers: secondHeaders,
      data: { learnerEmail: fixture.otherEmail, action: "enroll" },
    }), 404);
    expectStatus(await request.post(progressURL, {
      headers: fixture.otherHeaders,
      data: { lessonId: fixture.firstLessonId, seconds: 0, complete: true },
    }), 404);
    expectStatus(await request.post(progressURL, {
      headers: secondHeaders,
      data: { lessonId: fixture.firstLessonId, seconds: 0, complete: true },
    }), 404);
    expectStatus(await request.get(`${learning}/my-learning`, {
      headers: secondHeaders,
    }), 404);

    const account = requireCredentials(verifiedOwner);
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(page, fixture);

    // LE-02 before enrolling: no enrolled rows, both offerings in
    // discovery with a View offering link to the enrollment one.
    await page.goto(`/t/${fixture.slug}/learn/courses`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Courses & discovery" }),
    ).toBeVisible();
    await expect(page.getByText("No enrolled courses in this filter.")).toBeVisible();
    const enrollHref = `/t/${fixture.slug}/learn/offerings/${fixture.enrollOfferingId}`;
    await expect(page.locator(`a[href="${enrollHref}"]`).first()).toBeVisible();

    // LE-03: not enrolled yet; Enroll self-enrolls (201) and the
    // screen reloads into the enrolled state.
    await page.goto(enrollHref);
    await expect(
      page.getByRole("heading", { level: 1, name: fixture.courseTitle }),
    ).toBeVisible();
    await expect(page.getByText("Not enrolled").first()).toBeVisible();
    const waitForEnroll = () => page.waitForResponse((response) =>
      response.url().includes(`/offerings/${fixture.enrollOfferingId}/enrollments`)
      && response.request().method() === "POST");
    const enrolled = waitForEnroll();
    await page.getByRole("button", { name: "Enroll", exact: true }).click();
    expect((await enrolled).status()).toBe(201);
    await expect(
      page.getByRole("link", { name: "Open course" }),
    ).toBeVisible();
    await expect(page.getByText(/enrolled recorded for your account/i)).toBeVisible();

    // Duplicate self-enroll is a Go 409.
    expectStatus(await request.post(enrollmentsURL, {
      headers: fixture.learnerHeaders,
      data: { learnerEmail: fixture.learnerEmail, action: "enroll" },
    }), 409);

    // Complete the first of two lessons (REST fixture step), then
    // LE-02 shows the server percent and the filter works honestly.
    expectStatus(await request.post(progressURL, {
      headers: fixture.learnerHeaders,
      data: { lessonId: fixture.firstLessonId, seconds: 0, complete: true },
    }), 200);
    expectStatus(await request.post(progressURL, {
      headers: fixture.learnerHeaders,
      data: { lessonId: randomUUID(), seconds: 0, complete: true },
    }), 404);

    await page.goto(`/t/${fixture.slug}/learn/courses`);
    await expect(page.getByText(/Self paced · 50%/)).toBeVisible();
    await expect(page.getByText("In progress").first()).toBeVisible();
    await page.locator("#learning-filter").click();
    await page.getByRole("option", { name: "Not started" }).click();
    await expect(page.getByText("No enrolled courses in this filter.")).toBeVisible();
    await page.locator("#learning-filter").click();
    await page.getByRole("option", { name: "In progress" }).click();
    await expect(page.getByText(/Self paced · 50%/)).toBeVisible();

    // LE-09: metrics from the same enrollment, row 1 of 2 at 50%.
    await page.goto(`/t/${fixture.slug}/learn/progress`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Progress" }),
    ).toBeVisible();
    await expect(page.locator(
      "//div[span[normalize-space()='courses'] and span[normalize-space()='1']]",
    )).toBeVisible();
    await expect(page.locator(
      "//div[span[normalize-space()='inProgress'] and span[normalize-space()='1']]",
    )).toBeVisible();
    await expect(page.locator(
      "//div[span[normalize-space()='Courses with all lessons complete'] and span[normalize-space()='0']]",
    )).toBeVisible();
    await expect(page.getByText("1 of 2 lessons · 50%")).toBeVisible();
    await expect(
      page.getByText(/Grades appear only after an authorized release/),
    ).toBeVisible();
    expect(pageErrors).toEqual([]);
    void account;
  });

  test("LE-02 ID locale renders at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const learnerPage = await context.newPage();
    learnerPage.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(learnerPage, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(learnerPage, fixture);
    await learnerPage.setViewportSize({ width: 390, height: 844 });
    await learnerPage.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await learnerPage.goto(`/t/${fixture.slug}/learn/courses`);
    await expect(learnerPage.locator("html")).toHaveAttribute("lang", "id");
    await expect(
      learnerPage.getByRole("heading", { level: 1, name: "Kursus & penelusuran" }),
    ).toBeVisible();
    expect(await learnerPage.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
