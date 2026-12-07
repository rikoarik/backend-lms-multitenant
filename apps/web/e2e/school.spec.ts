import { expect, test, type Locator, type Page } from "@playwright/test";

const SHOTS = "../../docs/frontend/evidence/FE10/screenshots";

async function asAdmin(page: Page, path: string) {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Rani Prameswari" });
    await page.waitForTimeout(500);
    await page.goto(path);
  }
}

async function asTeacher(page: Page, path: string) {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Sari Wulandari" });
    await page.waitForTimeout(500);
    await page.goto(path);
  }
}

async function asGuardian(page: Page, path: string) {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Nadia Kusuma" });
    await page.waitForTimeout(500);
    await page.goto(path);
  }
}

async function asLearner(page: Page, path: string) {
  await page.goto(path);
  const identity = page.getByLabel("Simulated user identity");
  if (await identity.isVisible().catch(() => false)) {
    await identity.selectOption({ label: "Dimas Aryo" });
    await page.waitForTimeout(500);
    await page.goto(path);
  }
}

function pageOption(page: Page, name: RegExp): Locator {
  // The demo shell also renders a native "Simulated user identity" <select>, so scope
  // custom-dropdown options to the listbox owned by the School/HE screens.
  return page.getByRole("listbox").getByRole("option", { name });
}

async function openCombobox(page: Page, label: string) {
  await page.getByRole("combobox", { name: label }).click();
  await expect(page.getByRole("listbox")).toBeVisible();
}

function main(page: Page) {
  return page.locator("#main-content");
}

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

test("SC-01 academic year shows terms, classes and config rules", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/school/academic");
  await expect(page.getByRole("heading", { level: 1, name: "Academic year" })).toBeVisible();
  await expect(page.getByText("Term 1").first()).toBeVisible();
  await expect(page.getByText("Grade 7A").first()).toBeVisible();
  await expect(page.getByText(/from tenant configuration/i).first()).toBeVisible();
  await openCombobox(page, "Term");
  await expect(pageOption(page, /Term 1/)).toBeVisible();
  await page.keyboard.press("Escape");
  await openCombobox(page, "Class");
  await expect(pageOption(page, /Grade 8B/)).toBeVisible();
  await page.keyboard.press("Escape");
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/sc-01-academic-${testInfo.project.name}.png`, fullPage: true });
});

test("SC-02 roster lists members and placement policy", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/school/roster");
  await expect(page.getByRole("heading", { level: 1, name: "Roster" })).toBeVisible();
  await expect(main(page).getByText("Dimas Aryo").first()).toBeVisible();
  await expect(page.getByText(/exactly one homeroom/i).first()).toBeVisible();
  await expect(page.getByText(/organization-wide|not branch-attributed/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/sc-02-roster-${testInfo.project.name}.png`, fullPage: true });
});

test("SC-02 roster denies a guardian (SC-07 portal is the guardian path)", async ({ page }) => {
  await asGuardian(page, "/t/nusantara/school/roster");
  await expect(page.getByText("You do not have access to this area")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "Roster" })).toHaveCount(0);
});

test("SC-03 attendance correction requires a reason", async ({ page }, testInfo) => {
  await asTeacher(page, "/t/nusantara/school/attendance");
  await expect(page.getByRole("heading", { level: 1, name: "Attendance" })).toBeVisible();
  await expect(page.getByText(/organization-wide|not branch-attributed/i).first()).toBeVisible();
  await openCombobox(page, "Class");
  await expect(pageOption(page, /Grade 7A/)).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByLabel("Reason").fill("");
  await page.getByRole("button", { name: "Record correction" }).click();
  await expect(page.getByText(/Choose a valid state and record a reason/i).first()).toBeVisible();
  await page.getByLabel("Reason").fill("Transport disruption on the way to school");
  await page.getByRole("button", { name: "Record correction" }).click();
  await expect(page.getByText(/Attendance correction recorded/)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/sc-03-attendance-${testInfo.project.name}.png`, fullPage: true });
});

test("SC-04 report card publish is blocked while a subject is ungraded", async ({ page }, testInfo) => {
  await asTeacher(page, "/t/nusantara/school/report-cards");
  await expect(page.getByRole("heading", { level: 1, name: "Report cards" })).toBeVisible();
  await expect(page.getByText(/Eka Putri still has an ungraded subject/i).first()).toBeVisible();
  await openCombobox(page, "Term");
  await expect(pageOption(page, /Term 1/)).toBeVisible();
  await page.keyboard.press("Escape");
  await page.locator("#rc-learner").click();
  await pageOption(page, /Eka Putri/).click();
  await expect(page.getByText(/still has an ungraded subject/i).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Publish card" })).toBeDisabled();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/sc-04-report-cards-${testInfo.project.name}.png`, fullPage: true });
});

test("SC-04 report card publish rejects a short reason before the server check", async ({ page }) => {
  await asTeacher(page, "/t/nusantara/school/report-cards");
  // Default selection is the first learner (Dimas Aryo), so no dropdown interaction is needed.
  await page.getByLabel("Reason").fill("short");
  await page.getByRole("button", { name: "Publish card" }).click();
  await expect(page.getByText(/reason of at least 8 characters/i).first()).toBeVisible();
});

test("SC-05 guardian links require a reason and deny guardians", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/school/guardians");
  await expect(page.getByRole("heading", { level: 1, name: "Guardian links" })).toBeVisible();
  await expect(main(page).getByText("Nadia Kusuma").first()).toBeVisible();
  await page.getByLabel("Reason").fill("short");
  await page.getByRole("button", { name: "Revoke link" }).click();
  await expect(page.getByText(/revocation reason of at least 8 characters/i).first()).toBeVisible();
  await page.getByLabel("Reason").fill("Guardian requested removal after a household change");
  await page.getByRole("button", { name: "Revoke link" }).click();
  await expect(main(page).getByText(/revoked|Revoked/).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/sc-05-guardians-${testInfo.project.name}.png`, fullPage: true });
});

test("SC-05 denies a guardian identity (portal only)", async ({ page }) => {
  await asGuardian(page, "/t/nusantara/school/guardians");
  await expect(page.getByText("You do not have access to this area")).toBeVisible();
});

test("SC-06 tuition lists invoices and aging without card data", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/school/tuition");
  await expect(page.getByRole("heading", { level: 1, name: "Tuition" })).toBeVisible();
  await expect(page.getByText(/No card data is stored/i).first()).toBeVisible();
  await expect(page.getByText("0–30 days").first()).toBeVisible();
  await expect(page.getByText(/organization-wide|not branch-attributed/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/sc-06-tuition-${testInfo.project.name}.png`, fullPage: true });
});

test("SC-06 tuition denies an instructor", async ({ page }) => {
  await asTeacher(page, "/t/nusantara/school/tuition");
  await expect(page.getByText("You do not have access to this area")).toBeVisible();
});

test("SC-07 guardian portal shows only the linked child", async ({ page }, testInfo) => {
  await asGuardian(page, "/t/nusantara/guardian");
  await expect(page.getByRole("heading", { level: 1, name: "Dimas Aryo" })).toBeVisible();
  await expect(page.getByText("Mathematics").first()).toBeVisible();
  await expect(page.getByText("Eka Putri")).toHaveCount(0);
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/sc-07-guardian-${testInfo.project.name}.png`, fullPage: true });
});

test("HE-01 academic programs show credit configuration", async ({ page }, testInfo) => {
  await asAdmin(page, "/t/nusantara/university/academic");
  await expect(page.getByRole("heading", { level: 1, name: "Academic programs" })).toBeVisible();
  await expect(page.getByText("BSc Computer Science").first()).toBeVisible();
  await expect(page.getByText(/credit units/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/he-01-academic-${testInfo.project.name}.png`, fullPage: true });
});

test("HE-01 denies a learner", async ({ page }) => {
  await asLearner(page, "/t/nusantara/university/academic");
  await expect(page.getByText("You do not have access to this area")).toBeVisible();
});

test("HE-02 study offerings list sections and waitlist policy", async ({ page }, testInfo) => {
  await asTeacher(page, "/t/nusantara/university/offerings");
  await expect(page.getByRole("heading", { level: 1, name: "Sections" })).toBeVisible();
  await expect(page.getByText("CS101-A").first()).toBeVisible();
  await expect(page.getByText(/waitlist/i).first()).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/he-02-offerings-${testInfo.project.name}.png`, fullPage: true });
});

test("HE-02 denies a learner", async ({ page }) => {
  await asLearner(page, "/t/nusantara/university/offerings");
  await expect(page.getByText("You do not have access to this area")).toBeVisible();
});
test("HE-03 grade report shows the configured scale and refuses to lock ungraded rows", async ({ page }, testInfo) => {
  await asTeacher(page, "/t/nusantara/university/grades");
  await expect(page.getByRole("heading", { level: 1, name: "Semester grades" })).toBeVisible();
  await expect(page.getByText("CS101-A").first()).toBeVisible();
  await openCombobox(page, "Offering");
  await expect(pageOption(page, /CS101-A/)).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByLabel("Reason").fill("Semester close after moderation");
  await page.getByRole("button", { name: "Lock report" }).click();
  await expect(page.getByText(/needs a score/i)).toBeVisible();
  await assertSingleH1(page);
  await assertNoPageOverflow(page);
  await page.screenshot({ path: `${SHOTS}/he-03-grades-${testInfo.project.name}.png`, fullPage: true });
});
test("HE-03 lock requires a reason before the server check", async ({ page }) => {
  await asTeacher(page, "/t/nusantara/university/grades");
  await page.getByLabel("Reason").fill("short");
  await page.getByRole("button", { name: "Lock report" }).click();
  await expect(page.getByText(/lock reason of at least 8 characters/i).first()).toBeVisible();
});

test("remaining school and university routes render a single h1 without overflow", async ({ page }) => {
  await asAdmin(page, "/t/nusantara/school/roster");
  const routes = [
    "/t/nusantara/school/roster",
    "/t/nusantara/school/guardians",
    "/t/nusantara/school/tuition",
    "/t/nusantara/university/academic",
    "/t/nusantara/university/offerings",
  ];
  for (const route of routes) {
    await page.goto(route);
    await assertSingleH1(page);
    await assertNoPageOverflow(page);
  }
});
