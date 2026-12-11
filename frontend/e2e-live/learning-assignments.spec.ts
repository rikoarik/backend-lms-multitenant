import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AE live verification: LR-08 assignment editing and LE-08.
 *
 * Proves against the real Go API through the real Next UI:
 * - The owner edits an assignment (title, instructions, late policy,
 *   rubric criterion) on LR-08 and saves; the saved values are durable
 *   in a REST read-back. Rubric weights off 100 disable Save in the UI.
 * - An enrolled learner writes a response on LE-08 and saves it; the
 *   text persists across a reload (seeded from the submission DTO).
 * - Staff grade (REST fixture step: these screens expose no grading
 *   control) → learner reload shows grade + feedback; a further learner
 *   save is refused with Go's 409 "a graded submission can no longer
 *   be edited".
 * - Learner reads of staff endpoints and staff saves are denied
 *   (403 REST + UI error state), non-members 404; unenrolled members
 *   get 403 on learner view/submit; draft assignments 404 to learners;
 *   closed assignments stay readable (200) but refuse submissions (409).
 * - ID locale renders LR-08 at 390px without overflow.
 */

interface AssignmentFixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  learnerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  unenrolledHeaders: Record<string, string>;
  courseId: string;
  assignmentId: string;
  draftAssignmentId: string;
  closedAssignmentId: string;
  assignmentTitle: string;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

function rubric() {
  return [
    {
      id: "", criterion: "Depth", weight: 60,
      levels: [
        { label: "Poor", descriptor: "Superficial" },
        { label: "Good", descriptor: "Solid" },
      ],
    },
    {
      id: "", criterion: "Clarity", weight: 40,
      levels: [
        { label: "Poor", descriptor: "Unclear" },
        { label: "Good", descriptor: "Clear" },
      ],
    },
  ];
}

async function setupFixture(request: APIRequestContext): Promise<AssignmentFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-ae-${suffix}`;
  const orgName = `Live AE ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learning = `${apiBase()}/tenants/${slug}/learning`;

  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });
  const courseRes = await post(`${learning}/courses`, {
    title: `AE course ${suffix}`, objective: "assignment subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  expectStatus(await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: `AE course ${suffix}`, objective: "assignment subject", visibility: "tenant",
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

  const makeMember = async (label: string, role: string) => {
    const email = `${label}-${suffix}@example.test`;
    const password = `test-password-${label}`;
    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email, password, displayName: `${label} ${suffix}` },
    }), 201);
    const headers = await signIn(request, email, password);
    const invite = await post(`${apiBase()}/tenants/${slug}/invites`, { email, role });
    expectStatus(invite, 201);
    expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
      headers, data: { token: (await dataOf(invite)).token },
    }), 200);
    return { email, password, headers };
  };

  const learner = await makeMember("ae-learner", "learner");
  const unenrolled = await makeMember("ae-unenrolled", "learner");

  const offeringRes = await post(`${learning}/offerings`, {
    courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
    enrollmentPolicy: "open", access: "open",
  });
  expectStatus(offeringRes, 201);
  const offeringId = ((await dataOf(offeringRes)).offering as { id: string }).id;
  expectStatus(await request.post(
    `${learning}/offerings/${offeringId}/enrollments`,
    { headers: learner.headers, data: { learnerEmail: learner.email, action: "enroll" } },
  ), 201);

  const assignmentBody = (over: Record<string, unknown> = {}) => ({
    courseId, title: `AE essay assignment ${suffix}`,
    instructions: "Write about cells.", status: "open",
    dueAt: "2026-12-20T00:00:00Z", timezone: "Asia/Jakarta",
    latePolicy: "10% per day", feedbackMode: "text", rubric: rubric(),
    ...over,
  });

  const assignmentTitle = `AE essay assignment ${suffix}`;
  const assignment = await post(`${learning}/assignments`, assignmentBody());
  expectStatus(assignment, 201);
  const assignmentId = ((await dataOf(assignment)).assignment as { id: string }).id;

  const draft = await post(`${learning}/assignments`, assignmentBody({
    title: `AE draft assignment ${suffix}`, status: "draft",
  }));
  expectStatus(draft, 201);
  const draftAssignmentId = ((await dataOf(draft)).assignment as { id: string }).id;

  const closed = await post(`${learning}/assignments`, assignmentBody({
    title: `AE closed assignment ${suffix}`, status: "closed",
  }));
  expectStatus(closed, 201);
  const closedAssignmentId = ((await dataOf(closed)).assignment as { id: string }).id;

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    learnerHeaders: learner.headers,
    learnerEmail: learner.email, learnerPassword: learner.password,
    unenrolledHeaders: unenrolled.headers,
    courseId, assignmentId, draftAssignmentId, closedAssignmentId, assignmentTitle,
  };
}

type AssignmentView = {
  title: string; instructions: string; latePolicy: string; status: string;
  rubric: Array<{ criterion: string; weight: number }>;
};

async function savedAssignment(
  request: APIRequestContext, fixture: AssignmentFixture,
): Promise<AssignmentView> {
  const response = await request.get(
    `${apiBase()}/tenants/${fixture.slug}/learning/assignments/${fixture.assignmentId}`,
    { headers: fixture.ownerHeaders },
  );
  expectStatus(response, 200);
  return (await dataOf(response)).assignment as AssignmentView;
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

let fixture: AssignmentFixture;

test.describe("WP14-AE assignments LR-08/LE-08", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("owner edits assignment; learner submits; staff grades; denials", async ({
    page, request, browser,
  }) => {
    const learning = `${apiBase()}/tenants/${fixture.slug}/learning`;
    const second = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, second.email, second.password);
    const aid = fixture.assignmentId;
    const learnerURL = `${learning}/assignments/${aid}/learner`;
    const submissionsURL = `${learning}/assignments/${aid}/submissions`;

    // REST text: the learner assignment view is enrollment-gated, staff
    // endpoints are role-gated, non-members 404, draft assignments are
    // invisible to learners, closed ones readable but not writable.
    expectStatus(await request.get(learnerURL, { headers: fixture.learnerHeaders }), 200);
    expectStatus(await request.get(learnerURL, { headers: fixture.ownerHeaders }), 403);
    expectStatus(await request.get(learnerURL, { headers: secondHeaders }), 404);
    expectStatus(await request.get(learnerURL, {
      headers: fixture.unenrolledHeaders,
    }), 403);
    expectStatus(await request.post(submissionsURL, {
      headers: fixture.unenrolledHeaders,
      data: { text: "Unenrolled learner trying to submit work here." },
    }), 403);
    expectStatus(await request.get(
      `${learning}/assignments/${fixture.draftAssignmentId}/learner`,
      { headers: fixture.learnerHeaders },
    ), 404);
    expectStatus(await request.post(
      `${learning}/assignments/${fixture.draftAssignmentId}/submissions`,
      { headers: fixture.learnerHeaders, data: { text: "Draft assignment submission text." } },
    ), 404);
    expectStatus(await request.get(
      `${learning}/assignments/${fixture.closedAssignmentId}/learner`,
      { headers: fixture.learnerHeaders },
    ), 200);
    expectStatus(await request.post(
      `${learning}/assignments/${fixture.closedAssignmentId}/submissions`,
      { headers: fixture.learnerHeaders, data: { text: "Closed assignment submission text." } },
    ), 409);

    const staffBody = {
      courseId: fixture.courseId, title: "Denied edit", instructions: "Nope.",
      status: "open", dueAt: "2026-12-20T00:00:00Z", timezone: "Asia/Jakarta",
      latePolicy: "10% per day", feedbackMode: "text", rubric: rubric(),
    };
    expectStatus(await request.get(`${learning}/assignments/${aid}`, {
      headers: fixture.learnerHeaders,
    }), 403);
    expectStatus(await request.get(`${learning}/assignments/${aid}`, {
      headers: secondHeaders,
    }), 404);
    expectStatus(await request.get(`${learning}/assignments?courseId=${fixture.courseId}`, {
      headers: fixture.learnerHeaders,
    }), 403);
    expectStatus(await request.get(`${learning}/assignments?courseId=${fixture.courseId}`, {
      headers: secondHeaders,
    }), 404);
    expectStatus(await request.put(`${learning}/assignments/${aid}`, {
      headers: fixture.learnerHeaders, data: staffBody,
    }), 403);
    expectStatus(await request.put(`${learning}/assignments/${aid}`, {
      headers: secondHeaders, data: staffBody,
    }), 404);
    expectStatus(await request.post(`${learning}/assignments`, {
      headers: fixture.learnerHeaders, data: staffBody,
    }), 403);
    expectStatus(await request.post(`${learning}/assignments`, {
      headers: secondHeaders, data: staffBody,
    }), 404);
    expectStatus(await request.get(submissionsURL, {
      headers: fixture.learnerHeaders,
    }), 403);
    expectStatus(await request.get(submissionsURL, {
      headers: secondHeaders,
    }), 404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto(`/t/${fixture.slug}/learning/assignments?id=${aid}`);
    await expect(page.getByRole("heading", { level: 1, name: "Assignments" })).toBeVisible();
    await expect(page.locator("#assignment-title")).toHaveValue(fixture.assignmentTitle);

    // Rubric weights off 100 gate Save in the UI.
    await page.locator("#rubric-weight-rubric-0").fill("50");
    await expect(page.getByRole("button", { name: "Save assignment" })).toBeDisabled();
    await page.locator("#rubric-weight-rubric-0").fill("60");
    await expect(page.getByRole("button", { name: "Save assignment" })).toBeEnabled();

    const newTitle = `${fixture.assignmentTitle} v2`;
    await page.locator("#assignment-title").fill(newTitle);
    await page.locator("#assignment-instructions").fill("Write about plant cells.");
    await page.locator("#assignment-late").fill("5% per day");
    await page.locator("#rubric-criterion-rubric-0").fill("Depth of analysis");
    const waitForSave = () => page.waitForResponse((response) =>
      response.url().includes(`/assignments/${aid}`)
      && response.request().method() === "PUT");
    const saved = waitForSave();
    await page.getByRole("button", { name: "Save assignment" }).click();
    expect((await saved).status()).toBe(200);
    expectStatus(await request.get(`${learning}/assignments/${aid}`, {
      headers: fixture.ownerHeaders,
    }), 200);
    const stored = await savedAssignment(request, fixture);
    expect(stored.title).toBe(newTitle);
    expect(stored.instructions).toBe("Write about plant cells.");
    expect(stored.latePolicy).toBe("5% per day");
    expect(stored.rubric[0]?.criterion).toBe("Depth of analysis");
    await expect(page.locator("#assignment-title")).toHaveValue(newTitle);

    // Learner writes and saves a response; it persists across reload.
    const learnerContext = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const learnerPage = await learnerContext.newPage();
    learnerPage.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(learnerPage, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(learnerPage, fixture);
    await learnerPage.goto(`/t/${fixture.slug}/learn/assignments/${aid}`);
    await expect(learnerPage.getByRole("heading", { level: 1, name: newTitle })).toBeVisible();
    const responseText = "Cells are the basic unit of life and structure in organisms.";
    await learnerPage.locator("#assignment-text").fill(responseText);
    const waitForSubmit = () => learnerPage.waitForResponse((response) =>
      response.url().includes(`/assignments/${aid}/submissions`)
      && response.request().method() === "POST");
    const submitted = waitForSubmit();
    await learnerPage.getByRole("button", { name: "Save draft" }).click();
    expect((await submitted).status()).toBe(200);
    await learnerPage.reload();
    await expect(learnerPage.locator("#assignment-text")).toHaveValue(responseText);

    // Staff grade (REST fixture step) → learner sees grade + feedback,
    // and a further learner save is refused with Go's 409.
    const subsRes = await request.get(submissionsURL, { headers: fixture.ownerHeaders });
    expectStatus(subsRes, 200);
    const subs = ((await dataOf(subsRes)).submissions ?? []) as Array<{ id: string }>;
    expect(subs.length).toBeGreaterThan(0);
    const submissionId = subs[0]!.id;
    const gradeURL = `${learning}/submissions/${submissionId}/grade`;
    expectStatus(await request.post(gradeURL, {
      headers: fixture.learnerHeaders,
      data: { score: 10, feedback: "x", reason: "" },
    }), 403);
    expectStatus(await request.post(gradeURL, {
      headers: secondHeaders,
      data: { score: 10, feedback: "x", reason: "" },
    }), 404);
    expectStatus(await request.post(gradeURL, {
      headers: fixture.ownerHeaders,
      data: { score: 88, feedback: "Solid explanation", reason: "" },
    }), 200);

    await learnerPage.reload();
    await expect(learnerPage.getByText("Solid explanation")).toBeVisible();
    await expect(learnerPage.getByText("Grade: 88")).toBeVisible();
    await expect(learnerPage.locator("#assignment-text")).toHaveValue(responseText);

    await learnerPage.locator("#assignment-text").fill("Trying to edit after grading should fail now.");
    const refused = waitForSubmit();
    await learnerPage.getByRole("button", { name: "Save draft" }).click();
    expect((await refused).status()).toBe(409);
    await expect(
      learnerPage.getByText(/a graded submission can no longer be edited/),
    ).toBeVisible();

    // Learner on the staff screen gets the denial error state.
    await learnerPage.goto(`/t/${fixture.slug}/learning/assignments?id=${aid}`);
    await expect(
      learnerPage.getByRole("heading", { name: "You do not have access to this area" }),
    ).toBeVisible();
    await expect(
      learnerPage.getByText(/assignments require an authoring or evaluation role/),
    ).toBeVisible();
    await learnerContext.close();
    expect(pageErrors).toEqual([]);
  });

  test("LR-08 ID locale renders at 390px without overflow", async ({ browser }) => {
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
    await ownerPage.goto(`/t/${fixture.slug}/learning/assignments?id=${fixture.assignmentId}`);
    await expect(ownerPage.locator("html")).toHaveAttribute("lang", "id");
    await expect(ownerPage.getByRole("heading", { level: 1, name: "Tugas" })).toBeVisible();
    expect(await ownerPage.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
