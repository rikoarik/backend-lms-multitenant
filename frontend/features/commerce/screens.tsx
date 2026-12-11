"use client";

import { useState } from "react";
import { useParams, usePathname } from "next/navigation";
import { Badge, Button } from "@/components/ui/controls";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type {
  CheckoutPayload,
  CommerceOpsPayload,
  CommerceReportPayload,
  LearningMutationResult,
  ListingManagerPayload,
  MutationReceipt,
  MyOrdersPayload,
  RefundResult,
  StorefrontPayload,
} from "@/lib/api/types";
import styles from "./commerce.module.css";

function ScopeBar({ scope }: { scope: StorefrontPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope === "single";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Commerce workspace scope")}>
      <span className={styles.scopeItem}>{scope.tenantName}</span>
      <span className={styles.scopeItem}>{t(scope.roleLabel)}</span>
      <span className={styles.scopeItem}>{t(scope.branchLabel)}</span>
      {showBranchBadge ? (
        <Badge tone="accent">{t("Single branch")}</Badge>
      ) : null}
    </div>
  );
}

function ResultAlert({ result }: { result: LearningMutationResult | null }) {
  const t = useT();
  if (!result) return null;
  const tone =
    result.status === "validation_error" || result.status === "blocked"
      ? "warning"
      : result.status === "queued"
        ? "info"
        : "success";
  return (
    <Alert tone={tone} title={result.status.replaceAll("_", " ")}>
      {t(result.message)}
    </Alert>
  );
}

export function StorefrontScreen() {
  const { slug } = useParams<{ slug: string }>();
  const pathname = usePathname();
  const { isDemo } = useApp();
  const isPublicRoute = pathname?.startsWith("/s/") ?? false;
  const { data, status, error, reload } = useScreenData(
    "CO-01",
    slug ? { tenantSlug: slug } : {},
    isPublicRoute && !isDemo ? "public" : "session",
  );
  if (status === "loading") return <LoadingState label="Loading storefront" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <StorefrontContent data={data} />;
}

function StorefrontContent({ data }: { data: StorefrontPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader eyebrow="Course commerce" title="Storefront" description="Prices come from the server; no payment provider is connected." />
      <ScopeBar scope={data.scope} />
      <div className={styles.twoCol}>
        <Card title="Listings">
          <ul className={styles.list}>
            {data.listings.map((listing) => (
              <li key={listing.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{t(listing.title)}</span>
                  <span className={styles.listMeta}>{t(listing.summary)}</span>
                  <span className={styles.listMeta}>
                    {listing.price.label} · {t(listing.visibilityLabel)} · {t("seller")} {listing.seller}
                  </span>
                  <span className={styles.listMeta}>{t(listing.refundPolicy)}</span>
                  {listing.actionDisabledReason ? <span className={styles.listMeta}>{t(listing.actionDisabledReason)}</span> : null}
                </div>
                <Badge tone={listing.tone}>{listing.entitlementRequired ? t("Restricted") : t("Public")}</Badge>
              </li>
            ))}
          </ul>
        </Card>
        <div className={styles.stack}>
          <Card title={data.selected ? data.selected.title : "Listing detail"}>
            {data.selected ? (
              <DefinitionList
                items={[
                  { label: "Price", value: data.selected.price.label },
                  { label: "Visibility", value: data.selected.visibilityLabel },
                  { label: "Seller", value: data.selected.seller },
                  { label: "Refunds", value: data.selected.refundPolicy },
                ]}
              />
            ) : (
              <p className={styles.muted}>{t("Select a listing to inspect its terms.")}</p>
            )}
          </Card>
          <Card title="Policies">
            <ul className={styles.list}>
              {data.policies.map((policy) => (
                <li key={policy} className={styles.listMeta}>
                  {t(policy)}
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function CheckoutScreen() {
  const { data, status, error, reload } = useScreenData("CO-02");
  if (status === "loading") return <LoadingState label="Loading checkout" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <CheckoutContent data={data} reload={reload} />;
}

function CheckoutContent({ data, reload }: { data: CheckoutPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  // Kept apart from `result` so a failed status refresh does not drop the
  // receipt the buyer already has.
  const [receipt, setReceipt] = useState<MutationReceipt | null>(null);
  const line = data.cart[0];

  const submit = async () => {
    if (!line) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.submitCheckout({
        listingId: line.listingId,
        quoteId: data.quote.id,
        tenantSlug: data.scope.slug,
        cartRevision: data.quote.revision,
      });
      setResult(response);
      if (response.status !== "blocked" && response.status !== "validation_error") {
        setReceipt(response.receipt ?? null);
      }
    } catch {
      setResult({ status: "blocked", message: "The checkout could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  const refreshStatus = async () => {
    if (!receipt) return;
    setPending(true);
    try {
      const response = await ports.actions.refreshCheckoutStatus({
        orderId: receipt.id,
        tenantSlug: data.scope.slug,
      });
      setResult(response);
      if (response.status !== "blocked" && response.status !== "validation_error" && response.receipt) {
        setReceipt(response.receipt);
      }
    } catch {
      setResult({ status: "blocked", message: "The order status could not be read." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Checkout"
        title="Cart and quote"
        description="Checkout ends pending. No card is charged and no payment is confirmed."
        actions={<Badge tone={data.quote.tone}>{data.quote.stateLabel}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      {receipt ? (
        <Card
          title="Server receipt"
          description="Order and payment state reported by the commerce API. No charge is claimed here."
        >
          <div className={styles.stack}>
            <DefinitionList
              items={[
                { label: "Order", value: receipt.id },
                { label: "Amount", value: receipt.amount },
                { label: "Order status", value: receipt.recordStatus },
                { label: "Payment", value: receipt.paymentStatus },
              ]}
            />
            {receipt.reused ? (
              <p className={styles.muted}>{t("This retry reused an existing order; no second order or charge was created.")}</p>
            ) : null}
            <div className={styles.actions}>
              <Button variant="secondary" onClick={refreshStatus} loading={pending} disabled={pending}>
                Refresh order status
              </Button>
            </div>
          </div>
        </Card>
      ) : null}
      <div className={styles.twoCol}>
        <Card title="Cart">
          {data.cart.length === 0 ? (
            <EmptyState title="Cart is empty" description="Add a listing from the storefront." />
          ) : (
            <ul className={styles.list}>
              {data.cart.map((entry) => (
                <li key={entry.listingId} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(entry.title)}</span>
                    <span className={styles.listMeta}>
                      {t("Quantity {qty} · unit {price}", { qty: entry.quantity, price: entry.unitPrice.label })}
                    </span>
                  </div>
                  <span className={styles.listTitle}>{entry.lineTotal.label}</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card title="Quote" description={t("Quote {id} · expires {expiresAt}", { id: data.quote.id, expiresAt: data.quote.expiresAt })}>
          <div className={styles.stack}>
            <DefinitionList
              items={[
                { label: "Subtotal", value: data.quote.subtotal.label },
                { label: "Tax", value: data.quote.tax.label },
                { label: "Total", value: data.quote.total.label },
              ]}
            />
            {data.quote.expired ? <Alert tone="warning">{data.payment.note}</Alert> : null}
            {data.payment.disabledReason ? <Alert tone="warning">{data.payment.disabledReason}</Alert> : null}
            <ul className={styles.list}>
              {data.requirements.map((requirement) => (
                <li key={requirement} className={styles.listMeta}>
                  {t(requirement)}
                </li>
              ))}
            </ul>
            <div className={styles.actions}>
              <Button
                variant="secondary"
                onClick={async () => {
                  if (!line) return;
                  setPending(true);
                  setResult(null);
                  try {
                    const response = await ports.actions.reQuoteCheckout({
                      listingId: line.listingId,
                      tenantSlug: data.scope.slug,
                    });
                    setResult(response);
                    if (response.status === "recorded" || response.status === "saved") reload();
                  } catch {
                    setResult({ status: "blocked", message: "The cart could not be re-read." });
                  } finally {
                    setPending(false);
                  }
                }}
                disabled={pending || !line}
              >
                {data.quote.expired ? "Request fresh quote" : "Re-read server cart"}
              </Button>
              <Button variant="primary" onClick={submit} disabled={pending || Boolean(data.payment.disabledReason)}>
                {pending ? "Submitting…" : "Submit checkout"}
              </Button>
            </div>
            <p className={styles.muted}>{t(data.payment.note)}</p>
          </div>
        </Card>
      </div>
      <Card title="Policies">
        <ul className={styles.list}>
          {data.policies.map((policy) => (
            <li key={policy} className={styles.listMeta}>
              {policy}
            </li>
          ))}
        </ul>
      </Card>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function MyOrdersScreen() {
  const { data, status, error, reload } = useScreenData("CO-03");
  if (status === "loading") return <LoadingState label="Loading orders" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <MyOrdersContent data={data} />;
}

function MyOrdersContent({ data }: { data: MyOrdersPayload }) {
  return (
    <div className={styles.page}>
      <PageHeader eyebrow="Course commerce" title="My orders" description={data.receiptNote} />
      <ScopeBar scope={data.scope} />
      <Card title="Orders">
        {data.orders.length === 0 ? (
          <EmptyState title="No orders" description={data.emptyNote} />
        ) : (
          <DataTable table={data.table} />
        )}
      </Card>
    </div>
  );
}

export function ListingsScreen() {
  const { data, status, error, reload } = useScreenData("CO-04");
  if (status === "loading") return <LoadingState label="Loading listings" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <ListingsContent data={data} reload={reload} />;
}

function ListingsContent({ data, reload }: { data: ListingManagerPayload; reload: () => void }) {
  const ports = usePorts();
  const [price, setPrice] = useState(data.selected?.price.amount ?? 0);
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const save = async () => {
    if (!data.selected) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.saveListingPrice({
        listingId: data.selected.id,
        priceMinor: price,
        reason,
      });
      setResult(response);
      if (response.status === "saved") reload();
    } catch {
      setResult({ status: "blocked", message: "The price could not be saved." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader eyebrow="Commerce admin" title="Listings" description={data.policy} />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <Card title="Listings">
        <DataTable table={data.table} />
      </Card>
      <div className={styles.twoCol}>
        <Card title={data.selected ? data.selected.title : "Listing"} description={data.saveDisabledReason}>
          <div className={styles.stack}>
            <Field label="Price (minor units)" htmlFor="listing-price" required hint="Whole rupiah, no decimals.">
              <input
                id="listing-price"
                type="number"
                min={0}
                step={1000}
                className={styles.input}
                value={price}
                onChange={(event) => setPrice(Number(event.target.value))}
              />
            </Field>
            <Field label="Reason" htmlFor="listing-reason" hint="Not stored: the API has no price-change reason field.">
              <Textarea id="listing-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
            </Field>
            <div className={styles.actions}>
              <Button variant="primary" onClick={save} disabled={pending || Boolean(data.saveDisabledReason)}>
                {pending ? "Saving…" : "Save price"}
              </Button>
            </div>
          </div>
        </Card>
        <Card title="Visibility vs access">
          <ul className={styles.list}>
            {data.notes.map((note) => (
              <li key={note} className={styles.listMeta}>
                {note}
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </div>
  );
}

export function CommerceOrdersScreen() {
  const { slug } = useParams<{ slug: string }>();
  const { scopeKey } = useApp();
  return <ScopedCommerceOrders key={`${scopeKey}:${slug}`} slug={slug} />;
}

interface RefundOutcome {
  orderId: string;
  result: RefundResult;
}

function ScopedCommerceOrders({ slug }: { slug: string }) {
  const t = useT();
  const { data, status, error, reload } = useScreenData("CO-05", { tenantSlug: slug });
  const [outcome, setOutcome] = useState<RefundOutcome | null>(null);
  if (status === "loading") return <LoadingState label="Loading commerce orders" />;
  if (status === "error" || !data) {
    const recorded = outcome?.result.status === "recorded" ? outcome : null;
    const reloadNote =
      "The refund was recorded, but the order list could not be reloaded. Retry to confirm the updated orders.";
    return (
      <>
        {recorded?.result.refund ? (
          <Alert tone="success" title="Refund recorded">
            <p>{t(recorded.result.message)}</p>
            <p>{t("Refund: {amount}. Order: {status}. Remaining: {remaining}.", {
              amount: recorded.result.refund.amount.label,
              status: t(recorded.result.refund.orderStatus),
              remaining: recorded.result.refund.remaining.label,
            })}</p>
            <p>{t("Order reference: {id}", { id: recorded.orderId })}</p>
            <p>{t(reloadNote)}</p>
          </Alert>
        ) : null}
        <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />
      </>
    );
  }
  return <CommerceOrdersContent data={data} reload={reload} outcome={outcome} setOutcome={setOutcome} />;
}

function CommerceOrdersContent({
  data,
  reload,
  outcome,
  setOutcome,
}: {
  data: CommerceOpsPayload;
  reload: () => void;
  outcome: RefundOutcome | null;
  setOutcome: (outcome: RefundOutcome | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const live = data.refundQuotes !== undefined;
  const refundOrders = live ? data.orders.filter((order) => data.refundQuotes?.[order.id]) : data.orders;
  const [orderId, setOrderId] = useState(live ? "" : refundOrders[0]?.id ?? "");
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const selected = refundOrders.find((order) => order.id === orderId);
  const quote = selected ? data.refundQuotes?.[selected.id] : undefined;
  const reasonError = live && [...reason.trim()].length > 500
    ? "Use 500 characters or fewer for the reason."
    : undefined;
  const needsReload = live && outcome?.result.status === "blocked";
  const unavailable = pending || Boolean(data.refundDisabledReason) || needsReload;
  const result = outcome?.result;

  const refund = async () => {
    if (unavailable || !selected || (live && (!quote || !reason.trim() || reasonError || !confirming))) return;
    setPending(true);
    setOutcome(null);
    try {
      const response = await ports.actions.requestRefund({
        orderId: selected.id, reason, tenantSlug: data.scope.slug,
        paymentId: quote?.paymentId, expectedAmountMinor: quote?.amount.amount, simulated: quote?.simulated,
      });
      setOutcome({ orderId: selected.id, result: response });
      if (response.status === "recorded") reload();
    } catch {
      setOutcome({ orderId: selected.id, result: {
        status: "blocked", message: "The refund could not be verified. Check the order status before retrying.",
      } });
    } finally {
      setConfirming(false);
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader eyebrow="Commerce admin" title="Orders & reconciliation" description={data.refundPolicy} />
      <ScopeBar scope={data.scope} />
      {result?.refund ? (
        <Alert tone="success" title="Refund recorded">
          <p>{t(result.message)}</p>
          <p>{t("Refund: {amount}. Order: {status}. Remaining: {remaining}.", {
            amount: result.refund.amount.label,
            status: t(result.refund.orderStatus),
            remaining: result.refund.remaining.label,
          })}</p>
          {outcome ? <p>{t("Order reference: {id}", { id: outcome.orderId })}</p> : null}
        </Alert>
      ) : <ResultAlert result={result ?? null} />}
      <div className={styles.metrics}>
        {Object.entries(data.counts).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(key)}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <Card
        title="Orders"
        description={data.disputesUnavailable ? "Counts reflect only the returned orders." : undefined}
      >
        <DataTable table={data.table} />
      </Card>
      <div className={styles.twoCol}>
        <Card title="Refund an order" description={data.refundDisabledReason}>
          <div className={styles.stack}>
            <Field label="Order" htmlFor="refund-order">
              <Select
                id="refund-order"
                value={selected?.id ?? ""}
                disabled={unavailable}
                onChange={(event) => {
                  setOrderId(event.target.value);
                  setReason("");
                  setOutcome(null);
                }}
              >
                {!selected || live ? <option value="">{t("Choose an order to refund.")}</option> : null}
                {refundOrders.map((order) => (
                  <option key={order.id} value={order.id}>
                    {order.listingTitle} · {order.total.label} · {t(order.stateLabel)} · {order.id}
                  </option>
                ))}
              </Select>
            </Field>
            <Field
              label="Reason"
              htmlFor="refund-reason"
              required
              hint={live ? "Required. 500 characters maximum." : "Required by the server; the request stores it."}
              error={reasonError}
            >
              <Textarea
                id="refund-reason"
                value={reason}
                disabled={unavailable}
                onChange={(event) => setReason(event.target.value)}
                rows={2}
              />
            </Field>
            <div className={styles.actions}>
              {needsReload ? <Button onClick={() => { setOutcome(null); reload(); }}>Reload orders</Button> : null}
              <Button
                variant="primary"
                onClick={live ? () => setConfirming(true) : refund}
                disabled={unavailable || !selected || (live && (!reason.trim() || Boolean(reasonError)))}
              >
                {live && !data.refundDisabledReason ? "Review refund" : pending ? "Recording…" : "Record refund"}
              </Button>
            </div>
            {live && selected && quote ? (
              <ConfirmDialog
                open={confirming}
                title="Confirm refund"
                confirmLabel="Record refund"
                onConfirm={refund}
                onCancel={() => { if (!pending) setConfirming(false); }}
                destructive
                pending={pending}
              >
                <p>{t("Refund {amount} for {title}?", { amount: quote.amount.label, title: selected.listingTitle })}</p>
                <p>{t("Order reference: {id}", { id: selected.id })}</p>
                <p>{t("A confirmed refund can revoke the buyer’s access to the purchased offerings.")}</p>
                {quote.simulated ? <p>{t("This is a simulator refund. No money will move.")}</p> : null}
              </ConfirmDialog>
            ) : null}
          </div>
        </Card>
        <div className={styles.stack}>
          <Card title="Reconciliation" description="Commerce and SaaS ledgers are separate.">
            {data.settlementLimit && data.reconciliationStatus === "ready" ? (
              <p className={styles.muted}>
                {t("Shows up to the {limit} newest settlement entries.", { limit: data.settlementLimit })}
              </p>
            ) : null}
            {data.reconciliationStatus === "denied" ? (
              <Alert tone="info" title="Settlement access denied">
                Your role can view orders but cannot view the settlement ledger.
              </Alert>
            ) : data.reconciliationStatus === "unavailable" ? (
              <div className={styles.stack}>
                <Alert tone="warning" title="Settlement ledger unavailable">
                  Orders loaded, but the settlement ledger could not be read.
                </Alert>
                <Button onClick={reload}>Retry settlement read</Button>
              </div>
            ) : data.reconciliation.length === 0 ? (
              <EmptyState title="No settlements" description="The server returned no settlement entries." />
            ) : (
              <ul className={styles.list}>
                {data.reconciliation.map((entry) => (
                  <li key={entry.id} className={styles.listItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>
                        {t(entry.label)}{entry.reference ? ` · ${entry.reference}` : ""}
                      </span>
                      <span className={styles.listMeta}>
                        {t(entry.ledger === "commerce" ? "Commerce ledger" : "SaaS subscription ledger")}
                        {" · "}{entry.amount.label}
                      </span>
                    </div>
                    <Badge tone={entry.tone}>{entry.state}</Badge>
                  </li>
                ))}
              </ul>
            )}
          </Card>
          <Card title="Disputes">
            {data.disputesUnavailable ? (
              <Alert tone="info" title="Disputes are not reported">
                The commerce API exposes no dispute records.
              </Alert>
            ) : data.disputes.length === 0 ? (
              <EmptyState title="No disputes" description="The commerce API exposes no dispute records." />
            ) : (
              <ul className={styles.list}>
                {data.disputes.map((dispute) => (
                  <li key={dispute.id} className={styles.listItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>{dispute.orderId}</span>
                      <span className={styles.listMeta}>{dispute.note}</span>
                    </div>
                    <Badge tone={dispute.tone}>{dispute.stateLabel}</Badge>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function CommerceReportScreen() {
  const { slug } = useParams<{ slug: string }>();
  const { scopeKey } = useApp();
  return <ScopedCommerceReport key={`${scopeKey}:${slug}`} slug={slug} />;
}

function ScopedCommerceReport({ slug }: { slug: string }) {
  const { data, status, error, reload } = useScreenData("CO-06", { tenantSlug: slug });
  if (status === "loading") return <LoadingState label="Loading sales report" />;
  if (error?.code === "denied") {
    return (
      <div className={styles.page}>
        <PageHeader title="Settlement access denied" />
        <ErrorState code="denied" message="Your role cannot view the settlement ledger." />
      </div>
    );
  }
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <CommerceReportContent data={data} />;
}

function CommerceReportContent({ data }: { data: CommerceReportPayload }) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const exportReport = async () => {
    if (pending || data.export.disabledReason) return;
    setPending(true);
    setResult(null);
    try {
      setResult(await ports.actions.exportCommerceReport({ format: "csv" }));
    } catch {
      setResult({ status: "blocked", message: "The export could not be queued." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Commerce reports"
        title={data.snapshotNote ? "Settlement snapshot" : "Sales"}
        description={data.period
          ? `${t(data.period.label)} · ${data.period.from} → ${data.period.to}`
          : undefined}
        actions={<Badge tone={data.export.tone}>{data.export.stateLabel}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      {data.snapshotNote && data.settlementLimit ? (
        <p className={styles.muted}>{t(data.snapshotNote, { limit: data.settlementLimit })}</p>
      ) : null}
      {data.metrics.length === 0 ? (
        <EmptyState title="No settlements" description={data.emptyNote} />
      ) : (
        <div className={styles.metrics}>
          {data.metrics.map((metric) => (
            <div key={metric.id} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listMeta}>{t(metric.label)}</span>
                <span className={styles.listTitle}>{metric.value}</span>
                <span className={styles.listMeta}>{t(metric.definition)}</span>
              </div>
            </div>
          ))}
        </div>
      )}
      <Card title="Export" description={data.export.disabledReason ?? data.export.description}>
        <div className={styles.actions}>
          <Button variant="primary" onClick={exportReport} disabled={pending || Boolean(data.export.disabledReason)}>
            {pending ? "Queueing…" : "Queue CSV export"}
          </Button>
        </div>
      </Card>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}