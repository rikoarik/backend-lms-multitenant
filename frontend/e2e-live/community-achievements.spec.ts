import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AN live verification: CM-03 achievements + leaderboard.
 *
 * The Go community module exposes groups, posts, events, consents, reports
 * and moderation, but no achievements, badges, points or leaderboard read
 * endpoint. The live CM-03 loader therefore fails closed by design instead
 * of inventing a score. This spec proves that honest shape end to end:
 * - REST: every candidate achievements/leaderboard/points/badges path is a
 *   plain 404 for the tenant owner, a non-member and an anonymous caller,
 *   on a community-preset tenant as well (probe-an, EXIT 0).
 * - UI (owner): the achievements route renders the unavailable ErrorState
 *   carrying the loader message verbatim, with no Points/Badges/Leaderboard
 *   cards and no invented "0 points"; reload is identical; zero writes.
 * - UI (signed out): the protected route redirects to sign-in with returnTo.
 * - ID locale at 390px without overflow; zero page errors.
 */

const UNAVAILABLE_MESSAGE =
  "Achievements and the leaderboard have no API endpoint yet; " +
  "nothing is shown rather than a placeholder score.";

interface Fixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  secondHeaders: Record<string, string>;
}

async function setupFixture(request: APIRequestContext): Promise<Fixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-an-${suffix}`;
  const orgName = `Live AN ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  const second = requireCredentials(secondVerifiedOwner);
  const secondHeaders = await signIn(request, second.email, second.password);
  // Community preset on purpose: even a community workspace has no
  // achievements endpoint in Go (probe-an proved overview is separately
  // entitlement-gated, while these candidate paths 404 for everyone).
  expectStatus(await request.post(`${apiBase()}/tenants/provision`, {
    headers: ownerHeaders,
    data: {
      organizationName: orgName, slug, preset: "community",
      ownerEmail: account.email, branchName: "Main",
    },
  }), 201);
  return {
    slug, orgName, ownerEmail: account.email, ownerPassword: account.password,
    ownerHeaders, secondHeaders,
  };
}

async function signInUi(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openTenant(page: Page, fixture: Fixture) {
  const membership = page.getByRole("article").filter({ hasText: fixture.orgName });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${fixture.slug}/`));
}

async function expectFailClosed(page: Page, fixture: Fixture, heading: string) {
  await page.goto(`/t/${fixture.slug}/community/achievements`);
  await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
  await expect(page.getByText(UNAVAILABLE_MESSAGE, { exact: true })).toBeVisible();
  await expect(page.getByText("Points", { exact: true })).toHaveCount(0);
  await expect(page.getByText("Badges", { exact: true })).toHaveCount(0);
  await expect(page.getByText("Leaderboard", { exact: true })).toHaveCount(0);
  await expect(page.getByText(/0 points/)).toHaveCount(0);
}

let fixture: Fixture;

test.describe("WP14-AN CM-03 achievements fail-closed", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("REST: no achievements or leaderboard endpoint exists for anyone", async ({ request }) => {
    const paths = [
      "/community/achievements", "/community/leaderboard", "/community/points",
      "/community/badges", "/community/leaderboard/opt-in",
      "/achievements", "/leaderboard",
    ];
    for (const path of paths) {
      expectStatus(await request.get(`${apiBase()}/tenants/${fixture.slug}${path}`, {
        headers: fixture.ownerHeaders,
      }), 404);
      expectStatus(await request.get(`${apiBase()}/tenants/${fixture.slug}${path}`, {
        headers: fixture.secondHeaders,
      }), 404);
      expectStatus(await request.get(`${apiBase()}/tenants/${fixture.slug}${path}`), 404);
    }
    // Writes to the same candidates are equally unrouted (plain chi 404).
    expectStatus(await request.post(`${apiBase()}/tenants/${fixture.slug}/community/achievements`, {
      headers: fixture.ownerHeaders, data: {},
    }), 404);
    expectStatus(await request.post(`${apiBase()}/tenants/${fixture.slug}/community/leaderboard`, {
      headers: fixture.ownerHeaders, data: {},
    }), 404);
  });

  test("signed out: protected route redirects to sign-in with returnTo", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    const path = `/t/${fixture.slug}/community/achievements`;
    await page.goto(path);
    await expect(page).toHaveURL((url) =>
      url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path);
    await expect(page.getByText(UNAVAILABLE_MESSAGE, { exact: true })).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test("owner UI: unavailable state, no invented score, reload durable, zero writes", async ({ page }) => {
    const pageErrors: string[] = [];
    const writes: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    page.on("request", (outgoing) => {
      if (!outgoing.url().startsWith(`${apiBase()}/tenants/${fixture.slug}/community/`)) return;
      if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
        writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
      }
    });

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await expectFailClosed(page, fixture, "Live services are not configured");

    await page.reload();
    await expect(page.getByText(UNAVAILABLE_MESSAGE, { exact: true })).toBeVisible();
    await expect(page.getByText(/0 points/)).toHaveCount(0);
    expect(writes).toEqual([]);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the unavailable state at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const page = await context.newPage();
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await expectFailClosed(page, fixture, "Layanan langsung belum dikonfigurasi");
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    expect(await page.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
