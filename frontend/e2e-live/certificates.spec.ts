import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiBase, expectStatus, provisionWorkspace, signIn } from "./invitation-helpers";
import {
  hasCredentials, requireCredentials, requireLocalTestURL, secondVerifiedOwner, verifiedOwner,
} from "./verified-owners";

/**
 * LR-13 / LE-10 / LE-12 live verification: certificates.
 *
 * Proves against the real Go API through the real Next UI:
 * - no active template blocks issuance (register issueBlocked, REST 503);
 *   bad templates 400, learner template-create 403, non-member 404,
 * - completion is server-computed: the enrolled learner completes the
 *   only required text lesson via progress (100%), the register row
 *   flips pending -> eligible, and issue before completion is 409,
 * - the owner issues from LR-13 (POST 200, durable issued row), a
 *   duplicate issue is 409 and a learner issue is 403,
 * - the learner sees the issued credential + opaque token on LE-10,
 * - anonymous LE-12 verification shows only the public projection
 *   (valid holder/course/issuer, never the learner email), and an
 *   unknown token is a 200 not_found state,
 * - revocation needs a >=8-char reason (400 short), keeps the record,
 *   re-revoke is 409, and public verification then reports revoked,
 * - a learner is refused the staff register in REST and the browser;
 *   ID locale renders LR-13 at 390px without overflow.
 * No PDF is produced anywhere in this build (honest disabled copy).
 */

function signInThroughUI(page: Page, email: string, password: string) {
  return page.goto("/auth/sign-in").then(async () => {
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: /^(?:continue|lanjutkan|lanjut)$/i }).click();
    await expect(page).toHaveURL(/\/account\/workspaces$/);
  });
}

const certsURL = (slug: string, suffix = "") => `${apiBase()}/tenants/${slug}/learning/${suffix}`;

interface CertRow {
  id: string;
  eligibility: string;
  certificateId: string | null;
  completionPercent: number;
  revokedReason?: string;
}

interface CertsDTO {
  templates: { id: string; name: string; issuer: string; status: string }[];
  rows: CertRow[];
  counts: Record<string, number>;
  templateReady: boolean;
  issueBlocked?: string;
}

interface CertFixture {
  slug: string;
  courseTitle: string;
  offeringId: string;
  lessonId: string;
  enrollmentId: string;
  learnerEmail: string;
  learnerPassword: string;
  learnerHeaders: Record<string, string>;
  ownerHeaders: Record<string, string>;
}

async function getCertificates(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
): Promise<CertsDTO> {
  const response = await request.get(certsURL(slug, "certificates"), { headers });
  expectStatus(response, 200);
  return (await response.json()).data as CertsDTO;
}

function createTemplate(
  request: APIRequestContext, headers: Record<string, string>, slug: string,
  body: Record<string, unknown>,
) {
  return request.post(certsURL(slug, "certificate-templates"), { headers, data: body });
}

const validTemplate = (issuer: string) => ({
  name: "Completion Certificate", issuer, criteria: ["Complete all required lessons"],
  validityMonths: 12,
});

async function setupFixture(request: APIRequestContext, label: string): Promise<CertFixture> {
  const suffix = randomUUID().slice(0, 8);
  const slug = `live-${label}-${suffix}`;
  const courseTitle = `Certificate course ${suffix}`;
  const account = requireCredentials(verifiedOwner);
  const ownerHeaders = await signIn(request, account.email, account.password);
  await provisionWorkspace(request, ownerHeaders, slug, `Live ${label.toUpperCase()} ${suffix}`);

  const created = await request.post(certsURL(slug, "courses"), {
    headers: ownerHeaders,
    data: { title: courseTitle, objective: "Certificate probe", visibility: "tenant" },
  });
  expectStatus(created, 201);
  const courseId: string = (await created.json()).data.course.id;
  const courseURL = certsURL(slug, `courses/${courseId}`);
  const draft = await request.put(`${courseURL}/draft`, {
    headers: ownerHeaders,
    data: {
      title: courseTitle, objective: "Certificate probe", visibility: "tenant",
      sections: [{
        title: "Module",
        lessons: [{
          title: "Only lesson", kind: "content", required: true, durationSeconds: 60,
          blocks: [{ kind: "paragraph", title: "Content", body: "Read this" }],
        }],
      }],
    },
  });
  expectStatus(draft, 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers: ownerHeaders, data: { reason: "Publish cert probe", confirm: true },
  }), 200);

  const offering = await request.post(certsURL(slug, "offerings"), {
    headers: ownerHeaders,
    data: {
      courseId, mode: "self_paced", timezone: "UTC", capacity: 10,
      enrollmentPolicy: "open", access: "open",
    },
  });
  expectStatus(offering, 201);
  const offeringId: string = (await offering.json()).data.offering.id;

  const learnerEmail = `cert-learner-${suffix}@example.test`;
  const learnerPassword = `test-password-${suffix}`;
  const invite = await request.post(`${apiBase()}/tenants/${slug}/invites`, {
    headers: ownerHeaders, data: { email: learnerEmail, role: "learner" },
  });
  expectStatus(invite, 201);
  const { data: invitation } = await invite.json() as {
    data: { invitationId: string; token: string };
  };
  expectStatus(await request.post(`${apiBase()}/auth/register`, {
    data: { email: learnerEmail, password: learnerPassword, displayName: "Cert learner" },
  }), 201);
  const learnerHeaders = await signIn(request, learnerEmail, learnerPassword);
  const acceptURL = `${apiBase()}/tenant-invitations/accept`;
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { invitationId: invitation.invitationId },
  }), 403);
  expectStatus(await request.post(acceptURL, {
    headers: learnerHeaders, data: { token: invitation.token },
  }), 200);
  const enrolled = await request.post(certsURL(slug, `offerings/${offeringId}/enrollments`), {
    headers: ownerHeaders, data: { learnerEmail, action: "enroll" },
  });
  expectStatus(enrolled, 201);
  const enrollmentId: string = (await enrolled.json()).data.enrollment.id;

  const player = await request.get(certsURL(slug, `offerings/${offeringId}/player`), {
    headers: learnerHeaders,
  });
  expectStatus(player, 200);
  const outline = (await player.json()).data.outline as { id: string }[];
  const lessonId = outline[0]?.id ?? "";
  expect(lessonId, "player outline exposes the required lesson").not.toBe("");
  return {
    slug, courseTitle, offeringId, lessonId, enrollmentId,
    learnerEmail, learnerPassword, learnerHeaders, ownerHeaders,
  };
}

async function completeOnlyLesson(fixture: CertFixture, request: APIRequestContext) {
  const done = await request.post(
    certsURL(fixture.slug, `offerings/${fixture.offeringId}/progress`),
    {
      headers: fixture.learnerHeaders,
      data: { lessonId: fixture.lessonId, seconds: 0, complete: true },
    },
  );
  expectStatus(done, 200);
  expect((await done.json()).data.progress.percent).toBe(100);
}

async function issueViaRest(fixture: CertFixture, request: APIRequestContext): Promise<string> {
  const issued = await request.post(certsURL(fixture.slug, "certificates"), {
    headers: fixture.ownerHeaders,
    data: { rowId: fixture.enrollmentId, intent: "issue", reason: "" },
  });
  expectStatus(issued, 200);
  return (await issued.json()).data.certificateId as string;
}

test.describe("LR-13/LE-10/LE-12 certificates", () => {
  test.skip(!hasCredentials(verifiedOwner), "Set PW_VERIFIED_OWNER_EMAIL and PW_VERIFIED_OWNER_PASSWORD.");
  test.beforeEach(() => {
    apiBase();
    requireLocalTestURL(process.env.PW_BASE_URL ?? "http://127.0.0.1:3032");
  });

  test("owner issues after server completion; learner and public verify see it", async (
    { page, request },
  ) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "cert");
    const { slug, ownerHeaders, learnerHeaders, enrollmentId } = fixture;

    // --- No template: register blocks issuance, REST issue is 503 ---------------
    const blocked = await getCertificates(request, ownerHeaders, slug);
    expect(blocked.templateReady).toBe(false);
    expect(blocked.issueBlocked).toMatch(/No active certificate template/);
    expect(blocked.rows[0]?.eligibility).toBe("pending");
    expect(blocked.counts.pending).toBe(1);
    const noTemplate = await request.post(certsURL(slug, "certificates"), {
      headers: ownerHeaders, data: { rowId: enrollmentId, intent: "issue", reason: "" },
    });
    expect(noTemplate.status(), "issue without a template is refused").toBe(503);
    expect(((await noTemplate.json()).error?.message)).toMatch(/no active certificate template/);

    const learnerRegister = await request.get(certsURL(slug, "certificates"), {
      headers: learnerHeaders,
    });
    expect(learnerRegister.status(), "learner cannot read the staff register").toBe(403);
    const secondAccount = requireCredentials(secondVerifiedOwner);
    const secondHeaders = await signIn(request, secondAccount.email, secondAccount.password);
    const nonMember = await request.get(certsURL(slug, "certificates"), { headers: secondHeaders });
    expect(nonMember.status(), "non-member register read refused").toBe(404);
    const badBranch = await request.get(`${certsURL(slug, "certificates")}?branchId=not-a-uuid`, {
      headers: ownerHeaders,
    });
    expect(badBranch.status(), "malformed branchId refused").toBe(400);

    // --- Template validation: learner 403, owner bad bodies 400, good 201 --------
    const learnerTemplate = await createTemplate(request, learnerHeaders, slug, {
      name: "Learner template", issuer: "Bad Org", criteria: [], validityMonths: 0,
    });
    expect(learnerTemplate.status(), "learner cannot create a template").toBe(403);
    for (const body of [
      { name: "", issuer: "Live Cert Org", criteria: [], validityMonths: 0 },
      { name: "Completion Certificate", issuer: "", criteria: [], validityMonths: 0 },
      { name: "Completion Certificate", issuer: "Live Cert Org", criteria: [], validityMonths: 121 },
    ]) {
      const refused = await createTemplate(request, ownerHeaders, slug, body);
      expect(refused.status(), `bad template refused: ${JSON.stringify(body)}`).toBe(400);
    }
    const template = await createTemplate(request, ownerHeaders, slug, validTemplate("Live Cert Org"));
    expectStatus(template, 201);
    expect((await template.json()).data.template.status).toBe("active");

    // --- Issue before completion is 409; learner completes the lesson ------------
    const tooEarly = await request.post(certsURL(slug, "certificates"), {
      headers: ownerHeaders, data: { rowId: enrollmentId, intent: "issue", reason: "" },
    });
    expect(tooEarly.status(), "issue before completion refused").toBe(409);
    await completeOnlyLesson(fixture, request);
    const eligible = await getCertificates(request, ownerHeaders, slug);
    expect(eligible.rows[0]?.eligibility).toBe("eligible");
    expect(eligible.rows[0]?.completionPercent).toBe(100);
    expect(eligible.counts.eligible).toBe(1);
    expect(eligible.templateReady).toBe(true);

    const learnerIssue = await request.post(certsURL(slug, "certificates"), {
      headers: learnerHeaders, data: { rowId: enrollmentId, intent: "issue", reason: "" },
    });
    expect(learnerIssue.status(), "learner cannot issue").toBe(403);

    // --- Owner UI: issue from LR-13 ----------------------------------------------
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/learning/certificates`);
    await expect(page.getByRole("heading", { level: 1, name: /certificates/i })).toBeVisible();
    await expect(page.getByText("Completion Certificate").first()).toBeVisible();
    await expect(page.getByText(/Live Cert Org/).first()).toBeVisible();
    await expect(page.getByText("Cert learner").first()).toBeVisible();

    const changePath = new URL(certsURL(slug, "certificates")).pathname;
    const issuedResponse = page.waitForResponse((response) =>
      new URL(response.url()).pathname === changePath && response.request().method() === "POST");
    await page.getByRole("button", { name: /issue certificate/i }).click();
    expect((await issuedResponse).status()).toBe(200);
    await expect(page.getByText(/Certificate issued\. The opaque verification token/i).first())
      .toBeVisible();
    await expect(page.getByText(/no PDF provider is connected/i).first()).toBeVisible();
    await expect.poll(async () => {
      const view = await getCertificates(request, ownerHeaders, slug);
      return view.rows[0]?.eligibility;
    }, { message: "issuance becomes durable in REST" }).toBe("issued");
    const issuedView = await getCertificates(request, ownerHeaders, slug);
    const certificateId = issuedView.rows[0]?.certificateId ?? "";
    expect(certificateId).not.toBe("");

    const duplicate = await request.post(certsURL(slug, "certificates"), {
      headers: ownerHeaders, data: { rowId: enrollmentId, intent: "issue", reason: "" },
    });
    expect(duplicate.status(), "duplicate issue refused").toBe(409);
    const badIntent = await request.post(certsURL(slug, "certificates"), {
      headers: ownerHeaders, data: { rowId: enrollmentId, intent: "maybe", reason: "" },
    });
    expect(badIntent.status(), "unknown intent refused").toBe(400);

    // --- Learner UI: issued credential + token on LE-10 ---------------------------
    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${slug}/learn/certificates`);
    await expect(page.getByRole("heading", { level: 1, name: /certificates/i })).toBeVisible();
    await expect(page.getByText(fixture.courseTitle).first()).toBeVisible();
    const mine = await request.get(certsURL(slug, "my-certificates"), {
      headers: learnerHeaders,
    });
    expectStatus(mine, 200);
    const mineData = (await mine.json()).data as {
      certificates: { verificationToken?: string; state: string }[];
      pending: unknown[];
    };
    const token = mineData.certificates[0]?.verificationToken ?? "";
    expect(token, "learner credential carries a verification token").toMatch(/^VERIFY-/);
    expect(mineData.certificates[0]?.state).toBe("issued");
    expect(mineData.pending).toEqual([]);
    await expect(page.getByText(new RegExp(token.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"))).first())
      .toBeVisible();

    // --- Anonymous LE-12: public projection only ---------------------------------
    await page.context().clearCookies();
    await page.goto(`/verify/${token}`);
    await expect(page.getByRole("heading", { level: 1, name: /certificate verification/i }))
      .toBeVisible();
    await expect(page.getByText("Cert learner").first()).toBeVisible();
    await expect(page.getByText(fixture.courseTitle).first()).toBeVisible();
    await expect(page.getByText("Live Cert Org").first()).toBeVisible();
    await expect(page.getByText(fixture.learnerEmail)).toHaveCount(0);
    await expect(page.getByText(/never exposes private learner data|never published here/i).first())
      .toBeVisible();

    const unknownRest = await request.get(`${apiBase()}/certificates/verify/VERIFY-NOTREAL123`);
    expectStatus(unknownRest, 200);
    expect((await unknownRest.json()).data.state).toBe("not_found");
    await page.goto(`/verify/VERIFY-NOTREAL123`);
    await expect(page.getByRole("heading", { level: 1, name: /certificate verification/i }))
      .toBeVisible();
    await expect(page.getByText(/No certificate matches this token/i).first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("owner revokes with a reason; record kept and public state flips revoked", async (
    { page, request },
  ) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "rev");
    const { slug, ownerHeaders, learnerHeaders } = fixture;

    expectStatus(
      await createTemplate(request, ownerHeaders, slug, validTemplate("Live Cert Org")),
      201,
    );
    await completeOnlyLesson(fixture, request);
    const certificateId = await issueViaRest(fixture, request);
    const tokenResponse = await request.get(certsURL(slug, "my-certificates"), {
      headers: learnerHeaders,
    });
    expectStatus(tokenResponse, 200);
    const token = ((await tokenResponse.json()).data.certificates[0]
      ?.verificationToken ?? "") as string;
    expect(token).toMatch(/^VERIFY-/);

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${slug}/learning/certificates`);
    await expect(page.getByRole("heading", { level: 1, name: /certificates/i })).toBeVisible();

    await page.locator("#certificate-intent").click();
    await page.getByRole("option", { name: /revoke/i }).click();
    const changePath = new URL(certsURL(slug, "certificates")).pathname;

    await page.locator("#certificate-reason").fill("short");
    const refused = page.waitForResponse((response) =>
      new URL(response.url()).pathname === changePath && response.request().method() === "POST");
    await page.getByRole("button", { name: /revoke certificate/i }).click();
    expect((await refused).status()).toBe(400);
    await expect(page.getByText(/revocation reason of at least 8 characters/i).first())
      .toBeVisible();

    await page.locator("#certificate-reason").fill("Issued in error during the live probe");
    const revoked = page.waitForResponse((response) =>
      new URL(response.url()).pathname === changePath && response.request().method() === "POST");
    await page.getByRole("button", { name: /revoke certificate/i }).click();
    expect((await revoked).status()).toBe(200);
    await expect(page.getByText(/Certificate revoked\. The record and its reason are kept\./i).first())
      .toBeVisible();
    await expect.poll(async () => {
      const view = await getCertificates(request, ownerHeaders, slug);
      return view.rows[0]?.eligibility;
    }, { message: "revocation becomes durable in REST" }).toBe("revoked");
    const finalView = await getCertificates(request, ownerHeaders, slug);
    expect(finalView.rows[0]?.certificateId).toBe(certificateId);
    expect(finalView.rows[0]?.revokedReason).toBe("Issued in error during the live probe");

    const reRevoke = await request.post(certsURL(slug, "certificates"), {
      headers: ownerHeaders,
      data: { rowId: certificateId, intent: "revoke", reason: "Second revoke attempt here" },
    });
    expect(reRevoke.status(), "re-revoke refused").toBe(409);

    await page.context().clearCookies();
    await page.goto(`/verify/${token}`);
    await expect(page.getByRole("heading", { level: 1, name: /certificate verification/i }))
      .toBeVisible();
    await expect(page.getByText(/revoked/i).first()).toBeVisible();
    await expect(page.getByText("Cert learner").first()).toBeVisible();
    expect(pageErrors).toEqual([]);
  });

  test("learner denied the staff register; ID locale LR-13 at 390px", async ({ page, request }) => {
    const account = requireCredentials(verifiedOwner);
    const fixture = await setupFixture(request, "cdy");

    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(String(error)));

    await signInThroughUI(page, fixture.learnerEmail, fixture.learnerPassword);
    await page.goto(`/t/${fixture.slug}/learning/certificates`);
    await expect(page.getByRole("heading", { name: /do not have access|tidak memiliki akses/i }))
      .toBeVisible();
    await expect(page.getByText(/certificate register requires a staff grant/i)).toBeVisible();

    await page.context().addCookies([{
      name: "lms.locale", value: "id", domain: "127.0.0.1", path: "/",
    }]);
    await page.setViewportSize({ width: 390, height: 844 });
    await signInThroughUI(page, account.email, account.password);
    await page.goto(`/t/${fixture.slug}/learning/certificates`);
    await expect(page.getByRole("heading", { level: 1, name: /sertifikat|certificates/i }))
      .toBeVisible();
    await expect(page.getByText(/PDF/i).first()).toBeVisible();

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(overflow, `scrollWidth ${overflow} exceeds 390px viewport`).toBeLessThanOrEqual(390);
    expect(pageErrors).toEqual([]);
  });
});
