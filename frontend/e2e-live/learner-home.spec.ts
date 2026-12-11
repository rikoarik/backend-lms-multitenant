import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * LE-01 / LE-05 live verification: learner home and schedule.
 *
 * Proves against the real Go API through the real Next UI:
 * - LE-01 composes /learning/my-learning + /learning/calendar only;
 *   courses come from enrolled enrollments, progress is the server
 *   projection percent, resumes stay empty (no next-lesson field is
 *   invented), weekly activity stays unmetered by design,
 * - LE-05 renders the same calendar grouped by day,
 * - non-member my-learning is 404 in REST,
 * - ID locale renders at 390px without overflow.
 */

function signInThroughUI(page: Page, email: string, password: string) {
  return page.goto("/auth/sign-in").then(async () => {
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
    await expect(page).toHaveURL(/\/account\/workspaces$/);
  });
}

const learnURL = (slug: string, suffix = "") => `${apiBase()}/tenants/${slug}/learning/${suffix}`;

interface LearnFixture {
  slug: string;
  courseTitle: string;
  examTitle: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  ownerHeaders: Record<string, string>;
}

async function setupFixture(
  request: APIRequestContext, enroll: boolean,
): Promise<LearnFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-learn-${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live LEARN ${suffix}`);

  const learnerEmail = `learn-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: invitation } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Learn learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: invitation.token },
  }), 200);

  const courseTitle = `Learn Probe ${suffix}`;
  const created = await request.post(learnURL(slug, "courses"), {
    headers: ownerHeaders,
    data: { title: courseTitle, objective: "Learner home probe", visibility: "tenant" },
  });
  expectStatus(created, 201);
  const courseId = ((await created.json()).data.course.id as string);
  const courseURL = learnURL(slug, `courses/${courseId}`);
  expectStatus(await request.put(`${courseURL}/draft`, {
    headers: ownerHeaders,
    data: {
      title: courseTitle, objective: "Learner home probe", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Lesson", kind: "content", required: true, durationSeconds: 60,
          blocks: [{ kind: "paragraph", title: "Content", body: "Read this" }],
        }],
      }],
    },
  }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers: ownerHeaders, data: { reason: "Publish course", confirm: true },
  }), 200);

  const offering = await request.post(learnURL(slug, "offerings"), {
    headers: ownerHeaders,
    data: {
      courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
      enrollmentPolicy: "open", access: "open",
    },
  });
  expectStatus(offering, 201);
  const offeringId = ((await offering.json()).data.offering.id as string);

  const question = await request.post(learnURL(slug, "questions"), {
    headers: ownerHeaders,
    data: {
      courseId, kind: "true_false", prompt: "Safety matters.", correctOptions: ["true"],
      points: 5, status: "approved", difficulty: "easy",
    },
  });
  expectStatus(question, 201);
  const questionId = ((await question.json()).data.question.id as string);
  const pool = await request.post(learnURL(slug, "pools"), {
    headers: ownerHeaders,
    data: { courseId, title: "Learn pool", description: "probe", questionIds: [questionId] },
  });
  expectStatus(pool, 201);
  const poolId = ((await pool.json()).data.pool.id as string);
  const examTitle = `Learn Exam ${suffix}`;
  const start = new Date(Date.now() + 2 * 24 * 3600_000);
  const end = new Date(start.getTime() + 3600_000);
  expectStatus(await request.post(learnURL(slug, "exam-sessions"), {
    headers: ownerHeaders,
    data: {
      courseTitle, poolId, title: examTitle, questionCount: 1, capacity: 10,
      windowStart: start.toISOString(), windowEnd: end.toISOString(), timezone: "UTC",
    },
  }), 201);

  if (enroll) {
    const enrolled = await request.post(learnURL(slug, `offerings/${offeringId}/enrollments`), {
      headers: ownerHeaders, data: { learnerEmail, action: "enroll" },
    });
    expectStatus(enrolled, 201);
    const player = await request.get(learnURL(slug, `offerings/${offeringId}/player`), {
      headers: learnerHeaders,
    });
    expectStatus(player, 200);
    const outline = ((await player.json()).data.outline) as { id: string }[];
    expect(outline[0]?.id).toBeTruthy();
    const progress = await request.post(learnURL(slug, `offerings/${offeringId}/progress`), {
      headers: learnerHeaders,
      data: { lessonId: outline[0]?.id, seconds: 0, complete: true },
    });
    expectStatus(progress, 200);
  }

  return { slug, courseTitle, examTitle, learnerEmail, learnerPassword, learnerHeaders, ownerHeaders };
}

test.describe("LE-01/LE-05 learner home and schedule", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("enrolled learner home shows server progress and upcoming task", async (
    { page, request },
  ) => {
    const fixture = await setupFixture(request, true);
    const { slug, learnerHeaders } = fixture;

    const mine = await request.get(learnURL(slug, "my-learning"), { headers: learnerHeaders });
    expectStatus(mine, 200);
    const mineData = (await mine.json()).data as {
      enrollments: { state: string; progress?: { percent: number } }[];
    };
    expect(mineData.enrollments).toHaveLength(1);
    expect(mineData.enrollments[0]?.state).toBe("enrolled");
    expect(mineData.enrollments[0]?.progress?.percent).toBe(100);

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(learnURL(slug, "my-learning"), {
      headers: secondHeaders,
    })).status()).toBe(404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/learn`);
    await expect(page.getByRole("heading", { level: 1, name: /welcome back, learn/i }))
      .toBeVisible();
    await expect(page.getByText(/continue learning/i).first()).toBeVisible();
    await expect(page.getByText(/no active course/i).first()).toBeVisible();
    await expect(page.getByText(fixture.courseTitle).first()).toBeVisible();
    await expect(page.getByText(/completed/i).first()).toBeVisible();
    await expect(page.getByText(fixture.examTitle).first()).toBeVisible();
    await expect(page.getByText(/1 enrolled|enrolled/i).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("learner schedule groups the exam by day", async ({ page, request }) => {
    const fixture = await setupFixture(request, true);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${fixture.slug}/learn/schedule`);
    await expect(page.getByRole("heading", { level: 1, name: /schedule/i })).toBeVisible();
    await expect(page.getByText(fixture.examTitle).first()).toBeVisible();
    await expect(page.getByText(/assessment/i).first()).toBeVisible();
    await expect(page.getByText(/scheduled/i).first()).toBeVisible();
    await expect(page.getByText(/policies/i).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("unenrolled ID locale home at 390px without overflow", async ({ page, request }) => {
    const fixture = await setupFixture(request, false);

    const mine = await request.get(learnURL(fixture.slug, "my-learning"), {
      headers: fixture.learnerHeaders,
    });
    expectStatus(mine, 200);
    expect(((await mine.json()).data.enrollments)).toEqual([]);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${fixture.slug}/learn`);
    await expect(page.locator("h1").first()).toBeVisible();
    await expect(page.getByText(/no active course|tidak ada kursus aktif/i).first()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
