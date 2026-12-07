"use client";

import { useMemo, useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Timeline } from "@/components/ui/feedback";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { AuditPayload, TenantMutationResult } from "@/lib/api/types";
import { DemoDataBadge, ScopeBar, ScopeNotice, StageStepper } from "./shared";
import styles from "./tenant.module.css";

const FILTER_KEYWORDS: Record<string, string[]> = {
  security: ["support access", "suspend", "role", "export"],
  billing: ["invoice", "billing", "payment"],
  members: ["member", "invit", "roster"],
};

export function AuditScreen() {
  const { data, status, error, reload } = useScreenData("TN-10");
  if (status === "loading") return <LoadingState label="Loading audit trail" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <AuditContent data={data} />;
}

function AuditContent({ data }: { data: AuditPayload }) {
  const t = useT();
  const ports = usePorts();
  const [filter, setFilter] = useState("all");
  const [caseId, setCaseId] = useState(data.supportAccess.caseOptions[0]?.id ?? "");
  const [scope, setScope] = useState(data.supportAccess.scopeOptions[0]?.id ?? "");
  const [duration, setDuration] = useState(data.supportAccess.durationOptions[1]?.value ?? "4");
  const [reason, setReason] = useState("");
  const [accessError, setAccessError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<TenantMutationResult | null>(null);
  const [transferOpen, setTransferOpen] = useState(false);
  const [transferRecipient, setTransferRecipient] = useState(data.ownerTransfer.candidates[0]?.email ?? "");
  const [transferReason, setTransferReason] = useState("");

  const events = useMemo(() => {
    const keywords = FILTER_KEYWORDS[filter];
    if (!keywords) return data.events;
    return data.events.filter((event) => {
      const haystack = `${event.action} ${event.target ?? ""} ${event.reason ?? ""}`.toLowerCase();
      return keywords.some((keyword) => haystack.includes(keyword));
    });
  }, [data.events, filter]);

  const requestAccess = async () => {
    if (!reason.trim()) {
      setAccessError("A reason is required for scoped support access.");
      setResult(null);
      return;
    }
    setAccessError(null);
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.requestTenantChange({
        kind: "support_access",
        caseId,
        scope,
        durationHours: Number(duration),
        reason: reason.trim(),
      });
      setResult(response);
    } catch {
      setResult({ status: "blocked", message: "The support access request could not be submitted." });
    } finally {
      setPending(false);
    }
  };

  const startTransfer = async () => {
    if (!transferRecipient || !transferReason.trim()) {
      setResult({
        status: "validation_error",
        message: "Choose a recipient and record a reason before continuing.",
        fields: ["recipient", "reason"],
      });
      return;
    }
    setPending(true);
    try {
      const response = await ports.actions.requestTenantChange({
        kind: "owner_transfer",
        recipientEmail: transferRecipient,
        reason: transferReason.trim(),
      });
      setResult(response);
      setTransferOpen(false);
    } catch {
      setResult({ status: "blocked", message: "The owner transfer could not be started." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings"
        title="Audit & support access"
        description="Append-only tenant audit, bounded platform support access and the owner transfer workflow. High-risk changes require re-authentication."
        actions={
          <Button variant="danger" onClick={() => setTransferOpen(true)}>
            {t("Review owner transfer")}
          </Button>
        }
        meta={
          <>
            <span>{data.events.length} {t("audit events")}</span>
            <Badge tone={data.supportAccess.current?.active ? "warning" : "neutral"}>
              {data.supportAccess.current?.active ? t("Support access active") : t("No support access")}
            </Badge>
            <DemoDataBadge />
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />

      {data.supportAccess.current?.active ? (
        <Alert tone="warning" title="Platform support access is active">
          {t("Case {caseId} · {scope} · expires {expires} · approved by {approver} · reason: {reason}", {
            caseId: data.supportAccess.current.caseId,
            scope: t(data.supportAccess.current.scope),
            expires: data.supportAccess.current.expiresAt,
            approver: data.supportAccess.current.approvedBy,
            reason: t(data.supportAccess.current.reason),
          })}
        </Alert>
      ) : null}
      {result ? (
        <Alert tone={result.status === "requires_reauth" ? "warning" : result.status === "blocked" ? "danger" : "info"} title="Request result">
          {result.message}
        </Alert>
      ) : null}

      <Card
        title="Audit trail"
        description="Actor, action, time, scope and reason. Content is never edited or deleted from the UI."
        action={
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="audit-filter">
              {t("Filter events")}
            </label>
            <Select id="audit-filter" value={filter} onChange={(event) => setFilter(event.target.value)}>
              {data.filterOptions.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
        }
      >
        {events.length === 0 ? (
          <p className={styles.muted}>{t("No audit events match this filter in the demo record.")}</p>
        ) : (
          <Timeline events={events} />
        )}
      </Card>

      <Card
        title="Request scoped support access"
        description="Support access is time-limited, scoped and visible while active. It never grants impersonation or payment actions."
      >
        <div className={styles.formGrid}>
          <Field label="Support case" htmlFor="support-case" hint="A case reference is required.">
            <Select id="support-case" value={caseId} onChange={(event) => setCaseId(event.target.value)}>
              {data.supportAccess.caseOptions.map((option) => (
                <option key={option.id} value={option.id}>
                  {option.label}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Scope" htmlFor="support-scope">
            <Select id="support-scope" value={scope} onChange={(event) => setScope(event.target.value)}>
              {data.supportAccess.scopeOptions.map((option) => (
                <option key={option.id} value={option.id}>
                  {option.label}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Duration" htmlFor="support-duration">
            <Select id="support-duration" value={duration} onChange={(event) => setDuration(event.target.value)}>
              {data.supportAccess.durationOptions.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </Field>
          <Field
            label="Reason"
            htmlFor="support-reason"
            required
            hint="Recorded in the audit trail."
            error={accessError ?? undefined}
          >
            <Input
              id="support-reason"
              value={reason}
              onChange={(event) => {
                setReason(event.target.value);
                if (accessError) setAccessError(null);
              }}
              placeholder="e.g. assisted onboarding review"
            />
          </Field>
        </div>
        <div className={styles.cardActions}>
          <Button
            variant="primary"
            size="sm"
            loading={pending}
            disabledReason={data.supportAccess.confirmDisabledReason}
            onClick={() => void requestAccess()}
          >
            {t("Request access")}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabledReason="Ending an active support session requires the platform console; the tenant can only see and request it."
          >
            {t("End active session")}
          </Button>
        </div>
        <p className={styles.fieldNote}>{t(data.supportAccess.policy)}</p>
      </Card>

      <Card
        title="Owner transfer"
        description="Ownership controls billing, export and recovery. The last owner can never be removed."
        action={<Badge tone="danger">High risk</Badge>}
      >
        <div className={styles.grid2}>
          <div>
            <DefinitionList
              items={[
                { label: "Current owner", value: data.ownerTransfer.currentOwner },
                { label: "Candidates", value: data.ownerTransfer.candidates.map((candidate) => `${candidate.name} (${candidate.role})`).join(", ") || "None eligible" },
              ]}
            />
            <ul className={styles.bulletList} aria-label={t("Owner transfer requirements")}>
              {data.ownerTransfer.requirements.map((requirement) => (
                <li key={requirement}>{t(requirement)}</li>
              ))}
            </ul>
          </div>
          <div>
            <StageStepper steps={data.ownerTransfer.steps.map((step, index) => ({ id: `ot_${index}`, label: step.label, state: step.state }))} />
          </div>
        </div>
        <div className={styles.cardActions}>
          <Button variant="danger" size="sm" disabledReason={data.ownerTransfer.confirmDisabledReason}>
            Continue to re-authentication
          </Button>
        </div>
        <p className={styles.fieldNote}>{t(data.ownerTransfer.warning)}</p>
      </Card>

      <Card title="Audit boundaries" description="What the tenant record does and does not expose.">
        <ul className={styles.bulletList} aria-label={t("Audit boundaries")}>
          {data.notes.map((note) => (
            <li key={note}>{t(note)}</li>
          ))}
        </ul>
      </Card>

      <ConfirmDialog
        open={transferOpen}
        title="Start owner transfer?"
        confirmLabel="Continue to re-authentication"
        onCancel={() => setTransferOpen(false)}
        onConfirm={() => void startTransfer()}
        pending={pending}
        destructive
      >
        <div className={styles.dialogForm}>
          <p>
            {t(
              "A recipient must accept explicitly, and you must re-authenticate before the server executes the transfer. Billing and export authority move with ownership.",
            )}
          </p>
          <Field label="Recipient" htmlFor="transfer-recipient" required>
            <Select
              id="transfer-recipient"
              value={transferRecipient}
              onChange={(event) => setTransferRecipient(event.target.value)}
            >
              {data.ownerTransfer.candidates.map((candidate) => (
                <option key={candidate.id} value={candidate.email}>
                  {candidate.name} · {candidate.role}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Reason" htmlFor="transfer-reason" required>
            <Textarea
              id="transfer-reason"
              rows={3}
              value={transferReason}
              onChange={(event) => setTransferReason(event.target.value)}
              placeholder="Recorded with the audit entry in production."
            />
          </Field>
          <Alert tone="danger" title="Not executed in this demo">
            {data.ownerTransfer.confirmDisabledReason}
          </Alert>
        </div>
      </ConfirmDialog>
    </div>
  );
}
