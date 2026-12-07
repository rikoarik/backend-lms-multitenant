"use client";

import { useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { BillingPayload, PlanChangeVM, TenantMutationResult } from "@/lib/api/types";
import { ScopeBar, ScopeNotice } from "./shared";
import styles from "./tenant.module.css";

export function BillingScreen() {
  const { data, status, error, reload } = useScreenData("TN-07");
  if (status === "loading") return <LoadingState label="Loading subscription" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <BillingContent data={data} />;
}

function BillingContent({ data }: { data: BillingPayload }) {
  const t = useT();
  const ports = usePorts();
  const [preview, setPreview] = useState<PlanChangeVM | null>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<TenantMutationResult | null>(null);

  const requestChange = async () => {
    if (!preview) return;
    setPending(true);
    try {
      const response = await ports.actions.requestTenantChange({
        kind: "plan_change",
        planId: preview.id,
        reason: "Plan change reviewed from the billing page.",
      });
      setResult(response);
      setPreview(null);
    } catch {
      setResult({ status: "blocked", message: "The plan change could not be requested." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings"
        title="Subscription & SaaS invoices"
        description="This page covers the tenant's own LMS subscription only. Course sales for learners live in commerce and keep a separate ledger."
        actions={
          <Button variant="primary" disabledReason={data.payDisabledReason}>
            {t("Pay outstanding invoice")}
          </Button>
        }
        meta={
          <>
            <Badge tone={data.subscription.status === "active" ? "success" : "warning"}>
              {data.subscription.statusLabel}
            </Badge>
            <span>{t(data.subscription.planName)}</span>
            <span>{t("Renews {date}", { date: data.subscription.renewalAt })}</span>
            <Badge tone="neutral">Synthetic demo data</Badge>
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />

      {data.pastDue ? (
        <Alert tone="warning" title={t("Invoice {id} is past due", { id: data.pastDue.invoiceId })}>
          {t("{amount} was due {dueAt}. {restriction} {note}", {
            amount: data.pastDue.amountLabel,
            dueAt: data.pastDue.dueAt,
            restriction: t(data.pastDue.restriction),
            note: t(data.pastDue.note),
          })}
        </Alert>
      ) : null}
      {data.subscription.trialEndsAt ? (
        <Alert tone="info" title="Trial period">
          {t("The trial ends {date}. Choose a plan before then; no card is charged in this demo.", {
            date: data.subscription.trialEndsAt,
          })}
        </Alert>
      ) : null}
      {result ? (
        <Alert tone={result.status === "blocked" ? "warning" : "info"} title="Plan change">
          {result.message}
        </Alert>
      ) : null}

      <Card
        title="Current subscription"
        description="Plan values, seat counts and renewal dates come from server records; the amounts shown are examples."
        action={<Badge tone="accent">{data.subscription.currency}</Badge>}
      >
        <DefinitionList
          items={[
            { label: "Plan", value: `${t(data.subscription.planName)} · ${t(data.subscription.statusLabel)}` },
            { label: "Seats", value: data.subscription.seats },
            { label: "Next renewal", value: data.subscription.renewalAt },
            { label: "Billing contact", value: data.subscription.billingContact },
            { label: "Pricing note", value: data.subscription.note },
          ]}
        />
        <div className={styles.cardActions}>
          <Button size="sm" variant="secondary" disabledReason={data.payDisabledReason}>
            Update payment method
          </Button>
          <Button size="sm" variant="tertiary" disabledReason="Invoice PDF rendering is not connected in this demo.">
            Download latest invoice
          </Button>
        </div>
      </Card>

      <Card
        title="Invoices"
        description="SaaS invoices only. Course orders, refunds and tuition appear in their own ledgers."
        action={<Badge tone="neutral">{t("{count} records", { count: data.invoices.length })}</Badge>}
      >
        <DataTable table={data.invoiceTable} />
        <p className={styles.fieldNote}>
          {t("A payment is verified by a signed provider webhook. The UI never marks an invoice paid on its own.")}
        </p>
      </Card>

      <section aria-labelledby="tn-plans">
        <h2 className={styles.sectionHeading} id="tn-plans">
          {t("Plans")}
        </h2>
        <div className={styles.planGrid}>
          {data.plans.map((plan) => (
            <div key={plan.id} className={styles.planCard} data-current={plan.current}>
              <div className={styles.roleHead}>
                <h3 className={styles.planName}>{t(plan.name)}</h3>
                {plan.current ? <Badge tone="accent">{t("Current")}</Badge> : <Badge tone="neutral">{plan.changeKind}</Badge>}
              </div>
              <p className={styles.planPrice}>{t(plan.priceLabel)}</p>
              <p className={styles.planNote}>{t(plan.billingPeriod)}</p>
              <ul className={styles.bulletList} aria-label={t("{name} limits", { name: t(plan.name) })}>
                {plan.limits.map((limit) => (
                  <li key={limit}>{t(limit)}</li>
                ))}
              </ul>
              <p className={styles.planNote}>{t("Effective {date}", { date: plan.effectiveDate })}</p>
              <div className={styles.cardActions}>
                <Button
                  size="sm"
                  variant={plan.current ? "tertiary" : "secondary"}
                  disabled={plan.current}
                  disabledReason={plan.current ? "This is the current plan." : undefined}
                  onClick={() => {
                    setResult(null);
                    setPreview(plan);
                  }}
                >
                  {t("Preview change")}
                </Button>
              </div>
            </div>
          ))}
        </div>
      </section>

      <Card
        title={data.commerce.title}
        description={data.commerce.description}
        action={<Badge tone={data.commerce.enabled ? "success" : "neutral"}>{data.commerce.enabled ? "Enabled" : "Not enabled"}</Badge>}
      >
        {data.commerce.metrics.length > 0 ? (
          <DefinitionList items={data.commerce.metrics.map((metric) => ({ label: metric.label, value: metric.value }))} />
        ) : null}
        <p className={styles.fieldNote}>{t(data.commerce.note)}</p>
        <div className={styles.cardActions}>
          <Button
            size="sm"
            variant="secondary"
            disabledReason="Course commerce is managed by its own module, permissions and ledger; it is not part of this subscription."
          >
            {data.commerce.actionLabel}
          </Button>
        </div>
      </Card>

      <Alert tone="info" title="Separation of ledgers">
        The SaaS subscription (plan, seats, invoices) is separate from course commerce (listings, learner payments,
        refunds). A change in one never silently changes the other.
      </Alert>

      <ConfirmDialog
        open={preview !== null}
        title={preview ? t("Preview: {name}", { name: t(preview.name) }) : "Preview plan change"}
        confirmLabel="Request plan change"
        onCancel={() => setPreview(null)}
        onConfirm={() => void requestChange()}
        pending={pending}
      >
        {preview ? (
          <div className={styles.dialogForm}>
            <DefinitionList
              items={[
                { label: "Price", value: `${t(preview.priceLabel)} · ${t(preview.billingPeriod)}` },
                { label: "Effective date", value: preview.effectiveDate },
                { label: "Tax", value: preview.taxNote },
                { label: "Change", value: preview.changeKind },
              ]}
            />
            <p className={styles.filterLabel}>{t("Impact")}</p>
            <ul className={styles.bulletList} aria-label={t("Plan change impact")}>
              {preview.impact.map((item) => (
                <li key={item}>{t(item)}</li>
              ))}
            </ul>
            <Alert tone="warning" title="No charge and no entitlement change">
              {data.changeDisabledReason}
            </Alert>
          </div>
        ) : null}
      </ConfirmDialog>

      <Alert tone="info" title="Pricing status">
        {t("{note} Tax and proration require the approved billing contract.", { note: t(data.note) })}
      </Alert>
    </div>
  );
}
