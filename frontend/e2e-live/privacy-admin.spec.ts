import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

/**
 * WP14-B live verification: TN-09 privacy verify/execute admin workflow.
 *
 * Proves against the real Go API through the real Next UI:
 * - an export request created via API starts "requested" with Execute disabled,
 * - Begin verification -> verifying, Approve (membership) -> in_review,
 * - Execute export (confirmed in dialog) -> completed, profile badge "ready",
 * - Reject requires a reason, then profile badge "denied",
 * - ID locale renders the review controls at 390px without overflow.
 * The Go sink is the provisional stub: execution records the job, no file.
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
  requestedBy: string;
}

async function listPrivacy(request: APIRequestContext, headers: Record<string, string>, slug: string) {
  const response = await request.get(`${apiBase()}/tenants/${slug}/privacy/requests`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  const rows: PrivacyRow[] = Array.isArray(body) ? body : (body.data ?? []);
  return rows;
}

async function createExport(
  request: APIRequestContext,
  headers: Record<string, string>,
  slug: string,
  subjectUserId: string,
) {
  const response = await request.post(`${apiBase()}/tenants/${slug}/privacy/requests`, {
    headers,
    data: {
      kind: "export",
      subjectUserId,
      idempotencyKey: `pw-admin-${randomUUID()}`,
      note: "Requested for WP14-B live verification.",
    },
  });
  expectStatus(response, 201);
  const body = await response.json();
  return (body.data ?? body) as PrivacyRow;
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

function reviewCard(page: Page, id: string) {
  return page.locator("div").filter({ has: page.getByRole("heading", { name: id, level: 3 }) });
}

test.describe("WP14-B privacy admin (TN-09 verify/execute)", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("begin -> approve -> execute completes and profile reads ready", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner, userId } = await setupWorkspace(request, email, password, "privadm");
    const created = await createExport(request, owner, slug, userId);
    expect(created.state).toBe("requested");

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/privacy`);
    await expect(page.getByRole("heading", { level: 1, name: /privacy/i })).toBeVisible();

    const card = reviewCard(page, created.id);
    await expect(card.getByText(/requested/i).first()).toBeVisible();
    // Execute is disabled until verification reaches in_review.
    await expect(card.getByRole("button", { name: /execute export/i })).toBeDisabled();

    // --- Begin verification ---------------------------------------------
    const beginPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/privacy/requests/${created.id}/verify`)
      && response.request().method() === "POST",
    );
    await card.getByRole("button", { name: /begin verification/i }).click();
    const begun = await beginPost;
    expect(begun.status(), `${begun.url()} returned ${begun.status()}`).toBe(200);
    let beginBody: Record<string, unknown> = {};
    try { beginBody = begun.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(beginBody).toMatchObject({ decision: "begin" });
    // reload() remounts the screen, so assert durable card state, not the
    // transient result alert.
    await expect(card.getByText(/^verifying$/i).first()).toBeVisible();
    await expect(card.getByRole("button", { name: /^approve$/i })).toBeVisible();

    // --- Approve (membership method) -> in_review ------------------------
    const approvePost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/privacy/requests/${created.id}/verify`)
      && response.request().method() === "POST",
    );
    await card.getByRole("button", { name: /^approve$/i }).click();
    const approved = await approvePost;
    expect(approved.status(), `${approved.url()} returned ${approved.status()}`).toBe(200);
    let approveBody: Record<string, unknown> = {};
    try { approveBody = approved.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(approveBody).toMatchObject({ decision: "approve", method: "membership" });
    await expect(card.getByText(/^in review$/i).first()).toBeVisible();
    await expect(card.getByRole("button", { name: /execute export/i })).toBeEnabled();

    // --- Execute export via confirm dialog -------------------------------
    const executePost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/privacy/requests/${created.id}/execute`)
      && response.request().method() === "POST",
    );
    await card.getByRole("button", { name: /execute export/i }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: /execute export/i }).click();
    const executed = await executePost;
    expect(executed.status(), `${executed.url()} returned ${executed.status()}`).toBe(200);

    // Server truth: stub sink completed the request synchronously.
    await expect.poll(async () => {
      const rows = await listPrivacy(request, owner, slug);
      return rows.find((row) => row.id === created.id)?.state;
    }).toBe("completed");
    await expect(card.getByText(/^completed$/i).first()).toBeVisible();
    await expect(card.getByRole("button", { name: /execute export/i })).toHaveCount(0);

    // Profile badge reads back "ready" for the completed own export.
    await page.goto("/account/profile");
    await expect(page.getByText(/ready · requested/i)).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("reject requires a reason and profile reads denied", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner, userId } = await setupWorkspace(request, email, password, "privrej");
    const created = await createExport(request, owner, slug, userId);
    expect(created.state).toBe("requested");

    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/privacy`);
    await expect(page.getByRole("heading", { level: 1, name: /privacy/i })).toBeVisible();

    const card = reviewCard(page, created.id);
    await card.getByRole("button", { name: /begin verification/i }).click();
    await expect(card.getByText(/^verifying$/i).first()).toBeVisible();
    await expect(card.getByRole("button", { name: /^reject$/i })).toBeVisible();

    // Open reject; confirming with no reason is refused client-side.
    await card.getByRole("button", { name: /^reject$/i }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("heading", { name: /reject this request/i })).toBeVisible();
    let verifyPosts = 0;
    page.on("request", (req) => {
      if (req.method() === "POST" && req.url().includes(`/privacy/requests/${created.id}/verify`)) {
        verifyPosts += 1;
      }
    });
    await dialog.getByRole("button", { name: /^reject$/i }).click();
    await expect(dialog.getByText(/reason is required/i)).toBeVisible();
    expect(verifyPosts).toBe(0);

    const rejectPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/privacy/requests/${created.id}/verify`)
      && response.request().method() === "POST",
    );
    await dialog.locator("#privacy-reject-reason").fill("Identity could not be established.");
    await dialog.getByRole("button", { name: /^reject$/i }).click();
    const rejected = await rejectPost;
    expect(rejected.status(), `${rejected.url()} returned ${rejected.status()}`).toBe(200);
    let rejectBody: Record<string, unknown> = {};
    try { rejectBody = rejected.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(rejectBody).toMatchObject({ decision: "reject", reason: "Identity could not be established." });

    await expect.poll(async () => {
      const rows = await listPrivacy(request, owner, slug);
      return rows.find((row) => row.id === created.id)?.state;
    }).toBe("rejected");

    await page.goto("/account/profile");
    await expect(page.getByText(/denied · requested/i)).toBeVisible();
  });

  test("ID locale renders review controls at 390px without overflow", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner, userId } = await setupWorkspace(request, email, password, "privid");
    const created = await createExport(request, owner, slug, userId);
    expect(created.state).toBe("requested");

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

    await expect(page.getByRole("heading", { name: /permintaan privasi/i }).first()).toBeVisible();
    const card = reviewCard(page, created.id);
    await expect(card.getByRole("button", { name: /mulai verifikasi/i })).toBeVisible();
    await expect(card.getByRole("button", { name: /jalankan ekspor/i })).toBeDisabled();

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
