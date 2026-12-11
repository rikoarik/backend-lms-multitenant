import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * TN-04 live verification: tenant roles & permissions.
 *
 * Proves against the real Go API through the real Next UI:
 * - the loader composes only GET /members + GET /branches and derives
 *   role cards from the returned member records (member counts per
 *   role; the owner view includes the pending `invited` learner, a
 *   learner view counts active members only);
 * - no endpoint returns a permission matrix or branch grants, so the
 *   matrix renders its honest "not provided" state, branch-grant rows
 *   show `—`, and no grant level is ever displayed;
 * - role/ownership changes have no endpoint (probed 404 in REST): the
 *   card-level Unavailable action is disabled with its reason, the
 *   high-risk dialog's confirm records nothing (blocked result, owner
 *   count unchanged in REST), and the grant-change preview executes
 *   nothing;
 * - a learner sees the preview with grant actions disabled;
 * - ID locale renders at 390px without overflow.
 */

interface RolesFixture {
  slug: string;
  orgName: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
}

async function inviteAccepted(
  request: APIRequestContext, ownerHeaders: Record<string, string>,
  slug: string, email: string, role: string, displayName: string, password: string,
) {
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role },
  });
  expectStatus(invite, 201);
  const { data } = await invite.json() as { data: { invitationId: string; token: string } };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName },
  }), 201);
  const headers = await signIn(request, email, password);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers, data: { invitationId: data.invitationId },
  }), 403);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers, data: { token: data.token },
  }), 200);
  return headers;
}

async function setupFixture(request: APIRequestContext): Promise<RolesFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-tn04-${suffix}`;
  const orgName = `Live TN04 ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);

  const password = `test-password-${suffix}`;
  await inviteAccepted(
    request, ownerHeaders, slug,
    `tn04-instructor-${suffix}@example.test`, "instructor", "TN04 Instructor", password,
  );
  const learnerEmail = `tn04-learner-${suffix}@example.test`;
  const learnerHeaders = await inviteAccepted(
    request, ownerHeaders, slug, learnerEmail, "learner", "TN04 Learner", password,
  );
  expectStatus(await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders,
    data: { email: `pending-${suffix}@example.test`, role: "learner" },
  }), 201);
  expectStatus(await request.post(`${apiBase()}/tenants/${slug}/branches`, {
    headers: ownerHeaders,
    data: { name: "Annex", code: "ANX4", timeZone: "Asia/Jakarta", address: "" },
  }), 201);
  return {
    slug, orgName, ownerHeaders, learnerEmail,
    learnerPassword: password, learnerHeaders,
  };
}

async function openTenant(
  page: Page, fixture: RolesFixture, email: string, password: string,
) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

interface MemberRow { role?: string; status?: string }

async function roleCounts(
  request: APIRequestContext, slug: string, headers: Record<string, string>,
): Promise<Record<string, number>> {
  const resp = await request.get(`${apiBase()}/tenants/${slug}/members`, { headers });
  expectStatus(resp, 200);
  const members = ((await resp.json()).data.members) as MemberRow[];
  const counts: Record<string, number> = {};
  for (const member of members) counts[member.role ?? "?"] = (counts[member.role ?? "?"] ?? 0) + 1;
  return counts;
}

test.describe("TN-04 tenant roles & permissions", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner previews role counts, honest empty matrix, and non-executing high-risk review", async ({
    page, request,
  }) => {
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders, learnerHeaders } = fixture;

    // Counts derive from returned rows: owner sees the pending learner.
    expect(await roleCounts(request, slug, ownerHeaders))
      .toMatchObject({ owner: 1, instructor: 1, learner: 2 });
    expect(await roleCounts(request, slug, learnerHeaders))
      .toMatchObject({ owner: 1, instructor: 1, learner: 1 });

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(`${apiBase()}/tenants/${slug}/members`, {
      headers: secondHeaders,
    })).status()).toBe(404);
    expect((await request.get(`${apiBase()}/tenants/${slug}/branches`, {
      headers: secondHeaders,
    })).status()).toBe(404);

    // No role/ownership-change endpoint exists.
    expect((await request.post(`${apiBase()}/tenants/${slug}/transfer-owner`, {
      headers: ownerHeaders, data: { email: "x@example.test" },
    })).status()).toBe(404);
    expect((await request.post(`${apiBase()}/tenants/${slug}/members/role`, {
      headers: ownerHeaders, data: { email: "x@example.test", role: "admin" },
    })).status()).toBe(404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    const account = requireCredentials(verifiedOwner);
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${slug}/organization/roles`);
    await expect(page.getByRole("heading", { level: 1, name: /roles/i })).toBeVisible();
    await expect(page.getByText(/3 roles/).first()).toBeVisible();
    await expect(page.getByText(/0 permission areas/).first()).toBeVisible();
    await expect(page.getByText(/role names and member counts come from/i).first()).toBeVisible();
    await expect(page.getByText(/2 members/).first()).toBeVisible();
    await expect(page.getByText(/permission matrix not provided/i)).toBeVisible();
    await expect(page.getByText(/no grant level is displayed/i).first()).toBeVisible();
    await expect(page.getByText("MAIN").first()).toBeVisible();
    await expect(page.getByText("ANX4").first()).toBeVisible();
    await expect(page.getByText(/role or ownership-change endpoint does not exist/i).first())
      .toBeVisible();
    await expect(page.getByText(/role and ownership changes have no api endpoint/i).first())
      .toBeVisible();
    await expect(page.getByRole("button", { name: /^unavailable$/i }).first()).toBeDisabled();

    // Grant preview executes nothing.
    await page.getByRole("button", { name: /preview grant change/i }).first().click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await expect(page.getByText(/no role, branch scope or grant is changed/i)).toBeVisible();
    await page.getByRole("button", { name: /close preview/i }).click();
    await expect(page.getByRole("dialog")).toBeHidden();

    // High-risk review: confirming records nothing and is blocked.
    await page.getByRole("button", { name: /review high-risk change/i }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await expect(page.getByText(/previews role membership only/i)).toBeVisible();
    await page.getByRole("dialog").getByRole("button", { name: /^unavailable$/i }).click();
    await expect(page.getByText(/ownership review could not be started/i)).toBeVisible();
    expect(await roleCounts(request, slug, ownerHeaders))
      .toMatchObject({ owner: 1, instructor: 1, learner: 2 });
    expect(pageErrors).toEqual([]);
  });

  test("learner previews roles with grant actions disabled", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const { slug, learnerHeaders } = fixture;
    expect(await roleCounts(request, slug, learnerHeaders))
      .toMatchObject({ owner: 1, instructor: 1, learner: 1 });

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await openTenant(page, fixture, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/organization/roles`);
    await expect(page.getByRole("heading", { level: 1, name: /roles|peran/i })).toBeVisible();
    await expect(page.getByText(/3 roles/).first()).toBeVisible();
    await expect(page.getByText("MAIN").first()).toBeVisible();
    await expect(page.getByRole("button", { name: /review high-risk change/i })).toBeDisabled();
    await expect(page.getByRole("button", { name: /preview grant change/i }).first())
      .toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale roles at 390px without overflow", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const account = requireCredentials(verifiedOwner);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/organization/roles`);
    await expect(page.getByRole("heading", { level: 1, name: /peran/i })).toBeVisible();
    await expect(page.getByText("MAIN").first()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
