"use client";

import { useScreenData } from "@/lib/api/context";
import type { PlatformBillingPayload } from "@/lib/api/types";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, MetricCard, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice } from "./shared";
import styles from "./platform.module.css";

export function PlatformBillingScreen() {
  const { data, status, error, reload } = useScreenData("PL-05");
  if (status === "loading") return <LoadingState label="Loading reconciliation" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <BillingContent data={data} />;
}

function BillingContent({ data }: { data: PlatformBillingPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console · subscription ledger"
        title="Subscription reconciliation"
        description="Platform subscription invoices, separate from tenant course commerce. No payment instrument is shown."
        meta={
          <>
            <Badge tone="neutral">{data.access.roleLabel}</Badge>
            <span>{t("As of {asOf}", { asOf: data.asOf })}</span>
            {data.rows.length > 0 ? (
              <Badge tone={data.summary.pending > 0 ? "warning" : "success"}>
                {t("{count} pending verification", { count: data.summary.pending })}
              </Badge>
            ) : (
              <Badge tone="neutral">{t("No reconciliation source")}</Badge>
            )}
          </>
        }
      />
      <AccessNotice access={data.access} />

      <div className={styles.grid4}>
        {data.metrics.map((metric) => (
          <MetricCard
            key={metric.id}
            label={metric.label}
            value={metric.value}
            unit={metric.unit}
            delta={metric.delta}
            trend={metric.trend}
            definition={metric.definition}
            period={metric.period}
          />
        ))}
      </div>

      <Alert tone="info" title="Pending is not paid">
        A pending row is waiting for a provider result; only a verified row with a provider reference is reconciled.
        Refunds, failures and disputes stay visible instead of disappearing from the ledger.
      </Alert>

      <Card title="Invoices" description="Status is derived from the provider result, never from a UI click." flush>
        <DataTable table={data.table} />
      </Card>

      <div className={styles.grid2}>
        <Card title={data.ledger.title} description={data.ledger.description}>
          <ul className={styles.grantList}>
            {data.ledger.points.map((point) => (
              <li key={point} className={styles.grantRow}>
                <p className={styles.muted}>{t(point)}</p>
              </li>
            ))}
          </ul>
          <DefinitionList
            items={[
              { label: "Pending verification", value: String(data.summary.pending) },
              { label: "Verified", value: String(data.summary.verified) },
              { label: "Failed", value: String(data.summary.failed) },
              { label: "Refunded", value: String(data.summary.refunded) },
              { label: "Currency note", value: data.currencyNote },
            ]}
          />
        </Card>
        <Card title="Disputes & export" description="Notes are platform metadata; they never block a tenant's own data export.">
          <ul className={styles.grantList}>
            {data.disputeNotes.map((note) => (
              <li key={note.id} className={styles.grantRow}>
                <div className={styles.grantBody}>
                  <p className={styles.grantTitle}>{note.invoiceId}</p>
                  <p className={styles.muted}>
                    {t(note.note)} · {note.owner} · {note.at.slice(0, 16).replace("T", " ")}
                  </p>
                </div>
              </li>
            ))}
          </ul>
          <p className={styles.muted}>{t(data.cardNote)}</p>
          <div className={styles.actions}>
            <Button variant="secondary" disabledReason={data.exportDisabledReason}>
              Export reconciliation
            </Button>
            <span className={styles.muted}>{t(data.exportDisabledReason)}</span>
          </div>
        </Card>
      </div>

      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
    </div>
  );
}
