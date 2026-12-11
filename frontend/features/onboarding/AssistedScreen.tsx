"use client";

import { useState } from "react";
import { useScreenData, useApp } from "@/lib/api/context";
import type { AssistedOnboardingPayload } from "@/lib/api/types";
import { Badge, Button, ButtonLink, Segmented } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { Timeline } from "@/components/ui/feedback";
import { formatDateTime } from "@/lib/format";
import { Icon } from "@/components/ui/icons";
import { useI18n } from "@/lib/i18n/provider";
import styles from "./onboarding.module.css";

export function AssistedScreen() {
  const { data, status, error, reload } = useScreenData("ON-03");
  if (status === "loading") return <LoadingState label="Loading case" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <AssistedContent data={data} />;
}

type CaseStatus = "queued" | "running" | "succeeded" | "failed" | "needs_attention";

/**
 * Demo-only status preview. The live screen must never derive a step from the
 * case status: a step is done only when the API says so. This helper exists
 * solely for the isolated demo runtime, where there is no worker to advance a
 * case and the reviewer needs to see every presentation branch.
 */
function previewSteps(
  steps: AssistedOnboardingPayload["provisioning"]["steps"],
  status: CaseStatus,
): AssistedOnboardingPayload["provisioning"]["steps"] {
  if (status === "succeeded") return steps.map((step) => ({ ...step, state: "done" as const }));
  if (status === "failed") {
    return steps.map((step, index) =>
      index === 2 ? { ...step, state: "failed" as const } : index < 2 ? { ...step, state: "done" as const } : step,
    );
  }
  if (status === "queued") {
    return steps.map((step) => ({ ...step, state: "pending" as const, detail: undefined }));
  }
  if (status === "needs_attention") {
    return steps.map((step, index) => (index === 2 ? { ...step, state: "active" as const } : step));
  }
  return steps;
}

function AssistedContent({ data }: { data: AssistedOnboardingPayload }) {
  const { t, locale } = useI18n();
  const { isDemo } = useApp();
  const [previewStatus, setPreviewStatus] = useState<CaseStatus>(data.provisioning.status);
  // Live mode reads the persisted case verbatim; only the demo runtime may
  // preview another status locally.
  const caseStatus = isDemo ? previewStatus : data.provisioning.status;
  const steps = isDemo ? previewSteps(data.provisioning.steps, previewStatus) : data.provisioning.steps;
  const statusTone = caseStatus === "succeeded" ? "success" : caseStatus === "failed" ? "danger" : caseStatus === "needs_attention" ? "warning" : "info";
  const hasSupportGrant = Boolean(data.supportAccess.scope);

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={t("Assisted onboarding · {caseId}", { caseId: data.caseId })}
        title={data.customer}
        description={t(
          "Target workspace {targetTenant}. Assigned to {assignedTo}. Opening this case grants no access on its own.",
          { targetTenant: data.targetTenant, assignedTo: data.assignedTo },
        )}
        actions={<Badge tone={statusTone}>{caseStatus.replaceAll("_", " ")}</Badge>}
        meta={<span>{t("CSV: {file}", { file: data.csvPreview.fileName })}</span>}
      />

      <Alert tone="info" title={isDemo ? "Simulated support case" : "Platform support case"}>
        {isDemo
          ? t(
              "No tenant, CSV import, invitation or domain verification occurs in this frontend. Actions below are shown with explicit reasons instead of simulated success.",
            )
          : t(
              "This case is stored by the API. Opening a case does not create a tenant, import the CSV, send an invitation or verify a domain, and no provisioning worker is connected yet. The buttons below stay disabled, each with its reason.",
            )}
      </Alert>

      {isDemo ? (
        <Card title="Demo status preview" description="Presentation harness only; no provider job is connected.">
          <Segmented<CaseStatus>
            label="Preview provisioning status"
            value={previewStatus}
            onChange={setPreviewStatus}
            options={[
              { value: "queued", label: "Queued" },
              { value: "running", label: "Running" },
              { value: "succeeded", label: "Succeeded" },
              { value: "failed", label: "Failed" },
              { value: "needs_attention", label: "Needs attention" },
            ]}
          />
        </Card>
      ) : null}

      <div className={styles.layout}>
        <div className={styles.stack}>
          <Card title="Provisioning" description="Every step reports its own state; a running case is never shown as complete.">
            <ol className={styles.provisioning}>
              {steps.map((step) => (
                <li key={step.label} className={styles.provisionItem}>
                  <span className={styles.provisionMark} data-state={step.state} aria-hidden="true">
                    <Icon
                      name={step.state === "done" ? "check" : step.state === "failed" ? "close" : step.state === "active" ? "refresh" : "clock"}
                      size={16}
                    />
                  </span>
                  <span>
                    <strong>{t(step.label)}</strong>
                    {step.detail ? <span className={styles.text}>: {t(step.detail)}</span> : null}
                  </span>
                  <span className={styles.provisionState}>{t(step.state)}</span>
                </li>
              ))}
            </ol>
            <p className={styles.text}>
              {t("Step states come from the API; this screen never derives a completed step.")}
            </p>
            {data.provisioning.startedAt ? (
              <p className={styles.text}>
                {t("Started {at}.", {
                  at: formatDateTime(data.provisioning.startedAt, locale),
                })}
              </p>
            ) : null}
          </Card>

          <Card
            title="Roster preview"
            description="Preview only. Validation must be repeated server-side before any import."
            action={
              <Badge tone={data.csvPreview.rows.length === 0 ? "neutral" : data.csvPreview.summary.errors > 0 ? "danger" : "success"}>
                {data.csvPreview.rows.length === 0
                  ? t("No rows")
                  : t("{valid} valid · {warnings} warnings · {errors} errors", {
                      valid: data.csvPreview.summary.valid,
                      warnings: data.csvPreview.summary.warnings,
                      errors: data.csvPreview.summary.errors,
                    })}
              </Badge>
            }
          >
            {data.csvPreview.rows.length === 0 ? (
              <EmptyState icon="folder" title="No CSV rows" description="The preview contains no rows, so no counts are inferred." />
            ) : (
            <div className={styles.csvWrap} tabIndex={0} role="region" aria-label={t("Roster CSV preview; scrolls horizontally to reveal all columns.")}>
              <table className={styles.csvTable}>
                <caption className="visually-hidden">{t("CSV roster preview")}</caption>
                <thead>
                  <tr>
                    {data.csvPreview.columns.map((column) => (
                      <th key={column} scope="col">
                        {t(column)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {data.csvPreview.rows.map((row, index) => (
                    <tr key={`${index}-${row.email}`}>
                      {data.csvPreview.columns.map((column) => (
                        <td key={column}>{row[column] || <span className={styles.missing}>{t("missing")}</span>}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            )}
            <ul className={styles.issues}>
              {data.csvPreview.issues.map((issue) => (
                <li key={`${issue.row}-${issue.field}`}>
                  <Badge tone={issue.severity === "error" ? "danger" : "warning"}>{issue.severity}</Badge>
                  <span>
                    {t("Row {row}, {field}: {message}", {
                      row: issue.row,
                      field: t(issue.field),
                      message: t(issue.message),
                    })}
                  </span>
                </li>
              ))}
            </ul>
            <div className={styles.assistedActions}>
              <Button
                variant="primary"
                disabledReason="Requires the support role plus a connected provisioning worker; no worker runs in this release."
              >
                Fix and revalidate
              </Button>
              <Button
                variant="secondary"
                disabledReason="Owner approval and a signed backend action are required before skipping rows."
              >
                Skip invalid rows
              </Button>
              <Button
                variant="danger"
                disabledReason="Cancelling a case requires the support role and an audited backend action."
              >
                Cancel case
              </Button>
            </div>
          </Card>

          <Card title="Activity" description="Case-scoped audit trail. Private upload contents are not repeated in the log.">
            <Timeline events={data.activity} />
          </Card>
        </div>

        <aside className={styles.aside}>
          <Card title="Planned operator actions" description="Described for the operator flow; this screen does not execute them.">
            <ul className={styles.requirements}>
              {data.allowedActions.map((action) => (
                <li key={action}>{t(action)}</li>
              ))}
            </ul>
            <p className={styles.text}>
              {t(
                "These actions are described for the future operator flow; only the disabled buttons above are rendered here, with reasons.",
              )}
            </p>
          </Card>
          <Card title="Support access">
            <DefinitionList
              items={[
                { label: "Case", value: data.supportAccess.caseId || "—" },
                { label: "Scope", value: hasSupportGrant ? data.supportAccess.scope : t("Not granted") },
                {
                  label: "Expires",
                  value: hasSupportGrant ? formatDateTime(data.supportAccess.expiresAt, locale) : "—",
                },
                { label: "Approved by", value: hasSupportGrant ? data.supportAccess.approvedBy : "—" },
                {
                  label: "Reason",
                  value: hasSupportGrant
                    ? data.supportAccess.reason
                    : t("No time-limited support grant is recorded for this case."),
                },
              ]}
            />
            <p className={styles.text}>{t("Exit is always available and audited. Scope never widens silently.")}</p>
            <ButtonLink href="/onboarding/checklist" variant="secondary" fullWidth>
              View activation checklist
            </ButtonLink>
          </Card>
        </aside>
      </div>
    </div>
  );
}
