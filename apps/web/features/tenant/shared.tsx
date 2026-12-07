"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { Badge } from "@/components/ui/controls";
import { Icon } from "@/components/ui/icons";
import { Alert } from "@/components/ui/states";
import { useT } from "@/lib/i18n/provider";
import { useApp } from "@/lib/api/context";
import type { NoticeVM, QueueItemVM, TenantScopeVM } from "@/lib/api/types";
import styles from "./tenant.module.css";

/**
 * The "Synthetic demo data" badge is only true in the demo runtime. In live
 * mode the same screen renders server records, so the badge is not shown at all
 * instead of mislabelling live data.
 */
export function DemoDataBadge() {
  const { isDemo } = useApp();
  if (!isDemo) return null;
  return <Badge tone="neutral">Synthetic demo data</Badge>;
}

export function ScopeBar({ scope }: { scope: TenantScopeVM }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Workspace scope")}>
      <span className={styles.scopeItem}>
        <Icon name="building" size={16} /> {scope.tenantName}
      </span>
      <span className={styles.scopeItem}>
        <Icon name="users" size={16} /> {t(scope.roleLabel)}
      </span>
      <span className={styles.scopeItem}>
        <Icon name="filter" size={16} /> {t(scope.branchLabel)}
      </span>
      <div className={styles.scopeBadges}>
        {showBranchBadge ? (
          <Badge tone={scope.branchScope === "all" ? "neutral" : "accent"}>
            {scope.branchScope === "all" ? t("All permitted branches") : t("Single branch")}
          </Badge>
        ) : null}
        <Badge tone="info">{scope.planName}</Badge>
        <Badge tone={scope.grants.organization ? "success" : "neutral"}>
          {scope.grants.organization ? t("Organization access") : t("Read-only scope")}
        </Badge>
      </div>
    </div>
  );
}

export function ScopeNotice({ scope }: { scope: TenantScopeVM }) {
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

export function QueueList({
  items,
  emptyText,
  showItemAction = false,
}: {
  items: QueueItemVM[];
  emptyText: string;
  showItemAction?: boolean;
}) {
  const t = useT();
  if (items.length === 0) return <p className={styles.muted}>{t(emptyText)}</p>;
  return (
    <ul className={styles.queueList}>
      {items.map((item) => {
        const inlineAction = showItemAction ? item.actionLabel : undefined;
        const inner = (
          <>
            <span className={styles.queueIcon} data-tone={item.tone} aria-hidden="true">
              <Icon name={item.tone === "danger" || item.tone === "warning" ? "alert" : "info"} size={16} />
            </span>
            <span className={styles.queueBody}>
              <span className={styles.queueTitle}>{t(item.title)}</span>
              <span className={styles.queueMeta}>{t(item.meta)}</span>
              {item.due || inlineAction ? (
                <span className={styles.queueFoot}>
                  {item.due ? (
                    <span className={styles.queueDue} data-tone={item.tone}>
                      {t(item.due)}
                    </span>
                  ) : null}
                  {inlineAction ? <span className={styles.queueInlineAction}>{t(inlineAction)}</span> : null}
                </span>
              ) : null}
            </span>
            {item.href ? <Icon name="chevron-right" size={16} className={styles.queueChevron} /> : null}
          </>
        );
        return (
          <li key={item.id} className={styles.queueItem}>
            {item.href ? (
              <Link href={item.href} className={styles.queueRowLink}>
                {inner}
              </Link>
            ) : (
              <div className={styles.queueRow}>{inner}</div>
            )}
          </li>
        );
      })}
    </ul>
  );
}

export function StageStepper({
  steps,
}: {
  steps: { id: string; label: string; state: "done" | "active" | "pending" | "blocked"; detail?: string }[];
}) {
  const t = useT();
  return (
    <ol className={styles.stepper} aria-label={t("Request stages")}>
      {steps.map((step, index) => (
        <li key={step.id} className={styles.step} data-state={step.state}>
          <span className={styles.stepMark} aria-hidden="true">
            {step.state === "done" ? <Icon name="check" size={16} /> : index + 1}
          </span>
          <span className={styles.stepBody}>
            <span className={styles.stepLabel}>
              {t(step.label)} <span className="visually-hidden">({t(step.state)})</span>
            </span>
            {step.detail ? <span className={styles.stepDetail}>{t(step.detail)}</span> : null}
          </span>
        </li>
      ))}
    </ol>
  );
}

export function ScrollableRegion({
  label,
  className,
  children,
}: {
  label: string;
  className?: string;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <div tabIndex={0} role="region" aria-label={t(label)} className={className}>
      {children}
    </div>
  );
}

export function BulletList({ items, label }: { items: string[]; label: string }) {
  const t = useT();
  return (
    <ul className={styles.bulletList} aria-label={t(label)}>
      {items.map((item) => (
        <li key={item}>{t(item)}</li>
      ))}
    </ul>
  );
}

export function FieldNote({ children }: { children: ReactNode }) {
  const t = useT();
  return <p className={styles.fieldNote}>{typeof children === "string" ? t(children) : children}</p>;
}
