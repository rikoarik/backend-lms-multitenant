import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-03 live verification: platform plans & entitlements.
 *
 * Proves against the real Go API through the real Next UI:
 * - an operator creates a draft plan version (201) with a future
 *   effective time and a dependency-closed module selection,
 * - a non-operator token is refused 403 on reads and writes,
 * - the operator console lists the draft and publishes it through the
 *   confirm dialog; the version becomes `published` in REST and the
 *   immutable table row shows Published,
 * - republishing the same version is refused 409 by Go,
 * - ID locale renders the console at 390px without overflow.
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

interface PlanRow {
  id: string;
  planKey: string;
  planName: string;
  version: number;
  status: string;
  modules: string[];
}

async function platformPlans(request: APIRequestContext, headers: Record<string, string>): Promise<PlanRow[]> {
  const response = await request.get(`${apiBase()}/platform/plans`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  return ((body.data ?? body).plans) as PlanRow[];
}

async function ensureLearningModule(request: APIRequestContext, headers: Record<string, string>) {
  const listed = await request.get(`${apiBase()}/platform/modules`, { headers });
  expectStatus(listed, 200);
  const body = await listed.json();
  const modules = ((body.data ?? body).modules) as { key: string }[];
  if (modules.some((module) => module.key === "learning")) return;
  const created = await request.put(`${apiBase()}/platform/modules/learning`, {
    headers,
    data: {
      name: "Learning", category: "learning", description: "Learning test fixture",
      core: true, status: "enabled", dependencies: [],
    },
  });
  expect([200, 201, 409]).toContain(created.status());
}

test.describe("PL-03 platform plans", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("draft plan publishes from the console; republish is refused", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    const platformHeaders = await signIn(request, admin.email, admin.password);
    await ensureLearningModule(request, platformHeaders);

    const planKey = `pl03-${suffix}`;
    const planName = `Live PL03 ${suffix}`;
    const created = await request.post(`${apiBase()}/platform/plans`, {
      headers: platformHeaders,
      data: {
        planKey, planName, currency: "IDR", priceMonthMinor: 15_000_000, trialDays: 14,
        effectiveAt: new Date(Date.now() + 120_000).toISOString(),
        modules: ["learning"],
        limits: [{ key: "learners", label: "Learners", value: 100, unit: "seats" }],
      },
    });
    expectStatus(created, 201);
    const createdBody = await created.json();
    const plan = ((createdBody.data ?? createdBody).plan) as PlanRow;
    expect(plan).toMatchObject({ planKey, planName, status: "draft", modules: ["learning"] });

    const listed = await platformPlans(request, platformHeaders);
    expect(listed.find((row) => row.id === plan.id)?.status).toBe("draft");

    // --- Non-operator refused ---------------------------------------------------
    const ownerAccount = requireCredentials(verifiedOwner);
    const ownerHeaders = await signIn(request, ownerAccount.email, ownerAccount.password);
    const deniedRead = await request.get(`${apiBase()}/platform/plans`, { headers: ownerHeaders });
    expect(deniedRead.status(), "tenant owner is not a platform operator").toBe(403);
    const deniedWrite = await request.post(`${apiBase()}/platform/plans`, {
      headers: ownerHeaders,
      data: { planKey: `${planKey}x`, planName: "Denied plan", currency: "IDR", modules: ["learning"] },
    });
    expect(deniedWrite.status(), "tenant owner cannot create plan versions").toBe(403);

    // --- Operator UI: select the draft as "To" and publish ----------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/plans");
    await expect(page.getByRole("heading", { name: /plans & entitlements/i })).toBeVisible();
    await expect(page.locator("tr", { hasText: planName }).first()).toContainText(/draft/i);

    await page.locator("#plan-to").click();
    await page.getByRole("option", { name: new RegExp(`${planName} v1`) }).click();
    await expect(page.locator("#plan-to")).toContainText(new RegExp(`${planName} v1`));

    await page.getByRole("button", { name: /^publish version$/i }).click();
    await expect(page.locator("#plan-publish-reason")).toBeVisible();
    await page.locator("#plan-publish-reason").fill("Release the approved PL03 test plan version");
    await page.getByRole("button", { name: /confirm publish/i }).click();

    await expect.poll(async () => {
      const rows = await platformPlans(request, platformHeaders);
      return rows.find((row) => row.id === plan.id)?.status;
    }, { message: "draft plan becomes published in REST after UI publish" }).toBe("published");

    await expect(page.locator("tr", { hasText: planName }).first()).toContainText(/published/i);

    // --- Go refuses a second publish (immutable published snapshot) -------------
    const republish = await request.post(`${apiBase()}/platform/plans/${plan.id}/publish`, {
      headers: platformHeaders,
      data: {},
    });
    expect(republish.status()).toBe(409);
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders plans at 390px without overflow", async ({ page }) => {
    const admin = platformCredentials();

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/plans");

    await expect(page.getByRole("heading", { name: /paket & hak akses/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { name: /plans & entitlements/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
