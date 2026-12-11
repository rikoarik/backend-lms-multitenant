import { expect, test, type Page } from "@playwright/test";

const SHOTS = "../docs/frontend/evidence/FE04/screenshots";

async function assertSingleH1(page: Page) {
  await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
}

async function assertNoPageOverflow(page: Page) {
  const overflow = await page.evaluate(() => {
    const root = document.documentElement;
    return root.scrollWidth - root.clientWidth;
  });
  expect(overflow, "page-level horizontal overflow").toBeLessThanOrEqual(1);
}

async function asInstructor(page: Page) {
  await page.goto("/t/nusantara/learning/courses");
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Sari Wulandari" });
    await page.waitForTimeout(500);
    await page.goto("/t/nusantara/learning/courses");
  }
  await expect(page.getByRole("heading", { level: 1, name: "Courses" })).toBeVisible();
}

test("LR-01 course catalogue shows scoped courses, validation and notices", async ({ page }, testInfo) => {
  await asInstructor(page);
  await expect(page.getByRole("heading", { name: "Course catalogue" })).toBeVisible();
  await expect(page.getByText("Algebra foundations").first()).toBeVisible();
  await expect(page.getByText("Publish validation")).toBeVisible();
  await expect(page.getByRole("group", { name: "Learning workspace scope" })).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lr-01-courses-${testInfo.project.name}.png`, fullPage: true });
});

test("LR-02 builder requires an explicit save and guards unsaved exit", async ({ page }, testInfo) => {
  await asInstructor(page);
  await page.goto("/t/nusantara/learning/courses/c_algebra/builder");
  await expect(page.getByRole("heading", { level: 1, name: "Algebra foundations" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Outline" })).toBeVisible();
  const title = page.getByLabel("Course title");
  await title.fill("Algebra foundations — revised");
  await page.getByRole("button", { name: "Back to courses" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText("Discard unsaved changes?")).toBeVisible();
  await dialog.getByRole("button", { name: "Discard and leave" }).click();
  await expect(page).toHaveURL(/\/learning\/courses$/);
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lr-02-builder-${testInfo.project.name}.png`, fullPage: true });
});

test("LR-03 version history marks published versions immutable", async ({ page }) => {
  await asInstructor(page);
  await page.goto("/t/nusantara/learning/courses/c_algebra/versions");
  await expect(page.getByRole("heading", { level: 1, name: "Algebra foundations" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Version history" })).toBeVisible();
  await expect(page.getByText("Immutable").first()).toBeVisible();
  await expect(page.getByRole("heading", { name: "Publish a version" })).toBeVisible();
  await expect(page.getByText(/Published versions are immutable/i).first()).toBeVisible();
  await assertNoPageOverflow(page);
});

test("LR-09 evaluation requires a reason to change a recorded grade", async ({ page }, testInfo) => {
  await asInstructor(page);
  await page.goto("/t/nusantara/learning/evaluation");
  await expect(page.getByRole("heading", { level: 1, name: "Evaluation" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Record a grade" })).toBeVisible();
  await page.getByLabel("Awarded points").first().fill("1");
  await page.getByRole("button", { name: "Record grade" }).click();
  await expect(page.getByText(/reason of at least 8 characters/i)).toBeVisible();
  await page.getByLabel("Reason for changing a recorded grade").fill("Second review after moderation");
  await page.getByRole("button", { name: "Record grade" }).click();
  await expect(page.getByText(/Grade recorded/)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lr-09-evaluation-${testInfo.project.name}.png`, fullPage: true });
});

test("LR-12 media never advances to ready without a provider", async ({ page }, testInfo) => {
  await asInstructor(page);
  await page.goto("/t/nusantara/learning/media");
  await expect(page.getByRole("heading", { level: 1, name: "Media library" })).toBeVisible();
  await page.getByLabel("File name").fill("lesson-extra.mp4");
  await page.getByRole("button", { name: "Queue upload" }).click();
  await expect(page.getByText(/provider that is not connected/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lr-12-media-${testInfo.project.name}.png`, fullPage: true });
});

test("remaining learning routes render one h1 without page overflow", async ({ page }) => {
  await asInstructor(page);
  const routes = [
    "/t/nusantara/learning/offerings",
    "/t/nusantara/learning/offerings/off_algebra_jkt/enrollments",
    "/t/nusantara/learning/question-bank",
    "/t/nusantara/learning/assessments",
    "/t/nusantara/learning/assignments",
    "/t/nusantara/learning/grades",
    "/t/nusantara/learning/calendar",
    "/t/nusantara/teach",
  ];
  for (const route of routes) {
    await page.goto(route);
    await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
    await assertNoPageOverflow(page);
  }
});

test("LR-13 certificates render for an owner", async ({ page }, testInfo) => {
  await page.goto("/t/nusantara/learning/certificates");
  await expect(page.getByRole("heading", { level: 1, name: "Certificates" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Certificate records" })).toBeVisible();
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/lr-13-certificates-${testInfo.project.name}.png`, fullPage: true });
});
