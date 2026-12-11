import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner, verifiedOwnerPrerequisite } from "./verified-owners";

async function stubIdentity(page: Page, email: string, password: string) {
  const json = (body: unknown) => ({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  await page.route("**/api/v1/auth/register", async (route) => {
    await route.fulfill({ status: 201, contentType: "application/json", body: JSON.stringify({ data: { user: { id: "fixture-user", email, displayName: "Example Owner", emailVerified: false } } }) });
  });
  await page.route("**/api/v1/auth/email-verification/request", (route) => route.fulfill(json({ data: { status: "sent_generic" } })));
  await page.route("**/api/v1/auth/email-verification/confirm", (route) => {
    const body = route.request().postDataJSON() as { token?: string };
    return route.fulfill(body.token === "fixture-code"
      ? json({ data: { status: "done" } })
      : { status: 400, json: { error: { code: "validation" } } });
  });
  await page.route("**/api/v1/auth/sign-in", async (route) => {
    const body = JSON.parse(route.request().postData() ?? "{}") as { email?: string; password?: string };
    if (body.email !== email || body.password !== password) {
      await route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ error: { code: "unauthorized", message: "Invalid email or password." } }) });
      return;
    }
    await route.fulfill(json({ data: { token: "fixture-session" } }));
  });
  await page.route("**/api/v1/auth/me", (route) => route.fulfill(json({
    data: {
      user: { id: "fixture-user", email, displayName: "Example Owner", emailVerified: true },
      workspace: { activeTenantId: "", activeBranchId: "all", mode: "learn" },
    },
  })));
  await page.route("**/api/v1/account/workspaces", (route) => route.fulfill(json({
    data: { memberships: [], invitations: [], canCreate: true },
  })));
  await page.route("**/api/v1/tenants/check-slug**", (route) => {
    const slug = new URL(route.request().url()).searchParams.get("slug") ?? "";
    return route.fulfill(json({ data: slug === "platform"
      ? { slug, status: "invalid", available: false, message: "slug is reserved" }
      : { slug, status: "available", available: true, message: "Slug is available" } }));
  });
  await page.route("**/api/v1/tenants/provision", (route) => {
    const { organizationName, slug, preset, branchName } = route.request().postDataJSON() as {
      organizationName: string;
      slug: string;
      preset: string;
      branchName: string;
    };
    if (slug.endsWith("-taken")) {
      return route.fulfill({ status: 409, json: { error: { code: "conflict", message: "slug already taken" } } });
    }
    return route.fulfill({ status: 201, json: { data: {
      tenant: { id: "fixture-tenant", slug, name: organizationName, preset, lifecycle: "trial", planName: "starter" },
      branch: { id: "fixture-branch", name: branchName, code: "MAIN", status: "active" },
    } } });
  });
}

test("keeps owner registration, verification and the organisation draft in the setup wizard", async ({ page }) => {
  const suffix = randomUUID().slice(0, 8);
  const email = `wizard-owner-${suffix}@example.test`;
  const password = "test-password1";
  const organization = `Yayasan Cendekia ${suffix}`;
  const branch = `Main Branch ${suffix}`;
  const slug = `wizard-owner-${suffix}`;
  await stubIdentity(page, email, password);

  for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
    await page.setViewportSize(viewport);
    await page.goto("/onboarding/setup");
    await expect(page.getByRole("heading", { name: "Set up a workspace" })).toBeVisible();

    const organizationInput = page.getByLabel("Organization name");
    const fullName = page.getByLabel("Full name");
    const ownerEmail = page.getByLabel("Owner email");
    const passwordInput = page.getByLabel(/^Password/);
    const confirmation = page.getByLabel("Confirm password");
    const showPassword = page.getByRole("button", { name: "Show password", exact: true });
    const showConfirmation = page.getByRole("button", { name: "Show password confirmation", exact: true });
    const create = page.getByRole("button", { name: "Create owner account", exact: true });

    const [orgBox, nameBox, emailBox, passwordBox, confirmationBox] = await Promise.all(
      [organizationInput, fullName, ownerEmail, passwordInput, confirmation].map((input) => input.boundingBox()),
    );
    if (!orgBox || !nameBox || !emailBox || !passwordBox || !confirmationBox) throw new Error("Registration fields are not visible.");
    if (viewport.width === 1440) {
      expect(nameBox.y).toBeCloseTo(emailBox.y);
      expect(passwordBox.y).toBeCloseTo(confirmationBox.y);
      expect(orgBox.x).toBeCloseTo(nameBox.x);
      expect(orgBox.x + orgBox.width).toBeCloseTo(emailBox.x + emailBox.width);
    } else {
      expect([orgBox.y, nameBox.y, emailBox.y, passwordBox.y, confirmationBox.y]).toEqual(
        [orgBox.y, nameBox.y, emailBox.y, passwordBox.y, confirmationBox.y].sort((a, b) => a - b),
      );
      for (const box of [nameBox, emailBox, passwordBox, confirmationBox]) {
        expect(box.x).toBeCloseTo(orgBox.x);
        expect(box.width).toBeCloseTo(orgBox.width);
      }
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(viewport.width);
    for (const toggle of [showPassword, showConfirmation]) {
      const target = await toggle.boundingBox();
      expect(target?.width).toBeGreaterThanOrEqual(44);
      expect(target?.height).toBeGreaterThanOrEqual(44);
    }

    const createBox = await create.boundingBox();
    if (!createBox) throw new Error("Registration action is not visible.");
    expect(createBox.x + createBox.width).toBeCloseTo(orgBox.x + orgBox.width);
    await expect(page.getByRole("button", { name: "Back", exact: true })).toHaveCount(0);
    await expect(passwordInput).toHaveAttribute("type", "password");
    await expect(confirmation).toHaveAttribute("type", "password");
    await create.click();
    await expect(organizationInput).toBeFocused();
    await expect(organizationInput).toHaveAccessibleDescription("This field is required.");
    await expect(page.getByLabel("Owner email")).toHaveAccessibleDescription("This field is required.");
    await expect(page.getByLabel("Full name")).toHaveAccessibleDescription("This field is required.");
    await page.getByRole("button", { name: "Bahasa Indonesia" }).click();
    await expect(page.getByRole("heading", { name: "Siapkan ruang kerja" })).toBeVisible();
    await expect(page.getByLabel("Nama organisasi")).toHaveAccessibleDescription("Kolom ini wajib diisi.");
    await expect(page.getByRole("button", { name: "Tampilkan kata sandi", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Tampilkan konfirmasi kata sandi", exact: true }).click();
    await expect(page.getByRole("button", { name: "Sembunyikan konfirmasi kata sandi", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Sembunyikan konfirmasi kata sandi", exact: true }).click();
    await page.getByRole("button", { name: "English" }).click();
    await expect(passwordInput).toHaveAccessibleDescription("This field is required.");

    await organizationInput.fill(organization);
    await fullName.fill("Example Owner");
    await ownerEmail.fill("not-an-email");
    await create.click();
    await expect(ownerEmail).toBeFocused();
    await expect(ownerEmail).toHaveAccessibleDescription("Enter a valid email address.");
    await ownerEmail.fill(email);
    await passwordInput.fill("test");
    await expect(passwordInput).toHaveAccessibleDescription("Use at least 10 characters.");
    await expect(passwordInput).not.toHaveAttribute("aria-invalid", "true");
    await confirmation.focus();
    await expect(passwordInput).toHaveAttribute("aria-invalid", "true");
    await passwordInput.fill(password);
    await expect(passwordInput).toHaveAccessibleDescription("Password meets the requirements.");
    await confirmation.fill("test-password2");
    await expect(confirmation).toHaveAccessibleDescription("Passwords do not match.");
    await expect(confirmation).toHaveAttribute("aria-invalid", "true");
    await create.click();
    await expect(confirmation).toBeFocused();
    await expect(confirmation).toHaveAccessibleDescription("Passwords do not match.");
    await confirmation.fill(password);
    await expect(confirmation).toHaveAccessibleDescription("Passwords match.");
    await expect(confirmation).not.toHaveAttribute("aria-invalid", "true");

    await passwordInput.press("Tab");
    await expect(showPassword).toBeFocused();
    await showPassword.press("Enter");
    await expect(passwordInput).toHaveAttribute("type", "text");
    await expect(confirmation).toHaveAttribute("type", "password");
    await showConfirmation.click();
    await expect(confirmation).toHaveAttribute("type", "text");
    await page.getByRole("button", { name: "Hide password", exact: true }).click();
    await expect(passwordInput).toHaveAttribute("type", "password");
    await expect(confirmation).toHaveAttribute("type", "text");
    await page.getByRole("button", { name: "Hide password confirmation", exact: true }).press("Space");
    await expect(confirmation).toHaveAttribute("type", "password");
    await expect(passwordInput).toHaveValue(password);
    await expect(confirmation).toHaveValue(password);
    await create.click();

    await expect(page.getByRole("heading", { name: "Verify your email" })).toBeVisible();
    await expect(page.getByText(email, { exact: true })).toBeVisible();
    await expect(page.getByRole("textbox", { name: "Account email" })).toHaveCount(0);
    expect(await page.evaluate(() => window.sessionStorage.getItem("lms.setup.organization"))).toBe(organization);

    await page.getByRole("button", { name: "Request a verification code" }).click();
    await expect(page.getByText("Request received. Check your inbox and spam folder.")).toBeVisible();
    const code = page.getByLabel("Email verification code");
    await expect(code).toBeFocused();
    const verify = page.getByRole("button", { name: "Confirm email address" });
    const resend = page.getByRole("button", { name: "Resend code" });
    const [verifyBox, resendBox] = await Promise.all([verify.boundingBox(), resend.boundingBox()]);
    if (!verifyBox || !resendBox) throw new Error("Verification actions are not visible.");
    expect(resendBox.y).toBeGreaterThan(verifyBox.y);
    expect(verifyBox.x + verifyBox.width).toBeCloseTo(orgBox.x + orgBox.width);
    const resent = page.waitForRequest((request) => request.url().endsWith("/api/v1/auth/email-verification/request"));
    await resend.press("Enter");
    expect((await resent).postDataJSON()).toEqual({ email });
    await expect(code).toBeFocused();
    await verify.click();
    await expect(code).toHaveAccessibleDescription("This field is required.");
    await expect(code).toBeFocused();
    await code.fill("incorrect-code");
    await page.getByRole("button", { name: "Confirm email address" }).click();
    await expect(code).toHaveAccessibleDescription("This verification code is invalid, expired or already used.");
    await expect(code).toBeFocused();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(viewport.width);
    await code.fill("fixture-code");
    await page.getByRole("button", { name: "Confirm email address" }).click();
    await expect(page.getByRole("heading", { name: "Email verified" })).toBeVisible();

    await page.getByRole("link", { name: "Sign in to continue setup" }).click();
    await expect(page).toHaveURL(/\/auth\/sign-in\?intent=setup$/);
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(page).toHaveURL(/\/onboarding\/setup$/);

    const returnedOrganization = page.getByLabel("Organization name");
    await expect(returnedOrganization).toHaveValue(organization);
    const owner = page.getByLabel("Owner email");
    await expect(owner).toHaveValue(email);
    await expect(owner).toHaveJSProperty("readOnly", true);

    const back = page.getByRole("button", { name: "Back", exact: true });
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    const school = page.getByRole("button", { name: /^School\b/ });
    await school.click();
    await back.press("Enter");
    await expect(returnedOrganization).toHaveValue(organization);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(school).toHaveAttribute("aria-pressed", "true");
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await page.getByLabel("Branch name").fill(branch);
    await back.click();
    await expect(school).toHaveAttribute("aria-pressed", "true");
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await expect(page.getByLabel("Branch name")).toHaveValue(branch);
    await page.getByLabel("Workspace slug").fill("platform");
    await page.getByRole("button", { name: "Bahasa Indonesia" }).click();
    await page.getByRole("button", { name: "Periksa", exact: true }).click();
    await expect(page.getByText("Slug ini dicadangkan untuk platform.", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "English" }).click();
    const slugInput = page.getByLabel("Workspace slug");
    const check = page.getByRole("button", { name: "Check", exact: true });
    const next = page.getByRole("button", { name: "Continue", exact: true });
    const createWorkspace = page.getByRole("button", { name: "Create workspace", exact: true });
    await slugInput.fill(`${slug}-taken`);
    await check.click();
    await expect(page.getByText("Slug is available", { exact: true })).toBeVisible();
    await next.click();
    await expect(page.getByText(organization, { exact: true })).toBeVisible();
    await expect(page.getByText(branch, { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Trial & review", exact: true })).toBeVisible();
    const [backBox, reviewActionBox] = await Promise.all([back.boundingBox(), createWorkspace.boundingBox()]);
    if (!backBox || !reviewActionBox) throw new Error("Review actions are not visible.");
    expect(backBox.x).toBeCloseTo(orgBox.x);
    expect(reviewActionBox.x + reviewActionBox.width).toBeCloseTo(orgBox.x + orgBox.width);
    await back.click();
    await expect(page.getByLabel("Branch name")).toHaveValue(branch);
    await expect(slugInput).toHaveValue(`${slug}-taken`);
    await next.click();
    await page.getByRole("button", { name: "Bahasa Indonesia" }).click();
    await expect(page.getByRole("button", { name: "Kembali", exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Uji coba & tinjauan", exact: true })).toBeVisible();
    await page.getByRole("button", { name: "English" }).click();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(viewport.width);
    await createWorkspace.click();
    await expect(slugInput).toBeFocused();
    await expect(slugInput).toHaveAccessibleDescription("Slug is already taken");
    expect(await page.evaluate(() => window.sessionStorage.getItem("lms.setup.organization"))).toBe(organization);

    await slugInput.fill(slug);
    await check.click();
    await expect(page.getByText("Slug is available", { exact: true })).toBeVisible();
    await next.click();
    const provision = page.waitForRequest((request) => request.url().endsWith("/api/v1/tenants/provision"));
    await createWorkspace.click();
    const request = await provision;
    expect(request.method()).toBe("POST");
    expect(request.postDataJSON()).toEqual({ organizationName: organization, slug, preset: "school", ownerEmail: email, branchName: branch });
    await expect(page.getByRole("heading", { name: "Workspace created" })).toBeVisible();
    expect(await page.evaluate(() => window.sessionStorage.getItem("lms.setup.organization"))).toBeNull();
    await page.evaluate(() => window.localStorage.removeItem("lms.session.token"));
  }
});

test.describe("real Go provisioning", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);

  test("creates an owned workspace and first branch through the live onboarding wizard", async ({ page, baseURL }) => {
    if (!baseURL) throw new Error("The local web URL is required.");
    requireLocalTestURL(baseURL);
    const { email, password } = requireCredentials(verifiedOwner);

    const suffix = randomUUID().slice(0, 8);
    const slug = `live-onboarding-${suffix}`;
    const name = `Onboarding ${suffix}`;
    const branch = `Main Branch ${suffix}`;

    await page.goto("/onboarding/setup");
    await expect(page.getByRole("heading", { name: "Set up a workspace" })).toBeVisible();
    await page.getByLabel("Organization name").fill(name);
    await page.getByRole("link", { name: "Sign in", exact: true }).click();
    await expect(page).toHaveURL(/\/auth\/sign-in\?intent=setup$/);
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: "Continue", exact: true }).click();

    await expect(page).toHaveURL(/\/onboarding\/setup$/);
    const owner = page.getByLabel("Owner email");
    await expect(owner).toHaveValue(email);
    await expect(owner).toHaveJSProperty("readOnly", true);
    await expect(page.getByLabel("Organization name")).toHaveValue(name);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await page.getByRole("button", { name: /^Corporate\b/ }).click();
    await page.getByRole("button", { name: "Continue", exact: true }).click();

    await page.getByLabel("Branch name").fill(branch);
    const slugInput = page.getByLabel("Workspace slug");
    const check = page.getByRole("button", { name: "Check", exact: true });
    await slugInput.fill("platform");
    await check.click();
    await expect(slugInput).toHaveAttribute("aria-invalid", "true");
    await slugInput.fill(slug);
    await check.click();
    await expect(page.getByText("Slug is available", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: "Continue", exact: true }).click();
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
});
