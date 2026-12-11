"use client";

import { Suspense, useRef, useState } from "react";
import { useParams, useSearchParams } from "next/navigation";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { actionErrorMessage } from "@/lib/api/action-error";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type {
  GuardianPortalPayload,
  HeAcademicPayload,
  HeGradesPayload,
  LearningMutationResult,
  SchoolAcademicPayload,
  SchoolAttendancePayload,
  SchoolGuardiansPayload,
  SchoolReportCardsPayload,
  SchoolRosterPayload,
  SchoolTuitionPayload,
} from "@/lib/api/types";
import styles from "./school.module.css";

function ScopeBar({ scope }: { scope: SchoolAcademicPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Academic workspace scope")}>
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

function ScopeNotice({ scope }: { scope: SchoolAcademicPayload["scope"] }) {
  if (!scope.scopeNotice) return null;
  return (
    <Alert tone="info" title="Scope in effect">
      {scope.scopeNotice}
    </Alert>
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

function Shell({
  eyebrow,
  title,
  description,
  scope,
  children,
}: {
  eyebrow: string;
  title: string;
  description?: string;
  scope: SchoolAcademicPayload["scope"];
  children: React.ReactNode;
}) {
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={eyebrow} title={title} description={description} />
      <ScopeBar scope={scope} />
      <ScopeNotice scope={scope} />
      {children}
    </div>
  );
}

export function SchoolAcademicScreen() {
  const { data, status, error, reload } = useScreenData("SC-01");
  if (status === "loading") return <LoadingState label="Loading academic year" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <SchoolAcademicContent data={data} />;
}

function SchoolAcademicContent({ data }: { data: SchoolAcademicPayload }) {
  const t = useT();
  const [termId, setTermId] = useState(data.terms[0]?.id ?? "");
  const [classId, setClassId] = useState(data.classes[0]?.id ?? "");
  return (
    <Shell eyebrow="School" title="Academic year" description={data.yearLabel} scope={data.scope}>
      <Card title="Selection" description="Choose the term and class shown below. Values come from the payload, nothing is hardcoded.">
        <div className={styles.formGrid}>
          <Field label="Term" htmlFor="sc-term">
            <Select id="sc-term" value={termId} onChange={(event) => setTermId(event.target.value)}>
              {data.terms.map((term) => (
                <option key={term.id} value={term.id}>
                  {`${t(term.name)} · ${t(term.stateLabel)}`}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Class" htmlFor="sc-class">
            <Select id="sc-class" value={classId} onChange={(event) => setClassId(event.target.value)}>
              {data.classes.map((entry) => (
                <option key={entry.id} value={entry.id}>
                  {entry.name}
                </option>
              ))}
            </Select>
          </Field>
        </div>
      </Card>
      <div className={styles.twoCol}>
        <Card title="Terms">
          <DataTable table={data.table} />
        </Card>
        <Card title="Classes">
          <ul className={styles.list}>
            {data.classes.map((entry) => (
              <li key={entry.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{entry.name}</span>
                  <span className={styles.listMeta}>
                    {t("Homeroom {teacher} · room {room} · {learners}/{capacity}", {
                      teacher: entry.homeroomTeacher,
                      room: entry.room,
                      learners: entry.learners,
                      capacity: entry.capacity,
                    })}
                  </span>
                  <span className={styles.listMeta}>{entry.subjects.map((subject) => t(subject)).join(" · ")}</span>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </div>
      <Card title="Rules">
        <ul className={styles.list}>
          {data.rules.map((rule) => (
            <li key={rule} className={styles.listMeta}>
              {t(rule)}
            </li>
          ))}
        </ul>
        <p className={styles.muted}>{t(data.policy)}</p>
      </Card>
    </Shell>
  );
}

export function SchoolRosterScreen() {
  const { data, status, error, reload } = useScreenData("SC-02");
  if (status === "loading") return <LoadingState label="Loading roster" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <SchoolRosterContent data={data} />;
}

function SchoolRosterContent({ data }: { data: SchoolRosterPayload }) {
  const t = useT();
  return (
    <Shell eyebrow="School" title="Roster" description={data.policy} scope={data.scope}>
      <div className={styles.metrics}>
        {Object.entries(data.counts).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(ATTENDANCE_STATE_LABEL[key] ?? key)}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <Card title="Members">
        <DataTable table={data.table} />
      </Card>
    </Shell>
  );
}

export function SchoolAttendanceScreen() {
  const { slug } = useParams<{ slug: string }>();
  const { scopeKey, isDemo } = useApp();
  return <SchoolAttendanceRegister key={`${slug}:${scopeKey}`} tenantSlug={isDemo ? undefined : slug} />;
}

type AttendanceSelection = { id: string; filter: string };

function SchoolAttendanceRegister({ tenantSlug }: { tenantSlug?: string }) {
  const [selection, setSelection] = useState<AttendanceSelection>();
  const [lastLoadedRegister, setLastLoadedRegister] = useState<AttendanceSelection>();
  const { data, status, error, reload } = useScreenData("SC-03", { tenantSlug, ...selection });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [learnerId, setLearnerId] = useState("");
  const [state, setState] = useState<"present" | "absent" | "late" | "excused">("present");
  const [reason, setReason] = useState("");
  // A refresh of the same date must not overwrite an unsubmitted date.
  const [draftDate, setDraftDate] = useState("");
  const mismatched = data && selection && (data.classId !== selection.id || data.date !== selection.filter);
  if (status === "success" && data && !mismatched) {
    const dateChanged = data.date !== lastLoadedRegister?.filter;
    if (data.classId !== lastLoadedRegister?.id || dateChanged) {
      setLastLoadedRegister({ id: data.classId, filter: data.date });
    }
    if (dateChanged) setDraftDate(data.date);
  }
  if (status === "loading" || mismatched) {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading attendance" />
      </div>
    );
  }
  if (status === "error" || !data) {
    const loadError = (
      <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />
    );
    if (
      !tenantSlug || !selection || !lastLoadedRegister ||
      (selection.id === lastLoadedRegister.id && selection.filter === lastLoadedRegister.filter)
    ) return loadError;

    return (
      <div className={styles.page}>
        {loadError}
        <div className={styles.actions}>
          <Button onClick={() => {
            setDraftDate(lastLoadedRegister.filter);
            setSelection(lastLoadedRegister);
          }}>
            Return to last loaded register
          </Button>
        </div>
      </div>
    );
  }
  return (
    <SchoolAttendanceContent
      data={data}
      reload={() => {
        if (data.manualEntry) setSelection({ id: data.classId, filter: data.date });
        reload();
      }}
      draftDate={draftDate}
      setDraftDate={setDraftDate}
      result={result}
      setResult={setResult}
      learnerId={data.manualEntry ? learnerId : learnerId || data.rows[0]?.id || ""}
      setLearnerId={setLearnerId}
      selectRegister={(id, filter) => {
        setResult(null);
        setLearnerId("");
        setState("present");
        setSelection({ id, filter });
      }}
      state={state}
      setState={setState}
      reason={reason}
      setReason={setReason}
    />
  );
}

const ATTENDANCE_STATE_LABEL: Record<string, string> = {
  present: "Present",
  absent: "Absent",
  late: "Late",
  excused: "Excused",
};

function SchoolAttendanceContent({
  data,
  reload,
  draftDate,
  setDraftDate,
  result,
  setResult,
  learnerId,
  setLearnerId,
  selectRegister,
  state,
  setState,
  reason,
  setReason,
}: {
  data: SchoolAttendancePayload;
  reload: () => void;
  draftDate: string;
  setDraftDate: (date: string) => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
  learnerId: string;
  setLearnerId: (id: string) => void;
  selectRegister: (id: string, date: string) => void;
  state: "present" | "absent" | "late" | "excused";
  setState: (state: "present" | "absent" | "late" | "excused") => void;
  reason: string;
  setReason: (reason: string) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const saving = useRef(false);
  const [dateError, setDateError] = useState<string>();
  const [classId, setClassId] = useState(data.classId);
  const manualEntry = data.manualEntry;
  const displayedClassId = manualEntry ? data.classId : classId;
  const learners = manualEntry?.learners ?? data.rows.map((row) => ({ id: row.id, name: row.learnerName }));
  const canSubmit =
    !manualEntry ||
    (manualEntry.canRecord &&
      draftDate === data.date &&
      learners.some((learner) => learner.id === learnerId));
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  const save = async () => {
    if (saving.current || !canSubmit) return;
    saving.current = true;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.correctSchoolAttendance({
        tenantSlug: data.scope.slug, sessionDate: data.date, classId: displayedClassId, learnerId, state, reason,
      });
      setResult(response);
      if (response.status === "recorded") {
        if (manualEntry) setLearnerId("");
        reload();
      }
    } catch (error) {
      setResult({ status: "blocked", message: actionErrorMessage(error, "Attendance could not be recorded.") });
    } finally {
      saving.current = false;
      setPending(false);
    }
  };

  return (
    <Shell eyebrow="School" title="Attendance" description={`${data.classLabel} · ${data.date}`} scope={data.scope}>
      <div className={styles.metrics}>
        {Object.entries(data.counts).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(ATTENDANCE_STATE_LABEL[key] ?? key)}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <ResultAlert result={result} />
      <Card title="Daily log">
        <DataTable table={data.table} />
      </Card>
      <div className={styles.twoCol}>
        <Card title={manualEntry ? "Record attendance" : "Correct attendance"} description={data.correctionPolicy}>
          <div className={styles.stack}>
            {data.classOptions && data.classOptions.length > 0 ? (
              <Field label="Class" htmlFor="att-class" hint={manualEntry ? undefined : "The correction is recorded against this class only."}>
                <Select id="att-class" value={displayedClassId} disabled={pending} onChange={(event) => {
                  if (manualEntry) selectRegister(event.target.value, data.date);
                  else setClassId(event.target.value);
                }}>
                  {data.classOptions.map((option) => (
                    <option key={option.id} value={option.id}>
                      {option.label}
                    </option>
                  ))}
                </Select>
              </Field>
            ) : null}
            {manualEntry ? (
              <Field label="Attendance date" htmlFor="att-date" error={dateError}>
                <Input
                  id="att-date"
                  type="date"
                  value={draftDate}
                  disabled={pending}
                  onChange={(event) => {
                    setDraftDate(event.currentTarget.value);
                    setDateError(undefined);
                  }}
                />
                <Button
                  variant="secondary"
                  disabled={pending}
                  onClick={() => {
                    if (!/^\d{4}-\d{2}-\d{2}$/.test(draftDate)) {
                      setDateError("Enter a complete date.");
                      return;
                    }
                    if (draftDate !== data.date) selectRegister(data.classId, draftDate);
                  }}
                >
                  {t("View date")}
                </Button>
              </Field>
            ) : null}
            {manualEntry && !manualEntry.canRecord ? (
              <Alert tone="info" title="Recording unavailable">Choose a date in an active term of an open academic year.</Alert>
            ) : manualEntry && learners.length === 0 ? (
              <Alert tone="info" title="No learners to record">No eligible learners are missing an entry for this date.</Alert>
            ) : null}
            <Field label="Learner" htmlFor="att-learner">
              <Select id="att-learner" value={learnerId} disabled={pending || learners.length === 0} onChange={(event) => setLearnerId(event.target.value)}>
                {manualEntry ? <option value="">{t("Choose a learner")}</option> : null}
                {learners.map((learner) => (
                  <option key={learner.id} value={learner.id}>
                    {learner.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="State" htmlFor="att-state">
              <Select id="att-state" value={state} disabled={pending || Boolean(manualEntry && learners.length === 0)} onChange={(event) => setState(event.target.value as typeof state)}>
                <option value="present">{t("Present")}</option>
                <option value="absent">{t("Absent")}</option>
                <option value="late">{t("Late")}</option>
                <option value="excused">{t("Excused")}</option>
              </Select>
            </Field>
            {!manualEntry ? (
              <Field label="Reason" htmlFor="att-reason" required hint="At least 8 characters." error={reasonError}>
                <Textarea id="att-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
              </Field>
            ) : null}
            <div className={styles.actions}>
              <Button variant="primary" onClick={save} disabled={pending || !canSubmit}>
                {pending ? "Recording…" : manualEntry ? "Record attendance" : "Record correction"}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </Shell>
  );
}

export function SchoolReportCardsScreen() {
  const { data, status, error, reload } = useScreenData("SC-04");
  if (status === "loading") return <LoadingState label="Loading report cards" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <SchoolReportCardsContent data={data} reload={reload} />;
}

function SchoolReportCardsContent({ data, reload }: { data: SchoolReportCardsPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [termId, setTermId] = useState(data.termId);
  const [learner, setLearner] = useState(data.rows[0]?.learnerId ?? "");
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  const selectedRow = data.rows.find((row) => row.learnerId === learner) ?? null;

  const publish = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.publishReportCard({ termId, learnerId: learner, reason });
      setResult(response);
      if (response.status === "published") reload();
    } catch {
      setResult({ status: "blocked", message: "The report card could not be published." });
    } finally {
      setPending(false);
    }
  };

  return (
    <Shell eyebrow="School" title="Report cards" description={data.termLabel} scope={data.scope}>
      {data.publish.disabledReason ? (
        <Alert tone="warning" title="Publish blocked">
          {data.publish.disabledReason}
        </Alert>
      ) : null}
      <ResultAlert result={result} />
      <Card title="Cards">
        <DataTable table={data.table} />
      </Card>
      <div className={styles.twoCol}>
        <Card title="Publish a report card" description={data.publish.policy}>
          <div className={styles.stack}>
            {data.termOptions && data.termOptions.length > 0 ? (
              <Field label="Term" htmlFor="rc-term" hint="Cards publish against this term only.">
                <Select id="rc-term" value={termId} onChange={(event) => setTermId(event.target.value)}>
                  {data.termOptions.map((term) => (
                    <option key={term.id} value={term.id}>
                      {term.label}
                    </option>
                  ))}
                </Select>
              </Field>
            ) : null}
            <Field label="Learner" htmlFor="rc-learner">
              <Select id="rc-learner" value={learner} onChange={(event) => setLearner(event.target.value)}>
                {data.rows.map((row) => (
                  <option key={row.learnerId} value={row.learnerId}>
                    {row.learnerName} · {row.stateLabel}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Reason" htmlFor="rc-reason" required hint="At least 8 characters." error={reasonError}>
              <Textarea id="rc-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
            </Field>
            {selectedRow ? (
              selectedRow.state === "published" ? (
                <Alert tone="info">{t("This card is already published and immutable. Reopening requires a new version.")}</Alert>
              ) : selectedRow.missing ? (
                <Alert tone="warning">{t("This card still has an ungraded subject, so it cannot be published.")}</Alert>
              ) : null
            ) : null}
            <div className={styles.actions}>
              <Button
                variant="primary"
                onClick={publish}
                disabled={pending || !selectedRow || selectedRow.state === "published" || Boolean(selectedRow.missing)}
              >
                {pending ? "Publishing…" : "Publish card"}
              </Button>
            </div>
          </div>
        </Card>
        <Card title="Requirements">
          <ul className={styles.list}>
            {data.publish.requirements.map((requirement) => (
              <li key={requirement} className={styles.listMeta}>
                {t(requirement)}
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </Shell>
  );
}

export function SchoolGuardiansScreen() {
  const { data, status, error, reload } = useScreenData("SC-05");
  if (status === "loading") return <LoadingState label="Loading guardian links" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <SchoolGuardiansContent data={data} reload={reload} />;
}

function SchoolGuardiansContent({ data, reload }: { data: SchoolGuardiansPayload; reload: () => void }) {
  const ports = usePorts();
  const [linkId, setLinkId] = useState(data.links[0]?.id ?? "");
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  const revoke = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.revokeGuardianLink({ linkId, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The link could not be revoked." });
    } finally {
      setPending(false);
    }
  };

  return (
    <Shell eyebrow="School" title="Guardian links" description={data.policy} scope={data.scope}>
      <ResultAlert result={result} />
      <Card title="Links">
        <DataTable table={data.table} />
      </Card>
      <Card title="Revoke a link">
        <div className={styles.stack}>
          <Field label="Guardian link" htmlFor="gl-link">
            <Select id="gl-link" value={linkId} onChange={(event) => setLinkId(event.target.value)}>
              {data.links.map((link) => (
                <option key={link.id} value={link.id}>
                  {link.guardianName} → {link.learnerName} ({link.stateLabel})
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Reason" htmlFor="gl-reason" required hint="At least 8 characters." error={reasonError}>
            <Textarea id="gl-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
          </Field>
          <div className={styles.actions}>
            <Button variant="primary" onClick={revoke} disabled={pending}>
              {pending ? "Revoking…" : "Revoke link"}
            </Button>
          </div>
        </div>
      </Card>
    </Shell>
  );
}

export function SchoolTuitionScreen() {
  const { data, status, error, reload } = useScreenData("SC-06");
  if (status === "loading") return <LoadingState label="Loading tuition" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <SchoolTuitionContent data={data} />;
}

function SchoolTuitionContent({ data }: { data: SchoolTuitionPayload }) {
  const t = useT();
  return (
    <Shell eyebrow="School" title="Tuition" description={data.policy} scope={data.scope}>
      <Card title="Invoices">
        <DataTable table={data.table} />
      </Card>
      <Card title="Aging">
        <ul className={styles.list}>
          {data.aging.map((bucket) => (
            <li key={bucket.bucket} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listTitle}>{t(bucket.bucket)}</span>
                <span className={styles.listMeta}>{t("{count} invoices", { count: bucket.count })}</span>
              </div>
              <span className={styles.listTitle}>{bucket.amount.label}</span>
            </li>
          ))}
        </ul>
      </Card>
    </Shell>
  );
}

export function GuardianPortalScreen() {
  const { data, status, error, reload } = useScreenData("SC-07");
  if (status === "loading") return <LoadingState label="Loading guardian portal" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <GuardianPortalContent data={data} />;
}

function GuardianPortalContent({ data }: { data: GuardianPortalPayload }) {
  const t = useT();
  return (
    <Shell eyebrow="Guardian" title={data.child ? data.child.name : "Linked child"} description={data.policy} scope={data.scope}>
      {data.child ? (
        <div className={styles.twoCol}>
          <div className={styles.stack}>
            <Card title="Attendance">
              <DefinitionList
                items={[
                  { label: "Present", value: `${data.attendance.present}` },
                  { label: "Absent", value: `${data.attendance.absent}` },
                  { label: "Late", value: `${data.attendance.late}` },
                  { label: "Excused", value: `${data.attendance.excused}` },
                ]}
              />
            </Card>
            <Card title="Results">
              <ul className={styles.list}>
                {data.results.map((result) => (
                  <li key={result.subject} className={styles.listItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>{t(result.subject)}</span>
                      <span className={styles.listMeta}>{result.published ? result.grade : t("Withheld until published")}</span>
                    </div>
                    <Badge tone={result.published ? "success" : "warning"}>{result.published ? "Published" : "Draft"}</Badge>
                  </li>
                ))}
              </ul>
            </Card>
          </div>
          <Card title="Tuition">
            <DefinitionList
              items={[
                { label: "Outstanding", value: data.tuition.outstanding.label },
                { label: "Next due", value: data.tuition.nextDueAt },
                { label: "State", value: data.tuition.stateLabel },
              ]}
            />
            <p className={styles.muted}>{t(data.child.classLabel)}</p>
          </Card>
        </div>
      ) : (
        <EmptyState title="No linked child" description="Ask the school to link a learner to this guardian account." />
      )}
    </Shell>
  );
}

export function HeAcademicScreen() {
  const { data, status, error, reload } = useScreenData("HE-01");
  if (status === "loading") return <LoadingState label="Loading program" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <HeAcademicContent data={data} />;
}

function HeAcademicContent({ data }: { data: HeAcademicPayload }) {
  const t = useT();
  return (
    <Shell eyebrow="University" title="Academic programs" description={data.semesterLabel} scope={data.scope}>
      <Card title="Configuration" description="Credit units and prerequisites come from program configuration, not this screen.">
        <p className={styles.muted}>{t(data.policy)}</p>
        {data.notes.map((note) => (
          <p key={note} className={styles.muted}>
            {t(note)}
          </p>
        ))}
      </Card>
      <Card title="Programs">
        <ul className={styles.list}>
          {data.programs.map((program) => (
            <li key={program.id} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listTitle}>{t(program.name)}</span>
                <span className={styles.listMeta}>
                  {t("{semesters} semesters · {credits} credits", {
                    semesters: program.semesters,
                    credits: program.credits,
                  })}
                </span>
              </div>
              <Badge tone={program.tone}>{program.stateLabel}</Badge>
            </li>
          ))}
        </ul>
      </Card>
      <Card title="Curriculum">
        <DataTable table={data.table} />
      </Card>
    </Shell>
  );
}

export function HeOfferingsScreen() {
  const { slug } = useParams<{ slug: string }>();
  const { isDemo, scopeKey } = useApp();
  if (isDemo) return <HeDemoOfferings />;
  return (
    <Suspense fallback={<LoadingState label="Loading semesters" />}>
      <HeSemesterPicker key={`${slug}:${scopeKey}`} tenantSlug={slug} />
    </Suspense>
  );
}

function HeDemoOfferings() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("HE-02");
  if (status === "loading") return <LoadingState label="Loading sections" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return (
    <Shell eyebrow="University" title="Sections" description={data.policy} scope={data.scope}>
      <Card title="Open sections">
        <DataTable table={data.table} />
      </Card>
      <p className={styles.muted}>{data.notes.map((note) => t(note)).join(" ")}</p>
    </Shell>
  );
}

function HeSemesterPicker({ tenantSlug }: { tenantSlug: string }) {
  const t = useT();
  const requestedSemesterId = useSearchParams().get("semester");
  const { data, status, error, reload } = useScreenData("HE-02", { tenantSlug });
  if (status === "loading") return <LoadingState label="Loading semesters" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  const semesterOptions = data.semesterOptions ?? [];
  const semesterId = semesterOptions.find((option) => option.id === requestedSemesterId)?.id ?? "";
  const invalidSelection = Boolean(requestedSemesterId && !semesterId);

  function selectSemester(id: string) {
    const url = new URL(window.location.href);
    url.searchParams.set("semester", id);
    window.history.replaceState(null, "", url);
  }

  return (
    <Shell eyebrow="University" title="Sections" description={data.policy} scope={data.scope}>
      {semesterOptions.length === 0 ? (
        <Card title="Semester">
          <EmptyState
            icon="calendar"
            title="No semesters configured"
            description="This workspace has no semesters to display."
          />
        </Card>
      ) : (
        <>
          <Card>
            <Field
              label="Semester"
              htmlFor="he-semester"
              hint={invalidSelection ? "That semester is not available in this workspace." : undefined}
            >
              <Select
                id="he-semester"
                aria-label="Semester"
                value={semesterId}
                onChange={(event) => selectSemester(event.target.value)}
              >
                <option value="" disabled>{t("Choose a semester")}</option>
                {semesterOptions.map((semester) => (
                  <option key={semester.id} value={semester.id}>
                    {t("{program} · {semester} · {status}", {
                      program: semester.programName,
                      semester: semester.name,
                      status: t(semester.stateLabel),
                    })}
                  </option>
                ))}
              </Select>
            </Field>
          </Card>
          {semesterId ? (
            <HeSemesterSections key={semesterId} tenantSlug={tenantSlug} semesterId={semesterId} />
          ) : (
            <Card>
              <EmptyState
                icon="calendar"
                title="Choose a semester"
                description="Sections load after you choose a semester."
              />
            </Card>
          )}
        </>
      )}
    </Shell>
  );
}

function HeSemesterSections({ tenantSlug, semesterId }: { tenantSlug: string; semesterId: string }) {
  const t = useT();
  const { data, status, error, reload } = useScreenData("HE-02", { tenantSlug, id: semesterId });
  return (
    <Card title="Semester sections">
      {status === "loading" ? (
        <LoadingState label="Loading sections" />
      ) : status === "error" || !data ? (
        <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />
      ) : (
        <div className={styles.stack}>
          <DataTable table={data.table} />
          <p className={styles.muted}>{data.notes.map((note) => t(note)).join(" ")}</p>
        </div>
      )}
    </Card>
  );
}

export function HeGradesScreen() {
  return (
    <Suspense fallback={<LoadingState label="Loading grade report" />}>
      <HeGradesScreenInner />
    </Suspense>
  );
}

function HeGradesScreenInner() {
  const { slug } = useParams<{ slug: string }>();
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("HE-03", {
    tenantSlug: slug,
    id: params.get("semester") ?? undefined,
    secondId: params.get("learner") ?? undefined,
  });
  if (status === "loading") return <LoadingState label="Loading grade report" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <HeGradesContent data={data} reload={reload} />;
}

function HeGradesContent({ data, reload }: { data: HeGradesPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [offeringId, setOfferingId] = useState(data.offeringId);
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  const lock = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.lockHeGrades({ offeringId, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The grade report could not be locked." });
    } finally {
      setPending(false);
    }
  };

  function selectParam(key: "semester" | "learner", value: string) {
    const url = new URL(window.location.href);
    url.searchParams.set(key, value);
    window.history.replaceState(null, "", url);
  }

  return (
    <Shell eyebrow="University" title="Semester grades" description={data.offeringLabel} scope={data.scope}>
      <ResultAlert result={result} />
      {data.notices.map((entry) => (
        <Alert key={entry.id} tone={entry.tone} title={t(entry.title)}>
          {t(entry.description)}
        </Alert>
      ))}
      {data.semesterOptions && data.semesterOptions.length > 0 ? (
        <Card title="Report">
          <div className={styles.twoCol}>
            <Field label="Semester" htmlFor="he-grades-semester">
              <Select
                id="he-grades-semester"
                value={data.offeringId}
                onChange={(event) => selectParam("semester", event.target.value)}
              >
                {data.semesterOptions.map((semester) => (
                  <option key={semester.id} value={semester.id}>
                    {semester.label}
                  </option>
                ))}
              </Select>
            </Field>
            {data.learnerOptions && data.learnerOptions.length > 0 ? (
              <Field label="Learner" htmlFor="he-grades-learner">
                <Select
                  id="he-grades-learner"
                  value={data.selectedLearnerId ?? ""}
                  onChange={(event) => selectParam("learner", event.target.value)}
                >
                  {data.learnerOptions.map((learner) => (
                    <option key={learner.id} value={learner.id}>
                      {learner.label}
                    </option>
                  ))}
                </Select>
              </Field>
            ) : null}
          </div>
        </Card>
      ) : null}
      <Card title="Grade report">
        <DataTable table={data.table} />
      </Card>
      {data.notes.length > 0 ? (
        <p className={styles.muted}>{data.notes.map((note) => t(note)).join(" ")}</p>
      ) : null}
      <div className={styles.twoCol}>
        <Card title="Grade scale">
          <ul className={styles.list}>
            {data.scale.map((entry) => (
              <li key={entry.grade} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{entry.grade}</span>
                  <span className={styles.listMeta}>{t("≥ {min} · {points} points", { min: entry.min, points: entry.points })}</span>
                </div>
                <Badge tone="neutral">{entry.label}</Badge>
              </li>
            ))}
          </ul>
        </Card>
        <Card title="Lock the report" description={data.lockPolicy}>
          <div className={styles.stack}>
            {data.offeringOptions && data.offeringOptions.length > 0 ? (
              <Field label="Offering" htmlFor="he-offering" hint="The lock applies to this offering only.">
                <Select id="he-offering" value={offeringId} onChange={(event) => setOfferingId(event.target.value)}>
                  {data.offeringOptions.map((offering) => (
                    <option key={offering.id} value={offering.id}>
                      {offering.label}
                    </option>
                  ))}
                </Select>
              </Field>
            ) : null}
            <Field label="Reason" htmlFor="he-lock-reason" required hint="At least 8 characters." error={reasonError}>
              <Textarea id="he-lock-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
            </Field>
            {data.csvPreview.fileName !== "—" ? (
              <p className={styles.muted}>
                {t("CSV preview: {file} · {rows} rows · {issues} issue(s)", {
                  file: data.csvPreview.fileName,
                  rows: data.csvPreview.rows,
                  issues: data.csvPreview.issues,
                })}
              </p>
            ) : null}
            <div className={styles.actions}>
              <Button variant="primary" onClick={lock} disabled={pending}>
                {pending ? "Locking…" : "Lock report"}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </Shell>
  );
}