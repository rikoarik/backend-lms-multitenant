import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CheckoutScreen } from "@/features/commerce/screens";
import { I18nProvider } from "@/lib/i18n/provider";
import { createLiveRuntime } from "@/lib/api/runtime.live";
import type { CheckoutPayload } from "@/lib/api/types";

/**
 * The checkout screen must show the receipt the Go API returned rather than a
 * blanket "pending" note. These cases run the real screen against the live
 * adapter with stubbed HTTP, so a receipt that is missing or mismatched would
 * leave the buyer without an order reference.
 */

const TOKEN = "checkout-screen-token";
const REVISION = "a".repeat(64);

const PAYLOAD: CheckoutPayload = {
  scope: {
    tenantName: "Nusantara Academy",
    slug: "nusantara",
    preset: "creator",
    lifecycle: "active",
    roleLabel: "Learner",
    branchLabel: "All permitted branches",
    branchScope: "all",
    grants: {
      author: false,
      publish: false,
      offerings: false,
      enrollments: false,
      questionBank: false,
      assessments: false,
      assignments: false,
      evaluation: false,
      grades: false,
      gradesPublish: false,
      calendar: false,
      media: false,
      certificates: false,
      teach: false,
    },
  },
  cart: [
    {
      listingId: "prod1",
      title: "Data literacy",
      quantity: 1,
      unitPrice: { amount: 450_000, currency: "IDR", label: "Rp 450.000" },
      lineTotal: { amount: 450_000, currency: "IDR", label: "Rp 450.000" },
    },
  ],
  quote: {
    id: "cart-1",
    revision: REVISION,
    state: "quote",
    stateLabel: "Server cart total",
    tone: "info",
    expiresAt: "—",
    subtotal: { amount: 450_000, currency: "IDR", label: "Rp 450.000" },
    tax: { amount: 0, currency: "IDR", label: "—" },
    total: { amount: 450_000, currency: "IDR", label: "Rp 450.000" },
    expired: false,
  },
  reservation: null,
  payment: { state: "not_started", stateLabel: "Awaiting gateway", note: "No payment provider is connected." },
  requirements: [],
  policies: [],
  notices: [],
  notes: [],
};

const ports = createLiveRuntime().ports;

vi.mock("@/lib/api/context", () => ({
  useApp: () => ({ isDemo: false, ports, scopeKey: "nusantara" }),
  usePorts: () => ports,
  useScreenData: () => ({ status: "success", data: PAYLOAD, error: null, reload: () => {} }),
}));

const ME = {
  user: { id: "u1", email: "learner@nusantara.test", displayName: "Dimas", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

const WORKSPACES = {
  canCreate: false,
  memberships: [
    {
      tenantId: "t1",
      tenantName: "Nusantara Academy",
      slug: "nusantara",
      preset: "creator",
      lifecycle: "active",
      role: "learner",
      modes: ["learn"],
      modules: ["commerce"],
      planName: "Growth",
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
};

const BRANCHES = { tenantSlug: "nusantara", branches: [] };

function response(status: number, body: unknown) {
  return new Response(JSON.stringify({ data: body }), { status });
}

function stubApi(checkout: unknown, status?: unknown) {
  const calls: { path: string; method: string; body: string | null }[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const method = (init?.method ?? "GET").toUpperCase();
    calls.push({ path: url.pathname, method, body: typeof init?.body === "string" ? init.body : null });
    if (url.pathname.endsWith("/auth/me")) return response(200, ME);
    if (url.pathname.endsWith("/account/workspaces")) return response(200, WORKSPACES);
    if (url.pathname.includes("/branches")) return response(200, BRANCHES);
    if (method === "GET" && url.pathname.endsWith(`/commerce/checkout/${ORDER.id}`)) {
      return status
        ? response(200, status)
        : new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), { status: 404 });
    }
    if (method === "POST" && url.pathname.endsWith("/commerce/checkout")) return response(201, checkout);
    return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), { status: 404 });
  });
  return calls;
}

const ORDER = {
  id: "8cf1c9de-6f04-4a0e-9c0b-1d4b3c2a1f00",
  userId: "u1",
  status: "pending",
  currency: "IDR",
  totalMinor: 450_000,
  items: [],
  payment: null,
  createdAt: "2026-12-08T03:00:00Z",
  updatedAt: "2026-12-08T03:00:00Z",
  paidAt: null,
  fulfilledAt: null,
  canceledAt: null,
};

beforeEach(() => {
  window.localStorage.setItem("lms.session.token", TOKEN);
});

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
});

describe("checkout screen receipt", () => {
  it("submits the displayed workspace and revision, then shows the API receipt", async () => {
    const calls = stubApi({
      scope: { tenantName: "Nusantara Academy", slug: "nusantara", preset: "creator", lifecycle: "active", role: "learner" },
      order: ORDER,
      payment: { provider: "local-stub", intentId: "intent-9", status: "requires_payment", amountMinor: 450_000, currency: "IDR" },
      reused: false,
    });
    const user = userEvent.setup();
    render(
      <I18nProvider initialLocale="en">
        <CheckoutScreen />
      </I18nProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Submit checkout" }));

    await waitFor(() => expect(screen.getByText("Server receipt")).toBeTruthy());
    const receipt = within(screen.getByText("Server receipt").closest("section") as HTMLElement);
    expect(receipt.getByText("8cf1c9de-6f04-4a0e-9c0b-1d4b3c2a1f00")).toBeTruthy();
    expect(receipt.getByText(/450\.000/)).toBeTruthy();
    expect(receipt.getByText("pending")).toBeTruthy();
    expect(receipt.getByText("requires payment")).toBeTruthy();
    expect(screen.getByText(/Order and payment state reported by the commerce API/)).toBeTruthy();

    const checkoutCall = calls.find((call) => call.path.endsWith("/commerce/checkout"));
    const body = JSON.parse(checkoutCall?.body ?? "{}") as { idempotencyKey?: string; cartRevision?: string };
    expect(checkoutCall?.path).toContain("/tenants/nusantara/commerce/checkout");
    expect(body.idempotencyKey).toBe(`cart:${REVISION}`);
    expect(body.cartRevision).toBe(REVISION);
  });

  it("labels a reused key as an existing order instead of a second charge", async () => {
    stubApi({
      scope: { tenantName: "Nusantara Academy", slug: "nusantara", preset: "creator", lifecycle: "active", role: "learner" },
      order: { ...ORDER, status: "paid" },
      payment: { provider: "local-stub", intentId: "intent-9", status: "succeeded", amountMinor: 450_000, currency: "IDR" },
      reused: true,
    });
    const user = userEvent.setup();
    render(
      <I18nProvider initialLocale="en">
        <CheckoutScreen />
      </I18nProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Submit checkout" }));

    await waitFor(() => expect(screen.getByText("Server receipt")).toBeTruthy());
    const receipt = within(screen.getByText("Server receipt").closest("section") as HTMLElement);
    expect(receipt.getByText("paid")).toBeTruthy();
    expect(receipt.getByText("succeeded")).toBeTruthy();
    expect(screen.getByText(/no second order or charge/)).toBeTruthy();
    expect(screen.queryByText(/awaiting the payment gateway/)).toBeNull();
  });

  it("refreshes the order and payment state from the checkout status endpoint", async () => {
    const calls = stubApi(
      {
        scope: { tenantName: "Nusantara Academy", slug: "nusantara", preset: "creator", lifecycle: "active", role: "learner" },
        order: ORDER,
        payment: { provider: "local-stub", intentId: "intent-9", status: "requires_payment", amountMinor: 450_000, currency: "IDR" },
        reused: false,
      },
      {
        scope: { tenantName: "Nusantara Academy", slug: "nusantara", preset: "creator", lifecycle: "active", role: "learner" },
        order: { ...ORDER, status: "paid", paidAt: "2026-12-08T03:05:00Z" },
        payment: { provider: "local-stub", intentId: "intent-9", status: "succeeded", amountMinor: 450_000, currency: "IDR" },
      },
    );
    const user = userEvent.setup();
    render(
      <I18nProvider initialLocale="en">
        <CheckoutScreen />
      </I18nProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Submit checkout" }));
    await waitFor(() => expect(screen.getByText("Server receipt")).toBeTruthy());

    await user.click(screen.getByRole("button", { name: "Refresh order status" }));

    await waitFor(() =>
      expect(within(screen.getByText("Server receipt").closest("section") as HTMLElement).getByText("paid")).toBeTruthy(),
    );
    const receipt = within(screen.getByText("Server receipt").closest("section") as HTMLElement);
    expect(receipt.getByText("succeeded")).toBeTruthy();
    expect(screen.getByText(/as last reported by the provider/)).toBeTruthy();

    const statusCall = calls.find((call) => call.method === "GET" && call.path.includes(`/tenants/nusantara/commerce/checkout/${ORDER.id}`));
    expect(statusCall).toBeTruthy();
  });
});
