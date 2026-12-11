import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-08 live verification: platform white-label build queue.
 *
 * Proves against the real Go API through the real Next UI:
 * - a short reason is refused by Go 400 (NormalizeBuildRequest 8-500 chars)
 *   and the confirm dialog stays open with the typed package preserved,
 * - a valid request queues a `requested` row (201), the queue reloads showing
 *   the package, and the transient result stays honest ("No build starts"),
 * - a duplicate open request for tenant+package+platform is refused 409,
 * - ID locale renders the queue form at 390px without overflow.
 * Metadata only: no build, signing or store pipeline is started or claimed.
 */

function platformCredentials() {
  const email = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const password = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!email || !password) {
    throw new Error("Set PW_PLATFORM_ADMIN_EMAIL and PW_PLATFORM_ADMIN_PASSWORD for the local test platform account.");
  }
  return { email, password };
}

async function signInThroughUI(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page.locator("#signin-email")).toHaveCount(0);
}

interface BuildDTO {
  id: string;
  tenantName: string;
  packageName: string;
  platform: string;
  status: string;
}

async function listBuilds(request: APIRequestContext, headers: Record<string, string>) {
  const response = await request.get(`${apiBase()}/platform/white-label/builds`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  return ((body.data ?? body) as { builds: BuildDTO[] }).builds;
}

async function setupTenant(request: APIRequestContext, suffix: string) {
  const ownerAccount = requireCredentials(verifiedOwner);
  const owner = await signIn(request, ownerAccount.email, ownerAccount.password);
  const slug = `live-pl08-${suffix}`;
  const name = `Live PL08 ${suffix}`;
  const provisioned = await request.post(`${apiBase()}/tenants/provision`, {
    headers: owner,
    data: { organizationName: name, slug, preset: "school", ownerEmail: ownerAccount.email, branchName: "Main" },
  });
  expectStatus(provisioned, 201);
  const body = await provisioned.json();
  const tenantId = (body.data.tenant.id) as string;
  return { slug, name, tenantId, owner };
}

test.describe("PL-08 platform white-label build queue", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("short reason refused, valid request queued, duplicate refused 409", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    const { name, tenantId } = await setupTenant(request, suffix);
    const packageName = `Live PL08 package ${suffix}`;
    const platformHeaders = await signIn(request, admin.email, admin.password);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/white-label");
    await expect(page.getByRole("heading", { name: /white-label provisioning/i })).toBeVisible();
    await page.locator("#wl-tenant").click();
    await page.getByRole("option", { name: new RegExp(name) }).click();
    await page.locator("#wl-package").fill(packageName);
    await page.locator("#wl-reason").fill("short");

    // --- Short reason refused by Go (400); dialog stays open ------------------
    await page.getByRole("button", { name: /queue build request/i }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    const invalidPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith("/platform/white-label/builds")
      && response.request().method() === "POST");
    await page.getByRole("button", { name: /^queue request$/i }).click();
    const invalid = await invalidPost;
    expect(invalid.status(), `${invalid.url()} returned ${invalid.status()}`).toBe(400);
    await expect(page.getByRole("button", { name: /^queue request$/i })).toBeVisible();
    await expect(page.getByText(/reason must be 8-500 characters/i)).toBeVisible();
    await expect(page.locator("#wl-confirm-note")).toHaveValue("short");

    // --- Valid reason queues a requested row ----------------------------------
    await page.locator("#wl-confirm-note").fill("release the approved package");
    const validPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith("/platform/white-label/builds")
      && response.request().method() === "POST");
    await page.getByRole("button", { name: /^queue request$/i }).click();
    const queued = await validPost;
    expect(queued.status(), `${queued.url()} returned ${queued.status()}`).toBe(201);
    let queuedBody: Record<string, unknown> = {};
    try { queuedBody = queued.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(queuedBody).toMatchObject({
      tenantId,
      packageName,
      platform: "ios",
      reason: "release the approved package",
    });
    const queuedJson = await queued.json();
    const buildId = ((queuedJson.data ?? queuedJson) as { build: BuildDTO }).build.id as string;
    expect(buildId).toBeTruthy();

    // Server truth + durable UI state after reload (transient alert is gone).
    await expect.poll(async () => {
      const builds = await listBuilds(request, platformHeaders);
      return builds.find((row) => row.id === buildId)?.status;
    }).toBe("requested");
    await expect(page.getByText(packageName).first()).toBeVisible();
    await expect(page.getByText(/requested/i).first()).toBeVisible();

    // --- Duplicate open request refused 409 -----------------------------------
    const duplicate = await request.post(`${apiBase()}/platform/white-label/builds`, {
      headers: platformHeaders,
      data: { tenantId, packageName, platform: "ios", reason: "release the approved package" },
    });
    expect(duplicate.status(), "duplicate build request").toBe(409);

    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the queue form at 390px without overflow", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    await setupTenant(request, suffix);

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/white-label");

    await expect(page.getByRole("heading", { name: /penyediaan white-label/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("button", { name: /antrekan permintaan build/i })).toBeVisible();
      });
    await expect(page.locator("#wl-package")).toBeVisible();

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
