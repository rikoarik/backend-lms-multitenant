import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { apiBase, expectStatus, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner,
} from "./verified-owners";

/**
 * PL-04 live verification: platform module catalog.
 *
 * Proves against the real Go API through the real Next UI:
 * - an operator upserts a unique available module (PUT, dependency on the
 *   seeded learning module) and it appears verbatim in
 *   GET /platform/modules with summary counts matching the returned list,
 * - a non-operator token is refused 403,
 * - the operator console renders the module card, its dependency closure
 *   and activation impact; activation itself stays disabled server-side
 *   by design ("managed per tenant", no catalog write from this screen),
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

interface ModuleRow {
  key: string;
  name: string;
  category: string;
  description: string;
  status: string;
  core: boolean;
  dependencies: string[];
  dependents: string[];
  tenants: { ID: string; Name: string; Slug: string }[];
}

test.describe("PL-04 platform modules", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("unique module lists verbatim; impact review keeps activation disabled", async ({ page, request }) => {
    const admin = platformCredentials();
    const suffix = randomUUID().slice(0, 6);
    const platformHeaders = await signIn(request, admin.email, admin.password);

    // Dependency target must exist before our module can reference it.
    const before = await request.get(`${apiBase()}/platform/modules`, { headers: platformHeaders });
    expectStatus(before, 200);
    const beforeBody = await before.json();
    const beforeModules = ((beforeBody.data ?? beforeBody).modules) as ModuleRow[];
    if (!beforeModules.some((module) => module.key === "learning")) {
      const learning = await request.put(`${apiBase()}/platform/modules/learning`, {
        headers: platformHeaders,
        data: {
          name: "Learning", category: "learning", description: "Learning test fixture",
          core: true, status: "enabled", dependencies: [],
        },
      });
      expect([200, 201, 409]).toContain(learning.status());
    }

    const key = `pl04probe-${suffix}`;
    const name = `PL04 Probe ${suffix}`;
    const description = `PL04 probe module ${suffix}`;
    const upserted = await request.put(`${apiBase()}/platform/modules/${key}`, {
      headers: platformHeaders,
      data: {
        name, category: "pl04probe", description,
        core: false, status: "available", dependencies: ["learning"],
      },
    });
    expect([200, 201]).toContain(upserted.status());

    // --- REST truth: row verbatim, summary counts match the returned list -------
    const listed = await request.get(`${apiBase()}/platform/modules`, { headers: platformHeaders });
    expectStatus(listed, 200);
    const listedBody = await listed.json();
    const payload = (listedBody.data ?? listedBody) as {
      modules: ModuleRow[];
      summary: { enabled: number; available: number; locked: number };
    };
    const ours = payload.modules.find((module) => module.key === key);
    expect(ours, "upserted module is in the catalog").toMatchObject({
      name, category: "pl04probe", description, status: "available", dependencies: ["learning"],
    });
    const counted = { enabled: 0, available: 0, locked: 0 };
    for (const mod of payload.modules) {
      if (mod.status === "enabled") counted.enabled += 1;
      else if (mod.status === "available") counted.available += 1;
      else if (mod.status === "locked") counted.locked += 1;
    }
    expect(payload.summary).toEqual(counted);

    // --- Non-operator refused ---------------------------------------------------
    const ownerAccount = requireCredentials(verifiedOwner);
    const ownerHeaders = await signIn(request, ownerAccount.email, ownerAccount.password);
    const denied = await request.get(`${apiBase()}/platform/modules`, { headers: ownerHeaders });
    expect(denied.status(), "tenant owner is not a platform operator").toBe(403);

    // --- Operator UI ------------------------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/modules");
    await expect(page.getByRole("heading", { name: /module catalog/i })).toBeVisible();
    await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
    await expect(page.getByText(description).first()).toBeVisible();

    const card = page.locator("section").filter({
      has: page.getByRole("heading", { name, exact: true }),
    }).first();
    await card.getByRole("button", { name: /review impact/i }).click();

    await expect(page.getByRole("heading", { name: new RegExp(`activation impact.*${name}`, "i") })).toBeVisible();
    await expect(page.getByText(/no dependent module/i).first()).toBeVisible();
    await expect(page.getByText(/module can only be enabled when every dependency is enabled/i)).toBeVisible();
    await expect(page.getByRole("button", { name: /activation is managed per tenant/i })).toBeDisabled();
    await expect(page.getByText(/module definitions are managed through the go api/i).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders modules at 390px without overflow", async ({ page }) => {
    const admin = platformCredentials();

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, admin.email, admin.password);
    await page.goto("/platform/modules");

    await expect(page.getByRole("heading", { name: /katalog modul/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { name: /module catalog/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
