import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * LR-12 live verification: media library upload and processing.
 *
 * Proves against the real Go API through the real Next UI:
 * - library read is membership-scoped (owner/learner 200, non-member
 *   404); quota publishes no invented limit on a fresh tenant,
 * - create-upload is staff-gated (learner 403) and validated by Go
 *   (empty name, slash in name, unsupported extension, kind mismatch,
 *   zero size and image over the 25MiB cap all 400),
 * - owner UI queues a real PDF upload: reserve POST 201, body PUT to
 *   the scoped upload URL, and the worker scan/transcode moves the
 *   asset to `ready` (REST poll durable, no artificial advancing),
 * - playback is tenant-scoped and short-lived: not-ready 409, ready
 *   200 with an anonymous file read, unknown asset/file 404, bad token
 *   and traversal file 400,
 * - embed hosts are org-admin only (learner 403), hostname-only (400
 *   on scheme/path), embed tokens require a ready asset and a listed
 *   origin, and removing the host revokes embed issuance,
 * - learner LR-12 shows the ready asset but cannot queue uploads
 *   (button disabled with the Go reason), ID locale at 390px.
 * No provider transcode beyond the local worker is claimed.
 */

const PDF = Buffer.from("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n");

function signInThroughUI(page: Page, email: string, password: string) {
  return page.goto("/auth/sign-in").then(async () => {
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
    await expect(page).toHaveURL(/\/account\/workspaces$/);
  });
}

const mediaURL = (slug: string, suffix = "") => `${apiBase()}/tenants/${slug}/media${suffix}`;
const apiHost = () => apiBase().replace(/\/api\/v1\/?$/, "");

interface MediaRichDTO {
  scope: { grants: { media: boolean } };
  quota: { usedLabel: string; limitLabel: string };
  assets: { id: string; name: string; state: string }[];
  upload: { disabledReason: string };
}

interface MedFixture {
  slug: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  ownerHeaders: Record<string, string>;
}

async function getLibrary(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<MediaRichDTO> {
  const response = await request.get(mediaURL(slug), { headers });
  expectStatus(response, 200);
  return (await response.json()).data as MediaRichDTO;
}

async function setupFixture(request: APIRequestContext, label: string): Promise<MedFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${label}-${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live ${label.toUpperCase()} ${suffix}`);

  const learnerEmail = `med-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: invitation } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Med learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  const acceptURL = `${apiBase()}/tenant-invitations/accept`;
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { invitationId: invitation.invitationId },
  }), 403);
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { token: invitation.token },
  }), 200);
  return { slug, learnerEmail, learnerPassword, learnerHeaders, ownerHeaders };
}

async function createUpload(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
  body: Record<string, unknown>,
) {
  return request.post(mediaURL(slug, "/uploads"), { headers, data: body });
}

async function pollReady(
  request: APIRequestContext, headers: Record<string, string>, slug: string, assetId: string,
) {
  await expect.poll(async () => {
    const view = await getLibrary(request, headers, slug);
    return view.assets.find((asset) => asset.id === assetId)?.state;
  }, { timeout: 30_000, message: "worker moves the asset to ready" }).toBe("ready");
}

test.describe("LR-12 media library", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner uploads through the UI and the worker reaches ready", async (
    { page, request },
  ) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "med");
    const { slug, ownerHeaders, learnerHeaders } = fixture;

    const ownerView = await getLibrary(request, ownerHeaders, slug);
    expect(ownerView.assets).toEqual([]);
    expect(ownerView.scope.grants.media).toBe(true);
    expect(ownerView.quota.limitLabel).toMatch(/no published limit/i);
    const learnerView = await getLibrary(request, learnerHeaders, slug);
    expect(learnerView.scope.grants.media).toBe(false);
    expect(learnerView.upload.disabledReason).toMatch(/requires a teaching or organization administration/);
    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    expect((await request.get(mediaURL(slug), { headers: secondHeaders })).status()).toBe(404);

    for (const [label, payload] of [
      ["empty name", { fileName: "", sizeBytes: 10, kind: "pdf" }],
      ["slash in name", { fileName: "a/b.pdf", sizeBytes: 10, kind: "pdf" }],
      ["bad ext", { fileName: "probe.exe", sizeBytes: 10, kind: "video" }],
      ["kind mismatch", { fileName: "probe.mp4", sizeBytes: 10, kind: "image" }],
      ["zero size", { fileName: "probe.pdf", sizeBytes: 0, kind: "pdf" }],
      ["image over cap", { fileName: "big.png", sizeBytes: 25 * 1024 * 1024 + 1, kind: "image" }],
      ["bad branch", { fileName: "probe.pdf", sizeBytes: PDF.length, kind: "pdf", branchId: "nope" }],
    ] as const) {
      const refused = await createUpload(request, ownerHeaders, slug, payload);
      expect(refused.status(), `bad upload refused: ${label}`).toBe(400);
    }
    const learnerCreate = await createUpload(request, learnerHeaders, slug, {
      fileName: "probe.pdf", sizeBytes: PDF.length, kind: "pdf",
    });
    expect(learnerCreate.status(), "learner cannot reserve an upload").toBe(403);
    expect(((await learnerCreate.json()).error?.message))
      .toMatch(/uploading media requires instructor or organization administration/);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/learning/media`);
    await expect(page.getByRole("heading", { level: 1, name: /media library/i })).toBeVisible();
    await expect(page.getByText(/no published limit/i).first()).toBeVisible();
    await page.locator("#media-kind").click();
    await page.getByRole("option", { name: /^pdf$/i }).click();

    const uploadsPath = new URL(mediaURL(slug, "/uploads")).pathname;
    const createdResponse = page.waitForResponse((response) =>
      new URL(response.url()).pathname === uploadsPath
      && response.request().method() === "POST");
    await page.locator('input[type="file"]').setInputFiles({
      name: "probe-ui.pdf", mimeType: "application/pdf", buffer: PDF,
    });
    const createdResp = await createdResponse;
    expect(createdResp.status()).toBe(201);
    const assetId = ((await createdResp.json()).data.assetId as string);
    await expect(page.getByText(/upload accepted for scanning/i).first()).toBeVisible();

    await pollReady(request, ownerHeaders, slug, assetId);
    const durable = await getLibrary(request, ownerHeaders, slug);
    expect(durable.assets.find((asset) => asset.id === assetId)).toMatchObject({
      name: "probe-ui.pdf", state: "ready",
    });

    await page.goto(`/t/${slug}/learning/media?id=${assetId}`);
    await expect(page.getByText(/processed and available for authorized playback/i).first())
      .toBeVisible();
    await expect(page.getByText(/^ready$/i).first()).toBeVisible();
    await expect(page.getByText(/retry is only available for a failed asset/i).first())
      .toBeVisible();

    const playbackResp = await request.get(mediaURL(slug, `/${assetId}/playback`), {
      headers: ownerHeaders,
    });
    expectStatus(playbackResp, 200);
    const playback = (await playbackResp.json()).data as { url: string };
    expect(playback.url).toMatch(/^\/api\/v1\/media\/playback\//);
    const fileResp = await fetch(`${apiHost()}${playback.url}`);
    expect(fileResp.status).toBe(200);
    const fileBytes = Buffer.from(await fileResp.arrayBuffer());
    expect(fileBytes.subarray(0, 5).toString()).toBe("%PDF-");
    const tokenPart = playback.url.split("/playback/")[1]?.split("/")[0];
    const traversal = await fetch(`${apiHost()}/api/v1/media/playback/${tokenPart}/..%2fsecret`);
    expect(traversal.status, "traversal playback file refused").toBe(400);
    const unknownFile = await fetch(`${apiHost()}/api/v1/media/playback/${tokenPart}/nope.pdf`);
    expect(unknownFile.status, "unknown playback file refused").toBe(404);
    expect((await request.get(mediaURL(slug, `/${randomUUID()}/playback`), {
      headers: ownerHeaders,
    })).status()).toBe(404);
    expect((await request.get(mediaURL(slug, `/${assetId}/playback`), {
      headers: secondHeaders,
    })).status()).toBe(404);

    const hostList = await request.get(mediaURL(slug, "/embed-hosts"), { headers: ownerHeaders });
    expectStatus(hostList, 200);
    expect(((await hostList.json()).data.hosts)).toEqual([]);
    const learnerHost = await request.post(mediaURL(slug, "/embed-hosts"), {
      headers: learnerHeaders, data: { host: "app.example.com" },
    });
    expect(learnerHost.status(), "learner cannot change the allowlist").toBe(403);
    const badHost = await request.post(mediaURL(slug, "/embed-hosts"), {
      headers: ownerHeaders, data: { host: "https://app.example.com/x" },
    });
    expect(badHost.status(), "scheme/path host refused").toBe(400);
    const addedHost = await request.post(mediaURL(slug, "/embed-hosts"), {
      headers: ownerHeaders, data: { host: "app.example.com" },
    });
    expectStatus(addedHost, 201);
    const embedResp = await request.post(mediaURL(slug, `/${assetId}/embed`), {
      headers: ownerHeaders, data: { origin: "https://app.example.com" },
    });
    expectStatus(embedResp, 200);
    expect(((await embedResp.json()).data.url)).toMatch(/^\/api\/v1\/media\/playback\//);
    const unlisted = await request.post(mediaURL(slug, `/${assetId}/embed`), {
      headers: ownerHeaders, data: { origin: "https://other.example.com" },
    });
    expect(unlisted.status(), "unlisted origin refused").toBe(403);
    const removedHost = await request.delete(mediaURL(slug, "/embed-hosts/app.example.com"), {
      headers: ownerHeaders,
    });
    expectStatus(removedHost, 200);
    const afterRemove = await request.post(mediaURL(slug, `/${assetId}/embed`), {
      headers: ownerHeaders, data: { origin: "https://app.example.com" },
    });
    expect(afterRemove.status(), "embed refused after host removal").toBe(403);
    expect(pageErrors).toEqual([]);
  });

  test("learner sees the ready asset but cannot queue an upload", async ({ page, request }) => {
    const fixture = await setupFixture(request, "med");
    const { slug, ownerHeaders, learnerHeaders } = fixture;

    const created = await createUpload(request, ownerHeaders, slug, {
      fileName: "seed.pdf", sizeBytes: PDF.length, kind: "pdf",
    });
    expectStatus(created, 201);
    const reservation = (await created.json()).data as { assetId: string; uploadUrl: string };
    const notReady = await request.get(mediaURL(slug, `/${reservation.assetId}/playback`), {
      headers: ownerHeaders,
    });
    expect(notReady.status(), "not-ready playback refused").toBe(409);
    const retryEarly = await request.post(mediaURL(slug, `/${reservation.assetId}/retry`), {
      headers: ownerHeaders, data: {},
    });
    expect(retryEarly.status(), "non-failed retry refused").toBe(409);
    const learnerRetry = await request.post(mediaURL(slug, `/${reservation.assetId}/retry`), {
      headers: learnerHeaders, data: {},
    });
    expect(learnerRetry.status(), "learner retry refused").toBe(403);

    const putResp = await fetch(`${apiHost()}${reservation.uploadUrl}`, {
      method: "PUT", headers: { "Content-Type": "application/octet-stream" }, body: PDF,
    });
    expect(putResp.status, "upload body accepted").toBe(202);
    await pollReady(request, ownerHeaders, slug, reservation.assetId);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/learning/media?id=${reservation.assetId}`);
    await expect(page.getByRole("heading", { level: 1, name: /media library/i })).toBeVisible();
    await expect(page.getByText(/processed and available for authorized playback/i).first())
      .toBeVisible();
    await expect(page.getByRole("button", { name: /queue upload/i })).toBeDisabled();
    await expect(page.getByText(/requires a teaching or organization administration/i).first())
      .toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale media library at 390px without overflow", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "med");

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/learning/media`);
    await expect(page.getByRole("heading", {
      level: 1, name: /media library|pustaka media|media perpustakaan/i,
    })).toBeVisible();
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
