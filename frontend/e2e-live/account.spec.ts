import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext } from "@playwright/test";
import {
  hasCredentials, requireCredentials, requireLocalTestURL,
  secondVerifiedOwner, secondVerifiedOwnerPrerequisite, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

/**
 * Team Account & Auth live verification.
 *
 * Proves the four wired actions against the real Go API through the real Next
 * UI: preferences are saved, another session is revoked, a deletion request is
 * recorded (and still pending), and an invitation is declined.
 */

async function signIn(request: APIRequestContext, base: string, email: string, password: string) {
  const response = await request.post(`${base}/auth/sign-in`, { data: { email, password } });
  expect(response.status(), "sign-in").toBe(200);
  const { data }: { data: { token: string } } = await response.json();
  return `Bearer ${data.token}`;
}

test("account self-service actions run against the live API", async ({ page, request, baseURL }) => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  test.skip(!hasCredentials(secondVerifiedOwner), secondVerifiedOwnerPrerequisite);
  if (!baseURL) throw new Error("The local web URL is required.");
  requireLocalTestURL(baseURL);
  const base = requireLocalTestURL(process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1");
  const { email, password } = requireCredentials(secondVerifiedOwner);
  const owner = requireCredentials(verifiedOwner);
  expect(email.toLowerCase(), "the invite recipient must differ from the workspace owner").not.toBe(owner.email.toLowerCase());
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-account-${suffix}`;

  // A second, non-current session so the revoke control has a real target.
  await signIn(request, base, email, password);

  const ownerAuth = await signIn(request, base, owner.email, owner.password);
  const provisioned = await request.post(`${base}/tenants/provision`, {
    headers: { Authorization: ownerAuth },
    data: { organizationName: `Account ${suffix}`, slug, preset: "school", branchName: "Main" },
  });
  expect(provisioned.status()).toBe(201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers: { Authorization: ownerAuth },
    data: { email, role: "instructor" },
  });
  expect(invitation.status()).toBe(201);

  // UI sign-in: the browser session becomes the current one.
  await page.goto("/auth/sign-in");
  await page.waitForLoadState("networkidle");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);

  // --- preferences ---------------------------------------------------------
  await page.goto("/account/profile");
  await expect(page.getByRole("heading", { name: "Profile & preferences" })).toBeVisible();
  await page.locator("#pref-locale").click();
  await page.getByRole("option", { name: "English", exact: true }).click();
  await page.locator("#pref-tz").click();
  await page.getByRole("option", { name: /Asia\/Makassar/ }).click();
  await page.locator("#pref-email").check();
  await page.getByRole("button", { name: "Save preferences", exact: true }).click();
  await expect(page.getByText(/Preferences saved/)).toBeVisible();

  // --- sessions ------------------------------------------------------------
  const sessions = await request.get(`${base}/account/sessions`, {
    headers: { Authorization: await signIn(request, base, email, password) },
  });
  expect(sessions.status()).toBe(200);
  const { data: sessionData }: { data: { sessions: { id: string; current: boolean }[] } } = await sessions.json();
  expect(sessionData.sessions.length).toBeGreaterThan(1);
  await page.locator("button:not([disabled])", { hasText: "Revoke" }).first().click();
  await page.getByRole("button", { name: "Revoke session", exact: true }).click();
  await expect(page.getByText(/Session revoked/)).toBeVisible();

  // --- deletion request ----------------------------------------------------
  await page.getByRole("button", { name: "Request deletion", exact: true }).click();
  await page.locator("#delete-confirm").fill("DELETE");
  await page.getByRole("button", { name: "Record request", exact: true }).click();
  await expect(page.getByText("Deletion request recorded", { exact: true })).toBeVisible();
  await expect(page.getByText(/pending_verification/)).toBeVisible();
  // The account is still usable: recording intent is not deletion.
  const me = await request.get(`${base}/auth/me`, {
    headers: { Authorization: await signIn(request, base, email, password) },
  });
  expect(me.status()).toBe(200);

  // --- decline invitation --------------------------------------------------
  await page.goto("/account/workspaces");
  const invitations = page.getByRole("region", { name: "Invitations", exact: true });
  const invitationName = `Account ${suffix}`;
  const row = invitations.locator("section").filter({ has: page.getByText(invitationName, { exact: true }) });
  const { data: invited }: { data: { invitationId: string } } = await invitation.json();
  const declined = page.waitForResponse((response) =>
    response.url().endsWith(`/tenant-invitations/${invited.invitationId}/decline`) && response.request().method() === "POST",
  );
  await row.getByRole("button", { name: "Decline", exact: true }).click();
  expect((await declined).ok()).toBe(true);
  await expect(page.getByText(/Invitation declined/)).toBeVisible();
  const after = await request.get(`${base}/account/invitations`, {
    headers: { Authorization: await signIn(request, base, email, password) },
  });
  expect(after.status()).toBe(200);
  const { data: afterData }: { data: { invitations: { id: string }[] } } = await after.json();
  expect(afterData.invitations.some(({ id }) => id === invited.invitationId)).toBe(false);
});
