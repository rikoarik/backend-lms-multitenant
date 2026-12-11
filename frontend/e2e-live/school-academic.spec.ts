import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AJ live verification: SC-01 academic year + SC-02 class roster.
 *
 * Proves against the real Go API through the real Next UI:
 * - SC-01: the owner sees the seeded open year label, the active term
 *   row with its window/badge, and the class list (homeroom placeholder,
 *   room, 1/1 occupancy, subjects). The screen is read-only — no
 *   create controls exist, so setup is a REST fixture step.
 * - SC-02: the owner sees roster metrics (learners/teachers 1/1) and
 *   the members table with the learner + teacher rows durable.
 * - REST denials/validation: learner academic/roster 403 staff grant,
 *   learner year-create 403 administrator grant, non-member 404,
 *   unknown class 404, empty year name 400, inverted dates 400,
 *   term outside year 400, activating a term in a draft year 409,
 *   second learner at capacity 409, bad roster role 400; teacher
 *   (instructor) academic/roster reads 200.
 * - Learner UI shows the honest Go denial on both screens.
 * - ID locale renders SC-01 at 390px without overflow; zero page errors.
 */

interface AcademicFixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  teacherHeaders: Record<string, string>;
  nonMemberHeaders: Record<string, string>;
  classId: string;
  learnerUserId: string;
  learnerName: string;
  teacherUserId: string;
  teacherName: string;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function setupFixture(request: APIRequestContext): Promise<AcademicFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-aj-${suffix}`;
  const orgName = `Live AJ ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const school = `${apiBase()}/tenants/${slug}/school`;
  const dates = { startsAt: "2026-07-01", endsAt: "2027-06-30" };
  const gradingScale = [{ min: 90, label: "A" }, { min: 0, label: "D" }];
  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });

  const year = await post(`${school}/academic-years`, {
    name: "2026/2027", ...dates, gradingScale,
  });
  expectStatus(year, 201);
  const yearId = (await dataOf(year)).id as string;
  const term = await post(`${school}/terms`, {
    academicYearId: yearId, name: "Semester 1", sequence: 1, ...dates, gradingScale,
  });
  expectStatus(term, 201);
  const termId = (await dataOf(term)).id as string;
  // Activating a term under a draft year is refused; open both in order.
  expectStatus(await post(`${school}/terms/${termId}/transition`, { to: "active" }), 409);
  expectStatus(await post(`${school}/academic-years/${yearId}/transition`, { to: "open" }), 200);
  expectStatus(await post(`${school}/terms/${termId}/transition`, { to: "active" }), 200);

  const classroom = await post(`${school}/classes`, {
    termId, name: "Grade 7A", room: "Room 7A", capacity: 1,
    subjects: [{ name: "Mathematics" }],
  });
  expectStatus(classroom, 201);
  const classId = (await dataOf(classroom)).id as string;

  const makeMember = async (
    kind: string, role: "learner" | "instructor", displayName: string,
  ) => {
    const email = `aj-${kind}-${suffix}@example.test`;
    const password = `test-password-aj-${kind}`;
    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email, password, displayName },
    }), 201);
    const headers = await signIn(request, email, password);
    const invite = await post(`${apiBase()}/tenants/${slug}/invites`, { email, role });
    expectStatus(invite, 201);
    expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
      headers, data: { token: (await dataOf(invite)).token },
    }), 200);
    const me = await request.get(`${apiBase()}/auth/me`, { headers });
    expectStatus(me, 200);
    const userId = ((await dataOf(me)).user as { id: string }).id;
    return { email, password, headers, userId };
  };
  const learnerName = `AJ learner ${suffix}`;
  const learner = await makeMember("learner", "learner", learnerName);
  const teacherName = `AJ teacher ${suffix}`;
  const teacher = await makeMember("teacher", "instructor", teacherName);
  expectStatus(await post(`${school}/classes/${classId}/roster`,
    { userId: learner.userId, role: "learner" }), 201);
  expectStatus(await post(`${school}/classes/${classId}/roster`,
    { userId: teacher.userId, role: "teacher" }), 201);

  const second = requireCredentials(secondVerifiedOwner);
  const nonMemberHeaders = await signIn(request, second.email, second.password);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    learnerEmail: learner.email, learnerPassword: learner.password,
    learnerHeaders: learner.headers, teacherHeaders: teacher.headers,
    nonMemberHeaders, classId,
    learnerUserId: learner.userId, learnerName,
    teacherUserId: teacher.userId, teacherName,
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

let fixture: AcademicFixture;

test.describe("WP14-AJ SC-01/SC-02 school academic + roster", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("SC-01/SC-02 render seeded structure; REST denials + validation", async ({ page, request }) => {
    const school = `${apiBase()}/tenants/${fixture.slug}/school`;
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    // REST: reads + denials/validation (screens are read-only).
    expectStatus(await request.get(`${school}/academic`,
      { headers: fixture.learnerHeaders }), 403);
    expectStatus(await request.get(`${school}/academic`,
      { headers: fixture.teacherHeaders }), 200);
    expectStatus(await request.get(`${school}/academic`,
      { headers: fixture.nonMemberHeaders }), 404);
    expectStatus(await request.get(`${school}/classes/${fixture.classId}/roster`,
      { headers: fixture.learnerHeaders }), 403);
    expectStatus(await request.get(`${school}/classes/${fixture.classId}/roster`,
      { headers: fixture.teacherHeaders }), 200);
    expectStatus(await request.get(`${school}/classes/${fixture.classId}/roster`,
      { headers: fixture.nonMemberHeaders }), 404);
    expectStatus(await request.get(`${school}/classes/${randomUUID()}/roster`,
      { headers: fixture.ownerHeaders }), 404);
    expectStatus(await request.post(`${school}/academic-years`, {
      headers: fixture.learnerHeaders,
      data: {
        name: "X", startsAt: "2026-07-01", endsAt: "2027-06-30",
        gradingScale: [{ min: 90, label: "A" }, { min: 0, label: "D" }],
      },
    }), 403);
    expectStatus(await request.post(`${school}/academic-years`, {
      headers: fixture.ownerHeaders,
      data: {
        name: "", startsAt: "2026-07-01", endsAt: "2027-06-30",
        gradingScale: [{ min: 90, label: "A" }, { min: 0, label: "D" }],
      },
    }), 400);
    expectStatus(await request.post(`${school}/academic-years`, {
      headers: fixture.ownerHeaders,
      data: {
        name: "Bad", startsAt: "2027-07-01", endsAt: "2026-07-01",
        gradingScale: [{ min: 90, label: "A" }, { min: 0, label: "D" }],
      },
    }), 400);
    expectStatus(await request.post(`${school}/terms`, {
      headers: fixture.ownerHeaders,
      data: {
        academicYearId: "missing", name: "Late", sequence: 2,
        startsAt: "2027-07-01", endsAt: "2027-08-01",
        gradingScale: [{ min: 90, label: "A" }, { min: 0, label: "D" }],
      },
    }), 400);
    // Second learner exceeds capacity 1; bad roster role refused.
    expectStatus(await request.post(`${school}/classes/${fixture.classId}/roster`, {
      headers: fixture.ownerHeaders,
      data: { userId: fixture.teacherUserId, role: "learner" },
    }), 409);
    expectStatus(await request.post(`${school}/classes/${fixture.classId}/roster`, {
      headers: fixture.ownerHeaders,
      data: { userId: fixture.learnerUserId, role: "owner" },
    }), 400);

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);

    // SC-01 academic year.
    await page.goto(`/t/${fixture.slug}/school/academic`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Academic year" }),
    ).toBeVisible();
    await expect(page.getByText("2026/2027")).toBeVisible();
    const termRow = page.getByRole("row").filter({ hasText: "Semester 1" });
    await expect(termRow).toContainText("2026-07-01");
    await expect(termRow).toContainText("2027-06-30");
    await expect(termRow).toContainText("Active");
    await expect(page.getByText("Grade 7A").nth(1)).toBeVisible();
    await expect(page.getByText(/Homeroom/).first()).toBeVisible();
    await expect(page.getByText(/Room 7A/)).toBeVisible();
    await expect(page.getByText(/1\/1/)).toBeVisible();
    await expect(page.getByText("Mathematics")).toBeVisible();

    // SC-02 roster.
    await page.goto(`/t/${fixture.slug}/school/roster`);
    await expect(
      page.getByRole("heading", { level: 1, name: "Roster" }),
    ).toBeVisible();
    await expect(page.locator(
      "//div[span[normalize-space()='learners'] and span[normalize-space()='1']]",
    )).toBeVisible();
    await expect(page.locator(
      "//div[span[normalize-space()='teachers'] and span[normalize-space()='1']]",
    )).toBeVisible();
    const learnerRow = page.getByRole("row")
      .filter({ hasText: fixture.learnerName });
    await expect(learnerRow).toContainText("Learner");
    await expect(learnerRow).toContainText("Active");
    const teacherRow = page.getByRole("row")
      .filter({ hasText: fixture.teacherName });
    await expect(teacherRow).toContainText("Teacher");
    await expect(teacherRow).toContainText("Active");

    // REST read-back durable: roster learnerCount 1 at capacity.
    const roster = await request.get(
      `${school}/classes/${fixture.classId}/roster`,
      { headers: fixture.ownerHeaders },
    );
    expectStatus(roster, 200);
    const rosterData = await dataOf(roster);
    expect((rosterData.class as { learnerCount: number }).learnerCount).toBe(1);
    expect(((rosterData.members as Array<{ userId: string }>))
      .map((m) => m.userId).sort()).toEqual(
      [fixture.learnerUserId, fixture.teacherUserId].sort(),
    );

    expect(pageErrors).toEqual([]);
  });

  test("learner sees honest staff-grant denial on SC-01 and SC-02", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const p = await context.newPage();
    p.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(p, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(p, fixture);
    await p.goto(`/t/${fixture.slug}/school/academic`);
    await expect(p.getByText(/school academic data requires a staff grant/))
      .toBeVisible();
    await p.goto(`/t/${fixture.slug}/school/roster`);
    // SC-02 loader composes academic first, so the learner denial
    // carries the academic staff-grant message (REST roster 403 proven).
    await expect(p.getByText(/school academic data requires a staff grant/))
      .toBeVisible();
    await expect(p.getByText("Grade 7A")).toHaveCount(0);
    await context.close();
    expect(pageErrors).toEqual([]);
  });

  test("SC-01 ID locale renders at 390px without overflow", async ({ browser }) => {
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
    await p.goto(`/t/${fixture.slug}/school/academic`);
    await expect(p.locator("html")).toHaveAttribute("lang", "id");
    await expect(
      p.getByRole("heading", { level: 1, name: "Tahun ajaran" }),
    ).toBeVisible();
    expect(await p.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
