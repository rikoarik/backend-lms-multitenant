"use client";

import type { ReactNode } from "react";
import { portErrorCopy } from "@/lib/api/errors";
import type { PortErrorCode, StatusTone } from "@/lib/api/types";
import { cx } from "@/lib/ui/cx";
import { useT } from "@/lib/i18n/provider";
import { Button, ButtonLink } from "./controls";
import { Icon } from "./icons";
import styles from "./ui.module.css";

const alertTone: Record<StatusTone, string | undefined> = {
  neutral: styles.alertNeutral,
  accent: styles.alertInfo,
  success: styles.alertSuccess,
  warning: styles.alertWarning,
  danger: styles.alertDanger,
  info: styles.alertInfo,
};

const alertIcon: Record<StatusTone, "info" | "warning" | "alert" | "check"> = {
  neutral: "info",
  accent: "info",
  success: "check",
  warning: "warning",
  danger: "alert",
  info: "info",
};

export function Alert({
  tone = "neutral",
  title,
  children,
  action,
}: {
  tone?: StatusTone;
  title?: string;
  children: ReactNode;
  action?: ReactNode;
}) {
  const t = useT();
  return (
    <div className={cx(styles.alert, alertTone[tone])} role={tone === "danger" ? "alert" : "status"}>
      <span className={styles.alertIcon}>
        <Icon name={alertIcon[tone]} size={20} />
      </span>
      <div style={{ flex: 1, minWidth: 0 }}>
        {title ? <strong style={{ display: "block", marginBottom: "var(--space-1)" }}>{t(title)}</strong> : null}
        {typeof children === "string" ? t(children) : children}
      </div>
      {action ? <div>{action}</div> : null}
    </div>
  );
}

export function EmptyState({
  icon = "folder",
  title,
  description,
  action,
}: {
  icon?: "folder" | "search" | "book" | "calendar" | "users" | "chart";
  title: string;
  description: string;
  action?: ReactNode;
}) {
  const t = useT();
  return (
    <div className={styles.statePanel}>
      <span className={styles.stateIcon}>
        <Icon name={icon} size={24} />
      </span>
      <h3 className={styles.stateTitle}>{t(title)}</h3>
      <p className={styles.stateDesc}>{t(description)}</p>
      {action ? <div className={styles.stateActions}>{action}</div> : null}
    </div>
  );
}

const errorIconTone: Record<PortErrorCode, string | undefined> = {
  session_expired: styles.stateIconWarning,
  denied: styles.stateIconWarning,
  not_found: styles.stateIconInfo,
  timeout: styles.stateIconWarning,
  offline: styles.stateIconWarning,
  error: styles.stateIconDanger,
  quota: styles.stateIconWarning,
  suspended: styles.stateIconDanger,
  unavailable: styles.stateIconDanger,
};

const RETRYABLE_CODES: ReadonlySet<PortErrorCode> = new Set(["timeout", "offline", "error"]);

export function ErrorState({
  code,
  message,
  onRetry,
  context,
  headingLevel = "h3",
}: {
  code: PortErrorCode;
  message?: string;
  onRetry?: () => void;
  context?: string;
  headingLevel?: "h1" | "h3";
}) {
  const t = useT();
  const copy = portErrorCopy[code] ?? portErrorCopy.error;
  const destination: Partial<Record<PortErrorCode, string>> = {
    session_expired: "/auth/sign-in",
    denied: "/account/workspaces",
    suspended: "/account/workspaces",
    quota: "/account/workspaces",
    not_found: "/account/profile",
    unavailable: "/status/recovery",
  };
  const href = destination[code];
  const TitleTag = headingLevel === "h1" ? "h1" : "h3";

  return (
    <div className={styles.statePanel} role="alert">
      <span className={cx(styles.stateIcon, errorIconTone[code])}>
        <Icon name={code === "offline" ? "wifi-off" : code === "denied" ? "lock" : "alert"} size={24} />
      </span>
      <TitleTag className={styles.stateTitle}>{t(copy.title)}</TitleTag>
      <p className={styles.stateDesc}>{message ? t(message) : t(copy.description)}</p>
      {context ? <p className={styles.metricDef}>{t(context)}</p> : null}
      <div className={styles.stateActions}>
        {RETRYABLE_CODES.has(code) && onRetry ? (
          <Button variant="primary" icon="refresh" onClick={onRetry}>
            {t("Try again")}
          </Button>
        ) : href ? (
          <ButtonLink href={href} variant="primary">
            {code === "denied" || code === "quota" || code === "suspended" ? t("Open workspaces") : t(copy.action)}
          </ButtonLink>
        ) : (
          <ButtonLink href="/status/recovery" variant="secondary">
            {t("Open recovery states")}
          </ButtonLink>
        )}
      </div>
    </div>
  );
}

export function LoadingState({ label, rows = 4 }: { label?: string; rows?: number }) {
  const t = useT();
  return (
    <div aria-busy="true" aria-live="polite">
      <span className="visually-hidden">{label ? t(label) : t("Loading")}</span>
      <div className={cx(styles.skeleton, styles.skeletonTitle)} />
      {Array.from({ length: rows }, (_, index) => (
        <div
          key={index}
          className={cx(styles.skeleton, styles.skeletonLine)}
          style={{ width: index % 3 === 0 ? "88%" : "70%" }}
        />
      ))}
    </div>
  );
}

export function SkeletonBlock({ height = "var(--space-8)" }: { height?: string }) {
  return <div className={styles.skeleton} style={{ height }} aria-hidden="true" />;
}
