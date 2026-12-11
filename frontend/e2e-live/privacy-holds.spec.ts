import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

/**
 * WP14-C live verification: TN-09 legal holds.
 *
 * Proves against the real Go API through the real Next UI:
 * - a tenant-wide legal hold placed from TN-09 is active on the server,
 * - while active, delete execution lands in blocked_legal_hold (and a retry
 *   conflicts), with no export-style execute offered for the delete row,
 * - revoking with a reason (empty reason refused client-side) keeps the row
 *   inactive, after which delete execution is no longer hold-blocked,
 * - ID locale renders the holds card at 390px without overflow.
 * The Go anonymizer is the provisional stub: it records the call and writes
 * nothing, so "completed" here never claims the subject data was deleted.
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

interface PrivacyRow {
  id: string;
  kind: string;
  state: string;
  subjectUserId: string;
}

interface LegalHoldRow {
  id: string;
  scope: string;
  subjectUserId: string | null;
  reason: string;
  active: boolean;
  revokeReason: string;
}

async function listPrivacy(request: APIRequestContext, headers: Record<string, string>, slug: string) {
  const response = await request.get(`${apiBase()}/tenants/${slug}/privacy/requests`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  const rows: PrivacyRow[] = Array.isArray(body) ? body : (body.data ?? []);
  return rows;
}

async function listHolds(request: APIRequestContext, headers: Record<string, string>, slug: string) {
  const response = await request.get(`${apiBase()}/tenants/${slug}/privacy/legal-holds`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  const rows: LegalHoldRow[] = Array.isArray(body) ? body : (body.data ?? []);
  return rows;
}

async function createPrivacyRequest(
  request: APIRequestContext,
  headers: Record<string, string>,
  slug: string,
  kind: string,
  subjectUserId: string,
) {
  const response = await request.post(`${apiBase()}/tenants/${slug}/privacy/requests`, {
    headers,
    data: {
      kind,
      subjectUserId,
      idempotencyKey: `pw-holds-${randomUUID()}`,
      note: "Created for WP14-C live verification.",
    },
  });
  expectStatus(response, 201);
  const body = await response.json();
  return (body.data ?? body) as PrivacyRow;
}

async function verifyApprove(
  request: APIRequestContext,
  headers: Record<string, string>,
  slug: string,
  id: string,
) {
  const response = await request.post(`${apiBase()}/tenants/${slug}/privacy/requests/${id}/verify`, {
    headers,
    data: { decision: "approve", method: "membership" },
  });
  expectStatus(response, 200);
  const body = await response.json();
  return (body.data ?? body) as PrivacyRow;
}

async function executeRequest(
  request: APIRequestContext,
  headers: Record<string, string>,
  slug: string,
  id: string,
) {
  return request.post(`${apiBase()}/tenants/${slug}/privacy/requests/${id}/execute`, {
    headers,
    data: {},
  });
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

function cardByHeading(page: Page, id: string) {
  return page.locator("div").filter({ has: page.getByRole("heading", { name: id, level: 3 }) });
}

test.describe("WP14-C legal holds (TN-09)", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("tenant hold blocks delete execution until revoked through the UI", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner, userId } = await setupWorkspace(request, email, password, "privhold");

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/privacy`);
    await expect(page.getByRole("heading", { level: 1, name: /privacy/i })).toBeVisible();
    await expect(page.getByText(/no legal holds have been recorded/i)).toBeVisible();

    // --- Place a tenant-wide hold from the UI ------------------------------
    await page.locator("#privacy-hold-reason").fill("WP14-C litigation hold");
    const createPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/tenants/${slug}/privacy/legal-holds`)
      && response.request().method() === "POST",
    );
    await page.getByRole("button", { name: /place legal hold/i }).click();
    const created = await createPost;
    expect(created.status(), `${created.url()} returned ${created.status()}`).toBe(201);
    let createBody: Record<string, unknown> = {};
    try { createBody = created.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(createBody).toMatchObject({ scope: "tenant", reason: "WP14-C litigation hold" });
    expect(createBody).not.toHaveProperty("subjectUserId");

    // Server truth: one active tenant-wide hold, rendered as an Active card.
    let hold: LegalHoldRow | undefined;
    await expect.poll(async () => {
      const rows = await listHolds(request, owner, slug);
      hold = rows.find((row) => row.reason === "WP14-C litigation hold");
      return hold?.active;
    }).toBe(true);
    const holdId = hold?.id as string;
    const holdCard = cardByHeading(page, holdId);
    await expect(holdCard.getByText(/^active$/i).first()).toBeVisible();
    await expect(holdCard.getByText(/WP14-C litigation hold/)).toBeVisible();

    // --- Delete request lands in blocked_legal_hold while the hold is on ---
    const deletion = await createPrivacyRequest(request, owner, slug, "delete", userId);
    expect(deletion.state).toBe("requested");
    const approved = await verifyApprove(request, owner, slug, deletion.id);
    expect(approved.state).toBe("in_review");

    const blockedExecute = await executeRequest(request, owner, slug, deletion.id);
    expect(blockedExecute.status(), "first execute while held").toBe(200);
    const blockedBody = await blockedExecute.json();
    const blockedRow = (blockedBody.data ?? blockedBody) as PrivacyRow;
    expect(blockedRow.state).toBe("blocked_legal_hold");

    const retryExecute = await executeRequest(request, owner, slug, deletion.id);
    expect(retryExecute.status(), "retry execute while held").toBe(409);

    // TN-09 shows the held delete with no execute control for non-export rows.
    // Go's state graph only allows blocked_legal_hold -> in_review, so the
    // card offers Approve (re-approval) rather than a direct execute.
    await page.reload();
    await expect(page.getByRole("heading", { level: 1, name: /privacy/i })).toBeVisible();
    const deleteCard = cardByHeading(page, deletion.id);
    await expect(deleteCard.getByText(/blocked legal hold/i).first()).toBeVisible();
    await expect(deleteCard.getByRole("button", { name: /execute export/i })).toHaveCount(0);
    await expect(deleteCard.getByRole("button", { name: /^approve$/i })).toBeVisible();

    // --- Revoke through the UI; empty reason is refused client-side --------
    await cardByHeading(page, holdId).getByRole("button", { name: /revoke legal hold/i }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: /revoke this legal hold/i })).toBeVisible();
    let revokePosts = 0;
    page.on("request", (req) => {
      if (req.method() === "POST" && req.url().includes(`/privacy/legal-holds/${holdId}/revoke`)) {
        revokePosts += 1;
      }
    });
    await dialog.getByRole("button", { name: /^revoke legal hold$/i }).click();
    await expect(dialog.getByText(/reason is required/i)).toBeVisible();
    expect(revokePosts).toBe(0);

    const revokePost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/privacy/legal-holds/${holdId}/revoke`)
      && response.request().method() === "POST",
    );
    await dialog.locator("#privacy-revoke-reason").fill("Matter closed");
    await dialog.getByRole("button", { name: /^revoke legal hold$/i }).click();
    const revoked = await revokePost;
    expect(revoked.status(), `${revoked.url()} returned ${revoked.status()}`).toBe(200);

    // The row is kept for audit, now inactive with the recorded reason.
    await expect.poll(async () => {
      const rows = await listHolds(request, owner, slug);
      const row = rows.find((candidate) => candidate.id === holdId);
      return row ? `${row.active}:${row.revokeReason}` : "missing";
    }).toBe("false:Matter closed");
    const revokedCard = cardByHeading(page, holdId);
    await expect(revokedCard.getByText(/^revoked$/i).first()).toBeVisible();

    // --- Delete execution is no longer hold-blocked -------------------------
    // Go's state graph requires blocked_legal_hold -> in_review (re-approval)
    // before executing; the TN-09 card offers Approve for exactly that step.
    // The stub anonymizer records the call and writes nothing; completed here
    // asserts only that the hold no longer blocks, not that data was deleted.
    const reapproved = await verifyApprove(request, owner, slug, deletion.id);
    expect(reapproved.state).toBe("in_review");
    const finalExecute = await executeRequest(request, owner, slug, deletion.id);
    expect(finalExecute.status(), "execute after revocation").toBe(200);
    const finalBody = await finalExecute.json();
    const finalRow = (finalBody.data ?? finalBody) as PrivacyRow;
    expect(finalRow.state).toBe("completed");

    await expect.poll(async () => {
      const rows = await listPrivacy(request, owner, slug);
      return rows.find((row) => row.id === deletion.id)?.state;
    }).toBe("completed");
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the legal holds card at 390px without overflow", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner } = await setupWorkspace(request, email, password, "privholdid");

    const holdResponse = await request.post(`${apiBase()}/tenants/${slug}/privacy/legal-holds`, {
      headers: owner,
      data: { scope: "tenant", reason: "WP14-C Indonesian hold" },
    });
    expectStatus(holdResponse, 201);

    await page.context().addCookies([{
      name: "lms.locale",
      value: "id",
      domain: "127.0.0.1",
      path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/privacy`);

    await expect(page.getByRole("heading", { name: /penahanan hukum/i }).first()).toBeVisible();
    await expect(page.getByRole("button", { name: /tempatkan penahanan hukum/i })).toBeVisible();
    await expect(page.getByRole("button", { name: /cabut penahanan hukum/i }).first()).toBeVisible();

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
