import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * TN-02 live verification: tenant branches.
 *
 * Proves against the real Go API through the real Next UI:
 * - GET /branches is membership-scoped: owner and an invited learner
 *   read 200, a non-member second owner reads 404, and only an
 *   organization administrator may POST (learner 403);
 * - validation is server-owned: a missing code is 400 "branch code
 *   must be 2-6 uppercase alphanumeric characters", an unknown field
 *   is 400 "invalid JSON body", a duplicate code is 409;
 * - the owner creates a branch through the real dialog (lowercase
 *   input is uppercased by the form, the server stores ANX9) and the
 *   row is durable in REST; the learner sees the branch list with
 *   creation disabled;
 * - capacity, departments and the plan branch limit are not part of
 *   the branch projection and render honestly empty instead of guessed;
 * - ID locale renders at 390px without overflow.
 */

interface BranchesFixture {
  slug: string;
  orgName: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
}

async function inviteLearner(
  request: APIRequestContext, ownerHeaders: Record<string, string>, slug: string, suffix: string,
) {
  const email = `tn02-learner-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data } = await invite.json() as { data: { invitationId: string; token: string } };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName: "TN02 learner" },
  }), 201);
  const learner = await signIn(request, email, password);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers: learner, data: { invitationId: data.invitationId },
  }), 403);
  expectStatus(await request.post(`${apiBase()}/tenant-invitations/accept`, {
    headers: learner, data: { token: data.token },
  }), 200);
  return { email, password, learner };
}

async function setupFixture(request: APIRequestContext): Promise<BranchesFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-tn02-${suffix}`;
  const orgName = `Live TN02 ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learner = await inviteLearner(request, ownerHeaders, slug, suffix);
  return {
    slug, orgName, ownerHeaders,
    learnerEmail: learner.email, learnerPassword: learner.password,
  };
}

async function openTenant(
  page: Page, fixture: BranchesFixture, email: string, password: string,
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

async function branchCodes(request: APIRequestContext, slug: string, headers: Record<string, string>) {
  const resp = await request.get(`${apiBase()}/tenants/${slug}/branches`, { headers });
  expectStatus(resp, 200);
  const { branches } = ((await resp.json()).data) as { branches: { code: string }[] };
  return branches.map((branch) => branch.code);
}

test.describe("TN-02 tenant branches", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner lists branches, creates one through the UI, duplicates are blocked", async ({
    page, request,
  }) => {
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders } = fixture;
    const url = `${apiBase()}/tenants/${slug}/branches`;

    // Server-owned validation and authorization, probed in REST.
    const noCode = await request.post(url, {
      headers: ownerHeaders, data: { name: "Annex", timeZone: "Asia/Jakarta", address: "" },
    });
    expectStatus(noCode, 400);
    expect(((await noCode.json()).error.message)).toContain("branch code must be 2-6");
    expectStatus(await request.post(url, {
      headers: ownerHeaders,
      data: { name: "Annex", code: "ANX9", timeZone: "Asia/Jakarta", address: "", capacity: 100 },
    }), 400);
    const duplicate = await request.post(url, {
      headers: ownerHeaders,
      data: { name: "Duplicate", code: "MAIN", timeZone: "Asia/Jakarta", address: "" },
    });
    expectStatus(duplicate, 409);
    expect(((await duplicate.json()).error.message)).toContain("record already exists");

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(url, { headers: secondHeaders })).status()).toBe(404);
    expect((await request.post(url, {
      headers: secondHeaders,
      data: { name: "Nope", code: "NOP1", timeZone: "UTC", address: "" },
    })).status()).toBe(404);
    expect(await branchCodes(request, slug, ownerHeaders)).toEqual(["MAIN"]);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    const account = requireCredentials(verifiedOwner);
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${slug}/organization/branches`);
    await expect(page.getByRole("heading", { level: 1, name: /branches/i })).toBeVisible();
    await expect(page.getByText("MAIN").first()).toBeVisible();
    await expect(page.getByText(/1 active branches/).first()).toBeVisible();
    await expect(page.getByText(/departments and groups are not exposed/i)).toBeVisible();
    await expect(page.getByText(/no departments are configured/i)).toBeVisible();
    await expect(page.getByText(/plan branch limit is not returned/i).first()).toBeVisible();

    // Invalid code: the server 400 keeps the dialog open with its message.
    await page.getByRole("button", { name: /add branch/i }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.locator("#branch-name").fill("Annex");
    await page.locator("#branch-code").fill("A");
    await page.getByRole("button", { name: /^create branch$/i }).click();
    await expect(page.getByText(/branch code must be 2-6/).first()).toBeVisible();
    await expect(page.getByRole("dialog")).toBeVisible();

    // Valid create: lowercase input is uppercased, row durable in REST.
    await page.locator("#branch-code").fill("anx9");
    await page.getByRole("button", { name: /^create branch$/i }).click();
    await expect(page.getByText(/annex \(anx9\) was created/i)).toBeVisible();
    await expect.poll(() => branchCodes(request, slug, ownerHeaders)).toContain("ANX9");
    await expect(page.getByText("Annex").first()).toBeVisible();
    await expect(page.getByText(/2 active branches/).first()).toBeVisible();

    // Duplicate code: server 409 surfaces as a blocked result, no new row.
    await page.getByRole("button", { name: /add branch/i }).click();
    await page.locator("#branch-name").fill("Duplicate");
    await page.locator("#branch-code").fill("MAIN");
    await page.getByRole("button", { name: /^create branch$/i }).click();
    await expect(page.getByText(/record already exists/i).first()).toBeVisible();
    expect(await branchCodes(request, slug, ownerHeaders)).toHaveLength(2);
    expect(pageErrors).toEqual([]);
  });

  test("learner reads the branch list but cannot create a branch", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders } = fixture;

    const learnerHeaders = await signIn(request, fixture.learnerEmail, fixture.learnerPassword);
    expect(await branchCodes(request, slug, learnerHeaders)).toEqual(["MAIN"]);
    const denied = await request.post(`${apiBase()}/tenants/${slug}/branches`, {
      headers: learnerHeaders,
      data: { name: "Nope", code: "NOP1", timeZone: "UTC", address: "" },
    });
    expectStatus(denied, 403);
    expect(((await denied.json()).error.message)).toContain("tenant administrator role required");
    expect(await branchCodes(request, slug, ownerHeaders)).toEqual(["MAIN"]);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await openTenant(page, fixture, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/organization/branches`);
    await expect(page.getByRole("heading", { level: 1, name: /branches|cabang/i })).toBeVisible();
    await expect(page.getByText("MAIN").first()).toBeVisible();
    await expect(page.getByRole("button", { name: /add branch|tambah cabang/i })).toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale branches at 390px without overflow", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const account = requireCredentials(verifiedOwner);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/organization/branches`);
    await expect(page.getByRole("heading", { level: 1, name: /cabang/i })).toBeVisible();
    await expect(page.getByText("MAIN").first()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
