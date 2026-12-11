"use client";

import { useScreenData } from "@/lib/api/context";
import type { PlatformUsagePayload } from "@/lib/api/types";
import { Badge } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Chart } from "@/components/ui/feedback";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice, ServiceList } from "./shared";
import styles from "./platform.module.css";

export function PlatformUsageScreen() {
  const { data, status, error, reload } = useScreenData("PL-06");
  if (status === "loading") return <LoadingState label="Loading usage" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <UsageContent data={data} />;
}

function UsageContent({ data }: { data: PlatformUsagePayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console"
        title="Usage, cost & health"
        description="Metering is synthetic. Cost signals are labelled estimates and never replace a verified invoice."
        meta={
          <>
            <Badge tone="neutral">{data.access.roleLabel}</Badge>
            <span>{t("As of {asOf}", { asOf: data.asOf })}</span>
            <Badge tone="info">Null means not reported</Badge>
          </>
        }
      />
      <AccessNotice access={data.access} />
      <Alert tone="info" title="Null is not zero">
        {data.nullNote}
      </Alert>

      <Chart chart={data.chart} />

      <Card title="Usage by tenant" description="Per tenant and per service; a missing feed is shown as not reported." flush>
        <DataTable table={data.usageTable} />
      </Card>

      <section aria-labelledby="usage-costs">
        <h2 className="visually-hidden" id="usage-costs">
          {t("Cost signals")}
        </h2>
        <div className={styles.costGrid}>
          {data.health.costSignals.map((signal) => (
            <div key={signal.id} className={styles.costCard}>
              <p className={styles.costLabel}>{t(signal.label)}</p>
              <p className={styles.costValue}>{signal.valueLabel ? t(signal.valueLabel) : t("Not reported")}</p>
              {signal.estimated ? <Badge tone="warning">ESTIMATED</Badge> : null}
              <p className={styles.muted}>{t(signal.methodNote)}</p>
            </div>
          ))}
        </div>
        <p className={styles.muted}>{t(data.health.costNote)}</p>
      </section>

      <div className={styles.grid2}>
        <Card title="Service health" description="Each row states the checked-at time. No SLA is invented.">
          <ServiceList services={data.health.services} />
        </Card>
        <Card title="Incidents" description="Severity, scope and resolution. Affected tenants are named only as scope.">
          <ul className={styles.grantList} aria-label={t("Service incidents")}>
            {data.health.incidents.map((incident) => (
              <li key={incident.id} className={styles.grantRow}>
                <div className={styles.grantBody}>
                  <p className={styles.grantTitle}>
                    {t(incident.service)}{" "}
                    <Badge
                      tone={
                        incident.severity === "critical" ? "danger" : incident.severity === "major" ? "warning" : "neutral"
                      }
                    >
                      {incident.severityLabel}
                    </Badge>{" "}
                    <Badge tone={incident.resolvedAt ? "success" : "warning"}>
                      {incident.resolvedAt ? "Resolved" : "Open"}
                    </Badge>
                  </p>
                  <p className={styles.muted}>{t(incident.summary)}</p>
                  <DefinitionList
                    items={[
                      { label: "Started", value: incident.startedAt.slice(0, 16).replace("T", " ") },
                      {
                        label: "Resolved",
                        value: incident.resolvedAt ? incident.resolvedAt.slice(0, 16).replace("T", " ") : "Not yet",
                      },
                      { label: "Scope", value: incident.scope },
                    ]}
                  />
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </div>

      <Alert tone="warning" title="Over-quota behavior">
        {data.overQuotaNote}
      </Alert>
      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
    </div>
  );
}
