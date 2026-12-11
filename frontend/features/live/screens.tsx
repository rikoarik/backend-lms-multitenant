"use client";

import { Suspense, useRef, useState } from "react";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { actionErrorMessage } from "@/lib/api/action-error";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { formatDateTime } from "@/lib/format";
import { useI18n, useT } from "@/lib/i18n/provider";
import type {
  LearningMutationResult,
  LiveLobbyPayload,
  LiveReplayPayload,
  LiveReviewPayload,
  LiveRoomPayload,
  LiveSessionsPayload,
} from "@/lib/api/types";
import styles from "./live.module.css";

function ScopeBar({ scope, sessionBranch }: { scope: LiveSessionsPayload["scope"]; sessionBranch?: string | null }) {
  const t = useT();
  const showBranchBadge = sessionBranch === undefined && (scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches");
  return (
    <div className={styles.scopeBar} role="group" aria-label={t(sessionBranch === undefined ? "Live workspace scope" : "Live session scope")}>
      <span className={styles.scopeItem}>{scope.tenantName}</span>
      <span className={styles.scopeItem}>{t(scope.roleLabel)}</span>
      <span className={styles.scopeItem}>
        {sessionBranch === undefined
          ? t(scope.branchLabel)
          : <span className={styles.eventMeta}>{t("Session branch: {branch}", { branch: sessionBranch ?? t("No branch assigned") })}</span>}
      </span>
      {showBranchBadge ? (
        <Badge tone={scope.branchScope === "all" ? "neutral" : "accent"}>
          {scope.branchScope === "all" ? t("All permitted branches") : t("Single branch")}
        </Badge>
      ) : null}
    </div>
  );
}

function ResultAlert({ result }: { result: LearningMutationResult | null }) {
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
      {t(result.message)}
    </Alert>
  );
}

export function LiveSessionsScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading live sessions" />}>
      <LiveSessionsInner />
    </Suspense>
  );
}

function LiveSessionsInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("LV-01", { id: params.get("id") ?? undefined });
  if (status === "loading") return <LoadingState label="Loading live sessions" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LiveSessionsContent data={data} />;
}

function LiveSessionsContent({ data }: { data: LiveSessionsPayload }) {
  const t = useT();
  const seatLabel = data.table.columns.find((column) => column.key === "seats")?.label;
  const selectedSeats = data.table.rows.find((row) => row.id === data.selected?.id)?.cells.seats;
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Live learning"
        title="Live sessions"
        description="Scheduling, hosts and recording policy. No media server, TURN or recording pipeline is connected."
      />
      <ScopeBar scope={data.scope} />
      {data.createDisabledReason ? <Alert tone="warning">{data.createDisabledReason}</Alert> : null}
      <Card title="Sessions" description={t("{count} in this scope.", { count: data.sessions.length })}>
        {data.sessions.length === 0 ? (
          <EmptyState title={data.table.emptyTitle} description={data.table.emptyDescription} />
        ) : (
          <DataTable table={data.table} />
        )}
      </Card>
      <div className={styles.twoCol}>
        <Card title={data.selected ? data.selected.title : "Session detail"}>
          {data.selected ? (
            <div className={styles.stack}>
              <div className={styles.inline}>
                <Badge tone={data.selected.tone}>{data.selected.stateLabel}</Badge>
                <Badge tone="neutral">{data.selected.timezone}</Badge>
                <Badge tone="info">{data.selected.recordingLabel}</Badge>
              </div>
              <DefinitionList
                items={[
                  { label: "Host", value: data.selected.host },
                  { label: "Starts", value: `${data.selected.startAt.slice(0, 16).replace("T", " ")}` },
                  ...(seatLabel && selectedSeats
                    ? [{ label: seatLabel, value: t(selectedSeats.text, selectedSeats.textVars) }]
                    : []),
                  { label: "Branch", value: data.selected.branchLabel },
                ]}
              />
              <p className={styles.muted}>{t(data.selected.note)}</p>
              {data.reviewHref ? (
                <div className={styles.actions}><ButtonLink href={data.reviewHref}>Review attendance</ButtonLink></div>
              ) : null}
            </div>
          ) : (
            <p className={styles.muted}>{t("Select a session to inspect its safe metadata.")}</p>
          )}
        </Card>
        <Card title="Policies">
          <ul className={styles.list}>
            {data.policies.map((policy) => (
              <li key={policy} className={styles.listMeta}>
                {t(policy)}
              </li>
            ))}
          </ul>
        </Card>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function LiveLobbyScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading lobby" />}>
      <LiveLobbyInner />
    </Suspense>
  );
}

function LiveLobbyInner() {
  const route = useParams<{ sessionId: string }>();
  const { scopeKey } = useApp();
  const { data, status, error, reload } = useScreenData("LV-02", { id: route.sessionId });
  if (status === "loading") return <LoadingState label="Loading lobby" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  if (data.session.id !== route.sessionId) return <LoadingState label="Loading lobby" />;
  return <LiveLobbyContent key={`${scopeKey}:${data.session.id}`} data={data} reload={reload} />;
}

function LiveLobbyContent({ data, reload }: { data: LiveLobbyPayload; reload: () => void }) {
  const t = useT();
  const router = useRouter();
  const { isDemo, ports } = useApp();
  const [consent, setConsent] = useState(false);
  const [saved, setSaved] = useState(data.consent.granted);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const requestPending = useRef(false);
  const allowed = saved ? data.consent.canRevoke === true || result?.status === "saved" : data.consent.canGrant === true;
  const failed = result?.status === "blocked" || result?.status === "validation_error";

  async function changeConsent(granted: boolean) {
    if (!allowed || failed || requestPending.current) return;
    requestPending.current = true;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.setLiveParticipationConsent({ tenantSlug: data.scope.slug, sessionId: data.session.id, granted });
      setResult(response);
      if (response.status === "saved" || response.status === "revoked") setSaved(granted);
    } catch (error) {
      setResult({ status: "blocked", message: actionErrorMessage(error, "Participation consent could not be updated. Check the current status before retrying.") });
    } finally {
      requestPending.current = false;
      setPending(false);
    }
  }
  return (
    <div className={styles.page}>
      <PageHeader eyebrow="Live lobby" title={data.session.title} description={data.session.scheduleLabel} />
      <ScopeBar scope={data.scope} />
      <div className={styles.twoCol}>
        <Card title="Device and permission check" description="This build never requests a camera or microphone.">
          <ul className={styles.list}>
            {data.checks.map((check) => (
              <li key={check.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{t(check.label)}</span>
                  <span className={styles.listMeta}>{t(check.note)}</span>
                </div>
                <Badge tone={check.state === "granted" ? "success" : check.state === "denied" ? "warning" : "neutral"}>
                  {check.state}
                </Badge>
              </li>
            ))}
          </ul>
        </Card>
        <div className={styles.stack}>
          <Card title="Consent" description={data.consent.note}>
            {isDemo ? (
              <label className={styles.listMeta}>
                <input type="checkbox" checked={consent} onChange={(event) => setConsent(event.target.checked)} />{" "}
                {t("I consent to taking part in this session.")}
              </label>
            ) : (
              <>
                <p className={styles.listMeta} role="status">
                  {t(pending ? "Updating participation consent…" : saved ? "Participation consent is saved." : "Participation consent is not saved.")}
                </p>
                {allowed ? (
                  <div className={styles.actions}>
                    <Button aria-disabled={pending || failed} onClick={() => void changeConsent(!saved)}>
                      {saved ? "Withdraw participation consent" : "Save participation consent"}
                    </Button>
                  </div>
                ) : (
                  <p className={styles.listMeta}>{t("This session is not accepting participation consent changes from your account.")}</p>
                )}
                {failed ? (
                  <>
                    <Alert tone="warning" title="Consent not confirmed">{result.message}</Alert>
                    <div className={styles.actions}><Button onClick={reload}>Check consent status</Button></div>
                  </>
                ) : null}
              </>
            )}
            {data.joinDisabledReason ? <Alert tone="warning">{data.joinDisabledReason}</Alert> : null}
            <div className={styles.actions}>
              <Button
                variant="primary"
                disabled={!isDemo || !consent || Boolean(data.joinDisabledReason)}
                onClick={() => router.push(`/t/${data.scope.slug}/live/sessions/${data.session.id}/room`)}
              >
                Join session
              </Button>
            </div>
          </Card>
          <Card title="Read-only fallback">
            <p className={styles.muted}>{t(data.fallbackNote)}</p>
          </Card>
        </div>
      </div>
      <Card title="Policies">
        <ul className={styles.list}>
          {data.policies.map((policy) => (
            <li key={policy} className={styles.listMeta}>
              {t(policy)}
            </li>
          ))}
        </ul>
      </Card>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function LiveRoomScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading room" />}>
      <LiveRoomInner />
    </Suspense>
  );
}

function LiveRoomInner() {
  const route = useParams<{ sessionId: string }>();
  const { data, status, error, reload } = useScreenData("LV-03", { id: route.sessionId });
  if (status === "loading") return <LoadingState label="Loading room" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LiveRoomContent data={data} />;
}

function LiveRoomContent({ data }: { data: LiveRoomPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={t("{role} view", { role: t(data.roleLabel) })}
        title={data.session.title}
        description={data.session.scheduleLabel}
        actions={<Badge tone={data.tone}>{data.stateLabel}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <Alert tone="warning" title="No media server">
        {data.tokenNote}
      </Alert>
      {data.reconnectNote ? <Alert tone="warning" title="Reconnect">{data.reconnectNote}</Alert> : null}
      <div className={styles.twoCol}>
        <div className={styles.stack}>
          <Card title="Participants">
            <ul className={styles.list}>
              {data.participants.map((participant) => (
                <li key={participant.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{participant.name}</span>
                    <span className={styles.listMeta}>
                      {participant.handRaised
                        ? t("{role} · mic {mic} · hand raised", {
                            role: t(participant.roleLabel),
                            mic: t(participant.mic),
                          })
                        : t("{role} · mic {mic}", {
                            role: t(participant.roleLabel),
                            mic: t(participant.mic),
                          })}
                    </span>
                  </div>
                </li>
              ))}
            </ul>
          </Card>
          <Card title="Chat" description="Local only: nothing is delivered.">
            <ul className={styles.list}>
              {data.chat.map((entry) => (
                <li key={entry.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{entry.author}</span>
                    <span className={styles.listMeta}>{t(entry.body)}</span>
                    <span className={styles.listMeta}>{entry.at}</span>
                  </div>
                </li>
              ))}
            </ul>
          </Card>
        </div>
        <div className={styles.stack}>
          <Card title="Recording">
            <p className={styles.listTitle}>{t(data.recording.label)}</p>
            <p className={styles.muted}>{t(data.recording.note)}</p>
          </Card>
          <Card title="Controls">
            <ul className={styles.list}>
              {data.controls.map((control) => (
                <li key={control.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(control.label)}</span>
                    {control.disabledReason ? <span className={styles.listMeta}>{t(control.disabledReason)}</span> : null}
                  </div>
                  <Button size="sm" variant="tertiary" disabled={Boolean(control.disabledReason)}>
                    {control.label}
                  </Button>
                </li>
              ))}
            </ul>
          </Card>
          <Card title="Policies">
            <ul className={styles.list}>
              {data.policies.map((policy) => (
                <li key={policy} className={styles.listMeta}>
                  {t(policy)}
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

function reviewTimeZone(value: string) {
  try {
    new Intl.DateTimeFormat("en", { timeZone: value });
    return value;
  } catch (error) {
    if (!(error instanceof RangeError)) throw error;
    return "UTC";
  }
}

export function LiveReviewScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading attendance" />}>
      <LiveReviewInner />
    </Suspense>
  );
}

function LiveReviewInner() {
  const route = useParams<{ sessionId: string }>();
  const { data, status, error, reload } = useScreenData("LV-04", { id: route.sessionId });
  // Held above the loading gate so a refetch keeps the confirmation and the user's form selection.
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [attendanceId, setAttendanceId] = useState("");
  const [minutes, setMinutes] = useState(60);
  const [reason, setReason] = useState("");
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading attendance" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return (
    <LiveReviewContent
      data={data}
      reload={reload}
      result={result}
      setResult={setResult}
      attendanceId={attendanceId || data.attendance[0]?.id || ""}
      setAttendanceId={setAttendanceId}
      minutes={minutes}
      setMinutes={setMinutes}
      reason={reason}
      setReason={setReason}
    />
  );
}

function LiveReviewContent({
  data,
  reload,
  result,
  setResult,
  attendanceId,
  setAttendanceId,
  minutes,
  setMinutes,
  reason,
  setReason,
}: {
  data: LiveReviewPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
  attendanceId: string;
  setAttendanceId: (id: string) => void;
  minutes: number;
  setMinutes: (minutes: number) => void;
  reason: string;
  setReason: (reason: string) => void;
}) {
  const { t, locale } = useI18n();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const timeZone = data.session.timezone === undefined ? undefined : reviewTimeZone(data.session.timezone);
  const numberFormat = new Intl.NumberFormat(locale);
  const timestampLabel = (at: string | null) => {
    if (!at) return t("Time not recorded");
    if (!timeZone) return at;
    if (!/(Z|[+-]\d{2}:\d{2})$/i.test(at) || !Number.isFinite(Date.parse(at))) return t("Time not recorded");
    return formatDateTime(at, locale, timeZone);
  };

  const correct = async () => {
    if (pending || data.correctionDisabledReason) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.correctAttendance({
        sessionId: data.session.id,
        attendanceId,
        minutes,
        reason,
      });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The correction could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Live review"
        title={data.session.title}
        description={data.correctionPolicy}
        meta={timeZone ? t("Time zone: {timezone}", { timezone: timeZone }) : undefined}
        actions={<Badge tone={data.recording.tone}>{data.recording.label}</Badge>}
      />
      <ScopeBar scope={data.scope} sessionBranch={data.session.branchLabel} />
      <ResultAlert result={result} />
      <div className={styles.metrics}>
        {([
          [data.correctionDisabledReason ? "Currently joined" : "Joined", data.counts.joined],
          ["Absent", data.counts.absent],
          ["Corrected", data.counts.corrected],
        ] as const).map(([label, value]) => (
          <div key={label} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(label)}</span>
              <span className={styles.listTitle}>{value ?? t("Not reported")}</span>
            </div>
          </div>
        ))}
      </div>
      <Card
        title="Attendance"
        description={data.correctionDisabledReason ? "Attendance minutes count minutes with recorded presence, not verified participation." : undefined}
      >
        {data.attendance.length === 0 ? (
          <EmptyState icon="users" title="No attendance records" description="No participant records are stored for this session." />
        ) : (
          <ul className={styles.list}>
            {data.attendance.map((entry) => (
              <li key={entry.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={`${styles.listTitle} ${styles.eventMeta}`}>{entry.name}</span>
                  {entry.durationLabel !== undefined ? (
                    <span className={styles.listMeta}>{entry.joinedAt} → {entry.leftAt} · {t(entry.durationLabel)}</span>
                  ) : (
                    <>
                      <span className={styles.listMeta}>{t("Joined: {time}", { time: timestampLabel(entry.joinedAt) })}</span>
                      <span className={styles.listMeta}>{t("Left: {time}", { time: timestampLabel(entry.leftAt) })}</span>
                      <span className={styles.listMeta}>
                        {entry.minutes === null
                          ? t("No presence minutes recorded")
                          : t("{count} min", { count: numberFormat.format(entry.minutes) })}
                      </span>
                    </>
                  )}
                  {entry.note ? <span className={styles.listMeta}>{entry.note}</span> : null}
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <div className={styles.twoCol}>
        <Card title="Correct attendance" description={data.correctionDisabledReason ?? "The original row stays in history."}>
          {data.correctionDisabledReason ? (
            <Button variant="primary" disabledReason={data.correctionDisabledReason}>Record correction</Button>
          ) : (
            <div className={styles.stack}>
              <Field label="Participant" htmlFor="attendance-id">
                <Select
                  id="attendance-id"
                  value={attendanceId}
                  onChange={(event) => setAttendanceId(event.target.value)}
                >
                  {data.attendance.map((entry) => (
                    <option key={entry.id} value={entry.id}>
                      {entry.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Corrected minutes" htmlFor="attendance-minutes" required>
                <Input
                  id="attendance-minutes"
                  type="number"
                  min={0}
                  max={600}
                  value={minutes}
                  onChange={(event) => setMinutes(Number(event.target.value))}
                />
              </Field>
              <Field label="Reason" htmlFor="attendance-reason" required hint="At least 8 characters.">
                <Textarea id="attendance-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
              </Field>
              <div className={styles.actions}>
                <Button variant="primary" onClick={correct} disabled={pending}>
                  {pending ? "Recording…" : "Record correction"}
                </Button>
              </div>
            </div>
          )}
        </Card>
        <div className={styles.stack}>
          <Card title="Recording">
            <p className={styles.listTitle}>{t(data.recording.label)}</p>
            <p className={styles.muted}>{t(data.recording.retryDisabledReason)}</p>
          </Card>
          <Card title="History">
            {data.history.length === 0 ? (
              <p className={styles.muted}>{t("No attendance or moderation events are recorded yet.")}</p>
            ) : (
              <ul className={styles.timeline}>
                {data.history.map((event) => (
                  <li key={event.id} className={styles.timelineItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>{t(event.action)}</span>
                      <span className={`${styles.listMeta} ${styles.eventMeta}`}>
                        {event.actor} · {timestampLabel(event.at)}
                        {event.reason ? ` · ${timeZone ? event.reason : t(event.reason)}` : ""}
                      </span>
                      {event.target && timeZone ? (
                        <span className={`${styles.listMeta} ${styles.eventMeta}`}>{t("Target: {target}", { target: event.target })}</span>
                      ) : null}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function LiveReplayScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading replay" />}>
      <LiveReplayInner />
    </Suspense>
  );
}

function LiveReplayInner() {
  const route = useParams<{ sessionId: string }>();
  const { data, status, error, reload } = useScreenData("LV-05", { id: route.sessionId });
  if (status === "loading") return <LoadingState label="Loading replay" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LiveReplayContent data={data} />;
}

function LiveReplayContent({ data }: { data: LiveReplayPayload }) {
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Replay"
        title={data.session.title}
        description={data.retentionNote}
        actions={<Badge tone={data.tone}>{data.stateLabel}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <Alert tone="info" title="Player">
        {data.playerDisabledReason}
      </Alert>
      <Card title="Transcript" description={data.consentNote}>
        {data.transcript.length === 0 ? (
          <EmptyState title="No transcript" description={data.playerDisabledReason} />
        ) : (
          <ul className={styles.list}>
            {data.transcript.map((line) => (
              <li key={line.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>
                    {line.at} · {line.speaker}
                  </span>
                  <span className={styles.listMeta}>{line.text}</span>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}