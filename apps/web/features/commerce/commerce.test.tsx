import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";

const runtime = () => createDemoRuntime();

async function asBuyer() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_dimas");
  return ports;
}

async function asAdmin() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_rani");
  return ports;
}

describe("FE09 commerce access and money", () => {
  it("lets a learner browse the storefront but denies the listings manager", async () => {
    const buyer = await asBuyer();
    const store = await buyer.data.get("CO-01");
    expect(store.listings.length).toBeGreaterThan(0);
    await expect(buyer.data.get("CO-04")).rejects.toMatchObject({ code: "denied" });

    const admin = await asAdmin();
    const listings = await admin.data.get("CO-04");
    expect(listings.listings.length).toBeGreaterThan(0);
  });

  it("uses integer minor units with an explicit currency", async () => {
    const ports = await asBuyer();
    const store = await ports.data.get("CO-01");
    for (const listing of store.listings) {
      expect(Number.isInteger(listing.price.amount)).toBe(true);
      expect(listing.price.currency).toBe("IDR");
    }
    const checkout = await ports.data.get("CO-02");
    expect(Number.isInteger(checkout.quote.total.amount)).toBe(true);
  });

  it("never exposes card data anywhere", async () => {
    const ports = await asBuyer();
    const payloads = await Promise.all([ports.data.get("CO-01"), ports.data.get("CO-02"), ports.data.get("CO-03")]);
    const serialised = JSON.stringify(payloads).toLowerCase();
    for (const forbidden of ['"pan"', '"cvv"', '"cardnumber"', '"card_number"', '"paymenttoken"']) {
      expect(serialised).not.toContain(forbidden);
    }
  });
});

describe("FE09 checkout honesty", () => {
  it("blocks an expired quote and recovers only after a re-quote", async () => {
    const ports = await asBuyer();
    const expired = await ports.data.get("CO-02");
    expect(expired.quote.expired).toBe(true);
    expect(expired.payment.state).toBe("expired");

    const blocked = await ports.actions.submitCheckout({
      listingId: expired.cart[0]!.listingId,
      quoteId: expired.quote.id,
    });
    expect(blocked.status).toBe("blocked");
    expect(blocked.message).toMatch(/expired/i);

    const requoted = await ports.actions.reQuoteCheckout({ listingId: expired.cart[0]!.listingId });
    expect(requoted.status).toBe("recorded");

    const fresh = await ports.data.get("CO-02");
    expect(fresh.quote.expired).toBe(false);
    expect(fresh.quote.id).not.toBe(expired.quote.id);

    const first = await ports.actions.submitCheckout({
      listingId: fresh.cart[0]!.listingId,
      quoteId: fresh.quote.id,
    });
    expect(first.status).toBe("recorded");
    expect(first.status).not.toBe("paid");
    expect(first.message).toMatch(/nothing was charged/i);

    const second = await ports.actions.submitCheckout({
      listingId: fresh.cart[0]!.listingId,
      quoteId: fresh.quote.id,
    });
    expect(second.status).toBe("blocked");
    expect(second.message).toMatch(/duplicate/i);
  });

  it("blocks checkout for a restricted listing that has no entitlement", async () => {
    const ports = await asBuyer();
    // Re-quote first so the request is not short-circuited by the stale-quote guard.
    await ports.actions.reQuoteCheckout({ listingId: "lst_facilitation" });
    const quote = await ports.data.get("CO-02", { id: "lst_facilitation" });
    expect(quote.cart[0]?.listingId).toBe("lst_facilitation");
    const restricted = await ports.actions.submitCheckout({
      listingId: "lst_facilitation",
      quoteId: quote.quote.id,
    });
    expect(restricted.status).toBe("blocked");
    expect(restricted.message).toMatch(/entitlement/i);
  });

  it("rejects a stale client quote id", async () => {
    const ports = await asBuyer();
    await ports.actions.reQuoteCheckout({ listingId: "lst_advanced" });
    const fresh = await ports.data.get("CO-02", { id: "lst_advanced" });
    const stale = await ports.actions.submitCheckout({
      listingId: "lst_advanced",
      quoteId: "quote_1",
    });
    expect(stale.status).toBe("validation_error");
    expect(stale.message).toMatch(/stale/i);
    const ok = await ports.actions.submitCheckout({
      listingId: "lst_advanced",
      quoteId: fresh.quote.id,
    });
    expect(ok.status).toBe("recorded");
  });

  it("refuses to refund an unpaid order", async () => {
    const ports = await asAdmin();
    const blocked = await ports.actions.requestRefund({ orderId: "ord_002", reason: "Never charged in the first place" });
    expect(blocked.status).toBe("blocked");
    expect(blocked.message).toMatch(/never charged/i);
  });
});

describe("FE09 refunds, ledgers and exports", () => {
  it("requires a refund reason and never mutates the original order", async () => {
    const ports = await asAdmin();
    const missing = await ports.actions.requestRefund({ orderId: "ord_001", reason: "" });
    expect(missing.status).toBe("validation_error");
    expect(missing.status === "validation_error" && missing.fields).toContain("reason");

    const recorded = await ports.actions.requestRefund({ orderId: "ord_001", reason: "Cohort rescheduled by the provider" });
    expect(recorded.status).toBe("recorded");
    expect(recorded.message).toMatch(/original order row is unchanged/i);
  });

  it("keeps commerce and SaaS ledgers separate", async () => {
    const ports = await asAdmin();
    const ops = await ports.data.get("CO-05");
    const ledgers = new Set(ops.reconciliation.map((entry) => entry.ledger));
    expect(ledgers.has("commerce")).toBe(true);
    expect(ledgers.has("saas")).toBe(true);
  });

  it("queues an export without producing a file", async () => {
    const ports = await asAdmin();
    const queued = await ports.actions.exportCommerceReport({ format: "csv" });
    expect(queued.status).toBe("queued");
    expect(queued.message).toMatch(/no file was produced/i);
    const report = await ports.data.get("CO-06");
    expect(report.export.state).toBe("pending");
    expect(report.metrics.every((metric) => metric.definition.length > 0)).toBe(true);
  });

  it("requires a reason to change an active listing price", async () => {
    const ports = await asAdmin();
    const missing = await ports.actions.saveListingPrice({ listingId: "lst_advanced", priceMinor: 800_000, reason: "" });
    expect(missing.status).toBe("validation_error");

    const saved = await ports.actions.saveListingPrice({
      listingId: "lst_advanced",
      priceMinor: 800_000,
      reason: "Annual price review approved",
    });
    expect(saved.status).toBe("saved");
  });

  it("denies a learner a refund and an export", async () => {
    const ports = await asBuyer();
    await expect(ports.actions.requestRefund({ orderId: "ord_001", reason: "Not allowed here" })).rejects.toMatchObject({
      code: "denied",
    });
    await expect(ports.actions.exportCommerceReport({ format: "csv" })).rejects.toMatchObject({ code: "denied" });
  });
});
