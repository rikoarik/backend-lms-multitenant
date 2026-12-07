"use client";

import { Suspense, useState } from "react";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type {
  LearningMutationResult,
  LiveLobbyPayload,
  LiveReplayPayload,
  LiveReviewPayload,
  LiveRoomPayload,
  LiveSessionsPayload,
} from "@/lib/api/types";
import styles from "./live.module.css";

function ScopeBar({ scope }: { scope: LiveSessionsPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Live workspace scope")}>
      <span className={styles.scopeItem}>{scope.tenantName}</span>
      <span className={styles.scopeItem}>{t(scope.roleLabel)}</span>
      <span className={styles.scopeItem}>{t(scope.branchLabel)}</span>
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
                  { label: "Registered", value: `${data.selected.registered} / ${data.selected.capacity}` },
                  { label: "Branch", value: data.selected.branchLabel },
                ]}
              />
              <p className={styles.muted}>{t(data.selected.note)}</p>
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
  const { data, status, error, reload } = useScreenData("LV-02", { id: route.sessionId });
  if (status === "loading") return <LoadingState label="Loading lobby" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LiveLobbyContent data={data} />;
}

function LiveLobbyContent({ data }: { data: LiveLobbyPayload }) {
  const t = useT();
  const router = useRouter();
  const [consent, setConsent] = useState(false);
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
            <label className={styles.listMeta}>
              <input type="checkbox" checked={consent} onChange={(event) => setConsent(event.target.checked)} />{" "}
              {t("I consent to taking part in this session.")}
            </label>
            {data.joinDisabledReason ? <Alert tone="warning">{data.joinDisabledReason}</Alert> : null}
            <div className={styles.actions}>
              <Button
                variant="primary"
                disabled={!consent || Boolean(data.joinDisabledReason)}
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
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);

  const correct = async () => {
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
        actions={<Badge tone={data.recording.tone}>{data.recording.label}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.metrics}>
        {Object.entries(data.counts).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(key)}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <Card title="Attendance">
        <ul className={styles.list}>
          {data.attendance.map((entry) => (
            <li key={entry.id} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listTitle}>{entry.name}</span>
                <span className={styles.listMeta}>
                  {entry.joinedAt} → {entry.leftAt} · {entry.durationLabel}
                </span>
                {entry.note ? <span className={styles.listMeta}>{entry.note}</span> : null}
              </div>
            </li>
          ))}
        </ul>
      </Card>
      <div className={styles.twoCol}>
        <Card title="Correct attendance" description="The original row stays in history.">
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
        </Card>
        <div className={styles.stack}>
          <Card title="Recording">
            <p className={styles.listTitle}>{t(data.recording.label)}</p>
            <p className={styles.muted}>{t(data.recording.retryDisabledReason)}</p>
          </Card>
          <Card title="History">
            <ul className={styles.timeline}>
              {data.history.map((event) => (
                <li key={event.id} className={styles.timelineItem}>
                  <span className={styles.listTitle}>{t(event.action)}</span>
                  <span className={styles.listMeta}>
                    {event.actor} · {event.at}
                    {event.reason ? ` · ${t(event.reason)}` : ""}
                  </span>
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