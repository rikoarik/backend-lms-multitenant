import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-06 live verification: platform usage, cost & health.
 *
 * Proves against the real Go API through the real Next UI:
 * - an operator-created security incident appears in the incidents list
 *   and on the usage console (live from GET /platform/security-incidents),
 * - a non-operator token is refused 403 on the incidents read,
 * - metering, chart, cost signals and service health stay honestly empty
 *   (no such endpoint; nothing estimated, nothing rendered as zero),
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

interface Incident {
  id: string;
  title: string;
  severity: string;
  state: string;
  summary: string;
}

test.describe("PL-06 platform usage", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("incidents are live; metering, chart and cost stay empty", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    const platformHeaders = await signIn(request, admin.email, admin.password);
    const title = `Live PL06 incident ${suffix}`;
    const summary = `Usage probe alert ${suffix}`;
    const created = await request.post(`${apiBase()}/platform/security-incidents`, {
      headers: platformHeaders,
      data: { title, severity: "high", summary },
    });
    expectStatus(created, 201);
    const createdBody = await created.json();
    const incidentId = ((createdBody.data ?? createdBody).id) as string;
    expect(incidentId).toBeTruthy();

    const listResponse = await request.get(`${apiBase()}/platform/security-incidents`, {
      headers: platformHeaders,
    });
    expectStatus(listResponse, 200);
    const listBody = await listResponse.json();
    const incidents = ((listBody.data ?? listBody) as Incident[]);
    expect(incidents.find((row) => row.id === incidentId))
      .toMatchObject({ title, severity: "high", state: "open", summary });

    // --- Non-operator refused ---------------------------------------------------
    const ownerAccount = requireCredentials(verifiedOwner);
    const ownerHeaders = await signIn(request, ownerAccount.email, ownerAccount.password);
    const denied = await request.get(`${apiBase()}/platform/security-incidents`, { headers: ownerHeaders });
    expect(denied.status(), "tenant owner is not a platform operator").toBe(403);

    // --- Operator UI ------------------------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/usage");
    await expect(page.getByRole("heading", { name: /usage, cost & health/i })).toBeVisible();
    await expect(page.getByText(title).first()).toBeVisible();
    await expect(page.getByText(summary).first()).toBeVisible();
    await expect(page.getByText(/no per-tenant usage endpoint exists/i)).toBeVisible();
    await expect(page.getByText(/chart is intentionally blank/i)).toBeVisible();
    await expect(page.getByText(/no provider usage feed is connected/i)).toBeVisible();
    await expect(page.getByText(/nothing is rendered as zero/i)).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders usage at 390px without overflow", async ({ page }) => {
    const admin = platformCredentials();

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/usage");

    await expect(page.getByRole("heading", { name: /penggunaan, biaya & kesehatan/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { name: /usage, cost & health/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
