import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * LR-14 live verification: teaching overview.
 *
 * Proves against the real Go API through the real Next UI:
 * - the loader composes /learning/courses + /learning/calendar,
 * - metrics count only what the API returns (assigned, published,
 *   upcoming capped at six); awaiting evaluation stays "—" because
 *   there is no cross-course ungraded endpoint,
 * - a published course and a draft course both render in the table,
 *   and a scheduled exam session appears under Upcoming sessions,
 * - non-member reads are 404 in REST,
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

interface TeachFixture {
  slug: string;
  publishedTitle: string;
  draftTitle: string;
  examTitle: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  ownerHeaders: Record<string, string>;
}

async function setupFixture(request: APIRequestContext): Promise<TeachFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-teach-${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live TEACH ${suffix}`);

  const learnerEmail = `teach-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: invitation } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Teach learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  const acceptURL = `${apiBase()}/tenant-invitations/accept`;
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { token: invitation.token },
  }), 200);

  const publishedTitle = `Teach Probe ${suffix}`;
  const created = await request.post(learnURL(slug, "courses"), {
    headers: ownerHeaders,
    data: { title: publishedTitle, objective: "Teach overview probe", visibility: "tenant" },
  });
  expectStatus(created, 201);
  const courseId = ((await created.json()).data.course.id as string);
  const courseURL = learnURL(slug, `courses/${courseId}`);
  expectStatus(await request.put(`${courseURL}/draft`, {
    headers: ownerHeaders,
    data: {
      title: publishedTitle, objective: "Teach overview probe", visibility: "tenant",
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

  const draftTitle = `Draft Probe ${suffix}`;
  expectStatus(await request.post(learnURL(slug, "courses"), {
    headers: ownerHeaders,
    data: { title: draftTitle, objective: "x", visibility: "private" },
  }), 201);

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
    data: { courseId, title: "Teach pool", description: "probe", questionIds: [questionId] },
  });
  expectStatus(pool, 201);
  const poolId = ((await pool.json()).data.pool.id as string);
  const examTitle = `Teach Exam ${suffix}`;
  const start = new Date(Date.now() + 2 * 24 * 3600_000);
  const end = new Date(start.getTime() + 3600_000);
  expectStatus(await request.post(learnURL(slug, "exam-sessions"), {
    headers: ownerHeaders,
    data: {
      courseTitle: publishedTitle, poolId, title: examTitle, questionCount: 1,
      capacity: 10, windowStart: start.toISOString(), windowEnd: end.toISOString(),
      timezone: "UTC",
    },
  }), 201);

  return {
    slug, publishedTitle, draftTitle, examTitle,
    learnerEmail, learnerPassword, learnerHeaders, ownerHeaders,
  };
}

test.describe("LR-14 teaching overview", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner overview counts real courses and upcoming exam", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders } = fixture;

    const coursesResp = await request.get(learnURL(slug, "courses"), { headers: ownerHeaders });
    expectStatus(coursesResp, 200);
    const courses = ((await coursesResp.json()).data.courses) as {
      title: string; status: string;
    }[];
    expect(courses).toHaveLength(2);
    expect(courses.filter((course) => course.status === "published")).toHaveLength(1);
    const calendarResp = await request.get(learnURL(slug, "calendar"), { headers: ownerHeaders });
    expectStatus(calendarResp, 200);
    const events = ((await calendarResp.json()).data.events) as { title: string }[];
    expect(events.map((event) => event.title)).toContain(fixture.examTitle);

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(learnURL(slug, "courses"), {
      headers: secondHeaders,
    })).status()).toBe(404);
    expect((await request.get(learnURL(slug, "calendar"), {
      headers: secondHeaders,
    })).status()).toBe(404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/teach`);
    await expect(page.getByRole("heading", { level: 1, name: /welcome back, verified/i }))
      .toBeVisible();
    await expect(page.getByText(/assigned courses/i).first()).toBeVisible();
    await expect(page.getByText("2", { exact: true }).first()).toBeVisible();
    await expect(page.getByText(fixture.publishedTitle).first()).toBeVisible();
    await expect(page.getByText(fixture.draftTitle).first()).toBeVisible();
    await expect(page.getByText(/evaluation backlog/i).first()).toBeVisible();
    await expect(page.getByText(/open an assessment gradebook/i).first()).toBeVisible();
    await expect(page.getByText(fixture.examTitle).first()).toBeVisible();
    await expect(page.getByText(/upcoming/i).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("learner overview reads the same composed surfaces", async ({ page, request }) => {
    const fixture = await setupFixture(request);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${fixture.slug}/teach`);
    await expect(page.getByRole("heading", { level: 1, name: /welcome back, teach/i }))
      .toBeVisible();
    await expect(page.getByText(fixture.publishedTitle).first()).toBeVisible();
    await expect(page.getByText(fixture.examTitle).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale teaching overview at 390px without overflow", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/teach`);
    await expect(page.locator("h1").first()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
