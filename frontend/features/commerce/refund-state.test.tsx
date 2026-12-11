import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { CommerceOpsPayload, RefundResult } from "@/lib/api/types";
import { I18nProvider } from "@/lib/i18n/provider";
import { createDemoRuntime } from "@/mocks/adapter";
import { CommerceOrdersScreen } from "./screens";

const scope = vi.hoisted(() => ({ key: "owner-session", slug: "nusantara" }));
const { screenData, requestRefund, reload } = vi.hoisted(() => ({
  screenData: vi.fn(), requestRefund: vi.fn(), reload: vi.fn(),
}));

vi.mock("@/lib/api/context", () => ({
  useApp: () => ({ scopeKey: scope.key }),
  useScreenData: screenData,
  usePorts: () => ({ actions: { requestRefund } }),
}));
vi.mock("next/navigation", () => ({ useParams: () => ({ slug: scope.slug }) }));

const amount = { amount: 250_000, currency: "IDR", label: "Rp 250.000" } as const;
const firstOrder = "test-order-first";
const secondOrder = "test-order-second";
const initialText = "Choose an order to refund.";
const reasonText = "Test refund was requested by the buyer";
const orderControl = () => screen.getByRole("combobox", { name: "Order" });
const reasonControl = () => screen.getByRole("textbox", { name: "Reason" });
const reviewButton = () => screen.getByRole("button", { name: "Review refund" });
const dialog = () => screen.queryByRole("dialog", { name: "Confirm refund" });

async function selectOrder(user: ReturnType<typeof userEvent.setup>, orderId: string) {
  await user.click(orderControl());
  await user.click(within(screen.getByRole("listbox")).getByRole("option", { name: new RegExp(orderId) }));
}

const view = () => <I18nProvider initialLocale="en"><CommerceOrdersScreen /></I18nProvider>;

async function seedData(): Promise<CommerceOpsPayload> {
  const { ports } = createDemoRuntime();
  await ports.demo?.switchIdentity("u_rani");
  const demo = await ports.data.get("CO-05");
  const makeOrder = (id: string, listingTitle: string): CommerceOpsPayload["orders"][number] => ({
    id, listingTitle, state: "fulfilled", stateLabel: "Fulfilled", tone: "success", total: amount,
    placedAt: "2026-12-10", receiptRef: null,
  });
  return {
    ...demo,
    orders: [makeOrder(firstOrder, "First course"), makeOrder(secondOrder, "Second course")],
    refundQuotes: {
      [firstOrder]: { paymentId: "payment-first", amount, simulated: true },
      [secondOrder]: { paymentId: "payment-second", amount, simulated: true },
    },
  };
}

const scrollDescriptor = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "scrollIntoView");

beforeEach(async () => {
  Object.defineProperty(HTMLElement.prototype, "scrollIntoView", { configurable: true, value: vi.fn() });
  scope.key = "owner-session";
  scope.slug = "nusantara";
  requestRefund.mockReset();
  reload.mockReset();
  screenData.mockReturnValue({ data: await seedData(), status: "success", reload });
});

afterEach(() => {
  if (scrollDescriptor) Object.defineProperty(HTMLElement.prototype, "scrollIntoView", scrollDescriptor);
  else Reflect.deleteProperty(HTMLElement.prototype, "scrollIntoView");
});

describe("CO-05 stale refund UI state", () => {
  it("discards the first order's reason when a different order is selected after canceling review", async () => {
    const user = userEvent.setup();
    render(view());
    await selectOrder(user, firstOrder);
    await user.type(reasonControl(), reasonText);
    await user.click(reviewButton());
    const firstReview = screen.getByRole("dialog", { name: "Confirm refund" });
    expect(within(firstReview).getByText(`Order reference: ${firstOrder}`)).toBeVisible();
    await user.click(within(firstReview).getByRole("button", { name: "Cancel" }));
    expect(dialog()).not.toBeInTheDocument();

    await selectOrder(user, secondOrder);
    expect(reasonControl()).toHaveValue("");
    expect(reviewButton()).toBeDisabled();
    await user.type(reasonControl(), "A different buyer requested this refund");
    await user.click(reviewButton());
    const secondReview = screen.getByRole("dialog", { name: "Confirm refund" });
    expect(within(secondReview).getByText(`Order reference: ${secondOrder}`)).toBeVisible();
    expect(within(secondReview).queryByText(`Order reference: ${firstOrder}`)).not.toBeInTheDocument();
    expect(requestRefund).not.toHaveBeenCalled();
  });

  it.each(["key", "slug"] as const)("clears an open review when the scope %s changes", async (field) => {
    const user = userEvent.setup();
    const { rerender } = render(view());
    await selectOrder(user, firstOrder);
    await user.type(reasonControl(), reasonText);
    await user.click(reviewButton());
    expect(dialog()).toBeVisible();

    scope[field] = field === "key" ? "another-session" : "aurora";
    rerender(view());
    expect(dialog()).not.toBeInTheDocument();
    expect(orderControl()).toHaveTextContent(initialText);
    expect(reasonControl()).toHaveValue("");
    expect(reviewButton()).toBeDisabled();
    expect(requestRefund).not.toHaveBeenCalled();
  });

  it("does not show a late refund receipt in the replacement session", async () => {
    const user = userEvent.setup();
    let complete: (result: RefundResult) => void = () => { throw new Error("Refund was not submitted."); };
    requestRefund.mockImplementation(() => new Promise<RefundResult>((resolve) => { complete = resolve; }));
    const { rerender } = render(view());
    await selectOrder(user, firstOrder);
    await user.type(reasonControl(), reasonText);
    await user.click(reviewButton());
    const review = screen.getByRole("dialog", { name: "Confirm refund" });
    await user.click(within(review).getByRole("button", { name: "Record refund" }));
    expect(requestRefund).toHaveBeenCalledTimes(1);

    scope.key = "replacement-session";
    rerender(view());
    await act(async () => complete({
      status: "recorded", message: "Simulated refund recorded. No money moved.",
      refund: { amount, remaining: { ...amount, amount: 0, label: "Rp 0" }, orderStatus: "Refunded" },
    }));
    expect(dialog()).not.toBeInTheDocument();
    expect(screen.queryByText("Refund recorded", { exact: true })).not.toBeInTheDocument();
    expect(screen.queryByText(`Order reference: ${firstOrder}`)).not.toBeInTheDocument();
    expect(orderControl()).toHaveTextContent(initialText);
    expect(reasonControl()).toHaveValue("");
  });

  it("keeps a recorded receipt visible when the follow-up reload fails", async () => {
    const user = userEvent.setup();
    requestRefund.mockResolvedValue({
      status: "recorded", message: "Simulated refund recorded. No money moved.",
      refund: { amount, remaining: { ...amount, amount: 0, label: "Rp 0" }, orderStatus: "Refunded" },
    });
    const { rerender } = render(view());
    await selectOrder(user, firstOrder);
    await user.type(reasonControl(), reasonText);
    await user.click(reviewButton());
    const review = screen.getByRole("dialog", { name: "Confirm refund" });

    // The dialog body is the accessible description, and Close is usable
    // before submission but disabled while the refund is in flight.
    const describedBy = review.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    expect(document.getElementById(describedBy ?? "")).toHaveTextContent("Rp 250.000");
    expect(within(review).getByRole("button", { name: "Close dialog" })).not.toBeDisabled();

    await user.click(within(review).getByRole("button", { name: "Record refund" }));
    expect(await screen.findByText("Refund recorded", { exact: true })).toBeVisible();

    screenData.mockReturnValue({
      data: null, status: "error",
      error: { code: "error", message: "Orders could not be reloaded." }, reload,
    });
    rerender(view());
    expect(screen.getByText("Refund recorded", { exact: true })).toBeVisible();
    expect(screen.getByText(`Order reference: ${firstOrder}`)).toBeVisible();
    expect(screen.getByText(/order list could not be reloaded/i)).toBeVisible();
    expect(screen.getByText("Orders could not be reloaded.")).toBeVisible();
  });
});
