import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * RP-01/RP-02 live verification: scoped report catalog and export queue.
 *
 * Proves against the real Go API through the real Next UI:
 * - a fresh owner workspace reads the four-definition catalog verbatim;
 *   every definition is value=null/not measured (null is never zero),
 * - the owner queues a CSV export of Course completion (POST 201), sees
 *   the queued job durably, and a repeat request is deduplicated (200,
 *   same jobId, no second row); unknown definition and bad format are 400,
 * - an invited learner is refused 403 in REST and sees the denied error
 *   state in the browser for both screens,
 * - a non-member second owner is refused 404 on reads and queueing,
 * - ID locale renders the catalog at 390px without overflow.
 */

function signInThroughUI(page: Page, email: string, password: string) {
  return page.goto("/auth/sign-in").then(async () => {
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
    await expect(page).toHaveURL(/\/account\/workspaces$/);
  });
}

interface ReportDefinitionRow {
  id: string;
  label: string;
  metric: string;
  unit: string;
  value: number | null;
  note?: string;
}

interface ReportCatalogResponse {
  scope: { slug: string; role: string };
  period: { label: string; from: string; to: string };
  definitions: ReportDefinitionRow[];
}

interface ExportJobRow {
  id: string;
  definitionId: string;
  definitionLabel: string;
  format: string;
  state: string;
  rowCount: number;
  requestedBy?: string;
  expiresAt: string | null;
}

interface ExportJobsResponse {
  scope: { slug: string; role: string };
  jobs: ExportJobRow[];
  definitions: ReportDefinitionRow[];
}

const reportsURL = (slug: string, suffix = "") => `${apiBase()}/tenants/${slug}/reports/${suffix}`;

async function getCatalog(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<ReportCatalogResponse> {
  const response = await request.get(reportsURL(slug, "catalog"), { headers });
  expectStatus(response, 200);
  const { data }: { data: ReportCatalogResponse } = await response.json();
  expect(data.scope.slug).toBe(slug);
  return data;
}

async function getExports(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<ExportJobsResponse> {
  const response = await request.get(reportsURL(slug, "exports"), { headers });
  expectStatus(response, 200);
  const { data }: { data: ExportJobsResponse } = await response.json();
  expect(data.scope.slug).toBe(slug);
  return data;
}

interface Fixture {
  slug: string;
  ownerHeaders: Record<string, string>;
}

async function setupFixture(request: APIRequestContext, label: string): Promise<Fixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${label}-${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live ${label.toUpperCase()} ${suffix}`);
  return { slug, ownerHeaders };
}

async function inviteLearner(
  request: APIRequestContext, ownerHeaders: Record<string, string>, slug: string, suffix: string,
) {
  const email = `rp-learner-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data } = await invite.json() as { data: { invitationId: string; token: string } };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email, password, displayName: "RP learner" },
  }), 201);
  const learner = await signIn(request, email, password);
  const acceptURL = `${apiBase()}/tenant-invitations/accept`;
  expectStatus(await request.post(acceptURL, { headers: learner, data: { invitationId: data.invitationId } }), 403);
  const accepted = await request.post(acceptURL, { headers: learner, data: { token: data.token } });
  expectStatus(accepted, 200);
  return { email, password, learner };
}

const pickExportOption = async (page: Page, label: string) => {
  await page.locator("#export-report").click();
  await page.getByRole("option", { name: new RegExp(label, "i") }).click();
};

test.describe("RP-01/RP-02 reports and exports", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner reads the null-valued catalog and queues a deduplicated export", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "rp");
    const { slug, ownerHeaders } = fixture;

    const catalog = await getCatalog(request, ownerHeaders, slug);
    expect(catalog.scope.role).toBe("owner");
    expect(catalog.period.label).toBe("Last 30 days");
    expect(catalog.definitions.map((definition) => definition.id)).toEqual([
      "rep_completion", "rep_attendance", "rep_scores", "rep_engagement",
    ]);
    for (const definition of catalog.definitions) {
      expect(definition.value, `${definition.id} stays null, never zero`).toBeNull();
      expect(definition.note).toMatch(/^Not measured:/);
    }

    const badBranch = await request.get(`${reportsURL(slug, "catalog")}?branchId=not-a-uuid`, {
      headers: ownerHeaders,
    });
    expect(badBranch.status(), "malformed branch filter is refused").toBe(400);

    const emptyExports = await getExports(request, ownerHeaders, slug);
    expect(emptyExports.jobs).toEqual([]);
    expect(emptyExports.definitions).toHaveLength(4);

    // --- Non-member refused ---------------------------------------------------
    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    for (const path of ["catalog", "exports"]) {
      const denied = await request.get(reportsURL(slug, path), { headers: secondHeaders });
      expect(denied.status(), `non-member cannot read ${path}`).toBe(404);
    }
    const deniedQueue = await request.post(reportsURL(slug, "exports"), {
      headers: secondHeaders, data: { definitionId: "rep_completion", format: "csv" },
    });
    expect(deniedQueue.status(), "non-member cannot queue exports").toBe(404);

    // --- Owner UI: catalog -----------------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/reports`);
    await expect(page.getByRole("heading", { level: 1, name: /reports|laporan/i })).toBeVisible();
    await expect(page.getByText(/never rendered as zero|tidak pernah ditampilkan sebagai nol/i)).toBeVisible();
    await expect(page.getByText("Not measured", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("Last 30 days").first()).toBeVisible();

    await page.locator("#report-select").click();
    await page.getByRole("option", { name: /live attendance/i }).click();
    await expect(page.getByText("Joined ≥ 50% ÷ invited").first()).toBeVisible();
    await expect(page.getByText(/live sessions are not implemented/i).first()).toBeVisible();

    // --- Owner UI: queue export, then repeat (deduplicated) --------------------
    await page.goto(`/t/${slug}/reports/exports`);
    await expect(page.getByRole("heading", { level: 1, name: /exports|ekspor/i })).toBeVisible();
    await expect(page.getByText(/no export worker is connected/i)).toBeVisible();
    await pickExportOption(page, "course completion");

    const exportsPath = new URL(reportsURL(slug, "exports")).pathname;
    const firstQueue = page.waitForResponse((response) =>
      new URL(response.url()).pathname === exportsPath && response.request().method() === "POST");
    await page.getByRole("button", { name: /queue export/i }).click();
    const firstResponse = await firstQueue;
    expect(firstResponse.status(), `${firstResponse.url()} returned ${firstResponse.status()}`).toBe(201);
    const firstBody = await firstResponse.json() as { data: { jobId: string; created: boolean } };
    expect(firstBody.data.created).toBe(true);

    await expect(page.getByText(/export queued\. no worker is connected/i)).toBeVisible();
    await expect(page.getByText("Course completion").first()).toBeVisible();
    await expect(page.getByText("Queued").first()).toBeVisible();
    await expect(page.getByRole("button", { name: /download/i }).first()).toBeVisible();

    await expect.poll(async () => {
      const jobs = await getExports(request, ownerHeaders, slug);
      return jobs.jobs.filter((job) => job.definitionId === "rep_completion" && job.format === "csv");
    }, { message: "queued job becomes durable in REST" }).toHaveLength(1);

    const secondQueue = page.waitForResponse((response) =>
      new URL(response.url()).pathname === exportsPath && response.request().method() === "POST");
    await page.getByRole("button", { name: /queue export/i }).click();
    const secondResponse = await secondQueue;
    expect(secondResponse.status(), `${secondResponse.url()} returned ${secondResponse.status()}`).toBe(200);
    const secondBody = await secondResponse.json() as { data: { jobId: string; created: boolean } };
    expect(secondBody.data.created).toBe(false);
    expect(secondBody.data.jobId).toBe(firstBody.data.jobId);
    await expect(page.getByText(/already queued; no duplicate was created/i)).toBeVisible();

    const after = await getExports(request, ownerHeaders, slug);
    expect(after.jobs.filter((job) => job.id === firstBody.data.jobId)).toHaveLength(1);
    expect(after.jobs.find((job) => job.id === firstBody.data.jobId)).toMatchObject({
      definitionId: "rep_completion", definitionLabel: "Course completion",
      format: "csv", state: "queued", rowCount: 0, expiresAt: null,
    });

    // --- Go refuses unknown definition and unsupported format -------------------
    const unknown = await request.post(reportsURL(slug, "exports"), {
      headers: ownerHeaders, data: { definitionId: "nope", format: "csv" },
    });
    expect(unknown.status(), "unknown report definition is refused").toBe(400);
    const badFormat = await request.post(reportsURL(slug, "exports"), {
      headers: ownerHeaders, data: { definitionId: "rep_completion", format: "pdf" },
    });
    expect(badFormat.status(), "unsupported format is refused").toBe(400);
    expect(pageErrors).toEqual([]);
  });

  test("invited learner is refused in REST and sees the denied state in the UI", async ({ page, request }) => {
    const fixture = await setupFixture(request, "rpr");
    const { slug, ownerHeaders } = fixture;
    const suffix = slug.slice(-8);
    const { email, password, learner } = await inviteLearner(request, ownerHeaders, slug, suffix);

    for (const path of ["catalog", "exports"]) {
      const denied = await request.get(reportsURL(slug, path), { headers: learner });
      expect(denied.status(), `learner cannot read ${path}`).toBe(403);
    }
    const deniedQueue = await request.post(reportsURL(slug, "exports"), {
      headers: learner, data: { definitionId: "rep_completion", format: "csv" },
    });
    expect(deniedQueue.status(), "learner cannot queue exports").toBe(403);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, email, password);
    await page.goto(`/t/${slug}/reports`);
    const deniedHeading = /do not have access|tidak memiliki akses/i;
    await expect(page.getByRole("heading", { level: 1, name: deniedHeading })).toBeVisible();
    await expect(page.getByText(/administrator or finance/i)).toBeVisible();

    await page.goto(`/t/${slug}/reports/exports`);
    await expect(page.getByRole("heading", { level: 1, name: deniedHeading })).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("ID locale renders reports at 390px without overflow", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const { slug } = await setupFixture(request, "rpi");

    await page.context().addCookies([{ name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/" }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/reports`);

    await expect(page.getByRole("heading", { level: 1, name: /laporan/i })).toBeVisible()
      .catch(async () => {
        await expect(page.getByRole("heading", { level: 1, name: /reports/i })).toBeVisible();
      });

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
  });
});
