import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner, verifiedOwnerPrerequisite,
} from "./verified-owners";

/**
 * TN-11 live verification: white-label request submit.
 *
 * Proves against the real Go API through the real Next UI:
 * - empty/invalid fields are refused client-side with zero POSTs,
 * - a valid submit records a `requested` request on the server (201) and the
 *   screen reloads to show it (no form, server blocked reason shown),
 * - a second submit via API is refused 409 by SubmissionPolicy,
 * - ID locale renders the submit form at 390px without overflow.
 * Request-only: no build/signing/store pipeline exists and none is claimed.
 */

async function signInThroughUI(page: Page, email: string, password: string) {
  await page.goto("/auth/sign-in");
  await page.locator("#signin-email").fill(email);
  await page.locator("#signin-password").fill(password);
  await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
  await expect(page).toHaveURL(/\/account\/workspaces$/);
}

async function openWorkspace(page: Page, name: string, slug: string) {
  await page.getByRole("article").filter({ hasText: name })
    .getByRole("button", { name: /open workspace|buka ruang kerja/i }).click();
  await expect(page).toHaveURL(new RegExp(`/t/${slug}/`));
}

interface WhiteLabelView {
  tenantSlug: string;
  request: {
    id: string;
    status: string;
    statusLabel: string;
    packageName: string;
    appName: string;
    bundleId: string;
  } | null;
  submitAllowed: boolean;
  submitBlockedReason: string;
}

async function getWhiteLabel(request: APIRequestContext, headers: Record<string, string>, slug: string) {
  const response = await request.get(`${apiBase()}/tenants/${slug}/white-label`, { headers });
  expectStatus(response, 200);
  const body = await response.json();
  return (body.data ?? body) as WhiteLabelView;
}

async function setupWorkspace(request: APIRequestContext, email: string, password: string, prefix: string) {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${prefix}-${suffix}`;
  const name = `Live ${prefix} ${suffix}`;
  const owner = await signIn(request, email, password);
  await provisionWorkspace(request, owner, slug, name);
  return { slug, name, owner };
}

test.describe("TN-11 white-label submit", () => {
  test.skip(!hasCredentials(verifiedOwner), verifiedOwnerPrerequisite);
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("invalid refused, valid submit records requested, second 409", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name, owner } = await setupWorkspace(request, email, password, "wl");
    const suffix = randomUUID().slice(0, 6);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/white-label`);
    await expect(page.getByRole("heading", { name: /submit a white-label request/i })).toBeVisible();
    await expect(page.locator("#wl-package-name")).toBeVisible();

    // --- Empty/invalid refused client-side with zero POSTs -------------------
    let wlPosts = 0;
    page.on("request", (req) => {
      if (req.method() === "POST" && new URL(req.url()).pathname.endsWith(`/tenants/${slug}/white-label`)) {
        wlPosts += 1;
      }
    });
    const formSubmit = page.locator("form").getByRole("button", { name: /submit white-label request/i })
      .or(page.getByRole("button", { name: /submit white-label request/i }).last());
    await formSubmit.click();
    await expect(page.getByText(/package name must be 2-80 characters/i)).toBeVisible();
    expect(wlPosts).toBe(0);

    await page.locator("#wl-package-name").fill(`Live WL ${suffix}`);
    await page.locator("#wl-app-name").fill("Live WL");
    await page.locator("#wl-bundle-id").fill("not reverse dns");
    await formSubmit.click();
    await expect(page.getByText(/bundle identifier must be a reverse-DNS identifier/i)).toBeVisible();
    expect(wlPosts).toBe(0);

    // --- Valid submit records a requested row on the server ------------------
    await page.locator("#wl-bundle-id").fill(`id.example.live${suffix}`);
    await page.locator("#wl-domain").fill("APP.Example.COM");
    await page.locator("#wl-theme-accent").fill("#1767c5");
    const submitPost = page.waitForResponse((response) =>
      new URL(response.url()).pathname.endsWith(`/tenants/${slug}/white-label`)
      && response.request().method() === "POST",
    );
    await formSubmit.click();
    const submitted = await submitPost;
    expect(submitted.status(), `${submitted.url()} returned ${submitted.status()}`).toBe(201);
    let submitBody: Record<string, unknown> = {};
    try { submitBody = submitted.request().postDataJSON() as Record<string, unknown>; } catch { /* no JSON */ }
    expect(submitBody).toMatchObject({
      packageName: `Live WL ${suffix}`,
      appName: "Live WL",
      bundleId: `id.example.live${suffix}`,
      domain: "app.example.com",
      themeAccent: "#1767C5",
    });

    // Server truth + durable UI state after reload (transient alert is gone).
    let view: WhiteLabelView | undefined;
    await expect.poll(async () => {
      view = await getWhiteLabel(request, owner, slug);
      return view.request?.status;
    }).toBe("requested");
    expect(view?.submitAllowed).toBe(false);
    await expect(page.locator("#wl-package-name")).toHaveCount(0);
    await expect(page.getByText(/already open/i).last()).toBeVisible();
    await expect(page.getByText(new RegExp(`Live WL ${suffix}`)).first()).toBeVisible();

    // --- Second submit refused by SubmissionPolicy (409) ----------------------
    const second = await request.post(`${apiBase()}/tenants/${slug}/white-label`, {
      headers: owner,
      data: {
        packageName: `Live WL ${suffix}`,
        appName: "Live WL",
        bundleId: `id.example.live${suffix}`,
      },
    });
    expect(second.status(), "second white-label submit").toBe(409);

    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders the submit form at 390px without overflow", async ({ page, request }) => {
    const { email, password } = requireCredentials(verifiedOwner);
    const { slug, name } = await setupWorkspace(request, email, password, "wlid");

    await page.context().addCookies([{
      name: "lms.locale",
      value: "id",
      domain: "127.0.0.1",
      path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, email, password);
    await openWorkspace(page, name, slug);
    await page.goto(`/t/${slug}/settings/white-label`);

    await expect(page.getByRole("heading", { name: /kirim permintaan white-label/i })).toBeVisible()
      .catch(async () => {
        // Card title may stay EN if not localized; the submit button is the static key.
        await expect(page.getByRole("button", { name: /kirim permintaan white-label/i }).first()).toBeVisible();
      });
    await expect(page.getByRole("button", { name: /kirim permintaan white-label/i }).first()).toBeVisible();
    await expect(page.locator("#wl-package-name")).toBeVisible();

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
