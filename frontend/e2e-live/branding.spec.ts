import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

interface BrandingSettings {
  terminology: Record<string, string>;
  locale: string;
  timeZone: string;
  productName: string;
}

interface BrandingDTO extends BrandingSettings {
  accent: string;
  onAccent: string;
  updatedAt: string;
}

interface BrandingResponse {
  tenantSlug: string;
  role: string;
  canEdit: boolean;
  branding: BrandingDTO;
}

type BrandingRequest = Omit<BrandingSettings, "terminology"> & {
  accent: string;
  terminology: { key: string; value: string }[];
};

const saveButton = (page: Page) => page.getByRole("button", { name: /save branding|simpan branding/i });
const discardButton = (page: Page) => page.getByRole("button", { name: /discard changes|buang perubahan/i });
const accentInput = (page: Page) => page.getByLabel(/accent hex value|nilai hex aksen/i);

function brandingURL(slug: string) {
  return `${apiBase()}/tenants/${slug}/branding`;
}

function brandingRequest(accent: string, settings: BrandingSettings): BrandingRequest {
  const { terminology, ...rest } = settings;
  return { accent, ...rest, terminology: Object.entries(terminology).map(([key, value]) => ({ key, value })) };
}

async function getBranding(request: APIRequestContext, headers: Record<string, string>, slug: string) {
  const response = await request.get(brandingURL(slug), { headers });
  expectStatus(response, 200);
  const { data }: { data: BrandingResponse } = await response.json();
  expect(data.tenantSlug).toBe(slug);
  return data;
}

async function seedBranding(
  request: APIRequestContext, headers: Record<string, string>, slug: string, settings: BrandingSettings,
) {
  const response = await request.put(brandingURL(slug), { headers, data: brandingRequest("", settings) });
  expectStatus(response, 200);
  const { data }: { data: { branding: BrandingDTO } } = await response.json();
  expect(data.branding).toMatchObject({ accent: "", onAccent: "", ...settings });
}

async function signInThroughUI(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openBranding(page: Page, slug: string) {
  await page.goto(`/t/${slug}/settings/branding`);
  await expect(page.getByRole("heading", { level: 1, name: /branding/i })).toBeVisible();
  await expect(accentInput(page)).toBeVisible();
}

async function saveThroughUI(page: Page, slug: string, expected: BrandingRequest) {
  const path = new URL(brandingURL(slug)).pathname;
  const saved = page.waitForResponse((response) =>
    new URL(response.url()).pathname === path && response.request().method() === "PUT",
  );
  await saveButton(page).click();
  const response = await saved;
  expect(response.status(), `${response.url()} returned ${response.status()}`).toBe(200);
  expect(response.request().postDataJSON()).toEqual(expected);
  const { data }: { data: { branding: BrandingDTO } } = await response.json();
  const timestampLabel = await page.evaluate((stamp) => new Date(stamp).toLocaleString(), data.branding.updatedAt);
  await expect(page.getByText(/^(?:last saved|terakhir disimpan)/i)).toContainText(timestampLabel);
  await expect(accentInput(page)).toHaveValue(data.branding.accent);
  await expect(saveButton(page)).toBeDisabled();
  await expect(discardButton(page)).toBeDisabled();
  return data.branding;
}

const settings = (label: string) => ({
  terminology: { course: `Program ${label}`, teacher: `Mentor ${label}` },
  locale: "en",
  timeZone: "UTC",
  productName: `Product ${label}`,
} satisfies BrandingSettings);

test.describe("TN-05 live branding accent", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3100");
  });

  test("saves and resets only the routed accent using the latest Go settings", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const suffix = randomUUID().slice(0, 8);
    const slug = `live-brand-${suffix}`;
    const secondSlug = `live-brand-two-${suffix}`;
    const secondName = `Live Brand Two ${suffix}`;
    const owner = await signIn(request, email, password);
    await provisionWorkspace(request, owner, slug, `Live Brand ${suffix}`);
    await provisionWorkspace(request, owner, secondSlug, secondName);

    const initial = settings(suffix);
    await seedBranding(request, owner, slug, initial);
    await seedBranding(request, owner, secondSlug, settings(`second ${suffix}`));
    const secondBefore = await getBranding(request, owner, secondSlug);

    await signInThroughUI(page, email, password);
    await page.getByRole("article").filter({ hasText: secondName })
      .getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
    await expect(page).toHaveURL(new RegExp(`/t/${secondSlug}/learning/courses$`));
    await openBranding(page, slug);

    const accent = accentInput(page);
    await expect(accent).toBeEnabled();
    await expect(accent).toHaveValue("");
    await expect(page.locator("#term-course")).toHaveValue(initial.terminology.course);
    await expect(page.locator("#term-course")).toBeDisabled();
    await expect(page.locator("#brand-locale")).toBeDisabled();
    await expect(page.locator("#brand-tz")).toBeDisabled();
    await expect(page.getByText(/only the accent can be edited here|hanya aksen yang dapat diubah di sini/i))
      .toBeVisible();

    const latest = { ...settings(`updated ${suffix}`), locale: "id", timeZone: "Asia/Makassar" };
    await seedBranding(request, owner, slug, latest);
    await expect(page.locator("#term-course")).toHaveValue(initial.terminology.course);

    await accent.fill("#0F62FE");
    await expect(page.getByText(/^(?:contrast passes|kontras lolos)$/i)).toBeVisible();
    const saved = await saveThroughUI(page, slug, brandingRequest("#0f62fe", latest));
    expect(saved).toMatchObject({ accent: "#0f62fe", onAccent: "#ffffff", ...latest });
    expect((await getBranding(request, owner, slug)).branding).toEqual(saved);

    await accent.fill("#0F6B5C");
    await discardButton(page).click();
    await expect(accent).toHaveValue(saved.accent);
    await page.reload();
    await expect(accent).toHaveValue(saved.accent);

    const reset = page.getByRole("button", { name: /use platform default|gunakan bawaan platform/i });
    await reset.click();
    await expect(accent).toHaveValue("");
    await expect(reset).toBeDisabled();
    const cleared = await saveThroughUI(page, slug, brandingRequest("", latest));
    expect(cleared).toMatchObject({ accent: "", onAccent: "", ...latest });
    expect((await getBranding(request, owner, slug)).branding).toEqual(cleared);
    expect(await getBranding(request, owner, secondSlug)).toEqual(secondBefore);

    await accent.fill("#777777");
    await expect(page.getByText(/^(?:contrast check failed|kontras gagal)$/i)).toBeVisible();
    await expect(saveButton(page)).toBeDisabled();
    await expect(page.getByRole("button", { name: /save now|simpan sekarang/i })).toBeDisabled();
    expect((await getBranding(request, owner, slug)).branding).toEqual(cleared);

    const invalid = await request.put(brandingURL(slug), { headers: owner, data: brandingRequest("#777777", latest) });
    expectStatus(invalid, 400);
    expect((await getBranding(request, owner, slug)).branding).toEqual(cleared);
    await discardButton(page).click();
    await expect(accent).toHaveValue("");
    await page.reload();
    await expect(accent).toHaveValue("");
  });

  test("invited learners can read branding but cannot save an accent", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const suffix = randomUUID().slice(0, 8);
    const slug = `live-brand-read-${suffix}`;
    const learnerEmail = `branding-learner-${suffix}@example.test`;
    const learnerPassword = `test-password-${suffix}`;
    const owner = await signIn(request, email, password);
    await provisionWorkspace(request, owner, slug, `Live Brand Read ${suffix}`);
    const stored = settings(suffix);
    await seedBranding(request, owner, slug, stored);
    const before = await getBranding(request, owner, slug);

    const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
      headers: owner, data: { email: learnerEmail, role: "learner" },
    });
    expectStatus(invite, 201);
    const { data }: { data: { invitationId: string; token: string } } = await invite.json();
    expectStatus(await request.post(`${apiBase()}/auth/register`, {
      data: { email: learnerEmail, password: learnerPassword, displayName: "Branding learner" },
    }), 201);
    const learner = await signIn(request, learnerEmail, learnerPassword);
    const acceptURL = `${apiBase()}/tenant-invitations/accept`;
    expectStatus(await request.post(acceptURL, { headers: learner, data: { invitationId: data.invitationId } }), 403);
    const accepted = await request.post(acceptURL, { headers: learner, data: { token: data.token } });
    expectStatus(accepted, 200);
    expect((await accepted.json()).data).toMatchObject({ tenantSlug: slug, role: "learner" });
    expect(await getBranding(request, learner, slug)).toMatchObject({
      role: "learner", canEdit: false, branding: before.branding,
    });

    await signInThroughUI(page, learnerEmail, learnerPassword);
    await openBranding(page, slug);
    await expect(accentInput(page)).toBeDisabled();
    await expect(saveButton(page)).toBeDisabled();
    await expect(page.getByText(/read-only role|peran baca saja/i)).toBeVisible();

    const denied = await request.put(brandingURL(slug), { headers: learner, data: brandingRequest("#0f62fe", stored) });
    expectStatus(denied, 403);
    expect(await getBranding(request, owner, slug)).toEqual(before);
  });
});
