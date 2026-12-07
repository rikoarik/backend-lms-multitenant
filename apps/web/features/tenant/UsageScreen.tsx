"use client";

import { Badge, Button, Progress } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { UsagePayload } from "@/lib/api/types";
import { ScopeBar, ScopeNotice } from "./shared";
import styles from "./tenant.module.css";

export function UsageScreen() {
  const { data, status, error, reload } = useScreenData("TN-08");
  if (status === "loading") return <LoadingState label="Loading usage" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <UsageContent data={data} />;
}

function UsageContent({ data }: { data: UsagePayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings"
        title="Usage & add-ons"
        description="Quotas are server records with a definition, reset date and a hard or soft limit. Nothing is estimated when the count is unavailable."
        actions={
          <Button variant="primary" disabledReason={data.overageDisabledReason}>
            Purchase overage
          </Button>
        }
        meta={
          <>
            <span>{t(data.period.label)}</span>
            <span>{t("Resets {date}", { date: data.period.resetAt })}</span>
            <Badge tone="neutral">Synthetic demo data</Badge>
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />
      <Alert tone="info" title="Hard limits, not silent overage">
        {data.overageDisabledReason}
      </Alert>

      <div className={styles.quotaGrid}>
        {data.quotas.map((quota) => {
          const percent = Math.min(100, Math.round((quota.used / Math.max(quota.limit, 1)) * 100));
          return (
            <div key={quota.id} className={styles.quotaCard}>
              <div className={styles.quotaHead}>
                <span className={styles.quotaName}>{t(quota.label)}</span>
                <Badge tone={quota.tone}>{t("{percent}% used", { percent })}</Badge>
              </div>
              <span className={styles.quotaValue}>
                {quota.usedLabel} <span className={styles.quotaMeta}>{t("of")} {quota.limitLabel} {t(quota.unit)}</span>
              </span>
              <Progress
                label={quota.label}
                value={quota.used}
                max={quota.limit}
                valueLabel={`${quota.usedLabel} / ${quota.limitLabel}`}
                tone="accent"
              />
              <p className={styles.quotaMeta}>{t(quota.definition)}</p>
              <DefinitionList
                items={[
                  { label: "Resets", value: quota.resetAt },
                  { label: "At the limit", value: quota.overageNote },
                ]}
              />
            </div>
          );
        })}
      </div>

      <Card
        title="Add-ons"
        description="Add-ons extend a quota or unlock a module. Purchase requires a verified payment provider."
      >
        <div className={styles.grid2}>
          {data.addOns.map((addOn) => (
            <div key={addOn.id} className={styles.roleCard}>
              <div className={styles.roleHead}>
                <div>
                  <h3 className={styles.roleName}>{t(addOn.name)}</h3>
                  <p className={styles.roleSummary}>{t(addOn.description)}</p>
                </div>
                <Badge tone={addOn.status === "active" ? "success" : addOn.status === "requested" ? "info" : "neutral"}>
                  {addOn.statusLabel}
                </Badge>
              </div>
              <div className={styles.roleMeta}>
                <span>{t(addOn.priceLabel)}</span>
                {addOn.dependency ? <span>{t(addOn.dependency)}</span> : null}
              </div>
              <div className={styles.cardActions}>
                <Button size="sm" variant="secondary" disabledReason={addOn.requestDisabledReason}>
                  {t("Request add-on")}
                </Button>
              </div>
            </div>
          ))}
        </div>
        <p className={styles.fieldNote}>{t(data.purchaseDisabledReason)}</p>
      </Card>

      <Card title="Live capacity & providers" description="Live and recording capacity are separate from the learner quota.">
        <DefinitionList items={data.liveCapacity.map((item) => ({ label: item.label, value: `${t(item.value)} · ${t(item.detail)}` }))} />
      </Card>

      <Card title="How usage is measured" description="Definitions shown here come from the plan and metering policy.">
        <ul className={styles.bulletList} aria-label={t("Usage notes")}>
          {data.notes.map((note) => (
            <li key={note}>{t(note)}</li>
          ))}
        </ul>
        <p className={styles.fieldNote}>
          {t("Estimated provider cost is not displayed here; it is a platform-level metric, not a tenant entitlement.")}
        </p>
      </Card>
    </div>
  );
}
