import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type APIResponse } from "@playwright/test";

function expectStatus(response: APIResponse, status: number) {
  expect(response.status(), `${response.url()} returned ${response.status()}`).toBe(status);
}

async function signIn(request: APIRequestContext, base: string, email: string, password: string) {
  const response = await request.post(`${base}/auth/sign-in`, { data: { email, password } });
  expectStatus(response, 200);
  const { data }: { data: { token: string } } = await response.json();
  return { Authorization: `Bearer ${data.token}` };
}

async function seedWorkspace(request: APIRequestContext) {
  const api = new URL(process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1");
  const origin = new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3100");
  for (const url of [api, origin]) {
    if (url.protocol !== "http:" || !["127.0.0.1", "localhost", "[::1]"].includes(url.hostname)) {
      throw new Error("The live browser tests create fixtures and require local test servers.");
    }
  }
  const suffix = randomUUID().slice(0, 8);
  const email = `live-workspace-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  const slug = `live-workspace-${suffix}`;
  const name = `Live Workspace ${suffix}`;
  const course = `Browser verified course ${suffix}`;
  const base = api.href.replace(/\/$/, "");
  const adminEmail = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const adminPassword = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (!adminEmail || !adminPassword) {
    throw new Error("Set PW_PLATFORM_ADMIN_EMAIL and PW_PLATFORM_ADMIN_PASSWORD for the local test platform account.");
  }

  const admin = await request.post(`${base}/auth/register`, {
    data: { email: adminEmail, password: adminPassword, displayName: "Live Workspace Test Admin" },
  });
  expect([201, 409]).toContain(admin.status());
  const platformHeaders = await signIn(request, base, adminEmail, adminPassword);
  const learningModule = await request.put(`${base}/platform/modules/learning`, {
    headers: platformHeaders,
    data: { name: "Learning", category: "learning", description: "Learning test fixture", core: true, status: "enabled", dependencies: [] },
  });
  expect([200, 409]).toContain(learningModule.status());

  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email, password, displayName: "Live Workspace Owner" },
  }), 201);
  const headers = await signIn(request, base, email, password);
  const provisioned = await request.post(`${base}/tenants/provision`, {
    headers,
    data: { organizationName: name, slug, preset: "school", ownerEmail: email, branchName: "Main" },
  });
  expectStatus(provisioned, 201);
  const { data: { tenant } }: { data: { tenant: { id: string } } } = await provisioned.json();
  const effectiveAt = new Date();
  effectiveAt.setUTCDate(effectiveAt.getUTCDate() + 1);
  const plan = await request.post(`${base}/platform/plans`, {
    headers: platformHeaders,
    data: {
      planKey: `browser-plan-${suffix}`, planName: `Browser plan ${suffix}`, currency: "IDR",
      priceMonthMinor: 15_000_000, trialDays: 14, effectiveAt: effectiveAt.toISOString(), modules: ["learning"],
    },
  });
  expectStatus(plan, 201);
  const { data: { plan: planVersion } }: { data: { plan: { id: string } } } = await plan.json();
  expectStatus(await request.post(`${base}/platform/plans/${planVersion.id}/publish`, { headers: platformHeaders, data: {} }), 200);
  expectStatus(await request.post(`${base}/platform/tenants/${tenant.id}/subscription`, {
    headers: platformHeaders, data: { planVersionId: planVersion.id },
  }), 200);
  expectStatus(await request.post(`${base}/tenants/${slug}/learning/courses`, {
    headers,
    data: { title: course, objective: "Verify the live course catalogue", visibility: "tenant" },
  }), 201);

  return { email, password, slug, name, course };
}

test("signs in through the Go API and opens the live workspace catalogue", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);

  await page.goto("/account/workspaces");
  await expect(page.getByRole("heading", { name: /sign in to continue|masuk untuk melanjutkan/i })).toBeVisible();
  await page.getByRole("link", { name: /^(sign in|masuk)$/i }).click();
  await expect(page).toHaveURL(/\/auth\/sign-in$/);
  await expect(page.getByLabel("Simulated user identity")).toHaveCount(0);
  await expect(page.locator("#signin-email")).toHaveValue("");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill("incorrect-password");
  const continueButton = page.getByRole("button", { name: /^(continue|lanjutkan|lanjut)$/i });
  const denied = page.waitForResponse((response) => response.url().endsWith("/api/v1/auth/sign-in"));
  await continueButton.click();
  expect((await denied).status()).toBe(400);
  await expect(page.getByRole("region", { name: /^(authentication|autentikasi)$/i }).getByRole("alert")).toBeVisible();
  await expect(page).toHaveURL(/\/auth\/sign-in$/);

  await page.locator("#signin-password").fill(workspace.password);
  await continueButton.click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
  const membership = page.getByRole("article").filter({ hasText: workspace.name });
  await membership.getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();

  await expect(page).toHaveURL(new RegExp(`/t/${workspace.slug}/learning/courses$`));
  await expect(page.getByRole("row").filter({ hasText: workspace.course })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("row").filter({ hasText: workspace.course })).toBeVisible();

  const modes = page.getByRole("group", { name: /workspace mode|mode ruang kerja/i });
  await modes.getByRole("button", { name: /^(learn|belajar)$/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${workspace.slug}/learn/courses$`));
  await expect(modes.getByRole("button", { name: /^(learn|belajar)$/i })).toHaveAttribute("aria-pressed", "true");
  await modes.getByRole("button", { name: /^(manage|kelola)$/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${workspace.slug}/learning/courses$`));
  await expect(page.getByRole("row").filter({ hasText: workspace.course })).toBeVisible();
});
