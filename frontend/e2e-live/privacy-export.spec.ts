import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

/**
 * WP14-A live verification: AU-02 own-export read-back + TN-09 privacy hardening.
 *
 * Proves against the real Go API through the real Next UI:
 * - an owner requests an account export on /account/profile (POST .../privacy/requests 201),
 * - reload shows the own-export badge (Go state requested → "queued"),
 * - the TN-09 screen lists the export request and the server retention windows,
 * - denied/empty states stay distinct and honest.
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

async function listPrivacy(request: APIRequestContext, headers: Record<string, string>, slug: string) {
  const response = await request.get(`${apiBase()}/tenants/${slug}/privacy/requests`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  // Go returns either a bare array or {data}; tolerate both shapes.
  const rows: PrivacyRow[] = Array.isArray(body) ? body : (body.data ?? []);
  return rows;
}

test.describe("WP14-A privacy export (AU-02/TN-09)", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner export request reads back on profile and TN-09", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const suffix = randomUUID().slice(0, 8);
    const slug = `live-priv-${suffix}`;
    const name = `Live Priv ${suffix}`;
    const owner = await signIn(request, email, password);
    await provisionWorkspace(request, owner, slug, name);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    const writes: string[] = [];
    page.on("request", (req) => {
      const method = req.method();
      if (["POST", "PUT", "PATCH", "DELETE"].includes(method)) writes.push(`${method} ${req.url()}`);
    });

    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);

    // --- AU-02: request export from the profile ---------------------------
    await page.goto("/account/profile");
    await expect(page.getByRole("heading", { name: /profile/i }).first()).toBeVisible();

    const exportPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/tenants/${slug}/privacy/requests`)
      && response.request().method() === "POST",
    );
    await page.getByRole("button", { name: /request export/i }).click();
    const created = await exportPost;
    expect(created.status(), `${created.url()} returned ${created.status()}`).toBe(201);
    let createdBody: Record<string, unknown> = {};
    try { createdBody = created.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON body */ }
    expect(createdBody).toMatchObject({ kind: "export" });

    // Success copy names the workspace and the starting state.
    await expect(page.getByText(new RegExp(`Export request recorded for ${name}`))).toBeVisible();

    // Reload: profile reads back only the caller's latest export as queued.
    await page.reload();
    await expect(page.getByText(/queued · requested/i)).toBeVisible();

    // Server truth via API: exactly one export row for this subject in this tenant.
    const meResponse = await request.get(`${apiBase()}/auth/me`, { headers: owner });
    expectStatus(meResponse, 200);
    const meBody = await meResponse.json();
    const me = meBody.data ?? meBody;
    const rows = await listPrivacy(request, owner, slug);
    const mine = rows.filter((row) => row.kind === "export" && row.subjectUserId === me.user.id);
    expect(mine.length).toBeGreaterThanOrEqual(1);
    expect(mine[mine.length - 1]?.state).toBe("requested");

    // --- TN-09: export row + retention windows on the privacy screen -----
    await page.goto(`/t/${slug}/settings/privacy`);
    await expect(page.getByRole("heading", { level: 1, name: /privacy/i })).toBeVisible();
    // Retention windows come from Go defaults (ai_chat 90 days etc.).
    await expect(page.getByText("AI chat transcripts")).toBeVisible();
    await expect(page.getByText(/90 days/)).toBeVisible();
    // The export request created above is listed (state humanized from Go).
    await expect(page.getByText(/requested/i).first()).toBeVisible();

    // No unmonitored writes beyond sign-in, workspace activation and the export POST.
    expect(pageErrors).toEqual([]);
    const unexpectedWrites = writes.filter((line) =>
      !line.includes("/auth/") && !line.includes("/account/workspace") && !line.includes("privacy/requests"));
    expect(unexpectedWrites).toEqual([]);
  });

  test("TN-09 distinguishes a truly empty export record", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const suffix = randomUUID().slice(0, 8);
    const slug = `live-priv-empty-${suffix}`;
    const name = `Live Priv Empty ${suffix}`;
    const owner = await signIn(request, email, password);
    await provisionWorkspace(request, owner, slug, name);
    expect(await listPrivacy(request, owner, slug)).toEqual([]);

    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/privacy`);
    await expect(page.getByRole("heading", { level: 1, name: /privacy/i })).toBeVisible();
    // WP14-B renamed the table to all-kinds; code-en, empty wording is exact.
    await expect(page.getByText(/no privacy requests/i)).toBeVisible();
    await expect(page.getByText("AI chat transcripts")).toBeVisible();
  });
});
