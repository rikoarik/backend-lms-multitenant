import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AL live verification: LV-02 lobby consent, LV-03 room, LV-05 replay.
 *
 * Proves against the real Go API through the real Next UI:
 * - LV-02: an enrolled learner grants and withdraws participation consent
 *   on an offering-linked session through the UI; both states persist
 *   server-side (REST detail `consent.participation`). Device checks are
 *   honestly `unsupported`; Join stays disabled (live mode, no RTC).
 * - LV-03: the room renders honest states — waiting/token_failed while
 *   scheduled, ended when the window passed or the session was ended,
 *   canceled after cancel — with recording labels from the server row
 *   (none published / not recorded) and disabled control reasons.
 * - LV-05: replay renders "Not available yet" for a scheduled session and
 *   "No recording" for a closed one; no player or transcript is faked.
 * - REST: join-token/start/replay/publish-recording fail closed 503 (RTC
 *   and recording sink deliberately unwired), learner start/cancel/
 *   schedule 403, unenrolled consent 403, non-member 404, unknown id 404,
 *   malformed id 400, start/end on canceled 409.
 * - ID locale renders the lobby at 390px without overflow; zero page errors.
 */

interface LiveFixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  otherHeaders: Record<string, string>;
  nonMemberHeaders: Record<string, string>;
  offeringId: string;
  mainId: string;
  pastId: string;
  cancelId: string;
}

const iso = (offsetMs: number) => new Date(Date.now() + offsetMs).toISOString().slice(0, 19) + "Z";
const MIN = 60_000;
const HOUR = 60 * MIN;

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function setupFixture(request: APIRequestContext): Promise<LiveFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-al2-${suffix}`;
  const orgName = `Live AL2 ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learning = `${apiBase()}/tenants/${slug}/learning`;
  const live = `${learning.replace("/learning", "/live")}/sessions`;
  const post = async (url: string, data: object, headers = ownerHeaders) =>
    request.post(url, { headers, data });

  // Published course + open offering so the enrolled learner passes the
  // Go participation-eligibility gate (active enrollment, no branch).
  const courseTitle = `AL2 course ${suffix}`;
  const courseRes = await post(`${learning}/courses`, {
    title: courseTitle, objective: "live subject", visibility: "tenant",
  });
  expectStatus(courseRes, 201);
  const courseId = ((await dataOf(courseRes)).course as { id: string }).id;
  expectStatus(await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: courseTitle, objective: "live subject", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Intro", kind: "content", required: true, durationSeconds: 60,
          blocks: [{ kind: "paragraph", title: "Content", body: "Read this." }],
        }],
      }],
    },
  }), 200);
  expectStatus(await post(`${learning}/courses/${courseId}/publish`,
    { reason: "Publish course", confirm: true }), 200);

  const makeLearner = async (label: string) => {
    const email = `al2-${label}-${suffix}@example.test`;
    const password = `test-password-al2-${label}`;
    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email, password, displayName: `AL2 ${label} ${suffix}` },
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

  const schedule = async (title: string, startAt: string, endAt: string,
    recordingEnabled: boolean, offeringIdArg?: string) => {
    const res = await post(live, {
      title, timezone: "UTC", startAt, endAt, capacity: 0, recordingEnabled,
      ...(offeringIdArg ? { offeringId: offeringIdArg } : {}),
    });
    expectStatus(res, 201);
    return ((await dataOf(res)).session as { id: string }).id;
  };
  const mainId = await schedule(`AL2 main ${suffix}`,
    iso(-5 * MIN), iso(55 * MIN), true, offeringId);
  const pastId = await schedule(`AL2 past ${suffix}`,
    iso(-3 * HOUR), iso(-2 * HOUR), false);
  const cancelId = await schedule(`AL2 cancel ${suffix}`,
    iso(2 * HOUR), iso(3 * HOUR), false);
  expectStatus(await post(`${live}/${cancelId}/cancel`,
    { reason: "AL2 cancel fixture" }), 200);

  const second = requireCredentials(secondVerifiedOwner);
  const nonMemberHeaders = await signIn(request, second.email, second.password);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    learnerEmail: learner.email, learnerPassword: learner.password,
    learnerHeaders: learner.headers, otherHeaders: other.headers,
    nonMemberHeaders, offeringId, mainId, pastId, cancelId,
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

let fixture: LiveFixture;

test.describe("WP14-AL LV-02 lobby consent + LV-03 room + LV-05 replay", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("REST fail-closed contract: RTC/sink 503s, lifecycle denials", async ({ request }) => {
    const live = `${apiBase()}/tenants/${fixture.slug}/live/sessions`;
    const detail = async (id: string, headers = fixture.ownerHeaders) => {
      const res = await request.get(`${live}/${id}`, { headers });
      expectStatus(res, 200);
      return dataOf(res);
    };
    // Detail consent flags: enrolled learner may grant; unenrolled may not.
    const learnerDetail = await detail(fixture.mainId, fixture.learnerHeaders);
    expect(
      (learnerDetail.consent as { canGrantParticipation: boolean }).canGrantParticipation,
    ).toBe(true);
    const otherDetail = await detail(fixture.mainId, fixture.otherHeaders);
    expect(
      (otherDetail.consent as { canGrantParticipation: boolean }).canGrantParticipation,
    ).toBe(false);
    expect((otherDetail.session as { state: string }).state).toBe("scheduled");

    // REST consent grant/withdraw round-trips (UI flow proven separately).
    const grant = await request.post(`${live}/${fixture.mainId}/consent`, {
      headers: fixture.learnerHeaders, data: { kind: "participation", granted: true },
    });
    expectStatus(grant, 200);
    expect((await dataOf(grant)).granted).toBe(true);
    const withdraw = await request.post(`${live}/${fixture.mainId}/consent`, {
      headers: fixture.learnerHeaders, data: { kind: "participation", granted: false },
    });
    expectStatus(withdraw, 200);
    expect((await dataOf(withdraw)).granted).toBe(false);
    expectStatus(await request.post(`${live}/${fixture.mainId}/consent`, {
      headers: fixture.otherHeaders, data: { kind: "participation", granted: true },
    }), 403);

    // RTC + recording sink are deliberately unwired and fail closed.
    expectStatus(await request.post(`${live}/${fixture.mainId}/join-token`, {
      headers: fixture.learnerHeaders, data: {},
    }), 503);
    expectStatus(await request.post(`${live}/${fixture.mainId}/start`, {
      headers: fixture.ownerHeaders, data: {},
    }), 503);
    expectStatus(await request.post(`${live}/${fixture.mainId}/replay`, {
      headers: fixture.ownerHeaders, data: {},
    }), 503);
    // Recording publish requires a closed session: scheduled refuses (409),
    // past/closed reaches the unwired sink and fails closed (503).
    expectStatus(await request.post(`${live}/${fixture.mainId}/recordings`, {
      headers: fixture.ownerHeaders, data: { assetId: randomUUID(), durationSeconds: 600 },
    }), 409);
    expectStatus(await request.post(`${live}/${fixture.pastId}/recordings`, {
      headers: fixture.ownerHeaders, data: { assetId: randomUUID(), durationSeconds: 600 },
    }), 503);
    expectStatus(await request.post(`${live}/${fixture.mainId}/recordings`, {
      headers: fixture.ownerHeaders, data: { assetId: "bad", durationSeconds: 600 },
    }), 400);

    // Lifecycle authorization.
    expectStatus(await request.post(`${live}/${fixture.mainId}/start`, {
      headers: fixture.learnerHeaders, data: {},
    }), 403);
    expectStatus(await request.post(`${live}/${fixture.cancelId}/cancel`, {
      headers: fixture.learnerHeaders, data: { reason: "nope" },
    }), 403);
    expectStatus(await request.post(live, {
      headers: fixture.learnerHeaders,
      data: {
        title: "AL2 learner sched", timezone: "UTC",
        startAt: iso(2 * HOUR), endAt: iso(3 * HOUR), capacity: 0,
      },
    }), 403);
    expectStatus(await request.post(`${live}/${fixture.cancelId}/start`, {
      headers: fixture.ownerHeaders, data: {},
    }), 409);
    expectStatus(await request.post(`${live}/${fixture.cancelId}/end`, {
      headers: fixture.ownerHeaders, data: {},
    }), 409);

    // Existence + membership hiding.
    expectStatus(await request.get(`${live}/${fixture.mainId}`,
      { headers: fixture.nonMemberHeaders }), 404);
    expectStatus(await request.post(`${live}/${fixture.mainId}/join-token`, {
      headers: fixture.nonMemberHeaders, data: {},
    }), 404);
    expectStatus(await request.get(`${live}/${randomUUID()}`,
      { headers: fixture.ownerHeaders }), 404);
    expectStatus(await request.get(`${live}/not-a-uuid`,
      { headers: fixture.ownerHeaders }), 400);
  });

  test("LV-02 learner grants/withdraws consent in UI; LV-03 waiting; LV-05 not available", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const page = await context.newPage();
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.learnerEmail, fixture.learnerPassword);
    await openTenant(page, fixture);

    // Lobby: honest unsupported checks, Join disabled, consent flow.
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.mainId}/lobby`);
    await expect(page.getByText("No media-server health check exists in this build."))
      .toBeVisible();
    await expect(page.getByText("WebRTC is not implemented, so browser support cannot be claimed."))
      .toBeVisible();
    await expect(page.getByText("Joining is unavailable because live media is not connected."))
      .toBeVisible();
    await expect(page.getByRole("button", { name: "Join session" })).toBeDisabled();
    const consentStatus = (text: string) =>
      page.getByRole("status").filter({ hasText: text });
    await expect(consentStatus("Participation consent is not saved.")).toBeVisible();

    await page.getByRole("button", { name: "Save participation consent" }).click();
    await expect(consentStatus("Participation consent is saved.")).toBeVisible();
    // Durable server-side, not just local state.
    await page.reload();
    await expect(consentStatus("Participation consent is saved.")).toBeVisible();

    await page.getByRole("button", { name: "Withdraw participation consent" }).click();
    await expect(consentStatus("Participation consent is not saved.")).toBeVisible();

    // Room while scheduled: waiting-for-host, honest recording/control state.
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.mainId}/room`);
    await expect(page.getByText("Waiting for the host — RTC not connected")).toBeVisible();
    await expect(page.getByText(
      "RTC is not connected in this build. No join token is issued by this client, "
      + "no peer connection is opened and no video is rendered.",
    )).toBeVisible();
    await expect(page.getByText("Recording enabled, none published")).toBeVisible();
    await expect(page.getByText("Host only.")).toBeVisible();
    await expect(page.getByText(
      "Recording requires a media pipeline and recorded participant consent.",
    )).toBeVisible();
    await expect(page.getByText(
      "Reconnect is disabled: without a media server a retry would claim a connection that cannot happen.",
    )).toBeVisible();

    // Replay while scheduled: no replay exists yet, no transcript faked.
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.mainId}/replay`);
    await expect(page.getByText("Not available yet", { exact: true })).toBeVisible();
    await expect(page.getByText("The session has not ended, so no replay exists yet.", { exact: true }))
      .toBeVisible();
    await expect(page.getByText("No transcript", { exact: true })).toBeVisible();

    await context.close();
    expect(pageErrors).toEqual([]);
  });

  test("owner room/replay: ended + canceled states, host control reason", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);

    // Host room on the scheduled main session.
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.mainId}/room`);
    await expect(page.getByText("Host view", { exact: true })).toBeVisible();
    await expect(page.getByText("No media server is connected.")).toBeVisible();
    await expect(page.getByText("Recording enabled, none published")).toBeVisible();

    // Past-window session reads as ended everywhere.
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.pastId}/room`);
    await expect(page.getByText("Session ended")).toBeVisible();
    await expect(page.getByText("Not recorded", { exact: true })).toBeVisible();
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.pastId}/replay`);
    await expect(page.getByText("No recording", { exact: true })).toBeVisible();
    await expect(page.getByText("No recording is attached to this session.", { exact: true })).toBeVisible();
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.pastId}/lobby`);
    await expect(page.getByText("This session has ended and cannot be joined.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Join session" })).toBeDisabled();

    // Canceled session: canceled labels + canceled join reason.
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.cancelId}/room`);
    await expect(page.getByText("Session canceled")).toBeVisible();
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.cancelId}/lobby`);
    await expect(page.getByText("This session was canceled and cannot be joined."))
      .toBeVisible();

    expect(pageErrors).toEqual([]);
  });

  test("LV-02 ID locale renders at 390px without overflow", async ({ browser }) => {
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
    await page.goto(`/t/${fixture.slug}/live/sessions/${fixture.mainId}/lobby`);
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await expect(page.getByText("Pemeriksaan perangkat dan izin")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
