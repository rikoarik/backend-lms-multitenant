"use client";

import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { isPortError } from "@/lib/api/errors";
import { useT } from "@/lib/i18n/provider";
import type {
  ExamIncidentsPayload,
  ExamSessionsPayload,
  LearningMutationResult,
} from "@/lib/api/types";
import styles from "./exams.module.css";

function ScopeBar({ scope }: { scope: ExamSessionsPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Examination workspace scope")}>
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

export function ExamSessionsScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading examination sessions" />}>
      <ExamSessionsInner />
    </Suspense>
  );
}

function ExamSessionsInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("EX-01", { id: params.get("id") ?? undefined });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <LoadingState label="Loading examination sessions" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <ExamSessionsContent key={data.sessions.length} data={data} reload={reload} result={result} setResult={setResult} />;
}

function ExamSessionsContent({ data, reload, result, setResult }: {
  data: ExamSessionsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const { isDemo } = useApp();
  const [title, setTitle] = useState("");
  const [courseTitle, setCourseTitle] = useState(data.selected?.courseTitle ?? "");
  const [windowStart, setWindowStart] = useState(isDemo ? "2027-01-12T09:00" : "");
  const [windowEnd, setWindowEnd] = useState(isDemo ? "2027-01-12T10:30" : "");
  const [timezone, setTimezone] = useState(isDemo ? data.defaults.timezone : "");
  const [poolId, setPoolId] = useState(data.defaults.poolId || data.pools[0]?.value || "");
  const [questionCount, setQuestionCount] = useState<number | "">(isDemo ? data.defaults.questionCount : "");
  const [capacity, setCapacity] = useState<number | "">(isDemo ? data.defaults.capacity : "");
  const [pending, setPending] = useState(false);

  const poolSize = data.pools.find((pool) => pool.value === poolId)?.size ?? 0;

  const create = async () => {
    if (questionCount === "" || capacity === "") {
      setResult({ status: "validation_error", message: "Questions and capacity are required.", fields: ["questionCount", "capacity"] });
      return;
    }
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.scheduleExamSession({
          title,
          courseTitle,
          windowStart,
          windowEnd,
          timezone,
          poolId,
          questionCount,
          capacity,
        });
      setResult(response);
      if (response.status === "saved" && !isDemo) reload();
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The session could not be scheduled." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Examinations"
        title="CBT sessions"
        description="Windows, pools, eligibility and capacity. Scheduling never enrolls anyone and never reserves a seat."
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
      <Card title="Sessions" description={t("{count} sessions in this scope.", { count: data.sessions.length })}>
        {data.sessions.length === 0 ? (
          <EmptyState title={data.table.emptyTitle} description={data.table.emptyDescription} />
        ) : (
          <DataTable table={data.table} />
        )}
      </Card>
      <div className={styles.twoCol}>
        <Card title="Schedule a session" description={data.policy}>
          <div className={styles.stack}>
            <div className={styles.formGrid}>
              <Field label="Title" htmlFor="exam-title" required hint="At least 3 characters.">
                <Input id="exam-title" value={title} onChange={(event) => setTitle(event.target.value)} />
              </Field>
              <Field label="Course" htmlFor="exam-course" required>
                <Input id="exam-course" value={courseTitle} onChange={(event) => setCourseTitle(event.target.value)} />
              </Field>
              <Field label="Window starts" htmlFor="exam-start" required>
                <Input
                  id="exam-start"
                  type="datetime-local"
                  value={windowStart}
                  onChange={(event) => setWindowStart(event.target.value)}
                />
              </Field>
              <Field label="Window ends" htmlFor="exam-end" required>
                <Input id="exam-end" type="datetime-local" value={windowEnd} onChange={(event) => setWindowEnd(event.target.value)} />
              </Field>
              <Field label="Timezone" htmlFor="exam-timezone" required>
                <Input id="exam-timezone" value={timezone} onChange={(event) => setTimezone(event.target.value)} />
              </Field>
              <Field label="Pool" htmlFor="exam-pool" required>
                <Select id="exam-pool" value={poolId} onChange={(event) => setPoolId(event.target.value)}>
                  {data.pools.map((pool) => (
                    <option key={pool.value} value={pool.value}>
                      {pool.label} ({pool.size})
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Questions" htmlFor="exam-questions" required hint={t("Pool holds {size}.", { size: poolSize })}>
                <Input
                  id="exam-questions"
                  type="number"
                  min={1}
                  max={poolSize || undefined}
                  value={questionCount}
                  onChange={(event) => setQuestionCount(event.target.value === "" ? "" : Number(event.target.value))}
                />
              </Field>
              <Field label="Capacity" htmlFor="exam-capacity" required>
                <Input
                  id="exam-capacity"
                  type="number"
                  min={1}
                  max={isDemo ? 500 : undefined}
                  value={capacity}
                  onChange={(event) => setCapacity(event.target.value === "" ? "" : Number(event.target.value))}
                />
              </Field>
            </div>
            {data.createDisabledReason ? <Alert tone="warning">{data.createDisabledReason}</Alert> : null}
            <ul className={styles.list}>
              {data.rules.map((rule) => (
                <li key={rule} className={styles.listMeta}>
                  {t(rule)}
                </li>
              ))}
            </ul>
            <div className={styles.actions}>
              <Button variant="primary" onClick={create} disabled={pending || Boolean(data.createDisabledReason)}>
                {pending ? "Scheduling…" : "Schedule session"}
              </Button>
            </div>
          </div>
        </Card>
        <div className={styles.stack}>
          <Card title={data.selected ? data.selected.title : "Session detail"}>
            {data.selected ? (
              <div className={styles.stack}>
                <div className={styles.inline}>
                  <Badge tone={data.selected.tone}>{data.selected.stateLabel}</Badge>
                  <Badge tone="neutral">{data.selected.timezone}</Badge>
                </div>
                <DefinitionList
                  items={[
                    { label: "Course", value: data.selected.courseTitle },
                    { label: "Window", value: `${data.selected.windowStart} → ${data.selected.windowEnd}` },
                    { label: "Pool", value: `${data.selected.poolLabel} (${data.selected.poolSize})` },
                    { label: "Questions", value: `${data.selected.questionCount}` },
                    { label: "Registered", value: `${data.selected.registered} / ${data.selected.capacity}` },
                    { label: "Eligibility", value: data.selected.eligibilityLabel },
                    { label: "Accommodations", value: `${data.selected.accommodations}` },
                  ]}
                />
                <p className={styles.muted}>{t(data.selected.note)}</p>
              </div>
            ) : (
              <p className={styles.muted}>{t("Select a session to inspect its safe metadata.")}</p>
            )}
          </Card>
          <Card title="Eligibility">
            <ul className={styles.checklist}>
              {data.eligibility.map((item) => (
                <li key={item.id} className={styles.checkItem} data-state={item.state}>
                  <span className={styles.checkMark} aria-hidden="true">
                    {item.state === "met" ? "✓" : item.state === "unmet" ? "!" : "·"}
                  </span>
                  <span>
                    <strong>{t(item.label)}</strong>
                    <span className="visually-hidden"> ({t(item.state)})</span>
                    <span className={styles.listMeta}>: {t(item.description)}</span>
                  </span>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </div>
      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
    </div>
  );
}

export function ExamIncidentsScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading incident monitor" />}>
      <ExamIncidentsInner />
    </Suspense>
  );
}

function ExamIncidentsInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("EX-02", { id: params.get("id") ?? undefined });
  // Held above the loading gate so a refetch after a decision does not discard the confirmation.
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading incident monitor" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <ExamIncidentsContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function ExamIncidentsContent({
  data,
  reload,
  result,
  setResult,
}: {
  data: ExamIncidentsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [decision, setDecision] = useState<"dismiss" | "uphold">("dismiss");
  const [reason, setReason] = useState("");
  const [accommodationMinutes, setAccommodationMinutes] = useState(10);
  const [expiresAt, setExpiresAt] = useState("2027-01-12T10:30");
  const [grantReason, setGrantReason] = useState("");
  const [pending, setPending] = useState(false);

  const run = async (fn: () => Promise<LearningMutationResult>) => {
    setPending(true);
    setResult(null);
    try {
      const response = await fn();
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The decision could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Examinations"
        title="Incident monitor"
        description="Connection and tab-visibility signals only. No webcam, microphone, face match or keystroke data exists in this module."
      />
      <div className={styles.scopeBar} role="group" aria-label={t("Examination workspace scope")}>
        <span className={styles.scopeItem}>{data.scope.tenantName}</span>
        <span className={styles.scopeItem}>{t(data.scope.roleLabel)}</span>
        <span className={styles.scopeItem}>{t(data.scope.branchLabel)}</span>
      </div>
      <ResultAlert result={result} />
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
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
      <Card title="Incidents" description={t("{count} in this scope.", { count: data.incidents.length })}>
        {data.incidents.length === 0 ? (
          <EmptyState title={data.table.emptyTitle} description={data.table.emptyDescription} />
        ) : (
          <DataTable table={data.table} />
        )}
      </Card>
      <div className={styles.twoCol}>
        <Card title={data.detail ? `${data.detail.learnerName} · ${data.detail.sessionTitle}` : "Incident detail"}>
          {data.detail ? (
            <div className={styles.stack}>
              <div className={styles.inline}>
                <Badge tone="warning">{data.detail.signalLabel}</Badge>
                <Badge tone="neutral">{data.detail.stateLabel}</Badge>
                <span className={styles.listMeta}>
                  {data.detail.at} · {data.detail.durationLabel}
                </span>
              </div>
              <Alert tone="info" title="Non-biometric signal">
                {data.detail.nonBiometricNote}
              </Alert>
              <DefinitionList
                items={[
                  {
                    label: "Accommodation",
                    value: data.detail.accommodation
                      ? data.detail.accommodation.expired
                        ? t("{label} · expires {expiresAt} (expired)", {
                            label: t(data.detail.accommodation.label),
                            expiresAt: data.detail.accommodation.expiresAt,
                          })
                        : t("{label} · expires {expiresAt}", {
                            label: t(data.detail.accommodation.label),
                            expiresAt: data.detail.accommodation.expiresAt,
                          })
                      : "None granted",
                  },
                  { label: "Recorded decision", value: data.detail.decisionReason ?? "No decision yet" },
                ]}
              />
              <div className={styles.tight}>
                <span className={styles.sectionLabel}>{t("History")}</span>
                <ul className={styles.timeline}>
                  {data.detail.history.map((event) => (
                    <li key={event.id} className={styles.timelineItem}>
                      <span className={styles.listTitle}>{t(event.action)}</span>
                      <span className={styles.listMeta}>
                        {event.actor} · {event.at}
                        {event.reason ? ` · ${t(event.reason)}` : ""}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            </div>
          ) : (
            <p className={styles.muted}>{t("Select an incident to review its signal and history.")}</p>
          )}
        </Card>
        <div className={styles.stack}>
          <Card title="Record a decision" description={data.decisionPolicy}>
            <div className={styles.stack}>
              <Field label="Decision" htmlFor="incident-decision">
                <Select id="incident-decision" value={decision} onChange={(event) => setDecision(event.target.value as typeof decision)}>
                  <option value="dismiss">{t("Dismiss the signal")}</option>
                  <option value="uphold">{t("Uphold and keep for review")}</option>
                </Select>
              </Field>
              <Field label="Reason" htmlFor="incident-reason" required hint="At least 8 characters.">
                <Textarea id="incident-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
              </Field>
              <div className={styles.actions}>
                <Button
                  variant="primary"
                  onClick={() =>
                    run(() =>
                      ports.actions.decideExamIncident({
                        incidentId: data.detail?.id ?? "",
                        decision,
                        reason,
                      }),
                    )
                  }
                  disabled={pending || !data.detail}
                >
                  {pending ? "Recording…" : "Record decision"}
                </Button>
              </div>
            </div>
          </Card>
          <Card title="Grant an accommodation" description={data.accommodationPolicy}>
            <div className={styles.stack}>
              <Field label="Extra minutes" htmlFor="incident-minutes" required>
                <Input
                  id="incident-minutes"
                  type="number"
                  min={1}
                  max={120}
                  value={accommodationMinutes}
                  onChange={(event) => setAccommodationMinutes(Number(event.target.value))}
                />
              </Field>
              <Field label="Expires at" htmlFor="incident-expiry" required hint="Must be in the future.">
                <Input id="incident-expiry" type="datetime-local" value={expiresAt} onChange={(event) => setExpiresAt(event.target.value)} />
              </Field>
              <Field label="Reason" htmlFor="incident-grant-reason" required hint="At least 8 characters.">
                <Textarea
                  id="incident-grant-reason"
                  value={grantReason}
                  onChange={(event) => setGrantReason(event.target.value)}
                  rows={2}
                />
              </Field>
              {data.grantDisabledReason ? <Alert tone="warning">{data.grantDisabledReason}</Alert> : null}
              <div className={styles.actions}>
                <Button
                  variant="primary"
                  onClick={() =>
                    run(() =>
                      ports.actions.grantExamAccommodation({
                        incidentId: data.detail?.id ?? "",
                        extraMinutes: accommodationMinutes,
                        expiresAt,
                        reason: grantReason,
                      }),
                    )
                  }
                  disabled={pending || !data.detail || Boolean(data.grantDisabledReason)}
                >
                  {pending ? "Granting…" : "Grant accommodation"}
                </Button>
              </div>
            </div>
          </Card>
        </div>
      </div>
      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
    </div>
  );
}
