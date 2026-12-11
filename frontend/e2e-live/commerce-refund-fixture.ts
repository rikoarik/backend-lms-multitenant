import { createHash, randomUUID } from "node:crypto";
import { expect, type APIRequestContext } from "@playwright/test";
import type {
  CommerceCartViewDTO, CommerceCheckoutDTO, CommerceProductDTO,
} from "../lib/api/live/modules/commerce.client";
import { apiBase, expectStatus, inboxCode, signIn } from "./invitation-helpers";
import { hasCredentials, requireCredentials, requireLocalTestURL, verifiedOwner } from "./verified-owners";

export const amountMinor = 250_000;
export const currency = "IDR";

export async function seedRefundableSimulatorOrder(request: APIRequestContext, baseURL: string | undefined) {
  const adminEmail = process.env.PW_PLATFORM_ADMIN_EMAIL;
  const adminPassword = process.env.PW_PLATFORM_ADMIN_PASSWORD;
  if (
    process.env.PW_DISPOSABLE_COMMERCE_QA !== "1" || !process.env.PW_BASE_URL || !process.env.PW_API_BASE_URL ||
    !baseURL || !process.env.PW_INBOX_DIR || !hasCredentials(verifiedOwner) || !adminEmail || !adminPassword
  ) {
    throw new Error(
      "NOT_RUN: requires PW_DISPOSABLE_COMMERCE_QA=1, explicit local web/API URLs, QA credentials, and PW_INBOX_DIR.",
    );
  }
  const webOrigin = requireLocalTestURL(baseURL);
  expect(webOrigin).toBe(requireLocalTestURL(process.env.PW_BASE_URL));
  const base = apiBase();
  const owner = requireCredentials(verifiedOwner);
  const suffix = randomUUID().slice(0, 8);
  const slug = `browser-refund-${suffix}`;
  const tenantURL = `${base}/tenants/${slug}`;
  const commerceURL = `${tenantURL}/commerce`;
  const title = `Simulator refund course ${suffix}`;

  const admin = await request.post(`${base}/auth/register`, {
    data: { email: adminEmail, password: adminPassword, displayName: "Live Workspace Test Admin" },
  });
  expect([201, 409]).toContain(admin.status());
  const platformHeaders = await signIn(request, adminEmail, adminPassword);
  const learningModule = await request.put(`${base}/platform/modules/learning`, {
    headers: platformHeaders,
    data: { name: "Learning", category: "learning", description: "Learning test fixture",
      core: true, status: "enabled", dependencies: [] },
  });
  expect([200, 409]).toContain(learningModule.status());
  const headers = await signIn(request, owner.email, owner.password);
  const tenant = await request.post(`${base}/tenants/provision`, {
    headers,
    data: { organizationName: title, slug, preset: "school", ownerEmail: owner.email, branchName: "Main" },
  });
  expectStatus(tenant, 201);
  const { data: { tenant: { id: tenantId } } }: { data: { tenant: { id: string } } } = await tenant.json();
  const plan = await request.post(`${base}/platform/plans`, {
    headers: platformHeaders,
    data: {
      planKey: `browser-refund-${suffix}`, planName: title, currency, priceMonthMinor: 15_000_000, trialDays: 14,
      effectiveAt: new Date(Date.now() - 10_000).toISOString(), modules: ["learning"],
    },
  });
  expectStatus(plan, 201);
  const { data: { plan: { id: planVersionId } } }: { data: { plan: { id: string } } } = await plan.json();
  expectStatus(await request.post(`${base}/platform/plans/${planVersionId}/publish`, {
    headers: platformHeaders, data: {},
  }), 200);
  expectStatus(await request.post(`${base}/platform/tenants/${tenantId}/subscription`, {
    headers: platformHeaders, data: { planVersionId },
  }), 200);

  const offeringId = await publishOffering(request, tenantURL, headers, title);
  const listing = await request.post(`${commerceURL}/products`, {
    headers,
    data: { offeringId, slug, title, status: "active", priceMinor: amountMinor, currency },
  });
  expectStatus(listing, 201);
  const { data: { product } }: { data: { product: CommerceProductDTO } } = await listing.json();
  const buyerHeaders = await inviteBuyer(request, base, tenantURL, headers, suffix);
  const cart = await request.post(`${commerceURL}/cart/items`, {
    headers: buyerHeaders, data: { productId: product.id, quantity: 1 },
  });
  expectStatus(cart, 201);
  const { data: { cart: { revision: cartRevision } } }: { data: CommerceCartViewDTO } = await cart.json();
  const checkout = await request.post(`${commerceURL}/checkout`, {
    headers: buyerHeaders, data: { idempotencyKey: `cart:${cartRevision}`, cartRevision, provider: "" },
  });
  expectStatus(checkout, 201);
  const { data: { order, payment } }: { data: CommerceCheckoutDTO } = await checkout.json();
  expect(order).toMatchObject({ status: "pending", totalMinor: amountMinor, currency });
  expect(payment).toMatchObject({ provider: "local-stub", intentId: expect.stringMatching(/^local-intent-/) });
  if (!payment || payment.provider !== "local-stub") throw new Error("Local simulator is not configured.");

  // Matches the disposable WP07 backend fixture; no real provider or signing secret is used.
  const body = JSON.stringify({
    eventId: `browser-refund-${randomUUID()}`, eventType: "payment.succeeded",
    intentId: payment.intentId, orderId: order.id, amountMinor, currency,
  });
  const signature = createHash("sha256").update(`local-stub|${body}`).digest("hex");
  const eventResponse = await request.post(`${base}/storefronts/${slug}/commerce/webhooks/local-stub`, {
    headers: { "content-type": "application/json", "x-local-signature": signature },
    data: body,
    maxRedirects: 0,
  });
  expectStatus(eventResponse, 200);
  expect((await eventResponse.json()).data).toMatchObject({ status: "fulfilled" });

  return {
    owner, headers, buyerHeaders, slug, commerceURL, title, orderId: order.id, webOrigin,
    playerURL: `${tenantURL}/learning/offerings/${offeringId}/player`,
  };
}

type AuthHeaders = Awaited<ReturnType<typeof signIn>>;

async function publishOffering(request: APIRequestContext, tenantURL: string, headers: AuthHeaders, title: string) {
  const coursesURL = `${tenantURL}/learning/courses`;
  const courseData = {
    title, objective: "Verify purchased access before and after a simulator refund", visibility: "tenant",
  };
  const course = await request.post(coursesURL, { headers, data: courseData });
  expectStatus(course, 201);
  const { data: { course: { id: courseId } } }: { data: { course: { id: string } } } = await course.json();
  const courseURL = `${coursesURL}/${courseId}`;
  expectStatus(await request.put(`${courseURL}/draft`, {
    headers,
    data: { ...courseData, sections: [{ title: "Module", lessons: [{ title: "Lesson", kind: "content",
      required: true, blocks: [{ kind: "paragraph", title: "Introduction", body: "Learning content" }] }] }] },
  }), 200);
  expectStatus(await request.post(`${courseURL}/publish`, {
    headers, data: { reason: "Publish simulator refund test course", confirm: true },
  }), 200);
  const offering = await request.post(`${tenantURL}/learning/offerings`, {
    headers,
    data: {
      courseId, mode: "cohort", cohort: title, timezone: "UTC", capacity: 10,
      enrollmentPolicy: "invite", access: "paid",
      startAt: new Date(Date.now() - 3_600_000).toISOString(),
      endAt: new Date(Date.now() + 86_400_000).toISOString(),
    },
  });
  expectStatus(offering, 201);
  const { data: { offering: { id } } }: { data: { offering: { id: string } } } = await offering.json();
  return id;
}

async function inviteBuyer(
  request: APIRequestContext, base: string, tenantURL: string, headers: AuthHeaders, suffix: string,
) {
  const email = `commerce-refund-buyer-${suffix}@example.test`;
  const password = `test-password-${suffix}`;
  expectStatus(await request.post(`${base}/auth/register`, {
    data: { email, password, displayName: "Simulator refund buyer" },
  }), 201);
  // Paid access requires a verified learner identity, so confirm the address
  // through the local delivery sink the same way other live specs do.
  expectStatus(await request.post(`${base}/auth/email-verification/request`, { data: { email } }), 200);
  const code = await inboxCode(process.env.PW_INBOX_DIR!, email, "email_verification");
  expectStatus(await request.post(`${base}/auth/email-verification/confirm`, { data: { token: code } }), 200);
  const invitation = await request.post(`${tenantURL}/invites`, { headers, data: { email, role: "learner" } });
  expectStatus(invitation, 201);
  const { data: { token } }: { data: { token: string } } = await invitation.json();
  const buyerHeaders = await signIn(request, email, password);
  expectStatus(await request.post(`${base}/tenant-invitations/accept`, {
    headers: buyerHeaders, data: { token },
  }), 200);
  return buyerHeaders;
}
