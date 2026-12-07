"use client";

import { useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type {
  CheckoutPayload,
  CommerceOpsPayload,
  CommerceReportPayload,
  LearningMutationResult,
  ListingManagerPayload,
  MyOrdersPayload,
  StorefrontPayload,
} from "@/lib/api/types";
import styles from "./commerce.module.css";

function ScopeBar({ scope }: { scope: StorefrontPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Commerce workspace scope")}>
      <span className={styles.scopeItem}>{scope.tenantName}</span>
      <span className={styles.scopeItem}>{t(scope.roleLabel)}</span>
      <span className={styles.scopeItem}>{t(scope.branchLabel)}</span>
      {showBranchBadge ? (
        <Badge tone={scope.branchScope === "all" ? "neutral" : "accent"}>
          {scope.branchScope === "all" ? t("All permitted branches") : t("Single branch")}
        </Badge>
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
  const { data, status, error, reload } = useScreenData("CO-01");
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
  const line = data.cart[0];

  const submit = async () => {
    if (!line) return;
    setPending(true);
    setResult(null);
    try {
      setResult(await ports.actions.submitCheckout({ listingId: line.listingId, quoteId: data.quote.id }));
    } catch {
      setResult({ status: "blocked", message: "The checkout could not be recorded." });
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
                    const response = await ports.actions.reQuoteCheckout({ listingId: line.listingId });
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
  const { data, status, error, reload } = useScreenData("CO-05");
  // Held above the loading gate so a refetch after a refund does not discard the confirmation.
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading commerce orders" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <CommerceOrdersContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function CommerceOrdersContent({
  data,
  reload,
  result,
  setResult,
}: {
  data: CommerceOpsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [orderId, setOrderId] = useState(data.orders[0]?.id ?? "");
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);

  const refund = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.requestRefund({ orderId, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The refund could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader eyebrow="Commerce admin" title="Orders & reconciliation" description={data.refundPolicy} />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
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
      <Card title="Orders">
        <DataTable table={data.table} />
      </Card>
      <div className={styles.twoCol}>
        <Card title="Refund an order">
          <div className={styles.stack}>
            <Field label="Order" htmlFor="refund-order">
              <Select id="refund-order" value={orderId} onChange={(event) => setOrderId(event.target.value)}>
                {data.orders.map((order) => (
                  <option key={order.id} value={order.id}>
                    {order.id} · {order.stateLabel}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Reason" htmlFor="refund-reason" required hint="Required by the server; the request stores it.">
              <Textarea id="refund-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
            </Field>
            <div className={styles.actions}>
              <Button variant="primary" onClick={refund} disabled={pending}>
                {pending ? "Recording…" : "Record refund"}
              </Button>
            </div>
          </div>
        </Card>
        <div className={styles.stack}>
          <Card title="Reconciliation" description="Commerce and SaaS ledgers are separate.">
            <ul className={styles.list}>
              {data.reconciliation.map((entry) => (
                <li key={entry.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(entry.label)}</span>
                    <span className={styles.listMeta}>
                      {entry.ledger === "commerce" ? t("Commerce ledger") : t("SaaS subscription ledger")} · {entry.amount.label}
                    </span>
                  </div>
                  <Badge tone={entry.tone}>{entry.state}</Badge>
                </li>
              ))}
            </ul>
          </Card>
          <Card title="Disputes">
            {data.disputes.length === 0 ? (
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
  const { data, status, error, reload } = useScreenData("CO-06");
  if (status === "loading") return <LoadingState label="Loading sales report" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <CommerceReportContent data={data} />;
}

function CommerceReportContent({ data }: { data: CommerceReportPayload }) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const exportReport = async () => {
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
        title="Sales"
        description={`${t(data.period.label)} · ${data.period.from} → ${data.period.to}`}
        actions={<Badge tone={data.export.tone}>{data.export.stateLabel}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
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
      <Card title="Export" description={data.export.disabledReason}>
        <div className={styles.actions}>
          <Button variant="primary" onClick={exportReport} disabled={pending}>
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