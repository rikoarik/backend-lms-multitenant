"use client";

import { useState } from "react";
import { Badge, Button, ButtonLink, Progress } from "@/components/ui/controls";
import { Card, DataTable, MetricCard, PageHeader } from "@/components/ui/layout";
import { Chart, Checklist } from "@/components/ui/feedback";
import { Icon } from "@/components/ui/icons";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import { TERMS } from "@/lib/navigation";
import type { TenantOverviewPayload } from "@/lib/api/types";
import { NoticeList, QueueList, ScopeNotice } from "./shared";
import styles from "./tenant.module.css";

export function TenantOverviewScreen() {
  const { data, status, error, reload } = useScreenData("TN-01");
  if (status === "loading") return <LoadingState label="Loading workspace overview" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <OverviewContent data={data} />;
}

function OverviewContent({ data }: { data: TenantOverviewPayload }) {
  const t = useT();
  const { activeMembership } = useApp();
  const slug = data.scope.slug;
  const preset = activeMembership?.preset;
  const createLabel =
    preset === "school"
      ? "Create subject"
      : preset === "corporate"
        ? "Create training"
        : preset && TERMS[preset]
          ? `Create ${TERMS[preset].course.toLowerCase()}`
          : "Create course";
  const isPastDue = data.scope.lifecycle === "past_due";
  const [showCompleted, setShowCompleted] = useState(false);
  const completedCount = data.onboarding.items.filter((item) => item.state === "done").length;
  const remainingItems = data.onboarding.items.filter((item) => item.state !== "done");
  const visibleChecklist =
    showCompleted || remainingItems.length === 0 ? data.onboarding.items : remainingItems;

  return (
    <div className={styles.page}>
      <PageHeader
        title={t("{tenantName} overview", { tenantName: data.scope.tenantName })}
        description={`${t(data.scope.branchLabel)} · ${t(data.period.label)} (${data.period.from} → ${data.period.to})`}
        actions={
          <>
            <ButtonLink
              href={`/t/${slug}/learning/courses`}
              variant="primary"
              icon="plus"
              disabledReason={isPastDue ? "Publishing new content is restricted while billing is past due." : undefined}
            >
              {t(createLabel)}
            </ButtonLink>
            <ButtonLink href={`/t/${slug}/settings/branding`} variant="secondary" icon="settings">
              {t("Workspace settings")}
            </ButtonLink>
          </>
        }
      />

      <ScopeNotice scope={data.scope} />

      {data.notices.length > 0 ? (
        <details className={styles.noticeDisclosure}>
          <summary className={styles.noticeSummary}>
            <span className={styles.noticeSummaryLeft}>
              <Icon name="alert" size={16} />
              <strong>
                {data.notices.length} {t("workspace")} {data.notices.length === 1 ? t("notice") : t("notices")}
              </strong>
              <span className={styles.noticePreview}>
                {data.notices.map((notice) => t(notice.title)).join(" · ")}
              </span>
            </span>
            <Icon name="chevron-down" size={16} />
          </summary>
          <div className={styles.noticeBody}>
            <NoticeList notices={data.notices} />
          </div>
        </details>
      ) : null}

      <section aria-labelledby="tn-metrics">
        <h2 className="visually-hidden" id="tn-metrics">
          {t("Key metrics")}
        </h2>
        <div className={styles.metrics}>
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
      </section>

      <div className={styles.twoCol}>
        <div className={styles.overviewStack}>
          <Chart chart={data.activity} />
          <Card
            title="Branch scope"
            action={
              <ButtonLink href={`/t/${slug}/organization/branches`} size="sm" variant="secondary">
                {t("Manage branches")}
              </ButtonLink>
            }
          >
            <DataTable table={data.branchTable} />
          </Card>
        </div>

        <Card
          title="Setup checklist"
          action={<Badge tone="accent">{data.onboarding.done}/{data.onboarding.total}</Badge>}
        >
          <div className={styles.checklistProgress}>
            <Progress
              label="Activation checklist"
              value={data.onboarding.done}
              max={data.onboarding.total}
              valueLabel={`${data.onboarding.done} / ${data.onboarding.total}`}
              tone={data.onboarding.done === data.onboarding.total ? "success" : "accent"}
            />
            <Checklist items={visibleChecklist} />
            <div className={styles.cardActions}>
              <ButtonLink href={data.onboarding.action.href ?? "/onboarding/checklist"} size="sm" variant="secondary">
                {data.onboarding.action.label}
              </ButtonLink>
              {completedCount > 0 && remainingItems.length > 0 ? (
                <Button size="sm" variant="tertiary" onClick={() => setShowCompleted((value) => !value)}>
                  {showCompleted ? t("Hide completed") : t("Show completed ({count})", { count: completedCount })}
                </Button>
              ) : null}
            </div>
          </div>
        </Card>
      </div>

      <section aria-labelledby="tn-queues">
        <h2 className="visually-hidden" id="tn-queues">
          {t("Operational queues")}
        </h2>
        <div className={styles.queueGrid}>
          {data.queues.map((queue) => {
            const countTone = queue.items.some((item) => item.tone === "danger")
              ? "danger"
              : queue.items.some((item) => item.tone === "warning")
                ? "warning"
                : "neutral";
            return (
              <Card
                key={queue.id}
                title={queue.title}
                flush={queue.items.length > 0}
                action={
                  queue.href && queue.actionLabel ? (
                    <ButtonLink href={queue.href} size="sm" variant="secondary" iconAfter="arrow-right">
                      {queue.actionLabel}
                    </ButtonLink>
                  ) : (
                    <Badge tone={countTone}>{`${queue.items.length}`}</Badge>
                  )
                }
              >
                {queue.items.length === 0 ? (
                  <Alert tone="success">{queue.emptyText}</Alert>
                ) : (
                  <QueueList items={queue.items} emptyText={queue.emptyText} showItemAction={!queue.href} />
                )}
              </Card>
            );
          })}
        </div>
      </section>
    </div>
  );
}
