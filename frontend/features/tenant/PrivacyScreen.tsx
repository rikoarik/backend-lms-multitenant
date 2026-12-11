"use client";

import { useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Card, DataTable, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type {
  ExportRequestVM,
  LegalHoldVM,
  PolicyFieldVM,
  PrivacyPayload,
  TenantMutationResult,
} from "@/lib/api/types";
import { DemoDataBadge, ScopeBar, ScopeNotice } from "./shared";
import styles from "./tenant.module.css";

export function PrivacyScreen() {
  const { data, status, error, reload } = useScreenData("TN-09");
  if (status === "loading") return <LoadingState label="Loading privacy policy" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <PrivacyContent data={data} reload={reload} />;
}

function PolicyFields({ fields }: { fields: PolicyFieldVM[] }) {
  const t = useT();
  return (
    <div className={styles.grid2}>
      {fields.map((field) => (
        <div key={field.id} className={styles.roleCard}>
          <div className={styles.roleHead}>
            <h3 className={styles.roleName}>{t(field.label)}</h3>
            <Badge tone="neutral">{field.editable ? t("Editable") : t("Read-only")}</Badge>
          </div>
          <p className={styles.roleSummary}>{t(field.description)}</p>
          <p className={styles.cellPrimary}>{t(field.value)}</p>
          {field.disabledReason ? <p className={styles.fieldNote}>{t(field.disabledReason)}</p> : null}
        </div>
      ))}
    </div>
  );
}

type ConfirmTarget =
  | { action: "execute"; request: ExportRequestVM }
  | { action: "reject"; request: ExportRequestVM }
  | { action: "revoke"; hold: LegalHoldVM };

function PrivacyContent({ data, reload }: { data: PrivacyPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [busyId, setBusyId] = useState<string | null>(null);
  const [result, setResult] = useState<TenantMutationResult | null>(null);
  const [confirm, setConfirm] = useState<ConfirmTarget | null>(null);
  const [rejectReason, setRejectReason] = useState("");
  const [rejectError, setRejectError] = useState<string | null>(null);
  const [holdScope, setHoldScope] = useState<"tenant" | "user">("tenant");
  const [holdSubject, setHoldSubject] = useState("");
  const [holdReason, setHoldReason] = useState("");
  const [holdError, setHoldError] = useState<string | null>(null);
  const [revokeReason, setRevokeReason] = useState("");
  const [revokeError, setRevokeError] = useState<string | null>(null);

  const applyResult = (response: TenantMutationResult) => {
    setResult(response);
    if (response.status === "saved" || response.status === "queued" || response.status === "recorded") {
      reload();
    }
  };

  const runVerify = async (request: ExportRequestVM, decision: "begin" | "approve") => {
    if (busyId) return;
    setBusyId(request.id);
    setResult(null);
    try {
      const response = await ports.actions.verifyPrivacyRequest({ requestId: request.id, decision });
      applyResult(response);
    } catch {
      setResult({ status: "blocked", message: "The verification step could not be submitted." });
    } finally {
      setBusyId(null);
    }
  };

  const openReject = (request: ExportRequestVM) => {
    if (busyId) return;
    setRejectReason("");
    setRejectError(null);
    setConfirm({ action: "reject", request });
  };

  const confirmReject = async () => {
    if (!confirm || confirm.action !== "reject" || busyId) return;
    if (!rejectReason.trim()) {
      setRejectError("A reason is required to reject a privacy request.");
      return;
    }
    const request = confirm.request;
    setBusyId(request.id);
    setResult(null);
    try {
      const response = await ports.actions.verifyPrivacyRequest({
        requestId: request.id,
        decision: "reject",
        reason: rejectReason.trim(),
      });
      applyResult(response);
      if (response.status === "saved") setConfirm(null);
    } catch {
      setResult({ status: "blocked", message: "The rejection could not be submitted." });
    } finally {
      setBusyId(null);
    }
  };

  const confirmExecute = async () => {
    if (!confirm || confirm.action !== "execute" || busyId) return;
    const request = confirm.request;
    setBusyId(request.id);
    setResult(null);
    try {
      const response = await ports.actions.executePrivacyRequest({ requestId: request.id });
      applyResult(response);
      setConfirm(null);
    } catch {
      setResult({ status: "blocked", message: "The execution could not be submitted." });
    } finally {
      setBusyId(null);
    }
  };

  const runCreateHold = async () => {
    if (busyId) return;
    if (!holdReason.trim()) {
      setHoldError("A reason is required to place a legal hold.");
      return;
    }
    if (holdScope === "user" && !holdSubject.trim()) {
      setHoldError("A subject user ID is required for a per-user legal hold.");
      return;
    }
    setBusyId("new-hold");
    setResult(null);
    try {
      const response = await ports.actions.createLegalHold({
        scope: holdScope,
        subjectUserId: holdScope === "user" ? holdSubject.trim() : undefined,
        reason: holdReason.trim(),
      });
      applyResult(response);
      if (response.status === "saved") {
        setHoldReason("");
        setHoldSubject("");
        setHoldError(null);
      }
    } catch {
      setResult({ status: "blocked", message: "The legal hold could not be placed." });
    } finally {
      setBusyId(null);
    }
  };

  const openRevoke = (hold: LegalHoldVM) => {
    if (busyId) return;
    setRevokeReason("");
    setRevokeError(null);
    setConfirm({ action: "revoke", hold });
  };

  const confirmRevoke = async () => {
    if (!confirm || confirm.action !== "revoke" || busyId) return;
    if (!revokeReason.trim()) {
      setRevokeError("A reason is required to revoke a legal hold.");
      return;
    }
    const hold = confirm.hold;
    setBusyId(hold.id);
    setResult(null);
    try {
      const response = await ports.actions.revokeLegalHold({
        holdId: hold.id,
        reason: revokeReason.trim(),
      });
      applyResult(response);
      if (response.status === "saved") setConfirm(null);
    } catch {
      setResult({ status: "blocked", message: "The legal hold could not be revoked." });
    } finally {
      setBusyId(null);
    }
  };

  const terminal = (request: ExportRequestVM) =>
    request.state === "completed" || request.state === "rejected";

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings"
        title="Privacy, consent & retention"
        description={
          "Consent, guardian visibility and retention follow approved tenant policy. " +
          "The UI explains the current record and never invents a default."
        }
        actions={
          <Button variant="primary" disabledReason={data.requestDisabledReason}>
            {t("Request tenant export")}
          </Button>
        }
        meta={
          <>
            <span>{t("Last policy review {date}", { date: data.consent.lastReviewedAt })}</span>
            <DemoDataBadge />
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />

      <Alert tone="warning" title="Policy changes are not a UI toggle">
        {data.consent.saveDisabledReason}
      </Alert>

      {result ? (
        <Alert
          tone={result.status === "blocked" ? "danger" : result.status === "validation_error" ? "warning" : "info"}
          title="Request result"
        >
          {t(result.message)}
        </Alert>
      ) : null}

      <Card title={data.consent.title} description={data.consent.summary}>
        <PolicyFields fields={data.consent.fields} />
      </Card>

      <Card title={data.guardian.title} description={data.guardian.summary}>
        <PolicyFields fields={data.guardian.fields} />
      </Card>

      <Card title={data.retention.title} description={data.retention.explanation}>
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <caption>{t("Retention categories and candidate windows")}</caption>
            <thead>
              <tr>
                <th scope="col">{t("Category")}</th>
                <th scope="col">{t("Retention")}</th>
                <th scope="col">{t("Basis")}</th>
                <th scope="col">{t("Note")}</th>
              </tr>
            </thead>
            <tbody>
              {data.retention.rows.map((row) => (
                <tr key={row.id}>
                  <td>
                    <span className={styles.cellPrimary}>{t(row.category)}</span>
                  </td>
                  <td>{t(row.period)}</td>
                  <td>{t(row.basis)}</td>
                  <td>{row.note ? t(row.note) : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <Card
        title="Privacy requests"
        description="Every recorded kind is listed for review. Verification and export execution run on the server."
        action={<Badge tone="neutral">{t("{count} records", { count: data.exportRequests.length })}</Badge>}
      >
        <DataTable table={data.exportTable} />
        {data.exportRequests
          .filter((request) => request.kind)
          .map((request) => (
            <div key={`review-${request.id}`} className={styles.roleCard}>
              <div className={styles.roleHead}>
                <h3 className={styles.roleName}>{request.id}</h3>
                <Badge tone={request.status === "ready" ? "success" : request.status === "denied" ? "danger" : "info"}>
                  {t(request.statusLabel)}
                </Badge>
              </div>
              <p className={styles.roleSummary}>
                {t("{kind} · requested {requestedAt} · subject {subject}", {
                  kind: t(request.scope),
                  requestedAt: request.requestedAt,
                  subject: request.subjectUserId ?? "—",
                })}
              </p>
              {request.note ? <p className={styles.fieldNote}>{t(request.note)}</p> : null}
              <div className={styles.cardActions}>
                {request.canBegin ? (
                  <Button
                    size="sm"
                    variant="secondary"
                    loading={busyId === request.id}
                    disabled={Boolean(busyId && busyId !== request.id)}
                    onClick={() => void runVerify(request, "begin")}
                  >
                    {t("Begin verification")}
                  </Button>
                ) : null}
                {request.canApprove ? (
                  <Button
                    size="sm"
                    variant="primary"
                    loading={busyId === request.id}
                    disabled={Boolean(busyId && busyId !== request.id)}
                    onClick={() => void runVerify(request, "approve")}
                  >
                    {t("Approve")}
                  </Button>
                ) : null}
                {request.canReject ? (
                  <Button
                    size="sm"
                    variant="danger"
                    disabled={Boolean(busyId)}
                    onClick={() => openReject(request)}
                  >
                    {t("Reject")}
                  </Button>
                ) : null}
                {request.canExecute ? (
                  <Button
                    size="sm"
                    variant="primary"
                    disabled={Boolean(busyId)}
                    onClick={() => setConfirm({ action: "execute", request })}
                  >
                    {t("Execute export")}
                  </Button>
                ) : request.kind === "export" && !terminal(request) && request.executeDisabledReason ? (
                  <Button size="sm" variant="secondary" disabledReason={request.executeDisabledReason}>
                    {t("Execute export")}
                  </Button>
                ) : null}
              </div>
              {!request.canExecute && request.executeDisabledReason && request.kind !== "export" ? (
                <p className={styles.fieldNote}>{t(request.executeDisabledReason)}</p>
              ) : null}
            </div>
          ))}
        <div className={styles.cardActions}>
          <Button size="sm" variant="secondary" disabledReason={data.requestDisabledReason}>
            {t("New export request")}
          </Button>
          <Button
            size="sm"
            variant="tertiary"
            disabledReason={
              "A signed download link is issued by the export job; no file exists in this demo."
            }
          >
            {t("Download latest export")}
          </Button>
        </div>
        <p className={styles.fieldNote}>{t(data.requestDisabledReason)}</p>
      </Card>

      {data.legalHolds !== undefined ? (
        <Card
          title="Legal holds"
          description={
            "An active legal hold blocks deletion execution for its scope on the server. " +
            "Export execution is unaffected. Revoked holds stay visible for the audit trail."
          }
          action={
            <Badge tone="neutral">
              {t("{count} records", { count: data.legalHolds.length })}
            </Badge>
          }
        >
          {data.legalHolds.length === 0 && !data.legalHoldsUnavailable ? (
            <p className={styles.fieldNote}>{t("No legal holds have been recorded for this workspace.")}</p>
          ) : null}
          {data.legalHoldsUnavailable ? (
            <p className={styles.fieldNote}>{t("Legal holds unavailable")}</p>
          ) : null}
          {data.legalHolds.map((hold) => (
            <div key={`hold-${hold.id}`} className={styles.roleCard}>
              <div className={styles.roleHead}>
                <h3 className={styles.roleName}>{hold.id}</h3>
                <Badge tone={hold.active ? "danger" : "neutral"}>
                  {hold.active ? t("Active") : t("Revoked")}
                </Badge>
              </div>
              <p className={styles.roleSummary}>
                {t("{scope} · placed {createdAt} · subject {subject}", {
                  scope: t(hold.scope === "tenant" ? "Tenant-wide" : "Per user"),
                  createdAt: hold.createdAt,
                  subject: hold.subjectUserId ?? "—",
                })}
              </p>
              <p className={styles.fieldNote}>{t("Reason")}: {hold.reason}</p>
              {hold.revokeReason ? (
                <p className={styles.fieldNote}>
                  {t("Revoke reason")}: {hold.revokeReason}
                  {hold.revokedAt ? ` · ${t("Revoked at")} ${hold.revokedAt}` : ""}
                </p>
              ) : null}
              {hold.canRevoke ? (
                <div className={styles.cardActions}>
                  <Button
                    size="sm"
                    variant="danger"
                    loading={busyId === hold.id}
                    disabled={Boolean(busyId && busyId !== hold.id)}
                    onClick={() => openRevoke(hold)}
                  >
                    {t("Revoke legal hold")}
                  </Button>
                </div>
              ) : null}
            </div>
          ))}
          <div className={styles.dialogForm}>
            <Field label="Scope" htmlFor="privacy-hold-scope" required>
              <Select
                id="privacy-hold-scope"
                value={holdScope}
                onChange={(event) => {
                  setHoldScope(event.target.value === "user" ? "user" : "tenant");
                  setHoldError(null);
                }}
              >
                <option value="tenant">{t("Tenant-wide")}</option>
                <option value="user">{t("Per user")}</option>
              </Select>
            </Field>
            {holdScope === "user" ? (
              <Field
                label="Subject user ID"
                htmlFor="privacy-hold-subject"
                required
                error={holdError && holdError.includes("subject") ? t(holdError) : undefined}
              >
                <Input
                  id="privacy-hold-subject"
                  value={holdSubject}
                  onChange={(event) => {
                    setHoldSubject(event.target.value);
                    setHoldError(null);
                  }}
                  placeholder={t("User ID shown on the privacy request.")}
                />
              </Field>
            ) : null}
            <Field
              label="Reason"
              htmlFor="privacy-hold-reason"
              required
              error={holdError && holdError.includes("reason") ? t(holdError) : undefined}
            >
              <Textarea
                id="privacy-hold-reason"
                rows={3}
                value={holdReason}
                onChange={(event) => {
                  setHoldReason(event.target.value);
                  setHoldError(null);
                }}
                placeholder={t("Recorded with the legal hold.")}
              />
            </Field>
            <div className={styles.cardActions}>
              {data.legalHoldDisabledReason ? (
                <Button size="sm" variant="primary" disabledReason={data.legalHoldDisabledReason}>
                  {t("Place legal hold")}
                </Button>
              ) : (
                <Button
                  size="sm"
                  variant="primary"
                  loading={busyId === "new-hold"}
                  disabled={Boolean(busyId && busyId !== "new-hold")}
                  onClick={() => void runCreateHold()}
                >
                  {t("Place legal hold")}
                </Button>
              )}
            </div>
            {data.legalHoldDisabledReason ? (
              <p className={styles.fieldNote}>{t(data.legalHoldDisabledReason)}</p>
            ) : null}
            <p className={styles.fieldNote}>
              {t(
                "Placing a hold takes effect on the server immediately; while it is active, " +
                  "delete execution for its scope lands in blocked legal hold.",
              )}
            </p>
          </div>
        </Card>
      ) : null}

      <Card title="What this page does not do" description="Boundaries that protect other people and other tenants.">
        <ul className={styles.bulletList} aria-label={t("Privacy boundaries")}>
          {data.notes.map((note) => (
            <li key={note}>{t(note)}</li>
          ))}
        </ul>
      </Card>

      <ConfirmDialog
        open={confirm?.action === "reject"}
        title="Reject this request?"
        confirmLabel="Reject"
        destructive
        pending={Boolean(busyId)}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void confirmReject()}
      >
        <div className={styles.dialogForm}>
          <p>
            {t(
              "Rejecting records the reason on the request. The subject keeps the account record; " +
                "no data is deleted.",
            )}
          </p>
          <Field
            label="Reason"
            htmlFor="privacy-reject-reason"
            required
            error={rejectError ? t(rejectError) : undefined}
          >
            <Textarea
              id="privacy-reject-reason"
              rows={3}
              value={rejectReason}
              onChange={(event) => {
                setRejectReason(event.target.value);
                setRejectError(null);
              }}
              placeholder={t("Recorded with the privacy request event.")}
            />
          </Field>
        </div>
      </ConfirmDialog>

      <ConfirmDialog
        open={confirm?.action === "revoke"}
        title="Revoke this legal hold?"
        confirmLabel="Revoke legal hold"
        destructive
        pending={Boolean(busyId)}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void confirmRevoke()}
      >
        <div className={styles.dialogForm}>
          <p>
            {t(
              "Revoking records the reason and keeps the hold row for the audit trail. " +
                "While a hold is active it blocks deletion execution for its scope; " +
                "after revocation it no longer blocks.",
            )}
          </p>
          <Field
            label="Reason"
            htmlFor="privacy-revoke-reason"
            required
            error={revokeError ? t(revokeError) : undefined}
          >
            <Textarea
              id="privacy-revoke-reason"
              rows={3}
              value={revokeReason}
              onChange={(event) => {
                setRevokeReason(event.target.value);
                setRevokeError(null);
              }}
              placeholder={t("Recorded with the legal hold revocation.")}
            />
          </Field>
        </div>
      </ConfirmDialog>

      <ConfirmDialog
        open={confirm?.action === "execute"}
        title="Execute export?"
        confirmLabel="Execute export"
        pending={Boolean(busyId)}
        onCancel={() => setConfirm(null)}
        onConfirm={() => void confirmExecute()}
      >
        <div className={styles.dialogForm}>
          <p>
            {t(
              "Executing records the export job on the server. In this build no file is produced " +
                "or delivered here; the request then shows as completed.",
            )}
          </p>
          {confirm?.action === "execute" ? (
            <p className={styles.fieldNote}>
              {t("{kind} · subject {subject}", {
                kind: t(confirm.request.scope),
                subject: confirm.request.subjectUserId ?? "—",
              })}
            </p>
          ) : null}
        </div>
      </ConfirmDialog>
    </div>
  );
}
