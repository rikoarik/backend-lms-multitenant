import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

interface OverviewFixture {
  slug: string;
  orgName: string;
  pendingEmail: string;
  ownerHeaders: Record<string, string>;
}

async function openOverview(page: Page, fixture: OverviewFixture) {
  const account = requireCredentials(verifiedOwner);
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(account.email);
  await page.locator("#signin-password").fill(account.password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);

  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/overview$`));
}

async function setupFixture(request: APIRequestContext): Promise<OverviewFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-tn01-${suffix}`;
  const orgName = `Live TN01 ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);

  expectStatus(await request.post(`${apiBase()}/tenants/${slug}/branches`, {
    headers: ownerHeaders,
    data: { name: "Annex", code: "ANX1", timeZone: "Asia/Jakarta" },
  }), 201);

  const pendingEmail = `pending-${suffix}@example.test`;
  expectStatus(await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: pendingEmail, role: "learner" },
  }), 201);

  return { slug, orgName, pendingEmail, ownerHeaders };
}

test.describe("TN-01 tenant workspace overview", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner overview aggregates members, branches and queues", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders } = fixture;

    const membersResp = await request.get(`${apiBase()}/tenants/${slug}/members`, {
      headers: ownerHeaders,
    });
    expectStatus(membersResp, 200);
    const members = ((await membersResp.json()).data.members) as { status: string }[];
    expect(members).toHaveLength(2);
    expect(members.filter((m) => m.status === "active")).toHaveLength(1);
    expect(members.filter((m) => m.status === "invited")).toHaveLength(1);

    const branchesResp = await request.get(`${apiBase()}/tenants/${slug}/branches`, {
      headers: ownerHeaders,
    });
    expectStatus(branchesResp, 200);
    const branches = ((await branchesResp.json()).data.branches) as { status: string }[];
    expect(branches).toHaveLength(2);
    expect(branches.filter((b) => b.status === "active")).toHaveLength(2);

    const changesResp = await request.get(`${apiBase()}/tenants/${slug}/change-log`, {
      headers: ownerHeaders,
    });
    expectStatus(changesResp, 200);

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(`${apiBase()}/tenants/${slug}/members`, {
      headers: secondHeaders,
    })).status()).toBe(404);
    expect((await request.get(`${apiBase()}/tenants/${slug}/branches`, {
      headers: secondHeaders,
    })).status()).toBe(404);
    expect((await request.get(`${apiBase()}/tenants/${slug}/change-log`, {
      headers: secondHeaders,
    })).status()).toBe(404);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await openOverview(page, fixture);
    await expect(page.getByRole("heading", { level: 1, name: new RegExp("overview", "i") }))
      .toBeVisible();
    await expect(page.getByText(fixture.orgName).first()).toBeVisible();
    await expect(page.getByText(/workspace members/i).first()).toBeVisible();
    await expect(page.getByText(/active members/i).first()).toBeVisible();
    await expect(page.getByText("Annex").first()).toBeVisible();
    await expect(page.getByText(/setup checklist/i).first()).toBeVisible();
    await expect(page.getByText(/pending invitations/i).first()).toBeVisible();
    await expect(page.getByText(fixture.pendingEmail).first()).toBeVisible();
    await expect(page.getByText(/no configuration change/i).first()).toBeVisible();
    await expect(page.getByText(/trial workspace/i).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale tenant overview at 390px without overflow", async ({ page, request }) => {
    const fixture = await setupFixture(request);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await openOverview(page, fixture);
    await expect(page.locator("h1").first()).toBeVisible();
    await expect(page.getByText("Annex").first()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
