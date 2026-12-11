import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * LR-11 / LE-11 live verification: calendar, announcements, notifications.
 *
 * Proves against the real Go API through the real Next UI:
 * - calendar read is membership-scoped: owner sees server audience
 *   counts (all/learners/instructors) and the latest draft, a learner
 *   sees no audiences/draft (canAuthor false), non-member 404 and a
 *   malformed branch filter 400,
 * - SaveAnnouncement is staff-gated (learner 403) and validated by Go
 *   (empty subject/body, bad audience, subject >200, bad scheduledAt
 *   all 400 with Go messages); a future-scheduled draft publish is
 *   refused 503 (no worker), while an immediate draft publishes 200
 *   with a real in-app fan-out; re-publish is idempotent (0 new),
 * - owner UI: save draft (POST 201, "Nothing was sent") then publish
 *   (POST 200) only after saving the exact current draft,
 * - learner LE-11 inbox shows the delivered notification unread,
 *   mark-read is caller-scoped (owner/other-user/unknown 404 in REST,
 *   own row 200 in UI + REST), preferences default per Go catalog,
 *   security toggle is locked (REST disable 403, unknown category
 *   400), announcement in-app opt-out suppresses the next delivery
 *   (recipients 0) and opting back in restores it,
 * - ID locale renders LR-11 at 390px without overflow.
 * Email/push/scheduled delivery stay honestly unavailable (no worker
 * or provider in this build).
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

interface CalendarDTO {
  events: unknown[];
  announcement: { id: string; subject: string; status: string } | null;
  audiences: { value: string; recipientCount: number }[];
}

interface NotificationsDTO {
  notifications: {
    id: string; title: string; body: string; category: string; readAt: string | null;
  }[];
  preferences: { category: string; inApp: boolean; email: boolean }[];
}

interface CalFixture {
  slug: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  ownerHeaders: Record<string, string>;
}

async function getCalendar(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<CalendarDTO> {
  const response = await request.get(learnURL(slug, "calendar"), { headers });
  expectStatus(response, 200);
  return (await response.json()).data as CalendarDTO;
}

async function getNotifications(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<NotificationsDTO> {
  const response = await request.get(learnURL(slug, "notifications"), { headers });
  expectStatus(response, 200);
  return (await response.json()).data as NotificationsDTO;
}

async function setupFixture(request: APIRequestContext, label: string): Promise<CalFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${label}-${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live ${label.toUpperCase()} ${suffix}`);

  const learnerEmail = `cal-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: invitation } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Cal learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  const acceptURL = `${apiBase()}/tenant-invitations/accept`;
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { invitationId: invitation.invitationId },
  }), 403);
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { token: invitation.token },
  }), 200);
  return { slug, learnerEmail, learnerPassword, learnerHeaders, ownerHeaders };
}

function saveAnnouncement(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
  body: Record<string, unknown>,
) {
  return request.post(learnURL(slug, "announcements"), { headers, data: body });
}

function publishAnnouncement(
  request: APIRequestContext, headers: Record<string, string>, slug: string, id: string,
) {
  return request.post(learnURL(slug, `announcements/${id}/publish`), { headers, data: {} });
}

test.describe("LR-11/LE-11 calendar announcements notifications", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner drafts and publishes in-app; learner calendar hides authoring", async (
    { page, request },
  ) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "cal");
    const { slug, ownerHeaders, learnerHeaders } = fixture;
    const subject = `Probe announcement ${slug}`;

    const ownerView = await getCalendar(request, ownerHeaders, slug);
    expect(ownerView.events).toEqual([]);
    expect(ownerView.announcement).toBeNull();
    expect(ownerView.audiences).toEqual([
      { value: "all_members", recipientCount: 2 },
      { value: "learners", recipientCount: 1 },
      { value: "instructors", recipientCount: 1 },
    ]);
    const learnerView = await getCalendar(request, learnerHeaders, slug);
    expect(learnerView.audiences).toEqual([]);
    expect(learnerView.announcement).toBeNull();
    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(learnURL(slug, "calendar"), {
      headers: secondHeaders,
    })).status()).toBe(404);
    expect((await request.get(learnURL(slug, "notifications"), {
      headers: secondHeaders,
    })).status()).toBe(404);
    expect((await request.get(`${learnURL(slug, "calendar")}?branchId=not-a-uuid`, {
      headers: ownerHeaders,
    })).status()).toBe(400);

    const bodyText = "This is the probe announcement body.";
    const learnerSave = await saveAnnouncement(request, learnerHeaders, slug, {
      subject, body: bodyText, audience: "learners",
    });
    expect(learnerSave.status(), "learner cannot save an announcement").toBe(403);
    expect(((await learnerSave.json()).error?.message)).toMatch(/instructor or administrator/);
    for (const [label, payload] of [
      ["empty subject", { subject: "", body: bodyText, audience: "learners" }],
      ["empty body", { subject, body: "", audience: "learners" }],
      ["bad audience", { subject, body: bodyText, audience: "everyone" }],
      ["subject 201", { subject: "x".repeat(201), body: bodyText, audience: "learners" }],
      ["bad scheduledAt", { subject, body: bodyText, audience: "learners", scheduledAt: "nope" }],
    ] as const) {
      const refused = await saveAnnouncement(request, ownerHeaders, slug, payload);
      expect(refused.status(), `bad draft refused: ${label}`).toBe(400);
    }

    const scheduled = await saveAnnouncement(request, ownerHeaders, slug, {
      subject: "Scheduled probe", body: "Not yet.", audience: "learners",
      scheduledAt: "2027-01-10T10:00:00Z",
    });
    expectStatus(scheduled, 201);
    const scheduledId = (await scheduled.json()).data.announcement.id as string;
    const scheduledPublish = await publishAnnouncement(request, ownerHeaders, slug, scheduledId);
    expect(scheduledPublish.status(), "scheduled publish refused without a worker").toBe(503);
    expect(((await scheduledPublish.json()).error?.message))
      .toMatch(/scheduled delivery needs a notification worker/);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/learning/calendar`);
    await expect(page.getByRole("heading", { level: 1, name: /calendar & announcements/i }))
      .toBeVisible();
    await expect(page.getByText("No calendar events")).toBeVisible();
    await page.locator("#announcement-subject").fill(subject);
    await page.locator("#announcement-body").fill(bodyText);
    await page.locator("#announcement-audience").click();
    await page.getByRole("option", { name: /learners/i }).click();

    const announcementsPath = new URL(learnURL(slug, "announcements")).pathname;
    const savedResponse = page.waitForResponse((response) =>
      new URL(response.url()).pathname === announcementsPath
      && response.request().method() === "POST");
    await page.getByRole("button", { name: /save draft/i }).click();
    const savedResp = await savedResponse;
    expect(savedResp.status()).toBe(201);
    const announcementId = ((await savedResp.json()).data.announcement.id as string);
    await expect(page.getByText(/announcement saved as a draft\. nothing was sent/i).first())
      .toBeVisible();

    const publishedResponse = page.waitForResponse((response) =>
      new URL(response.url()).pathname === `${announcementsPath}/${announcementId}/publish`
      && response.request().method() === "POST");
    await page.getByRole("button", { name: /publish in-app/i }).click();
    expect((await publishedResponse).status()).toBe(200);
    await expect(page.getByText(/announcement published in the workspace/i).first())
      .toBeVisible();
    await expect.poll(async () => {
      const inbox = await getNotifications(request, learnerHeaders, slug);
      return inbox.notifications.some((item) => item.title === subject && item.readAt === null);
    }, { message: "published announcement becomes durable in the learner inbox" }).toBe(true);

    const republish = await publishAnnouncement(request, ownerHeaders, slug, announcementId);
    expectStatus(republish, 200);
    expect((await republish.json()).data.recipients).toBe(0);
    const learnerPublish = await publishAnnouncement(request, learnerHeaders, slug, announcementId);
    expect(learnerPublish.status(), "learner cannot publish").toBe(403);
    const unknownPublish = await publishAnnouncement(
      request, ownerHeaders, slug, randomUUID(),
    );
    expect(unknownPublish.status(), "unknown announcement publish refused").toBe(404);

    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/learning/calendar`);
    await expect(page.getByRole("heading", { level: 1, name: /calendar & announcements/i }))
      .toBeVisible();
    await expect(page.locator("#announcement-subject")).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test("learner inbox: mark read, preference opt-out suppresses next delivery", async (
    { page, request },
  ) => {
    const fixture = await setupFixture(request, "ntf");
    const { slug, ownerHeaders, learnerHeaders } = fixture;
    const subject = `First probe ${slug}`;

    const saved = await saveAnnouncement(request, ownerHeaders, slug, {
      subject, body: "First body.", audience: "learners",
    });
    expectStatus(saved, 201);
    const announcementId = (await saved.json()).data.announcement.id as string;
    const published = await publishAnnouncement(request, ownerHeaders, slug, announcementId);
    expectStatus(published, 200);
    expect((await published.json()).data.recipients).toBe(1);

    const inbox = await getNotifications(request, learnerHeaders, slug);
    expect(inbox.notifications).toHaveLength(1);
    expect(inbox.notifications[0]?.category).toBe("announcement");
    const notificationId = inbox.notifications[0]?.id ?? "";
    expect(notificationId).not.toBe("");
    expect(inbox.preferences.map((pref) => pref.category)).toEqual(
      ["assessment", "live", "grade", "announcement", "security"],
    );
    expect(inbox.preferences.find((pref) => pref.category === "security"))
      .toMatchObject({ inApp: true, email: false });
    expect(inbox.preferences.find((pref) => pref.category === "grade"))
      .toMatchObject({ inApp: true, email: false });

    const securityOff = await request.put(
      learnURL(slug, "notifications/preferences/security"),
      { headers: learnerHeaders, data: { inApp: false, email: false } },
    );
    expect(securityOff.status(), "security notices cannot be disabled").toBe(403);
    const unknownCategory = await request.put(
      learnURL(slug, "notifications/preferences/nope"),
      { headers: learnerHeaders, data: { inApp: true, email: true } },
    );
    expect(unknownCategory.status(), "unknown category refused").toBe(400);
    const ownerMarkRead = await request.post(
      learnURL(slug, `notifications/${notificationId}/read`),
      { headers: ownerHeaders, data: {} },
    );
    expect(ownerMarkRead.status(), "another user cannot mark this row read").toBe(404);
    const unknownMarkRead = await request.post(
      learnURL(slug, `notifications/${randomUUID()}/read`),
      { headers: learnerHeaders, data: {} },
    );
    expect(unknownMarkRead.status(), "unknown notification refused").toBe(404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/learn/notifications`);
    await expect(page.getByRole("heading", { level: 1, name: /notifications/i })).toBeVisible();
    await expect(page.getByText(subject).first()).toBeVisible();
    await expect(page.getByText("First body.").first()).toBeVisible();
    await expect(page.getByText(/unread/i).first()).toBeVisible();

    const notificationsPath = new URL(learnURL(slug, "notifications")).pathname;
    const readResponse = page.waitForResponse((response) =>
      new URL(response.url()).pathname === `${notificationsPath}/${notificationId}/read`
      && response.request().method() === "POST");
    await page.getByRole("button", { name: /mark as read/i }).click();
    expect((await readResponse).status()).toBe(200);
    await expect(page.getByText(/notification marked read/i).first()).toBeVisible();
    await expect(page.getByText(/read/i).first()).toBeVisible();
    await expect.poll(async () => {
      const view = await getNotifications(request, learnerHeaders, slug);
      return view.notifications[0]?.readAt !== null;
    }, { message: "read state becomes durable in REST" }).toBe(true);

    const toggleButtons = page.getByRole("button", { name: /toggle in-app/i });
    await expect(toggleButtons).toHaveCount(5);
    await expect(toggleButtons.nth(4)).toBeDisabled();
    const prefResponse = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith("/notifications/preferences/announcement")
      && response.request().method() === "PUT");
    await toggleButtons.nth(3).click();
    expect((await prefResponse).status()).toBe(200);
    await expect(page.getByText(/notification preference saved/i).first()).toBeVisible();
    await expect.poll(async () => {
      const view = await getNotifications(request, learnerHeaders, slug);
      return view.preferences.find((pref) => pref.category === "announcement")?.inApp;
    }, { message: "announcement opt-out becomes durable in REST" }).toBe(false);

    const secondSubject = `Opted out probe ${slug}`;
    const secondSaved = await saveAnnouncement(request, ownerHeaders, slug, {
      subject: secondSubject, body: "Second body.", audience: "learners",
    });
    expectStatus(secondSaved, 201);
    const secondId = (await secondSaved.json()).data.announcement.id as string;
    const secondPublished = await publishAnnouncement(request, ownerHeaders, slug, secondId);
    expectStatus(secondPublished, 200);
    expect((await secondPublished.json()).data.recipients).toBe(0);
    const afterOptOut = await getNotifications(request, learnerHeaders, slug);
    expect(afterOptOut.notifications.map((item) => item.title)).not.toContain(secondSubject);

    const restoreResponse = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith("/notifications/preferences/announcement")
      && response.request().method() === "PUT");
    await toggleButtons.nth(3).click();
    expect((await restoreResponse).status()).toBe(200);
    await expect.poll(async () => {
      const view = await getNotifications(request, learnerHeaders, slug);
      return view.preferences.find((pref) => pref.category === "announcement")?.inApp;
    }, { message: "announcement opt-in becomes durable in REST" }).toBe(true);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale calendar at 390px without overflow", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "cal");

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/learning/calendar`);
    await expect(page.getByRole("heading", {
      level: 1, name: /kalender & pengumuman|calendar & announcements/i,
    })).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
