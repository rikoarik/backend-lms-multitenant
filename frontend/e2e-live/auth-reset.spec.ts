import { execFileSync } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus } from "./invitation-helpers";
import { requireLocalTestURL } from "./verified-owners";

/**
 * WP14-AJ follow-on WP14-AK live verification: AU-01 live password reset.
 *
 * Proves against the real Go API through the real Next UI:
 * - UI: sign-in -> Forgot password -> reset-request -> reset-sent ->
 *   reset-confirm. Mismatched confirmation is refused client-side;
 *   a weak password and a wrong token surface Go's honest refusal;
 *   a valid code changes the password (reset-done view), and signing
 *   in with the new password lands on the workspace selector.
 * - REST: generic reset requests for known/unknown/malformed emails,
 *   bad-token/mismatch/weak 400s, valid completion, single-use reuse
 *   refusal, prior session revocation, old password rejected.
 *
 * Reset delivery in this build is sealed/outbox-only (no email sink
 * delivers the raw code and the API does not expose a dev token), so
 * the spec seeds ONE disposable-DB `password_resets` row per token
 * (SHA-256 hash of a known raw code, matching domain HashToken) via
 * psql — the same fixture pattern as workspace.spec.ts attendance
 * seeding. Requires PW_FIXTURE_DB + PW_FIXTURE_SOCKET (or a
 * PW_INBOX_DIR whose sibling s/socket is the disposable socket).
 */

interface ResetFixture {
  email: string;
  userId: string;
  oldPassword: string;
  newPassword: string;
  oldToken: string;
  uiToken: string;
}

const base = () => apiBase();

function fixtureSocket(): string {
  if (process.env.PW_FIXTURE_SOCKET) return process.env.PW_FIXTURE_SOCKET;
  const inbox = process.env.PW_INBOX_DIR;
  if (inbox?.endsWith("/inbox")) return `${inbox.slice(0, -"/inbox".length)}/s/socket`;
  return "/tmp";
}

function seedResetToken(userId: string, raw: string) {
  const db = process.env.PW_FIXTURE_DB;
  if (!db || !/^dexotic_[a-z0-9_]+$/.test(db)) {
    throw new Error("Set PW_FIXTURE_DB to the disposable dexotic_* database.");
  }
  const hash = createHash("sha256").update(raw).digest("hex");
  execFileSync("psql", [
    "-XAtq", "-h", fixtureSocket(), "-U", process.env.PW_FIXTURE_USER ?? "dexotic_migrator",
    "-d", db, "-v", "ON_ERROR_STOP=1",
    "-v", `user_id=${userId}`, "-v", `token_hash=${hash}`,
  ], {
    encoding: "utf8",
    input: `INSERT INTO password_resets(id, user_id, token_hash, expires_at, created_at)
      VALUES (gen_random_uuid(), :'user_id', :'token_hash', now() + interval '60 minutes', now());`,
  });
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

async function setupFixture(request: APIRequestContext): Promise<ResetFixture> {
  const suffix = randomBytes(4).toString("hex");
  const email = `ak-${suffix}@example.test`;
  const oldPassword = "ak-old-password-1";
  const newPassword = "ak-new-password-2";
  const registered = await request.post(`${base()}/auth/register`, {
    data: { email, password: oldPassword, displayName: `AK ${suffix}` },
  });
  expectStatus(registered, 201);
  const userId = ((await dataOf(registered)).user as { id: string }).id;
  const signedIn = await request.post(`${base()}/auth/sign-in`, {
    data: { email, password: oldPassword },
  });
  expectStatus(signedIn, 200);
  const oldToken = (await dataOf(signedIn)).token as string;
  const uiToken = randomBytes(32).toString("hex");
  seedResetToken(userId, uiToken);
  return { email, userId, oldPassword, newPassword, oldToken, uiToken };
}

let fixture: ResetFixture;

test.describe("WP14-AK AU-01 live password reset", () => {
  test.skip(!process.env.PW_FIXTURE_DB, "Set PW_FIXTURE_DB to the disposable dexotic_* database.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("UI reset flow changes the password; new password signs in", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await page.goto("/auth/sign-in");
    await expect(
      page.getByRole("heading", { level: 1, name: "Sign in to your account" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Forgot password" }).click();
    await expect(
      page.getByRole("heading", { level: 1, name: "Reset your password" }),
    ).toBeVisible();
    await page.locator("#reset-email").fill(fixture.email);
    await page.getByRole("button", { name: "Request a reset code" }).click();
    await expect(
      page.getByRole("heading", { level: 1, name: "Check your email" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Enter a reset code" }).click();
    await expect(
      page.getByRole("heading", { level: 1, name: "Choose a new password" }),
    ).toBeVisible();

    const fillConfirm = async (token: string, password: string, confirm: string) => {
      await page.locator("#reset-token").fill(token);
      await page.locator("#reset-password").fill(password);
      await page.locator("#reset-confirm").fill(confirm);
    };
    const submit = () =>
      page.getByRole("button", { name: "Change password" }).click();

    // Mismatched confirmation refused before any request is sent.
    await fillConfirm(fixture.uiToken, fixture.newPassword, `${fixture.newPassword}x`);
    await submit();
    await expect(page.getByText("Passwords do not match.")).toBeVisible();

    // Weak password: Go validation surfaced honestly.
    await fillConfirm(fixture.uiToken, "short1", "short1");
    await submit();
    await expect(page.getByText(/Password not changed/)).toBeVisible();
    await expect(page.getByText(/password meets the requirements/)).toBeVisible();

    // Wrong token: Go invalid_recovery_token surfaced honestly.
    await fillConfirm("cd".repeat(32), fixture.newPassword, fixture.newPassword);
    await submit();
    await expect(page.getByText(/invalid, expired or already used/)).toBeVisible();

    // Valid code: password changed, done view shown.
    await fillConfirm(fixture.uiToken, fixture.newPassword, fixture.newPassword);
    await submit();
    await expect(
      page.getByRole("heading", { level: 1, name: "Password changed" }),
    ).toBeVisible();
    await expect(page.getByText(/Your password was changed\. Sign in again\./))
      .toBeVisible();

    // Sign in with the NEW password lands on the workspace selector.
    await page.getByRole("button", { name: "Return to sign in" }).click();
    await page.locator("#signin-email").fill(fixture.email);
    await page.locator("#signin-password").fill(fixture.newPassword);
    await page.getByRole("button", { name: /^Continue$/ }).click();
    await expect(page).toHaveURL(/\/account\/workspaces$/);

    expect(pageErrors).toEqual([]);
  });

  test("REST reset contract: generic requests, validation, single-use, revocation", async ({ request }) => {
    const reset = `${base()}/auth/password-reset`;
    const complete = (token: string, password: string, confirm: string) =>
      request.post(`${reset}/complete`, { data: { token, password, confirm } });

    // Generic responses: no account enumeration, no dev token exposed.
    for (const email of [fixture.email, "ghost-ak@example.test", "not-an-email"]) {
      const res = await request.post(`${reset}/request`, { data: { email } });
      expectStatus(res, 200);
      const data = await dataOf(res);
      expect(data.status).toBe("sent_generic");
      expect(data.devToken).toBeUndefined();
    }

    // Seed a fresh token: the UI reset above invalidated prior codes.
    const restToken = randomBytes(32).toString("hex");
    seedResetToken(fixture.userId, restToken);

    // Bad token / mismatch / weak password refused.
    expectStatus(await complete("ef".repeat(32), fixture.newPassword, fixture.newPassword), 400);
    expectStatus(await complete(restToken, fixture.newPassword, `${fixture.newPassword}x`), 400);
    expectStatus(await complete(restToken, "onlyletters", "onlyletters"), 400);
    expectStatus(await complete(restToken, "short1", "short1"), 400);

    // Valid completion, then the same code cannot be reused.
    const done = await complete(restToken, fixture.newPassword, fixture.newPassword);
    expectStatus(done, 200);
    expect((await dataOf(done)).status).toBe("done");
    expectStatus(await complete(restToken, fixture.newPassword, fixture.newPassword), 400);

    // Prior session revoked by the reset; old password no longer signs in.
    expectStatus(await request.get(`${base()}/auth/me`, {
      headers: { Authorization: `Bearer ${fixture.oldToken}` },
    }), 403);
    // Go rejects wrong credentials with 400 invalid credentials
    // (frontend treats 400/401 both as invalid).
    expectStatus(await request.post(`${base()}/auth/sign-in`, {
      data: { email: fixture.email, password: fixture.oldPassword },
    }), 400);
    expectStatus(await request.post(`${base()}/auth/sign-in`, {
      data: { email: fixture.email, password: fixture.newPassword },
    }), 200);
  });

  test("reset-request ID locale renders at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const p: Page = await context.newPage();
    p.on("pageerror", (error) => pageErrors.push(String(error)));
    await p.goto("/auth/sign-in");
    await p.getByRole("button", { name: "Forgot password" }).click();
    await p.setViewportSize({ width: 390, height: 844 });
    await p.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await p.reload();
    await p.getByRole("button", { name: /lupa/i }).click().catch(() => undefined);
    await expect(p.locator("html")).toHaveAttribute("lang", "id");
    await expect(p.getByText("Atur ulang kata sandi").first()).toBeVisible();
    expect(await p.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
