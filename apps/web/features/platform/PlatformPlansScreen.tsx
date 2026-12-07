"use client";

import { useState } from "react";
import { usePorts, useScreenData } from "@/lib/api/context";
import type { PlatformChangeResult, PlatformPlansPayload } from "@/lib/api/types";
import { buildPlanDiff, moduleLabel } from "@/lib/platform";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Select, Textarea } from "@/components/ui/forms";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice } from "./shared";
import styles from "./platform.module.css";

export function PlatformPlansScreen() {
  const { data, status, error, reload } = useScreenData("PL-03");
  if (status === "loading") return <LoadingState label="Loading plans" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <PlansContent data={data} reload={reload} />;
}

function PlansContent({ data, reload }: { data: PlatformPlansPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [fromId, setFromId] = useState(data.defaultFromId);
  const [toId, setToId] = useState(data.defaultToId);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<PlatformChangeResult | null>(null);

  const from = data.plans.find((plan) => plan.id === fromId) ?? data.plans[0];
  const to = data.plans.find((plan) => plan.id === toId) ?? data.plans[1] ?? data.plans[0];
  const diff = from && to ? buildPlanDiff(from, to) : null;
  const blockedReason = data.publishDisabledReason ?? diff?.publishBlockedReason;

  const publish = async () => {
    if (!diff) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.requestPlatformChange({
        kind: "plan_publish",
        planId: diff.to.id,
        reason: reason.trim(),
        effectiveAt: diff.effectiveAt,
      });
      setResult(response);
      if (response.status !== "validation_error") {
        setConfirmOpen(false);
        setReason("");
        reload();
      }
    } catch {
      setResult({ status: "blocked", message: "The publish request could not be submitted." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console"
        title="Plans & entitlements"
        description="Versioned plan catalog and entitlement diff. Publishing is a server action that only applies to new subscriptions from the effective date."
        meta={
          <>
            <Badge tone="neutral">{data.access.roleLabel}</Badge>
            <span>{t("As of {asOf}", { asOf: data.asOf })}</span>
          </>
        }
      />
      <AccessNotice access={data.access} />
      {result ? (
        <Alert
          tone={result.status === "validation_error" || result.status === "blocked" ? "danger" : "warning"}
          title="Publish request"
        >
          {result.message}
        </Alert>
      ) : null}

      <Card title="Plan versions" flush>
        <DataTable table={data.table} />
      </Card>

      {diff && from && to ? (
        <>
          <Card
            title="Entitlement diff preview"
            description="Compare a published version with a draft. Nothing is saved by previewing."
          >
            <div className={styles.filterRow}>
              <div className={styles.filterField}>
                <label className={styles.filterLabel} htmlFor="plan-from">
                  {t("From")}
                </label>
                <Select id="plan-from" value={from.id} onChange={(event) => setFromId(event.target.value)}>
                  {data.plans.map((plan) => (
                    <option key={plan.id} value={plan.id}>
                      {`${plan.versionLabel} · ${t(plan.statusLabel)}`}
                    </option>
                  ))}
                </Select>
              </div>
              <div className={styles.filterField}>
                <label className={styles.filterLabel} htmlFor="plan-to">
                  {t("To")}
                </label>
                <Select id="plan-to" value={to.id} onChange={(event) => setToId(event.target.value)}>
                  {data.plans.map((plan) => (
                    <option key={plan.id} value={plan.id}>
                      {`${plan.versionLabel} · ${t(plan.statusLabel)}`}
                    </option>
                  ))}
                </Select>
              </div>
            </div>
            <div className={styles.grid2}>
              <div>
                <DefinitionList
                  items={[
                    { label: "From", value: `${diff.from.label} (${t(from.statusLabel)})` },
                    { label: "To", value: `${diff.to.label} (${t(to.statusLabel)})` },
                    { label: "Effective date", value: to.effectiveLabel },
                    { label: "Effective rule", value: diff.effectiveRule },
                    {
                      label: "Modules added",
                      value: diff.modulesAdded.length
                        ? diff.modulesAdded.map((key) => t(moduleLabel(key))).join(", ")
                        : "None",
                    },
                    {
                      label: "Modules removed",
                      value: diff.modulesRemoved.length
                        ? diff.modulesRemoved.map((key) => t(moduleLabel(key))).join(", ")
                        : "None",
                    },
                    { label: "Potentially affected tenants", value: "Tenants on the published version keep it until renewal; the tenants table lists each renewal date." },
                  ]}
                />
              </div>
              <div>
                <p className={styles.filterLabel}>{t("Limit changes")}</p>
                {diff.limitChanges.length === 0 ? (
                  <p className={styles.muted}>{t("No numeric limit changes in this diff.")}</p>
                ) : (
                  <DefinitionList
                    items={diff.limitChanges.map((change) => ({
                      label: `${t(change.label)} · ${t(change.direction)}`,
                      value: `${change.from} → ${change.to}`,
                    }))}
                  />
                )}
                <ul className={styles.grantList} aria-label={t("Diff impacts")}>
                  {diff.impacts.map((impact) => (
                    <li key={impact} className={styles.grantRow}>
                      <p className={styles.muted}>{t(impact)}</p>
                    </li>
                  ))}
                </ul>
              </div>
            </div>
            <div className={styles.actions}>
              <Button variant="primary" disabledReason={blockedReason} onClick={() => setConfirmOpen(true)}>
                Publish version
              </Button>
              <span className={styles.muted}>
                {blockedReason ? t(blockedReason) : t("Publishing requires confirmation, a reason and re-authentication.")}
              </span>
            </div>
          </Card>

          <Card title="Publish gate" description="Every requirement is enforced by a server action, not by this console.">
            <ul className={styles.grantList}>
              {data.publishRequirements.map((item) => (
                <li key={item} className={styles.grantRow}>
                  <p className={styles.muted}>{t(item)}</p>
                </li>
              ))}
            </ul>
            <p className={styles.muted}>{t(data.effectiveRule)}</p>
          </Card>
        </>
      ) : (
        <Alert tone="info">No plan version is available to compare.</Alert>
      )}

      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}

      <ConfirmDialog
        open={confirmOpen}
        title={t("Publish {label}?", { label: diff?.to.label ?? t("plan version") })}
        confirmLabel="Confirm publish (requires re-auth)"
        pending={pending}
        onCancel={() => setConfirmOpen(false)}
        onConfirm={() => void publish()}
      >
        <div className={styles.stack}>
          <Alert tone="warning" title="This changes entitlements for new subscriptions">
            {t(
              "Effective {rule} Existing tenants keep {fromLabel} until renewal. The server applies the change only after re-authentication and a second approval.",
              {
                rule: diff?.effectiveRule ? t(diff.effectiveRule) : "",
                fromLabel: diff?.from.label ?? "",
              },
            )}
          </Alert>
          <DefinitionList
            items={[
              { label: "Version", value: `${diff?.from.label} → ${diff?.to.label}` },
              {
                label: "Modules added",
                value: diff?.modulesAdded.length ? diff.modulesAdded.map((key) => t(moduleLabel(key))).join(", ") : "None",
              },
              {
                label: "Limit changes",
                value: diff?.limitChanges.length
                  ? diff.limitChanges.map((change) => `${t(change.label)}: ${change.from} → ${change.to}`).join(" · ")
                  : "None",
              },
            ]}
          />
          <Field label="Reason" htmlFor="plan-publish-reason" required hint="At least 8 characters; stored with the audit entry.">
            <Textarea
              id="plan-publish-reason"
              rows={3}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
              placeholder="e.g. raise the AI allowance for the next billing period"
            />
          </Field>
          <Alert tone="danger" title="Not executed in this demo">
            No entitlement is written and no tenant is migrated. The request returns a re-authentication requirement.
          </Alert>
        </div>
      </ConfirmDialog>
    </div>
  );
}
