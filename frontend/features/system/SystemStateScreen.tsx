"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";
import { useApp, useScreenData } from "@/lib/api/context";
import { useI18n } from "@/lib/i18n/provider";
import type { SystemReason, SystemStatePayload } from "@/lib/api/types";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { DefinitionList, Card } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Icon } from "@/components/ui/icons";
import { formatDateTime } from "@/lib/format";
import styles from "./system.module.css";

const ACCESS_REASONS: { value: SystemReason; label: string }[] = [
  { value: "no_access", label: "No membership" },
  { value: "module_disabled", label: "Module disabled" },
  { value: "quota", label: "Quota reached" },
  { value: "restricted", label: "Past due restriction" },
  { value: "suspended", label: "Suspended" },
];

const RECOVERY_REASONS: { value: SystemReason; label: string }[] = [
  { value: "offline", label: "Offline" },
  { value: "error", label: "Request failed" },
  { value: "reconnect", label: "Live reconnect" },
  { value: "not_found", label: "Not found" },
  { value: "update_required", label: "Update required" },
];

const WORKSPACES_HREF = "/account/workspaces";

// The sessionless loader cannot resolve tenant-scoped links itself.
function resolveTenantHref(href: string | undefined, activeSlug: string | undefined): string | undefined {
  const prefix = "/t/…/";
  if (!href?.startsWith(prefix)) return href;
  return activeSlug ? `/t/${encodeURIComponent(activeSlug)}/${href.slice(prefix.length)}` : WORKSPACES_HREF;
}

function AccessStatusPanel({ data, activeSlug }: { data: SystemStatePayload; activeSlug?: string }) {
  const { t } = useI18n();
  const primaryHref = resolveTenantHref(data.primary.href, activeSlug) ?? WORKSPACES_HREF;
  const chooseWorkspace = primaryHref === WORKSPACES_HREF;

  return (
    <section className={styles.accessPanel} aria-labelledby="access-status-title">
      <div className={styles.accessStatus}>
        <p className={styles.accessLabel}>{t(data.eyebrow)}</p>
        <span className={styles.accessIcon} aria-hidden="true">
          <Icon name={data.reason === "quota" ? "activity" : data.tone === "danger" ? "alert" : "shield"} />
        </span>
      </div>
      <h1 id="access-status-title" className={styles.title}>{t(data.title)}</h1>
      <p className={styles.accessDescription}>{t(data.description)}</p>
      <div className={styles.accessActions}>
        <ButtonLink
          href={primaryHref}
          variant={data.primary.kind === "danger" && !chooseWorkspace ? "danger" : "primary"}
        >
          {chooseWorkspace ? "Switch workspace" : data.primary.label}
        </ButtonLink>
        {data.secondary?.href ? (
          <ButtonLink href={data.secondary.href} variant="secondary">{data.secondary.label}</ButtonLink>
        ) : null}
      </div>
      <details className={styles.accessDetails}>
        <summary>{t("Access details")}</summary>
        <div className={styles.accessDetailsBody}>
          <p>{t(data.helpText)}</p>
          <DefinitionList items={data.details} />
          {data.requestId ? <p>{t("Reference")}: {data.requestId}</p> : null}
        </div>
      </details>
      <AccessScenarios reason={data.reason} />
    </section>
  );
}

function AccessScenarios({ reason }: { reason: SystemReason }) {
  const { t } = useI18n();
  const reasonLabel = ACCESS_REASONS.find((item) => item.value === reason)?.label;

  return (
    <details className={styles.accessDetails}>
      <summary aria-label={`${t("Preview scenarios")}${reasonLabel ? `: ${t(reasonLabel)}` : ""}`}>
        {t("Preview scenarios")}
        {reasonLabel ? <span className={styles.scenarioLabel}>{t(reasonLabel)}</span> : null}
      </summary>
      <div className={styles.accessDetailsBody}>
        <p>{t("These scenarios only preview the screen. They do not check or change your access.")}</p>
        <ul className={styles.variants}>
          {ACCESS_REASONS.map((item) => (
            <li key={item.value}>
              <Link href={`?reason=${item.value}`} scroll={false} className={`${styles.variant} ${styles.accessVariant}`}
                aria-current={item.value === reason ? "true" : undefined}>
                {t(item.label)}
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </details>
  );
}

function isOneOf(value: string | null, allowed: { value: SystemReason }[]): value is SystemReason {
  return allowed.some((item) => item.value === value);
}

export function SystemStateScreen({ screen }: { screen: "SY-01" | "SY-02" }) {
  const { t, locale } = useI18n();
  const params = useSearchParams();
  const reasons = screen === "SY-01" ? ACCESS_REASONS : RECOVERY_REASONS;
  const requested = params.get("reason");
  const reason = isOneOf(requested, reasons) ? requested : reasons[0]!.value;
  const { data, status, error, reload: retry } = useScreenData(screen, { reason });
  const { isDemo, setScenario, activeMembership } = useApp();
  // A recovery verdict belongs to one variant: keying by reason clears it when the reason changes.
  const [recoveredFor, setRecoveredFor] = useState<string | null>(null);
  const [copiedFor, setCopiedFor] = useState<string | null>(null);
  const recovered = recoveredFor === reason;
  const copied = copiedFor === reason;

  const toneBadge = useMemo(() => {
    if (!data) return null;
    return (
      <Badge
        tone={data.tone}
        icon={data.tone === "danger" ? "alert" : data.tone === "warning" ? "warning" : "info"}
      >
        {data.reason.replaceAll("_", " ")}
      </Badge>
    );
  }, [data]);

  if (status === "loading") return <LoadingState label="Checking access state" />;
  if (status === "error" || !data) {
    return (
      <ErrorState
        code={error?.code ?? "error"}
        message={error?.message}
        onRetry={retry}
        context="The system-state gallery could not load. This is a presentation harness, not a real access decision."
      />
    );
  }

  if (screen === "SY-01") {
    return <AccessStatusPanel data={data} activeSlug={activeMembership?.slug} />;
  }

  const steps = "steps" in data ? data.steps : [];
  const resolvedPrimaryHref = resolveTenantHref(data.primary.href, activeMembership?.slug);
  const resolvedSecondaryHref = resolveTenantHref(data.secondary?.href, activeMembership?.slug);
  const liveRetryUnavailable = !isDemo && reason !== "update_required"
    ? "This preview cannot retry the original request or reconnect a live room."
    : undefined;

  const retryAction = () => {
    if (!isDemo) {
      if (reason === "update_required") window.location.reload();
      return;
    }
    setScenario("success");
    setRecoveredFor(reason);
    retry();
  };

  const copyDraft = async () => {
    try {
      await navigator.clipboard?.writeText("Unsaved lesson block draft (demo preview)");
    } catch {
      // Clipboard can be unavailable; the acknowledgement is still explicit.
    }
    setCopiedFor(reason);
  };

  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div>
          <p className={styles.eyebrow}>{t(data.eyebrow)}</p>
          <h1 className={styles.title}>{t(data.title)}</h1>
          <p className={styles.description}>{t(data.description)}</p>
          <div className={styles.metaRow}>
            {toneBadge}
            <span className={styles.context}>{t(data.contextLabel)}</span>
          </div>
        </div>
        <span className={styles.icon} aria-hidden="true">
          <Icon name={data.reason === "offline" ? "wifi-off" : data.reason === "quota" ? "activity" : "shield"} size={24} />
        </span>
      </header>

      {activeMembership ? (
        <Alert tone="info" title="Context">
          {t("This state is rendered inside {tenant}. No private resource identifiers are shown.", {
            tenant: activeMembership.tenantName,
          })}
        </Alert>
      ) : null}

      <ol className={styles.steps} aria-label={t("Recovery steps")}>
        {(recovered ? steps.map((step) => ({ ...step, state: "done" as const })) : steps).map((step) => (
          <li key={step.label} className={styles.step}>
            <span className={styles.stepMark} data-state={step.state} aria-hidden="true">
              <Icon name={step.state === "done" ? "check" : step.state === "active" ? "refresh" : "clock"} size={16} />
            </span>
            <span>{t(step.label)}</span>
            <span className="visually-hidden">: {t(step.state)}</span>
          </li>
        ))}
      </ol>

      <div className={styles.actions}>
        {resolvedPrimaryHref ? (
          <ButtonLink href={resolvedPrimaryHref} variant="primary" iconAfter="arrow-right">
            {resolvedPrimaryHref === WORKSPACES_HREF ? "Switch workspace" : data.primary.label}
          </ButtonLink>
        ) : recovered ? (
          <Button variant="primary" icon="check" disabledReason="Recovered in this demo preview; no real connection or version change occurred.">
            Recovered (demo)
          </Button>
        ) : (
          <Button
            variant="primary"
            icon={data.reason === "update_required" ? "download" : "refresh"}
            onClick={retryAction}
            disabledReason={liveRetryUnavailable}
          >
            {data.primary.label}
          </Button>
        )}
        {data.secondary ? (
          resolvedSecondaryHref ? (
            <ButtonLink href={resolvedSecondaryHref} variant="secondary">
              {data.secondary.label}
            </ButtonLink>
          ) : data.secondary.label.toLowerCase().includes("copy") ? (
            <Button variant="secondary" icon={copied ? "check" : "copy"} onClick={() => void copyDraft()}>
              {copied ? "Draft copied (demo)" : data.secondary.label}
            </Button>
          ) : (
            <Button variant="secondary" disabledReason="This recovery path needs a live backend action; it is not implemented in the frontend demo.">
              {data.secondary.label}
            </Button>
          )
        ) : null}
      </div>

      {recovered ? (
        <Alert tone="success" title="Preview transition completed">
          The recovery steps are marked done for this demo only. No socket, session token, application version or
          network connection changed.
        </Alert>
      ) : null}
      {copied ? (
        <Alert tone="info" title="Draft copied">
          Synthetic draft text was copied to the clipboard. No real learner content is involved.
        </Alert>
      ) : null}

      <div className={styles.grid}>
        <Card title="Diagnostics" description="Only safe, non-sensitive summary values are shown.">
          <DefinitionList items={data.details.map((item) => ({ label: item.label, value: item.value }))} />
        </Card>
        <Card title="What to do next">
          <p className={styles.help}>{t(data.helpText)}</p>
          {data.requestId ? <p className={styles.request}>{t("Reference")}: {data.requestId}</p> : null}
          {data.lastSyncedAt ? (
            <p className={styles.request}>{t("Last synced")}: {formatDateTime(data.lastSyncedAt, locale)}</p>
          ) : null}
          <p className={styles.help}>
            {t("This is a synthetic state. It never represents a real authorization decision, payment or grade.")}
          </p>
        </Card>
      </div>

      <Card title="State variants" description="Deterministic harness: each state has its own copy and recovery path.">
        <ul className={styles.variants}>
          {reasons.map((item) => (
            <li key={item.value}>
              <Link
                href={`?reason=${item.value}`}
                className={styles.variant}
                aria-current={item.value === data.reason ? "true" : undefined}
              >
                {t(item.label)}
              </Link>
            </li>
          ))}
        </ul>
      </Card>
    </div>
  );
}
