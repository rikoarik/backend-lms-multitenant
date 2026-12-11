import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type APIResponse, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AO live verification: HE-03 semester grade report (KHS).
 *
 * The fixture is seeded over REST (course publish, offering, enrolment,
 * attempt, grading, grade release, HE programme/semester/offerings, KRS)
 * because the HE screens expose no authoring controls. It then proves:
 * - REST: pre-KRS 404, submitted-not-approved 409, learner decision 403,
 *   approved KHS measured 1/2 (CS101 100/A, CS102 unmeasured) for staff and
 *   for the learner reading their own report, learner reading another
 *   learner 403, non-member 404, anonymous 403, unknown semester 404,
 *   malformed learnerId 400 (probe-ao, EXIT 0).
 * - UI (owner): semester + learner selectors render the report; the lock
 *   control answers with the honest blocked message (no lock endpoint).
 * - UI (learner): the same report loads through the semester id self-read
 *   path; without a semester the staff-grant denial is shown verbatim.
 * - ID locale at 390px without overflow; zero page errors.
 */

interface Fixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  secondHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  learnerId: string;
  learnerName: string;
  ownerId: string;
  semesterId: string;
  preKrsOwnerStatus: number;
  preKrsLearnerStatus: number;
  submittedStatus: number;
  submittedMessage: string;
  learnerDecideStatus: number;
}

function bodyData(response: APIResponse) {
  return response.json().then((body: { data?: never }) => body.data ?? body);
}

async function signInUi(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openTenant(page: Page, fixture: Fixture) {
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

async function setupFixture(request: APIRequestContext): Promise<Fixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ao-${suffix}`;
  const orgName = `Live AO ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const second = requireCredentials(secondVerifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  const secondHeaders = await signIn(request, second.email, second.password);
  const base = apiBase();
  const platformEmail = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const platformPassword = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!platformEmail || !platformPassword) {
    throw new Error("PW_PLATFORM_ADMIN_EMAIL/PASSWORD are required for the HE-03 fixture.");
  }
  const platformHeaders = await signIn(request, platformEmail, platformPassword);

  const learnerEmail = `ao-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-he03-learner";
  const learnerName = `AO Learner ${suffix}`;
  const registered = await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: learnerName },
  });
  expect([200, 201]).toContain(registered.status());
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);

  expectStatus(await request.put(`${base}/platform/modules/learning`, {
    headers: platformHeaders,
    data: {
      name: "Learning", category: "learning", description: "HE-03 test fixture",
      core: true, status: "enabled", dependencies: [],
    },
  }), 200);
  const provision = await request.post(`${base}/tenants/provision`, {
    headers: ownerHeaders,
    data: {
      organizationName: orgName, slug, preset: "higher_ed",
      ownerEmail: account.email, branchName: "Main",
    },
  });
  expectStatus(provision, 201);
  const tenantId = (await provision.json()).data.tenant.id as string;
  const planCreate = await request.post(`${base}/platform/plans`, {
    headers: platformHeaders,
    data: {
      planKey: `ao-plan-${suffix}`, planName: `AO plan ${suffix}`, currency: "IDR",
      priceMonthMinor: 15000000, trialDays: 14,
      effectiveAt: new Date(Date.now() - 10000).toISOString(), modules: ["learning"],
    },
  });
  expectStatus(planCreate, 201);
  const planId = (await planCreate.json()).data.plan.id as string;
  expectStatus(await request.post(`${base}/platform/plans/${planId}/publish`, {
    headers: platformHeaders, data: {},
  }), 200);
  const subscribe = await request.post(`${base}/platform/tenants/${tenantId}/subscription`, {
    headers: platformHeaders, data: { planVersionId: planId },
  });
  expect([200, 201]).toContain(subscribe.status());

  const invite = await request.post(`${base}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const inviteToken = (await invite.json()).data.token as string;
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: inviteToken },
  }), 200);
  const learnerMe = await request.get(`${base}/auth/me`, { headers: learnerHeaders });
  expectStatus(learnerMe, 200);
  const learnerId = (await learnerMe.json()).data.user.id as string;
  const ownerMe = await request.get(`${base}/auth/me`, { headers: ownerHeaders });
  const ownerId = (await ownerMe.json()).data.user.id as string;

  const learning = `${base}/tenants/${slug}/learning`;
  const courseCreate = await request.post(`${learning}/courses`, {
    headers: ownerHeaders,
    data: { title: `AO course ${suffix}`, objective: "khs subject", visibility: "tenant" },
  });
  expectStatus(courseCreate, 201);
  const course1 = (await courseCreate.json()).data.course.id as string;
  expectStatus(await request.put(`${learning}/courses/${course1}/draft`, {
    headers: ownerHeaders,
    data: {
      title: `AO course ${suffix}`, objective: "khs subject", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Lesson", kind: "content", required: true, durationSeconds: 60,
          blocks: [{ kind: "paragraph", title: "Content", body: "Read this." }],
        }],
      }],
    },
  }), 200);
  expectStatus(await request.post(`${learning}/courses/${course1}/publish`, {
    headers: ownerHeaders, data: { reason: "Publish course", confirm: true },
  }), 200);
  const offeringCreate = await request.post(`${learning}/offerings`, {
    headers: ownerHeaders,
    data: {
      courseId: course1, mode: "self_paced", timezone: "UTC",
      capacity: 10, enrollmentPolicy: "open", access: "open",
    },
  });
  expectStatus(offeringCreate, 201);
  const learningOffering = (await offeringCreate.json()).data.offering.id as string;
  const enroll = await request.post(`${learning}/offerings/${learningOffering}/enrollments`, {
    headers: learnerHeaders, data: { learnerEmail, action: "enroll" },
  });
  expect([200, 201]).toContain(enroll.status());

  async function question(kind: string, prompt: string, points: number, extra: object) {
    const created = await request.post(`${learning}/questions`, {
      headers: ownerHeaders,
      data: {
        courseId: course1, kind, prompt, points, status: "approved",
        difficulty: "medium", subject: "CS", ...extra,
      },
    });
    expectStatus(created, 201);
    return (await created.json()).data.question.id as string;
  }
  const essay = await question("essay", "Explain recursion.", 10, {
    options: [], correctOptions: [], acceptableAnswers: [],
  });
  const choice = await question("single_choice", "2+2?", 5, {
    options: [{ id: "a", label: "3" }, { id: "b", label: "4" }], correctOptions: ["b"],
  });
  const poolCreate = await request.post(`${learning}/pools`, {
    headers: ownerHeaders,
    data: { courseId: course1, title: "AO pool", questionIds: [essay, choice] },
  });
  expectStatus(poolCreate, 201);
  const poolId = (await poolCreate.json()).data.pool.id as string;
  const assessmentCreate = await request.post(`${learning}/assessments`, {
    headers: ownerHeaders,
    data: {
      courseId: course1, poolId, title: "AO assessment", attemptsAllowed: 1,
      timeLimitMinutes: 30, questionCount: 2, randomize: false, passScore: 50,
      release: "manual", allowedResources: [], aiRestriction: "AI disabled",
    },
  });
  expectStatus(assessmentCreate, 201);
  const assessmentId = (await assessmentCreate.json()).data.assessment.id as string;
  expectStatus(await request.post(`${learning}/assessments/${assessmentId}/publish`, {
    headers: ownerHeaders, data: { reason: "Publish assessment", confirm: true },
  }), 200);
  const attemptCreate = await request.post(`${learning}/assessments/${assessmentId}/attempts`, {
    headers: learnerHeaders, data: {},
  });
  expectStatus(attemptCreate, 201);
  const attemptId = (await attemptCreate.json()).data.attempt.id as string;
  expectStatus(await request.post(`${learning}/attempts/${attemptId}/submit`, {
    headers: learnerHeaders,
    data: {
      answers: [
        { questionId: essay, value: "A function calling itself." },
        { questionId: choice, value: "b" },
      ],
    },
  }), 200);
  expectStatus(await request.post(`${learning}/attempts/${attemptId}/grade`, {
    headers: ownerHeaders,
    data: {
      answers: [{ questionId: essay, awarded: 10, feedback: "Excellent" }],
      feedback: "", reason: "",
    },
  }), 200);
  expectStatus(await request.post(`${learning}/assessments/${assessmentId}/grades/publish`, {
    headers: ownerHeaders, data: { learnerIds: [learnerId], reason: "Release result" },
  }), 200);

  const course2Create = await request.post(`${learning}/courses`, {
    headers: ownerHeaders,
    data: { title: `AO course2 ${suffix}`, objective: "unmeasured", visibility: "tenant" },
  });
  expectStatus(course2Create, 201);
  const course2 = (await course2Create.json()).data.course.id as string;

  const he = `${base}/tenants/${slug}/higher-education`;
  const programCreate = await request.post(`${he}/programs`, {
    headers: ownerHeaders,
    data: {
      code: "IF", name: "Informatics", degreeLevel: "S1",
      totalCredits: 144, semesterCount: 8,
    },
  });
  expectStatus(programCreate, 201);
  const programId = (await programCreate.json()).data.id as string;
  const semesterCreate = await request.post(`${he}/semesters`, {
    headers: ownerHeaders,
    data: {
      programId, code: "2026-1", name: "Semester 1 2026",
      startsAt: "2026-09-01", endsAt: "2027-01-15", maxSks: 24,
      gradingScale: [
        { min: 85, label: "A" }, { min: 70, label: "B" },
        { min: 55, label: "C" }, { min: 0, label: "D" },
      ],
    },
  });
  expectStatus(semesterCreate, 201);
  const semesterId = (await semesterCreate.json()).data.id as string;
  expectStatus(await request.post(`${he}/semesters/${semesterId}/transition`, {
    headers: ownerHeaders, data: { to: "open" },
  }), 200);
  async function heOffering(code: string, title: string, sks: number, courseId: string) {
    const created = await request.post(`${he}/semesters/${semesterId}/offerings`, {
      headers: ownerHeaders, data: { courseId, code, title, sks, capacity: 30 },
    });
    expectStatus(created, 201);
    return (await created.json()).data.id as string;
  }
  const offering1 = await heOffering("CS101", "Programming Foundations", 3, course1);
  const offering2 = await heOffering("CS102", "Data Structures", 4, course2);

  const preKrsOwner = await request.get(
    `${he}/semesters/${semesterId}/khs?learnerId=${learnerId}`, { headers: ownerHeaders });
  const preKrsLearner = await request.get(
    `${he}/semesters/${semesterId}/khs`, { headers: learnerHeaders });
  const krsCreate = await request.post(`${he}/krs`, {
    headers: ownerHeaders,
    data: {
      semesterId, learnerUserId: learnerId,
      offeringIds: [offering1, offering2], note: "AO proof plan",
    },
  });
  expectStatus(krsCreate, 201);
  const krsId = (await krsCreate.json()).data.id as string;
  const submitted = await request.get(
    `${he}/semesters/${semesterId}/khs?learnerId=${learnerId}`, { headers: ownerHeaders });
  const submittedBody = await submitted.json();
  const learnerDecide = await request.post(`${he}/krs/${krsId}/decision`, {
    headers: learnerHeaders, data: { approve: true, reason: "self approve" },
  });
  expectStatus(await request.post(`${he}/krs/${krsId}/decision`, {
    headers: ownerHeaders, data: { approve: true, reason: "Approved for AO proof" },
  }), 200);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password,
    ownerHeaders, secondHeaders,
    learnerEmail, learnerPassword, learnerHeaders,
    learnerId, learnerName, ownerId, semesterId,
    preKrsOwnerStatus: preKrsOwner.status(),
    preKrsLearnerStatus: preKrsLearner.status(),
    submittedStatus: submitted.status(),
    submittedMessage: submittedBody.error?.message ?? "",
    learnerDecideStatus: learnerDecide.status(),
  };
}

let fixture: Fixture;

test.describe("WP14-AO HE-03 semester grade report", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("REST: KHS state machine, self-read and denials", async ({ request }) => {
    const he = `${apiBase()}/tenants/${fixture.slug}/higher-education`;
    const khs = `${he}/semesters/${fixture.semesterId}/khs`;

    expect(fixture.preKrsOwnerStatus).toBe(404);
    expect(fixture.preKrsLearnerStatus).toBe(404);
    expect(fixture.submittedStatus).toBe(409);
    expect(fixture.submittedMessage).toBe("the study plan is not approved yet");
    expect(fixture.learnerDecideStatus).toBe(403);

    const staffRead = await request.get(`${khs}?learnerId=${fixture.learnerId}`, {
      headers: fixture.ownerHeaders,
    });
    expectStatus(staffRead, 200);
    const staffData = await bodyData(staffRead) as {
      state: string; totalSks: number; measured: number;
      results: { code: string; scorePercent?: number; grade: string }[];
    };
    expect(staffData.state).toBe("computed");
    expect(staffData.totalSks).toBe(7);
    expect(staffData.measured).toBe(1);
    expect(staffData.results).toHaveLength(2);
    expect(staffData.results[0]).toMatchObject({ code: "CS101", scorePercent: 100, grade: "A" });
    expect(staffData.results[1]?.code).toBe("CS102");
    expect(staffData.results[1]?.scorePercent).toBeUndefined();
    expect(staffData.results[1]?.grade).toBe("");

    const selfRead = await request.get(khs, { headers: fixture.learnerHeaders });
    expectStatus(selfRead, 200);
    const selfData = await bodyData(selfRead) as { measured: number; learnerId: string };
    expect(selfData.learnerId).toBe(fixture.learnerId);
    expect(selfData.measured).toBe(1);

    const academic = await request.get(`${he}/academic`, { headers: fixture.learnerHeaders });
    expectStatus(academic, 403);
    expect((await academic.json()).error.message).toBe("academic setup requires a staff grant");

    const otherRead = await request.get(`${khs}?learnerId=${fixture.ownerId}`, {
      headers: fixture.learnerHeaders,
    });
    expectStatus(otherRead, 403);
    expect((await otherRead.json()).error.message)
      .toBe("reading another learner's report requires a staff grant");

    const nonMember = await request.get(`${khs}?learnerId=${fixture.learnerId}`, {
      headers: fixture.secondHeaders,
    });
    expectStatus(nonMember, 404);
    expect((await nonMember.json()).error.message).toBe("tenant not found");

    const anon = await request.get(`${khs}?learnerId=${fixture.learnerId}`);
    expectStatus(anon, 403);
    expect((await anon.json()).error.message).toBe("authentication required");

    const unknownSemester = await request.get(
      `${he}/semesters/${randomUUID()}/khs?learnerId=${fixture.learnerId}`,
      { headers: fixture.ownerHeaders });
    expectStatus(unknownSemester, 404);
    expect((await unknownSemester.json()).error.message).toBe("semester not found");

    const badLearner = await request.get(`${khs}?learnerId=not-a-uuid`, {
      headers: fixture.ownerHeaders,
    });
    expectStatus(badLearner, 400);
    expect((await badLearner.json()).error.message).toBe("learnerId must be a valid id");
  });

  test("owner UI: selectors render the report; lock stays blocked; reload durable", async ({ page }) => {
    const pageErrors: string[] = [];
    const writes: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    page.on("request", (outgoing) => {
      if (!outgoing.url().includes(`/tenants/${fixture.slug}/`)) return;
      if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
        writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
      }
    });

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/university/grades`);

    await expect(page.getByRole("heading", { level: 1, name: "Semester grades" })).toBeVisible();
    await expect(page.locator("#he-grades-semester")).toBeVisible();
    await page.locator("#he-grades-semester").click();
    await expect(page.getByRole("option", { name: /Informatics · Semester 1 2026/ })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.locator("#he-grades-learner")).toBeVisible();
    await page.locator("#he-grades-learner").click();
    await expect(page.getByRole("option", { name: new RegExp(fixture.learnerName) })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByText("CS101 · Programming Foundations")).toBeVisible();
    await expect(page.getByText("100", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("A", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("CS102 · Data Structures")).toBeVisible();
    await expect(page.getByText("Unmeasured results")).toBeVisible();

    await page.locator("#he-lock-reason").fill("Semester close lock");
    await page.getByRole("button", { name: /lock report/i }).click();
    await expect(
      page.getByRole("status").filter({ hasText: "Grade locking has no API endpoint yet" }),
    ).toBeVisible();

    await page.reload();
    await expect(page.getByText("CS101 · Programming Foundations")).toBeVisible();
    await expect(page.getByText("CS102 · Data Structures")).toBeVisible();
    expect(writes).toEqual([]);
    expect(pageErrors).toEqual([]);
  });

  test("learner UI: own report via semester id; denial without it", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInUi(page, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/university/grades?semester=${fixture.semesterId}`);
    await expect(page.getByRole("heading", { level: 1, name: "Semester grades" })).toBeVisible();
    await expect(page.getByText("CS101 · Programming Foundations")).toBeVisible();
    await expect(page.getByText("100", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("CS102 · Data Structures")).toBeVisible();
    await expect(page.locator("#he-grades-semester")).toHaveCount(0);
    await expect(page.locator("#he-grades-learner")).toHaveCount(0);

    await page.goto(`/t/${fixture.slug}/university/grades`);
    await expect(page.getByText("academic setup requires a staff grant", { exact: true }))
      .toBeVisible();
    await expect(page.getByText("CS101 · Programming Foundations")).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test("non-member UI: workspace denial carries no report rows", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    const second = requireCredentials(secondVerifiedOwner);
    await signInUi(page, second.email, second.password);
    await page.goto(`/t/${fixture.slug}/university/grades?semester=${fixture.semesterId}`);
    await expect(page.getByText("CS101 · Programming Foundations")).toHaveCount(0);
    await expect(page.locator("#he-grades-semester")).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the report at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const page = await context.newPage();
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await page.goto(`/t/${fixture.slug}/university/grades`);
    await expect(page.getByText("CS101 · Programming Foundations")).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    expect(await page.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
