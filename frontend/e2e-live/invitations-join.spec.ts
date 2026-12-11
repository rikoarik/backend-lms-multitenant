import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import {
  hasCredentials,
  requireCredentials,
  verifiedOwner,
  verifiedOwnerPrerequisite,
} from "./verified-owners";
import {
  LANDING,
  apiBase,
  expectStatus,
  inboxCode,
  provisionWorkspace,
  signIn,
} from "./invitation-helpers";

test.describe("real Go invitations", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);

  test("invitee verifies the address, accepts from the workspace list and opens the new workspace", async ({ page, request }) => {
    test.skip(!process.env.PW_INBOX_DIR, "Set PW_INBOX_DIR to the local delivery sink inbox directory for the invitee leg.");
    const { email, password } = requireCredentials(verifiedOwner);
    const suffix = randomUUID().slice(0, 8);
    const slug = `invite-join-${suffix}`;
    const name = `Invite Join ${suffix}`;
    const invitee = `invitee-join-${suffix}@example.test`;
    const inviteePassword = `test-password-${suffix}`;

    const owner = await signIn(request, email, password);
    await provisionWorkspace(request, owner, slug, name);
    expectStatus(await request.post(`${apiBase()}/tenants/${slug}/invites`, {
      headers: owner,
      data: { email: invitee, role: "learner" },
    }), 201);

    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email: invitee, password: inviteePassword, displayName: "Invited learner" },
    }), 201);
    expectStatus(await request.post(`${apiBase()}/auth/email-verification/request`, { data: { email: invitee } }), 200);
    const code = await inboxCode(process.env.PW_INBOX_DIR!, invitee, "email_verification");
    expectStatus(await request.post(`${apiBase()}/auth/email-verification/confirm`, { data: { token: code } }), 200);

    await page.goto("/auth/sign-in");
    await page.locator("#signin-email").fill(invitee);
    await page.locator("#signin-password").fill(inviteePassword);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`${LANDING}$`));

    const invitation = page.locator("section")
      .filter({ hasText: name })
      .filter({ has: page.getByRole("button", { name: "Accept", exact: true }) });
    await expect(invitation.first()).toBeVisible();
    await invitation.first().getByRole("button", { name: "Accept", exact: true }).click();
    await expect(page.getByText(`You joined ${name}.`)).toBeVisible();

    // Accepting refreshes the app session, so the membership is usable without signing in again.
    const membership = page.getByRole("article").filter({ hasText: name });
    await expect(membership).toBeVisible();
    await membership.getByRole("button", { name: "Open workspace", exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/t/${slug}/learn$`));
  });
});
