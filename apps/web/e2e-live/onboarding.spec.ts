import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";

test("creates an owned workspace and first branch through the live onboarding wizard", async ({ page, request }) => {
  const api = new URL(process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1");
  const web = new URL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3100");
  for (const url of [api, web]) {
    if (url.protocol !== "http:" || !["127.0.0.1", "localhost", "[::1]"].includes(url.hostname)) {
      throw new Error("The live browser tests create fixtures and require local test servers.");
    }
  }

  const suffix = randomUUID().slice(0, 8);
  const email = `live-onboarding-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  const slug = `live-onboarding-${suffix}`;
  const name = `Onboarding ${suffix}`;
  const branch = `Main Branch ${suffix}`;
  const account = await request.post(`${api.href.replace(/\/$/, "")}/auth/register`, {
    data: { email, password, displayName: "Onboarding owner" },
  });
  expect(account.status()).toBe(201);

  await page.goto("/onboarding/setup");
  await page.getByRole("link", { name: "Sign in", exact: true }).click();
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
  await page.getByRole("link", { name: "Create workspace", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Set up a workspace" })).toBeVisible();

  const owner = page.getByLabel("Owner email");
  await expect(owner).toHaveValue(email);
  await expect(owner).toHaveJSProperty("readOnly", true);
  await page.getByLabel("Organization name").fill(name);
  const next = page.getByRole("button", { name: "Continue", exact: true });
  await next.click();
  await expect(next).toBeDisabled();
  await page.getByRole("button", { name: /^Corporate\b/ }).click();
  await next.click();

  await page.getByLabel("Branch name").fill(branch);
  const slugInput = page.getByLabel("Workspace slug");
  const check = page.getByRole("button", { name: "Check", exact: true });
  await slugInput.fill("platform");
  await check.click();
  await expect(slugInput).toHaveAttribute("aria-invalid", "true");
  await expect(next).toBeDisabled();
  await slugInput.fill(slug);
  await check.click();
  await expect(page.getByText("Slug is available", { exact: true })).toBeVisible();
  await next.click();
  await expect(page.getByText(branch, { exact: true })).toBeVisible();
  await expect(page.getByText("Not a commitment", { exact: true })).toHaveCount(0);

  const provisioned = page.waitForResponse((response) => response.url().endsWith("/api/v1/tenants/provision"));
  await page.getByRole("button", { name: "Create workspace", exact: true }).click();
  const response = await provisioned;
  expect(response.status()).toBe(201);
  expect(await response.json()).toMatchObject({ data: { tenant: { slug, preset: "corporate" }, branch: { name: branch } } });
  await expect(page.getByRole("heading", { name: "Workspace created" })).toBeVisible();
  await page.getByRole("link", { name: "Back to workspaces" }).click();
  const membership = page.getByRole("article").filter({ hasText: name });
  await expect(membership).toBeVisible();
  await expect(membership.getByText(/1 branch\b/)).toBeVisible();
});
