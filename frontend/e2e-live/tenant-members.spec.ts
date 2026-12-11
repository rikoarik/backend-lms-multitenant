import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * TN-03 live verification: tenant members.
 *
 * Proves against the real Go API through the real Next UI:
 * - GET /members is membership-scoped: the owner (manager) sees active
 *   members plus pending invitations, an invited learner sees only
 *   active members (pending invitations are hidden from non-managers),
 *   and a non-member second owner reads 404;
 * - invitation validation is server-owned: bad email 400, an
 *   ungrantable role (owner/superuser) 400, an unknown field 400,
 *   learner invite 403, learner import 403, non-member 404;
 * - POST /members/import reports every row (created/failed/skipped),
 *   rejects empty rows 400, and refuses branch-carrying rows;
 * - the owner invites through the real dialog (invalid email keeps
 *   the dialog open with the server message; a valid invite is
 *   durable as an `invited` member), filters by status/search, sees
 *   the honest empty CSV preview whose import submits nothing, and
 *   sees Suspend disabled (no endpoint);
 * - the learner sees the roster with Invite disabled;
 * - ID locale renders at 390px without overflow.
 */

interface MembersFixture {
  slug: string;
  orgName: string;
  ownerHeaders: Record<string, string>;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  pendingEmail: string;
}

async function inviteLearner(
  request: APIRequestContext, ownerHeaders: Record<string, string>, slug: string, suffix: string,
) {
  const email = `tn03-learner-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data } = await invite.json() as { data: { invitationId: string; token: string } };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName: "TN03 learner" },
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

async function setupFixture(request: APIRequestContext): Promise<MembersFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-tn03-${suffix}`;
  const orgName = `Live TN03 ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);
  const learner = await inviteLearner(request, ownerHeaders, slug, suffix);
  const pendingEmail = `pending-${suffix}@example.test`;
  expectStatus(await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: pendingEmail, role: "learner" },
  }), 201);
  return {
    slug, orgName, ownerHeaders,
    learnerEmail: learner.email, learnerPassword: learner.password,
    learnerHeaders: learner.learner, pendingEmail,
  };
}

async function openTenant(
  page: Page, fixture: MembersFixture, email: string, password: string,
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

interface MemberRow { email: string; role?: string; status?: string }

async function memberRows(
  request: APIRequestContext, slug: string, headers: Record<string, string>,
): Promise<MemberRow[]> {
  const resp = await request.get(`${apiBase()}/tenants/${slug}/members`, { headers });
  expectStatus(resp, 200);
  return ((await resp.json()).data.members) as MemberRow[];
}

async function pickOption(page: Page, selector: string, label: RegExp) {
  await page.locator(selector).click();
  await page.getByRole("option", { name: label }).click();
}

test.describe("TN-03 tenant members", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner lists members, filters, invites through the UI, CSV import submits nothing", async ({
    page, request,
  }) => {
    const fixture = await setupFixture(request);
    const { slug, ownerHeaders, learnerHeaders, pendingEmail } = fixture;
    const membersURL = `${apiBase()}/tenants/${slug}/members`;
    const invitesURL = `${apiBase()}/tenants/${slug}/invites`;
    const importURL = `${apiBase()}/tenants/${slug}/members/import`;

    // Roster visibility: manager sees pending, learner does not.
    const ownerRows = await memberRows(request, slug, ownerHeaders);
    expect(ownerRows).toHaveLength(3);
    expect(ownerRows.filter((m) => m.status === "active")).toHaveLength(2);
    expect(ownerRows.filter((m) => m.status === "invited")).toHaveLength(1);
    const learnerRows = await memberRows(request, slug, learnerHeaders);
    expect(learnerRows).toHaveLength(2);
    expect(learnerRows.some((m) => m.email === pendingEmail)).toBe(false);

    // Server-owned validation and authorization, probed in REST.
    const badEmail = await request.post(invitesURL, {
      headers: ownerHeaders, data: { email: "not-an-email", role: "learner" },
    });
    expectStatus(badEmail, 400);
    expect(((await badEmail.json()).error.message)).toContain("email is invalid");
    for (const role of ["owner", "superuser"]) {
      const badRole = await request.post(invitesURL, {
        headers: ownerHeaders, data: { email: `role-${role}@example.test`, role },
      });
      expectStatus(badRole, 400);
      expect(((await badRole.json()).error.message))
        .toContain("role cannot be granted by invitation");
    }
    expectStatus(await request.post(invitesURL, {
      headers: ownerHeaders,
      data: { email: "extra@example.test", role: "learner", branchId: "x" },
    }), 400);
    expect((await request.post(invitesURL, {
      headers: learnerHeaders, data: { email: "nope@example.test", role: "learner" },
    })).status()).toBe(403);
    expect((await request.post(importURL, {
      headers: learnerHeaders,
      data: { fileName: "m.csv", rows: [{ email: "nope@example.test", role: "learner" }] },
    })).status()).toBe(403);
    expectStatus(await request.post(importURL, {
      headers: ownerHeaders, data: { fileName: "m.csv", rows: [] },
    }), 400);

    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(membersURL, { headers: secondHeaders })).status()).toBe(404);
    expect((await request.post(invitesURL, {
      headers: secondHeaders, data: { email: "nope@example.test", role: "learner" },
    })).status()).toBe(404);
    expect((await request.post(importURL, {
      headers: secondHeaders,
      data: { fileName: "m.csv", rows: [{ email: "nope@example.test", role: "learner" }] },
    })).status()).toBe(404);

    // Bulk import reports every row: created, failed and skipped.
    const suffix = slug.slice(-8);
    const importResp = await request.post(importURL, {
      headers: ownerHeaders,
      data: {
        fileName: "members.csv",
        rows: [
          { email: `imp1-${suffix}@example.test`, role: "learner" },
          { email: "bad", role: "learner" },
          { email: `imp2-${suffix}@example.test`, role: "owner" },
          { email: `imp1-${suffix}@example.test`, role: "learner" },
        ],
      },
    });
    expectStatus(importResp, 200);
    const imported = ((await importResp.json()).data) as {
      summary: { created: number; skipped: number; failed: number; total: number };
      results: { status: string; code?: string }[];
    };
    expect(imported.summary).toMatchObject({ created: 1, failed: 2, skipped: 1, total: 4 });
    expect(imported.results.map((row) => row.status))
      .toEqual(["created", "failed", "failed", "skipped"]);
    const branchImport = await request.post(importURL, {
      headers: ownerHeaders,
      data: {
        fileName: "members.csv",
        rows: [{ email: `impb-${suffix}@example.test`, role: "learner", branch: "MAIN" }],
      },
    });
    expectStatus(branchImport, 200);
    const branchResult = ((await branchImport.json()).data.results[0]) as { code?: string };
    expect(branchResult.code).toBe("branch_not_supported");

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    const account = requireCredentials(verifiedOwner);
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${slug}/organization/members`);
    await expect(page.getByRole("heading", { level: 1, name: /members/i })).toBeVisible();
    await expect(page.getByText(fixture.learnerEmail).first()).toBeVisible();
    await expect(page.getByText(pendingEmail).first()).toBeVisible();
    await expect(page.getByText(/branch assignment is not exposed/i)).toBeVisible();
    await expect(page.getByRole("button", { name: /^suspend$/i }).first()).toBeDisabled();

    // Status filter: Invited shows only the pending row.
    await pickOption(page, "#member-status-filter", /^invited$/i);
    await expect(page.getByText(pendingEmail).first()).toBeVisible();
    await expect(page.locator("tbody").getByText(fixture.learnerEmail)).toHaveCount(0);
    await pickOption(page, "#member-status-filter", /^all statuses$/i);
    await expect(page.getByText(fixture.learnerEmail).first()).toBeVisible();

    // Invalid invite: server 400 keeps the dialog open with its message.
    await page.getByRole("button", { name: /invite member/i }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.locator("#invite-email").fill("not-an-email");
    await pickOption(page, "#invite-role", /^learner$/i);
    await page.getByRole("button", { name: /send invitation/i }).click();
    await expect(page.getByText(/email is invalid/i).first()).toBeVisible();
    await expect(page.getByRole("dialog")).toBeVisible();

    // Valid invite: durable as an invited member in REST.
    const invitedEmail = `ui-invite-${suffix}@example.test`;
    await page.locator("#invite-email").fill(invitedEmail);
    await page.getByRole("button", { name: /send invitation/i }).click();
    await expect(page.getByText(new RegExp(`Invitation created for ${invitedEmail.replace("@", "\\@")}`)))
      .toBeVisible();
    await expect.poll(async () => {
      const rows = await memberRows(request, slug, ownerHeaders);
      return rows.some((m) => m.email === invitedEmail && m.status === "invited");
    }).toBe(true);
    await expect(page.getByText(invitedEmail).first()).toBeVisible();

    // CSV preview is honestly empty: import submits nothing.
    await expect(page.getByText(/0 valid · 0 warning · 0 error/)).toBeVisible();
    await page.getByRole("button", { name: /import 0 valid rows/i }).click();
    await expect(page.getByText(/no csv rows reached the server/i).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("learner reads active members only and cannot invite", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const { slug, learnerHeaders, learnerEmail, pendingEmail } = fixture;

    const learnerRows = await memberRows(request, slug, learnerHeaders);
    expect(learnerRows.some((m) => m.email === pendingEmail)).toBe(false);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await openTenant(page, fixture, learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/organization/members`);
    await expect(page.getByRole("heading", { level: 1, name: /members|anggota/i })).toBeVisible();
    await expect(page.getByText(learnerEmail).first()).toBeVisible();
    await expect(page.locator("body")).not.toContainText(pendingEmail);
    await expect(page.getByRole("button", { name: /invite member|undang anggota/i })).toBeDisabled();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale members at 390px without overflow", async ({ page, request }) => {
    const fixture = await setupFixture(request);
    const account = requireCredentials(verifiedOwner);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await openTenant(page, fixture, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/organization/members`);
    await expect(page.getByRole("heading", { level: 1, name: /anggota/i })).toBeVisible();
    await expect(page.getByText(fixture.pendingEmail).last()).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
