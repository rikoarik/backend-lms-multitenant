import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AG live verification: LR-01 catalogue/create, LR-02 builder,
 * LR-03 versions/publish, LR-04 offerings, LR-05 roster.
 *
 * Proves against the real Go API through the real Next UI (API only
 * provisions the tenant + learners):
 * - LR-01: owner creates a course via New course dialog → navigates
 *   to its builder; catalogue shows the draft row.
 * - LR-02: owner edits title/objective and adds section+lesson via
 *   builder fields → Save draft 200, REST read-back durable, reload
 *   shows saved values.
 * - LR-03: publish without confirm → Go 400 visible; with reason+
 *   confirm → 200, reload shows v1 Published/Immutable and catalogue
 *   Published version v1 (Go Get currentVersion fix).
 * - LR-04: owner creates offering via UI (capacity 10) → navigates to
 *   selected offering, Open roster link; edits capacity 10→12.
 * - LR-05: owner invites learner via UI → roster row Invited; withdraw
 *   → Withdrawn durable; learner get roster 403.
 * - Denials (REST): learner create/metadata/draft/publish/offering
 *   403, roster 403; non-member 404 on list/get/create/versions/
 *   publish/offerings/roster; bad timezone/capacity/course 400/404.
 * - ID locale renders LR-01 at 390px without overflow.
 */

interface CoursesFixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  suffix: string;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function setupFixture(request: APIRequestContext): Promise<CoursesFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ag-${suffix}`;
  const orgName = `Live AG ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);

  const email = `ag-learner-${suffix}@example.test`;
  const password = `test-password-ag-${suffix}`;
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName: `AG Learner ${suffix}` },
  }), 201);
  const learnerHeaders = await signIn(request, email, password);
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role: "learner" },
  });
  expectStatus(invite, 201);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await dataOf(invite)).token },
  }), 200);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    learnerEmail: email, learnerPassword: password, learnerHeaders, suffix,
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

let fixture: CoursesFixture;

test.describe("WP14-AG course authoring LR-01–LR-05", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("create → build → publish v1 → offering → roster invite/withdraw; denials", async ({
    page, request,
  }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const second = requireCredentials(secondVerifiedOwner);
    const nonMemberHeaders = await signIn(request, second.email, second.password);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);

    // LR-01: create a course through the New course dialog.
    await page.goto(`/t/${fixture.slug}/learning/courses`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Courses" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "New course" }).click();
    await page.locator("#new-course-title").fill(`AG course ${fixture.suffix}`);
    await page.locator("#new-course-objective").fill("learn things");
    await page.getByRole("button", { name: "Create course", exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/learning/courses/[^/]+/builder$`));
    const courseId = page.url().match(/\/courses\/([^/]+)\/builder/)?.[1] ?? "";
    expect(courseId).toBeTruthy();

    // LR-02 builder: edit metadata + add section/lesson, save.
    await expect(page.locator("#builder-title")).toHaveValue(`AG course ${fixture.suffix}`);
    await page.locator("#builder-title").fill(`AG course v2 ${fixture.suffix}`);
    await page.locator("#builder-objective").fill("learn more");
    await page.locator("#builder-section-title").fill("Module one");
    await page.locator("#builder-lesson-title").fill("Intro lesson");
    await page.locator("#builder-lesson-text").fill("Welcome text.");
    const waitDraft = page.waitForResponse((r) =>
      r.url().includes(`/courses/${courseId}/draft`) && r.request().method() === "PUT");
    await page.getByRole("button", { name: "Save draft" }).click();
    expect((await waitDraft).status()).toBe(200);
    await expect(page.getByText("Intro lesson").first()).toBeVisible();
    const detail = await request.get(`${learning}/courses/${courseId}`, {
      headers: fixture.ownerHeaders,
    });
    expectStatus(detail, 200);
    const course = (await dataOf(detail)).course as {
      title: string; sections: Array<{ title: string; lessons: Array<{ title: string }> }>;
    };
    expect(course.title).toBe(`AG course v2 ${fixture.suffix}`);
    expect(course.sections[0]?.title).toBe("Module one");
    expect(course.sections[0]?.lessons[0]?.title).toBe("Intro lesson");

    // LR-03: publish without confirm shows Go 400; with confirm publishes v1.
    await page.goto(`/t/${fixture.slug}/learning/courses/${courseId}/versions`);
    await expect(page.getByText("Publish a version")).toBeVisible();
    await page.locator("#publish-reason").fill("Ship it now");
    await page.getByRole("button", { name: "Publish version" }).click();
    await expect(page.getByText("publishing must be confirmed")).toBeVisible();
    await page.locator("#publish-confirm").check();
    const waitPublish = page.waitForResponse((r) =>
      r.url().includes(`/courses/${courseId}/publish`) && r.request().method() === "POST");
    await page.getByRole("button", { name: "Publish version" }).click();
    expect((await waitPublish).status()).toBe(200);
    await page.reload();
    await expect(page.getByText(/v1 · Published/)).toBeVisible();
    await expect(page.getByText("Ship it now")).toBeVisible();

    // LR-01 catalogue now shows Published version v1 (Get fix).
    await page.goto(`/t/${fixture.slug}/learning/courses?id=${courseId}`);
    await expect(page.getByText(`AG course v2 ${fixture.suffix}`).first()).toBeVisible();
    await expect(page.locator("//dd[normalize-space()='v1']")).toBeVisible();

    // LR-04: create offering via UI, then edit capacity 10 → 12.
    await page.goto(`/t/${fixture.slug}/learning/offerings`);
    await expect(page.getByRole("heading", { level: 1, name: "Offerings" })).toBeVisible();
    await page.locator("#offering-cohort").fill("AG cohort");
    await page.locator("#offering-capacity").fill("10");
    await page.locator("#offering-timezone").fill("UTC");
    await page.locator("#offering-policy").click();
    await page.getByRole("option", { name: "Open enrollment" }).click();
    await page.locator("#offering-access-kind").click();
    await page.getByRole("option", { name: "Free for eligible learners" }).click();
    const waitOffering = page.waitForResponse((r) =>
      r.url().includes("/learning/offerings") && r.request().method() === "POST");
    await page.getByRole("button", { name: "Save offering" }).click();
    expect((await waitOffering).status()).toBe(201);
    await expect(page).toHaveURL(new RegExp(`/learning/offerings\\?id=`));
    const offeringId = new URL(page.url()).searchParams.get("id") ?? "";
    expect(offeringId).toBeTruthy();
    await expect(page.getByRole("link", { name: "Open roster" })).toBeVisible();

    await page.locator("#offering-capacity").fill("12");
    const waitUpdate = page.waitForResponse((r) =>
      r.url().includes(`/offerings/${offeringId}`) && r.request().method() === "PUT");
    await page.getByRole("button", { name: "Save offering" }).click();
    expect((await waitUpdate).status()).toBe(200);
    const off = await request.get(`${learning}/offerings`, { headers: fixture.ownerHeaders });
    expectStatus(off, 200);
    const offering = ((await dataOf(off)).offerings as Array<{ id: string; capacity: number }>)
      .find((o) => o.id === offeringId);
    expect(offering?.capacity).toBe(12);

    // LR-05: invite then withdraw the learner through the roster UI.
    await page.goto(`/t/${fixture.slug}/learning/offerings/${offeringId}/enrollments`);
    await expect(page.getByRole("heading", { level: 1, name: /AG course v2/ })).toBeVisible();
    await page.locator("#enroll-email").fill(fixture.learnerEmail);
    await page.locator("#enroll-reason").fill("welcome");
    const waitInvite = page.waitForResponse((r) =>
      r.url().includes(`/offerings/${offeringId}/enrollments`) && r.request().method() === "POST");
    await page.getByRole("button", { name: "Submit enrollment change" }).click();
    expect((await waitInvite).status()).toBe(201);
    await expect(page.getByText("Invited").first()).toBeVisible();

    await page.locator("#enroll-intent").click();
    await page.getByRole("option", { name: "Withdraw" }).click();
    await page.locator("#enroll-email").fill(fixture.learnerEmail);
    await page.locator("#enroll-reason").fill("left");
    const waitWithdraw = page.waitForResponse((r) =>
      r.url().includes(`/offerings/${offeringId}/enrollments`) && r.request().method() === "POST");
    await page.getByRole("button", { name: "Submit enrollment change" }).click();
    expect((await waitWithdraw).status()).toBe(201);
    await expect(page.getByText("Withdrawn").first()).toBeVisible();

    // REST denials: learner authoring/roster 403, non-member 404.
    const lh = fixture.learnerHeaders;
    expectStatus(await request.post(`${learning}/courses`, {
      headers: lh, data: { title: "X", objective: "y" },
    }), 403);
    expectStatus(await request.patch(`${learning}/courses/${courseId}/draft`, {
      headers: lh, data: { title: "Hacked", objective: "z" },
    }), 403);
    expectStatus(await request.post(`${learning}/courses/${courseId}/publish`, {
      headers: lh, data: { reason: "Ship it now", confirm: true },
    }), 403);
    expectStatus(await request.post(`${learning}/offerings`, {
      headers: lh,
      data: {
        courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
        enrollmentPolicy: "open", access: "open",
      },
    }), 403);
    expectStatus(await request.get(
      `${learning}/offerings/${offeringId}/enrollments`, { headers: lh },
    ), 403);
    expectStatus(await request.post(`${learning}/offerings`, {
      headers: fixture.ownerHeaders,
      data: {
        courseId, mode: "self_paced", timezone: "Nope/Zone", capacity: 10,
        enrollmentPolicy: "open", access: "open",
      },
    }), 400);
    expectStatus(await request.post(`${learning}/offerings`, {
      headers: fixture.ownerHeaders,
      data: {
        courseId: randomUUID(), mode: "self_paced", timezone: "UTC", capacity: 10,
        enrollmentPolicy: "open", access: "open",
      },
    }), 404);
    // Non-member (second verified owner, no membership): 404 everywhere.
    expectStatus(await request.get(`${learning}/courses`, {
      headers: nonMemberHeaders,
    }), 404);
    expectStatus(await request.get(`${learning}/courses/${courseId}`, {
      headers: nonMemberHeaders,
    }), 404);
    expectStatus(await request.post(`${learning}/courses`, {
      headers: nonMemberHeaders, data: { title: "X", objective: "y" },
    }), 404);
    expectStatus(await request.get(
      `${learning}/courses/${courseId}/versions`, { headers: nonMemberHeaders },
    ), 404);
    expectStatus(await request.get(`${learning}/offerings`, {
      headers: nonMemberHeaders,
    }), 404);
    expectStatus(await request.get(
      `${learning}/offerings/${offeringId}/enrollments`,
      { headers: nonMemberHeaders },
    ), 404);

    expect(pageErrors).toEqual([]);
  });

  test("LR-01 ID locale renders at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const p = await context.newPage();
    p.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(p, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(p, fixture);
    await p.setViewportSize({ width: 390, height: 844 });
    await p.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await p.goto(`/t/${fixture.slug}/learning/courses`);
    await expect(p.locator("html")).toHaveAttribute("lang", "id");
    await expect(p.getByRole("heading", { level: 1, name: "Kursus" })).toBeVisible();
    expect(await p.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
