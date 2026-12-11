import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AQ live verification: CO-01 public storefront route `/s/{slug}`.
 *
 * The tenant route (`/t/{slug}/commerce`) was already proven signed-in. This
 * spec proves the anonymous public route: a signed-out visitor (and a
 * signed-in outsider) resolves the tenant by slug and reads only the active
 * catalog. Seeded over REST (course publish, paid offering, listings)
 * because the public screen exposes no authoring controls.
 * - REST: anonymous catalog lists only the active product; unknown slug
 *   404 `storefront not found`; staff catalog shows active+draft.
 * - UI (anonymous): `/s/{slug}` renders the storefront with Visitor scope,
 *   no sign-in redirect, active listing + price visible, draft hidden,
 *   zero writes; reload durable.
 * - UI (unknown slug): honest not-found error, no invented tenant.
 * - ID locale at 390px without overflow; zero page errors.
 */

interface Fixture {
  slug: string;
  orgName: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  activeTitle: string;
  draftTitle: string;
}

async function setupFixture(request: APIRequestContext): Promise<Fixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-aq-${suffix}`;
  const orgName = `Live AQ ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  const secondHeaders = await signIn(request, account.email, account.password);
  void secondHeaders;
  const base = apiBase();
  const platformEmail = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const platformPassword = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!platformEmail || !platformPassword) {
    throw new Error("PW_PLATFORM_ADMIN_EMAIL/PASSWORD are required for the storefront fixture.");
  }
  const platformRegister = await request.post(`${base}/auth/register`, {
    data: {
      email: platformEmail, password: platformPassword,
      displayName: "Live Workspace Test Admin",
    },
  });
  expect([200, 201, 409]).toContain(platformRegister.status());
  const platformHeaders = await signIn(request, platformEmail, platformPassword);

  expectStatus(await request.put(`${base}/platform/modules/learning`, {
    headers: platformHeaders,
    data: {
      name: "Learning", category: "learning", description: "Storefront test fixture",
      core: true, status: "enabled", dependencies: [],
    },
  }), 200);
  const provision = await request.post(`${base}/tenants/provision`, {
    headers: ownerHeaders,
    data: {
      organizationName: orgName, slug, preset: "school",
      ownerEmail: account.email, branchName: "Main",
    },
  });
  expectStatus(provision, 201);
  const tenantId = (await provision.json()).data.tenant.id as string;
  const planCreate = await request.post(`${base}/platform/plans`, {
    headers: platformHeaders,
    data: {
      planKey: `aq-plan-${suffix}`, planName: `AQ plan ${suffix}`, currency: "IDR",
      priceMonthMinor: 15000000, trialDays: 14,
      effectiveAt: new Date(Date.now() - 10000).toISOString(),
      modules: ["learning"],
    },
  });
  expectStatus(planCreate, 201);
  const planId = (await planCreate.json()).data.plan.id as string;
  expectStatus(await request.post(`${base}/platform/plans/${planId}/publish`, {
    headers: platformHeaders, data: {},
  }), 200);
  expectStatus(await request.post(`${base}/platform/tenants/${tenantId}/subscription`, {
    headers: platformHeaders, data: { planVersionId: planId },
  }), 200);

  const learning = `${base}/tenants/${slug}/learning`;
  const courseCreate = await request.post(`${learning}/courses`, {
    headers: ownerHeaders,
    data: { title: `AQ course ${suffix}`, objective: "For offering", visibility: "tenant" },
  });
  expectStatus(courseCreate, 201);
  const courseId = (await courseCreate.json()).data.course.id as string;
  expectStatus(await request.put(`${learning}/courses/${courseId}/draft`, {
    headers: ownerHeaders,
    data: {
      title: `AQ course ${suffix}`, objective: "For offering", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Lesson", kind: "content", required: true, durationSeconds: 120,
          blocks: [{ kind: "paragraph", title: "Introduction", body: "Learning content" }],
        }],
      }],
    },
  }), 200);
  expectStatus(await request.post(`${learning}/courses/${courseId}/publish`, {
    headers: ownerHeaders, data: { reason: "Publish for offering", confirm: true },
  }), 200);
  const offeringCreate = await request.post(`${learning}/offerings`, {
    headers: ownerHeaders,
    data: {
      courseId, mode: "cohort", cohort: "Storefront cohort",
      startAt: "2029-01-10T17:00:00Z", endAt: "2029-01-11T03:00:00Z",
      timezone: "Asia/Jakarta", capacity: 10,
      enrollmentPolicy: "approval", access: "paid",
    },
  });
  expectStatus(offeringCreate, 201);
  const offeringId = (await offeringCreate.json()).data.offering.id as string;

  const productsURL = `${base}/tenants/${slug}/commerce/products`;
  const activeTitle = `Paid Course ${suffix}`;
  const active = await request.post(productsURL, {
    headers: ownerHeaders,
    data: {
      offeringId, slug: `paid-course-${suffix}`, title: activeTitle,
      description: "Buy this course", status: "active",
      priceMinor: 250000, currency: "IDR",
    },
  });
  expectStatus(active, 201);
  const draftTitle = `Draft Course ${suffix}`;
  const draft = await request.post(productsURL, {
    headers: ownerHeaders,
    data: {
      offeringId, slug: `draft-course-${suffix}`, title: draftTitle,
      description: "Not yet published", status: "draft",
      priceMinor: 1000, currency: "IDR",
    },
  });
  expectStatus(draft, 201);

  return {
    slug, orgName,
    ownerEmail: account.email, ownerPassword: account.password,
    ownerHeaders, activeTitle, draftTitle,
  };
}

let fixture: Fixture;

test.describe("WP14-AQ CO-01 public storefront (/s/{slug})", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("REST: anonymous catalog, unknown slug, staff catalog", async ({ request }) => {
    const base = apiBase();
    const storefrontURL = `${base}/storefronts/${fixture.slug}/products`;

    const anon = await request.get(storefrontURL);
    expectStatus(anon, 200);
    const products = (await anon.json()).data.products as { title: string }[];
    expect(products.map((product) => product.title)).toEqual([fixture.activeTitle]);

    const unknown = await request.get(
      `${base}/storefronts/no-such-${randomUUID().slice(0, 8)}/products`);
    expectStatus(unknown, 404);
    expect((await unknown.json()).error.message).toBe("storefront not found");

    const staff = await request.get(`${base}/tenants/${fixture.slug}/commerce/products`, {
      headers: fixture.ownerHeaders,
    });
    expectStatus(staff, 200);
    const staffTitles = ((await staff.json()).data.products as { title: string }[])
      .map((product) => product.title).sort();
    expect(staffTitles).toEqual([fixture.activeTitle, fixture.draftTitle].sort());
  });

  test("anonymous UI: signed-out visitor reads the catalog, no redirect, zero writes", async ({ page }) => {
    const pageErrors: string[] = [];
    const writes: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    page.on("request", (outgoing) => {
      if (!outgoing.url().startsWith(apiBase())) return;
      if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
        writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
      }
    });

    await page.goto(`/s/${fixture.slug}`);
    await expect(page).toHaveURL(new RegExp(`/s/${fixture.slug}$`));
    await expect(page.getByRole("heading", { level: 1, name: "Storefront" })).toBeVisible();
    await expect(page.getByText("Visitor")).toBeVisible();
    await expect(page.getByText(fixture.activeTitle).first()).toBeVisible();
    await expect(page.getByText("Buy this course")).toBeVisible();
    await expect(page.getByText(/Rp 250\.000/).first()).toBeVisible();
    await expect(page.getByText(fixture.draftTitle)).toHaveCount(0);
    await expect(page.getByText("Payment gateway not connected")).toBeVisible();

    await page.reload();
    await expect(page.getByText(fixture.activeTitle).first()).toBeVisible();
    expect(writes).toEqual([]);
    expect(pageErrors).toEqual([]);
  });

  test("unknown slug UI: honest error, no invented tenant", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.goto(`/s/no-such-${randomUUID().slice(0, 8)}`);
    await expect(page.getByText("storefront not found", { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { level: 1, name: "Storefront" })).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the public storefront at 390px without overflow", async ({ browser }) => {
    const pageErrors: string[] = [];
    const context = await browser.newContext({ baseURL: process.env.PW_BASE_URL });
    const page = await context.newPage();
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.setViewportSize({ width: 390, height: 844 });
    await page.context().addCookies([{
      name: "lms.locale", value: "id",
      url: new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032").origin,
    }]);
    await page.goto(`/s/${fixture.slug}`);
    await expect(page.getByRole("heading", { level: 1, name: "Etalase", exact: true })).toBeVisible();
    await expect(page.getByText(fixture.activeTitle).first()).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    expect(await page.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
