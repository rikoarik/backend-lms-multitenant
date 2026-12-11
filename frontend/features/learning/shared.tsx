"use client";

import type { ReactNode } from "react";
import { Badge } from "@/components/ui/controls";
import { Icon } from "@/components/ui/icons";
import { MetricCard } from "@/components/ui/layout";
import { Alert, EmptyState } from "@/components/ui/states";
import { useT } from "@/lib/i18n/provider";
import type {
  ChecklistItemVM,
  LearningMutationResult,
  LearningScopeVM,
  MetricVM,
  NoticeVM,
  TableVM,
} from "@/lib/api/types";
import styles from "./learning.module.css";

export function ScopeBar({ scope }: { scope: LearningScopeVM }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Learning workspace scope")}>
      <span className={styles.scopeItem}>
        <Icon name="building" size={16} /> {scope.tenantName}
      </span>
      <span className={styles.scopeItem}>
        <Icon name="users" size={16} /> {t(scope.roleLabel)}
      </span>
      <span className={styles.scopeItem}>
        <Icon name="book" size={16} /> {t(scope.branchLabel)}
      </span>
      {showBranchBadge ? (
        <Badge tone={scope.branchScope === "all" ? "neutral" : "accent"}>
          {scope.branchScope === "all" ? t("All permitted branches") : t("Single branch")}
        </Badge>
      ) : null}
      <Badge tone={scope.lifecycle === "active" ? "success" : "warning"}>{t(scope.lifecycle)}</Badge>
    </div>
  );
}

export function ScopeNotice({ scope }: { scope: LearningScopeVM }) {
  if (!scope.scopeNotice) return null;
  return (
    <Alert tone="info" title="Scope in effect">
      {scope.scopeNotice}
    </Alert>
  );
}

export function NoticeList({ notices }: { notices: NoticeVM[] }) {
  return (
    <>
      {notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </>
  );
}

export function ResultAlert({
  result,
  onDismiss,
}: {
  result: LearningMutationResult | null;
  onDismiss?: () => void;
}) {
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
      <span>{t(result.message)}</span>
      {onDismiss ? (
        <button type="button" className={styles.listMeta} onClick={onDismiss}>
          {t("Dismiss")}
        </button>
      ) : null}
    </Alert>
  );
}

export function Checklist({ items, title }: { items: ChecklistItemVM[]; title: string }) {
  const t = useT();
  return (
    <div className={styles.tight}>
      <span className={styles.sectionLabel}>{t(title)}</span>
      <ul className={styles.checklist}>
        {items.map((item) => (
          <li key={item.id} className={styles.checkItem} data-state={item.state}>
            <span className={styles.checkMark} aria-hidden="true">
              {item.state === "done" ? <Icon name="check" size={16} /> : item.state === "blocked" ? "!" : "·"}
            </span>
            <span>
              <strong>{t(item.label)}</strong>
              <span className="visually-hidden"> ({t(item.state)})</span>
              <span className={styles.listMeta}>: {t(item.description)}</span>
              {item.help ? <span className={styles.listMeta}> {t(item.help)}</span> : null}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function Metrics({ metrics }: { metrics: MetricVM[] }) {
  return (
    <div className={styles.metrics}>
      {metrics.map((metric) => (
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
  );
}

export function TableCard({
  title,
  description,
  table,
  children,
  action,
}: {
  title: string;
  description?: string;
  table: TableVM;
  children?: ReactNode;
  action?: ReactNode;
}) {
  const t = useT();
  return (
    <section className={styles.stack}>
      <div className={styles.row}>
        <div className={styles.tight}>
          <h2 className={styles.listTitle}>{t(title)}</h2>
          {description ? <p className={styles.muted}>{t(description)}</p> : null}
        </div>
        {action}
      </div>
      {table.rows.length === 0 ? (
        <EmptyState title={table.emptyTitle} description={table.emptyDescription} />
      ) : (
        children
      )}
    </section>
  );
}

export function DataTableShell({ children }: { children: ReactNode }) {
  return <div className={styles.stack}>{children}</div>;
}
