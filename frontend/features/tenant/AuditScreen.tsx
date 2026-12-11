"use client";

import { useMemo, useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Checkbox, Field, Input, Select, Textarea } from "@/components/ui/forms";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Timeline } from "@/components/ui/feedback";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { AuditPayload, SupportTicketVM, TenantMutationResult } from "@/lib/api/types";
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
  return <AuditContent data={data} reload={reload} />;
}

function AuditContent({ data, reload }: { data: AuditPayload; reload: () => void }) {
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
  const [ticketSubject, setTicketSubject] = useState("");
  const [ticketBody, setTicketBody] = useState("");
  const [ticketError, setTicketError] = useState<{
    field: "subject" | "message" | "reply";
    ticketId?: string;
    message: string;
  } | null>(null);
  const [busyTicketId, setBusyTicketId] = useState<string | null>(null);
  const [closeTicket, setCloseTicket] = useState<SupportTicketVM | null>(null);
  const [replyBodies, setReplyBodies] = useState<Record<string, string>>({});
  const [internalNotes, setInternalNotes] = useState<Record<string, boolean>>({});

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

  const applyTicketResult = (response: TenantMutationResult) => {
    setResult(response);
    if (response.status === "saved" || response.status === "queued" || response.status === "recorded") {
      reload();
    }
  };

  const runCreateTicket = async () => {
    if (busyTicketId) return;
    if (!ticketSubject.trim()) {
      setTicketError({
        field: "subject",
        message: "A subject is required to open a support ticket.",
      });
      setResult(null);
      return;
    }
    if (!ticketBody.trim()) {
      setTicketError({
        field: "message",
        message: "A message is required to open a support ticket.",
      });
      setResult(null);
      return;
    }
    setTicketError(null);
    setBusyTicketId("new-ticket");
    setResult(null);
    try {
      const response = await ports.actions.createSupportTicket?.({
        subject: ticketSubject.trim(),
        body: ticketBody.trim(),
      });
      if (response) applyTicketResult(response);
    } catch {
      setResult({ status: "blocked", message: "The support ticket could not be opened." });
    } finally {
      setBusyTicketId(null);
    }
  };

  const runReply = async (ticket: SupportTicketVM) => {
    if (busyTicketId) return;
    const body = (replyBodies[ticket.id] ?? "").trim();
    if (!body) {
      setTicketError({
        field: "reply",
        ticketId: ticket.id,
        message: "A message is required to reply to a support ticket.",
      });
      setResult(null);
      return;
    }
    setTicketError(null);
    setBusyTicketId(ticket.id);
    setResult(null);
    try {
      const response = await ports.actions.replySupportTicket?.({
        ticketId: ticket.id,
        body,
        internal: ticket.canInternalNote && internalNotes[ticket.id] ? true : undefined,
      });
      if (response) applyTicketResult(response);
    } catch {
      setResult({ status: "blocked", message: "The reply could not be recorded." });
    } finally {
      setBusyTicketId(null);
    }
  };

  const confirmCloseTicket = async () => {
    if (!closeTicket || busyTicketId) return;
    setBusyTicketId(closeTicket.id);
    setResult(null);
    try {
      const response = await ports.actions.closeSupportTicket?.({ ticketId: closeTicket.id });
      setCloseTicket(null);
      if (response) applyTicketResult(response);
    } catch {
      setCloseTicket(null);
      setResult({ status: "blocked", message: "The support ticket could not be closed." });
    } finally {
      setBusyTicketId(null);
    }
  };

  const ticketStateLabel = (state: string) =>
    state === "open" ? "Open" : state === "pending" ? "Pending" : state === "closed" ? "Closed" : state;
  const ticketEventLabel = (kind: string) =>
    kind === "message"
      ? "Message"
      : kind === "internal_note"
        ? "Internal note"
        : kind === "state"
          ? "State change"
          : kind;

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

      {data.supportTickets !== undefined ? (
        <Card
          title="Support tickets"
          description={
            "Tenant-scoped server cases. Replies are recorded on the server; " +
            "internal notes are visible only to organization administrators."
          }
          action={
            <Badge tone="neutral">{t("{count} records", { count: data.supportTickets.length })}</Badge>
          }
        >
          {data.supportTicketsUnavailable ? (
            <p className={styles.fieldNote}>{t("Support tickets unavailable")}</p>
          ) : null}
          {data.supportTickets.length === 0 && !data.supportTicketsUnavailable ? (
            <p className={styles.fieldNote}>{t("No support tickets have been opened for this workspace.")}</p>
          ) : null}
          {data.supportTickets.map((ticket) => (
            <div key={`ticket-${ticket.id}`} className={styles.roleCard}>
              <div className={styles.roleHead}>
                <h3 className={styles.roleName}>{ticket.subject}</h3>
                <Badge tone={ticket.closed ? "neutral" : ticket.state === "pending" ? "warning" : "info"}>
                  {t(ticketStateLabel(ticket.state))}
                </Badge>
              </div>
              <p className={styles.roleSummary}>
                {t("{state} · requested by {requester} · updated {updated}", {
                  state: t(ticketStateLabel(ticket.state)),
                  requester: ticket.requesterId,
                  updated: ticket.updatedAt,
                })}
              </p>
              {ticket.events === undefined ? (
                <p className={styles.fieldNote}>{t("Ticket history could not be loaded.")}</p>
              ) : ticket.events.length === 0 ? (
                <p className={styles.fieldNote}>{t("No ticket history has been recorded yet.")}</p>
              ) : (
                <ul className={styles.bulletList} aria-label={t("Ticket history")}>
                  {ticket.events.map((event) => (
                    <li key={event.id}>
                      {t(event.kind === "state" && event.fromState && event.toState
                        ? "{kind} · {from} -> {to} · {at}"
                        : "{kind} · {at}", {
                        kind: t(ticketEventLabel(event.kind)),
                        from: event.fromState ?? "",
                        to: event.toState ?? "",
                        at: event.createdAt,
                      })}
                      {event.body ? `: ${event.body}` : ""}
                    </li>
                  ))}
                </ul>
              )}
              {ticket.canReply ? (
                <div className={styles.dialogForm}>
                  <Field
                    label="Reply"
                    htmlFor={`ticket-reply-${ticket.id}`}
                    required
                    error={
                      ticketError?.field === "reply" && ticketError.ticketId === ticket.id
                        ? t(ticketError.message)
                        : undefined
                    }
                  >
                    <Textarea
                      id={`ticket-reply-${ticket.id}`}
                      rows={3}
                      value={replyBodies[ticket.id] ?? ""}
                      onChange={(event) => {
                        setReplyBodies((current) => ({ ...current, [ticket.id]: event.target.value }));
                        setTicketError(null);
                      }}
                      placeholder={t("Recorded with the ticket reply.")}
                    />
                  </Field>
                  {ticket.canInternalNote ? (
                    <Checkbox
                      id={`ticket-internal-${ticket.id}`}
                      label="Internal note"
                      description="Only organization administrators can see internal notes."
                      checked={Boolean(internalNotes[ticket.id])}
                      onChange={(event) =>
                        setInternalNotes((current) => ({ ...current, [ticket.id]: event.target.checked }))
                      }
                    />
                  ) : null}
                  <div className={styles.cardActions}>
                    <Button
                      size="sm"
                      variant="primary"
                      loading={busyTicketId === ticket.id}
                      disabled={Boolean(busyTicketId && busyTicketId !== ticket.id)}
                      onClick={() => void runReply(ticket)}
                    >
                      {t("Send reply")}
                    </Button>
                  </div>
                </div>
              ) : null}
              {ticket.canCloseSupport ? (
                <div className={styles.cardActions}>
                  <Button
                    size="sm"
                    variant="danger"
                    loading={busyTicketId === ticket.id}
                    disabled={Boolean(busyTicketId && busyTicketId !== ticket.id)}
                    onClick={() => setCloseTicket(ticket)}
                  >
                    {t("Close ticket")}
                  </Button>
                </div>
              ) : ticket.closeDisabledReason ? (
                <>
                  <div className={styles.cardActions}>
                    <Button size="sm" variant="danger" disabledReason={ticket.closeDisabledReason}>
                      {t("Close ticket")}
                    </Button>
                  </div>
                  <p className={styles.fieldNote}>{t(ticket.closeDisabledReason)}</p>
                </>
              ) : null}
            </div>
          ))}
          <div className={styles.dialogForm}>
            <Field
              label="Subject"
              htmlFor="ticket-subject"
              required
              error={
                ticketError?.field === "subject" ? t(ticketError.message) : undefined
              }
            >
              <Input
                id="ticket-subject"
                value={ticketSubject}
                onChange={(event) => {
                  setTicketSubject(event.target.value);
                  setTicketError(null);
                }}
                placeholder={t("Short summary for the support team.")}
              />
            </Field>
            <Field
              label="Message"
              htmlFor="ticket-message"
              required
              error={
                ticketError?.field === "message" ? t(ticketError.message) : undefined
              }
            >
              <Textarea
                id="ticket-message"
                rows={3}
                value={ticketBody}
                onChange={(event) => {
                  setTicketBody(event.target.value);
                  setTicketError(null);
                }}
                placeholder={t("Describe what happened and what you need.")}
              />
            </Field>
            <div className={styles.cardActions}>
              <Button
                size="sm"
                variant="primary"
                loading={busyTicketId === "new-ticket"}
                disabled={Boolean(busyTicketId && busyTicketId !== "new-ticket")}
                onClick={() => void runCreateTicket()}
              >
                {t("Open support ticket")}
              </Button>
            </div>
            <p className={styles.fieldNote}>
              {t(
                "Opening a ticket records the opening message on the server; " +
                  "staff replies move an open ticket to pending.",
              )}
            </p>
          </div>
        </Card>
      ) : null}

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

      <ConfirmDialog
        open={closeTicket !== null}
        title="Close this ticket?"
        confirmLabel="Close ticket"
        destructive
        pending={Boolean(busyTicketId)}
        onCancel={() => setCloseTicket(null)}
        onConfirm={() => void confirmCloseTicket()}
      >
        <div className={styles.dialogForm}>
          <p>
            {t(
              "Closing records the ticket as closed on the server. A closed ticket cannot " +
                "receive replies; closing an already-closed ticket is harmless.",
            )}
          </p>
          {closeTicket ? (
            <p className={styles.fieldNote}>
              {t("{state} · requested by {requester} · updated {updated}", {
                state: t(ticketStateLabel(closeTicket.state)),
                requester: closeTicket.requesterId,
                updated: closeTicket.updatedAt,
              })}
            </p>
          ) : null}
        </div>
      </ConfirmDialog>
    </div>
  );
}
