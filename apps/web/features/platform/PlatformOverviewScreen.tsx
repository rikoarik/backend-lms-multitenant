"use client";

import { useScreenData } from "@/lib/api/context";
import { Badge, ButtonLink } from "@/components/ui/controls";
import { Card, DataTable, MetricCard, PageHeader } from "@/components/ui/layout";
import { ErrorState, LoadingState } from "@/components/ui/states";
import { useT } from "@/lib/i18n/provider";
import { ServiceList } from "./shared";
import styles from "./platform.module.css";

export function PlatformOverviewScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("PL-01");
  if (status === "loading") return <LoadingState label="Loading platform overview" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;

  return (
    <div className={styles.page}>
      <PageHeader
        title="Overview"
        description={t("{role} · As of {asOf}", { role: t(data.access.roleLabel), asOf: data.asOf })}
        actions={<ButtonLink href="/platform/tenants" variant="primary" icon="building">Open tenants</ButtonLink>}
      />

      <div className={styles.grid4}>
        {data.metrics.map((metric) => (
          <MetricCard
            key={metric.id}
            label={metric.label}
            value={metric.value}
            delta={metric.delta}
            trend={metric.trend}
            definition={metric.definition}
            period={metric.period}
          />
        ))}
      </div>

      <div className={styles.grid2}>
        <div className={styles.stack}>
          <Card title="Lifecycle">
            <div className={styles.lifecycleRow}>
              {data.lifecycleSummary.map((item) => (
                <Badge key={item.lifecycle} tone={item.tone}>{`${t(item.label)}: ${item.count}`}</Badge>
              ))}
            </div>
          </Card>
          <Card title="Service health">
            <ServiceList services={data.services} />
          </Card>
        </div>
        <Card title="Operational alerts">
          <ul className={styles.alerts}>
            {data.alerts.map((alert) => (
              <li key={alert.id} className={styles.alertRow}>
                <div className={styles.alertBody}>
                  <p className={styles.alertTitle}>{t(alert.title)}</p>
                  <p className={styles.muted}>
                    {t(alert.meta)}
                  </p>
                </div>
                <Badge tone={alert.tone}>{alert.due ?? "Info"}</Badge>
              </li>
            ))}
          </ul>
        </Card>
      </div>

      <Card title="Tenants" flush>
        <DataTable table={data.tenantTable} />
      </Card>

      {data.notes.length > 0 ? (
        <p className={styles.muted}>{data.notes.map((note) => t(note)).join(" · ")}</p>
      ) : null}
    </div>
  );
}
