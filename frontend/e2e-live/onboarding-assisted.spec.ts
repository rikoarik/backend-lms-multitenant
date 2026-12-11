import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * WP14-AM live verification: ON-03 assisted onboarding + ON-04 checklist.
 *
 * Proves against the real Go API through the real Next UI:
 * - ON-03 REST: platform-only case create (201 queued, CSV summary
 *   1 valid / 1 warning / 3 errors, five pending steps, empty support
 *   grant), 403 for tenant owner, 403 anon, 404 unknown case, 409
 *   duplicate target and taken slug, 400 bad preset / empty CSV /
 *   missing email column / traversal or non-csv filename / short
 *   customer. Provision request is 202 with workerConfigured:false and
 *   the case stays queued; no tenant is created for the target slug.
 * - ON-03 UI (platform operator): case header, provisioning steps,
 *   roster preview rows + issues, disabled actions with reasons,
 *   activity, planned actions, support-access "Not granted".
 * - ON-03 UI (tenant owner): honest denied state, no case data.
 * - ON-04 UI (owner of a fresh tenant): derived checklist 4/5
 *   (profile/locale/branch/modules done, subscription active because
 *   plan status is empty), next-action link, manual tick refused with
 *   the derived-progress message, reload durable.
 * - ON-04 REST derivation endpoints: owner 200, non-member 404.
 * - ID locale ON-04 at 390px without overflow; zero page errors.
 */

const ROSTER_CSV = [
  "name,email,role,branch",
  "Ayu Lestari,ayu@example.org,instructor,Main",
  "Dadan Ramdan,dadan.example.org,learner,North",
  "Eka Putri,ayu@example.org,learner,Main",
  "Fajar Nugraha,fajar@example.org,student,Main",
  "Gita Sari,gita@example.org,learner,",
  "",
].join("\n");

interface Fixture {
  slug: string;
  orgName: string;
  target: string;
  customer: string;
  caseId: string;
  assignedTo: string;
  ownerEmail: string;
  ownerPassword: string;
  ownerHeaders: Record<string, string>;
  secondHeaders: Record<string, string>;
  platformHeaders: Record<string, string>;
  platformEmail: string;
  platformPassword: string;
}

async function dataOf(response: Awaited<ReturnType<APIRequestContext["get"]>>) {
  return ((await response.json()) as { data: Record<string, unknown> }).data;
}

function platformCredentials() {
  const email = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const password = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!email || !password) {
    throw new Error(
      "Set PW_PLATFORM_ADMIN_EMAIL and PW_PLATFORM_ADMIN_PASSWORD for the test platform account.",
    );
  }
  return { email, password };
}

async function setupFixture(request: APIRequestContext): Promise<Fixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-am-${suffix}`;
  const orgName = `Live AM ${suffix}`;
  const target = `live-am-target-${suffix}`;
  const customer = `Live AM Customer ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  const second = requireCredentials(secondVerifiedOwner);
  const secondHeaders = await signIn(request, second.email, second.password);
  const platform = platformCredentials();
  const platformHeaders = await signIn(request, platform.email, platform.password);
  await provisionWorkspace(request, ownerHeaders, slug, orgName);

  const created = await request.post(`${apiBase()}/platform/onboarding/cases`, {
    headers: platformHeaders,
    data: {
      customerName: customer, targetTenant: target, preset: "school",
      csvFileName: "roster.csv", csv: ROSTER_CSV,
    },
  });
  expectStatus(created, 201);
  const kase = (await dataOf(created)).case as { caseId: string; assignedTo: string };
  return {
    slug, orgName, target, customer, caseId: kase.caseId, assignedTo: kase.assignedTo,
    ownerEmail: account.email, ownerPassword: account.password, ownerHeaders,
    secondHeaders, platformHeaders, platformEmail: platform.email, platformPassword: platform.password,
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

let fixture: Fixture;

test.describe("WP14-AM ON-03 assisted onboarding + ON-04 checklist", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });
  test.beforeAll(async ({ request }) => {
    fixture = await setupFixture(request);
  });

  test("REST platform-case contract: create, validation, denials, provision", async ({ request }) => {
    const cases = `${apiBase()}/platform/onboarding/cases`;
    const create = (data: object, headers = fixture.platformHeaders) =>
      request.post(cases, { headers, data });
    const base = {
      customerName: fixture.customer, targetTenant: fixture.target,
      preset: "school", csvFileName: "roster.csv", csv: ROSTER_CSV,
    };

    // Read-back of the seeded case.
    const got = await request.get(`${cases}/${fixture.caseId}`, { headers: fixture.platformHeaders });
    expectStatus(got, 200);
    const kase = (await dataOf(got)).case as {
      status: string; assignedTo: string; targetTenant: string;
      csvPreview: {
        summary: { valid: number; warnings: number; errors: number };
        issues: Array<{ row: number; field: string; severity: string }>;
      };
      provisioning: { status: string; steps: Array<{ label: string; state: string; detail?: string }> };
      supportAccess: { scope: string; caseId: string };
      allowedActions: string[];
    };
    expect(kase.status).toBe("queued");
    expect(kase.provisioning.status).toBe("queued");
    expect(kase.targetTenant).toBe(fixture.target);
    expect(kase.assignedTo).toBe(fixture.assignedTo);
    expect(kase.csvPreview.summary).toEqual({ valid: 1, warnings: 1, errors: 3 });
    expect(kase.csvPreview.issues.map((issue) => `${issue.row}:${issue.field}:${issue.severity}`))
      .toEqual(["2:email:error", "3:email:error", "4:role:error", "5:branch:warning"]);
    expect(kase.provisioning.steps.map((step) => step.label)).toEqual([
      "Tenant record created", "Branch defaults applied", "Roster validation",
      "Owner invitation", "Domain verification",
    ]);
    expect(kase.provisioning.steps.every((step) => step.state === "pending")).toBe(true);
    expect(kase.provisioning.steps[0]?.detail).toContain("No provisioning worker is configured");
    expect(kase.supportAccess.scope).toBe("");
    expect(kase.supportAccess.caseId).toBe(fixture.caseId);
    expect(kase.allowedActions).toEqual([
      "Fix CSV and revalidate", "Skip invalid rows with owner approval", "Cancel case",
    ]);

    // Conflicts: duplicate open target, taken tenant slug.
    expectStatus(await create(base), 409);
    expectStatus(await create({ ...base, targetTenant: fixture.slug }), 409);

    // Validation.
    const suffix = randomUUID().slice(0, 6);
    expectStatus(await create({ ...base, targetTenant: `live-am-x-${suffix}`, preset: "bogus" }), 400);
    expectStatus(await create({ ...base, targetTenant: `live-am-e-${suffix}`, csv: "  \n" }), 400);
    expectStatus(await create({
      ...base, targetTenant: `live-am-m-${suffix}`, csv: "name,role\nAyu,learner\n",
    }), 400);
    expectStatus(await create({ ...base, targetTenant: `live-am-f-${suffix}`, csvFileName: "../roster.csv" }), 400);
    expectStatus(await create({ ...base, targetTenant: `live-am-t-${suffix}`, csvFileName: "roster.txt" }), 400);
    expectStatus(await create({
      ...base, customerName: "A", targetTenant: `live-am-s-${suffix}`,
    }), 400);

    // Denials: tenant owner and anonymous never reach the case data.
    expectStatus(await request.get(cases, { headers: fixture.ownerHeaders }), 403);
    expectStatus(await create(base, fixture.ownerHeaders), 403);
    expectStatus(await request.get(`${cases}/${fixture.caseId}`, { headers: fixture.ownerHeaders }), 403);
    expectStatus(await request.post(`${cases}/${fixture.caseId}/provision`, {
      headers: fixture.ownerHeaders, data: {},
    }), 403);
    expectStatus(await request.get(cases), 403);
    expectStatus(await request.get(`${cases}/SUP-999999`, { headers: fixture.platformHeaders }), 404);

    // Provision request: accepted, recorded, nothing executes.
    const provision = await request.post(`${cases}/${fixture.caseId}/provision`, {
      headers: fixture.platformHeaders, data: {},
    });
    expectStatus(provision, 202);
    const provisionData = await dataOf(provision);
    const execution = provisionData.execution as {
      status: string; workerConfigured: boolean; message: string;
    };
    expect(execution).toMatchObject({
      status: "queued", workerConfigured: false,
    });
    expect(execution.message).toContain("No provisioning worker is configured");
    expect((provisionData.case as { status: string }).status).toBe("queued");

    // Opening the case created no tenant for the target slug.
    expectStatus(await request.get(`${apiBase()}/tenants/${fixture.target}/members`, {
      headers: fixture.ownerHeaders,
    }), 404);
    expectStatus(await request.get(`${apiBase()}/tenants/${fixture.target}/members`, {
      headers: fixture.secondHeaders,
    }), 404);

    // ON-04 derivation sources: owner reads, non-member refused.
    for (const path of ["branches", "modules", "branding"]) {
      expectStatus(await request.get(`${apiBase()}/tenants/${fixture.slug}/${path}`, {
        headers: fixture.ownerHeaders,
      }), 200);
      expectStatus(await request.get(`${apiBase()}/tenants/${fixture.slug}/${path}`, {
        headers: fixture.secondHeaders,
      }), 404);
    }
  });

  test("ON-03 platform UI: queued case, roster preview, disabled actions", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInUi(page, fixture.platformEmail, fixture.platformPassword);
    await page.goto("/onboarding/assisted");
    await expect(page.getByRole("heading", { level: 1, name: fixture.customer })).toBeVisible();
    await expect(page.getByText(fixture.caseId, { exact: true }).first()).toBeVisible();
    await expect(page.getByText(new RegExp(`Target workspace ${fixture.target}`))).toBeVisible();
    await expect(page.getByText(new RegExp(`Assigned to ${fixture.assignedTo}`))).toBeVisible();
    await expect(page.getByText("CSV: roster.csv")).toBeVisible();
    await expect(page.getByText("Platform support case")).toBeVisible();
    await expect(page.getByText(/no provisioning worker is connected yet/)).toBeVisible();

    // Provisioning steps verbatim (all pending, first carries the reason).
    for (const label of [
      "Tenant record created", "Branch defaults applied", "Roster validation",
      "Owner invitation", "Domain verification",
    ]) {
      await expect(page.getByText(label, { exact: true })).toBeVisible();
    }
    await expect(page.getByText(/No provisioning worker is configured/).first()).toBeVisible();
    await expect(page.getByText(
      "Step states come from the API; this screen never derives a completed step.",
    )).toBeVisible();
    await expect(page.getByText("Demo status preview")).toHaveCount(0);

    // Roster preview: summary badge, rows, per-row issues.
    await expect(page.getByText("1 valid · 1 warnings · 3 errors")).toBeVisible();
    await expect(page.getByText("Ayu Lestari")).toBeVisible();
    await expect(page.getByText("dadan.example.org")).toBeVisible();
    await expect(page.getByText("Row 2, email: Email address is missing @.")).toBeVisible();
    await expect(page.getByText("Row 3, email: Duplicate of row 1 in this file.")).toBeVisible();
    await expect(page.getByText(
      "Row 4, role: Role cannot be granted by invitation: student",
    )).toBeVisible();
    await expect(page.getByText(
      "Row 5, branch: Branch is empty; the member will be unassigned.",
    )).toBeVisible();

    // Operator actions stay disabled, each with its reason.
    const fix = page.getByRole("button", { name: "Fix and revalidate" });
    await expect(fix).toBeDisabled();
    await expect(fix).toHaveAttribute(
      "title", /Requires the support role plus a connected provisioning worker/,
    );
    await expect(page.getByRole("button", { name: "Skip invalid rows" })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Cancel case" })).toBeDisabled();

    // Activity + planned actions + support access.
    await expect(page.getByText(/opened assisted onboarding case/)).toBeVisible();
    await expect(page.getByText("Fix CSV and revalidate")).toBeVisible();
    await expect(page.getByText("Skip invalid rows with owner approval")).toBeVisible();
    await expect(page.getByText("Not granted")).toBeVisible();
    await expect(page.getByText(
      "No time-limited support grant is recorded for this case.",
    )).toBeVisible();
    await expect(page.getByRole("link", { name: "View activation checklist" }))
      .toHaveAttribute("href", "/onboarding/checklist");
    expect(pageErrors).toEqual([]);
  });

  test("ON-03 tenant owner sees the honest denied state", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await page.goto("/onboarding/assisted");
    await expect(page.getByText("You do not have access to this area")).toBeVisible();
    await expect(page.getByText("platform access denied")).toBeVisible();
    await expect(page.getByText(fixture.customer)).toHaveCount(0);
    await expect(page.getByText("Roster preview")).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test("ON-04 derived checklist: 4 of 5, manual tick refused, reload durable", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInUi(page, fixture.ownerEmail, fixture.ownerPassword);
    await openTenant(page, fixture);
    await page.goto("/onboarding/checklist");
    await expect(
      page.getByRole("heading", { level: 1, name: "Get this workspace ready" }),
    ).toBeVisible();
    await expect(page.getByText("4 of 5 complete").first()).toBeVisible();
    await expect(page.getByText("80%")).toBeVisible();
    await expect(page.getByText("Workspace profile")).toBeVisible();
    await expect(page.getByText("Structure")).toBeVisible();
    await expect(page.getByText("Plan and modules")).toBeVisible();
    await expect(page.getByText("Name and accent")).toBeVisible();
    await expect(page.getByText(new RegExp(`Running as “${fixture.orgName}”`))).toBeVisible();
    await expect(page.getByText(/Locale id · Asia\/Jakarta/)).toBeVisible();
    await expect(page.getByText("1 branch configured.")).toBeVisible();
    await expect(page.getByText(/of \d+ modules enabled/)).toBeVisible();
    await expect(page.getByText("Subscription", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("Known blocker")).toHaveCount(0);

    // Next action points at the first not-done step (subscription).
    const nextAction = page.getByRole("link", { name: /Subscription/ }).first();
    await expect(nextAction).toHaveAttribute("href", `/t/${fixture.slug}/billing`);

    // Ticking by hand is refused: progress is derived, and stays 4 of 5.
    await page.getByRole("button", { name: "Mark done in demo" }).first().click();
    await expect(page.getByRole("status").filter({
      hasText: "Checklist progress is derived from workspace records",
    })).toBeVisible();
    await expect(page.getByText("4 of 5 complete").first()).toBeVisible();

    await page.reload();
    await expect(
      page.getByRole("heading", { level: 1, name: "Get this workspace ready" }),
    ).toBeVisible();
    await expect(page.getByText("4 of 5 complete").first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("ON-04 ID locale renders at 390px without overflow", async ({ browser }) => {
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
    await page.goto("/onboarding/checklist");
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await expect(page.getByRole("heading", { level: 1, name: "Siapkan ruang kerja ini" }))
      .toBeVisible();
    await expect(page.getByText("4 dari 5 selesai").first()).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth))
      .toBeLessThanOrEqual(390);
    await context.close();
    expect(pageErrors).toEqual([]);
  });
});
