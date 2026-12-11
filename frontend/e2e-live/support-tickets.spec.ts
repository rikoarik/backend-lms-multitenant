import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

/**
 * WP14-D live verification: TN-10 support tickets.
 *
 * Proves against the real Go API through the real Next UI:
 * - a ticket opened from TN-10 is recorded on the server with its opening
 *   message (empty subject/body refused client-side with zero POSTs),
 * - a staff reply moves the ticket open -> pending and is appended,
 * - a staff internal note is appended and visible to the staff caller,
 * - closing (confirm dialog) marks the ticket closed; a later reply is
 *   refused by the server (409) and no reply form is offered,
 * - ID locale renders the tickets card at 390px without overflow.
 * Non-staff internal-note invisibility is Go-filtered on read; a learner
 * requester scenario is not driven here and stays NOT_RUN.
 */

async function signInThroughUI(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openWorkspace(page: Page, name: string, slug: string) {
  await page.getByRole("article").filter({ hasText: name })
    .getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${slug}/`));
}

interface TicketRow {
  id: string;
  subject: string;
  state: string;
  requesterId: string;
}

interface TicketEventRow {
  id: string;
  kind: string;
  body: string;
  actorId: string;
}

async function listTickets(request: APIRequestContext, headers: Record<string, string>, slug: string) {
  const response = await request.get(`${apiBase()}/tenants/${slug}/support/tickets`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  return (Array.isArray(body) ? body : (body.data ?? [])) as TicketRow[];
}

async function getTicketEvents(
  request: APIRequestContext, headers: Record<string, string>, slug: string, id: string,
) {
  const response = await request.get(`${apiBase()}/tenants/${slug}/support/tickets/${id}`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  const data = (body.data ?? body) as { ticket: TicketRow; events: TicketEventRow[] };
  return data;
}

async function setupWorkspace(request: APIRequestContext, email: string, password: string, prefix: string) {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${prefix}-${suffix}`;
  const name = `Live ${prefix} ${suffix}`;
  const owner = await signIn(request, email, password);
  await provisionWorkspace(request, owner, slug, name);
  const meResponse = await request.get(`${apiBase()}/auth/me`, { headers: owner });
  expectStatus(meResponse, 200);
  const meBody = await meResponse.json();
  const me = meBody.data ?? meBody;
  return { slug, name, owner, userId: me.user.id as string };
}

function cardByHeading(page: Page, subject: string) {
  return page.locator("div").filter({ has: page.getByRole("heading", { name: subject, level: 3 }) });
}

test.describe("WP14-D support tickets (TN-10)", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("create, staff reply, internal note, then close through the UI", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner } = await setupWorkspace(request, email, password, "suppticket");
    const subject = `Roster import help ${randomUUID().slice(0, 6)}`;

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/audit`);
    await expect(page.getByRole("heading", { name: /support tickets/i })).toBeVisible();
    await expect(cardByHeading(page, subject)).toHaveCount(0);

    // --- Empty subject/body refused client-side with zero POSTs -------------
    let ticketPosts = 0;
    page.on("request", (req) => {
      if (req.method() === "POST" && new URL(req.url()).pathname.endsWith(`/tenants/${slug}/support/tickets`)) {
        ticketPosts += 1;
      }
    });
    await page.getByRole("button", { name: /open support ticket/i }).click();
    await expect(page.getByText(/subject is required/i)).toBeVisible();
    expect(ticketPosts).toBe(0);
    await page.locator("#ticket-subject").fill(subject);
    await page.getByRole("button", { name: /open support ticket/i }).click();
    await expect(page.getByText(/message is required/i)).toBeVisible();
    expect(ticketPosts).toBe(0);

    // --- Open the ticket from the UI ---------------------------------------
    await page.locator("#ticket-message").fill("Row 42 fails roster validation.");
    const createPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/tenants/${slug}/support/tickets`)
      && response.request().method() === "POST",
    );
    await page.getByRole("button", { name: /open support ticket/i }).click();
    const created = await createPost;
    expect(created.status(), `${created.url()} returned ${created.status()}`).toBe(201);
    let createBody: Record<string, unknown> = {};
    try { createBody = created.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(createBody).toMatchObject({ subject, body: "Row 42 fails roster validation." });
    expect(typeof createBody.idempotencyKey).toBe("string");

    // Server truth: one open ticket; card shows state + opening message.
    let ticket: TicketRow | undefined;
    await expect.poll(async () => {
      const rows = await listTickets(request, owner, slug);
      ticket = rows.find((row) => row.subject === subject);
      return ticket?.state;
    }).toBe("open");
    const ticketCard = cardByHeading(page, subject);
    await expect(ticketCard.getByText(/^open$/i).first()).toBeVisible();
    await expect(ticketCard.getByText(/Row 42 fails roster validation/)).toBeVisible();
    const ticketId = ticket?.id as string;

    // --- Empty reply refused client-side ------------------------------------
    let replyPosts = 0;
    page.on("request", (req) => {
      if (req.method() === "POST" && req.url().includes(`/support/tickets/${ticketId}/reply`)) replyPosts += 1;
    });
    await ticketCard.getByRole("button", { name: /send reply/i }).click();
    await expect(ticketCard.getByText(/message is required/i)).toBeVisible();
    expect(replyPosts).toBe(0);

    // --- Staff reply moves open -> pending ----------------------------------
    await page.locator(`#ticket-reply-${ticketId}`).fill("Checking the import now.");
    const replyPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/support/tickets/${ticketId}/reply`)
      && response.request().method() === "POST",
    );
    await ticketCard.getByRole("button", { name: /send reply/i }).click();
    const replied = await replyPost;
    expect(replied.status(), `${replied.url()} returned ${replied.status()}`).toBe(200);
    await expect.poll(async () => {
      const detail = await getTicketEvents(request, owner, slug, ticketId);
      return detail.ticket.state;
    }).toBe("pending");
    const afterReply = cardByHeading(page, subject);
    await expect(afterReply.getByText(/^pending$/i).first()).toBeVisible();
    await expect(afterReply.getByText(/Checking the import now/)).toBeVisible();

    // --- Staff internal note is appended and visible to staff ---------------
    await cardByHeading(page, subject).locator(`#ticket-reply-${ticketId}`).fill("Likely a duplicate email.");
    await cardByHeading(page, subject).locator(`#ticket-internal-${ticketId}`).check();
    const notePost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/support/tickets/${ticketId}/reply`)
      && response.request().method() === "POST",
    );
    await cardByHeading(page, subject).getByRole("button", { name: /send reply/i }).click();
    const noted = await notePost;
    expect(noted.status(), `${noted.url()} returned ${noted.status()}`).toBe(200);
    let noteBody: Record<string, unknown> = {};
    try { noteBody = noted.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(noteBody).toMatchObject({ body: "Likely a duplicate email.", internal: true });
    await expect.poll(async () => {
      const detail = await getTicketEvents(request, owner, slug, ticketId);
      return detail.events.some((event) => event.kind === "internal_note" && event.body.includes("duplicate email"));
    }).toBe(true);
    await expect(cardByHeading(page, subject).getByText(/Likely a duplicate email/)).toBeVisible();

    // --- Close through the confirm dialog -----------------------------------
    await cardByHeading(page, subject).getByRole("button", { name: /close ticket/i }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: /close this ticket/i })).toBeVisible();
    const closePost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/support/tickets/${ticketId}/close`)
      && response.request().method() === "POST",
    );
    await dialog.getByRole("button", { name: /^close ticket$/i }).click();
    const closed = await closePost;
    expect(closed.status(), `${closed.url()} returned ${closed.status()}`).toBe(200);
    await expect.poll(async () => {
      const rows = await listTickets(request, owner, slug);
      return rows.find((row) => row.id === ticketId)?.state;
    }).toBe("closed");
    const closedCard = cardByHeading(page, subject);
    await expect(closedCard.getByText(/^closed$/i).first()).toBeVisible();
    await expect(closedCard.locator(`#ticket-reply-${ticketId}`)).toHaveCount(0);

    // Server refuses a reply to the closed ticket.
    const lateReply = await request.post(`${apiBase()}/tenants/${slug}/support/tickets/${ticketId}/reply`, {
      headers: owner,
      data: { body: "Still there?" },
    });
    expect(lateReply.status(), "reply to closed ticket").toBe(409);

    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the tickets card at 390px without overflow", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner } = await setupWorkspace(request, email, password, "suppticketid");
    const subject = `Tiket uji ${randomUUID().slice(0, 6)}`;

    const created = await request.post(`${apiBase()}/tenants/${slug}/support/tickets`, {
      headers: owner,
      data: {
        subject,
        body: "Pesan pembuka uji.",
        idempotencyKey: `pw-tickets-${randomUUID()}`,
      },
    });
    expectStatus(created, 201);

    await page.context().addCookies([{
      name: "lms.locale",
      value: "id",
      domain: "127.0.0.1",
      path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/audit`);

    await expect(page.getByText(/tiket dukungan/i).first()).toBeVisible();
    await expect(page.getByRole("button", { name: /buka tiket dukungan/i })).toBeVisible();
    await expect(page.getByRole("button", { name: /kirim balasan/i }).first()).toBeVisible();
    await expect(page.getByRole("button", { name: /tutup tiket/i }).first()).toBeVisible();

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
