import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AB live verification: school records SC-04/05/06/07.
 *
 * Proves against the real Go API through the real Next UI:
 * - SC-04: a rostered learner with a released 100% result computes a draft
 *   "Mathematics A" card whose Publish action is enabled; an ungraded
 *   classmate stays blocked in the UI; publishing freezes revision 1 on the
 *   server (REST-confirmed), then the UI shows Published/immutable/disabled.
 *   Learner reads and non-member publishes are denied (403/404).
 * - SC-05/SC-07: consent before verification conflicts (409); a verified +
 *   consented guardian-member sees the linked child in the portal; an empty
 *   revoke reason is a validation error; a real reason revokes the link in
 *   the UI and REST, and the portal then shows no linked child.
 * - SC-06: tuition fails closed end-to-end — the UI shows the adapter error
 *   state (never an invented balance) and REST returns 503 for owner reads
 *   and invoice creation, 403 for the learner, 404 for a non-member.
 * - ID locale renders at 390px without overflow; zero page errors.
 */

interface SchoolFixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  learnerHeaders: Record<string, string>;
  termId: string;
  classId: string;
  gradedLearnerId: string;
  gradedLearnerName: string;
  ungradedLearnerName: string;
  guardianEmail: string;
  guardianPassword: string;
  guardianId: string;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function makeMember(
  request: APIRequestContext,
  slug: string,
  ownerHeaders: Record<string, string>,
  kind: string,
  role: "learner" | "guardian",
  displayName: string,
) {
  const email = `ab-${kind}-${randomUUID().slice(0, 8)}@example.test`;
  const password = "test-password-school-records";
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName },
  }), 201);
  const headers = await signIn(request, email, password);
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role },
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

async function setupFixture(request: APIRequestContext): Promise<SchoolFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ab-${suffix}`;
  const orgName = `Live AB ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const base = apiBase();
  const school = `${base}/tenants/${slug}/school`;
  const learning = `${base}/tenants/${slug}/learning`;
  const dates = { startsAt: "2026-07-01", endsAt: "2027-06-30" };
  const gradingScale = [{ min: 90, label: "A" }, { min: 0, label: "D" }];

  const post = async (url: string, data: object, headers = ownerHeaders) => {
    const response = await request.post(url, { headers, data });
    return response;
  };
  const year = await post(`${school}/academic-years`, { name: "2026/2027", ...dates, gradingScale });
  expectStatus(year, 201);
  const yearId = (await dataOf(year)).id as string;
  expectStatus(await post(`${school}/academic-years/${yearId}/transition`, { to: "open" }), 200);
  const term = await post(`${school}/terms`, {
    academicYearId: yearId, name: "Semester 1", sequence: 1, ...dates, gradingScale,
  });
  expectStatus(term, 201);
  const termId = (await dataOf(term)).id as string;
  expectStatus(await post(`${school}/terms/${termId}/transition`, { to: "active" }), 200);

  // Graded subject: a real course whose released result feeds the class card.
  const courseRes = await post(`${learning}/courses`, {
    title: `AB course ${suffix}`, objective: "Graded subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  expectStatus(await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: `AB course ${suffix}`, objective: "Graded subject", visibility: "tenant",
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

  const classroom = await post(`${school}/classes`, {
    termId, name: "Grade 7A", room: "Room 7A", capacity: 30,
    subjects: [{ name: "Mathematics", courseId }],
  });
  expectStatus(classroom, 201);
  const classId = (await dataOf(classroom)).id as string;

  const gradedName = `AB graded ${suffix}`;
  const learner = await makeMember(request, slug, ownerHeaders, "learner", "learner", gradedName);
  const ungradedName = `AB ungraded ${suffix}`;
  const ungraded = await makeMember(request, slug, ownerHeaders, "ungraded", "learner", ungradedName);
  const guardian = await makeMember(request, slug, ownerHeaders, "guardian", "guardian", `AB guardian ${suffix}`);
  for (const member of [learner, ungraded]) {
    expectStatus(await post(`${school}/classes/${classId}/roster`,
      { userId: member.userId, role: "learner" }), 201);
  }
  expectStatus(await post(`${learning}/offerings/${offeringId}/enrollments`,
    { learnerEmail: learner.email, action: "enroll" }, learner.headers), 201);

  const question = await post(`${learning}/questions`, {
    courseId, kind: "single_choice", prompt: "Nearest planet?",
    options: [{ id: "a", label: "Venus" }, { id: "b", label: "Mercury" }],
    correctOptions: ["b"], points: 5, status: "approved", difficulty: "easy",
  });
  expectStatus(question, 201);
  const questionId = ((await dataOf(question)).question as { id: string }).id;
  const pool = await post(`${learning}/pools`, { courseId, title: "AB pool", questionIds: [questionId] });
  expectStatus(pool, 201);
  const poolId = ((await dataOf(pool)).pool as { id: string }).id;
  const assessment = await post(`${learning}/assessments`, {
    courseId, poolId, title: "AB assessment", attemptsAllowed: 1, timeLimitMinutes: 30,
    questionCount: 1, randomize: false, passScore: 80, release: "manual",
    allowedResources: [], aiRestriction: "AI disabled",
  });
  expectStatus(assessment, 201);
  const assessmentId = ((await dataOf(assessment)).assessment as { id: string }).id;
  expectStatus(await post(`${learning}/assessments/${assessmentId}/publish`,
    { reason: "Publish assessment", confirm: true }), 200);
  const started = await post(`${learning}/assessments/${assessmentId}/attempts`, {}, learner.headers);
  expectStatus(started, 201);
  const attemptId = ((await dataOf(started)).attempt as { id: string }).id;
  expectStatus(await post(`${learning}/attempts/${attemptId}/submit`,
    { answers: [{ questionId, value: "b" }] }, learner.headers), 200);
  expectStatus(await post(`${learning}/assessments/${assessmentId}/grades/publish`,
    { learnerIds: [learner.userId], reason: "Release result" }), 200);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    learnerHeaders: learner.headers, termId, classId,
    gradedLearnerId: learner.userId, gradedLearnerName: gradedName,
    ungradedLearnerName: ungradedName,
    guardianEmail: guardian.email, guardianPassword: guardian.password, guardianId: guardian.userId,
  };
}

async function signInUi(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openTenant(page: Page, fixture: SchoolFixture) {
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

async function chooseOption(page: Page, label: string, optionPattern: RegExp) {
  await page.getByLabel(label, { exact: true }).click();
  await page.getByRole("option", { name: optionPattern }).click();
}

test.describe("WP14-AB school records SC-04/05/06/07", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("SC-04 publishes the graded card from the UI and blocks the ungraded one", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const school = `${apiBase()}/tenants/${fixture.slug}/school`;
    const cardsURL = `${school}/terms/${fixture.termId}/report-cards`;
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    expectStatus(await request.get(cardsURL, { headers: fixture.learnerHeaders }), 403);
    const second = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, second.email, second.password);
    expectStatus(await request.get(cardsURL, { headers: secondHeaders }), 404);
    expectStatus(await request.post(
      `${cardsURL}/${fixture.gradedLearnerId}/publish`, { headers: fixture.learnerHeaders, data: {} },
    ), 403);

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/school/report-cards`);
    await expect(page.getByRole("heading", { level: 1, name: "Report cards" })).toBeVisible();

    const gradedRow = page.getByRole("row").filter({ hasText: fixture.gradedLearnerName });
    await expect(gradedRow).toContainText("Mathematics A");
    await expect(gradedRow).toContainText("Draft");
    const publish = page.getByRole("button", { name: "Publish card" });

    // The ungraded classmate cannot be published from this screen.
    await chooseOption(page, "Learner", new RegExp(fixture.ungradedLearnerName));
    await expect(page.getByText(/ungraded subject, so it cannot be published/)).toBeVisible();
    await expect(publish).toBeDisabled();

    await chooseOption(page, "Learner", new RegExp(fixture.gradedLearnerName));
    await expect(publish).toBeEnabled();
    await page.locator("#rc-reason").fill("Term results approved by the principal");
    const published = page.waitForResponse((response) =>
      response.url().endsWith(`/report-cards/${fixture.gradedLearnerId}/publish`)
      && response.request().method() === "POST");
    await publish.click();
    expect((await published).status()).toBe(200);

    const cards = await request.get(cardsURL, { headers: fixture.ownerHeaders });
    expectStatus(cards, 200);
    const cardList = (await dataOf(cards)).cards as Array<Record<string, unknown>>;
    const stored = cardList.find((card) => card.learnerId === fixture.gradedLearnerId);
    expect(stored).toMatchObject({ state: "published", revision: 1 });
    expect(stored?.subjects).toEqual([
      expect.objectContaining({ subject: "Mathematics", scorePercent: 100, grade: "A" }),
    ]);

    await expect(page.getByRole("row").filter({ hasText: fixture.gradedLearnerName }))
      .toContainText("Published");
    await expect(page.getByText(/already published and immutable/)).toBeVisible();
    await expect(publish).toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("SC-05 revokes in the UI after the guardian portal grants access", async ({ page, request, browser }) => {
    const fixture = await setupFixture(request);
    const school = `${apiBase()}/tenants/${fixture.slug}/school`;
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    const link = await request.post(`${school}/guardians`, {
      headers: fixture.ownerHeaders,
      data: { guardianUserId: fixture.guardianId, learnerUserId: fixture.gradedLearnerId, relationship: "mother" },
    });
    expectStatus(link, 201);
    const linkId = (await dataOf(link)).id as string;
    expectStatus(await request.post(`${school}/guardians/${linkId}/consent`, {
      headers: fixture.ownerHeaders, data: { granted: true },
    }), 409);
    expectStatus(await request.get(`${school}/guardians`, { headers: fixture.learnerHeaders }), 403);

    const guardianContext = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const guardianPage = await guardianContext.newPage();
    guardianPage.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(guardianPage, fixture.guardianEmail, fixture.guardianPassword);
    await openTenant(guardianPage, fixture);
    await guardianPage.goto(`/t/${fixture.slug}/guardian`);
    await expect(guardianPage.getByText("No linked child")).toBeVisible();

    expectStatus(await request.post(`${school}/guardians/${linkId}/verify`, {
      headers: fixture.ownerHeaders, data: {},
    }), 200);
    expectStatus(await request.post(`${school}/guardians/${linkId}/consent`, {
      headers: fixture.ownerHeaders, data: { granted: true },
    }), 200);

    await guardianPage.reload();
    await expect(guardianPage.getByRole("heading", { level: 1, name: fixture.gradedLearnerName }))
      .toBeVisible();
    await expect(guardianPage.getByText("Mathematics")).toBeVisible();
    // The portal's released-result DTO carries no grade band (score only),
    // so the adapter renders "—" for the grade while marking it Published.
    await expect(guardianPage.getByText("Published", { exact: true })).toBeVisible();
    await expect(guardianPage.getByText(/unavailable/i).first()).toBeVisible();

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/school/guardians`);
    await expect(page.getByRole("heading", { level: 1, name: "Guardian links" })).toBeVisible();
    const row = page.getByRole("row").filter({ hasText: fixture.gradedLearnerName });
    await expect(row).toContainText("Granted");
    await expect(row).toContainText("Verified");

    const revoke = page.getByRole("button", { name: "Revoke link" });
    await revoke.click();
    await expect(page.getByText("A revocation reason is required.").first()).toBeVisible();
    const stillVerified = await request.get(`${school}/guardians`, { headers: fixture.ownerHeaders });
    expectStatus(stillVerified, 200);
    expect(((await dataOf(stillVerified)).guardians as Array<Record<string, unknown>>)[0])
      .toMatchObject({ state: "verified", consentState: "granted" });

    await page.locator("#gl-reason").fill("Household change confirmed by guardian");
    const revoked = page.waitForResponse((response) =>
      response.url().endsWith(`/guardians/${linkId}/revoke`) && response.request().method() === "POST");
    await revoke.click();
    expect((await revoked).status()).toBe(200);
    const after = await request.get(`${school}/guardians`, { headers: fixture.ownerHeaders });
    expect(((await dataOf(after)).guardians as Array<Record<string, unknown>>)[0])
      .toMatchObject({ state: "revoked" });
    await expect(page.getByRole("row").filter({ hasText: fixture.gradedLearnerName }))
      .toContainText("Revoked");

    await guardianPage.reload();
    await expect(guardianPage.getByText("No linked child")).toBeVisible();
    await guardianContext.close();

    await page.setViewportSize({ width: 390, height: 844 });
    await page.context().addCookies([{
      name: "lms.locale", value: "id", url: new URL(page.url()).origin,
    }]);
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });

  test("SC-06 tuition fails closed in the UI and at REST", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const school = `${apiBase()}/tenants/${fixture.slug}/school`;
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    expectStatus(await request.get(`${school}/tuition`, { headers: fixture.ownerHeaders }), 503);
    expectStatus(await request.post(`${school}/tuition/invoices`, {
      headers: fixture.ownerHeaders,
      data: {
        learnerUserId: fixture.gradedLearnerId, period: "2026-07", kind: "tuition",
        description: "July tuition", dueAt: "2026-07-10",
      },
    }), 503);
    expectStatus(await request.get(`${school}/tuition`, { headers: fixture.learnerHeaders }), 403);
    const second = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, second.email, second.password);
    expectStatus(await request.get(`${school}/tuition`, { headers: secondHeaders }), 404);

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/school/tuition`);
    await expect(page.getByRole("heading", { level: 1, name: "Something went wrong" })).toBeVisible();
    await expect(page.getByText(/commerce invoice adapter is not configured/)).toBeVisible();
    await expect(page.getByRole("button", { name: /try again/i })).toBeVisible();
    await expect(page.getByText(/outstanding/i)).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });
});
