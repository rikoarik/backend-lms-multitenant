import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * TN-06 live verification: tenant module catalog and activation.
 *
 * Proves against the real Go API through the real Next UI:
 * - a platform operator upserts a unique available probe module depending
 *   on the seeded core `learning` module,
 * - a fresh owner workspace lists `learning` enabled (core) and the probe
 *   `available`; the owner reviews activation impact and confirms, the
 *   probe becomes `enabled` (source `addon`) in REST and renders Enabled
 *   with a disabled Disable action after reload,
 * - duplicate activation and activating the core module are refused 409,
 * - an invited learner can read the catalog but activation is refused 403
 *   in REST and through the browser dialog,
 * - a non-member second owner is refused 404 on reads and activation,
 * - ID locale renders the catalog at 390px without overflow.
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
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

interface TenantModuleRow {
  key: string;
  name: string;
  category: string;
  description: string;
  state: string;
  source: string;
  includedInPlan: boolean;
  activated: boolean;
  dependencies: string[];
  dependents: string[];
}

interface TenantModulesResponse {
  canManage: boolean;
  role: string;
  tenantSlug: string;
  modules: TenantModuleRow[];
  summary: { enabled: number; available: number; locked: number; dependency: number };
  plan: { name: string; included: string[] };
}

function modulesURL(slug: string, key?: string) {
  const base = `${apiBase()}/tenants/${slug}/modules`;
  return key ? `${base}/${key}/activate` : base;
}

async function getModules(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<TenantModulesResponse> {
  const response = await request.get(modulesURL(slug), { headers });
  expectStatus(response, 200);
  const { data }: { data: TenantModulesResponse } = await response.json();
  expect(data.tenantSlug).toBe(slug);
  return data;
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

interface Fixture {
  slug: string;
  key: string;
  name: string;
  ownerHeaders: Record<string, string>;
}

async function setupFixture(request: APIRequestContext, label: string): Promise<Fixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${label}-${suffix}`;
  const key = `${label}probe-${suffix}`;
  const name = `${label.toUpperCase()} Probe ${suffix}`;

  const account = requireCredentials(verifiedOwner);
  const platform = platformCredentials();
  const platformHeaders = await signIn(request, platform.email, platform.password);
  await ensureLearningModule(request, platformHeaders);
  const upserted = await request.put(`${apiBase()}/platform/modules/${key}`, {
    headers: platformHeaders,
    data: {
      name, category: label, description: `${label} probe ${suffix}`,
      core: false, status: "available", dependencies: ["learning"],
    },
  });
  expect([200, 201]).toContain(upserted.status());

  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live ${label} ${suffix}`);
  return { slug, key, name, ownerHeaders };
}

async function inviteLearner(
  request: APIRequestContext, ownerHeaders: Record<string, string>, slug: string, suffix: string,
) {
  const email = `tn06-learner-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data } = await invite.json() as { data: { invitationId: string; token: string } };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName: "TN06 learner" },
  }), 201);
  const learner = await signIn(request, email, password);
  const acceptURL = `${apiBase()}/tenant-invitations/accept`;
  expectStatus(await request.post(acceptURL, { headers: learner, data: { invitationId: data.invitationId } }), 403);
  const accepted = await request.post(acceptURL, { headers: learner, data: { token: data.token } });
  expectStatus(accepted, 200);
  return { email, password, learner };
}

const cardFor = (page: Page, name: string) =>
  page.locator("div")
    .filter({ has: page.getByRole("heading", { name, exact: true }) })
    .filter({ has: page.getByRole("button") })
    .last();

test.describe("TN-06 tenant modules", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner activates an available add-on from the tenant catalog", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "tn06");
    const { slug, key, name, ownerHeaders } = fixture;

    const before = await getModules(request, ownerHeaders, slug);
    expect(before.canManage).toBe(true);
    expect(before.role).toBe("owner");
    expect(before.modules.find((module) => module.key === "learning")).toMatchObject({
      state: "enabled", source: "core",
    });
    expect(before.modules.find((module) => module.key === key)).toMatchObject({
      name, state: "available", activated: false, dependencies: ["learning"],
    });
    const counted = { enabled: 0, available: 0, locked: 0, dependency: 0 };
    for (const mod of before.modules) {
      counted[mod.state as keyof typeof counted] += 1;
    }
    expect(before.summary).toEqual(counted);

    // --- Non-member refused ---------------------------------------------------
    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    const deniedRead = await request.get(modulesURL(slug), { headers: secondHeaders });
    expect(deniedRead.status(), "non-member cannot read the catalog").toBe(404);
    const deniedWrite = await request.post(modulesURL(slug, key), {
      headers: secondHeaders, data: { reason: "non-member attempt" },
    });
    expect(deniedWrite.status(), "non-member cannot activate modules").toBe(404);

    // --- Owner UI: review activation and confirm -------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/modules`);
    await expect(page.getByRole("heading", { level: 1, name: /modules|modul/i })).toBeVisible();
    await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();

    const card = cardFor(page, name);
    await expect(card.getByText("Available", { exact: true }).first()).toBeVisible();
    await card.getByRole("button", { name: /review activation/i }).click();

    await expect(page.getByRole("heading", { name: new RegExp(`activate ${name}`, "i") })).toBeVisible();
    await expect(page.getByText(/audited and dependency-closed/i)).toBeVisible();

    const activatePath = new URL(modulesURL(slug, key)).pathname;
    const activated = page.waitForResponse((response) =>
      new URL(response.url()).pathname === activatePath && response.request().method() === "POST");
    await page.getByRole("button", { name: /request activation/i }).click();
    const activationResponse = await activated;
    const statusNote = `${activationResponse.url()} returned ${activationResponse.status()}`;
    expect(activationResponse.status(), statusNote).toBe(200);

    await expect(page.getByText(`${key} is now enabled for this workspace.`)).toBeVisible();

    await expect.poll(async () => {
      const after = await getModules(request, ownerHeaders, slug);
      return after.modules.find((module) => module.key === key);
    }, { message: "probe module becomes enabled addon in REST after UI activation" })
      .toMatchObject({ state: "enabled", source: "addon", activated: true });

    await page.reload();
    const reloadedCard = cardFor(page, name);
    await expect(reloadedCard.getByText("Enabled", { exact: true }).first()).toBeVisible();
    await expect(reloadedCard.getByRole("button", { name: /disable module/i })).toBeDisabled();

    // --- Go refuses duplicate and core activation -------------------------------
    const duplicate = await request.post(modulesURL(slug, key), {
      headers: ownerHeaders, data: { reason: "duplicate probe" },
    });
    expect(duplicate.status(), "already-enabled module cannot be activated again").toBe(409);
    const core = await request.post(modulesURL(slug, "learning"), {
      headers: ownerHeaders, data: { reason: "core probe" },
    });
    expect(core.status(), "core module is always enabled").toBe(409);
    expect(pageErrors).toEqual([]);
  });

  test("invited learner reads the catalog but cannot activate", async ({ page, request }) => {
    const fixture = await setupFixture(request, "tn06r");
    const { slug, key, name, ownerHeaders } = fixture;
    const suffix = slug.slice(-8);
    const { email, password, learner } = await inviteLearner(request, ownerHeaders, slug, suffix);

    const viewed = await getModules(request, learner, slug);
    expect(viewed).toMatchObject({ canManage: false, role: "learner" });
    expect(viewed.modules.find((module) => module.key === key)?.state).toBe("available");

    const denied = await request.post(modulesURL(slug, key), {
      headers: learner, data: { reason: "Module activation requested from the tenant catalog." },
    });
    expect(denied.status(), "learner cannot activate modules").toBe(403);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, email, password);
    await page.goto(`/t/${slug}/modules`);
    await expect(page.getByRole("heading", { level: 1, name: /modules|modul/i })).toBeVisible();
    await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();

    await cardFor(page, name).getByRole("button", { name: /review activation/i }).click();
    await page.getByRole("button", { name: /request activation/i }).click();
    await expect(page.getByText(/tenant administrator role required/i)).toBeVisible();

    const after = await getModules(request, ownerHeaders, slug);
    expect(after.modules.find((module) => module.key === key)).toMatchObject({
      state: "available", activated: false,
    });
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders modules at 390px without overflow", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const { slug } = await setupFixture(request, "tn06i");

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/modules`);

    await expect(page.getByRole("heading", { level: 1, name: /modul/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { level: 1, name: /modules/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
