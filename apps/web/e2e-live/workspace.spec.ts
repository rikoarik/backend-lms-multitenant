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
  const createdCourse = await request.post(`${base}/tenants/${slug}/learning/courses`, {
    headers,
    data: { title: course, objective: "Verify the live course catalogue", visibility: "tenant" },
  });
  expectStatus(createdCourse, 201);
  const { data: { course: { id: courseId } } }: { data: { course: { id: string } } } = await createdCourse.json();

  return { email, password, slug, name, course, courseId };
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
  await page.getByRole("combobox", { name: "Branch", exact: true }).click();
  await expect(page.getByRole("option", { name: "Browser test branch" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("row").filter({ hasText: "Browser test branch" })).toBeVisible();
});

test("switches verified workspaces and recovers from a failed switch without exposing another tenant", async ({ page, request }) => {
  const first = await seedWorkspace(request);
  const outsider = await seedWorkspace(request);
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
  await expect(page.getByText("Invitations cannot be listed yet. Contact your workspace administrator for an invitation.")).toBeVisible();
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
  const before = (await (await request.get(courseURL, { headers })).json()).data.course;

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
  const after = (await (await request.get(courseURL, { headers })).json()).data.course;
  expect(after).toMatchObject({ title: "Updated safety course", objective: "Updated objective", locale: "en",
    visibility: "tenant", prerequisite: "Prior learning", completionRule: "Complete lessons" });
  expect(after.sections).toEqual(before.sections);

  const learnerEmail = `course-learner-${randomUUID().slice(0, 8)}@example.test`;
  const learnerPassword = "test-password-course-learner";
  expectStatus(await request.post(`${base}/auth/register`, { data: { email: learnerEmail, password: learnerPassword, displayName: "Learner" } }), 201);
  const invited = await request.post(`${base}/tenants/${workspace.slug}/invites`, { headers, data: { email: learnerEmail, role: "learner" } });
  expectStatus(invited, 201);
  const invitationToken: string = (await invited.json()).data.token;
  const learnerHeaders = await signIn(request, base, learnerEmail, learnerPassword);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, { headers: learnerHeaders, data: { token: invitationToken } }), 200);
  expectStatus(await request.patch(`${courseURL}/draft`, { headers: learnerHeaders, data: { title: "Unauthorized", objective: "Unauthorized" } }), 403);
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
