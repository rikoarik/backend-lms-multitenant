import { expect, test, type Page, type Request, type Response } from "@playwright/test";
import type {
  CommerceOrdersDTO, CommerceRefundEnvelopeDTO, CommerceSettlementsDTO,
} from "../lib/api/live/modules/commerce.client";
import { amountMinor, currency, seedRefundableSimulatorOrder } from "./commerce-refund-fixture";
import { expectStatus } from "./invitation-helpers";
import { hasCredentials, verifiedOwner } from "./verified-owners";

function expectBrowserStatus(response: Response, status: number) {
  expect(response.status(), `${response.url()} returned ${response.status()}`).toBe(status);
}

const displayedAmount = "Rp 250.000";
const reason = "Refund the disposable simulator purchase";

async function signInToOrders(page: Page, path: string, owner: { email: string; password: string }) {
  await page.goto(path);
  await expect(page).toHaveURL((url) => url.pathname === "/auth/sign-in" && url.searchParams.get("returnTo") === path);
  await page.locator("#signin-email").fill(owner.email);
  await page.locator("#signin-password").fill(owner.password);
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await expect(page).toHaveURL((url) => url.pathname === path);
}

function waitFor(page: Page, url: string, method = "GET") {
  return page.waitForResponse((response) => response.url() === url && response.request().method() === method);
}

async function readFixtureOrder(response: Response, orderId: string) {
  expectBrowserStatus(response, 200);
  const { data }: { data: CommerceOrdersDTO } = await response.json();
  expect(data.orders).toHaveLength(1);
  const [order] = data.orders;
  if (!order) throw new Error("Expected the fixture order in the tenant list.");
  expect(order.id).toBe(orderId);
  return order;
}

function recordBrowserTraffic(page: Page, slug: string) {
  const writes: Request[] = [];
  const exportRequests: Request[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (outgoing) => {
    const { pathname } = new URL(outgoing.url());
    if (!pathname.includes(`/tenants/${slug}/`)) return;
    if (/\/exports?(?:\/|$)/.test(pathname)) exportRequests.push(outgoing);
    if (pathname.includes("/commerce/") && !["GET", "HEAD", "OPTIONS"].includes(outgoing.method())) {
      writes.push(outgoing);
    }
  });
  return { writes, exportRequests, errors };
}

async function openRefundReview(page: Page, orderId: string, locale: "en" | "id") {
  const en = locale === "en";
  await page.getByRole("combobox", { name: en ? "Order" : "Pesanan", exact: true }).click();
  await page.getByRole("option").filter({ hasText: orderId }).click();
  const review = page.getByRole("button", { name: en ? "Review refund" : "Tinjau pengembalian dana", exact: true });
  await expect(review).toBeDisabled();
  await page.getByRole("textbox", { name: en ? "Reason" : "Alasan", exact: true }).fill(`  ${reason}  `);
  await review.click();
  const dialog = page.getByRole("dialog", { name: en ? "Confirm refund" : "Konfirmasi pengembalian dana" });
  await expect(dialog).toBeVisible();
  return dialog;
}

test("CO-05 records a whole simulator refund and CO-06 shows the populated settlement snapshot", async (
  { page, request, baseURL },
) => {
  test.skip(
    process.env.PW_DISPOSABLE_COMMERCE_QA !== "1" || !process.env.PW_BASE_URL || !process.env.PW_API_BASE_URL ||
      !baseURL || !hasCredentials(verifiedOwner) || !process.env.PW_PLATFORM_ADMIN_EMAIL ||
      !process.env.PW_PLATFORM_ADMIN_PASSWORD,
    "NOT_RUN: requires PW_DISPOSABLE_COMMERCE_QA=1, explicit local web/API URLs, and QA credentials.",
  );
  const { owner, headers, buyerHeaders, slug, commerceURL, title, orderId, webOrigin, playerURL } =
    await seedRefundableSimulatorOrder(request, baseURL);
  const ordersURL = `${commerceURL}/orders?scope=tenant`;
  const refundURL = `${commerceURL}/orders/${orderId}/refunds`;
  const settlementsURL = `${commerceURL}/settlements?limit=50`;
  const path = `/t/${slug}/commerce/orders`;
  const { writes, exportRequests, errors } = recordBrowserTraffic(page, slug);

  expectStatus(await request.get(playerURL, { headers: buyerHeaders }), 200);
  await page.context().addCookies([{ name: "lms.locale", value: "en", url: webOrigin }]);
  const [orderRead] = await Promise.all([waitFor(page, ordersURL), signInToOrders(page, path, owner)]);
  const order = await readFixtureOrder(orderRead, orderId);
  const quote = order.refundQuote;
  expect(order.status).toBe("fulfilled");
  expect(quote).toEqual({ paymentId: expect.any(String), amountMinor, currency, simulated: true });
  if (!quote?.paymentId) throw new Error("The paid simulator order needs a server refund quote.");

  const orderRow = page.getByRole("row").filter({ hasText: orderId });
  await expect(orderRow.getByText(title, { exact: true })).toBeVisible();
  await expect(orderRow.getByText("Fulfilled", { exact: true })).toBeVisible();
  const dialog = await openRefundReview(page, orderId, "en");
  await expect(dialog.getByText(`Refund ${displayedAmount} for ${title}?`, { exact: true })).toBeVisible();
  await expect(dialog.getByText(`Order reference: ${orderId}`, { exact: true })).toBeVisible();
  await expect(dialog.getByText("This is a simulator refund. No money will move.", { exact: true })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  expect(writes).toHaveLength(0);

  await page.context().addCookies([{ name: "lms.locale", value: "id", url: webOrigin }]);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "id");
  const localized = await openRefundReview(page, orderId, "id");
  await expect(localized.getByText(`Kembalikan ${displayedAmount} untuk ${title}?`, { exact: true })).toBeVisible();
  await expect(localized.getByText("Ini simulasi pengembalian. Tidak ada uang yang akan berpindah.")).toBeVisible();
  expect(writes).toHaveLength(0);

  const [receiptResponse, refreshed] = await Promise.all([
    waitFor(page, refundURL, "POST"),
    waitFor(page, ordersURL),
    localized.getByRole("button", { name: "Catat pengembalian dana", exact: true }).click(),
  ]);
  expectBrowserStatus(receiptResponse, 201);
  expect(writes.map((outgoing) => [outgoing.method(), outgoing.url()])).toEqual([["POST", refundURL]]);
  expect(receiptResponse.request().postDataJSON()).toEqual({
    expectedPaymentId: quote.paymentId, amountMinor, reason,
  });
  const { data: receipt }: { data: CommerceRefundEnvelopeDTO } = await receiptResponse.json();
  expect(receipt).toMatchObject({
    simulated: true, orderStatus: "refunded", remainingMinor: 0,
    refund: {
      orderId, paymentId: quote.paymentId, amountMinor, currency, reason, status: "succeeded", orderItemId: null,
    },
  });
  expect(receipt.refund.id).toBeTruthy();
  expect(receipt.refund.providerRefundId).toMatch(/^local-refund-/);
  await expect(localized).toBeHidden();
  const success = page.getByRole("status").filter({ hasText: "Pengembalian dana dicatat" });
  await expect(success.getByText("Simulasi pengembalian dicatat. Tidak ada uang yang berpindah.")).toBeVisible();
  await expect(success.getByText(`Referensi pesanan: ${orderId}`, { exact: true })).toBeVisible();

  const refunded = await readFixtureOrder(refreshed, orderId);
  expect(refunded.status).toBe("refunded");
  expect(refunded.refundQuote == null).toBe(true);
  await expect(orderRow.getByText("Dana dikembalikan", { exact: true })).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Pesanan", exact: true })).toBeDisabled();
  const playerAfter = await request.get(playerURL, { headers: buyerHeaders });
  expect([403, 404]).toContain(playerAfter.status());
  expect((await playerAfter.json()).data).toBeUndefined();

  const [snapshotResponse] = await Promise.all([
    waitFor(page, settlementsURL), page.goto(`/t/${slug}/commerce/reports`),
  ]);
  expectBrowserStatus(snapshotResponse, 200);
  const { data: snapshot }: { data: CommerceSettlementsDTO } = await snapshotResponse.json();
  expect(snapshot.summary).toEqual({ currency, saleMinor: amountMinor, refundMinor: amountMinor,
    balanceMinor: 0, settlementRows: 2 });
  expect(snapshot.settlements).toHaveLength(2);
  expect(snapshot.settlements).toEqual(expect.arrayContaining([
    expect.objectContaining({ kind: "sale", orderId, paymentId: quote.paymentId, amountMinor, currency }),
    expect.objectContaining({ kind: "refund", orderId, paymentId: quote.paymentId, refundId: receipt.refund.id,
      amountMinor: -amountMinor, currency }),
  ]));
  await expect(page.getByRole("heading", { level: 1, name: "Ringkasan penyelesaian" })).toBeVisible();
  for (const [definition, value] of [
    ["Entri non-pengembalian dana yang dilaporkan server dalam penyelesaian yang ditampilkan.", displayedAmount],
    ["Pengembalian dana dalam entri yang ditampilkan.", displayedAmount],
    ["Penjualan dikurangi pengembalian dana dalam entri yang ditampilkan.", "Rp 0"],
    ["Jumlah entri buku besar yang dikembalikan oleh server.", "2"],
  ] as const) {
    const metric = page.getByText(definition, { exact: true }).locator("..");
    await expect(metric.getByText(value, { exact: true })).toBeVisible();
  }
  await expect(page.getByRole("button", { name: "Antrekan ekspor CSV", exact: true })).toBeDisabled();
  await expect(page.getByText("API perdagangan tidak mendukung ekspor. Tidak ada berkas yang dapat diantrekan."))
    .toBeVisible();

  const persisted = await request.get(settlementsURL, { headers });
  expectStatus(persisted, 200);
  expect((await persisted.json()).data).toEqual(snapshot);
  expect(writes).toHaveLength(1);
  expect(exportRequests).toEqual([]);
  expect(errors).toEqual([]);
});
