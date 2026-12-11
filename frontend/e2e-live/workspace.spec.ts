import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type APIResponse, type Page, type Response } from "@playwright/test";
import type { LearningCourseDTO } from "../lib/api/live/client";
import type { CommerceCheckoutDTO, CommerceSettlementsDTO } from "../lib/api/live/modules/commerce.client";
import { inboxCode } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL,
  secondVerifiedOwner, secondVerifiedOwnerPrerequisite, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

function expectStatus(response: Pick<APIResponse, "url" | "status">, status: number) {
  expect(response.status(), `${response.url()} returned ${response.status()}`).toBe(status);
}

async function signIn(request: APIRequestContext, base: string, email: string, password: string) {
  const response = await request.post(`${base}/auth/sign-in`, { data: { email, password } });
  expectStatus(response, 200);
  const { data }: { data: { token: string } } = await response.json();
  return { Authorization: `Bearer ${data.token}` };
}

async function provisionWorkspace(
  request: APIRequestContext,
  account: typeof verifiedOwner,
  options: { ai?: boolean; community?: boolean; preset?: "school" | "higher_ed" | "corporate" | "community" } = {},
) {
  test.skip(!hasCredentials(account), account === verifiedOwner ? verifiedOwnerPrerequisite : secondVerifiedOwnerPrerequisite);
  const base = requireLocalTestURL(process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1");
  requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3100");
  const { email, password } = requireCredentials(account);
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-workspace-${suffix}`;
  const name = `Live Workspace ${suffix}`;
  const course = `Browser verified course ${suffix}`;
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
  if (options.ai) {
    const aiModule = await request.put(`${base}/platform/modules/ai`, {
      headers: platformHeaders,
      data: { name: "AI", category: "ai", description: "AI settings test fixture", status: "enabled", dependencies: ["learning"] },
    });
    expect([200, 409]).toContain(aiModule.status());
  }
  if (options.community) {
    const communityModule = await request.put(`${base}/platform/modules/community`, {
      headers: platformHeaders,
      data: {
        name: "Community", category: "community", description: "Community test fixture",
        status: "enabled", dependencies: [],
      },
    });
    expect([200, 409]).toContain(communityModule.status());
  }

  const headers = await signIn(request, base, email, password);
  const provisioned = await request.post(`${base}/tenants/provision`, {
    headers,
    data: { organizationName: name, slug, preset: options.preset ?? "school", ownerEmail: email, branchName: "Main" },
  });
  expectStatus(provisioned, 201);
  const { data: { tenant, branch } }: { data: { tenant: { id: string }; branch: { id: string } } } = await provisioned.json();
  const effectiveAt = new Date(Date.now() - 10_000);
  const plan = await request.post(`${base}/platform/plans`, {
    headers: platformHeaders,
    data: {
      planKey: `browser-plan-${suffix}`, planName: `Browser plan ${suffix}`, currency: "IDR",
      priceMonthMinor: 15_000_000, trialDays: 14, effectiveAt: effectiveAt.toISOString(),
      modules: options.community ? ["community"] : options.ai ? ["learning", "ai"] : ["learning"],
    },
  });
  expectStatus(plan, 201);
  const { data: { plan: planVersion } }: { data: { plan: { id: string } } } = await plan.json();
  expectStatus(await request.post(`${base}/platform/plans/${planVersion.id}/publish`, { headers: platformHeaders, data: {} }), 200);
  expectStatus(await request.post(`${base}/platform/tenants/${tenant.id}/subscription`, {
    headers: platformHeaders, data: { planVersionId: planVersion.id },
  }), 200);
  return { base, email, password, slug, name, course, headers, branchId: branch.id };
}

async function seedWorkspace(
  request: APIRequestContext,
  account = verifiedOwner,
  visibility: "tenant" | "private" = "tenant",
) {
  const { base, email, password, slug, name, course, headers } = await provisionWorkspace(request, account);
  const createdCourse = await request.post(`${base}/tenants/${slug}/learning/courses`, {
    headers,
    data: { title: course, objective: "Verify the live course catalogue", visibility },
  });
  expectStatus(createdCourse, 201);
  const { data: { course: { id: courseId } } }: { data: { course: { id: string } } } = await createdCourse.json();

  return { email, password, slug, name, course, courseId };
}

test("shows the workspace preview beside the live sign-in without demo credentials", async ({ page }) => {
  await page.goto("/auth/sign-in");
  const preview = page.getByRole("complementary", { name: /DexSkill workspace preview|Pratinjau ruang kerja DexSkill/i });
  await expect(preview).toBeVisible();
  await expect(page.getByRole("group", { name: /demo accounts|akun demo/i })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /verify your email|verifikasi email anda/i })).toHaveCount(0);
  await expect(page.getByRole("button", { name: /forgot password|lupa kata sandi/i })).toBeVisible();
  await expect(page.locator("#signin-email")).toHaveValue("");
  await expect(page.locator("#signin-password")).toHaveValue("");
  await expect(page.locator("[data-mode=live]")).toBeVisible();
});

test("redirects a signed-out lobby link to sign-in and returns after authentication", async ({ page, request }) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const title = `Return to lobby ${slug}`;
  const created = await request.post(`${base}/tenants/${slug}/live/sessions`, { headers, data: {
    title, timezone: "UTC",
    startAt: new Date(Date.now() + 3_600_000).toISOString(),
    endAt: new Date(Date.now() + 7_200_000).toISOString(),
  } });
  expectStatus(created, 201);
  const { data: { session: { id } } }: { data: { session: { id: string } } } = await created.json();
  const lobby = `/t/${slug}/live/sessions/${id}/lobby`;
  await page.goto(lobby);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === lobby);
  await expect(page.getByRole("heading", { name: title })).toHaveCount(0);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === lobby);
  await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Join session" })).toBeDisabled();

  await page.route("**/api/v1/auth/me", (route) => route.abort());
  await page.reload();
  await expect(page.getByRole("alert").filter({ hasText: "The API is unreachable" })).toBeVisible();
  await expect(page).toHaveURL((url) => url.pathname === lobby);
});

test("opens the access-status destinations with and without an active workspace", async ({ page, request }) => {
  const { email, password, slug, name } = await provisionWorkspace(request, verifiedOwner);
  const variants = [
    { reason: "no_access", title: "This workspace is not available to your account", cta: "Switch workspace", path: "/account/workspaces", destination: "Workspaces & invitations" },
    { reason: "module_disabled", title: "This module is not enabled for the workspace", cta: "View module catalog", path: `/t/${slug}/modules`, destination: "Modules" },
    { reason: "quota", title: "A plan limit was reached for this period", cta: "Review usage", path: `/t/${slug}/billing/usage`, destination: "Usage & add-ons" },
    { reason: "restricted", title: "Some actions are restricted while billing is unresolved", cta: "Open billing", path: `/t/${slug}/billing`, destination: "Subscription & SaaS invoices" },
    { reason: "suspended", title: "This workspace is suspended", cta: "Open billing", path: `/t/${slug}/billing`, destination: "Subscription & SaaS invoices" },
  ];
  const statusURL = (reason: string) => `/status/access?reason=${reason}`;
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));

  await page.setViewportSize({ width: 390, height: 844 });
  for (const { reason, title } of variants) {
    await page.goto(statusURL(reason));
    const panel = page.getByRole("region", { name: title });
    await expect(panel).toBeVisible();
    expect(await page.evaluate(() => {
      const root = document.documentElement;
      return root.scrollWidth <= root.clientWidth && root.scrollHeight <= root.clientHeight;
    })).toBe(true);
    await panel.getByRole("link", { name: "Switch workspace" }).press("Enter");
    await expect(page).toHaveURL(/\/auth\/sign-in\?returnTo=%2Faccount%2Fworkspaces$/);
    await expect(page.getByRole("heading", { name: "Sign in to your account" })).toBeVisible();
  }

  await page.goto(statusURL("no_access"));
  const panel = page.getByRole("region", { name: "This workspace is not available to your account" });
  await panel.getByText("Access details", { exact: true }).press("Enter");
  await expect(panel.getByText("No active membership", { exact: true })).toBeVisible();
  await panel.getByText("Access details", { exact: true }).press("Enter");
  await expect(panel.getByText("No active membership", { exact: true })).toBeHidden();
  await panel.locator('summary[aria-label^="Preview scenarios:"]').press("Enter");
  await panel.getByRole("link", { name: "Quota reached", exact: true }).press("Enter");
  await expect(page).toHaveURL(/\/status\/access\?reason=quota$/);
  await expect(page.getByRole("heading", { name: "A plan limit was reached for this period" })).toBeVisible();

  await page.goto(statusURL("no_access"));
  await panel.getByRole("link", { name: "Sign in with another account" }).press("Enter");
  await expect(page).toHaveURL(/\/auth\/sign-in$/);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: name }).getByRole("button", { name: /(?:open|go to) workspace/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${slug}/`));

  await page.setViewportSize({ width: 1440, height: 900 });
  for (const { reason, title, cta, path, destination } of variants) {
    await page.goto(statusURL(reason));
    const region = page.getByRole("region", { name: title });
    const action = region.getByRole("link", { name: cta });
    if (reason === "quota") {
      await region.getByText("Access details", { exact: true }).press("Enter");
      await expect(region.getByText("Current usage figures are not shown on this page.")).toBeVisible({ timeout: 5000 });
    }
    await expect(action).toHaveAttribute("href", path);
    await action.click();
    await expect(page).toHaveURL(path);
    await expect(page.getByRole("heading", { level: 1, name: destination, exact: true })).toBeVisible();
  }

  await page.setViewportSize({ width: 768, height: 1024 });
  for (const locale of ["en", "id"]) {
    const baseURL = new URL(page.url()).origin;
    await page.context().addCookies([{ name: "lms.locale", value: locale, url: baseURL }]);
    await page.goto("/");
    await expect(page.locator("html")).toHaveAttribute("lang", locale);
    await expect(page.locator('a[href^="/status/access"], a[href^="/status/recovery"], a[href^="/dev/gallery"]')).toHaveCount(0);
    if (locale === "id") {
      await page.goto(statusURL("quota"));
      await page.getByText("Detail akses", { exact: true }).press("Enter");
      await expect(page.getByText("Halaman ini tidak menampilkan angka penggunaan terkini.")).toBeVisible();
    }
  }
  await page.context().addCookies([{ name: "lms.locale", value: "en", url: new URL(page.url()).origin }]);
  await page.goto("/status/recovery?reason=offline");
  await expect(page.getByRole("heading", { name: "You are offline", exact: true })).toBeVisible();
  await page.goto("/dev/gallery");
  await expect(page.getByRole("heading", { name: "Shared component gallery", exact: true })).toBeVisible();
  expect(pageErrors).toEqual([]);
});

test("signs in through the Go API and opens the live workspace catalogue", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);

  const signInURL = /\/auth\/sign-in\?returnTo=%2Faccount%2Fworkspaces$/i;
  await page.goto("/account/workspaces");
  await expect(page).toHaveURL(signInURL);
  await expect(page.getByRole("heading", { name: /sign in to continue|masuk untuk melanjutkan/i })).toHaveCount(0);
  await expect(page.getByLabel("Simulated user identity")).toHaveCount(0);
  await expect(page.locator("#signin-email")).toHaveValue("");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill("incorrect-password");
  const continueButton = page.getByRole("button", { name: /^(continue|lanjutkan|lanjut)$/i });
  const denied = page.waitForResponse((response) => response.url().endsWith("/api/v1/auth/sign-in"));
  await continueButton.click();
  expect((await denied).status()).toBe(400);
  await expect(page.getByRole("region", { name: /^(authentication|autentikasi)$/i }).getByRole("alert")).toBeVisible();
  await expect(page).toHaveURL(signInURL);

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

  await page.goto(`/t/${workspace.slug}/organization/branches`);
  await page.getByRole("button", { name: "Add branch" }).click();
  await page.getByLabel("Branch name").fill("Browser test branch");
  await page.getByLabel("Short code").fill("BTEST");
  const created = page.waitForResponse((response) =>
    response.url().endsWith(`/api/v1/tenants/${workspace.slug}/branches`) && response.request().method() === "POST",
  );
  await page.getByRole("dialog").getByRole("button", { name: "Create branch" }).click();
  expect((await created).status()).toBe(201);
  await expect(page.getByRole("row").filter({ hasText: "Browser test branch" })).toBeVisible();
  const branch = page.getByRole("combobox", { name: "Branch", exact: true });
  await branch.click();
  const switchingBranch = page.waitForResponse((response) =>
    response.url().endsWith("/api/v1/account/workspace") && response.request().method() === "PATCH",
  );
  await page.getByRole("option", { name: "Browser test branch" }).click();
  expect((await switchingBranch).status()).toBe(200);
  await expect(branch).toHaveText("Browser test branch");
  await page.reload();
  await expect(page.getByRole("row").filter({ hasText: "Browser test branch" })).toBeVisible();
  await expect(branch).toHaveText("Browser test branch");
  await branch.click();
  await page.getByRole("option", { name: "All branches" }).click();
  await expect(branch).toHaveText("All branches");
});

test("switches verified workspaces and recovers from a failed switch without exposing another tenant", async ({ page, request }) => {
  test.skip(!hasCredentials(secondVerifiedOwner), secondVerifiedOwnerPrerequisite);
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  expect(requireCredentials(secondVerifiedOwner).email.toLowerCase(), "the outsider must be a distinct account")
    .not.toBe(requireCredentials(verifiedOwner).email.toLowerCase());
  const first = await seedWorkspace(request);
  const outsider = await seedWorkspace(request, secondVerifiedOwner);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, first.email, first.password);
  const secondSlug = `second-${randomUUID().slice(0, 8)}`;
  const secondName = `Second workspace ${secondSlug}`;
  expectStatus(await request.post(`${base}/tenants/provision`, {
    headers,
    data: { organizationName: secondName, slug: secondSlug, preset: "school", ownerEmail: first.email, branchName: "Main" },
  }), 201);

  const denied = await request.get(`${base}/tenants/${outsider.slug}/branches`, { headers });
  expect([403, 404]).toContain(denied.status());
  expect(await denied.text()).not.toContain(outsider.name);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(first.email);
  await page.locator("#signin-password").fill(first.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
  await page.getByRole("article").filter({ hasText: first.name }).getByRole("button", { name: /open workspace/i }).click();
  await expect(page.getByRole("row").filter({ hasText: first.course })).toBeVisible();

  await page.route("**/api/v1/account/workspace", async (route) => {
    if (route.request().method() === "PATCH") await route.abort();
    else await route.continue();
  });
  await page.goto(`/t/${secondSlug}/organization/branches`);
  await expect(page.getByRole("alert").filter({ hasText: "The API is unreachable" })).toBeVisible();
  await expect(page.getByText(first.course)).toHaveCount(0);
  await page.unroute("**/api/v1/account/workspace");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("heading", { name: "Branches & groups" })).toBeVisible();
  await expect(page.getByText(secondName).first()).toBeVisible();
  await expect(page.getByText(first.course)).toHaveCount(0);

  await page.getByLabel(`Switch workspace: ${secondName}`).click();
  await page.getByRole("button", { name: new RegExp(first.name) }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${first.slug}/learning/courses$`));
  await expect(page.getByRole("row").filter({ hasText: first.course })).toBeVisible();
  await expect(page.getByLabel(`Switch workspace: ${first.name}`)).toBeVisible();

  await page.goto(`/t/${outsider.slug}/organization/branches`);
  await expect(page.getByRole("heading", { name: "No workspace access" })).toBeVisible();
  await expect(page.getByText(outsider.name)).toHaveCount(0);
});

test("requires proof of invitation for an unverified account and shows the accepted membership", async ({ page, request }) => {
  const owner = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const suffix = randomUUID().slice(0, 8);
  const email = `invitee-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  const ownerHeaders = await signIn(request, base, owner.email, owner.password);
  const invite = await request.post(`${base}/tenants/${owner.slug}/invites`, {
    headers: ownerHeaders, data: { email, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data }: { data: { invitationId: string; token: string } } = await invite.json();
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email, password, displayName: "Invited learner" },
  }), 201);
  const headers = await signIn(request, base, email, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers, data: { invitationId: data.invitationId },
  }), 403);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers, data: { token: data.token },
  }), 200);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers, data: { token: data.token },
  }), 409);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
  await expect(page.getByRole("article").filter({ hasText: owner.name })).toBeVisible();
  await expect(page.getByText("No pending invitations. This list only shows invitations addressed to your verified email.")).toBeVisible();
});

test("saves course metadata without deleting the server draft outline", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const courseURL = `${base}/tenants/${workspace.slug}/learning/courses/${workspace.courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Original objective", locale: "en", visibility: "tenant",
    prerequisite: "Prior learning", completionRule: "Complete lessons",
    sections: [{ title: "Safety module", lessons: [{ title: "Welcome lesson", kind: "content", required: true,
      durationSeconds: 120, blocks: [{ kind: "paragraph", title: "Overview", body: "Important course content" }] }] }],
  } }), 200);
  const before: LearningCourseDTO = (await (await request.get(courseURL, { headers })).json()).data.course;
  const staleWrite = {
    title: "Stale editor title", objective: "Stale editor objective", locale: "en", visibility: "tenant",
    sections: [], expectedDraftRevision: before.draftRevision,
  };

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill(workspace.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learning/courses/${workspace.courseId}/builder`);
  await page.getByLabel("Course title").fill("Updated safety course");
  await page.getByLabel("Learning objective").fill("Updated objective");
  const saved = page.waitForResponse((response) => response.url() === `${courseURL}/draft` && response.request().method() === "PATCH");
  await page.getByRole("button", { name: "Save draft" }).click();
  expect((await saved).status()).toBe(200);
  await expect(page.getByText("Draft autosaved.")).toBeVisible();
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: staleWrite }), 409);
  const after: LearningCourseDTO = (await (await request.get(courseURL, { headers })).json()).data.course;
  expect(after).toMatchObject({ title: "Updated safety course", objective: "Updated objective", locale: "en",
    visibility: "tenant", prerequisite: "Prior learning", completionRule: "Complete lessons" });
  expect(after.sections).toEqual(before.sections);
  expect(after.draftRevision).toBe(before.draftRevision + 1);
  const matchingWrite = {
    title: after.title, objective: after.objective, locale: after.locale, visibility: after.visibility,
    prerequisite: after.prerequisite, completionRule: after.completionRule,
    expectedDraftRevision: after.draftRevision,
    sections: before.sections.map((section) => ({
      id: section.id, title: section.title,
      lessons: section.lessons.map(({ id, title, kind, durationSeconds, required, blocks }) => ({
        id, title, kind, durationSeconds, required,
        blocks: blocks.map(({ id, kind, title, body, required }) => ({ id, kind, title, body, required })),
      })),
    })),
  };
  const replaced = await request.put(`${courseURL}/draft`, { headers, data: matchingWrite });
  expectStatus(replaced, 200);
  expect((await replaced.json()).data.course).toMatchObject({
    draftRevision: after.draftRevision + 1,
    sections: before.sections,
  });

  const learnerEmail = `course-learner-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-course-learner";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: learnerEmail, password: learnerPassword, displayName: "Learner" } }), 201);
  const invited = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invited, 201);
  const invitationToken: string = (await invited.json()).data.token;
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learnerHeaders, data: { token: invitationToken } }), 200);
  expectStatus(await request.patch(`${courseURL}/draft`, { headers: learnerHeaders, data: { title: "Unauthorized", objective: "Unauthorized" } }), 403);
  expectStatus(await request.put(`${courseURL}/draft`, {
    headers: learnerHeaders,
    data: { ...matchingWrite, title: "Unauthorized", expectedDraftRevision: after.draftRevision + 1 },
  }), 403);
  expectStatus(await request.post(`${base}/tenants/${workspace.slug}/learning/courses`, {
    headers: learnerHeaders, data: { title: "Unauthorized course", objective: "" },
  }), 403);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers: learnerHeaders, data: { reason: "Unauthorized publish", confirm: true },
  }), 403);
  expect((await (await request.get(courseURL, { headers })).json()).data.course.title).toBe("Updated safety course");
  await page.reload();
  await expect(page.getByLabel("Course title")).toHaveValue("Updated safety course");
  await expect(page.getByText("Welcome lesson").first()).toBeVisible();
});

test("publishes a validated draft and preserves the immutable version after a later edit", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const courseURL = `${base}/tenants/${workspace.slug}/learning/courses/${workspace.courseId}`;
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill(workspace.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learning/courses/${workspace.courseId}/versions`);
  await page.getByLabel("Reason").fill("Initial publication");
  await page.getByLabel("I understand published versions cannot be edited").check();
  const rejected = page.waitForResponse((response) => response.url() === `${courseURL}/publish` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Publish version" }).click();
  expect((await rejected).status()).toBe(400);
  await expect(page.getByText("at least one section is required")).toBeVisible();

  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Publication objective", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 120, blocks: [{ kind: "paragraph", title: "Introduction", body: "Published material" }] }] }],
  } }), 200);
  await page.reload();
  await page.getByLabel("Reason").fill("Initial publication");
  await page.getByLabel("I understand published versions cannot be edited").check();
  const published = page.waitForResponse((response) => response.url() === `${courseURL}/publish` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Publish version" }).click();
  expect((await published).status()).toBe(200);
  await expect(page.getByText("Published v1.")).toBeVisible();
  await expect(page.getByText("v1 · Published")).toBeVisible();
  const versionsBefore = (await (await request.get(`${courseURL}/versions`, { headers })).json()).data.versions;
  expect(versionsBefore).toHaveLength(1);
  expectStatus(await request.patch(`${courseURL}/draft`, { headers, data: { title: "Edited after publish", objective: "Updated objective" } }), 200);
  const versionsAfter = (await (await request.get(`${courseURL}/versions`, { headers })).json()).data.versions;
  expect(versionsAfter[0].content).toEqual(versionsBefore[0].content);
  await page.reload();
  await expect(page.getByText("v1 · Published")).toBeVisible();
});

test("creates a course draft from the catalogue and opens its persisted builder", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const courseTitle = `New browser course ${randomUUID().slice(0, 8)}`;
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill(workspace.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.getByRole("button", { name: "New course" }).click();
  const dialog = page.getByRole("dialog", { name: "New course" });
  await dialog.getByRole("button", { name: "Create course" }).click();
  await expect(dialog.getByText("A title is required to create a course.")).toBeVisible();
  await dialog.getByLabel("Course title").fill("x");
  const rejected = page.waitForResponse((response) =>
    response.url() === `${base}/tenants/${workspace.slug}/learning/courses` && response.request().method() === "POST",
  );
  await dialog.getByRole("button", { name: "Create course" }).click();
  expect((await rejected).status()).toBe(400);
  await expect(dialog.getByRole("status")).toBeVisible();
  await dialog.getByLabel("Course title").fill(courseTitle);
  await dialog.getByLabel("Learning objective").fill("Learn through the live API");
  const created = page.waitForResponse((response) =>
    response.url() === `${base}/tenants/${workspace.slug}/learning/courses` && response.request().method() === "POST",
  );
  await dialog.getByRole("button", { name: "Create course" }).click();
  const response = await created;
  expect(response.status()).toBe(201);
  const { data: { course } }: { data: { course: { id: string; title: string; visibility: string; status: string } } } = await response.json();
  expect(course).toMatchObject({ title: courseTitle, visibility: "private", status: "draft" });
  await expect(page).toHaveURL(new RegExp(`/learning/courses/${course.id}/builder$`));
  await expect(page.getByLabel("Course title")).toHaveValue(courseTitle);
  await page.reload();
  await expect(page.getByLabel("Course title")).toHaveValue(courseTitle);
  const persisted = await request.get(`${base}/tenants/${workspace.slug}/learning/courses/${course.id}`, { headers });
  expectStatus(persisted, 200);
  expect((await persisted.json()).data.course.title).toBe(courseTitle);
});

test("edits an offering without shifting its timezone or changing its access", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const courseURL = `${base}/tenants/${workspace.slug}/learning/courses/${workspace.courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Learn safely", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 120, blocks: [{ kind: "paragraph", title: "Introduction", body: "Learning content" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, { headers, data: { reason: "Publish for offering", confirm: true } }), 200);
  const offeringsURL = `${base}/tenants/${workspace.slug}/learning/offerings`;
  const created = await request.post(offeringsURL, { headers, data: {
    courseId: workspace.courseId, mode: "cohort", cohort: "Jakarta cohort", startAt: "2029-01-10T17:00:00Z",
    endAt: "2029-01-11T03:00:00Z", timezone: "Asia/Jakarta", capacity: 30, enrollmentPolicy: "open", access: "open",
  } });
  expectStatus(created, 201);
  const id: string = (await created.json()).data.offering.id;

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill(workspace.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learning/offerings?id=${id}`);
  await expect(page.getByLabel("Starts")).toHaveValue("2029-01-11T00:00");
  await expect(page.getByLabel("Ends")).toHaveValue("2029-01-11T10:00");
  await page.getByLabel("Capacity").fill("35");
  const updated = page.waitForResponse((response) => response.url() === `${offeringsURL}/${id}` && response.request().method() === "PUT");
  await page.getByRole("button", { name: "Save offering" }).click();
  expect((await updated).status()).toBe(200);
  await expect(page.getByText(`Offering saved for ${workspace.course}.`)).toBeVisible();
  await expect(page.getByLabel("Capacity")).toHaveValue("35");
  const all = (await (await request.get(offeringsURL, { headers })).json()).data.offerings;
  expect(all.find((offering: { id: string }) => offering.id === id)).toMatchObject({
    startAt: "2029-01-10T17:00:00Z", endAt: "2029-01-11T03:00:00Z", timezone: "Asia/Jakarta", capacity: 35, access: "open",
  });
  await page.reload();
  await expect(page.getByLabel("Starts")).toHaveValue("2029-01-11T00:00");

  await page.goto(`/t/${workspace.slug}/learning/offerings`);
  await expect(page.getByLabel("Starts")).toHaveValue("");
  await expect(page.getByLabel("Capacity")).toHaveValue("");
  await page.getByRole("button", { name: "Save offering" }).click();
  await expect(page.getByText("Capacity is required.")).toBeVisible();
  await page.getByLabel("Cohort label").fill("Created cohort");
  await page.getByLabel("Capacity").fill("12");
  await page.getByLabel("Starts").fill("2029-03-04T00:00");
  await page.getByLabel("Ends").fill("2029-03-04T02:00");
  await page.getByLabel("Timezone").fill("Invalid/Zone");
  await page.getByRole("button", { name: "Save offering" }).click();
  await expect(page.getByText("The date, time or timezone is invalid, ambiguous, or does not exist.")).toBeVisible();
  await page.getByLabel("Timezone").fill("America/New_York");
  await page.getByLabel("Starts").fill("2030-11-03T01:30");
  await page.getByRole("button", { name: "Save offering" }).click();
  await expect(page.getByText("The date, time or timezone is invalid, ambiguous, or does not exist.")).toBeVisible();
  await page.getByLabel("Timezone").fill("Asia/Jakarta");
  await page.getByLabel("Starts").fill("2029-03-04T00:00");
  const posted = page.waitForResponse((response) => response.url() === offeringsURL && response.request().method() === "POST");
  await page.getByRole("button", { name: "Save offering" }).click();
  const postResponse = await posted;
  expect(postResponse.status()).toBe(201);
  const newOffering = (await postResponse.json()).data.offering;
  expect(newOffering).toMatchObject({ cohort: "Created cohort", capacity: 12, access: "invite",
    startAt: "2029-03-03T17:00:00Z", endAt: "2029-03-03T19:00:00Z" });
  await expect(page).toHaveURL(new RegExp(`id=${newOffering.id}$`));
  await expect(page.getByLabel("Cohort label")).toHaveValue("Created cohort");
  await expect(page.getByText(`Offering created for ${workspace.course}.`)).toBeVisible();

  const overlap = await request.post(offeringsURL, { headers, data: {
    courseId: workspace.courseId, mode: "cohort", cohort: "Clock change", startAt: "2030-11-03T06:30:00Z",
    endAt: "2030-11-03T08:00:00Z", timezone: "America/New_York", capacity: 5, enrollmentPolicy: "open", access: "open",
  } });
  expectStatus(overlap, 201);
  const overlapId: string = (await overlap.json()).data.offering.id;
  await page.goto(`/t/${workspace.slug}/learning/offerings?id=${overlapId}`);
  await expect(page.getByLabel("Starts")).toHaveValue("2030-11-03T01:30");
  await page.getByLabel("Capacity").fill("6");
  const overlapUpdate = page.waitForResponse((response) => response.url() === `${offeringsURL}/${overlapId}` && response.request().method() === "PUT");
  await page.getByRole("button", { name: "Save offering" }).click();
  expect((await overlapUpdate).status()).toBe(200);
  const overlapAfter = (await (await request.get(offeringsURL, { headers })).json()).data.offerings
    .find((offering: { id: string }) => offering.id === overlapId);
  expect(overlapAfter.startAt).toBe("2030-11-03T06:30:00Z");
});

test("edits an assignment without losing its rubric descriptions or deadline", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const assignmentsURL = `${base}/tenants/${workspace.slug}/learning/assignments`;
  const created = await request.post(assignmentsURL, { headers, data: {
    courseId: workspace.courseId, title: "Safety reflection", instructions: "Explain the safety steps", status: "open",
    dueAt: "2029-01-10T17:00:00Z", timezone: "Asia/Jakarta", latePolicy: "Explain late work", feedbackMode: "text",
    rubric: [
      { id: "clarity", criterion: "Clarity", weight: 50, levels: [{ label: "Good", descriptor: "Clear reasoning" }] },
      { id: "depth", criterion: "Depth", weight: 50, levels: [{ label: "Good", descriptor: "Detailed evidence" }] },
    ],
  } });
  expectStatus(created, 201);
  const assignmentId: string = (await created.json()).data.assignment.id;
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill(workspace.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learning/assignments?id=${assignmentId}`);
  await page.getByRole("textbox", { name: "Title", exact: true }).fill("Updated reflection");
  await page.getByLabel("Feedback mode").fill("detailed text");
  await page.getByLabel("Criterion").first().fill("Clear explanation");
  const saved = page.waitForResponse((response) => response.url() === `${assignmentsURL}/${assignmentId}` && response.request().method() === "PUT");
  await page.getByRole("button", { name: "Save assignment" }).click();
  expect((await saved).status()).toBe(200);
  await expect(page.getByText("Assignment Updated reflection saved.")).toBeVisible();
  const current = (await (await request.get(`${assignmentsURL}/${assignmentId}`, { headers })).json()).data.assignment;
  expect(current).toMatchObject({ title: "Updated reflection", feedbackMode: "detailed text", dueAt: "2029-01-10T17:00:00Z", timezone: "Asia/Jakarta" });
  expect(current.rubric).toEqual([
    { id: "clarity", criterion: "Clear explanation", weight: 50, levels: [{ label: "Good", descriptor: "Clear reasoning" }] },
    { id: "depth", criterion: "Depth", weight: 50, levels: [{ label: "Good", descriptor: "Detailed evidence" }] },
  ]);
  await page.reload();
  await expect(page.getByLabel("Feedback mode")).toHaveValue("detailed text");
  await expect(page.getByText("Good: Clear reasoning")).toBeVisible();
});

test("schedules a CBT session with a timezone-aware window", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const learning = `${base}/tenants/${workspace.slug}/learning`;
  const question = await request.post(`${learning}/questions`, { headers, data: {
    courseId: workspace.courseId, kind: "true_false", prompt: "Safety matters.", correctOptions: ["true"],
    points: 5, status: "approved", difficulty: "easy",
  } });
  expectStatus(question, 201);
  const questionId: string = (await question.json()).data.question.id;
  const pool = await request.post(`${learning}/pools`, { headers, data: {
    courseId: workspace.courseId, title: "Safety pool", description: "Approved question", questionIds: [questionId],
  } });
  expectStatus(pool, 201);
  const poolId: string = (await pool.json()).data.pool.id;

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill(workspace.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/exams/sessions`);
  await expect(page.getByLabel("Window starts")).toHaveValue("");
  await page.getByLabel("Title", { exact: false }).fill("Safety examination");
  await page.getByLabel("Course", { exact: false }).fill(workspace.course);
  await page.getByLabel("Window starts").fill("2029-01-11T00:00");
  await page.getByLabel("Window ends").fill("2029-01-11T02:00");
  await page.getByLabel("Timezone").fill("Asia/Jakarta");
  await page.getByLabel("Questions").fill("1");
  await page.getByLabel("Capacity").fill("10");
  const scheduled = page.waitForResponse((response) => response.url() === `${learning}/exam-sessions` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Schedule session" }).click();
  const response = await scheduled;
  expect(response.status()).toBe(201);
  expect((await response.json()).data.session).toMatchObject({ poolId, title: "Safety examination", timezone: "Asia/Jakarta",
    windowStart: "2029-01-10T17:00:00Z", windowEnd: "2029-01-10T19:00:00Z" });
  await expect(page.getByText("Session Safety examination scheduled.")).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Safety examination" })).toContainText("2029-01-11");
  await page.reload();
  await expect(page.getByRole("row").filter({ hasText: "Safety examination" })).toBeVisible();
});

test("limits concurrent enrollments and manages the waitlist on a full roster", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const courseURL = `${base}/tenants/${workspace.slug}/learning/courses/${workspace.courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Course objective", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 60, blocks: [{ kind: "paragraph", title: "Content", body: "Read this" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, { headers, data: { reason: "Publish course", confirm: true } }), 200);
  const offeringURL = `${base}/tenants/${workspace.slug}/learning/offerings`;
  const offering = await request.post(offeringURL, { headers, data: {
    courseId: workspace.courseId, mode: "self_paced", timezone: "UTC", capacity: 1, enrollmentPolicy: "open", access: "open",
  } });
  expectStatus(offering, 201);
  const id: string = (await offering.json()).data.offering.id;
  const rosterURL = `${offeringURL}/${id}/enrollments`;
  const competing = await Promise.all(["first@example.test", "second@example.test"].map((learnerEmail) =>
    request.post(rosterURL, { headers, data: { learnerEmail, action: "enroll" } }),
  ));
  expect(competing.map((response) => response.status()).sort()).toEqual([201, 409]);
  expect((await (await request.get(rosterURL, { headers })).json()).data.counts.enrolled).toBe(1);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(workspace.email);
  await page.locator("#signin-password").fill(workspace.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learning/offerings?id=${id}`);
  await page.getByRole("link", { name: "Open roster" }).click();
  await expect(page).toHaveURL(new RegExp(`/learning/offerings/${id}/enrollments$`));
  const submit = page.getByRole("button", { name: "Submit enrollment change" });
  await expect(submit).toBeDisabled();
  await page.getByLabel("Learner email").fill("waiting@example.test");
  await page.getByRole("combobox", { name: "Action" }).click();
  await page.getByRole("option", { name: "Waitlist" }).click();
  await expect(submit).toBeEnabled();
  const waitlisted = page.waitForResponse((response) => response.url() === rosterURL && response.request().method() === "POST");
  await submit.click();
  expect((await waitlisted).status()).toBe(201);
  await expect(page.getByText("Waitlisted recorded for waiting@example.test.")).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "waiting@example.test" })).toContainText("Waitlisted");
  const parallelWaitlist = await Promise.all(["waiting2@example.test", "waiting3@example.test"].map((learnerEmail) =>
    request.post(rosterURL, { headers, data: { learnerEmail, action: "waitlist" } }),
  ));
  expect(parallelWaitlist.map((response) => response.status())).toEqual([201, 201]);
  const positions = await Promise.all(parallelWaitlist.map(async (response) => (await response.json()).data.enrollment.waitlistPosition));
  expect(positions.sort()).toEqual([2, 3]);
  const learnerEmail = `roster-learner-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-roster-learner";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: learnerEmail, password: learnerPassword, displayName: "Roster learner" } }), 201);
  const invite = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invite, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learnerHeaders, data: { token: (await invite.json()).data.token } }), 200);
  expectStatus(await request.get(rosterURL, { headers: learnerHeaders }), 403);
  expectStatus(await request.post(rosterURL, { headers: learnerHeaders, data: { learnerEmail, action: "waitlist" } }), 201);
  await page.reload();
  await expect(page.getByRole("row").filter({ hasText: "waiting@example.test" })).toContainText("Waitlisted");
});

test("enrolls a learner and records lesson completion through the live player", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const headers = await signIn(request, base, workspace.email, workspace.password);
  const courseURL = `${base}/tenants/${workspace.slug}/learning/courses/${workspace.courseId}`;
  const draft = await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Learn safety", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Safety lesson", kind: "content", required: true,
      durationSeconds: 60, blocks: [{ kind: "paragraph", title: "Content", body: "Read the safety steps." }] },
      { title: "Optional quiz", kind: "quiz", required: false, durationSeconds: 0, blocks: [] }] }],
  } });
  expectStatus(draft, 200);
  const quizId: string = (await draft.json()).data.course.sections[0].lessons[1].id;
  expectStatus(await request.post(`${courseURL}/publish`, { headers, data: { reason: "Publish learning", confirm: true } }), 200);
  const offering = await request.post(`${base}/tenants/${workspace.slug}/learning/offerings`, { headers, data: {
    courseId: workspace.courseId, mode: "self_paced", timezone: "UTC", capacity: 10, enrollmentPolicy: "open", access: "open",
  } });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;
  const email = `learning-${randomUUID().slice(0, 8)}@example.test`;
  const password = "test-password-learning";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email, password, displayName: "Learner" } }), 201);
  const invite = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers, data: { email, role: "learner" } });
  expectStatus(invite, 201);
  const learner = await signIn(request, base, email, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invite.json()).data.token } }), 200);
  const offeringURL = `${base}/tenants/${workspace.slug}/learning/offerings/${offeringId}`;
  expectStatus(await request.get(`${offeringURL}/player`, { headers: learner }), 404);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learn/courses`);
  await page.getByRole("listitem").filter({ hasText: workspace.course }).getByRole("link", { name: "View offering" }).click();
  const enrolled = page.waitForResponse((response) => response.url() === `${offeringURL}/enrollments` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Enroll", exact: true }).click();
  expect((await enrolled).status()).toBe(201);
  expectStatus(await request.post(`${offeringURL}/progress`, { headers: learner, data: { lessonId: quizId, seconds: 0, complete: true } }), 403);
  await expect(page.getByText("Enrolled recorded for your account.")).toBeVisible();
  // Republish a different draft after enrollment. The original offering must
  // retain both its published metadata and the lessons it was created with.
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: "Revised course", objective: "Revised objective", visibility: "tenant",
    sections: [{ title: "Revised module", lessons: [{ title: "Revised lesson", kind: "content", required: true,
      durationSeconds: 60, blocks: [{ kind: "paragraph", title: "Revised content", body: "New published content." }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, { headers, data: { reason: "Publish revised learning", confirm: true } }), 200);
  await page.getByRole("link", { name: "Open course" }).click();
  await expect(page.getByRole("heading", { name: "Safety lesson" })).toBeVisible();
  await expect(page.getByText("Read the safety steps.")).toBeVisible();
  await expect(page.getByText("New published content.")).toHaveCount(0);
  const progress = page.waitForResponse((response) => response.url() === `${offeringURL}/progress` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Mark lesson complete" }).click();
  expect((await progress).status()).toBe(200);
  await expect(page.getByText("Lesson completion saved.")).toBeVisible();
  await expect(page.getByRole("progressbar")).toHaveJSProperty("value", 100);
  await page.reload();
  await expect(page.getByRole("progressbar")).toHaveJSProperty("value", 100);
  await page.goto(`/t/${workspace.slug}/learn/progress`);
  await expect(page.getByText("Lessons complete", { exact: true })).toBeVisible();
  await expect(page.getByText("Eligibility not verified")).toBeVisible();
});

test("runs a free course to persisted completion and verifies offering-backed lobby consent", async ({ page, request }, testInfo) => {
  const workspace = await provisionWorkspace(request, verifiedOwner);
  const { base, slug, course, headers, branchId } = workspace;
  const learningURL = `${base}/tenants/${slug}/learning`;
  const email = `free-course-${randomUUID().slice(0, 8)}@example.test`;
  const password = "test-password-free-course";
  // API setup is limited to account and workspace membership, not learning data.
  expectStatus(await request.post(`${base}/auth/register`, { data: { email, password, displayName: "Free Course Learner" } }), 201);
  const invite = await request.post(`${base}/tenants/${slug}/invites`, { headers, data: { email, role: "learner" } });
  expectStatus(invite, 201);
  const learner = await signIn(request, base, email, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invite.json()).data.token } }), 200);

  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  const signInThroughUI = async (email: string, password: string) => {
    await page.goto("/auth/sign-in");
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  };
  const mutate = async (url: string, method: string, button: ReturnType<typeof page.getByRole>, status: number) => {
    const responsePromise = page.waitForResponse((response) => response.url() === url && response.request().method() === method);
    await button.click();
    const response = await responsePromise;
    expect(response.status(), `${method} ${url}`).toBe(status);
    return (await response.json()).data;
  };
  const choose = async (name: string, option: string) => {
    await page.getByRole("combobox", { name, exact: true }).press("Enter");
    await page.getByRole("option", { name: option, exact: true }).click();
  };

  await signInThroughUI(workspace.email, workspace.password);
  await page.goto(`/t/${slug}/learning/courses`);
  await page.getByRole("button", { name: "New course" }).click();
  const dialog = page.getByRole("dialog", { name: "New course" });
  await dialog.getByLabel("Course title").fill(course);
  await dialog.getByLabel("Learning objective").fill("Learn how to check the work area before a shift.");
  const { course: created }: { course: LearningCourseDTO } = await mutate(`${learningURL}/courses`, "POST", dialog.getByRole("button", { name: "Create course" }), 201);
  expect(created.visibility).toBe("private");
  const courseURL = `${learningURL}/courses/${created.id}`;
  const lesson = "Check your work area";
  const text = "Clear the walkway and report any damaged equipment.";

  await page.setViewportSize({ width: 390, height: 844 });
  const visibility = page.getByRole("combobox", { name: "Course visibility" });
  await visibility.press("Enter");
  await visibility.press("Escape");
  await expect(visibility).toBeFocused();
  await visibility.press("Enter");
  await visibility.press("ArrowDown");
  await visibility.press("Enter");
  await expect(visibility).toHaveText("Workspace members");
  await page.getByLabel("Section title").fill("Before the shift");
  await page.getByLabel("Lesson title").fill(lesson);
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page.getByText("Choose a section or give it a title, then enter the lesson title and text.")).toBeVisible();
  await expect(page.getByLabel("Lesson title")).toHaveValue(lesson);
  await page.getByLabel("Lesson text").fill(text);
  const { course: saved }: { course: LearningCourseDTO } = await mutate(`${courseURL}/draft`, "PUT", page.getByRole("button", { name: "Save draft" }), 200);
  expect(saved).toMatchObject({ visibility: "tenant", sections: [{ lessons: [{ title: lesson, blocks: [{ body: text }] }] }] });
  await page.reload();
  await expect(page.getByText(text, { exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("builder-mobile.png"), fullPage: true });
  await page.setViewportSize({ width: 1440, height: 900 });

  await page.getByRole("link", { name: "Versions", exact: true }).click();
  await page.getByLabel("Reason").fill("Publish the safety lesson");
  await page.getByLabel("I understand published versions cannot be edited").check();
  const { version }: { version: { id: string } } = await mutate(`${courseURL}/publish`, "POST", page.getByRole("button", { name: "Publish version" }), 200);
  await expect(page.getByText("v1 · Published")).toBeVisible();

  await page.goto(`/t/${slug}/learning/offerings`);
  await choose("Course", course);
  await choose("Mode", "Self-paced");
  await expect(page.getByRole("combobox", { name: "Offering access" })).toHaveText("Invitation only");
  await page.setViewportSize({ width: 390, height: 844 });
  await choose("Offering access", "Free for eligible learners");
  await page.getByLabel("Capacity").fill("10");
  await choose("Enrollment policy", "Open enrollment");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  const { offering } = await mutate(`${learningURL}/offerings`, "POST", page.getByRole("button", { name: "Save offering" }), 201);
  expect(offering).toMatchObject({ courseId: created.id, mode: "self_paced", access: "open", enrollmentPolicy: "open" });
  await expect(page).toHaveURL(new RegExp(`id=${offering.id}$`));
  await expect(page.getByRole("combobox", { name: "Offering access" })).toHaveText("Free for eligible learners");
  await page.screenshot({ path: testInfo.outputPath("offering-mobile.png"), fullPage: true });
  await page.setViewportSize({ width: 1440, height: 900 });

  const liveURL = `${base}/tenants/${slug}/live/sessions`;
  const liveTitle = `Consent verification ${slug}`;
  // The UI has no live scheduling form; seed only the session, not enrollment or consent.
  const schedule = {
    offeringId: offering.id, title: liveTitle, timezone: "UTC",
    startAt: new Date(Date.now() + 3_600_000).toISOString(),
    endAt: new Date(Date.now() + 7_200_000).toISOString(),
  };
  const scheduled = await request.post(liveURL, { headers, data: schedule });
  expectStatus(scheduled, 201);
  const { data: { session: { id: liveId } } }: { data: { session: { id: string } } } = await scheduled.json();
  const branched = await request.post(liveURL, { headers, data: { ...schedule, branchId, title: `${liveTitle} (branch)` } });
  expectStatus(branched, 201);
  const { data: { session: { id: branchedId } } }: { data: { session: { id: string } } } = await branched.json();
  const lobby = `/t/${slug}/live/sessions/${liveId}/lobby`;
  const consentURL = `${liveURL}/${liveId}/consent`;
  const grant = { kind: "participation", granted: true };
  expectStatus(await request.post(consentURL, { headers: learner, data: grant }), 403);
  expectStatus(await request.post(consentURL, { headers, data: grant }), 403);

  await page.goto(`/t/${slug}/learning/courses/${created.id}/builder`);
  await expect(page.getByRole("combobox", { name: "Lesson section", exact: true })).toHaveText("Before the shift");
  await page.getByLabel("Lesson title").fill("Review the safety checklist");
  await page.getByLabel("Lesson text").fill("This text is part of the working draft only.");
  const { course: changed }: { course: LearningCourseDTO } = await mutate(`${courseURL}/draft`, "PUT", page.getByRole("button", { name: "Save draft" }), 200);
  const originalSection = saved.sections[0];
  if (!originalSection) throw new Error("The first draft save did not return its section.");
  expect(changed.sections).toEqual([{ ...originalSection, lessons: [
    ...originalSection.lessons,
    expect.objectContaining({ title: "Review the safety checklist" }),
  ] }]);
  expect(changed.currentVersionId).toBe(version.id);
  await expect(page.getByText("Draft saved.")).toBeVisible();

  // Single-process Chromium cannot open a second context reliably on this host.
  await page.context().clearCookies();
  await page.evaluate(() => { localStorage.clear(); sessionStorage.clear(); });
  await signInThroughUI(email, password);
  await page.goto(lobby);
  await expect(page.getByRole("heading", { name: liveTitle })).toBeVisible();
  await expect(page.getByRole("button", { name: "Save participation consent" })).toHaveCount(0);
  await expect(page.getByText("This session is not accepting participation consent changes from your account.")).toBeVisible();
  await page.goto(`/t/${slug}/learn/courses`);
  await page.getByRole("listitem").filter({ hasText: course }).getByRole("link", { name: "View offering" }).click();
  const offeringURL = `${learningURL}/offerings/${offering.id}`;
  await mutate(`${offeringURL}/enrollments`, "POST", page.getByRole("button", { name: "Enroll", exact: true }), 201);
  await page.getByRole("link", { name: "Open course" }).click();
  await expect(page.getByRole("heading", { name: lesson })).toBeVisible();
  await expect(page.getByText(text, { exact: true })).toBeVisible();
  await expect(page.getByText("Review the safety checklist")).toHaveCount(0);
  await mutate(`${offeringURL}/progress`, "POST", page.getByRole("button", { name: "Mark lesson complete" }), 200);
  await expect(page.getByRole("progressbar")).toHaveJSProperty("value", 100);
  await page.reload();
  await expect(page.getByRole("progressbar")).toHaveJSProperty("value", 100);

  expectStatus(await request.post(`${liveURL}/${branchedId}/consent`, { headers: learner, data: grant }), 403);
  await page.goto(`/t/${slug}/live/sessions/${branchedId}/lobby`);
  await expect(page.getByText("This session is not accepting participation consent changes from your account.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save participation consent" })).toHaveCount(0);

  const liveWrites: string[] = [];
  page.on("request", (req) => {
    if (req.url().startsWith(`${liveURL}/`) && !["GET", "OPTIONS"].includes(req.method())) liveWrites.push(req.url());
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(lobby);
  const saveConsent = page.getByRole("button", { name: "Save participation consent" });
  const withdrawConsent = page.getByRole("button", { name: "Withdraw participation consent" });
  const join = page.getByRole("button", { name: "Join session" });
  await expect(saveConsent).toBeEnabled();
  await page.route(consentURL, (route) => route.abort(), { times: 1 });
  await saveConsent.press("Enter");
  await expect(page.getByText("Consent not confirmed")).toBeVisible();
  await expect(saveConsent).toBeDisabled();
  await expect(page.getByText("Participation consent is not saved.")).toBeVisible();
  await page.getByRole("button", { name: "Check consent status" }).click();
  await expect(page.getByText("Consent not confirmed")).toHaveCount(0);
  const { granted: consentGranted }: { granted: boolean } = await mutate(consentURL, "POST", saveConsent, 200);
  expect(consentGranted).toBe(true);
  await expect(join).toBeDisabled();
  for (const action of ["join-token", "replay"]) {
    expectStatus(await request.post(`${liveURL}/${liveId}/${action}`, { headers: learner }), 503);
  }
  await page.reload();
  await expect(withdrawConsent).toBeEnabled();
  await expect(page.getByText("Participation consent is saved.")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.getByText("Persetujuan partisipasi tersimpan.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Cabut persetujuan partisipasi" })).toBeEnabled();
  await page.screenshot({ path: testInfo.outputPath("consent-mobile-id.png"), fullPage: true });
  await page.context().clearCookies({ name: "lms.locale" });
  await page.reload();
  const { granted: withdrawn }: { granted: boolean } = await mutate(consentURL, "POST", withdrawConsent, 200);
  expect(withdrawn).toBe(false);
  await page.reload();
  await expect(saveConsent).toBeEnabled();
  await expect(page.getByText("Participation consent is not saved.")).toBeVisible();
  await expect(join).toBeDisabled();
  expect(liveWrites).toEqual([consentURL, consentURL, consentURL]);
  expect(pageErrors).toEqual([]);
});

test("shows Go-backed live session metadata without opening a media room", async ({ page, request }) => {
  const { base, email, password, slug, name, headers } = await provisionWorkspace(request, verifiedOwner);
  const route = `/t/${slug}/live/sessions`;
  const api = `${base}/tenants/${slug}/live/sessions`;
  const pageErrors: string[] = [];
  const liveWrites: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  page.on("request", (req) => {
    if ((req.url() === api || req.url().startsWith(`${api}/`)) && !["GET", "OPTIONS"].includes(req.method())) {
      liveWrites.push(req.method());
    }
  });

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(route);
  await expect(page.getByText("No live sessions in this scope", { exact: true })).toBeVisible();

  // LV-01 has no schedule form yet; create the session only as a read-flow fixture.
  const title = `Live workshop ${slug}`;
  const created = await request.post(api, { headers, data: {
    title,
    timezone: "UTC",
    startAt: new Date(Date.now() + 3_600_000).toISOString(),
    endAt: new Date(Date.now() + 7_200_000).toISOString(),
    capacity: 0,
  } });
  expectStatus(created, 201);
  const { data: { session } }: { data: { session: { id: string; state: string; capacity: number; joinedCount: number } } } = await created.json();
  expect(session).toMatchObject({ state: "scheduled", capacity: 0, joinedCount: 0 });
  await page.reload();
  const sessionRow = page.getByRole("row").filter({ hasText: title });
  await expect(sessionRow).toContainText("Scheduled");
  await expect(page.getByRole("columnheader", { name: "Joined / capacity" })).toBeVisible();
  await expect(sessionRow).toContainText("0 / Unlimited");
  await sessionRow.getByRole("link", { name: title }).press("Enter");
  await expect(page).toHaveURL(new RegExp(`id=${session.id}$`));
  await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
  await expect(page.locator("dd").getByText("0 / Unlimited", { exact: true })).toBeVisible();

  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.getByRole("columnheader", { name: "Bergabung / kapasitas" })).toBeVisible();
  await expect(sessionRow).toContainText("0 / Tanpa batas");
  await expect(page.locator("dd").getByText("0 / Tanpa batas", { exact: true })).toBeVisible();
  await page.context().clearCookies({ name: "lms.locale" });

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`${route}/${session.id}/lobby`);
  await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Join session" })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  const missingId = randomUUID();
  const missingResponse = page.waitForResponse((response) => response.url() === `${api}/${missingId}`);
  await page.goto(`${route}/${missingId}/lobby`);
  expectStatus(await missingResponse, 404);
  await expect(page.getByText("live session not found", { exact: false })).toBeVisible();
  await expect(page.getByRole("heading", { name: title, exact: true })).toHaveCount(0);
  expect(liveWrites).toEqual([]);
  expect(pageErrors).toEqual([]);
});

test("reviews Go-backed attendance without treating missing metrics as zero", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers, branchId } = await provisionWorkspace(request, verifiedOwner);
  const api = `${base}/tenants/${slug}/live/sessions`;
  const title = `Attendance review ${slug}`;
  const created = await request.post(api, { headers, data: {
    title, timezone: "Asia/Jakarta",
    startAt: new Date(Date.now() + 3_600_000).toISOString(),
    endAt: new Date(Date.now() + 7_200_000).toISOString(),
  } });
  expectStatus(created, 201);
  const { data: { session: { id } } }: { data: { session: { id: string } } } = await created.json();
  const attendanceURL = `${api}/${id}/attendance`;
  const review = `/t/${slug}/live/sessions/${id}/review`;
  const writes: string[] = [];
  const pageErrors: string[] = [];
  page.on("request", (req) => {
    if ((req.url() === api || req.url().startsWith(`${api}/`)) && !["GET", "HEAD", "OPTIONS"].includes(req.method())) {
      writes.push(req.method());
    }
  });
  page.on("pageerror", (error) => pageErrors.push(error.message));

  await page.goto(review);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === review);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  let releaseAttendance!: () => void;
  const attendanceGate = new Promise<void>((resolve) => { releaseAttendance = resolve; });
  await page.route(attendanceURL, async (route) => {
    await attendanceGate;
    await route.continue();
  }, { times: 1 });
  const emptySnapshot = page.waitForResponse((response) => response.url() === attendanceURL);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  try {
    await expect(page.getByText("Loading attendance", { exact: true })).toBeAttached();
    await expect(page.getByText("Not reported", { exact: true })).toHaveCount(0);
  } finally {
    releaseAttendance();
  }
  const empty = await emptySnapshot;
  expectStatus(empty, 200);
  expect((await empty.json()).data).toMatchObject({ participants: [], events: [], minutes: [], joinedCount: 0 });
  expectStatus(await request.get(`${api}/${randomUUID()}/attendance`, { headers }), 404);
  await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Breadcrumb" }).getByText("Live review", { exact: true })).toBeVisible();
  await expect(page.getByText("Currently joined", { exact: true })).toBeVisible();
  await expect(page.getByText("Not reported", { exact: true })).toHaveCount(2);
  await expect(page.getByRole("heading", { name: "No attendance records" })).toBeVisible();
  await expect(page.getByText("No attendance or moderation events are recorded yet.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Record correction" })).toBeDisabled();
  await expect(page.locator("#attendance-reason")).toHaveCount(0);

  await page.route(attendanceURL, (route) => route.abort());
  await page.reload();
  const retry = page.getByRole("button", { name: "Try again" });
  await expect(retry).toBeVisible();
  await expect(page.getByText("Not reported", { exact: true })).toHaveCount(0);
  await page.unroute(attendanceURL);
  await retry.press("Enter");
  await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
  const missingId = randomUUID();
  const missingResponse = page.waitForResponse((response) => response.url() === `${api}/${missingId}/attendance`);
  await page.goto(`/t/${slug}/live/sessions/${missingId}/review`);
  expectStatus(await missingResponse, 404);
  await expect(page.getByRole("heading", { name: "This item is no longer available" })).toBeVisible();

  const reason = "Restrict chat while reviewing workshop policy";
  const learnerEmail = `review-learner-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-review-learner";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: learnerEmail, password: learnerPassword, displayName: "Review Learner" } }), 201);
  const invited = await request.post(`${base}/tenants/${slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invited, 201);
  const learner = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invited.json()).data.token } }), 200);
  const profile = await request.get(`${base}/auth/me`, { headers: learner });
  expectStatus(profile, 200);
  const { data: { user: { id: targetUserId } } } = await profile.json();
  expectStatus(await request.post(`${api}/${id}/moderation`, { headers, data: { action: "mute", targetUserId, reason } }), 201);
  const denied = await request.get(attendanceURL, { headers: learner });
  expectStatus(denied, 403);
  expect(await denied.text()).not.toContain(reason);
  const learnerDetail = await request.get(`${api}/${id}`, { headers: learner });
  expectStatus(learnerDetail, 200);
  expect((await learnerDetail.json()).data).toMatchObject({ participants: [], attendance: [], moderation: [], recording: null });

  const branchTitle = `Branch review access ${slug}`;
  const branchSession = await request.post(api, { headers, data: {
    title: branchTitle, branchId, timezone: "UTC",
    startAt: new Date(Date.now() + 3_600_000).toISOString(),
    endAt: new Date(Date.now() + 7_200_000).toISOString(),
  } });
  expectStatus(branchSession, 201);
  const { data: { session: { id: branchSessionId } } } = await branchSession.json();
  const branchURL = `${api}/${branchSessionId}`;
  expectStatus(await request.post(`${branchURL}/moderation`, { headers, data: { action: "chat_disable", reason } }), 201);
  expectStatus(await request.get(`${branchURL}/attendance`, { headers }), 200);

  const fixtureDb = process.env.PW_ATTENDANCE_FIXTURE_DB;
  if (fixtureDb) {
    if (!/^dexotic_free_course_[a-z0-9_]+$/.test(fixtureDb)) throw new Error("Use only the disposable free-course database for attendance fixtures.");
    // Historical records exercise the real read model without enabling a room.
    const seeded = execFileSync("psql", ["-XAtq", "-h", "/tmp", "-d", fixtureDb, "-v", "ON_ERROR_STOP=1", "-v", `session_id=${id}`, "-v", `learner_email=${learnerEmail}`], {
      encoding: "utf8",
      input: `
        WITH participant AS (
          INSERT INTO live_participants (id, tenant_id, session_id, user_id, state, joined_at, left_at)
          SELECT gen_random_uuid(), s.tenant_id, s.id, u.id, 'left', '2026-12-01 09:00:00+00', '2026-12-01 09:02:00+00'
          FROM live_sessions s JOIN users u ON u.email = :'learner_email'
          WHERE s.id = :'session_id'
          RETURNING id, tenant_id, session_id, user_id
        ), events AS (
          INSERT INTO live_attendance_events (id, tenant_id, session_id, participant_id, user_id, kind, minute_bucket, occurred_at)
          SELECT gen_random_uuid(), p.tenant_id, p.session_id, p.id, p.user_id, e.kind, e.bucket, e.bucket
          FROM participant p CROSS JOIN (VALUES
            ('join', '2026-12-01 09:00:00+00'::timestamptz), ('heartbeat', '2026-12-01 09:00:00+00'),
            ('reconnect', '2026-12-01 09:01:00+00'), ('heartbeat', '2026-12-01 09:02:00+00'),
            ('leave', '2026-12-01 09:03:00+00')
          ) AS e(kind, bucket)
          RETURNING id
        ) SELECT count(*) FROM events;
      `,
    });
    expect(seeded.trim()).toBe("5");
  } else {
    testInfo.annotations.push({ type: "NOT_RUN", description: "Historical presence fixture requires PW_ATTENDANCE_FIXTURE_DB." });
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/t/${slug}/live/sessions?id=${branchSessionId}`);
  await page.getByRole("link", { name: "Review attendance", exact: true }).click();
  await expect(page).toHaveURL(`/t/${slug}/live/sessions/${branchSessionId}/review`);
  await expect(page.getByText("Session branch: Main", { exact: true })).toBeVisible();
  await page.goto(`/t/${slug}/live/sessions?id=${id}`);
  await page.getByRole("link", { name: "Review attendance", exact: true }).click();
  await expect(page).toHaveURL(review);
  await expect(page.getByRole("heading", { name: title, exact: true })).toBeVisible();
  await expect(page.getByText(`Target: ${targetUserId}`, { exact: true })).toBeVisible();
  if (fixtureDb) {
    await expect(page.getByText("3 min", { exact: true })).toBeVisible();
    await expect(page.getByText("Joined: 1 Dec 2026, 16:00", { exact: true })).toBeVisible();
    const history = page.getByRole("list").filter({ has: page.getByText(`Target: ${targetUserId}`, { exact: true }) });
    await expect(history.getByRole("listitem").first()).toContainText("Mute");
    await expect(history.getByRole("listitem").nth(1)).toContainText("Leave");
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("attendance-review-mobile-en.png"), fullPage: true });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  const reloaded = page.waitForResponse((response) => response.url() === attendanceURL);
  await page.reload();
  const populated = await reloaded;
  expectStatus(populated, 200);
  if (fixtureDb) {
    const snapshot = (await populated.json()).data;
    expect(snapshot.participants).toHaveLength(1);
    expect(snapshot.participants[0]).toMatchObject({ state: "left" });
    expect(snapshot.events).toHaveLength(5);
    expect(snapshot.minutes).toEqual([{ userId: snapshot.participants[0].userId, minutes: 3 }]);
    expect(snapshot.joinedCount).toBe(0);
    await expect(page.getByText("3 mnt", { exact: true })).toBeVisible();
    await expect(page.getByText(/^Bergabung:.*1 Des 2026.*16[.:]00$/)).toBeVisible();
    await expect(page.getByText("Sinyal kehadiran", { exact: true }).first()).toBeVisible();
    expect((await (await request.get(attendanceURL, { headers })).json()).data).toEqual(snapshot);
  }
  await expect(page.getByText(reason, { exact: false })).toBeVisible();
  await expect(page.getByText("Tidak dilaporkan", { exact: true })).toHaveCount(2);
  await expect(page.getByRole("button", { name: "Simpan koreksi" })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("attendance-review-mobile-id.png"), fullPage: true });

  const branchReview = `/t/${slug}/live/sessions/${branchSessionId}/review`;
  const staffWrites: string[] = [];
  page.on("request", (req) => {
    if (req.url().startsWith(`${base}/`) && !["GET", "HEAD", "OPTIONS"].includes(req.method())) staffWrites.push(req.method());
  });
  for (const role of ["branch_admin", "instructor"] as const) {
    await test.step(`denies direct attendance review to ${role}`, async () => {
      const staffEmail = `review-${role}-${randomUUID().slice(0, 8)}@example.test`;
      const staffPassword = "test-password-review-staff";
      expectStatus(await request.post(`${base}/auth/register`, { data: { email: staffEmail, password: staffPassword, displayName: role } }), 201);
      const invitation = await request.post(`${base}/tenants/${slug}/invites`, { headers, data: { email: staffEmail, role } });
      expectStatus(invitation, 201);
      const staff = await signIn(request, base, staffEmail, staffPassword);
      const accepted = await request.post(`${base}/tenant-invitations/accept`, { headers: staff, data: { token: (await invitation.json()).data.token } });
      expectStatus(accepted, 200);
      const { data: { tenantId, role: acceptedRole } }: { data: { tenantId: string; role: string } } = await accepted.json();
      expect(acceptedRole).toBe(role);
      expectStatus(await request.get(`${branchURL}/attendance`, { headers: staff }), 403);
      const detail = await request.get(branchURL, { headers: staff });
      expectStatus(detail, 200);
      expect((await detail.json()).data).toMatchObject({ participants: [], attendance: [], moderation: [], recording: null });

      // Use the real staff session in the same page; single-process Chrome cannot reliably open another context.
      const workspace = `${base}/account/workspace`;
      expectStatus(await request.patch(workspace, {
        headers: staff, data: { tenantId, branchId, mode: role === "branch_admin" ? "manage" : "teach" },
      }), 200);
      await page.context().clearCookies({ name: "lms.locale" });
      await page.evaluate((token) => localStorage.setItem("lms.session.token", token), staff.Authorization.slice("Bearer ".length));
      const denied = page.waitForResponse((response) => response.url() === `${branchURL}/attendance` && response.request().method() === "GET");
      await page.goto(branchReview);
      expectStatus(await denied, 403);
      await expect(page).toHaveURL(branchReview);
      await expect(page.getByRole("alert").getByRole("heading", { name: "You do not have access to this area" })).toBeVisible();
      await expect(page.getByText(branchTitle, { exact: true })).toHaveCount(0);
      await expect(page.getByText(reason, { exact: false })).toHaveCount(0);
      await expect(page.getByRole("button", { name: "Record correction" })).toHaveCount(0);
    });
  }
  expect(writes).toEqual([]);
  expect(staffWrites).toEqual([]);
  expect(pageErrors).toEqual([]);
});

test("denies live session metadata to a non-member", async ({ page, request }) => {
  test.skip(!hasCredentials(secondVerifiedOwner), secondVerifiedOwnerPrerequisite);
  const { base, email, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const outsider = requireCredentials(secondVerifiedOwner);
  expect(outsider.email.toLowerCase()).not.toBe(email.toLowerCase());
  const api = `${base}/tenants/${slug}/live/sessions`;
  // Read-flow fixture only: the session manager has no scheduling form.
  const title = `Restricted workshop ${slug}`;
  const created = await request.post(api, { headers, data: {
    title,
    timezone: "UTC",
    startAt: new Date(Date.now() + 3_600_000).toISOString(),
    endAt: new Date(Date.now() + 7_200_000).toISOString(),
  } });
  expectStatus(created, 201);
  const { data: { session: { id } } }: { data: { session: { id: string } } } = await created.json();
  const outsiderHeaders = await signIn(request, base, outsider.email, outsider.password);
  const consentDenied = await request.post(`${api}/${id}/consent`, { headers: outsiderHeaders, data: { kind: "participation", granted: true } });
  expect([403, 404]).toContain(consentDenied.status());
  for (const url of [api, `${api}/${id}`, `${api}/${id}/attendance`]) {
    const denied = await request.get(url, { headers: outsiderHeaders });
    expect([403, 404]).toContain(denied.status());
    expect(await denied.text()).not.toContain(title);
  }

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(outsider.email);
  await page.locator("#signin-password").fill(outsider.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
  const liveRequests: string[] = [];
  const writes: string[] = [];
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  page.on("request", (req) => {
    if (req.url() === api || req.url().startsWith(`${api}/`)) liveRequests.push(req.method());
    if (req.url().startsWith(`${base}/`) && !["GET", "HEAD", "OPTIONS"].includes(req.method())) writes.push(req.method());
  });
  for (const screen of ["lobby", "review"] as const) {
    const path = `/t/${slug}/live/sessions/${id}/${screen}`;
    await page.goto(path);
    await expect(page).toHaveURL(path);
    await expect(page.getByRole("heading", { name: "No workspace access" })).toBeVisible();
    await expect(page.getByText(title, { exact: true })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Record correction" })).toHaveCount(0);
  }
  expect(liveRequests).toEqual([]);
  expect(writes).toEqual([]);
  expect(pageErrors).toEqual([]);
});

test("saves only AI retention and preserves policy changes made in another session", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, { ai: true });
  const policyURL = `${base}/tenants/${slug}/ai/policy`;
  const settings = `/t/${slug}/ai/settings`;
  const patchBodies: unknown[] = [];
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  page.on("request", (outgoing) => {
    if (outgoing.url() === policyURL && ["PATCH", "PUT"].includes(outgoing.method())) {
      patchBodies.push({ method: outgoing.method(), body: outgoing.postDataJSON() });
    }
  });

  await page.goto(settings);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === settings);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === settings);
  await expect(page.getByRole("heading", { name: "Tenant AI configuration" })).toBeVisible();
  await expect(page.getByText("No AI model provider is selected", { exact: true })).toBeVisible();
  const retention = page.getByRole("spinbutton", { name: "Retention (days)" });
  const save = page.getByRole("button", { name: "Save retention" });
  await expect(retention).toHaveValue("30");
  await expect(page.getByRole("button", { name: "Grant consent" })).toBeDisabled();
  await retention.fill("0");
  await save.press("Enter");
  await expect(page.getByText("Retention must be a whole number of days between 1 and 3650.")).toBeVisible();
  expect(patchBodies).toEqual([]);

  const saveAndRead = async (days: number) => {
    await retention.fill(String(days));
    const response = page.waitForResponse((result) => result.url() === policyURL && result.request().method() === "PATCH");
    await save.press("Enter");
    const saved = await response;
    expectStatus(saved, 200);
    await expect(page.getByText(`Retention is now ${days} days.`, { exact: false })).toBeVisible();
    await expect(retention).toHaveValue(String(days));
    return (await saved.json()).data.policy;
  };
  expect(await saveAndRead(18)).toMatchObject({ enabled: false, allowedModels: [], defaultModel: "", retentionDays: 18 });

  const updatedElsewhere = {
    enabled: false, allowedModels: ["fixture-model"], defaultModel: "", retentionDays: 18,
    tutorInstructions: "Use published lessons only", authoringInstructions: "Use original examples",
  };
  expectStatus(await request.put(policyURL, { headers, data: updatedElsewhere }), 200);
  await page.route(policyURL, (route) => route.request().method() === "PATCH" ? route.abort() : route.continue());
  await retention.fill("24");
  await save.press("Enter");
  await expect(page.getByText("The API is unreachable", { exact: false })).toBeVisible();
  const unchanged = await request.get(policyURL, { headers });
  expectStatus(unchanged, 200);
  expect((await unchanged.json()).data.policy).toMatchObject(updatedElsewhere);
  await page.unroute(policyURL);
  const expected = { ...updatedElsewhere, retentionDays: 24 };
  expect(await saveAndRead(24)).toMatchObject(expected);
  const persisted = await request.get(policyURL, { headers });
  expectStatus(persisted, 200);
  expect((await persisted.json()).data.policy).toMatchObject(expected);

  const learnerEmail = `retention-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-ai-retention";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: learnerEmail, password: learnerPassword, displayName: "Retention learner" } }), 201);
  const invite = await request.post(`${base}/tenants/${slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invite, 201);
  const learner = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invite.json()).data.token } }), 200);
  expectStatus(await request.get(policyURL, { headers: learner }), 403);
  expectStatus(await request.patch(policyURL, { headers: learner, data: { retentionDays: 42 } }), 403);
  const unentitled = await provisionWorkspace(request, verifiedOwner);
  expectStatus(await request.patch(`${base}/tenants/${unentitled.slug}/ai/policy`, {
    headers: unentitled.headers, data: { retentionDays: 42 },
  }), 403);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await expect(retention).toHaveValue("24");
  await expect(page.getByText("Allowlisted · connection not verified", { exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("ai-retention-mobile-en.png"), fullPage: true });

  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { name: "Konfigurasi AI tenant" })).toBeVisible();
  await expect(page.getByRole("spinbutton", { name: "Retensi (hari)" })).toHaveValue("24");
  await expect(page.getByRole("button", { name: "Simpan retensi" })).toBeEnabled();
  // AI-04 readability/translation slice: provider rows and notes render in ID.
  await expect(page.getByText("fixture-model", { exact: true })).toBeVisible();
  await expect(page.getByText("Dalam daftar izin · koneksi belum terverifikasi", { exact: true }))
    .toBeVisible();
  await expect(page.getByText("API ini tidak mengembalikan kredensial apa pun", { exact: true }))
    .toBeVisible();
  await expect(page.getByText(/Pemilihan penyedia model adalah keputusan G1/)).toBeVisible();
  await expect(page.getByText(/Retensi mengikuti kebijakan tenant/)).toBeVisible();
  await expect(page.getByText(/tidak menyediakan catatan persetujuan AI/)).toBeVisible();
  await expect(page.getByText(/AI dinonaktifkan berdasarkan kebijakan tenant/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Berikan persetujuan" })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("ai-retention-mobile-id.png"), fullPage: true });

  expect(patchBodies).toEqual([
    { method: "PATCH", body: { retentionDays: 18 } },
    { method: "PATCH", body: { retentionDays: 24 } },
    { method: "PATCH", body: { retentionDays: 24 } },
  ]);
  expect(pageErrors).toEqual([]);
});

test("reads school academic structure and class roster from Go", async ({ page, request }) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const school = `${base}/tenants/${slug}/school`;
  const academic = `/t/${slug}/school/academic`;
  const writes: string[] = [];
  page.on("request", (outgoing) => {
    if (outgoing.url().startsWith(`${school}/`) && outgoing.method() !== "GET") writes.push(outgoing.method());
  });

  await page.goto(academic);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === academic);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === academic);
  await expect(page.getByRole("heading", { level: 1, name: "Academic year" })).toBeVisible();
  await expect(page.getByText("No academic year configured", { exact: true })).toBeVisible();
  await expect(page.getByText("No terms configured", { exact: true })).toBeVisible();

  const dates = { startsAt: "2026-07-01", endsAt: "2027-06-30" };
  const gradingScale = [{ min: 90, label: "A" }, { min: 0, label: "D" }];
  const year = await request.post(`${school}/academic-years`, {
    headers, data: { name: "2026/2027", ...dates, gradingScale },
  });
  expectStatus(year, 201);
  const { data: { id: academicYearId } } = await year.json();
  expectStatus(await request.post(`${school}/academic-years/${academicYearId}/transition`, { headers, data: { to: "open" } }), 200);
  const term = await request.post(`${school}/terms`, {
    headers, data: { academicYearId, name: "Semester 1", sequence: 1, ...dates, gradingScale },
  });
  expectStatus(term, 201);
  const { data: { id: termId } } = await term.json();
  expectStatus(await request.post(`${school}/terms/${termId}/transition`, { headers, data: { to: "active" } }), 200);
  const classroom = await request.post(`${school}/classes`, {
    headers, data: { termId, name: "Grade 7A", room: "Room 7A", capacity: 30, subjects: [{ name: "Mathematics" }] },
  });
  expectStatus(classroom, 201);
  const { data: { id: classId } } = await classroom.json();

  await page.reload();
  await expect(page.getByText("2026/2027", { exact: true })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Semester 1" })).toContainText("Active");
  await expect(page.getByText("Mathematics", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Student roster", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Roster" })).toBeVisible();
  await expect(page.getByText("No members", { exact: true })).toBeVisible();

  const learnerEmail = `school-roster-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-school-roster";
  const displayName = "Roster learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName },
  }), 201);
  const invite = await request.post(`${base}/tenants/${slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invite, 201);
  const learner = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invite.json()).data.token } }), 200);
  const profile = await request.get(`${base}/auth/me`, { headers: learner });
  expectStatus(profile, 200);
  const roster = `${school}/classes/${classId}/roster`;
  expectStatus(await request.post(roster, { headers, data: { userId: (await profile.json()).data.user.id, role: "learner" } }), 201);
  expectStatus(await request.get(`${school}/academic`, { headers: learner }), 403);
  expectStatus(await request.get(roster, { headers: learner }), 403);

  await page.reload();
  const row = page.getByRole("row").filter({ hasText: displayName });
  await expect(row).toContainText("Active");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.getByText(displayName, { exact: true }).first()).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(writes).toEqual([]);
});

test("records first school attendance for the displayed class and date", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const school = `${base}/tenants/${slug}/school`;
  const saveURL = `${school}/attendance`;
  const readURL = (id: string, date: string) => `${school}/classes/${id}/attendance?date=${date}`;
  const dates = { startsAt: "2026-07-01", endsAt: "2027-06-30" };
  const gradingScale = [{ min: 90, label: "A" }, { min: 0, label: "D" }];
  const create = async (path: string, data: object): Promise<string> => {
    const response = await request.post(`${school}/${path}`, { headers, data });
    expectStatus(response, 201);
    return (await response.json()).data.id;
  };
  const academicYearId = await create("academic-years", { name: "Register year", ...dates, gradingScale });
  expectStatus(await request.post(`${school}/academic-years/${academicYearId}/transition`, { headers, data: { to: "open" } }), 200);
  const termId = await create("terms", { academicYearId, name: "Register term", sequence: 1, ...dates, gradingScale });
  expectStatus(await request.post(`${school}/terms/${termId}/transition`, { headers, data: { to: "active" } }), 200);
  const classA = await create("classes", { termId, name: "Register 7A" });
  const classB = await create("classes", { termId, name: "Register 7B" });
  const learnerEmail = `register-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-school-register";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: learnerEmail, password: learnerPassword, displayName: "Register learner" } }), 201);
  const invite = await request.post(`${base}/tenants/${slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invite, 201);
  const learner = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invite.json()).data.token } }), 200);
  const profile = await request.get(`${base}/auth/me`, { headers: learner });
  expectStatus(profile, 200);
  const learnerUserId: string = (await profile.json()).data.user.id;
  await create(`classes/${classB}/roster`, { userId: learnerUserId, role: "learner" });

  const date = "2026-11-18";
  const nextDate = "2026-11-19";
  const body = { classId: classB, learnerUserId, sessionDate: date, state: "late", source: "manual" };
  expectStatus(await request.get(readURL(classB, date), { headers: learner }), 403);
  expectStatus(await request.post(saveURL, { headers: learner, data: body }), 403);
  expectStatus(await request.post(saveURL, { headers, data: { ...body, classId: classA } }), 403);
  expectStatus(await request.post(saveURL, { headers, data: { ...body, source: "live" } }), 503);
  const timestamp = `${date}T00:30:00+07:00`;
  expectStatus(await request.get(readURL(classB, encodeURIComponent(timestamp)), { headers }), 400);
  expectStatus(await request.post(saveURL, { headers, data: { ...body, sessionDate: timestamp } }), 400);
  expectStatus(await request.post(saveURL, {
    headers, data: { ...body, correctionReason: "Not a first-entry field" },
  }), 400);

  await page.setViewportSize({ width: 390, height: 844 });
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  const writes: object[] = [];
  page.on("request", (outgoing) => {
    if (outgoing.url() === saveURL && outgoing.method() === "POST") writes.push(outgoing.postDataJSON());
  });
  const register = `/t/${slug}/school/attendance`;
  await page.goto(register);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === register);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Attendance" })).toBeVisible();
  const workspaces = await request.get(`${base}/account/workspaces`, { headers });
  await expect(page.getByRole("link", { name: "Attendance", exact: true }).first()).toHaveAttribute("href", register);
  expectStatus(workspaces, 200);
  expect((await workspaces.json()).data.memberships).toEqual(expect.arrayContaining([
    expect.objectContaining({ slug, modules: expect.arrayContaining(["learning"]) }),
  ]));
  const classes = page.getByLabel("Class", { exact: true });
  const day = page.getByLabel("Attendance date");
  const loadDate = page.getByRole("button", { name: "View date" });
  const chooseLearner = page.getByLabel("Learner", { exact: true });
  const save = page.getByRole("button", { name: "Record attendance", exact: true });
  const choose = async (control: typeof classes, label: string) => {
    await control.click();
    await page.getByRole("option", { name: label, exact: true }).click();
  };
  await choose(classes, "Register 7A");
  await expect(page.getByText(/^Register 7A · \d{4}-\d{2}-\d{2}$/)).toBeVisible();
  await day.fill(date);
  await expect(day).toHaveValue(date);
  await expect(loadDate).toBeEnabled();
  await expect(save).toBeDisabled();
  await loadDate.click();
  await expect(page.getByText(`Register 7A · ${date}`, { exact: true })).toBeVisible();
  await expect(chooseLearner).toBeDisabled();

  let releaseRead!: () => void;
  const delayedRead = new Promise<void>((resolve) => { releaseRead = resolve; });
  await page.route(readURL(classB, date), async (route) => { await delayedRead; await route.continue(); }, { times: 1 });
  try {
    await choose(classes, "Register 7B");
    await expect(page.getByText("Loading attendance", { exact: true })).toBeVisible();
    await expect(save).toHaveCount(0);
  } finally {
    releaseRead();
  }
  await expect(page.getByText(`Register 7B · ${date}`, { exact: true })).toBeVisible();
  await expect(page.getByText("No attendance recorded", { exact: true })).toBeVisible();
  await page.route(readURL(classB, nextDate), (route) => route.abort(), { times: 1 });
  await day.fill(nextDate);
  await loadDate.press("Enter");
  const returnToRegister = page.getByRole("button", { name: "Return to last loaded register" });
  await expect(returnToRegister).toBeVisible();
  await expect(save).toHaveCount(0);
  expect(writes).toEqual([]);
  await returnToRegister.press("Enter");
  await expect(page.getByText(`Register 7B · ${date}`, { exact: true })).toBeVisible();
  await expect(day).toHaveValue(date);
  await choose(chooseLearner, "Register learner");
  await choose(page.getByLabel("State", { exact: true }), "Late");
  await page.route(saveURL, (route) => route.abort(), { times: 1 });
  await save.press("Enter");
  await expect(page.getByText(/You are offline/).first()).toBeVisible();
  const storedBefore = await request.get(readURL(classB, date), { headers });
  expectStatus(storedBefore, 200);
  expect((await storedBefore.json()).data.records).toEqual([]);

  const post = page.waitForResponse((response) => response.url() === saveURL && response.request().method() === "POST");
  await save.press("Enter");
  const recorded = await post;
  expectStatus(recorded, 200);
  const { data: { id: recordId } } = await recorded.json();
  await expect(page.getByText(/Attendance recorded\./).first()).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Register learner" })).toContainText("Late");
  await expect(save).toBeDisabled();
  expectStatus(await request.post(saveURL, { headers, data: { ...body, state: "absent" } }), 409);
  const stored = await request.get(readURL(classB, date), { headers });
  expectStatus(stored, 200);
  expect((await stored.json()).data).toMatchObject({ date, records: [{ id: recordId, state: "late" }], summary: { total: 1, late: 1, absent: 0 } });
  expect(writes).toEqual([body, body]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("school-register-en.png"), fullPage: true });

  expectStatus(await request.post(`${school}/terms/${termId}/transition`, { headers, data: { to: "close" } }), 200);
  expectStatus(await request.post(saveURL, { headers, data: { ...body, sessionDate: nextDate } }), 409);
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await choose(page.locator("#att-class"), "Register 7B");
  await page.locator("#att-date").fill(nextDate);
  await page.getByRole("button", { name: "Tampilkan tanggal" }).press("Enter");
  await expect(page.locator("#att-date")).toHaveValue(nextDate);
  await expect(page.getByText("Absensi tidak dapat dicatat", { exact: true })).toBeVisible();
  await page.locator("#att-date").fill(date);
  await page.getByRole("button", { name: "Tampilkan tanggal" }).press("Enter");
  await expect(page.getByRole("row").filter({ hasText: "Register learner" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Catat absensi" })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("school-register-id.png"), fullPage: true });
  expect(pageErrors).toEqual([]);
});

test("reads university curriculum and its own program semester from Go", async ({ page, request }) => {
  const { base, email, password, slug, headers, branchId } = await provisionWorkspace(request, verifiedOwner, { preset: "higher_ed" });
  const academic = `${base}/tenants/${slug}/higher-education`;
  const url = `/t/${slug}/university/academic`;
  const setupURL = `${academic}/academic/setup`;
  const writes: string[] = [];
  const curriculumReads: string[] = [];
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${academic}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
    if (outgoing.method() === "GET" && new URL(outgoing.url()).pathname.includes("/curriculum")) {
      curriculumReads.push(outgoing.url());
    }
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(url);
  await expect(page).toHaveURL((current) => current.pathname === "/auth/sign-in" && current.searchParams.get("returnTo") === url);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  const emptyAcademic = page.waitForResponse((response) =>
    response.url() === setupURL && response.request().method() === "GET",
  );
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL(url);
  expectStatus(await emptyAcademic, 200);
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(page.getByRole("heading", { level: 1, name: "Academic programs" })).toBeVisible();
  await expect(page.getByText("No curriculum courses", { exact: true })).toBeVisible();
  await expect(page.getByText("No semester configured for this program", { exact: true })).toBeVisible();
  expect(curriculumReads).toEqual([]);

  const inviteStaff = async (role: "instructor" | "branch_admin") => {
    const staffEmail = `academic-${role}-${randomUUID().slice(0, 8)}@example.test`;
    const staffPassword = "test-password-academic-access";
    expectStatus(await request.post(`${base}/auth/register`, {
      data: { email: staffEmail, password: staffPassword, displayName: role },
    }), 201);
    const invited = await request.post(`${base}/tenants/${slug}/invites`, {
      headers, data: { email: staffEmail, role },
    });
    expectStatus(invited, 201);
    const staff = await signIn(request, base, staffEmail, staffPassword);
    const accepted = await request.post(`${base}/tenant-invitations/accept`, {
      headers: staff, data: { token: (await invited.json()).data.token },
    });
    expectStatus(accepted, 200);
    expectStatus(await request.get(`${academic}/academic`, { headers: staff }), 200);
    const denied = await request.get(setupURL, { headers: staff });
    expectStatus(denied, 403);
    expect((await denied.json()).data).toBeUndefined();
    return staff;
  };
  const [instructor, branchAdmin] = await Promise.all([inviteStaff("instructor"), inviteStaff("branch_admin")]);
  const staffIdentities = [instructor, branchAdmin];
  const setBrowserSession = (authorization: string) => page.evaluate((token) => {
    localStorage.setItem("lms.session.token", token);
  }, authorization.slice("Bearer ".length));
  await setBrowserSession(instructor.Authorization);
  const deniedEmpty = page.waitForResponse((response) => response.url() === setupURL);
  await page.goto(url);
  expectStatus(await deniedEmpty, 403);
  await expect(page.getByRole("heading", { name: "You do not have access to this area" })).toBeVisible();
  expect(curriculumReads).toEqual([]);
  await setBrowserSession(headers.Authorization);

  const create = async (path: string, data: object): Promise<string> => {
    const response = await request.post(`${academic}/${path}`, { headers, data });
    expectStatus(response, 201);
    return (await response.json()).data.id;
  };
  const programDetails = { degreeLevel: "s1", totalCredits: 144, semesterCount: 8 };
  const intended = await create("programs", { ...programDetails, code: "AAA", name: "Computing" });
  const other = await create("programs", { ...programDetails, code: "ZZZ", name: "Engineering" });
  const curriculum = `programs/${intended}/curriculum`;
  await create(curriculum, { code: "CS101", title: "Computing foundations", sks: 3, semesterIndex: 1, required: true });
  await create(curriculum, { code: "CS201", title: "Data structures", sks: 4, semesterIndex: 2, required: true, prerequisite: "CS101" });
  const semesterDetails = { startsAt: "2026-08-01", endsAt: "2026-12-20", maxSks: 24, gradingScale: [{ min: 85, label: "A" }, { min: 0, label: "E" }] };
  await create("semesters", { ...semesterDetails, programId: intended, code: "COM-26", name: "Computing term" });
  const otherSemester = await create("semesters", { ...semesterDetails, programId: other, code: "ENG-26", name: "Engineering term" });
  expectStatus(await request.post(`${academic}/semesters/${otherSemester}/transition`, { headers, data: { to: "open" } }), 200);

  const curriculumURL = `${academic}/${curriculum}`;
  for (const staff of staffIdentities) {
    for (const endpoint of [setupURL, curriculumURL]) {
      const denied = await request.get(endpoint, { headers: staff });
      expectStatus(denied, 403);
      expect((await denied.json()).data).toBeUndefined();
    }
  }
  await page.route(curriculumURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Try again" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === curriculumURL && response.request().method() === "GET");
  await retry.press("Enter");
  expectStatus(await retried, 200);
  const dataStructures = page.getByRole("row").filter({ hasText: "Data structures" });
  await expect(page.getByText("Computing term", { exact: true })).toBeVisible();
  await expect(page.getByText("Engineering term", { exact: true })).toHaveCount(0);
  await expect(dataStructures.getByRole("cell", { name: "CS101", exact: true })).toBeVisible();
  await expect(dataStructures.getByRole("cell", { name: "4", exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Program akademik" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Kurikulum", exact: true })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Prasyarat", exact: true })).toBeVisible();
  await expect(page.getByText("Computing term", { exact: true })).toBeVisible();
  await expect(page.getByText("Engineering term", { exact: true })).toHaveCount(0);
  await expect(dataStructures.getByRole("cell", { name: "CS101", exact: true })).toBeVisible();
  await expect(dataStructures.getByRole("cell", { name: "4", exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(curriculumReads.length).toBeGreaterThanOrEqual(3);
  expect([...new Set(curriculumReads)]).toEqual([curriculumURL]);

  const learnerEmail = `university-learner-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-university-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "University learner" },
  }), 201);
  const invite = await request.post(`${base}/tenants/${slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invite, 201);
  const learner = await signIn(request, base, learnerEmail, learnerPassword);
  const accepted = await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invite.json()).data.token } });
  expectStatus(accepted, 200);
  const { data: { tenantId, role } } = await accepted.json();
  expect(role).toBe("learner");
  for (const endpoint of [`${academic}/academic`, setupURL, curriculumURL]) {
    const denied = await request.get(endpoint, { headers: learner });
    expectStatus(denied, 403);
    expect((await denied.json()).data).toBeUndefined();
  }

  expectStatus(await request.patch(`${base}/account/workspace`, {
    headers: learner, data: { tenantId, branchId, mode: "learn" },
  }), 200);
  await page.context().clearCookies({ name: "lms.locale" });
  await page.evaluate((token) => localStorage.setItem("lms.session.token", token), learner.Authorization.slice("Bearer ".length));
  const curriculumReadCount = curriculumReads.length;
  const deniedAcademic = page.waitForResponse((response) =>
    response.url() === setupURL && response.request().method() === "GET",
  );
  await page.goto(url);
  expectStatus(await deniedAcademic, 403);
  await expect(page).toHaveURL(url);
  await expect(page.getByRole("alert").getByRole("heading", { name: "You do not have access to this area" })).toBeVisible();
  await expect(page.getByText("Computing term", { exact: true })).toHaveCount(0);
  await expect(dataStructures).toHaveCount(0);
  expect(curriculumReads).toHaveLength(curriculumReadCount);
  expect(writes).toEqual([]);
});

test("reads university sections for the selected semester from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    preset: "higher_ed",
  });
  const academic = `${base}/tenants/${slug}/higher-education`;
  const path = `/t/${slug}/university/offerings`;
  const writes: string[] = [];
  const reads: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${academic}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
    if (outgoing.method() === "GET" && outgoing.url().endsWith("/offerings")) reads.push(outgoing.url());
  });

  await page.goto(path);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Sections" })).toBeVisible();
  await expect(page.getByText("No semesters configured", { exact: true })).toBeVisible();
  expect(reads).toEqual([]);

  const create = async (endpoint: string, data: object): Promise<string> => {
    const response = await request.post(`${academic}/${endpoint}`, { headers, data });
    expectStatus(response, 201);
    return (await response.json()).data.id;
  };
  const termDetails = {
    startsAt: "2026-08-01", endsAt: "2026-12-20", maxSks: 24,
    gradingScale: [{ min: 85, label: "A" }, { min: 0, label: "E" }],
  };
  const programDetails = { degreeLevel: "s1", totalCredits: 144, semesterCount: 8 };
  const computing = await create("programs", { ...programDetails, code: "CMP", name: "Computing" });
  const engineering = await create("programs", { ...programDetails, code: "ENG", name: "Engineering" });
  const first = await create("semesters", {
    ...termDetails, programId: computing, code: "CMP-26", name: "Fall term",
  });
  const second = await create("semesters", {
    ...termDetails, programId: engineering, code: "ENG-26", name: "Fall term",
  });
  const sections = (semesterId: string) => `${academic}/semesters/${semesterId}/offerings`;
  const sectionId = await create(`semesters/${first}/offerings`, {
    code: "CS101", title: "Computing foundations", sks: 3, capacity: 42,
  });
  const opened = await request.post(`${academic}/semesters/${second}/transition`, {
    headers, data: { to: "open" },
  });
  expectStatus(opened, 200);

  await page.reload();
  const semester = page.getByRole("combobox", { name: "Semester", exact: true });
  const pickSemester = async (program: "Computing" | "Engineering") => {
    await semester.click();
    await page.getByRole("option", { name: new RegExp(`^${program} · Fall term`) }).click();
  };
  await semester.click();
  await expect(page.getByRole("option")).toHaveCount(3);
  await page.keyboard.press("Escape");
  await page.route(sections(first), (route) => route.abort(), { times: 1 });
  await pickSemester("Computing");
  await expect(page.getByRole("row").filter({ hasText: "Computing foundations" })).toHaveCount(0);
  const retry = page.getByRole("button", { name: "Try again" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === sections(first));
  await retry.press("Enter");
  expectStatus(await retried, 200);
  const row = page.getByRole("row").filter({ hasText: "Computing foundations" });
  await expect(row.getByRole("cell", { name: /CS101.*Computing foundations/ })).toBeVisible();
  await expect(row.getByRole("cell", { name: "3", exact: true })).toBeVisible();
  await expect(row.getByRole("cell", { name: "42", exact: true })).toBeVisible();
  await expect(row.getByText("Draft", { exact: true })).toBeVisible();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(semester).toContainText(/Computing · Fall term/);
  await expect(row).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("university-sections-id.png"), fullPage: true });

  const readEmpty = page.waitForResponse((response) => response.url() === sections(second));
  await semester.click();
  await page.getByRole("option", { name: /^Engineering · Fall term/ }).click();
  const empty = await readEmpty;
  expectStatus(empty, 200);
  expect((await empty.json()).data).toEqual({ semesterId: second, offerings: [] });
  await expect(row).toHaveCount(0);
  const stored = await request.get(sections(first), { headers });
  expectStatus(stored, 200);
  expect((await stored.json()).data.offerings).toEqual([
    expect.objectContaining({ id: sectionId, code: "CS101", sks: 3, capacity: 42, state: "draft" }),
  ]);

  for (const role of ["admin", "learner", "branch_admin", "instructor"] as const) {
    await test.step(`checks direct section access for ${role}`, async () => {
      const staffEmail = `section-${role}-${randomUUID().slice(0, 8)}@example.test`;
      const staffPassword = "test-password-section-access";
      expectStatus(await request.post(`${base}/auth/register`, {
        data: { email: staffEmail, password: staffPassword, displayName: role },
      }), 201);
      const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
        headers, data: { email: staffEmail, role },
      });
      expectStatus(invitation, 201);
      const staff = await signIn(request, base, staffEmail, staffPassword);
      expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
        headers: staff, data: { token: (await invitation.json()).data.token },
      }), 200);
      const response = await request.get(sections(first), { headers: staff });
      expectStatus(response, role === "admin" ? 200 : 403);
      if (role !== "admin") expect((await response.json()).data).toBeUndefined();
    });
  }
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads corporate training programs and paths from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    preset: "corporate",
  });
  const corporate = `${base}/tenants/${slug}/corporate`;
  const overviewURL = `${corporate}/overview`;
  const path = `/t/${slug}/corporate/groups`;
  const writes: string[] = [];
  const reads: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${corporate}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
    if (outgoing.method() === "GET" && outgoing.url() === overviewURL) reads.push(outgoing.url());
  });

  await page.goto(path);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Groups & onboarding" })).toBeVisible();
  await expect(page.getByText("No training programs", { exact: true })).toBeVisible();
  expect(reads).toHaveLength(1);

  const create = async (endpoint: string, data: object): Promise<string> => {
    const response = await request.post(`${corporate}/${endpoint}`, { headers, data });
    expectStatus(response, 201);
    return (await response.json()).data.id;
  };
  const safety = await create("programs", { name: "Safety induction", description: "Annual compliance" });
  const leadership = await create("programs", { name: "Leadership track", description: "People managers" });
  const pathBody = (programId: string, name: string, titles: string[]) => ({
    programId, name, description: "Read and pass", validityDays: 365,
    items: titles.map((title) => ({ title, required: true })),
  });
  await create("paths", pathBody(safety, "Induction path", ["Hazard module", "Evacuation drill"]));
  await create("paths", pathBody(safety, "Refresher path", ["Hazard module"]));
  await create("paths", pathBody(leadership, "Manager path", ["Feedback basics"]));

  await page.reload();
  const table = page.getByRole("region", { name: "Training programs" });
  const safetyRow = table.getByRole("row").filter({ hasText: "Safety induction" });
  const leadershipRow = table.getByRole("row").filter({ hasText: "Leadership track" });
  await expect(safetyRow.getByRole("cell", { name: "2", exact: true })).toBeVisible();
  await expect(safetyRow.getByRole("cell", { name: "3", exact: true })).toBeVisible();
  await expect(leadershipRow.getByRole("cell", { name: "1", exact: true })).toHaveCount(2);
  await expect(table.getByRole("row").filter({ hasText: "No training programs" })).toHaveCount(0);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("row").filter({ hasText: "Annual compliance" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("corporate-programs-id.png"), fullPage: true });

  await page.route(overviewURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === overviewURL);
  await retry.press("Enter");
  expectStatus(await retried, 200);
  await expect(page.getByRole("row").filter({ hasText: "Annual compliance" })).toBeVisible();

  const outsiderEmail = `corporate-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-corporate-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Corporate outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(overviewURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads corporate training assignments from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    preset: "corporate",
  });
  const corporate = `${base}/tenants/${slug}/corporate`;
  const overviewURL = `${corporate}/overview`;
  const path = `/t/${slug}/corporate/assignments`;
  const writes: string[] = [];
  const reads: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${corporate}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
    if (outgoing.method() === "GET" && outgoing.url() === overviewURL) reads.push(outgoing.url());
  });

  await page.goto(path);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Training assignments" })).toBeVisible();
  await expect(page.getByText("No assignments", { exact: true })).toBeVisible();
  expect(reads).toHaveLength(1);
  const unauthenticated = await request.get(overviewURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const create = async (endpoint: string, data: object): Promise<string> => {
    const response = await request.post(`${corporate}/${endpoint}`, { headers, data });
    expectStatus(response, 201);
    return (await response.json()).data.id;
  };
  const programId = await create("programs", { name: "Safety induction", description: "Annual compliance" });
  const pathId = await create("paths", {
    programId, name: "Induction path", description: "Read and pass", validityDays: 365,
    items: [{ title: "Hazard module", required: true }],
  });
  expectStatus(await request.post(`${corporate}/paths/${pathId}/transition`, {
    headers, data: { to: "active" },
  }), 200);

  const inviteLearner = async (displayName: string) => {
    const learnerEmail = `assignment-${randomUUID().slice(0, 8)}@example.test`;
    const learnerPassword = "test-password-corporate-assignment";
    expectStatus(await request.post(`${base}/auth/register`, {
      data: { email: learnerEmail, password: learnerPassword, displayName },
    }), 201);
    const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
      headers, data: { email: learnerEmail, role: "learner" },
    });
    expectStatus(invitation, 201);
    const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
    expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
      headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
    }), 200);
    const profile = await request.get(`${base}/auth/me`, { headers: learnerHeaders });
    expectStatus(profile, 200);
    const userId: string = (await profile.json()).data.user.id;
    return { learnerHeaders, userId };
  };
  const first = await inviteLearner("Alpha assignment learner");
  const second = await inviteLearner("Zulu backup learner");
  const dueAt = new Date(Date.now() + 7 * 86_400_000).toISOString();
  const dueDate = dueAt.slice(0, 10);
  for (const learner of [first, second]) {
    const assigned = await request.post(`${corporate}/assignments`, {
      headers, data: { pathId, learnerUserId: learner.userId, dueAt },
    });
    expectStatus(assigned, 201);
    expect((await assigned.json()).data.state).toBe("assigned");
  }

  // Server filters the overview: an owner sees both, a learner only their own.
  const ownerOverview = await request.get(overviewURL, { headers });
  expectStatus(ownerOverview, 200);
  expect((await ownerOverview.json()).data.assignments).toHaveLength(2);
  const learnerOverview = await request.get(overviewURL, { headers: first.learnerHeaders });
  expectStatus(learnerOverview, 200);
  const learnerAssignments = (await learnerOverview.json()).data.assignments;
  expect(learnerAssignments).toHaveLength(1);
  expect(learnerAssignments[0].learnerUserId).toBe(first.userId);

  await page.reload();
  const row = page.getByRole("row").filter({ hasText: "Alpha assignment learner" });
  await expect(row).toBeVisible();
  await expect(row).toContainText(dueDate);
  await expect(row).toContainText("0%");
  await expect(row).toContainText("Pending");
  await expect(page.getByRole("row").filter({ hasText: "Zulu backup learner" })).toBeVisible();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { name: "Penugasan pelatihan" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Alpha assignment learner" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("corporate-assignments-id.png"), fullPage: true });

  await page.route(overviewURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === overviewURL);
  await retry.press("Enter");
  expectStatus(await retried, 200);
  await expect(page.getByRole("row").filter({ hasText: "Alpha assignment learner" })).toBeVisible();

  const outsiderEmail = `assignment-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-assignment-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Assignment outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(overviewURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads corporate compliance matrix from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    preset: "corporate",
  });
  const corporate = `${base}/tenants/${slug}/corporate`;
  const overviewURL = `${corporate}/overview`;
  const path = `/t/${slug}/corporate/competencies`;
  const writes: string[] = [];
  const reads: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${corporate}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
    if (outgoing.method() === "GET" && outgoing.url() === overviewURL) reads.push(outgoing.url());
  });

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Competency & compliance" })).toBeVisible();
  await expect(page.getByText("No compliance rows", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Record override" })).toBeDisabled();
  expect(reads).toHaveLength(1);
  const unauthenticated = await request.get(overviewURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const create = async (endpoint: string, data: object): Promise<string> => {
    const response = await request.post(`${corporate}/${endpoint}`, { headers, data });
    expectStatus(response, 201);
    return (await response.json()).data.id;
  };
  const programId = await create("programs", { name: "Safety induction", description: "Annual compliance" });
  const pathId = await create("paths", {
    programId, name: "Induction path", description: "Read and pass", validityDays: 365,
    items: [{ title: "Hazard module", required: true }],
  });
  expectStatus(await request.post(`${corporate}/paths/${pathId}/transition`, {
    headers, data: { to: "active" },
  }), 200);

  const inviteLearner = async (displayName: string) => {
    const learnerEmail = `matrix-${randomUUID().slice(0, 8)}@example.test`;
    const learnerPassword = "test-password-corporate-matrix";
    expectStatus(await request.post(`${base}/auth/register`, {
      data: { email: learnerEmail, password: learnerPassword, displayName },
    }), 201);
    const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
      headers, data: { email: learnerEmail, role: "learner" },
    });
    expectStatus(invitation, 201);
    const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
    expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
      headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
    }), 200);
    const profile = await request.get(`${base}/auth/me`, { headers: learnerHeaders });
    expectStatus(profile, 200);
    const userId: string = (await profile.json()).data.user.id;
    return { learnerHeaders, userId };
  };
  const first = await inviteLearner("Alpha matrix learner");
  const second = await inviteLearner("Zulu matrix learner");
  const dueAt = new Date(Date.now() + 7 * 86_400_000).toISOString();
  for (const learner of [first, second]) {
    const assigned = await request.post(`${corporate}/assignments`, {
      headers, data: { pathId, learnerUserId: learner.userId, dueAt },
    });
    expectStatus(assigned, 201);
    expect((await assigned.json()).data.state).toBe("assigned");
  }

  // Server filters the overview: an owner sees both, a learner only their own.
  const ownerOverview = await request.get(overviewURL, { headers });
  expectStatus(ownerOverview, 200);
  expect((await ownerOverview.json()).data.assignments).toHaveLength(2);
  const learnerOverview = await request.get(overviewURL, { headers: first.learnerHeaders });
  expectStatus(learnerOverview, 200);
  const learnerAssignments = (await learnerOverview.json()).data.assignments;
  expect(learnerAssignments).toHaveLength(1);
  expect(learnerAssignments[0].learnerUserId).toBe(first.userId);

  await page.reload();
  const row = page.getByRole("row").filter({ hasText: "Alpha matrix learner" });
  await expect(row).toBeVisible();
  await expect(row).toContainText("1");
  await expect(row).toContainText("0");
  await expect(row).toContainText("At Risk");
  await expect(page.getByRole("row").filter({ hasText: "Zulu matrix learner" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Record override" })).toBeDisabled();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { name: "Kompetensi & kepatuhan" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Alpha matrix learner" })).toContainText("Berisiko");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("corporate-matrix-id.png"), fullPage: true });

  await page.route(overviewURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === overviewURL);
  await retry.press("Enter");
  expectStatus(await retried, 200);
  await expect(page.getByRole("row").filter({ hasText: "Alpha matrix learner" })).toBeVisible();

  const outsiderEmail = `matrix-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-matrix-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Matrix outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(overviewURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads corporate team workload from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    preset: "corporate",
  });
  const corporate = `${base}/tenants/${slug}/corporate`;
  const overviewURL = `${corporate}/overview`;
  const path = `/t/${slug}/corporate/team`;
  const writes: string[] = [];
  const reads: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${corporate}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
    if (outgoing.method() === "GET" && outgoing.url() === overviewURL) reads.push(outgoing.url());
  });

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "My team" })).toBeVisible();
  await expect(page.getByText("No team assignments", { exact: true })).toBeVisible();
  expect(reads).toHaveLength(1);
  const unauthenticated = await request.get(overviewURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const create = async (endpoint: string, data: object): Promise<string> => {
    const response = await request.post(`${corporate}/${endpoint}`, { headers, data });
    expectStatus(response, 201);
    return (await response.json()).data.id;
  };
  const programId = await create("programs", { name: "Safety induction", description: "Annual compliance" });
  const pathId = await create("paths", {
    programId, name: "Induction path", description: "Read and pass", validityDays: 365,
    items: [{ title: "Hazard module", required: true }],
  });
  expectStatus(await request.post(`${corporate}/paths/${pathId}/transition`, {
    headers, data: { to: "active" },
  }), 200);

  const inviteLearner = async (displayName: string) => {
    const learnerEmail = `team-${randomUUID().slice(0, 8)}@example.test`;
    const learnerPassword = "test-password-corporate-team";
    expectStatus(await request.post(`${base}/auth/register`, {
      data: { email: learnerEmail, password: learnerPassword, displayName },
    }), 201);
    const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
      headers, data: { email: learnerEmail, role: "learner" },
    });
    expectStatus(invitation, 201);
    const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
    expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
      headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
    }), 200);
    const profile = await request.get(`${base}/auth/me`, { headers: learnerHeaders });
    expectStatus(profile, 200);
    const userId: string = (await profile.json()).data.user.id;
    return { learnerHeaders, userId };
  };
  const first = await inviteLearner("Alpha team learner");
  const second = await inviteLearner("Zulu team learner");
  const dueAt = new Date(Date.now() + 7 * 86_400_000).toISOString();
  for (const learner of [first, second]) {
    const assigned = await request.post(`${corporate}/assignments`, {
      headers, data: { pathId, learnerUserId: learner.userId, dueAt },
    });
    expectStatus(assigned, 201);
    expect((await assigned.json()).data.state).toBe("assigned");
  }

  const learnerOverview = await request.get(overviewURL, { headers: first.learnerHeaders });
  expectStatus(learnerOverview, 200);
  const learnerAssignments = (await learnerOverview.json()).data.assignments;
  expect(learnerAssignments).toHaveLength(1);
  expect(learnerAssignments[0].learnerUserId).toBe(first.userId);

  await page.reload();
  const row = page.getByRole("row").filter({ hasText: "Alpha team learner" });
  await expect(row).toBeVisible();
  await expect(row).toContainText("1");
  await expect(row).toContainText("0");
  await expect(row).toContainText("On track");
  await expect(page.getByRole("row").filter({ hasText: "Zulu team learner" })).toBeVisible();
  await expect(page.getByText(/Role and last-active time are not exposed/)).toBeVisible();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { name: "Tim saya" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Alpha team learner" })).toContainText("Sesuai jadwal");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("corporate-team-id.png"), fullPage: true });

  await page.route(overviewURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === overviewURL);
  await retry.press("Enter");
  expectStatus(await retried, 200);
  await expect(page.getByRole("row").filter({ hasText: "Alpha team learner" })).toBeVisible();

  const outsiderEmail = `team-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-team-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Team outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(overviewURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads community feed from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    community: true, preset: "community",
  });
  const community = `${base}/tenants/${slug}/community`;
  const overviewURL = `${community}/overview`;
  const path = `/t/${slug}/community`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${community}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${outgoing.url().slice(community.length)}`);
    }
  });

  const unauthenticated = await request.get(overviewURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", {
    level: 1, name: "This item is no longer available",
  })).toBeVisible();
  await expect(page.getByText(
    "No community group is configured for this workspace yet.", { exact: true },
  )).toBeVisible();

  const me = await request.get(`${base}/auth/me`, { headers });
  expectStatus(me, 200);
  const ownerId: string = (await me.json()).data.user.id;

  const createGroup = await request.post(`${community}/groups`, {
    headers,
    data: {
      name: "Members Lounge", description: "General discussion",
      joinPolicy: "open", visibility: "tenant",
    },
  });
  expectStatus(createGroup, 201);
  const createdGroup = (await createGroup.json()).data;
  const groupId: string = createdGroup.id;
  expect(createdGroup.state).toBe("active");

  const joinNoConsent = await request.post(`${community}/groups/${groupId}/join`, { headers });
  expect(joinNoConsent.status()).toBe(400);

  expectStatus(await request.post(`${community}/consents`, {
    headers, data: { userId: ownerId, granted: true },
  }), 201);

  const joined = await request.post(`${community}/groups/${groupId}/join`, { headers });
  expectStatus(joined, 201);
  expect((await joined.json()).data.state).toBe("active");

  const postBody = `Hello community ${slug}`;
  const createdPost = await request.post(`${community}/posts`, {
    headers, data: { groupId, body: postBody },
  });
  expectStatus(createdPost, 201);
  const postId: string = (await createdPost.json()).data.id;

  const feed = await request.get(`${community}/groups/${groupId}/posts`, { headers });
  expectStatus(feed, 200);
  const feedRows = (await feed.json()).data;
  expect(feedRows).toHaveLength(1);
  expect(feedRows[0].id).toBe(postId);
  expect(feedRows[0].body).toBe(postBody);
  expect(feedRows[0].state).toBe("visible");

  writes.length = 0;
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Community feed" })).toBeVisible();
  await expect(page.getByText("Members Lounge", { exact: true })).toBeVisible();
  await expect(page.getByText("Tenant", { exact: true })).toBeVisible();
  const feedItem = page.getByRole("listitem").filter({ hasText: postBody });
  await expect(feedItem).toBeVisible();
  await expect(feedItem).toContainText("Visible");
  await expect(page.getByText(/Reporting a post files a report for a moderator/)).toBeVisible();
  expect(writes).toEqual([]);

  await expect(page.getByRole("combobox", { name: "Reason", exact: true })).toHaveText("Spam");
  await page.getByRole("button", { name: "Report post", exact: true }).click();
  await expect(page.getByText(/Report filed\. A moderator will review it/)).toBeVisible();
  expect(writes).toEqual(["POST /reports"]);
  writes.length = 0;

  await page.reload();
  await expect(page.getByRole("listitem").filter({ hasText: postBody })).toContainText("Reported");

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { name: "Umpan komunitas" })).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: postBody })).toContainText("Terlapor");
  await expect(page.getByText(/Melaporkan kiriman membuat laporan untuk moderator/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("community-feed-id.png"), fullPage: true });

  await page.route(overviewURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === overviewURL);
  await retry.press("Enter");
  expectStatus(await retried, 200);
  await expect(page.getByRole("listitem").filter({ hasText: postBody })).toBeVisible();

  const outsiderEmail = `community-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-community-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Community outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(overviewURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads community groups from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    community: true, preset: "community",
  });
  const community = `${base}/tenants/${slug}/community`;
  const overviewURL = `${community}/overview`;
  const path = `/t/${slug}/community/groups`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${community}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
  });

  const unauthenticated = await request.get(overviewURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Groups" })).toBeVisible();
  await expect(page.getByText("No groups", { exact: true })).toBeVisible();
  await expect(page.getByText(/Visibility and join policy come from the group record/)).toBeVisible();

  const me = await request.get(`${base}/auth/me`, { headers });
  expectStatus(me, 200);
  const ownerId: string = (await me.json()).data.user.id;
  expectStatus(await request.post(`${community}/consents`, {
    headers, data: { userId: ownerId, granted: true },
  }), 201);

  const createGroup = async (name: string, visibility: string, joinPolicy: string) => {
    const response = await request.post(`${community}/groups`, {
      headers, data: { name, description: `${name} description`, joinPolicy, visibility },
    });
    expectStatus(response, 201);
    return (await response.json()).data.id as string;
  };
  const joinedGroupId = await createGroup("Members Lounge", "tenant", "open");
  const otherGroupId = await createGroup("Request Corner", "members", "request");
  expect(otherGroupId).not.toBe(joinedGroupId);

  const joined = await request.post(`${community}/groups/${joinedGroupId}/join`, { headers });
  expectStatus(joined, 201);
  expect((await joined.json()).data.state).toBe("active");

  const startsAt = new Date(Date.now() + 2 * 86_400_000).toISOString();
  const endsAt = new Date(Date.now() + 2 * 86_400_000 + 3_600_000).toISOString();
  const event = await request.post(`${community}/events`, {
    headers,
    data: {
      groupId: joinedGroupId, title: "Members Meetup", description: "Monthly gathering",
      startsAt, endsAt, location: "Main hall",
    },
  });
  expectStatus(event, 201);
  expect((await event.json()).data.state).toBe("scheduled");

  const overview = await request.get(overviewURL, { headers });
  expectStatus(overview, 200);
  const overviewData = (await overview.json()).data;
  expect(overviewData.groups).toHaveLength(2);
  expect(overviewData.events).toHaveLength(1);
  expect(overviewData.myMembership.map((member: { groupId: string }) => member.groupId))
    .toEqual([joinedGroupId]);

  writes.length = 0;
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Groups" })).toBeVisible();
  const joinedRow = page.getByRole("row").filter({ hasText: "Members Lounge" });
  await expect(joinedRow).toContainText("Tenant");
  await expect(joinedRow).toContainText("Open");
  await expect(joinedRow).toContainText("Joined");
  const otherRow = page.getByRole("row").filter({ hasText: "Request Corner" });
  await expect(otherRow).toContainText("Members");
  await expect(otherRow).toContainText("Request");
  await expect(otherRow).toContainText("Not joined");
  expect(writes).toEqual([]);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { name: "Grup", exact: true })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Members Lounge" })).toContainText("Bergabung");
  await expect(page.getByRole("row").filter({ hasText: "Request Corner" })).toContainText("Belum bergabung");
  await expect(page.getByText(/Visibilitas dan kebijakan bergabung berasal/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("community-groups-id.png"), fullPage: true });

  await page.route(overviewURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) => response.url() === overviewURL);
  await retry.press("Enter");
  expectStatus(await retried, 200);
  await expect(page.getByRole("row").filter({ hasText: "Members Lounge" })).toBeVisible();

  const outsiderEmail = `groups-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-groups-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Groups outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(overviewURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("moderates a community report from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, {
    community: true, preset: "community",
  });
  const community = `${base}/tenants/${slug}/community`;
  const reportsURL = `${community}/reports?state=open`;
  const path = `/t/${slug}/community/moderation`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${community}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) writes.push(outgoing.method());
  });

  const unauthenticated = await request.get(reportsURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Moderation" })).toBeVisible();
  await expect(page.getByText("No reports", { exact: true })).toBeVisible();
  await expect(page.getByText(/There is no open report to decide/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Record decision" })).toBeDisabled();

  const me = await request.get(`${base}/auth/me`, { headers });
  expectStatus(me, 200);
  const ownerId: string = (await me.json()).data.user.id;

  const learnerEmail = `moderation-learner-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-community-moderation";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Moderation learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  const learnerProfile = await request.get(`${base}/auth/me`, { headers: learnerHeaders });
  expectStatus(learnerProfile, 200);
  const learnerId: string = (await learnerProfile.json()).data.user.id;

  expectStatus(await request.post(`${community}/consents`, {
    headers, data: { userId: learnerId, granted: true },
  }), 201);

  const group = await request.post(`${community}/groups`, {
    headers,
    data: {
      name: "Members Lounge", description: "General discussion",
      joinPolicy: "open", visibility: "tenant",
    },
  });
  expectStatus(group, 201);
  const groupId: string = (await group.json()).data.id;

  const joined = await request.post(`${community}/groups/${groupId}/join`, {
    headers: learnerHeaders,
  });
  expectStatus(joined, 201);
  expect((await joined.json()).data.state).toBe("active");

  const postBody = `Moderation target post ${slug}`;
  const createdPost = await request.post(`${community}/posts`, {
    headers: learnerHeaders, data: { groupId, body: postBody },
  });
  expectStatus(createdPost, 201);
  const postId: string = (await createdPost.json()).data.id;

  const learnerQueue = await request.get(reportsURL, { headers: learnerHeaders });
  expectStatus(learnerQueue, 403);
  expect((await learnerQueue.json()).data).toBeUndefined();

  const filed = await request.post(`${community}/reports`, {
    headers,
    data: { targetType: "post", targetId: postId, reasonCode: "spam", note: "Repeated link" },
  });
  expectStatus(filed, 201);
  const reportId: string = (await filed.json()).data.id;

  writes.length = 0;
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Moderation" })).toBeVisible();
  const queueRow = page.getByRole("row").filter({ hasText: "Spam" });
  await expect(queueRow).toContainText("Repeated link");
  await expect(queueRow).toContainText("Open");
  await expect(
    page.getByText(/A moderation decision is applied to the reported target/),
  ).toBeVisible();
  expect(writes).toEqual([]);

  await page.getByLabel(/Reason/).fill("Repeated commercial link");
  await page.getByRole("button", { name: "Record decision", exact: true }).click();
  await expect(page.getByText(/Report upheld; the target was hidden/)).toBeVisible();
  expect(writes).toEqual(["POST"]);

  await page.reload();
  await expect(page.getByRole("row").filter({ hasText: "Spam" })).toContainText("Resolved");
  writes.length = 0;

  const resolved = await request.get(`${community}/reports?state=resolved`, { headers });
  expectStatus(resolved, 200);
  const resolvedReports = (await resolved.json()).data;
  expect(resolvedReports).toHaveLength(1);
  expect(resolvedReports[0].id).toBe(reportId);
  expect(resolvedReports[0].resolutionAction).toBe("hide");

  const posts = await request.get(`${community}/groups/${groupId}/posts`, { headers });
  expectStatus(posts, 200);
  expect((await posts.json()).data.map((post: { body: string }) => post.body)).not.toContain(postBody);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { name: "Moderasi" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Spam" })).toContainText("Terselesaikan");
  await expect(page.getByText(/Keputusan moderasi diterapkan pada target/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("community-moderation-id.png"), fullPage: true });

  await page.route(reportsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === reportsURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { name: "Moderasi" })).toBeVisible();

  expectStatus(await request.post(`${community}/consents`, {
    headers, data: { userId: ownerId, granted: true },
  }), 201);
  expectStatus(await request.post(`${community}/groups/${groupId}/join`, { headers }), 201);
  const ownerPost = await request.post(`${community}/posts`, {
    headers, data: { groupId, body: `Owner own post ${slug}` },
  });
  expectStatus(ownerPost, 201);
  const ownerPostId: string = (await ownerPost.json()).data.id;
  const ownReport = await request.post(`${community}/reports`, {
    headers: learnerHeaders, data: { targetType: "post", targetId: ownerPostId, reasonCode: "spam" },
  });
  expectStatus(ownReport, 201);
  const ownReportId: string = (await ownReport.json()).data.id;
  const selfModeration = await request.post(`${community}/moderation`, {
    headers,
    data: {
      reportId: ownReportId, targetType: "post", targetId: ownerPostId,
      action: "hide", reason: "Moderating my own post",
    },
  });
  expectStatus(selfModeration, 403);
  const stillOpen = await request.get(reportsURL, { headers });
  expectStatus(stillOpen, 200);
  expect((await stillOpen.json()).data.map((report: { id: string }) => report.id)).toContain(ownReportId);

  const outsiderEmail = `moderation-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-moderation-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Moderation outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(reportsURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads the AI review queue from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, { ai: true });
  const usageURL = `${base}/tenants/${slug}/ai/usage`;
  const path = `/t/${slug}/ai/review`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/ai/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const unauthenticated = await request.get(usageURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const usage = await request.get(usageURL, { headers });
  expectStatus(usage, 200);
  const usageData = (await usage.json()).data;
  expect(usageData.usage.used).toBe(0);
  expect(usageData.usage.refused).toBe(0);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Suggestion queue" })).toBeVisible();
  await expect(page.getByText("Queue not exposed by the API", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Suggestions", exact: true })).toBeVisible();
  await expect(page.getByText("No suggestions to review", { exact: true })).toBeVisible();
  await expect(page.getByText(
    "The AI API has no suggestion queue or decision endpoint, so accept and reject stay disabled.",
    { exact: true },
  ).first()).toBeVisible();
  await expect(page.getByText(/no decision can be recorded from this screen/)).toBeVisible();
  await expect(page.getByText("Review queue is not exposed by the API", { exact: true })).toBeVisible();
  await expect(page.getByText(/implements no suggestion resource/)).toBeVisible();
  await expect(page.getByText(/Required when rejecting; at least 8 characters\./)).toBeVisible();
  await expect(page.getByRole("button", { name: "Accept", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Reject", exact: true })).toBeDisabled();
  expect(writes).toEqual([]);

  const outsiderEmail = `review-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-ai-review-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Review outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(usageURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();

  const unentitled = await provisionWorkspace(request, verifiedOwner);
  const unentitledUsage = await request.get(`${base}/tenants/${unentitled.slug}/ai/usage`, {
    headers: unentitled.headers,
  });
  expectStatus(unentitledUsage, 403);
  expect((await unentitledUsage.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Antrean saran" })).toBeVisible();
  await expect(page.getByText("Antrean tidak disediakan oleh API", { exact: true })).toBeVisible();
  await expect(page.getByText("Tidak ada saran untuk ditinjau", { exact: true })).toBeVisible();
  await expect(page.getByText(/API AI tidak memiliki antrean saran/).first()).toBeVisible();
  await expect(page.getByText("Antrean tinjauan tidak disediakan oleh API", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Terima", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Tolak", exact: true })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("ai-review-mobile-id.png"), fullPage: true });

  await page.route(usageURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === usageURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Antrean saran" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads the AI tutor context from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, { ai: true });
  const usageURL = `${base}/tenants/${slug}/ai/usage`;
  const path = `/t/${slug}/learn/ai`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const unauthenticated = await request.get(usageURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const usage = await request.get(usageURL, { headers });
  expectStatus(usage, 200);
  const usageData = (await usage.json()).data;
  expect(usageData.usage.policyEnabled).toBe(false);
  expect(usageData.usage.used).toBe(0);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Contextual tutor" })).toBeVisible();
  await expect(page.getByText("No messages yet", { exact: true })).toBeVisible();
  await expect(page.getByText(/keeps no readable conversation history/)).toBeVisible();
  await expect(page.getByText("No sources listed", { exact: true })).toBeVisible();
  await expect(page.getByText(/No course context/)).toBeVisible();
  const disabledCopy =
    "AI is disabled by the tenant AI policy. An administrator must enable it before the tutor can answer.";
  await expect(page.getByText(disabledCopy, { exact: true }).first()).toBeVisible();
  await expect(page.locator("#tutor-message")).toBeDisabled();
  await expect(page.getByRole("button", { name: "Send", exact: true })).toBeDisabled();
  await expect(page.getByText(/never grades, changes progress or sends a message/)).toBeVisible();
  expect(writes).toEqual([]);

  const outsiderEmail = `tutor-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-ai-tutor-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Tutor outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(usageURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();

  const unentitled = await provisionWorkspace(request, verifiedOwner);
  const unentitledUsage = await request.get(`${base}/tenants/${unentitled.slug}/ai/usage`, {
    headers: unentitled.headers,
  });
  expectStatus(unentitledUsage, 403);
  expect((await unentitledUsage.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Tutor kontekstual" })).toBeVisible();
  await expect(page.getByText("Belum ada pesan", { exact: true })).toBeVisible();
  await expect(page.getByText(/tidak menyimpan riwayat percakapan yang dapat dibaca/)).toBeVisible();
  await expect(page.getByText(/AI dinonaktifkan berdasarkan kebijakan tenant/).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Kirim", exact: true })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("ai-tutor-mobile-id.png"), fullPage: true });

  await page.route(usageURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === usageURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Tutor kontekstual" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads the AI authoring workspace from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner, { ai: true });
  const usageURL = `${base}/tenants/${slug}/ai/usage`;
  const path = `/t/${slug}/ai/authoring`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const unauthenticated = await request.get(usageURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const usage = await request.get(usageURL, { headers });
  expectStatus(usage, 200);
  const usageData = (await usage.json()).data;
  expect(usageData.usage.used).toBe(0);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Draft assistant" })).toBeVisible();
  await expect(page.getByText("Not started", { exact: true })).toBeVisible();
  await expect(page.getByText(/Output is a draft; nothing is published automatically/)).toBeVisible();
  await expect(page.getByText(/Quota: .*No AI message limit is published/)).toBeVisible();
  await expect(page.getByText("No draft yet", { exact: true })).toBeVisible();
  await expect(page.getByText(/draft id only, so no preview can be shown/)).toBeVisible();
  const insertCopy =
    "The AI API returns a draft id only and has no read or insert endpoint, " +
    "so a draft cannot be previewed or inserted from this screen.";
  await expect(page.getByText(insertCopy, { exact: true }).first()).toBeVisible();
  await expect(page.getByText("No drafts", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Run draft job", exact: true })).toBeDisabled();
  expect(writes).toEqual([]);

  const outsiderEmail = `authoring-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-ai-authoring-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Authoring outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const denied = await request.get(usageURL, { headers: outsider });
  expectStatus(denied, 404);
  expect((await denied.json()).data).toBeUndefined();

  const unentitled = await provisionWorkspace(request, verifiedOwner);
  const unentitledUsage = await request.get(`${base}/tenants/${unentitled.slug}/ai/usage`, {
    headers: unentitled.headers,
  });
  expectStatus(unentitledUsage, 403);
  expect((await unentitledUsage.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Asisten draf" })).toBeVisible();
  await expect(page.getByText("Belum dimulai", { exact: true })).toBeVisible();
  await expect(page.getByText(/tidak memiliki endpoint baca atau sisip/).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Jalankan tugas draf", exact: true })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("ai-authoring-mobile-id.png"), fullPage: true });

  await page.route(usageURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === usageURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Asisten draf" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads and saves account profile and preferences from Go", async ({ page, request }, testInfo) => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  const base = requireLocalTestURL(process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1");
  requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3100");
  const { email, password } = requireCredentials(verifiedOwner);
  const prefsURL = `${base}/account/preferences`;
  const path = "/account/profile";
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/account/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const unauthenticated = await request.get(prefsURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const headers = await signIn(request, base, email, password);
  const prefs = await request.get(prefsURL, { headers });
  expectStatus(prefs, 200);
  const prefsBefore = (await prefs.json()).data.preferences;
  const sessions = await request.get(`${base}/account/sessions`, { headers });
  expectStatus(sessions, 200);
  const sessionsData = (await sessions.json()).data;
  expect(sessionsData.sessions.length).toBeGreaterThanOrEqual(1);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Profile & preferences" })).toBeVisible();
  await expect(page.locator("#main-content").getByText(email, { exact: true })).toBeVisible();
  await expect(page.getByText(/^1 shown$|^\d+ shown$/)).toBeVisible();
  const currentRevoke = page.getByRole("button", { name: "Revoke", exact: true }).first();
  await expect(currentRevoke).toBeDisabled();
  expect(writes).toEqual([]);

  // Toggle email notifications away from the saved value, save, and verify
  // persistence through a fresh REST read; then restore the original value.
  const emailBox = page.getByRole("checkbox", { name: /Email notifications/ });
  await expect(emailBox).toBeVisible();
  const wasChecked = await emailBox.isChecked();
  await emailBox.click();
  await expect(emailBox).toBeChecked({ checked: !wasChecked });
  const savedOnce = page.waitForResponse((response) =>
    response.url() === prefsURL && response.request().method() === "PUT" && response.status() === 200);
  await page.getByRole("button", { name: "Save preferences", exact: true }).click();
  await savedOnce;
  await expect(page.getByText(/Preferences saved/)).toBeVisible();
  const afterSave = await request.get(prefsURL, { headers });
  expectStatus(afterSave, 200);
  expect((await afterSave.json()).data.preferences.emailNotifications).toBe(!wasChecked);

  await emailBox.click();
  const savedTwice = page.waitForResponse((response) =>
    response.url() === prefsURL && response.request().method() === "PUT" && response.status() === 200);
  await page.getByRole("button", { name: "Save preferences", exact: true }).click();
  await savedTwice;
  await expect(page.getByText(/Preferences saved/)).toBeVisible();
  const restored = await request.get(prefsURL, { headers });
  expectStatus(restored, 200);
  expect((await restored.json()).data.preferences.emailNotifications).toBe(wasChecked);
  expect(prefsBefore.emailNotifications).toBe(wasChecked);

  const outsiderEmail = `profile-outsider-${randomUUID().slice(0, 8)}@example.test`;
  const outsiderPassword = "test-password-profile-outsider";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: outsiderPassword, displayName: "Profile outsider" },
  }), 201);
  const outsider = await signIn(request, base, outsiderEmail, outsiderPassword);
  const outsiderPrefs = await request.get(prefsURL, { headers: outsider });
  expectStatus(outsiderPrefs, 200);
  const outsiderData = (await outsiderPrefs.json()).data;
  expect(outsiderData.preferences.locale).toBe("id");
  expect(outsiderData.preferences.timeZone).toBe("Asia/Jakarta");
  expect(outsiderData.preferences.stored).toBe(false);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Profil & preferensi" })).toBeVisible();
  await expect(page.getByText("Perangkat ini")).toBeVisible();
  await expect(page.getByRole("button", { name: "Simpan preferensi", exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("account-profile-mobile-id.png"), fullPage: true });

  await page.route(prefsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === prefsURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Profil & preferensi" })).toBeVisible();

  expect(errors).toEqual([]);
});

test("reads integrations, webhook endpoints and deliveries from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const credsURL = `${base}/tenants/${slug}/integrations/credentials`;
  const endpointsURL = `${base}/tenants/${slug}/integrations/webhooks`;
  const deliveriesURL = `${endpointsURL}/deliveries`;
  const path = `/t/${slug}/integrations`;
  const suffix = randomUUID().slice(0, 8);
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const unauthenticated = await request.get(credsURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const emptyCreds = await request.get(credsURL, { headers });
  expectStatus(emptyCreds, 200);
  expect((await emptyCreds.json()).data.credentials).toEqual([]);
  const emptyEndpoints = await request.get(endpointsURL, { headers });
  expectStatus(emptyEndpoints, 200);
  expect((await emptyEndpoints.json()).data.endpoints).toEqual([]);
  const emptyDeliveries = await request.get(deliveriesURL, { headers });
  expectStatus(emptyDeliveries, 200);
  expect((await emptyDeliveries.json()).data.deliveries).toEqual([]);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Connected services" })).toBeVisible();
  await expect(page.getByText("No webhook endpoints")).toBeVisible();
  await expect(page.getByText("No delivery records")).toBeVisible();
  expect(writes).toEqual([]);

  // API fixtures: one credential, one endpoint, one queued (never sent) delivery.
  const credentialName = `Live import credential ${suffix}`;
  const createdCred = await request.post(credsURL, { headers, data: {
    name: credentialName, scopes: ["import:learning"], idempotencyKey: `cred-${suffix}`,
  } });
  expectStatus(createdCred, 201);
  const credData = (await createdCred.json()).data;
  const credentialId: string = credData.credential.id;
  const credentialSecret: string = credData.secret;
  expect(credentialId).toBeTruthy();
  expect(credentialSecret.length).toBeGreaterThan(0);
  const listedCreds = await request.get(credsURL, { headers });
  expectStatus(listedCreds, 200);
  const listedCredData = (await listedCreds.json()).data;
  expect(listedCredData.credentials).toHaveLength(1);
  expect(listedCredData.credentials[0]).toMatchObject({
    id: credentialId, name: credentialName, scopes: ["import:learning"], revoked: false,
  });
  expect(JSON.stringify(listedCredData)).not.toContain(credentialSecret);

  const endpointURL = `https://hooks.example.test/${suffix}`;
  const createdEndpoint = await request.post(endpointsURL, { headers, data: {
    name: `Live lessons webhook ${suffix}`, url: endpointURL,
    events: ["lesson.completed"], status: "active", idempotencyKey: `wh-${suffix}`,
  } });
  expectStatus(createdEndpoint, 201);
  const endpointData = (await createdEndpoint.json()).data;
  const endpointId: string = endpointData.endpoint.id;
  const endpointSecret: string = endpointData.secret;
  expect(endpointId).toBeTruthy();
  expect(endpointData.endpoint).toMatchObject({
    url: endpointURL, events: ["lesson.completed"], status: "active",
  });
  const listedEndpoints = await request.get(endpointsURL, { headers });
  expectStatus(listedEndpoints, 200);
  expect(JSON.stringify((await listedEndpoints.json()).data)).not.toContain(endpointSecret);

  const queued = await request.post(`${endpointsURL}/${endpointId}/deliveries`, { headers, data: {
    eventId: `evt-${suffix}`, eventType: "lesson.completed", payload: {},
  } });
  expectStatus(queued, 201);
  const queuedData = (await queued.json()).data;
  expect(queuedData.delivery).toMatchObject({
    endpointId, eventId: `evt-${suffix}`, eventType: "lesson.completed", status: "pending",
  });
  const listedDeliveries = await request.get(deliveriesURL, { headers });
  expectStatus(listedDeliveries, 200);
  const deliveriesList = (await listedDeliveries.json()).data.deliveries;
  expect(deliveriesList).toHaveLength(1);
  expect(deliveriesList[0].status).toBe("pending");

  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Connected services" })).toBeVisible();
  await expect(page.getByText(credentialName, { exact: true })).toBeVisible();
  await expect(page.getByText(/Service credential/)).toBeVisible();
  await expect(page.getByText(/Credential recorded/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Verify", exact: true })).toBeDisabled();
  await expect(page.getByText(endpointURL, { exact: true })).toBeVisible();
  await expect(page.getByText("1 subscribed")).toBeVisible();
  await expect(page.getByText("lesson.completed", { exact: true })).toBeVisible();
  await expect(page.getByText(/no delivery worker is connected/i).first()).toBeVisible();
  await expect(page.getByText("Deliveries are recorded, not sent")).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry delivery", exact: true })).toBeDisabled();
  expect(writes).toEqual([]);

  const learnerEmail = `integrations-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-integrations-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Integrations learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  const learnerCreds = await request.get(credsURL, { headers: learnerHeaders });
  expectStatus(learnerCreds, 403);
  expect((await learnerCreds.json()).data).toBeUndefined();

  const outsiderEmail = `integrations-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: learnerPassword, displayName: "Integrations outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, learnerPassword);
  const outsiderCreds = await request.get(credsURL, { headers: outsiderHeaders });
  expectStatus(outsiderCreds, 404);
  expect((await outsiderCreds.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Layanan terhubung" })).toBeVisible();
  await expect(page.getByText(/Kredensial layanan/)).toBeVisible();
  await expect(page.getByText("Endpoint webhook").first()).toBeVisible();
  await expect(page.getByText("Log pengiriman").first()).toBeVisible();
  await expect(page.getByText("Pengiriman dicatat, tidak dikirim")).toBeVisible();
  await expect(page.getByRole("button", { name: "Coba kirim ulang", exact: true })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("integrations-mobile-id.png"), fullPage: true });

  await page.route(credsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === credsURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Layanan terhubung" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("creates, enables and pauses an automation rule from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const rulesURL = `${base}/tenants/${slug}/automations/rules`;
  const path = `/t/${slug}/automation`;
  const suffix = randomUUID().slice(0, 8);
  const ruleName = `Live enrollment reminder ${suffix}`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const unauthenticated = await request.get(rulesURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();
  const emptyRules = await request.get(rulesURL, { headers });
  expectStatus(emptyRules, 200);
  expect((await emptyRules.json()).data.rules).toEqual([]);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Rules" })).toBeVisible();
  await expect(page.getByText("No automation rules")).toBeVisible();
  await expect(page.getByText("A rule stays disabled until an administrator enables it explicitly."))
    .toBeVisible();
  await expect(page.getByText("Enrollment Reminder").first()).toBeVisible();
  expect(writes).toEqual([]);

  // API fixture: a rule is created disabled by default.
  const created = await request.post(rulesURL, { headers, data: {
    template: "enrollment_reminder", name: ruleName, triggerEvent: "enrollment.created",
    filter: {}, action: "Send reminder email", respectOptOut: true,
    idempotencyKey: `rule-${suffix}`,
  } });
  expectStatus(created, 201);
  const ruleData = (await created.json()).data;
  const ruleId: string = ruleData.rule.id;
  expect(ruleId).toBeTruthy();
  expect(ruleData.rule).toMatchObject({
    template: "enrollment_reminder", name: ruleName, triggerEvent: "enrollment.created",
    filter: {}, action: "Send reminder email", enabled: false,
  });
  const listed = await request.get(rulesURL, { headers });
  expectStatus(listed, 200);
  const listedRules = (await listed.json()).data.rules;
  expect(listedRules).toHaveLength(1);
  expect(listedRules[0]).toMatchObject({ id: ruleId, enabled: false });

  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Rules" })).toBeVisible();
  await expect(page.getByText(ruleName, { exact: true }).first()).toBeVisible();
  await expect(page.getByText(/Trigger: enrollment\.created/)).toBeVisible();
  await expect(page.getByText("No filter")).toBeVisible();
  await expect(page.getByText("Send reminder email")).toBeVisible();
  await expect(page.getByText("Disabled", { exact: true })).toBeVisible();
  expect(writes).toEqual([]);

  // Template preview is local configuration only: nothing is scheduled.
  await page.getByRole("combobox", { name: "Template", exact: true }).click();
  await page.getByRole("option", { name: "Enrollment Reminder", exact: true }).click();
  await expect(page.getByText(/Enumerated by the API contract/).first()).toBeVisible();
  expect(writes).toEqual([]);

  // A short reason is rejected client-side before any request is sent.
  await page.locator("#automation-reason").fill("short");
  await page.getByRole("button", { name: "Save rule state", exact: true }).click();
  await expect(page.getByText(/Record a reason of at least 8 characters/).first()).toBeVisible();
  expect(writes).toEqual([]);

  // Enable in the browser: exactly one POST …/enable, flag stored server-side.
  const enableURL = `${rulesURL}/${ruleId}/enable`;
  await page.locator("#automation-reason").fill("Enable for live proof");
  const enabled = page.waitForResponse((response) =>
    response.url() === enableURL && response.status() === 200);
  await page.getByRole("button", { name: "Save rule state", exact: true }).click();
  await enabled;
  await expect(page.getByText(/Rule enabled\. The API stores/).first()).toBeVisible();
  expect(writes).toEqual([`POST ${new URL(enableURL).pathname}`]);
  const afterEnable = await request.get(rulesURL, { headers });
  expectStatus(afterEnable, 200);
  expect((await afterEnable.json()).data.rules[0]).toMatchObject({ id: ruleId, enabled: true });

  // Pause in the browser: exactly one POST …/disable after the reset.
  writes.length = 0;
  await page.getByRole("combobox", { name: "Target state", exact: true }).click();
  await page.getByRole("option", { name: "Paused", exact: true }).click();
  await page.locator("#automation-reason").fill("Pause after proof");
  const disableURL = `${rulesURL}/${ruleId}/disable`;
  const paused = page.waitForResponse((response) =>
    response.url() === disableURL && response.status() === 200);
  await page.getByRole("button", { name: "Save rule state", exact: true }).click();
  await paused;
  await expect(page.getByText(/Rule paused\. The API stores/).first()).toBeVisible();
  expect(writes).toEqual([`POST ${new URL(disableURL).pathname}`]);
  const afterPause = await request.get(rulesURL, { headers });
  expectStatus(afterPause, 200);
  expect((await afterPause.json()).data.rules[0]).toMatchObject({ id: ruleId, enabled: false });
  writes.length = 0;

  const learnerEmail = `automation-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-automation-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Automation learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  const learnerRules = await request.get(rulesURL, { headers: learnerHeaders });
  expectStatus(learnerRules, 403);
  expect((await learnerRules.json()).data).toBeUndefined();

  const outsiderEmail = `automation-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: learnerPassword, displayName: "Automation outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, learnerPassword);
  const outsiderRules = await request.get(rulesURL, { headers: outsiderHeaders });
  expectStatus(outsiderRules, 404);
  expect((await outsiderRules.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Aturan" })).toBeVisible();
  await expect(page.getByText(ruleName, { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Nonaktif", { exact: true }).first()).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Aktifkan atau jeda" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Simpan status aturan", exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("automation-mobile-id.png"), fullPage: true });

  await page.route(rulesURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === rulesURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Aturan" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads automation run history from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const rulesURL = `${base}/tenants/${slug}/automations/rules`;
  const path = `/t/${slug}/automation/runs`;
  const suffix = randomUUID().slice(0, 8);
  const ruleName = `Live runs rule ${suffix}`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  // API fixture: a rule with one recorded run per outcome. A disabled rule
  // records skipped_disabled; an enabled rule with an opted-out recipient
  // records skipped_opt_out; an enabled rule records delivered — but no
  // notification sink is wired, so nothing is ever sent.
  const created = await request.post(rulesURL, { headers, data: {
    template: "due_date_reminder", name: ruleName, triggerEvent: "due_date.approaching",
    filter: {}, action: "Send due-date email", respectOptOut: true,
    idempotencyKey: `runs-rule-${suffix}`,
  } });
  expectStatus(created, 201);
  const ruleId: string = (await created.json()).data.rule.id;
  expect(ruleId).toBeTruthy();
  const runsURL = `${rulesURL}/${ruleId}/runs`;
  const recordRun = async (eventId: string, optedOut: boolean) => {
    const response = await request.post(runsURL, { headers, data: {
      eventId, recipient: "", optedOut,
    } });
    expectStatus(response, 201);
    return (await response.json()).data;
  };
  const disabledRun = await recordRun(`evt-disabled-${suffix}`, false);
  expect(disabledRun.run).toMatchObject({ status: "skipped_disabled" });
  expect(disabledRun.duplicate).toBe(false);
  expectStatus(await request.post(`${rulesURL}/${ruleId}/enable`, { headers, data: {} }), 200);
  const optOutRun = await recordRun(`evt-optout-${suffix}`, true);
  expect(optOutRun.run).toMatchObject({ status: "skipped_opt_out" });
  const deliveredRun = await recordRun(`evt-delivered-${suffix}`, false);
  expect(deliveredRun.run).toMatchObject({ status: "delivered" });
  // Idempotency: the same event returns the existing run, never a second row.
  const duplicateRun = await request.post(runsURL, { headers, data: {
    eventId: `evt-delivered-${suffix}`, recipient: "", optedOut: false,
  } });
  expectStatus(duplicateRun, 200);
  const duplicateData = (await duplicateRun.json()).data;
  expect(duplicateData.duplicate).toBe(true);
  expect(duplicateData.run.id).toBe(deliveredRun.run.id);
  const listedRuns = await request.get(runsURL, { headers });
  expectStatus(listedRuns, 200);
  const runsList = (await listedRuns.json()).data.runs;
  expect(runsList).toHaveLength(3);
  expect(runsList.map((run: { status: string }) => run.status).sort()).toEqual([
    "delivered", "skipped_disabled", "skipped_opt_out",
  ]);

  const unauthenticated = await request.get(runsURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Run history" })).toBeVisible();
  await expect(page.getByText(ruleName, { exact: true }).first()).toBeVisible();
  await expect(page.getByText("delivered", { exact: true })).toBeVisible();
  await expect(page.getByText("skipped_disabled", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("skipped_opt_out", { exact: true }).first()).toBeVisible();
  await expect(page.locator("tbody").getByText("Recorded", { exact: true })).toBeVisible();
  await expect(page.getByText("Skipped — rule disabled")).toBeVisible();
  await expect(page.getByText("Skipped — opt-out")).toBeVisible();
  await expect(page.getByText(/no notification sink is configured, so nothing was sent/))
    .toBeVisible();
  await expect(page.getByText(/no failing-step field/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry run", exact: true })).toBeDisabled();
  expect(writes).toEqual([]);

  const learnerEmail = `runs-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-runs-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Runs learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  const learnerRuns = await request.get(runsURL, { headers: learnerHeaders });
  expectStatus(learnerRuns, 403);
  expect((await learnerRuns.json()).data).toBeUndefined();

  const outsiderEmail = `runs-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: learnerPassword, displayName: "Runs outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, learnerPassword);
  const outsiderRuns = await request.get(runsURL, { headers: outsiderHeaders });
  expectStatus(outsiderRuns, 404);
  expect((await outsiderRuns.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Riwayat eksekusi" })).toBeVisible();
  await expect(page.getByText("Dilewati — aturan nonaktif")).toBeVisible();
  await expect(page.getByText(/bidang langkah gagal/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Jalankan ulang", exact: true })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("runs-mobile-id.png"), fullPage: true });

  await page.route(runsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === runsURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Riwayat eksekusi" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads CSV import mapping and fail-closed jobs from Go", async ({ page, request }, testInfo) => {
  const { base, email, password, slug, headers } = await provisionWorkspace(request, verifiedOwner);
  const jobsURL = `${base}/tenants/${slug}/integrations/csv-jobs`;
  const path = `/t/${slug}/integrations/imports`;
  const suffix = randomUUID().slice(0, 8);
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const unauthenticated = await request.get(jobsURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();
  const emptyJobs = await request.get(jobsURL, { headers });
  expectStatus(emptyJobs, 200);
  expect((await emptyJobs.json()).data.jobs).toEqual([]);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Import mapping" })).toBeVisible();
  await expect(page.getByText("No column mapping returned")).toBeVisible();
  await expect(page.getByText("No import jobs")).toBeVisible();
  await expect(page.getByText("No rejected rows")).toBeVisible();
  await expect(page.getByText("The import sink is not configured")).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry import", exact: true })).toBeDisabled();
  expect(writes).toEqual([]);

  // API fixture: create a users import job, preview one valid and one invalid
  // row, then execute — the wired sink fails closed, so the job is recorded
  // failed and nothing is written.
  const created = await request.post(jobsURL, { headers, data: {
    kind: "import", entity: "users", mapping: { email: "email" },
    idempotencyKey: `csv-import-${suffix}`,
  } });
  expectStatus(created, 201);
  const jobData = (await created.json()).data;
  const jobId: string = jobData.job.id;
  expect(jobId).toBeTruthy();
  expect(jobData.job).toMatchObject({
    kind: "import", entity: "users", state: "draft", totalRows: 0,
  });
  const previewed = await request.post(`${jobsURL}/${jobId}/preview`, { headers, data: {
    rows: [{ email: "csv-valid@example.test" }, { email: "not-an-email" }],
  } });
  expectStatus(previewed, 200);
  expect((await previewed.json()).data.job).toMatchObject({
    state: "previewed", totalRows: 2, validRows: 1, invalidRows: 1, appliedRows: 0,
  });
  const executed = await request.post(`${jobsURL}/${jobId}/execute`, { headers, data: {} });
  expectStatus(executed, 200);
  expect((await executed.json()).data.job).toMatchObject({
    state: "failed", appliedRows: 0,
  });
  const rowsResponse = await request.get(`${jobsURL}/${jobId}/rows`, { headers });
  expectStatus(rowsResponse, 200);
  const rowsList = (await rowsResponse.json()).data.rows;
  expect(rowsList.map((row: { status: string }) => row.status).sort()).toEqual([
    "failed", "invalid",
  ]);
  expect(rowsList.some((row: { error?: string }) =>
    /csv import sink is not configured/.test(row.error ?? ""))).toBe(true);

  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Import mapping" })).toBeVisible();
  // The mapping itself is never returned by a read endpoint: table stays empty.
  await expect(page.getByText("No column mapping returned")).toBeVisible();
  await expect(page.getByText("Import · users")).toBeVisible();
  await expect(page.locator("tbody").getByText("Failed", { exact: true })).toBeVisible();
  await expect(page.getByText("invalid email")).toBeVisible();
  await expect(page.getByText(/csv import sink is not configured/).first()).toBeVisible();
  await expect(page.getByText("The last import job failed")).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry import", exact: true })).toBeDisabled();
  expect(writes).toEqual([]);

  const learnerEmail = `csv-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-csv-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "CSV learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  const learnerJobs = await request.get(jobsURL, { headers: learnerHeaders });
  expectStatus(learnerJobs, 403);
  expect((await learnerJobs.json()).data).toBeUndefined();

  const outsiderEmail = `csv-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: learnerPassword, displayName: "CSV outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, learnerPassword);
  const outsiderJobs = await request.get(jobsURL, { headers: outsiderHeaders });
  expectStatus(outsiderJobs, 404);
  expect((await outsiderJobs.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Pemetaan impor" })).toBeVisible();
  await expect(page.getByText("Tugas impor terakhir gagal")).toBeVisible();
  await expect(page.getByText("Sink impor tidak terkonfigurasi")).toBeVisible();
  await expect(page.getByRole("button", { name: "Coba impor ulang", exact: true })).toBeDisabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("imports-mobile-id.png"), fullPage: true });

  await page.route(jobsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === jobsURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Pemetaan impor" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("declines then accepts a workspace invitation from Go", async ({ page, request }, testInfo) => {
  test.skip(!process.env.PW_INBOX_DIR, "Set PW_INBOX_DIR to the local delivery sink inbox directory.");
  const { base, slug, name, headers } = await provisionWorkspace(request, verifiedOwner);
  const path = "/account/workspaces";
  const suffix = randomUUID().slice(0, 8);
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenant-invitations/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  const recipientEmail = `au03-recipient-${suffix}@example.test`;
  const recipientPassword = "test-password-au03-recipient";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: recipientEmail, password: recipientPassword, displayName: "AU03 recipient" },
  }), 201);
  expectStatus(await request.post(`${base}/auth/email-verification/request`, {
    data: { email: recipientEmail },
  }), 200);
  const code = await inboxCode(process.env.PW_INBOX_DIR!, recipientEmail, "email_verification");
  expectStatus(await request.post(`${base}/auth/email-verification/confirm`, {
    data: { token: code },
  }), 200);
  const recipientHeaders = await signIn(request, base, recipientEmail, recipientPassword);

  const invite = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: recipientEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const invitationId: string = (await invite.json()).data.invitationId;
  expect(invitationId).toBeTruthy();

  const unauthenticated = await request.get(`${base}/account/invitations`);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();
  const unauthenticatedWs = await request.get(`${base}/account/workspaces`);
  expect([401, 403]).toContain(unauthenticatedWs.status());

  const recipientWs = await request.get(`${base}/account/workspaces`, { headers: recipientHeaders });
  expectStatus(recipientWs, 200);
  const recipientWsData = (await recipientWs.json()).data;
  expect(recipientWsData.canCreate).toBe(true);
  expect(recipientWsData.memberships).toEqual([]);
  expect(recipientWsData.invitations.map((item: { id: string }) => item.id)).toContain(invitationId);
  expect(recipientWsData.invitations[0]).toMatchObject({
    tenantName: name, slug, role: "learner", invitedBy: "", status: "pending",
  });

  // An unverified account never sees invitations in the workspaces payload,
  // and the direct invitations endpoint refuses it outright.
  const outsiderEmail = `au03-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: outsiderEmail, role: "learner" },
  }), 201);
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: recipientPassword, displayName: "AU03 outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, recipientPassword);
  const outsiderWs = await request.get(`${base}/account/workspaces`, { headers: outsiderHeaders });
  expectStatus(outsiderWs, 200);
  const outsiderData = (await outsiderWs.json()).data;
  expect(outsiderData.canCreate).toBe(false);
  expect(outsiderData.invitations).toEqual([]);
  const outsiderInvites = await request.get(`${base}/account/invitations`, { headers: outsiderHeaders });
  expectStatus(outsiderInvites, 403);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(recipientEmail);
  await page.locator("#signin-password").fill(recipientPassword);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Workspaces & invitations" })).toBeVisible();
  await expect(page.getByText("No memberships")).toBeVisible();
  await expect(page.getByText(/Invited by Not disclosed as Learner/)).toBeVisible();
  await expect(page.getByRole("link", { name: "Create workspace", exact: true })).toBeVisible();

  const invitationCard = page.locator("section").filter({ hasText: name })
    .filter({ has: page.getByRole("button", { name: "Accept", exact: true }) });
  const declined = page.waitForResponse((response) =>
    response.url().endsWith(`/tenant-invitations/${invitationId}/decline`)
    && response.request().method() === "POST" && response.status() === 200);
  await invitationCard.first().getByRole("button", { name: "Decline", exact: true }).click();
  await declined;
  await expect(page.getByText("Invitation declined. The workspace was not joined.")).toBeVisible();
  const apiPath = new URL(base).pathname;
  expect(writes).toEqual([`POST ${apiPath}/tenant-invitations/${invitationId}/decline`]);

  const afterDecline = await request.get(`${base}/account/invitations`, { headers: recipientHeaders });
  expectStatus(afterDecline, 200);
  expect((await afterDecline.json()).data.invitations.map((item: { id: string }) => item.id))
    .not.toContain(invitationId);

  const reinvite = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: recipientEmail, role: "learner" },
  });
  expectStatus(reinvite, 201);
  const secondId: string = (await reinvite.json()).data.invitationId;
  expect(secondId).not.toBe(invitationId);

  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Workspaces & invitations" })).toBeVisible();
  await expect(page.getByText(/Invited by Not disclosed as Learner/)).toBeVisible();
  writes.length = 0;
  const acceptedCard = page.locator("section").filter({ hasText: name })
    .filter({ has: page.getByRole("button", { name: "Accept", exact: true }) });
  const accepted = page.waitForResponse((response) =>
    response.url().endsWith("/tenant-invitations/accept")
    && response.request().method() === "POST" && response.status() === 200);
  await acceptedCard.first().getByRole("button", { name: "Accept", exact: true }).click();
  await accepted;
  await expect(page.getByText(`You joined ${name}.`)).toBeVisible();
  expect(writes).toEqual([`POST ${apiPath}/tenant-invitations/accept`]);

  const membership = page.getByRole("article").filter({ hasText: name });
  await expect(membership).toBeVisible();
  await expect(membership.getByRole("button", { name: "Open workspace", exact: true })).toBeVisible();
  const joinedWs = await request.get(`${base}/account/workspaces`, { headers: recipientHeaders });
  expectStatus(joinedWs, 200);
  expect((await joinedWs.json()).data.memberships.map((item: { slug: string }) => item.slug))
    .toContain(slug);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Ruang kerja & undangan" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Buka ruang kerja", exact: true }).first()).toBeVisible();
  await expect(page.getByText(/Tidak ada undangan tertunda/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("au03-mobile-id.png"), fullPage: true });

  const workspacesURL = `${base}/account/workspaces`;
  await page.route(workspacesURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === workspacesURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Ruang kerja & undangan" })).toBeVisible();

  expect(errors).toEqual([]);
});

test("blocks direct enrollment when a published prerequisite cannot be verified", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const owner = await signIn(request, base, workspace.email, workspace.password);
  const courseURL = `${base}/tenants/${workspace.slug}/learning/courses/${workspace.courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers: owner, data: {
    title: workspace.course, objective: "Learn after the prerequisite", visibility: "tenant", prerequisite: "Prior course",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 60, blocks: [{ kind: "paragraph", title: "Content", body: "Read this" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, { headers: owner, data: { reason: "Publish prerequisite", confirm: true } }), 200);
  const offering = await request.post(`${base}/tenants/${workspace.slug}/learning/offerings`, { headers: owner, data: {
    courseId: workspace.courseId, mode: "self_paced", timezone: "UTC", capacity: 10, enrollmentPolicy: "open", access: "open",
  } });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;
  const rosterURL = `${base}/tenants/${workspace.slug}/learning/offerings/${offeringId}/enrollments`;
  const email = `prerequisite-${randomUUID().slice(0, 8)}@example.test`;
  const password = "test-password-prerequisite";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email, password, displayName: "Prerequisite learner" } }), 201);
  const invitation = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers: owner, data: { email, role: "learner" } });
  expectStatus(invitation, 201);
  const learner = await signIn(request, base, email, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invitation.json()).data.token } }), 200);

  // Later course edits must not change the prerequisite of this offering.
  expectStatus(await request.put(`${courseURL}/draft`, { headers: owner, data: {
    title: "Revised prerequisite course", objective: "Revised course", visibility: "tenant", prerequisite: "",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 60, blocks: [{ kind: "paragraph", title: "Content", body: "Revised content" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, { headers: owner, data: { reason: "Publish without prerequisite", confirm: true } }), 200);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learn/courses`);
  const card = page.getByRole("listitem").filter({ hasText: workspace.course });
  await expect(card).toContainText("Prerequisite verification unavailable");
  await expect(card).toContainText("Prerequisite verification is unavailable for this offering.");
  expectStatus(await request.post(rosterURL, { headers: learner, data: { learnerEmail: email, action: "enroll" } }), 503);
  expectStatus(await request.post(rosterURL, { headers: owner, data: { learnerEmail: email, action: "enroll" } }), 503);
  expect((await (await request.get(rosterURL, { headers: owner })).json()).data.counts.enrolled).toBe(0);
});

test("publishes a saved workspace announcement to the learner inbox", async ({ page, request, browser }) => {
  const { base, email, password, slug, name, headers } = await provisionWorkspace(request, verifiedOwner);
  const learningURL = `${base}/tenants/${slug}/learning`;
  const ownerErrors: string[] = [];
  page.on("pageerror", (error) => ownerErrors.push(error.message));
  const learnerEmail = `notice-${slug}@example.test`;
  const learnerPassword = "announcement-learner-password";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Announcement learner" },
  }), 201);
  const invite = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invite.json()).data.token },
  }), 200);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: name }).getByRole("button", { name: /open workspace/i }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/t/${slug}/learning/calendar`);
  const publish = page.getByRole("button", { name: "Publish in-app" });
  await expect(publish).toBeDisabled({ timeout: 5000 });
  await expect(page.getByLabel("Scheduled for")).toBeDisabled();
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page.getByLabel("Subject")).toBeFocused();

  const subject = `Study update ${slug}`;
  const body = "Read the updated study guide before your next lesson.";
  await page.getByLabel("Subject").fill("   ");
  await page.getByLabel("Message").fill(body);
  const rejected = page.waitForResponse((response) => response.url() === `${learningURL}/announcements` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Save draft" }).click();
  expect((await rejected).status()).toBe(400);
  await expect(page.getByText("subject is required", { exact: true })).toBeVisible();
  await expect(publish).toBeDisabled();

  await page.getByLabel("Subject").fill(subject);
  await page.getByRole("combobox", { name: "Audience" }).press("Enter");
  await page.getByRole("option", { name: "Learners (1)", exact: true }).click();
  await expect(page.getByText(`${subject} · Learners · 1 eligible member`, { exact: false })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  const saved = page.waitForResponse((response) => response.url() === `${learningURL}/announcements` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Save draft" }).click();
  const savedResponse = await saved;
  expect(savedResponse.status()).toBe(201);
  const { data: { announcement: draft } }: { data: { announcement: { id: string; status: string } } } = await savedResponse.json();
  expect(draft.status).toBe("draft");
  await expect(page.getByText("Announcement saved as a draft. Nothing was sent.")).toBeVisible();

  const learnerCalendar = await request.get(`${learningURL}/calendar`, { headers: learnerHeaders });
  expectStatus(learnerCalendar, 200);
  expect((await learnerCalendar.json()).data).toMatchObject({ announcement: null, audiences: [] });
  const publishURL = `${learningURL}/announcements/${draft.id}/publish`;
  expectStatus(await request.post(publishURL, { headers: learnerHeaders }), 403);
  const before = await request.get(`${learningURL}/notifications`, { headers: learnerHeaders });
  expectStatus(before, 200);
  expect((await before.json()).data.notifications).not.toContainEqual(expect.objectContaining({ title: subject }));

  await page.reload();
  await expect(page.getByLabel("Subject")).toHaveValue(subject);
  await expect(publish).toBeEnabled();
  await page.getByLabel("Message").fill(`${body} Not saved.`);
  await expect(publish).toBeDisabled();
  await page.getByLabel("Message").fill(body);
  const published = page.waitForResponse((response) => response.url() === publishURL && response.request().method() === "POST");
  await publish.press("Enter");
  const publishedResponse = await published;
  expect(publishedResponse.status()).toBe(200);
  expect((await publishedResponse.json()).data).toMatchObject({ status: "published", recipients: 1 });
  await expect(page.getByText("Announcement published in the workspace.")).toBeVisible();
  await expect(publish).toBeDisabled();

  const learnerContext = await browser.newContext({ baseURL: new URL(page.url()).origin, viewport: { width: 390, height: 844 } });
  try {
    const learner = await learnerContext.newPage();
    const pageErrors: string[] = [];
    learner.on("pageerror", (error) => pageErrors.push(error.message));
    await learner.goto("/auth/sign-in");
    await learner.locator("#signin-email").fill(learnerEmail);
    await learner.locator("#signin-password").fill(learnerPassword);
    await learner.getByRole("button", { name: "Continue", exact: true }).click();
    await learner.getByRole("article").filter({ hasText: name }).getByRole("button", { name: /open workspace/i }).click();
    await learner.goto(`/t/${slug}/learn/notifications`);
    const notification = learner.getByRole("listitem").filter({ hasText: subject });
    await expect(notification).toHaveCount(1);
    await expect(notification).toContainText(body);
    await expect(notification).toContainText("Unread");
    const markRead = notification.getByRole("button", { name: "Mark as read" });
    await markRead.click();
    await expect(markRead).toHaveCount(0);
    await learner.reload();
    await expect(notification).toHaveCount(1);
    await expect(notification.getByText("Read", { exact: true })).toBeVisible();
    await expect(markRead).toHaveCount(0);
    expect(await learner.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  } finally {
    await learnerContext.close();
  }
  expect(ownerErrors).toEqual([]);
});

test("reads notifications and respects announcement preferences", async ({ page, request }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const owner = await signIn(request, base, workspace.email, workspace.password);
  const tenantURL = `${base}/tenants/${workspace.slug}`;
  async function addLearner() {
    const email = `notify-${randomUUID().slice(0, 8)}@example.test`;
    const password = "test-password-notifications";
    expectStatus(await request.post(`${base}/auth/register`, { data: { email, password, displayName: "Notification learner" } }), 201);
    const invite = await request.post(`${tenantURL}/invites`, { headers: owner, data: { email, role: "learner" } });
    expectStatus(invite, 201);
    const headers = await signIn(request, base, email, password);
    expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers, data: { token: (await invite.json()).data.token } }), 200);
    return { email, password, headers };
  }
  const learner = await addLearner();
  const second = await addLearner();
  const notificationsURL = `${tenantURL}/learning/notifications`;
  async function publish(subject: string) {
    const draft = await request.post(`${tenantURL}/learning/announcements`, { headers: owner, data: { subject, body: "Read the latest update.", audience: "learners" } });
    expectStatus(draft, 201);
    const response = await request.post(`${tenantURL}/learning/announcements/${(await draft.json()).data.announcement.id}/publish`, { headers: owner });
    expectStatus(response, 200);
    return (await response.json()).data.recipients;
  }
  expect(await publish("First notification")).toBe(2);
  const firstResponse = await request.get(notificationsURL, { headers: learner.headers });
  expectStatus(firstResponse, 200);
  const notificationId: string = (await firstResponse.json()).data.notifications[0].id;
  expectStatus(await request.post(`${notificationsURL}/${notificationId}/read`, { headers: second.headers }), 404);
  expectStatus(await request.put(`${notificationsURL}/preferences/security`, { headers: learner.headers, data: { inApp: false, email: false } }), 403);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(learner.email);
  await page.locator("#signin-password").fill(learner.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learn/notifications`);
  const first = page.getByRole("listitem").filter({ hasText: "First notification" });
  await expect(first).toContainText("Unread");
  const marked = page.waitForResponse((response) => response.url() === `${notificationsURL}/${notificationId}/read` && response.request().method() === "POST");
  await first.getByRole("button", { name: "Mark as read" }).click();
  expect((await marked).status()).toBe(200);
  await expect(first).toContainText("Read");
  await page.reload();
  await expect(first).toContainText("Read");
  await expect(first.getByRole("button", { name: "Mark as read" })).toHaveCount(0);
  const preference = page.getByRole("listitem").filter({ hasText: "Announcement", has: page.getByRole("button", { name: "Toggle in-app" }) });
  await expect(preference).toContainText("In-app: on");
  const saved = page.waitForResponse((response) => response.url() === `${notificationsURL}/preferences/announcement` && response.request().method() === "PUT");
  await preference.getByRole("button", { name: "Toggle in-app" }).click();
  expect((await saved).status()).toBe(200);
  await expect(preference).toContainText("In-app: off");
  await page.reload();
  await expect(preference).toContainText("In-app: off");
  expect(await publish("Second notification")).toBe(1);
  const firstInbox = (await (await request.get(notificationsURL, { headers: learner.headers })).json()).data.notifications;
  const secondInbox = (await (await request.get(notificationsURL, { headers: second.headers })).json()).data.notifications;
  expect(firstInbox.map((item: { title: string }) => item.title)).not.toContain("Second notification");
  expect(secondInbox.map((item: { title: string }) => item.title)).toContain("Second notification");
  await page.reload();
  await expect(page.getByText("Second notification")).toHaveCount(0);
});

test("starts and submits an assessment without exposing unreleased scores", async ({ page, request, browser }) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const owner = await signIn(request, base, workspace.email, workspace.password);
  const learning = `${base}/tenants/${workspace.slug}/learning`;
  const courseURL = `${learning}/courses/${workspace.courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers: owner, data: {
    title: workspace.course, objective: "Assessment course", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true, durationSeconds: 60, blocks: [{ kind: "paragraph", title: "Content", body: "Read this." }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, { headers: owner, data: { reason: "Publish course", confirm: true } }), 200);
  const offering = await request.post(`${learning}/offerings`, { headers: owner, data: { courseId: workspace.courseId, mode: "self_paced", timezone: "UTC", capacity: 10, enrollmentPolicy: "open", access: "open" } });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;
  const question = await request.post(`${learning}/questions`, { headers: owner, data: { courseId: workspace.courseId, kind: "single_choice", prompt: "Which planet is nearest to the Sun?", options: [{ id: "a", label: "Venus" }, { id: "b", label: "Mercury" }], correctOptions: ["b"], points: 5, status: "approved", difficulty: "easy" } });
  expectStatus(question, 201);
  const multi = await request.post(`${learning}/questions`, { headers: owner, data: { courseId: workspace.courseId, kind: "multiple_choice", prompt: "Which are planets?", options: [{ id: "a", label: "Earth" }, { id: "b", label: "Sun" }, { id: "c", label: "Mars" }], correctOptions: ["a", "c"], points: 5, status: "approved", difficulty: "easy" } });
  expectStatus(multi, 201);
  const multiId: string = (await multi.json()).data.question.id;
  const pool = await request.post(`${learning}/pools`, { headers: owner, data: { courseId: workspace.courseId, title: "Browser pool", questionIds: [(await question.json()).data.question.id, multiId] } });
  expectStatus(pool, 201);
  const poolId: string = (await pool.json()).data.pool.id;
  const assessment = await request.post(`${learning}/assessments`, { headers: owner, data: { courseId: workspace.courseId, poolId, title: "Browser assessment", attemptsAllowed: 1, timeLimitMinutes: 30, questionCount: 2, randomize: false, passScore: 80, release: "manual", allowedResources: ["Closed book"], aiRestriction: "AI assistance is disabled" } });
  expectStatus(assessment, 201);
  const assessmentId: string = (await assessment.json()).data.assessment.id;
  expectStatus(await request.post(`${learning}/assessments/${assessmentId}/publish`, { headers: owner, data: { reason: "Publish assessment", confirm: true } }), 200);
  const email = `attempt-${randomUUID().slice(0, 8)}@example.test`;
  const password = "test-password-assessment";
  const registration = await request.post(`${base}/auth/register`, { data: { email, password, displayName: "Assessment learner" } });
  expectStatus(registration, 201);
  const learnerId: string = (await registration.json()).data.user.id;
  const invite = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers: owner, data: { email, role: "learner" } });
  expectStatus(invite, 201);
  const learner = await signIn(request, base, email, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learner, data: { token: (await invite.json()).data.token } }), 200);
  const attemptsURL = `${learning}/assessments/${assessmentId}`;
  expectStatus(await request.get(`${attemptsURL}/attempt`, { headers: learner }), 403);
  expectStatus(await request.get(`${attemptsURL}/result`, { headers: learner }), 403);
  expectStatus(await request.post(`${attemptsURL}/attempts`, { headers: learner }), 403);
  const unregisteredContext = await browser.newContext({ baseURL: process.env.PW_BASE_URL ?? "http://localhost:3100" });
  const unregisteredPage = await unregisteredContext.newPage();
  await unregisteredPage.goto("/auth/sign-in");
  await unregisteredPage.locator("#signin-email").fill(email);
  await unregisteredPage.locator("#signin-password").fill(password);
  await unregisteredPage.getByRole("button", { name: "Continue", exact: true }).click();
  await unregisteredPage.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await unregisteredPage.goto(`/t/${workspace.slug}/learn/assessments/${assessmentId}/attempt`);
  await expect(unregisteredPage.getByText("an active enrollment in this course is required")).toBeVisible();
  await expect(unregisteredPage.getByRole("heading", { name: "Browser assessment" })).toHaveCount(0);
  await unregisteredContext.close();
  expectStatus(await request.post(`${learning}/offerings/${offeringId}/enrollments`, { headers: learner, data: { learnerEmail: email, action: "enroll" } }), 201);
  expectStatus(await request.get(`${attemptsURL}/attempt`, { headers: learner }), 200);
  expectStatus(await request.get(`${attemptsURL}/result`, { headers: learner }), 404);
  const draftOnly = await request.post(`${learning}/assessments`, { headers: owner, data: { courseId: workspace.courseId, poolId, title: "Unpublished assessment", attemptsAllowed: 1, timeLimitMinutes: 30, questionCount: 1, randomize: false, passScore: 80, release: "manual", allowedResources: [], aiRestriction: "AI disabled" } });
  expectStatus(draftOnly, 201);
  const draftId: string = (await draftOnly.json()).data.assessment.id;
  expectStatus(await request.get(`${learning}/assessments/${draftId}/attempt`, { headers: learner }), 404);
  expectStatus(await request.get(`${learning}/assessments/${draftId}/result`, { headers: learner }), 404);
  expectStatus(await request.post(`${learning}/assessments/${draftId}/attempts`, { headers: learner }), 404);

  // Two tabs may start the same sitting together; they must resume one paper.
  const otherEmail = `attempt-race-${randomUUID().slice(0, 8)}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: otherEmail, password, displayName: "Concurrent learner" } }), 201);
  const otherInvite = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers: owner, data: { email: otherEmail, role: "learner" } });
  expectStatus(otherInvite, 201);
  const other = await signIn(request, base, otherEmail, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: other, data: { token: (await otherInvite.json()).data.token } }), 200);
  expectStatus(await request.post(`${learning}/offerings/${offeringId}/enrollments`, { headers: other, data: { learnerEmail: otherEmail, action: "enroll" } }), 201);
  const starts = await Promise.all(Array.from({ length: 4 }, () => request.post(`${attemptsURL}/attempts`, { headers: other })));
  expect(starts.map((response) => response.status())).toEqual([201, 201, 201, 201]);
  const startData = await Promise.all(starts.map(async (response) => (await response.json()).data));
  expect(new Set(startData.map((item) => item.attempt.id)).size).toBe(1);
  const firstPaper = startData[0].paper.map((item: { questionId: string }) => item.questionId);
  for (const item of startData) expect(item.paper.map((answer: { questionId: string }) => answer.questionId)).toEqual(firstPaper);
  const concurrentAttempt: string = startData[0].attempt.id;
  const concurrentQuestion: string = startData[0].paper[0].questionId;
  const update = { answers: [{ questionId: concurrentQuestion, value: "b" }], flagged: [] };
  const [raceSave, raceSubmit] = await Promise.all([
    request.put(`${learning}/attempts/${concurrentAttempt}`, { headers: other, data: update }),
    request.post(`${learning}/attempts/${concurrentAttempt}/submit`, { headers: other, data: update }),
  ]);
  expect([200, 409]).toContain(raceSave.status());
  expectStatus(raceSubmit, 200);
  const afterRace = (await (await request.get(`${attemptsURL}/attempt`, { headers: other })).json()).data;
  expect(afterRace.attempt.state).toBe("graded");
  expect(afterRace.paper.find((item: { questionId: string }) => item.questionId === concurrentQuestion).answer).toEqual(["b"]);
  expectStatus(await request.put(`${learning}/attempts/${concurrentAttempt}`, { headers: other, data: update }), 409);
  expectStatus(await request.get(`${learning}/attempts/${concurrentAttempt}`, { headers: learner }), 403);
  expectStatus(await request.put(`${learning}/attempts/${concurrentAttempt}`, { headers: learner, data: update }), 403);

  // Revocation and an in-flight save share the offering lock. Once revoke
  // succeeds, neither the API nor the browser can expose the active paper.
  const revokedEmail = `attempt-revoke-${randomUUID().slice(0, 8)}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: revokedEmail, password, displayName: "Revoked learner" } }), 201);
  const revokedInvite = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers: owner, data: { email: revokedEmail, role: "learner" } });
  expectStatus(revokedInvite, 201);
  const revoked = await signIn(request, base, revokedEmail, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: revoked, data: { token: (await revokedInvite.json()).data.token } }), 200);
  const rosterURL = `${learning}/offerings/${offeringId}/enrollments`;
  expectStatus(await request.post(rosterURL, { headers: revoked, data: { learnerEmail: revokedEmail, action: "enroll" } }), 201);
  const revokedStart = await request.post(`${attemptsURL}/attempts`, { headers: revoked });
  expectStatus(revokedStart, 201);
  const revokedData = (await revokedStart.json()).data;
  const revokedAttempt: string = revokedData.attempt.id;
  const revokedUpdate = { answers: [{ questionId: revokedData.paper[0].questionId, value: "b" }], flagged: [] };
  const [racingSave, revoke] = await Promise.all([
    request.put(`${learning}/attempts/${revokedAttempt}`, { headers: revoked, data: revokedUpdate }),
    request.post(rosterURL, { headers: owner, data: { learnerEmail: revokedEmail, action: "revoke" } }),
  ]);
  expect([200, 403]).toContain(racingSave.status());
  expectStatus(revoke, 201);
  expectStatus(await request.get(`${attemptsURL}/attempt`, { headers: revoked }), 403);
  expectStatus(await request.get(`${attemptsURL}/result`, { headers: revoked }), 403);
  expectStatus(await request.get(`${learning}/attempts/${revokedAttempt}`, { headers: revoked }), 403);
  expectStatus(await request.put(`${learning}/attempts/${revokedAttempt}`, { headers: revoked, data: revokedUpdate }), 403);
  expectStatus(await request.post(`${learning}/attempts/${revokedAttempt}/submit`, { headers: revoked, data: revokedUpdate }), 403);
  const revokedContext = await browser.newContext({ baseURL: process.env.PW_BASE_URL ?? "http://localhost:3100" });
  const revokedPage = await revokedContext.newPage();
  await revokedPage.goto("/auth/sign-in");
  await revokedPage.locator("#signin-email").fill(revokedEmail);
  await revokedPage.locator("#signin-password").fill(password);
  await revokedPage.getByRole("button", { name: "Continue", exact: true }).click();
  await revokedPage.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await revokedPage.goto(`/t/${workspace.slug}/learn/assessments/${assessmentId}/attempt`);
  await expect(revokedPage.getByText("an active enrollment is required")).toBeVisible();
  await expect(revokedPage.getByText("Which planet is nearest to the Sun?")).toHaveCount(0);
  await revokedContext.close();

  const racingEmail = `attempt-start-race-${randomUUID().slice(0, 8)}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: racingEmail, password, displayName: "Start race learner" } }), 201);
  const racingInvite = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers: owner, data: { email: racingEmail, role: "learner" } });
  expectStatus(racingInvite, 201);
  const racingLearner = await signIn(request, base, racingEmail, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: racingLearner, data: { token: (await racingInvite.json()).data.token } }), 200);
  expectStatus(await request.post(rosterURL, { headers: racingLearner, data: { learnerEmail: racingEmail, action: "enroll" } }), 201);
  const [racingStart, racingRevoke] = await Promise.all([
    request.post(`${attemptsURL}/attempts`, { headers: racingLearner }),
    request.post(rosterURL, { headers: owner, data: { learnerEmail: racingEmail, action: "revoke" } }),
  ]);
  expect([201, 403]).toContain(racingStart.status());
  expectStatus(racingRevoke, 201);
  expectStatus(await request.post(`${attemptsURL}/attempts`, { headers: racingLearner }), 403);
  if (racingStart.status() === 201) expectStatus(await request.get(`${attemptsURL}/attempt`, { headers: racingLearner }), 403);

  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByRole("article").filter({ hasText: workspace.name }).getByRole("button", { name: /open workspace/i }).click();
  await page.goto(`/t/${workspace.slug}/learn/assessments/${assessmentId}/attempt`);
  await expect(page.getByRole("button", { name: "Submit attempt" })).toHaveCount(0);
  const started = page.waitForResponse((response) => response.url() === `${attemptsURL}/attempts` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Start attempt" }).click();
  const startResponse = await started;
  expect(startResponse.status()).toBe(201);
  const startedData = (await startResponse.json()).data;
  const learnerAttempt: string = startedData.attempt.id;
  expect(startedData.paper.map((item: { prompt: string }) => item.prompt)).toEqual(["Which planet is nearest to the Sun?", "Which are planets?"]);
  const initialOrder = startedData.paper.map((item: { questionId: string }) => item.questionId);
  const loadedData = (await (await request.get(`${attemptsURL}/attempt`, { headers: learner })).json()).data;
  expect(loadedData.paper.map((item: { questionId: string }) => item.questionId)).toEqual(initialOrder);
  const attemptURL = `${learning}/attempts/${learnerAttempt}`;
  expectStatus(await request.put(attemptURL, { headers: learner, data: { answers: [{ questionId: multiId, values: ["a", "bad"] }], flagged: [] } }), 400);
  expectStatus(await request.put(attemptURL, { headers: learner, data: { answers: [{ questionId: multiId, values: ["a", "a"] }], flagged: [] } }), 400);
  expectStatus(await request.put(attemptURL, { headers: learner, data: { answers: [{ questionId: multiId, value: "a", values: ["a"] }], flagged: [] } }), 400);
  expectStatus(await request.put(attemptURL, { headers: learner, data: { answers: [{ questionId: multiId, values: [] }], flagged: [] } }), 200);
  await expect(page.getByText("Which planet is nearest to the Sun?")).toBeVisible();
  const questionRows = page.locator("ol > li");
  await expect(questionRows).toHaveCount(2);
  const browserOrder = await questionRows.allTextContents();
  await page.reload();
  await expect(questionRows).toHaveCount(2);
  expect(await questionRows.allTextContents()).toEqual(browserOrder);
  await page.getByLabel("Mercury").check();
  await page.getByLabel("Earth").check();
  await page.getByLabel("Mars").check();
  await page.getByLabel("Flag for review").first().check();
  const saved = page.waitForResponse((response) => /\/learning\/attempts\/[^/]+$/.test(response.url()) && response.request().method() === "PUT");
  await page.getByRole("button", { name: "Save answers" }).click();
  expect((await saved).status()).toBe(200);
  await expect(page.getByText("Answers saved.")).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("Mercury")).toBeChecked();
  await expect(page.getByLabel("Flag for review").first()).toBeChecked();
  await expect(page.getByLabel("Earth")).toBeChecked();
  await expect(page.getByLabel("Mars")).toBeChecked();
  await page.getByLabel("Mars").uncheck();
  await page.getByRole("button", { name: "Save answers" }).click();
  await expect(page.getByText("Answers saved.")).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("Earth")).toBeChecked();
  await expect(page.getByLabel("Mars")).not.toBeChecked();
  await page.getByLabel("Mars").check();
  const submitted = page.waitForResponse((response) => /\/learning\/attempts\/[^/]+\/submit$/.test(response.url()) && response.request().method() === "POST");
  await page.getByRole("button", { name: "Submit attempt" }).click();
  const response = await submitted;
  expect(response.status()).toBe(200);
  const payload = (await response.json()).data;
  expect(payload.attempt.totalScore).toBeNull();
  expect(payload.attempt.objectiveScore).toBeNull();
  expect(payload.attempt.answers[0].awarded).toBeUndefined();
  const result = await request.get(`${attemptsURL}/result`, { headers: learner });
  expectStatus(result, 200);
  const resultData = (await result.json()).data;
  expect(resultData.state).toBe("pending");
  expect(resultData.attempt.totalScore).toBeNull();
  expect(resultData.history[0].totalScore).toBeNull();
  expect(resultData.answers[0].awarded).toBeUndefined();
  await expect(page.getByRole("link", { name: "View result" })).toBeVisible();
  await page.getByRole("link", { name: "View result" }).click();
  await expect(page.getByText(/withheld|pending/i).first()).toBeVisible();
  expectStatus(await request.post(`${attemptsURL}/grades/publish`, { headers: owner, data: { learnerIds: [learnerId], reason: "Release result" } }), 200);
  await page.reload();
  await expect(page.getByText("10 / 10", { exact: true })).toBeVisible();
  const released = (await (await request.get(`${attemptsURL}/result`, { headers: learner })).json()).data;
  expect(released.state).toBe("released");
  expect(released.attempt.totalScore).toBe(10);
  expect(released.answers[0].awarded).toBe(5);
  await page.goto(`/t/${workspace.slug}/learn/assessments/${assessmentId}/attempt`);
  await expect(page.getByRole("link", { name: "View result" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Start attempt" })).toHaveCount(0);

  // A randomized draw also retains its selected order after browser reload.
  const randomized = await request.post(`${learning}/assessments`, { headers: owner, data: { courseId: workspace.courseId, poolId, title: "Randomized assessment", attemptsAllowed: 1, timeLimitMinutes: 30, questionCount: 2, randomize: true, passScore: 80, release: "manual", allowedResources: ["Closed book"], aiRestriction: "AI assistance is disabled" } });
  expectStatus(randomized, 201);
  const randomizedId: string = (await randomized.json()).data.assessment.id;
  const randomURL = `${learning}/assessments/${randomizedId}`;
  expectStatus(await request.post(`${randomURL}/publish`, { headers: owner, data: { reason: "Publish randomized assessment", confirm: true } }), 200);
  await page.goto(`/t/${workspace.slug}/learn/assessments/${randomizedId}/attempt`);
  const randomStarted = page.waitForResponse((response) => response.url() === `${randomURL}/attempts` && response.request().method() === "POST");
  await page.getByRole("button", { name: "Start attempt" }).click();
  const randomResponse = await randomStarted;
  expect(randomResponse.status()).toBe(201);
  const randomPaper: string[] = (await randomResponse.json()).data.paper.map((item: { questionId: string }) => item.questionId);
  await expect(page.locator("ol > li")).toHaveCount(2);
  const randomizedRows = await page.locator("ol > li").allTextContents();
  await page.reload();
  await expect(page.locator("ol > li")).toHaveCount(2);
  expect(await page.locator("ol > li").allTextContents()).toEqual(randomizedRows);
  const resumed = await request.get(`${randomURL}/attempt`, { headers: learner });
  expectStatus(resumed, 200);
  expect((await resumed.json()).data.paper.map((item: { questionId: string }) => item.questionId)).toEqual(randomPaper);
});

test("reads the public storefront catalog from Go", async ({ page, request }, testInfo) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const { email, password, slug, name, courseId } = workspace;
  const headers = await signIn(request, base, email, password);
  const path = `/t/${slug}/commerce`;
  const storefrontURL = `${base}/storefronts/${slug}/products`;
  const productsURL = `${base}/tenants/${slug}/commerce/products`;
  const suffix = randomUUID().slice(0, 8);
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  // The storefront read itself is anonymous: no bearer token still lists the
  // (here empty) catalog, and an unknown slug is a plain 404.
  const anonymousEmpty = await request.get(storefrontURL);
  expectStatus(anonymousEmpty, 200);
  const anonymousData = (await anonymousEmpty.json()).data;
  expect(anonymousData.tenant).toMatchObject({ slug, name });
  expect(anonymousData.products).toEqual([]);
  const unknownStorefront = await request.get(`${base}/storefronts/no-such-workspace-${suffix}/products`);
  expectStatus(unknownStorefront, 404);
  expect((await unknownStorefront.json()).data).toBeUndefined();

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Storefront" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Listings" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Listing detail" })).toBeVisible();
  await expect(page.getByText("Select a listing to inspect its terms.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Policies" })).toBeVisible();
  await expect(page.getByText("Payment gateway not connected")).toBeVisible();
  expect(writes).toEqual([]);

  // API fixture: a real published-course offering, one active listing and one
  // draft listing. Only the active one may appear on the public storefront.
  const courseURL = `${base}/tenants/${slug}/learning/courses/${courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Learn safely", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 120, blocks: [{ kind: "paragraph", title: "Introduction", body: "Learning content" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers, data: { reason: "Publish for offering", confirm: true },
  }), 200);
  const offering = await request.post(`${base}/tenants/${slug}/learning/offerings`, { headers, data: {
    courseId, mode: "cohort", cohort: "Storefront cohort", startAt: "2029-01-10T17:00:00Z",
    endAt: "2029-01-11T03:00:00Z", timezone: "Asia/Jakarta", capacity: 10,
    enrollmentPolicy: "approval", access: "paid",
  } });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;

  const activeTitle = `Paid Course ${suffix}`;
  const active = await request.post(productsURL, { headers, data: {
    offeringId, slug: `paid-course-${suffix}`, title: activeTitle,
    description: "Buy this course", status: "active", priceMinor: 250000, currency: "IDR",
  } });
  expectStatus(active, 201);
  const activeData = (await active.json()).data;
  const activeId: string = activeData.product.id;
  expect(activeData.product).toMatchObject({
    offeringId, slug: `paid-course-${suffix}`, status: "active",
    price: { amountMinor: 250000, currency: "IDR" },
  });
  const draftTitle = `Draft Course ${suffix}`;
  const draft = await request.post(productsURL, { headers, data: {
    offeringId, slug: `draft-course-${suffix}`, title: draftTitle,
    description: "Not yet published", status: "draft", priceMinor: 1000, currency: "IDR",
  } });
  expectStatus(draft, 201);
  const draftId: string = (await draft.json()).data.product.id;

  const anonymousPopulated = await request.get(storefrontURL);
  expectStatus(anonymousPopulated, 200);
  const publicProducts = (await anonymousPopulated.json()).data.products;
  expect(publicProducts.map((product: { id: string }) => product.id)).toEqual([activeId]);
  expect(publicProducts[0]).toMatchObject({
    slug: `paid-course-${suffix}`, title: activeTitle, status: "active",
    price: { amountMinor: 250000, currency: "IDR" },
  });
  const staffProducts = await request.get(productsURL, { headers });
  expectStatus(staffProducts, 200);
  expect((await staffProducts.json()).data.products
    .map((product: { id: string }) => product.id).sort()).toEqual([activeId, draftId].sort());

  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Storefront" })).toBeVisible();
  await expect(page.getByText(activeTitle).first()).toBeVisible();
  await expect(page.getByText("Buy this course")).toBeVisible();
  await expect(page.getByText(/Rp 250\.000/).first()).toBeVisible();
  await expect(page.getByText(/Public catalog/).first()).toBeVisible();
  await expect(page.getByText(new RegExp(`seller ${name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}`))).toBeVisible();
  await expect(page.getByText("Refund terms are not published on the storefront.").first()).toBeVisible();
  await expect(page.getByText(/Purchase cannot complete: no payment provider is selected/)).toBeVisible();
  await expect(page.getByText("Public", { exact: true })).toBeVisible();
  await expect(page.getByText("Price", { exact: true })).toBeVisible();
  await expect(page.getByText(draftTitle)).toHaveCount(0);
  expect(writes).toEqual([]);

  const learnerEmail = `storefront-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-storefront-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Storefront learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  // Staff catalog is owner/admin only; the public read stays available.
  const learnerProducts = await request.get(productsURL, { headers: learnerHeaders });
  expectStatus(learnerProducts, 403);
  expect((await learnerProducts.json()).data).toBeUndefined();
  const learnerPublic = await request.get(storefrontURL, { headers: learnerHeaders });
  expectStatus(learnerPublic, 200);
  expect((await learnerPublic.json()).data.products.map((product: { id: string }) => product.id))
    .toEqual([activeId]);

  const outsiderEmail = `storefront-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: learnerPassword, displayName: "Storefront outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, learnerPassword);
  const outsiderProducts = await request.get(productsURL, { headers: outsiderHeaders });
  expectStatus(outsiderProducts, 404);
  expect((await outsiderProducts.json()).data).toBeUndefined();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Etalase", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Daftar produk" })).toBeVisible();
  await expect(page.getByText("Katalog publik").first()).toBeVisible();
  await expect(page.getByText("Gerbang pembayaran belum terhubung")).toBeVisible();
  await expect(page.getByText("Harga", { exact: true })).toBeVisible();
  await expect(page.getByText("Visibilitas", { exact: true })).toBeVisible();
  await expect(page.getByText("Ketentuan pengembalian dana tidak diterbitkan di etalase.").first()).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("co01-mobile-id.png"), fullPage: true });

  await page.route(storefrontURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === storefrontURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Etalase", exact: true })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("updates a listing price from Go", async ({ page, request }, testInfo) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const { email, password, slug, courseId } = workspace;
  const headers = await signIn(request, base, email, password);
  const path = `/t/${slug}/commerce/listings`;
  const productsURL = `${base}/tenants/${slug}/commerce/products`;
  const suffix = randomUUID().slice(0, 8);
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  // API fixture: a real published-course offering and one active listing.
  const courseURL = `${base}/tenants/${slug}/learning/courses/${courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Learn safely", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 120, blocks: [{ kind: "paragraph", title: "Introduction", body: "Learning content" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers, data: { reason: "Publish for offering", confirm: true },
  }), 200);
  const offering = await request.post(`${base}/tenants/${slug}/learning/offerings`, { headers, data: {
    courseId, mode: "cohort", cohort: "Pricing cohort", startAt: "2029-01-10T17:00:00Z",
    endAt: "2029-01-11T03:00:00Z", timezone: "Asia/Jakarta", capacity: 10,
    enrollmentPolicy: "approval", access: "paid",
  } });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;

  const activeTitle = `Priced Course ${suffix}`;
  const active = await request.post(productsURL, { headers, data: {
    offeringId, slug: `priced-course-${suffix}`, title: activeTitle,
    description: "Priced listing", status: "active", priceMinor: 250000, currency: "IDR",
  } });
  expectStatus(active, 201);
  const activeId: string = (await active.json()).data.product.id;
  const productURL = `${productsURL}/${activeId}`;
  const apiPath = new URL(base).pathname;

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Listings" })).toBeVisible();
  await expect(page.getByText(activeTitle).first()).toBeVisible();
  await expect(page.getByText(/Rp 250\.000/).first()).toBeVisible();
  await expect(page.getByText("Published listing")).toBeVisible();
  await expect(page.getByText("Active", { exact: true }).first()).toBeVisible();
  await expect(page.locator("#listing-price")).toHaveValue("250000");
  await expect(page.getByRole("button", { name: "Save price", exact: true })).toBeEnabled();
  expect(writes).toEqual([]);

  // A negative price is refused by the live action before any API call.
  await page.locator("#listing-price").fill("-100");
  await page.getByRole("button", { name: "Save price", exact: true }).click();
  await expect(page.getByText(/whole number of minor units/)).toBeVisible();
  expect(writes).toEqual([]);

  // A valid save replaces the price server-side; the reason is not stored
  // because the API has no price-change reason field.
  await page.locator("#listing-price").fill("300000");
  await page.locator("#listing-reason").fill("Seasonal repricing");
  await page.getByRole("button", { name: "Save price", exact: true }).click();
  // The screen reloads on save, which unmounts its own confirmation alert;
  // the reloaded row showing the new price is the durable evidence.
  await expect(page.getByText(/Rp 300\.000/).first()).toBeVisible();
  await expect(page.locator("#listing-price")).toHaveValue("300000");
  expect(writes).toEqual([`PUT ${apiPath}/tenants/${slug}/commerce/products/${activeId}`]);

  const staffProducts = await request.get(productsURL, { headers });
  expectStatus(staffProducts, 200);
  const saved = (await staffProducts.json()).data.products
    .find((product: { id: string }) => product.id === activeId);
  expect(saved).toMatchObject({
    offeringId, slug: `priced-course-${suffix}`, title: activeTitle,
    description: "Priced listing",
    status: "active", price: { amountMinor: 300000, currency: "IDR" },
  });

  const learnerEmail = `listing-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-listing-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Listing learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  const learnerProducts = await request.get(productsURL, { headers: learnerHeaders });
  expectStatus(learnerProducts, 403);
  expect((await learnerProducts.json()).data).toBeUndefined();
  const learnerUpdate = await request.put(productURL, { headers: learnerHeaders, data: {
    offeringId, slug: `priced-course-${suffix}`, title: activeTitle,
    description: "Priced listing", status: "active", priceMinor: 1, currency: "IDR",
  } });
  expectStatus(learnerUpdate, 403);
  expect((await learnerUpdate.json()).data).toBeUndefined();

  const outsiderEmail = `listing-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: learnerPassword, displayName: "Listing outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, learnerPassword);
  const outsiderProducts = await request.get(productsURL, { headers: outsiderHeaders });
  expectStatus(outsiderProducts, 404);
  expect((await outsiderProducts.json()).data).toBeUndefined();

  const unauthenticated = await request.get(productsURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  writes.length = 0;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Daftar produk" })).toBeVisible();
  await expect(page.getByText("Harga (satuan minor)")).toBeVisible();
  await expect(page.getByRole("button", { name: "Simpan harga", exact: true })).toBeVisible();
  await expect(page.getByText("Daftar diterbitkan")).toBeVisible();
  await expect(page.getByText(/Rp 300\.000/).first()).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("co04-mobile-id.png"), fullPage: true });

  await page.route(productsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === productsURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Daftar produk" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

async function seedCommerceListing(
  request: APIRequestContext,
  label: string,
  visibility: "tenant" | "private" = "tenant",
) {
  const workspace = await seedWorkspace(request, verifiedOwner, visibility);
  const base = requireLocalTestURL(process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1");
  const { email, password, slug, courseId } = workspace;
  const headers = await signIn(request, base, email, password);
  const suffix = randomUUID().slice(0, 8);
  const courseURL = `${base}/tenants/${slug}/learning/courses/${courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Verify order history", visibility,
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      blocks: [{ kind: "paragraph", title: "Introduction", body: "Learning content" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers, data: { reason: "Publish commerce test course", confirm: true },
  }), 200);
  const offering = await request.post(`${base}/tenants/${slug}/learning/offerings`, { headers, data: {
    courseId, mode: "cohort", cohort: label, startAt: "2029-01-10T17:00:00Z",
    endAt: "2029-01-11T03:00:00Z", timezone: "Asia/Jakarta", capacity: 10,
    enrollmentPolicy: "invite", access: "paid",
  } });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;
  const productTitle = `${label} ${suffix}`;
  const listing = await request.post(`${base}/tenants/${slug}/commerce/products`, { headers, data: {
    offeringId, slug: `commerce-test-${suffix}`, title: productTitle,
    status: "active", priceMinor: 250000, currency: "IDR",
  } });
  expectStatus(listing, 201);
  const productId: string = (await listing.json()).data.product.id;
  return { base, slug, headers, productId, productTitle, email, password };
}

async function inviteCommerceMember(
  request: APIRequestContext,
  { base, slug, headers }: { base: string; slug: string; headers: { Authorization: string } },
  role: "learner" | "finance" = "learner",
) {
  const email = `commerce-${role}-${randomUUID()}@example.test`;
  const password = `test-password-commerce-${role}`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email, password, displayName: `Commerce ${role}` },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email, role },
  });
  expectStatus(invitation, 201);
  const memberHeaders = await signIn(request, base, email, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: memberHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);
  return { email, password, headers: memberHeaders };
}

test("checks out a cart from Go", async ({ page, request }, testInfo) => {
  const workspace = await seedWorkspace(request);
  const base = (process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1").replace(/\/$/, "");
  const { email, password, slug, courseId } = workspace;
  const headers = await signIn(request, base, email, password);
  const path = `/t/${slug}/commerce/checkout`;
  const checkoutURL = `${base}/tenants/${slug}/commerce/checkout`;
  const cartURL = `${base}/tenants/${slug}/commerce/cart`;
  const suffix = randomUUID().slice(0, 8);
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (!outgoing.url().startsWith(`${base}/tenants/${slug}/`)) return;
    if (!["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  // API fixture: a real published-course offering and one active listing.
  const courseURL = `${base}/tenants/${slug}/learning/courses/${courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, { headers, data: {
    title: workspace.course, objective: "Learn safely", visibility: "tenant",
    sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content", required: true,
      durationSeconds: 120, blocks: [{ kind: "paragraph", title: "Introduction", body: "Learning content" }] }] }],
  } }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers, data: { reason: "Publish for offering", confirm: true },
  }), 200);
  const offering = await request.post(`${base}/tenants/${slug}/learning/offerings`, { headers, data: {
    courseId, mode: "cohort", cohort: "Checkout cohort", startAt: "2029-01-10T17:00:00Z",
    endAt: "2029-01-11T03:00:00Z", timezone: "Asia/Jakarta", capacity: 10,
    enrollmentPolicy: "approval", access: "paid",
  } });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;

  const productTitle = `Checkout Course ${suffix}`;
  const product = await request.post(`${base}/tenants/${slug}/commerce/products`, { headers, data: {
    offeringId, slug: `checkout-course-${suffix}`, title: productTitle,
    description: "Checkout listing", status: "active", priceMinor: 250000, currency: "IDR",
  } });
  expectStatus(product, 201);
  const productId: string = (await product.json()).data.product.id;

  // A learner account with the priced listing already in its server cart.
  const learnerEmail = `checkout-learner-${suffix}@example.test`;
  const learnerPassword = "test-password-checkout-learner";
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Checkout learner" },
  }), 201);
  const invitation = await request.post(`${base}/tenants/${slug}/invites`, {
    headers, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invitation, 201);
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: learnerHeaders, data: { token: (await invitation.json()).data.token },
  }), 200);

  const emptyCart = await request.get(cartURL, { headers: learnerHeaders });
  expectStatus(emptyCart, 200);
  expect((await emptyCart.json()).data.cart.items).toEqual([]);

  const added = await request.post(`${cartURL}/items`, {
    headers: learnerHeaders, data: { productId, quantity: 2 },
  });
  expectStatus(added, 201);
  const addedCart = (await added.json()).data.cart;
  expect(addedCart).toMatchObject({ subtotalMinor: 500000, currency: "IDR" });
  expect(addedCart.items).toHaveLength(1);
  expect(String(addedCart.revision)).toMatch(/^[0-9a-f]{64}$/);

  await page.goto(path);
  const signInURL = (url: URL) =>
    url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(learnerEmail);
  await page.locator("#signin-password").fill(learnerPassword);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "Cart and quote" })).toBeVisible();
  await expect(page.getByText(productTitle).first()).toBeVisible();
  await expect(page.getByText(/Quantity 2/).first()).toBeVisible();
  await expect(page.getByText(/Rp 500\.000/).first()).toBeVisible();
  await expect(page.getByText("Server cart total")).toBeVisible();
  await expect(page.getByText("Payment is not connected")).toBeVisible();
  await expect(page.getByRole("button", { name: "Submit checkout", exact: true })).toBeEnabled();
  expect(writes).toEqual([]);

  // Re-reading the server cart is a refresh only: no write, no invented quote.
  // The click reloads the screen (unmounting its own alert), so the durable
  // evidence is the fresh cart GET plus the unchanged totals and zero writes.
  const reRead = page.waitForResponse((response) =>
    response.url() === cartURL && response.status() === 200);
  await page.getByRole("button", { name: "Re-read server cart", exact: true }).click();
  await reRead;
  await expect(page.getByRole("heading", { level: 1, name: "Cart and quote" })).toBeVisible();
  await expect(page.getByText(/Rp 500\.000/).first()).toBeVisible();
  expect(writes).toEqual([]);

  // The browser checkout creates exactly one pending order (stub provider,
  // idempotency key derived from the displayed cart revision).
  await page.getByRole("button", { name: "Submit checkout", exact: true }).click();
  await expect(page.getByText(/is pending/).first()).toBeVisible();
  await expect(page.getByText(/No money has been charged/).first()).toBeVisible();
  await expect(page.getByText("Server receipt")).toBeVisible();
  await expect(page.getByText("pending", { exact: true }).first()).toBeVisible();
  const apiPath = new URL(base).pathname;
  expect(writes).toEqual([`POST ${apiPath}/tenants/${slug}/commerce/checkout`]);

  const receiptOrder = page.getByText(/pending/).first();
  await expect(receiptOrder).toBeVisible();
  const learnerOrders = await request.get(`${base}/tenants/${slug}/commerce/orders`, {
    headers: learnerHeaders,
  });
  expectStatus(learnerOrders, 200);
  const orders = (await learnerOrders.json()).data.orders;
  expect(orders).toHaveLength(1);
  expect(orders[0]).toMatchObject({
    status: "pending", totalMinor: 500000, currency: "IDR",
  });
  const orderId: string = orders[0].id;
  expect(String(orders[0].items[0]?.title)).toContain(productTitle);

  // Status refresh reads the same stored order; no second order is created.
  await page.getByRole("button", { name: "Refresh order status", exact: true }).click();
  await expect(page.getByText(/as last reported by the provider/).first()).toBeVisible();
  const afterRefresh = await request.get(`${base}/tenants/${slug}/commerce/orders`, {
    headers: learnerHeaders,
  });
  expectStatus(afterRefresh, 200);
  expect((await afterRefresh.json()).data.orders).toHaveLength(1);

  // A repeat checkout with the same key and revision is an idempotent reuse.
  const stale = await request.post(checkoutURL, {
    headers: learnerHeaders,
    data: { idempotencyKey: `cart:${addedCart.revision}`, cartRevision: addedCart.revision, provider: "" },
  });
  expectStatus(stale, 200);
  const reusedBody = (await stale.json()).data;
  expect(reusedBody.order.id).toBe(orderId);
  expect(reusedBody.reused).toBe(true);

  // An outsider cannot see the learner's order or cart in this workspace.
  const outsiderEmail = `checkout-outsider-${suffix}@example.test`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email: outsiderEmail, password: learnerPassword, displayName: "Checkout outsider" },
  }), 201);
  const outsiderHeaders = await signIn(request, base, outsiderEmail, learnerPassword);
  const outsiderOrders = await request.get(`${base}/tenants/${slug}/commerce/orders`, {
    headers: outsiderHeaders,
  });
  expectStatus(outsiderOrders, 404);
  expect((await outsiderOrders.json()).data).toBeUndefined();
  const outsiderCart = await request.get(cartURL, { headers: outsiderHeaders });
  expectStatus(outsiderCart, 404);
  expect((await outsiderCart.json()).data).toBeUndefined();

  const unauthenticated = await request.get(cartURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  writes.length = 0;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(page.getByRole("heading", { level: 1, name: "Keranjang dan penawaran" })).toBeVisible();
  await expect(page.getByText("Keranjang", { exact: true })).toBeVisible();
  await expect(page.getByText("Penawaran harga", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Kirim checkout", exact: true })).toBeVisible();
  // Checkout converted the cart, so the reloaded page honestly shows empty.
  await expect(page.getByText("Keranjang kosong")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("co02-mobile-id.png"), fullPage: true });

  await page.route(cartURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const retried = page.waitForResponse((response) =>
    response.url() === cartURL && response.status() === 200);
  await retry.press("Enter");
  await retried;
  await expect(page.getByRole("heading", { level: 1, name: "Keranjang dan penawaran" })).toBeVisible();

  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("reads buyer-scoped order history from Go", async ({ page, request }, testInfo) => {
  const listing = await seedCommerceListing(request, "Order history course");
  const { base, slug, productId, productTitle } = listing;
  const buyer = await inviteCommerceMember(request, listing);
  const peer = await inviteCommerceMember(request, listing);
  const commerceURL = `${base}/tenants/${slug}/commerce`;
  const ordersURL = `${commerceURL}/orders`;
  const path = `/t/${slug}/commerce/my-orders`;
  const writes: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    if (outgoing.url().startsWith(`${commerceURL}/`) && !["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(`${outgoing.method()} ${new URL(outgoing.url()).pathname}`);
    }
  });

  await page.goto(path);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path);
  await page.locator("#signin-email").fill(buyer.email);
  await page.locator("#signin-password").fill(buyer.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
  await expect(page.getByRole("heading", { level: 1, name: "My orders" })).toBeVisible();
  await expect(page.getByText("You have no orders in this workspace.", { exact: true })).toBeVisible();

  const cart = await request.post(`${commerceURL}/cart/items`, {
    headers: buyer.headers, data: { productId, quantity: 1 },
  });
  expectStatus(cart, 201);
  const cartRevision: string = (await cart.json()).data.cart.revision;
  const checkout = await request.post(`${commerceURL}/checkout`, {
    headers: buyer.headers, data: { idempotencyKey: `cart:${cartRevision}`, cartRevision, provider: "" },
  });
  expectStatus(checkout, 201);
  const orderId: string = (await checkout.json()).data.order.id;

  const buyerOrders = await request.get(ordersURL, { headers: buyer.headers });
  expectStatus(buyerOrders, 200);
  const orders = (await buyerOrders.json()).data.orders;
  expect(orders).toHaveLength(1);
  expect(orders[0]).toMatchObject({ id: orderId, status: "pending", totalMinor: 250000, currency: "IDR" });

  const peerOrders = await request.get(ordersURL, { headers: peer.headers });
  expectStatus(peerOrders, 200);
  expect((await peerOrders.json()).data.orders).toEqual([]);
  const staffScope = await request.get(`${ordersURL}?scope=tenant`, { headers: peer.headers });
  expectStatus(staffScope, 403);
  expect((await staffScope.json()).data).toBeUndefined();
  const unauthenticated = await request.get(ordersURL);
  expect([401, 403]).toContain(unauthenticated.status());
  expect((await unauthenticated.json()).data).toBeUndefined();

  const region = page.getByRole("region", { name: "My orders", exact: true });
  const row = region.getByRole("row").filter({ hasText: orderId });
  await page.reload();
  await expect(row.getByText(productTitle, { exact: true })).toBeVisible();
  await expect(row.getByText("Pending payment", { exact: true })).toBeVisible();
  await expect(row.getByRole("cell", { name: "Rp 250.000", exact: true })).toBeVisible();
  await expect(row.getByRole("cell").last()).toHaveText("—");
  await expect(page.getByText(/The commerce API does not expose one/)).toBeVisible();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
  await page.reload();
  const title = page.getByRole("heading", { level: 1, name: "Pesanan saya" });
  const localizedRegion = page.getByRole("region", { name: "Pesanan saya", exact: true });
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  await expect(title).toBeVisible();
  await expect(localizedRegion.getByText("Menunggu pembayaran", { exact: true })).toBeVisible();
  await expect(localizedRegion.getByRole("columnheader", { name: "Kuitansi" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("co03-mobile-id.png"), fullPage: true });

  await page.route(ordersURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const retry = page.getByRole("button", { name: "Coba lagi" });
  await expect(retry).toBeVisible();
  const recovered = page.waitForResponse((response) => response.url() === ordersURL && response.status() === 200);
  await retry.press("Enter");
  await recovered;
  await expect(localizedRegion.getByText(orderId, { exact: true })).toBeVisible();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

async function openCommercePage(page: Page, path: string, account: { email: string; password: string }) {
  await page.goto(path);
  const signInURL = (url: URL) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path;
  await expect(page).toHaveURL(signInURL);
  await page.locator("#signin-email").fill(account.email);
  await page.locator("#signin-password").fill(account.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
}

function waitForCommerceRead(page: Page, url: string) {
  return page.waitForResponse((response) => response.url() === url && response.request().method() === "GET");
}

async function expectEmptySettlementRead(response: Response) {
  expectStatus(response, 200);
  const { data }: { data: CommerceSettlementsDTO } = await response.json();
  expect(data.settlements).toEqual([]);
  expect(data.summary).toMatchObject({ saleMinor: 0, refundMinor: 0, balanceMinor: 0, settlementRows: 0 });
}

function observeCommerce(prefix: string) {
  const writes: string[] = [];
  const errors: string[] = [];
  const observe = (page: Page) => {
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("request", (outgoing) => {
      if (outgoing.url().startsWith(`${prefix}/`) && !["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
        writes.push(`${outgoing.method()} ${outgoing.url()}`);
      }
    });
  };
  return { observe, writes, errors };
}

test("CO-05 reads pending orders and handles settlement failures from Go", async (
  { page, request, browser, baseURL }, testInfo,
) => {
  const listing = await seedCommerceListing(request, "Reconciliation course", "private");
  const { base, slug, productId, productTitle } = listing;
  const learner = await inviteCommerceMember(request, listing);
  const finance = await inviteCommerceMember(request, listing, "finance");
  const commerceURL = `${base}/tenants/${slug}/commerce`;
  const ordersURL = `${commerceURL}/orders?scope=tenant`;
  const settlementsURL = `${commerceURL}/settlements?limit=50`;
  const path = `/t/${slug}/commerce/orders`;
  const { observe, writes, errors } = observeCommerce(commerceURL);
  observe(page);

  const cart = await request.post(`${commerceURL}/cart/items`, {
    headers: learner.headers, data: { productId, quantity: 1 },
  });
  expectStatus(cart, 201);
  const cartRevision: string = (await cart.json()).data.cart.revision;
  const checkout = await request.post(`${commerceURL}/checkout`, {
    headers: learner.headers, data: { idempotencyKey: `cart:${cartRevision}`, cartRevision, provider: "" },
  });
  expectStatus(checkout, 201);
  const { data: { order } }: { data: CommerceCheckoutDTO } = await checkout.json();
  expect(order).toMatchObject({ status: "pending", totalMinor: 250000, currency: "IDR" });
  const orderId = order.id;

  const [ownerOrders, ownerLedger] = await Promise.all([
    waitForCommerceRead(page, ordersURL),
    waitForCommerceRead(page, settlementsURL),
    openCommercePage(page, path, listing),
  ]);
  expectStatus(ownerOrders, 200);
  await expectEmptySettlementRead(ownerLedger);
  const orderRow = (target: Page) => target.getByRole("row").filter({ hasText: orderId });
  const ownerRow = orderRow(page);
  await expect(page.getByRole("heading", { level: 1, name: "Orders & reconciliation" })).toBeVisible();
  await expect(ownerRow.getByText(productTitle, { exact: true })).toBeVisible();
  await expect(ownerRow.getByText("Pending payment", { exact: true })).toBeVisible();
  const noSettlements = page.getByRole("heading", { name: "No settlements", exact: true });
  await expect(noSettlements).toBeVisible();
  await expect(page.getByRole("button", { name: "Record refund", exact: true })).toBeDisabled();
  await expect(page.getByText("No paid order in the returned rows can be refunded.", { exact: true })).toBeVisible();

  await page.route(settlementsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const unavailable = page.getByText("Settlement ledger unavailable", { exact: true });
  await expect(unavailable).toBeVisible();
  await expect(noSettlements).toHaveCount(0);
  await expect(ownerRow.getByText(productTitle, { exact: true })).toBeVisible();
  const retry = page.getByRole("button", { name: "Retry settlement read", exact: true });
  await expect(retry).toBeVisible();
  const [recovered] = await Promise.all([waitForCommerceRead(page, settlementsURL), retry.press("Enter")]);
  await expectEmptySettlementRead(recovered);
  await expect(noSettlements).toBeVisible();
  await expect(unavailable).toHaveCount(0);
  await expect(ownerRow.getByText(productTitle, { exact: true })).toBeVisible();

  // Extra auth contexts stay open until every page is done: this host can
  // close the browser when a context ends under --single-process.
  const financeContext = await browser.newContext({ baseURL });
  const learnerContext = await browser.newContext({ baseURL });
  const financePage = await financeContext.newPage();
  const learnerPage = await learnerContext.newPage();
  try {
    observe(financePage);
    observe(learnerPage);
    const [financeOrders, deniedLedger] = await Promise.all([
      waitForCommerceRead(financePage, ordersURL),
      waitForCommerceRead(financePage, settlementsURL),
      openCommercePage(financePage, path, finance),
    ]);
    expectStatus(financeOrders, 200);
    expectStatus(deniedLedger, 403);
    expect((await deniedLedger.json()).data).toBeUndefined();
    await expect(orderRow(financePage).getByText(productTitle, { exact: true })).toBeVisible();
    await expect(financePage.getByText("Settlement access denied", { exact: true })).toBeVisible();
    await expect(financePage.getByText("Your role cannot request a refund.", { exact: true })).toBeVisible();
    await expect(financePage.getByRole("button", { name: "Record refund", exact: true })).toBeDisabled();

    const [deniedOrders] = await Promise.all([
      waitForCommerceRead(learnerPage, ordersURL), openCommercePage(learnerPage, path, learner),
    ]);
    expectStatus(deniedOrders, 403);
    expect((await deniedOrders.json()).data).toBeUndefined();
    await expect(learnerPage.getByRole("heading", { name: "You do not have access to this area" })).toBeVisible();
    await expect(orderRow(learnerPage)).toHaveCount(0);

    await page.setViewportSize({ width: 390, height: 844 });
    await page.context().addCookies([{ name: "lms.locale", value: "id", url: new URL(page.url()).origin }]);
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("lang", "id");
    await expect(page.getByRole("heading", { level: 1, name: "Pesanan & rekonsiliasi" })).toBeVisible();
    await expect(ownerRow.getByText(productTitle, { exact: true })).toBeVisible();
    await expect(ownerRow.getByText("Menunggu pembayaran", { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Tidak ada penyelesaian", exact: true })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await page.screenshot({ path: testInfo.outputPath("co05-mobile-id.png"), fullPage: true });
  } finally {
    await financeContext.close();
    await learnerContext.close();
  }
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});

test("CO-06 reads the settlement snapshot from Go without sending export requests", async (
  { page, request, browser, baseURL },
) => {
  const workspace = await provisionWorkspace(request, verifiedOwner);
  const { base, slug } = workspace;
  const finance = await inviteCommerceMember(request, workspace, "finance");
  const commerceURL = `${base}/tenants/${slug}/commerce`;
  const settlementsURL = `${commerceURL}/settlements?limit=50`;
  const path = `/t/${slug}/commerce/reports`;
  const { observe, writes, errors } = observeCommerce(commerceURL);
  const exportRequests: string[] = [];
  const observeReport = (target: Page) => {
    observe(target);
    target.on("request", (outgoing) => {
      const { pathname } = new URL(outgoing.url());
      if (pathname.includes(`/tenants/${slug}/`) && /\/exports?(?:\/|$)/.test(pathname)) {
        exportRequests.push(`${outgoing.method()} ${outgoing.url()}`);
      }
    });
  };
  observeReport(page);

  const [ownerLedger] = await Promise.all([
    waitForCommerceRead(page, settlementsURL), openCommercePage(page, path, workspace),
  ]);
  await expectEmptySettlementRead(ownerLedger);
  const snapshot = page.getByRole("heading", { level: 1, name: "Settlement snapshot" });
  const noSettlements = page.getByRole("heading", { name: "No settlements", exact: true });
  const exportButton = page.getByRole("button", { name: "Queue CSV export", exact: true });
  await expect(snapshot).toBeVisible();
  await expect(noSettlements).toBeVisible();
  const exportUnavailable = "There is no commerce export endpoint. No file can be queued.";
  await expect(page.getByText(exportUnavailable, { exact: true })).toBeVisible();
  await expect(exportButton).toBeDisabled();
  await exportButton.click({ force: true });

  await page.route(settlementsURL, (route) => route.abort(), { times: 1 });
  await page.reload();
  const offline = page.getByRole("alert").getByRole("heading", { name: "You are offline", exact: true });
  await expect(offline).toBeVisible();
  await expect(snapshot).toHaveCount(0);
  const retry = page.getByRole("button", { name: "Try again", exact: true });
  await expect(retry).toBeVisible();
  const [recovered] = await Promise.all([waitForCommerceRead(page, settlementsURL), retry.press("Enter")]);
  await expectEmptySettlementRead(recovered);
  await expect(snapshot).toBeVisible();
  await expect(noSettlements).toBeVisible();
  await expect(exportButton).toBeDisabled();

  const financeContext = await browser.newContext({ baseURL });
  const financePage = await financeContext.newPage();
  try {
    observeReport(financePage);
    const [deniedLedger] = await Promise.all([
      waitForCommerceRead(financePage, settlementsURL), openCommercePage(financePage, path, finance),
    ]);
    expectStatus(deniedLedger, 403);
    expect((await deniedLedger.json()).data).toBeUndefined();
    await expect(financePage.getByRole("heading", { name: "You do not have access to this area" })).toBeVisible();
    await expect(financePage.getByRole("heading", { name: "Settlement snapshot", exact: true })).toHaveCount(0);
    await expect(financePage.getByRole("button", { name: "Queue CSV export", exact: true })).toHaveCount(0);
  } finally {
    await financeContext.close();
  }

  expect(exportRequests).toEqual([]);
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
});
