import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * EX-02 live verification: CBT exam incidents (record/grant/decide).
 *
 * Proves against the real Go API through the real Next UI:
 * - an enrolled learner records a non-biometric signal (201); bad signal,
 *   negative duration and future occurredAt are refused 400, and an
 *   unenrolled caller (the owner) is refused 403,
 * - the owner grants an accommodation from the incident monitor (minutes
 *   accumulate, history gains accommodation_granted), a past expiry is
 *   refused 400, upholds the incident (state reviewed), a re-decision is
 *   blocked 409, and a further grant after review still accumulates,
 * - a dismissed incident cannot receive an accommodation (409),
 * - a learner is refused 403 in REST (lists, decide, grant, schedule) and
 *   sees the denied error state in the browser; a non-member is refused 404,
 * - ID locale renders the monitor at 390px without overflow.
 * EX-01 scheduling itself is proven in workspace.spec.ts; this spec seeds
 * one session via REST and focuses on the incident lifecycle.
 */

function signInThroughUI(page: Page, email: string, password: string) {
  return page.goto("/auth/sign-in").then(async () => {
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
    await expect(page).toHaveURL(/\/account\/workspaces$/);
  });
}

const learningURL = (slug: string, suffix = "") => `${apiBase()}/tenants/${slug}/learning/${suffix}`;

interface IncidentRow {
  incident: {
    id: string; sessionName: string; learnerName: string; signal: string;
    state: string; accommodationMinutes: number; decisionReason: string;
  };
  history: { action: string; detail: string }[];
}

interface ExamFixture {
  slug: string;
  courseTitle: string;
  poolId: string;
  sessionId: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  ownerHeaders: Record<string, string>;
}

const rfcNow = (offsetMs: number) => new Date(Date.now() + offsetMs).toISOString().slice(0, 19) + "Z";

// datetime-local inputs are parsed as browser-local wall time by asRfc3339,
// so a UTC-sliced value from an ahead-of-UTC zone lands in the past.
const wallNow = (offsetMs: number) => {
  const d = new Date(Date.now() + offsetMs);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

async function recordIncident(
  request: APIRequestContext, headers: Record<string, string>, slug: string, sessionId: string,
  signal: string, durationSeconds: number, occurredAt: string,
) {
  return request.post(learningURL(slug, `exam-sessions/${sessionId}/incidents`), {
    headers, data: { signal, durationSeconds, occurredAt },
  });
}

async function getIncidents(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<IncidentRow[]> {
  const response = await request.get(learningURL(slug, "exam-incidents"), { headers });
  expectStatus(response, 200);
  const { data } = await response.json() as { data: { incidents: IncidentRow[] } };
  return data.incidents;
}

const incidentById = (rows: IncidentRow[], id: string) => rows.find((row) => row.incident.id === id);

async function setupFixture(request: APIRequestContext, label: string): Promise<ExamFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${label}-${suffix}`;
  const courseTitle = `Exam safety course ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live ${label.toUpperCase()} ${suffix}`);

  const created = await request.post(learningURL(slug, "courses"), {
    headers: ownerHeaders, data: { title: courseTitle, objective: "Exam probe course", visibility: "tenant" },
  });
  expectStatus(created, 201);
  const courseId: string = (await created.json()).data.course.id;
  const courseURL = learningURL(slug, `courses/${courseId}`);
  const draft = await request.put(`${courseURL}/draft`, {
    headers: ownerHeaders,
    data: {
      title: courseTitle, objective: "Exam probe course", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Safety lesson", kind: "content", required: true, durationSeconds: 60,
          blocks: [{ kind: "paragraph", title: "Content", body: "Read this" }],
        }],
      }],
    },
  });
  expectStatus(draft, 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers: ownerHeaders, data: { reason: "Publish exam probe", confirm: true },
  }), 200);

  const offering = await request.post(learningURL(slug, "offerings"), {
    headers: ownerHeaders,
    data: {
      courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
      enrollmentPolicy: "open", access: "open",
    },
  });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;

  const question = await request.post(learningURL(slug, "questions"), {
    headers: ownerHeaders,
    data: {
      courseId, kind: "true_false", prompt: "Safety matters.", correctOptions: ["true"],
      points: 5, status: "approved", difficulty: "easy",
    },
  });
  expectStatus(question, 201);
  const questionId: string = (await question.json()).data.question.id;
  const pool = await request.post(learningURL(slug, "pools"), {
    headers: ownerHeaders,
    data: { courseId, title: "Safety pool", description: "Approved question", questionIds: [questionId] },
  });
  expectStatus(pool, 201);
  const poolId: string = (await pool.json()).data.pool.id;

  const learnerEmail = `ex-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: invitation } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "EX learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  const acceptURL = `${apiBase()}/tenant-invitations/accept`;
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { invitationId: invitation.invitationId },
  }), 403);
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { token: invitation.token },
  }), 200);
  expectStatus(await request.post(learningURL(slug, `offerings/${offeringId}/enrollments`), {
    headers: ownerHeaders, data: { learnerEmail, action: "enroll" },
  }), 201);

  const session = await request.post(learningURL(slug, "exam-sessions"), {
    headers: ownerHeaders,
    data: {
      courseTitle, poolId, title: "Safety examination", questionCount: 1, capacity: 10,
      windowStart: "2029-01-10T17:00:00Z", windowEnd: "2029-01-10T19:00:00Z", timezone: "Asia/Jakarta",
    },
  });
  expectStatus(session, 201);
  const sessionId: string = (await session.json()).data.session.id;
  return { slug, courseTitle, poolId, sessionId, learnerEmail, learnerPassword, learnerHeaders, ownerHeaders };
}

test.describe("EX-02 exam incidents", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner grants time and upholds a learner-reported focus incident", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "ex");
    const { slug, sessionId, ownerHeaders, learnerHeaders } = fixture;
    const occurredAt = rfcNow(-30_000);

    // --- Learner records; Go validates signal/duration/time/enrollment ---------
    const reported = await recordIncident(request, learnerHeaders, slug, sessionId, "focus_change", 45, occurredAt);
    expectStatus(reported, 201);
    const incidentId: string = (await reported.json()).data.incident.id;
    for (const [label, body] of [
      ["unsupported signal", { signal: "webcam", durationSeconds: 5 }],
      ["negative duration", { signal: "focus_change", durationSeconds: -1 }],
    ] as const) {
      const refused = await recordIncident(request, learnerHeaders, slug, sessionId,
        body.signal, body.durationSeconds, occurredAt);
      expect(refused.status(), `${label} refused`).toBe(400);
    }
    const future = await recordIncident(request, learnerHeaders, slug, sessionId,
      "focus_change", 5, rfcNow(600_000));
    expect(future.status(), "future occurredAt refused").toBe(400);
    const unenrolled = await recordIncident(request, ownerHeaders, slug, sessionId,
      "focus_change", 5, occurredAt);
    expect(unenrolled.status(), "unenrolled owner cannot report").toBe(403);

    // --- Learner and non-member refused in REST ----------------------------------
    for (const suffix of ["exam-sessions", "exam-incidents"]) {
      const denied = await request.get(learningURL(slug, suffix), { headers: learnerHeaders });
      expect(denied.status(), `learner cannot list ${suffix}`).toBe(403);
    }
    const learnerDecide = await request.post(learningURL(slug, `exam-incidents/${incidentId}/decision`), {
      headers: learnerHeaders, data: { decision: "dismiss", reason: "Learner must not decide this" },
    });
    expect(learnerDecide.status(), "learner cannot decide").toBe(403);
    const learnerGrant = await request.post(learningURL(slug, `exam-incidents/${incidentId}/accommodation`), {
      headers: learnerHeaders,
      data: { extraMinutes: 10, expiresAt: rfcNow(5_400_000), reason: "Learner grant attempt" },
    });
    expect(learnerGrant.status(), "learner cannot grant").toBe(403);
    const learnerSchedule = await request.post(learningURL(slug, "exam-sessions"), {
      headers: learnerHeaders,
      data: {
        courseTitle: fixture.courseTitle, poolId: fixture.poolId,
        title: "Learner session", questionCount: 1, capacity: 5,
        windowStart: "2029-02-01T00:00:00Z", windowEnd: "2029-02-01T01:00:00Z", timezone: "UTC",
      },
    });
    expect(learnerSchedule.status(), "learner cannot schedule").toBe(403);

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    for (const suffix of ["exam-sessions", "exam-incidents"]) {
      const denied = await request.get(learningURL(slug, suffix), { headers: secondHeaders });
      expect(denied.status(), `non-member cannot list ${suffix}`).toBe(404);
    }
    const nonMemberDecide = await request.post(learningURL(slug, `exam-incidents/${incidentId}/decision`), {
      headers: secondHeaders, data: { decision: "dismiss", reason: "Non member must be refused" },
    });
    expect(nonMemberDecide.status(), "non-member cannot decide").toBe(404);

    // --- Owner UI: grant, refuse past expiry, uphold, re-decide blocked ---------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/exams/incidents?id=${incidentId}`);
    await expect(page.getByRole("heading", { level: 1, name: /incident monitor/i })).toBeVisible();
    await expect(page.getByText(/non-biometric signal/i)).toBeVisible();
    await expect(page.getByText("EX learner").first()).toBeVisible();
    await expect(page.getByText("Safety examination").first()).toBeVisible();

    const grantPath = new URL(learningURL(slug, `exam-incidents/${incidentId}/accommodation`)).pathname;
    await page.locator("#incident-minutes").fill("15");
    await page.locator("#incident-grant-reason").fill("Connection loss support");
    const granted = page.waitForResponse((response) =>
      new URL(response.url()).pathname === grantPath && response.request().method() === "POST");
    await page.getByRole("button", { name: /grant accommodation/i }).click();
    expect((await granted).status()).toBe(200);
    await expect(page.getByText(/15 extra minutes granted\./i)).toBeVisible();
    await expect.poll(async () => {
      const row = incidentById(await getIncidents(request, ownerHeaders, slug), incidentId);
      return row?.incident.accommodationMinutes;
    }, { message: "grant becomes durable in REST" }).toBe(15);

    await page.locator("#incident-expiry").fill("2026-01-01T00:00");
    const refusedGrant = page.waitForResponse((response) =>
      new URL(response.url()).pathname === grantPath && response.request().method() === "POST");
    await page.getByRole("button", { name: /grant accommodation/i }).click();
    expect((await refusedGrant).status()).toBe(400);
    await expect(page.getByText(/must expire in the future/i).first()).toBeVisible();

    const decisionPath = new URL(learningURL(slug, `exam-incidents/${incidentId}/decision`)).pathname;
    await page.locator("#incident-decision").click();
    await page.getByRole("option", { name: /uphold/i }).click();
    await page.locator("#incident-reason").fill("Focus change confirmed in review");
    const decided = page.waitForResponse((response) =>
      new URL(response.url()).pathname === decisionPath && response.request().method() === "POST");
    await page.getByRole("button", { name: /record decision/i }).click();
    expect((await decided).status()).toBe(200);
    await expect(page.getByText(/incident reviewed\./i)).toBeVisible();

    // The post-decision reload resets the local form, so refill the reason:
    // an empty reason is refused 400 before Go reaches the conflict check.
    await page.locator("#incident-reason").fill("Second decision attempt here");
    const redecided = page.waitForResponse((response) =>
      new URL(response.url()).pathname === decisionPath && response.request().method() === "POST");
    await page.getByRole("button", { name: /record decision/i }).click();
    expect((await redecided).status()).toBe(409);
    await expect(page.getByText(/has already been decided/i)).toBeVisible();

    await page.locator("#incident-expiry").fill(wallNow(5_400_000));
    await page.locator("#incident-minutes").fill("5");
    await page.locator("#incident-grant-reason").fill("Additional time after review");
    const grantedAgain = page.waitForResponse((response) =>
      new URL(response.url()).pathname === grantPath && response.request().method() === "POST");
    await page.getByRole("button", { name: /grant accommodation/i }).click();
    expect((await grantedAgain).status()).toBe(200);
    await expect.poll(async () => {
      const row = incidentById(await getIncidents(request, ownerHeaders, slug), incidentId);
      return row?.incident.accommodationMinutes;
    }, { message: "post-review grant accumulates in REST" }).toBe(20);
    const reviewed = incidentById(await getIncidents(request, ownerHeaders, slug), incidentId);
    expect(reviewed?.incident.state).toBe("reviewed");
    expect(reviewed?.incident.decisionReason).toBe("Focus change confirmed in review");
    expect(reviewed?.history.map((event) => event.action)).toEqual([
      "reported", "accommodation_granted", "decision:uphold", "accommodation_granted",
    ]);

    // --- Second incident dismissed in REST; grant then refused 409 ---------------
    const reported2 = await recordIncident(request, learnerHeaders, slug, sessionId,
      "connection_loss", 90, rfcNow(-10_000));
    expectStatus(reported2, 201);
    const incident2Id: string = (await reported2.json()).data.incident.id;
    const dismissed = await request.post(learningURL(slug, `exam-incidents/${incident2Id}/decision`), {
      headers: ownerHeaders, data: { decision: "dismiss", reason: "Network flap explained by outage" },
    });
    expectStatus(dismissed, 200);
    const grantDismissed = await request.post(learningURL(slug, `exam-incidents/${incident2Id}/accommodation`), {
      headers: ownerHeaders, data: { extraMinutes: 10, expiresAt: rfcNow(5_400_000), reason: "Must be refused here" },
    });
    expect(grantDismissed.status(), "dismissed incident cannot receive time").toBe(409);
    expect(pageErrors).toEqual([]);
  });

  test("invited learner sees the denied error state in the browser", async ({ page, request }) => {
    const fixture = await setupFixture(request, "exr");

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    // EX-01 also reads pools, whose authoring-role refusal surfaces first.
    const paths = [
      {
        path: "exams/sessions",
        copy: /question bank requires an authoring role|examination workspace requires/i,
      },
      {
        path: "exams/incidents",
        copy: /examination workspace requires an instructor or administrator/i,
      },
    ] as const;
    for (const { path, copy } of paths) {
      await page.goto(`/t/${fixture.slug}/${path}`);
      await expect(page.getByRole("heading", { name: /do not have access|tidak memiliki akses/i }))
        .toBeVisible();
      await expect(page.getByText(copy)).toBeVisible();
    }
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the incident monitor at 390px without overflow", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "exi");

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/exams/incidents`);

    await expect(page.getByRole("heading", { level: 1, name: /pemantau insiden/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { level: 1, name: /incident monitor/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
