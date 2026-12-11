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
  provisionWorkspace,
  signIn,
} from "./invitation-helpers";

test.describe("real Go invitations", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);

  test("owner invites a member from the roster and the invited row appears without a reload", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const suffix = randomUUID().slice(0, 8);
    const slug = `invite-ui-${suffix}`;
    const name = `Invite UI ${suffix}`;
    const invitee = `invitee-ui-${suffix}@example.test`;
    const headers = await signIn(request, email, password);
    await provisionWorkspace(request, headers, slug, name);

    await page.goto("/auth/sign-in");
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`${LANDING}$`));

    await page.goto(`/t/${slug}/organization/members`);
    await expect(page.getByRole("heading", { name: "Members", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Invite member", exact: true }).click();
    await page.locator("#invite-email").fill(invitee);
    await page.locator("#invite-role").click();
    await page.getByRole("option", { name: "Learner", exact: true }).click();
    // The Go handler accepts email and role only; both extra controls are disabled.
    await expect(page.locator("#invite-branch")).toBeDisabled();
    await expect(page.locator("#invite-message")).toBeDisabled();

    await page.getByRole("button", { name: "Send invitation", exact: true }).click();
    await expect(page.getByText(`Invitation created for ${invitee}.`)).toBeVisible();
    const row = page.getByRole("row").filter({ hasText: invitee });
    await expect(row).toBeVisible();
    await expect(row).toContainText(/Invited/i);

    const roster = await request.get(`${apiBase()}/tenants/${slug}/members`, { headers });
    expectStatus(roster, 200);
    const { data }: { data: { members: { email: string; role: string; status: string }[] } } = await roster.json();
    expect(data.members).toContainEqual(expect.objectContaining({
      email: invitee,
      role: "learner",
      status: "invited",
    }));
  });
});
