"use client";

import { Suspense, useEffect, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import { Badge, Button, ButtonLink, Progress } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { isPortError } from "@/lib/api/errors";
import { useT } from "@/lib/i18n/provider";
import type {
  AssessmentsPayload,
  AssignmentsPayload,
  CalendarPayload,
  CertificatesPayload,
  EvaluationPayload,
  GradebookPayload,
  LearningMutationResult,
  MediaPayload,
  QuestionBankPayload,
  TeachOverviewPayload,
} from "@/lib/api/types";
import { Checklist, Metrics, NoticeList, ResultAlert, ScopeBar, TableCard } from "./shared";
import styles from "./learning.module.css";

function Loading({ label }: { label: string }) {
  return <LoadingState label={label} />;
}

export function QuestionBankScreen() {
  return (
    <Suspense fallback={<Loading label="Loading Question bank" />}>
      <QuestionBankScreenInner />
    </Suspense>
  );
}

function QuestionBankScreenInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("LR-06", { id: params.get("id") ?? undefined });
  if (status === "loading") return <Loading label="Loading question bank" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <QuestionBankContent data={data} />;
}

function QuestionBankContent({ data }: { data: QuestionBankPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Question bank"
        description="Reusable questions and pools. Answer keys are hidden unless policy allows an evaluator to see them."
      />
      <ScopeBar scope={data.scope} />
      <NoticeList notices={data.notices} />
      <div className={styles.twoCol}>
        <TableCard title="Questions" description={data.answerPolicy} table={data.table}>
          <DataTable table={data.table} />
        </TableCard>
        <div className={styles.stack}>
          <Card title={data.selected ? data.selected.prompt : "Question detail"}>
            {data.selected ? (
              <div className={styles.stack}>
                <div className={styles.inline}>
                  <Badge tone="neutral">{data.selected.typeLabel}</Badge>
                  <Badge tone="info">{data.selected.difficultyLabel}</Badge>
                  <Badge tone="neutral">{t("{points} points", { points: data.selected.points })}</Badge>
                </div>
                <DefinitionList
                  items={[
                    { label: "Subject", value: data.selected.subject },
                    { label: "Used in", value: data.selected.usageLabel },
                    { label: "Branch", value: data.selected.branchLabel },
                    { label: "Pools", value: data.selected.poolIds.join(", ") || "None" },
                    {
                      label: "Answer",
                      value: data.selected.answerVisible ? (
                        <span className={styles.answer}>{data.selected.answer ? t(data.selected.answer) : t("No answer recorded")}</span>
                      ) : (
                        <span className={styles.muted}>{t(data.selected.answerHiddenReason ?? "Hidden by policy")}</span>
                      ),
                    },
                  ]}
                />
              </div>
            ) : (
              <p className={styles.muted}>{t("Select a question to inspect its safe metadata.")}</p>
            )}
          </Card>
          <Card title="Pools">
            <ul className={styles.list}>
              {data.pools.map((pool) => (
                <li key={pool.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(pool.label)}</span>
                    <span className={styles.listMeta}>
                      {t("{subject} · {count} questions · {note}", {
                        subject: t(pool.subject),
                        count: pool.questionCount,
                        note: t(pool.note),
                      })}
                    </span>
                  </div>
                </li>
              ))}
            </ul>
          </Card>
          <Card title="CSV import preview" description={data.importDisabledReason}>
            <p className={styles.muted}>
              {t("{file}: {valid} valid, {warnings} warnings, {errors} errors. Nothing is imported by this demo.", {
                file: data.importPreview.fileName,
                valid: data.importPreview.summary.valid,
                warnings: data.importPreview.summary.warnings,
                errors: data.importPreview.summary.errors,
              })}
            </p>
          </Card>
        </div>
      </div>
    </div>
  );
}

export function AssessmentsScreen() {
  return (
    <Suspense fallback={<Loading label="Loading assessments" />}>
      <AssessmentsScreenInner />
    </Suspense>
  );
}

function AssessmentsScreenInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("LR-07", { id: params.get("id") ?? undefined });
  if (status === "loading") return <Loading label="Loading assessments" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <AssessmentsContent data={data} />;
}

function AssessmentsContent({ data }: { data: AssessmentsPayload }) {
  const t = useT();
  const ports = usePorts();
  const selected = data.selected;
  const [attempts, setAttempts] = useState(selected?.rules.attempts ?? 1);
  const [timeLimitMinutes, setTimeLimit] = useState(selected?.rules.timeLimitMinutes ?? 30);
  const [poolId, setPoolId] = useState(selected?.rules.poolId ?? "");
  const [questionCount, setQuestionCount] = useState(selected?.rules.questionCount ?? 10);
  const [passScore, setPassScore] = useState(selected?.rules.passScore ?? 70);
  const [release, setRelease] = useState(selected?.rules.release ?? "after_close");
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const save = async () => {
    if (!selected) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.saveAssessmentRules({
        assessmentId: selected.id,
        attempts,
        timeLimitMinutes,
        poolId,
        questionCount,
        passScore,
        release,
        reason,
      });
      setResult(response);
    } catch {
      setResult({ status: "blocked", message: "The rules could not be saved." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Assessments"
        description="Attempts, pools, timing and release are policy. Active attempts keep the rules they started with."
      />
      <ScopeBar scope={data.scope} />
      <NoticeList notices={data.notices} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <TableCard title="Assessments" description={data.policy} table={data.table}>
        <DataTable table={data.table} />
      </TableCard>
      <div className={styles.twoCol}>
        <Card title={selected ? selected.title : "Rules"} description={selected ? selected.preview.note : undefined}>
          {selected ? (
            <div className={styles.stack}>
              <div className={styles.formGrid}>
                <Field label="Attempts" htmlFor="assessment-attempts" required>
                  <Select id="assessment-attempts" value={attempts} onChange={(event) => setAttempts(Number(event.target.value))}>
                    {selected.rules.attemptsOptions.map((value) => (
                      <option key={value} value={value}>
                        {value}
                      </option>
                    ))}
                  </Select>
                </Field>
                <Field label="Time limit (minutes)" htmlFor="assessment-time" required>
                  <Input
                    id="assessment-time"
                    type="number"
                    min={1}
                    value={timeLimitMinutes}
                    onChange={(event) => setTimeLimit(Number(event.target.value))}
                  />
                </Field>
                <Field label="Question pool" htmlFor="assessment-pool" required>
                  <Select id="assessment-pool" value={poolId} onChange={(event) => setPoolId(event.target.value)}>
                    {selected.rules.poolOptions.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label} ({option.size})
                      </option>
                    ))}
                  </Select>
                </Field>
                <Field label="Questions per attempt" htmlFor="assessment-count" required>
                  <Input
                    id="assessment-count"
                    type="number"
                    min={1}
                    value={questionCount}
                    onChange={(event) => setQuestionCount(Number(event.target.value))}
                  />
                </Field>
                <Field label="Pass score" htmlFor="assessment-pass" required>
                  <Input
                    id="assessment-pass"
                    type="number"
                    min={0}
                    max={100}
                    value={passScore}
                    onChange={(event) => setPassScore(Number(event.target.value))}
                  />
                </Field>
                <Field label="Result release" htmlFor="assessment-release">
                  <Select id="assessment-release" value={release} onChange={(event) => setRelease(event.target.value as typeof release)}>
                    {selected.rules.releaseOptions.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </Select>
                </Field>
                <div className={styles.formGridWide}>
                  <Field label="Change reason" htmlFor="assessment-reason" hint="Recorded for policy changes.">
                    <Textarea id="assessment-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
                  </Field>
                </div>
              </div>
              <p className={styles.muted}>{t(selected.rules.aiRestriction)}</p>
              <div className={styles.actions}>
                <Button variant="primary" onClick={save} disabled={pending}>
                  {pending ? "Saving…" : "Save rules"}
                </Button>
              </div>
            </div>
          ) : (
            <EmptyState title="No assessment selected" description="Select an assessment to edit its rules." />
          )}
        </Card>
        <div className={styles.stack}>
          <Card title="Validation">
            <Checklist items={selected?.validation ?? []} title="Before publishing" />
          </Card>
          <Card title="Answer-key policy">
            <p className={styles.muted}>
              {selected?.preview.answersShown ? t("Answers visible to this role.") : t("Answers remain hidden in this view.")}
            </p>
            <p className={styles.muted}>{data.notes.map((note) => t(note)).join(" ")}</p>
          </Card>
        </div>
      </div>
    </div>
  );
}

export function AssignmentsScreen() {
  return (
    <Suspense fallback={<Loading label="Loading assignments" />}>
      <AssignmentsScreenInner />
    </Suspense>
  );
}

function AssignmentsScreenInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("LR-08", { id: params.get("id") ?? undefined });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <Loading label="Loading assignments" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <AssignmentsContent key={JSON.stringify(data.editor)} data={data} reload={reload} result={result} setResult={setResult} />;
}

function AssignmentsContent({ data, reload, result, setResult }: {
  data: AssignmentsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const { isDemo } = useApp();
  const editor = data.editor;
  const [title, setTitle] = useState(editor?.title ?? "");
  const [instructions, setInstructions] = useState(editor?.instructions ?? "");
  const [latePolicy, setLatePolicy] = useState(editor?.latePolicy ?? "");
  const [feedbackMode, setFeedbackMode] = useState(editor?.feedbackMode ?? "");
  const [rubric, setRubric] = useState(editor?.rubric ?? []);
  const [pending, setPending] = useState(false);
  const total = rubric.reduce((sum, row) => sum + row.weight, 0);
  const weightsValid = Math.round(total * 100) / 100 === 100;

  const save = async () => {
    if (!editor) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.saveAssignment({
        assignmentId: editor.id,
        title,
        instructions,
        dueAt: editor.dueAt,
        timezone: editor.timezone,
        latePolicy,
        feedbackMode,
        rubric: rubric.map((row) => ({
          id: row.id,
          criterion: row.criterion,
          weight: row.weight,
          levels: row.levels.map((level) => level.label),
        })),
      });
      setResult(response);
      if (response.status === "saved" && !isDemo) reload();
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The assignment could not be saved." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Assignments"
        description="Instructions, deadlines and rubrics. Rubric weights must total exactly 100 before saving."
      />
      <ScopeBar scope={data.scope} />
      <NoticeList notices={data.notices} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <TableCard title="Assignments" description={data.policy} table={data.table}>
        <DataTable table={data.table} />
      </TableCard>
      <div className={styles.twoCol}>
        <Card title={editor ? editor.title : "Editor"}>
          {editor ? (
            <div className={styles.stack}>
              <div className={styles.formGrid}>
                <Field label="Title" htmlFor="assignment-title" required>
                  <Input id="assignment-title" value={title} onChange={(event) => setTitle(event.target.value)} />
                </Field>
                <Field label="Due" htmlFor="assignment-due">
                  <Input id="assignment-due" value={editor.dueAt} readOnly />
                </Field>
                <div className={styles.formGridWide}>
                  <Field label="Instructions" htmlFor="assignment-instructions" required>
                    <Textarea
                      id="assignment-instructions"
                      value={instructions}
                      onChange={(event) => setInstructions(event.target.value)}
                      rows={4}
                    />
                  </Field>
                </div>
                <Field label="Late policy" htmlFor="assignment-late">
                  <Input id="assignment-late" value={latePolicy} onChange={(event) => setLatePolicy(event.target.value)} />
                </Field>
                <Field label="Feedback mode" htmlFor="assignment-feedback">
                  <Input id="assignment-feedback" value={feedbackMode} onChange={(event) => setFeedbackMode(event.target.value)} />
                </Field>
              </div>
              <div className={styles.actions}>
                <Button variant="primary" onClick={save} disabled={pending || !weightsValid}>
                  {pending ? "Saving…" : "Save assignment"}
                </Button>
              </div>
            </div>
          ) : (
            <EmptyState title="No assignment selected" description="Select an assignment to edit it." />
          )}
        </Card>
        <Card
          title="Rubric"
          description={t("Weights total {total}. {status}", {
            total,
            status: weightsValid ? t("Valid.") : t("Must equal 100."),
          })}
        >
          <ul className={styles.list}>
            {rubric.map((row, index) => (
              <li key={row.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <Field label="Criterion" htmlFor={`rubric-criterion-${row.id}`}>
                    <Input
                      id={`rubric-criterion-${row.id}`}
                      value={row.criterion}
                      onChange={(event) => setRubric(rubric.map((entry, at) => (at === index ? { ...entry, criterion: event.target.value } : entry)))}
                    />
                  </Field>
                  <Field label="Weight" htmlFor={`rubric-weight-${row.id}`}>
                    <Input
                      id={`rubric-weight-${row.id}`}
                      type="number"
                      min={0}
                      max={100}
                      value={row.weight}
                      onChange={(event) => setRubric(rubric.map((entry, at) => (at === index ? { ...entry, weight: Number(event.target.value) } : entry)))}
                    />
                  </Field>
                  <span className={styles.listMeta}>{row.levels.map((level) => `${level.label}: ${level.descriptor}`).join(" · ")}</span>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </div>
  );
}

export function EvaluationScreen() {
  return (
    <Suspense fallback={<Loading label="Loading evaluation queue" />}>
      <EvaluationScreenInner />
    </Suspense>
  );
}

function EvaluationScreenInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("LR-09", { id: params.get("id") ?? undefined });
  if (status === "loading") return <Loading label="Loading evaluation queue" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <EvaluationContent data={data} />;
}

function EvaluationContent({ data }: { data: EvaluationPayload }) {
  const t = useT();
  const ports = usePorts();
  const detail = data.detail;
  const [awards, setAwards] = useState<Record<string, number>>(() =>
    Object.fromEntries((detail?.answers ?? []).map((answer) => [answer.questionId, answer.awarded ?? 0])),
  );
  const score =
    detail?.answers.reduce((sum, answer) => sum + (awards[answer.questionId] ?? 0), 0) ?? 0;
  const [feedback, setFeedback] = useState(detail?.feedbackDraft ?? "");
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const submit = async () => {
    if (!detail) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.gradeSubmission({
        submissionId: detail.id,
        score,
        answers: detail.answers
          .filter((answer) => answer.awarded === null || awards[answer.questionId] !== answer.awarded)
          .map((answer) => ({
            questionId: answer.questionId,
            awarded: awards[answer.questionId] ?? 0,
          })),
        feedback,
        reason: reason.trim() || undefined,
      });
      setResult(response);
    } catch {
      setResult({ status: "blocked", message: "The grade could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Evaluation"
        description="Human review of submitted attempts. Incidents are surfaced, never auto-graded."
      />
      <ScopeBar scope={data.scope} />
      <NoticeList notices={data.notices} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <div className={styles.grid3}>
        <div className={styles.listItem}>
          <div className={styles.listBody}>
            <span className={styles.listMeta}>{t("Ungraded")}</span>
            <span className={styles.listTitle}>{data.counts.ungraded}</span>
          </div>
        </div>
        <div className={styles.listItem}>
          <div className={styles.listBody}>
            <span className={styles.listMeta}>{t("In review")}</span>
            <span className={styles.listTitle}>{data.counts.inReview}</span>
          </div>
        </div>
        <div className={styles.listItem}>
          <div className={styles.listBody}>
            <span className={styles.listMeta}>{t("Incidents")}</span>
            <span className={styles.listTitle}>{data.counts.incidents}</span>
          </div>
        </div>
      </div>
      <TableCard title="Queue" description={data.policies.map((p) => t(p)).join(" ")} table={data.table}>
        <DataTable table={data.table} />
      </TableCard>
      <div className={styles.twoCol}>
        <Card title={detail ? `${detail.learnerName} · ${detail.assessmentTitle}` : "Submission"}>
          {detail ? (
            <div className={styles.stack}>
              {detail.incident ? <Alert tone={detail.incident.tone} title={detail.incident.label}>{detail.incident.detail}</Alert> : null}
              <ul className={styles.list}>
                {detail.answers.map((answer) => (
                  <li key={answer.id} className={styles.listItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>{t(answer.prompt)}</span>
                      <span className={styles.listMeta}>{t("Answer")}: {t(answer.answer)}</span>
                      <span className={styles.answer}>{t("Expected")}: {t(answer.correctAnswer)}</span>
                      <span className={styles.listMeta}>
                        {t(answer.flagLabel)} · {answer.awarded ?? "—"} / {answer.points}
                      </span>
                      <Field
                        label={t("Awarded points")}
                        htmlFor={`grade-award-${answer.questionId}`}
                        required
                        hint={t("Within the question maximum.")}
                      >
                        <Input
                          id={`grade-award-${answer.questionId}`}
                          type="number"
                          min={0}
                          max={answer.points}
                          value={awards[answer.questionId] ?? 0}
                          onChange={(event) =>
                            setAwards((current) => ({
                              ...current,
                              [answer.questionId]: Number(event.target.value),
                            }))
                          }
                          disabled={Boolean(data.gradeDisabledReason)}
                        />
                      </Field>
                    </div>
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <EmptyState title="No submission selected" description="Select a submission to review it." />
          )}
        </Card>
        <Card title="Record a grade" description={detail ? detail.reviewPolicy : undefined}>
          <div className={styles.stack}>
            <p className={styles.muted}>
              {detail
                ? t("Recorded total: {score} / {points}", { score, points: detail.totalPoints })
                : ""}
            </p>
            <Field label="Feedback" htmlFor="grade-feedback">
              <Textarea
                id="grade-feedback"
                value={feedback}
                onChange={(event) => setFeedback(event.target.value)}
                rows={4}
                disabled={!detail}
              />
            </Field>
            {detail?.gradeChangeReasonRequired ? (
              <Field label="Reason for changing a recorded grade" htmlFor="grade-reason" required>
                <Textarea id="grade-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
              </Field>
            ) : null}
            {data.gradeDisabledReason ? <Alert tone="warning">{data.gradeDisabledReason}</Alert> : null}
            <p className={styles.muted}>{detail ? t("Total points: {points}", { points: detail.totalPoints }) : ""}</p>
            <div className={styles.actions}>
              <Button variant="primary" onClick={submit} disabled={pending || !detail || Boolean(data.gradeDisabledReason)}>
                {pending ? "Recording…" : "Record grade"}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </div>
  );
}

export function GradebookScreen() {
  const { data, status, error, reload } = useScreenData("LR-10");
  if (status === "loading") return <Loading label="Loading gradebook" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <GradebookContent data={data} reload={reload} />;
}

function GradebookContent({ data, reload }: { data: GradebookPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [reason, setReason] = useState("");
  const [assessmentId, setAssessmentId] = useState(data.assessments[0]?.id ?? "");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const publish = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.publishGrades({
        assessmentId,
        learnerIds: data.rows.map((row) => row.id),
        reason,
      });
      setResult(response);
      if (response.status === "published") reload();
    } catch {
      setResult({ status: "blocked", message: "The grade publication could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Gradebook"
        description="Scores, release state and withholding. A release is a recorded action, never automatic."
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <div className={styles.metrics}>
        {Object.entries(data.summary).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(key.replaceAll("_", " "))}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <TableCard title="Matrix" description={data.statusLegend.map((entry) => `${t(entry.label)}: ${t(entry.meaning)}`).join(" · ")} table={data.table}>
        <DataTable table={data.table} />
      </TableCard>
      <div className={styles.twoCol}>
        <Card title="Publish grades" description={data.publish.policy}>
          <div className={styles.stack}>
            <ul className={styles.list}>
              {data.publish.requirements.map((requirement) => (
                <li key={requirement} className={styles.listMeta}>
                  {t(requirement)}
                </li>
              ))}
            </ul>
            <Field label="Assessment" htmlFor="gradebook-assessment">
              <Select id="gradebook-assessment" value={assessmentId} onChange={(event) => setAssessmentId(event.target.value)}>
                {data.assessments.map((assessment) => (
                  <option key={assessment.id} value={assessment.id}>
                    {assessment.title}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Reason" htmlFor="gradebook-reason" required hint="At least 8 characters.">
              <Textarea id="gradebook-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
            </Field>
            {data.publish.disabledReason ? <Alert tone="warning">{data.publish.disabledReason}</Alert> : null}
            <div className={styles.actions}>
              <Button variant="primary" onClick={publish} disabled={pending || Boolean(data.publish.disabledReason)}>
                {pending ? "Publishing…" : "Publish grades"}
              </Button>
            </div>
          </div>
        </Card>
        <div className={styles.stack}>
          <Card title="Incidents">
            {data.incidents.length === 0 ? (
              <p className={styles.muted}>{t("No incidents in this scope.")}</p>
            ) : (
              <ul className={styles.list}>
                {data.incidents.map((incident) => (
                  <li key={incident.id} className={styles.listItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>{incident.learnerName}</span>
                      <span className={styles.listMeta}>{t(incident.detail)}</span>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </Card>
          <Card title="History">
            <ul className={styles.timeline}>
              {data.history.map((event) => (
                <li key={event.id} className={styles.timelineItem}>
                  <span className={styles.listTitle}>{t(event.action)}</span>
                  <span className={styles.listMeta}>
                    {event.actor} · {event.at}
                  </span>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </div>
    </div>
  );
}

export function CalendarScreen() {
  const { data, status, error, reload } = useScreenData("LR-11");
  if (status === "loading") return <Loading label="Loading calendar" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <CalendarContent data={data} />;
}

function CalendarContent({ data }: { data: CalendarPayload }) {
  const t = useT();
  const { isDemo } = useApp();
  const ports = usePorts();
  const draft = data.announcement;
  const [subject, setSubject] = useState(draft.subject);
  const [body, setBody] = useState(draft.body);
  const [audience, setAudience] = useState(draft.audience);
  const [scheduledAt, setScheduledAt] = useState(draft.scheduledAt);
  const [saved, setSaved] = useState(draft.id ? {
    id: draft.id, subject: draft.subject, body: draft.body, audience: draft.audience, scheduledAt: draft.scheduledAt,
  } : null);
  const [pending, setPending] = useState<"save" | "publish" | null>(null);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const selectedAudience = draft.audienceOptions.find((option) => option.value === audience);
  const publishReason = saved?.scheduledAt
    ? "Save an unscheduled draft to publish it here."
    : !saved || saved.subject !== subject || saved.body !== body || saved.audience !== audience
      ? "Save the current draft before publishing."
      : undefined;

  const save = async () => {
    if (pending) return;
    setPending("save");
    setResult(null);
    try {
      const response = await ports.actions.saveAnnouncement({
        tenantSlug: data.scope.slug, subject, body, audience, scheduledAt: isDemo ? scheduledAt : undefined,
      });
      if (response.status === "saved" && response.requestId) {
        setSaved({ id: response.requestId, subject, body, audience, scheduledAt: "" });
        setScheduledAt("");
      }
      setResult(response);
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The announcement draft could not be saved." });
    } finally {
      setPending(null);
    }
  };

  const publish = async () => {
    if (isDemo || !saved || publishReason || pending) return;
    setPending("publish");
    setResult(null);
    try {
      const response = await ports.actions.publishAnnouncement({ tenantSlug: data.scope.slug, announcementId: saved.id });
      if (response.status === "published") {
        setSaved(null);
        setSubject("");
        setBody("");
        setScheduledAt("");
      }
      setResult(response);
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "Publication could not be confirmed. Reload to check the draft before trying again." });
    } finally {
      setPending(null);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Calendar & announcements"
        description={isDemo
          ? "Sessions and deadlines in your branch. Announcements are saved as drafts; this demo sends nothing."
          : "View learning events and draft announcements for your workspace."}
      />
      <ScopeBar scope={data.scope} />
      <NoticeList notices={data.notices} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <div className={styles.twoCol}>
        <Card title="Agenda" description={data.timezoneNote}>
          {data.agenda.length === 0 ? (
            <EmptyState icon="calendar" title="No calendar events" description="Scheduled assessments and assignment deadlines appear here." />
          ) : null}
          <div className={styles.agenda}>
            {data.agenda.map((day) => (
              <div key={day.date} className={styles.agendaDay}>
                <span className={styles.dayLabel}>{day.label}</span>
                <ul className={styles.list}>
                  {day.events.map((event) => (
                    <li key={event.id} className={styles.listItem}>
                      <div className={styles.listBody}>
                        <span className={styles.listTitle}>{event.title}</span>
                        <span className={styles.listMeta}>
                          {event.timeLabel} · {event.typeLabel} · {event.timezone}
                        </span>
                        {event.note ? <span className={styles.listMeta}>{event.note}</span> : null}
                      </div>
                      <Badge tone={event.tone}>{event.statusLabel}</Badge>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        </Card>
        {draft.canAuthor ? (
          <Card title="Announcement draft" description={draft.sendDisabledReason}>
            <form className={styles.stack} onSubmit={(event) => { event.preventDefault(); void save(); }}>
              <Field label="Subject" htmlFor="announcement-subject" required>
                <Input id="announcement-subject" value={subject} onChange={(event) => setSubject(event.target.value)} disabled={Boolean(pending)} />
              </Field>
              <Field label="Audience" htmlFor="announcement-audience">
                <Select id="announcement-audience" value={audience} onChange={(event) => setAudience(event.target.value)} disabled={Boolean(pending)}>
                  {draft.audienceOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                      {t(option.label)} ({option.recipientCount})
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Message" htmlFor="announcement-body" required>
                <Textarea id="announcement-body" value={body} onChange={(event) => setBody(event.target.value)} rows={4} disabled={Boolean(pending)} />
              </Field>
              <Field label="Scheduled for" htmlFor="announcement-schedule">
                <Input
                  id="announcement-schedule"
                  type="datetime-local"
                  value={isDemo ? scheduledAt : scheduledAt.slice(0, 16)}
                  disabled={!isDemo || Boolean(pending)}
                  onChange={(event) => setScheduledAt(event.target.value)}
                />
              </Field>
              {isDemo ? (
                <p className={styles.muted}>
                  {t("Preview: {subject} · {audience} · {count} recipients · {state}", {
                    subject: draft.preview.subject,
                    audience: t(draft.preview.audienceLabel),
                    count: draft.preview.recipientCount,
                    state: t(draft.preview.sendState.replace("_", " ")),
                  })}
                </p>
              ) : selectedAudience && subject.trim() ? (
                <p className={`${styles.muted} ${styles.announcementPreview}`}>
                  {t(selectedAudience.recipientCount === 1
                    ? "Preview: {subject} · {audience} · {count} eligible member"
                    : "Preview: {subject} · {audience} · {count} eligible members", {
                    subject: subject.trim(),
                    audience: t(selectedAudience.label),
                    count: selectedAudience.recipientCount,
                  })}
                </p>
              ) : null}
              <div className={styles.actions}>
                <Button type="submit" variant="primary" disabled={Boolean(pending)}>
                  {pending === "save" ? "Saving…" : "Save draft"}
                </Button>
                {!isDemo ? (
                  <Button onClick={publish} disabledReason={publishReason} loading={Boolean(pending)}>
                    Publish in-app
                  </Button>
                ) : null}
              </div>
              {!isDemo && publishReason ? <p className={styles.muted}>{t(publishReason)}</p> : null}
            </form>
          </Card>
        ) : null}
      </div>
      <Card title="Events">
        <ul className={styles.list}>
          {data.events.map((event) => (
            <li key={event.id} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listTitle}>{event.title}</span>
                <span className={styles.listMeta}>
                  {event.dateLabel} · {event.timeLabel} · {event.typeLabel}
                </span>
              </div>
              <Badge tone={event.tone}>{event.statusLabel}</Badge>
            </li>
          ))}
        </ul>
      </Card>
    </div>
  );
}

export function MediaScreen() {
  return (
    <Suspense fallback={<Loading label="Loading media library" />}>
      <MediaScreenInner />
    </Suspense>
  );
}

function MediaScreenInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("LR-12", { id: params.get("id") ?? undefined });
  if (status === "loading") return <Loading label="Loading media library" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <MediaContent key={data.scope.slug} data={data} />;
}

function MediaContent({ data }: { data: MediaPayload }) {
  const t = useT();
  const { ports, isDemo, scopeKey } = useApp();
  const fileInput = useRef<HTMLInputElement>(null);
  const activeUpload = useRef<AbortController | null>(null);
  useEffect(() => () => activeUpload.current?.abort(), [scopeKey]);
  const [fileName, setFileName] = useState("");
  const [sizeMb, setSizeMb] = useState(120);
  const [kind, setKind] = useState<"video" | "audio" | "image" | "pdf">("video");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const upload = async (file?: File) => {
    if (activeUpload.current || (!isDemo && !file)) return;
    const controller = new AbortController();
    activeUpload.current = controller;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.requestMediaUpload(file
        ? { file, tenantSlug: data.scope.slug, kind, signal: controller.signal }
        : { fileName, sizeMb, kind });
      if (!controller.signal.aborted) setResult(response);
    } catch (error) {
      if (!controller.signal.aborted) {
        setResult({ status: "blocked", message: !isDemo && isPortError(error) ? error.message : "The upload could not be queued." });
      }
    } finally {
      activeUpload.current = null;
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Media library"
        description="Assets, captions and processing states. Processing is never advanced artificially; a provider is required."
      />
      <ScopeBar scope={data.scope} />
      <NoticeList notices={data.notices} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <Card title="Storage quota">
        <div className={styles.progressTrack}>
          <Progress value={data.quota.percent} label={t("{used} of {limit}", { used: data.quota.usedLabel, limit: data.quota.limitLabel })} />
          <Badge tone={data.quota.tone}>
            {data.quota.usedLabel} / {data.quota.limitLabel}
          </Badge>
        </div>
        <p className={styles.muted}>{t(data.quota.note)}</p>
      </Card>
      <TableCard title="Assets" table={data.table}>
        <DataTable table={data.table} />
      </TableCard>
      <div className={styles.twoCol}>
        <Card title={data.selected ? data.selected.asset.name : "Asset detail"}>
          {data.selected ? (
            <div className={styles.stack}>
              <div className={styles.inline}>
                <Badge tone={data.selected.asset.tone}>{data.selected.asset.stateLabel}</Badge>
                <Badge tone="neutral">{data.selected.asset.kindLabel}</Badge>
                <Badge tone="info">{data.selected.asset.branchLabel}</Badge>
              </div>
              <p className={styles.muted}>{t(data.selected.detailNote)}</p>
              <ol className={styles.stepper}>
                {data.selected.steps.map((step, index) => (
                  <li key={`${step.label}-${index}`} className={styles.step} data-state={step.state}>
                    <span className={styles.stepMark} aria-hidden="true">
                      {step.state === "done" ? "✓" : index + 1}
                    </span>
                    <span className={styles.stepBody}>
                      <span className={styles.stepLabel}>{t(step.label)}</span>
                      {step.detail ? <span className={styles.stepDetail}>{t(step.detail)}</span> : null}
                    </span>
                  </li>
                ))}
              </ol>
              <p className={styles.muted}>{t(data.selected.retryDisabledReason)}</p>
            </div>
          ) : (
            <EmptyState title="No asset selected" description="Select an asset to inspect its processing state." />
          )}
        </Card>
        <Card title="Queue an upload" description={data.upload.disabledReason}>
          <div className={styles.stack}>
            <Field label="File name" htmlFor="media-name" required>
              <Input id="media-name" value={fileName} readOnly={!isDemo} onChange={(event) => setFileName(event.target.value)} />
            </Field>
            <Field label="Size (MB)" htmlFor="media-size" required>
              <Input id="media-size" type="number" min={isDemo ? 1 : undefined} value={isDemo || fileName ? sizeMb : ""} readOnly={!isDemo} onChange={(event) => setSizeMb(Number(event.target.value))} />
            </Field>
            <Field label="Kind" htmlFor="media-kind">
              <Select id="media-kind" value={kind} onChange={(event) => setKind(event.target.value as typeof kind)}>
                <option value="video">Video</option>
                <option value="audio">Audio</option>
                <option value="image">Image</option>
                <option value="pdf">PDF</option>
              </Select>
            </Field>
            <p className={styles.muted}>
              {data.upload.acceptedTypes} · {data.upload.maxSizeLabel}
            </p>
            <ul className={styles.list}>
              {data.upload.requirements.map((requirement) => (
                <li key={requirement} className={styles.listMeta}>
                  {requirement}
                </li>
              ))}
            </ul>
            <div className={styles.actions}>
              {!isDemo && (
                <input
                  ref={fileInput}
                  type="file"
                  hidden
                  onChange={(event) => {
                    const file = event.currentTarget.files?.[0];
                    event.currentTarget.value = "";
                    if (!file) return;
                    setFileName(file.name);
                    setSizeMb(file.size / (2 ** 20));
                    void upload(file);
                  }}
                />
              )}
              <Button variant="primary" onClick={() => {
                if (isDemo) void upload();
                else fileInput.current?.click();
              }} disabled={pending || Boolean(data.upload.disabledReason)}>
                {pending ? "Queueing…" : "Queue upload"}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </div>
  );
}

export function CertificatesScreen() {
  return (
    <Suspense fallback={<Loading label="Loading certificates" />}>
      <CertificatesScreenInner />
    </Suspense>
  );
}

function CertificatesScreenInner() {
  const params = useSearchParams();
  const { data, status, error, reload } = useScreenData("LR-13", { id: params.get("id") ?? undefined });
  if (status === "loading") return <Loading label="Loading certificates" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <CertificatesContent data={data} />;
}

function CertificatesContent({ data }: { data: CertificatesPayload }) {
  const t = useT();
  const { ports, isDemo } = useApp();
  const [intent, setIntent] = useState<"issue" | "revoke">("issue");
  const [certificateId, setCertificateId] = useState(
    data.rows.find((row) => row.eligibility === "eligible")?.id ?? data.rows[0]?.id ?? "",
  );
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const submit = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.issueCertificate({
        certificateId, intent, reason, ...(!isDemo ? { tenantSlug: data.scope.slug } : {}),
      });
      setResult(response);
    } catch (error) {
      setResult({ status: "blocked", message: !isDemo && isPortError(error) ? error.message : "The certificate change could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Certificates"
        description="Eligibility, issuance and revocation. A PDF provider is not connected, so no document is generated."
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <div className={styles.metrics}>
        {Object.entries(data.counts).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(key.replaceAll("_", " "))}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <div className={styles.twoCol}>
        <TableCard title="Certificate records" description={data.policy} table={data.table}>
          <DataTable table={data.table} />
        </TableCard>
        <div className={styles.stack}>
          <Card title="Templates">
            <ul className={styles.list}>
              {data.templates.map((template) => (
                <li key={template.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{template.name}</span>
                    <span className={styles.listMeta}>
                      {template.issuer} · {template.validity}
                    </span>
                    <span className={styles.listMeta}>{template.criteria.join(" · ")}</span>
                  </div>
                  <Badge tone={template.tone}>{template.stateLabel}</Badge>
                </li>
              ))}
            </ul>
          </Card>
          <Card title="Issue or revoke" description={data.pdfDisabledReason}>
            <div className={styles.stack}>
              <Field label="Certificate record" htmlFor="certificate-row">
                <Select id="certificate-row" value={certificateId} onChange={(event) => setCertificateId(event.target.value)}>
                  {data.rows.map((row) => (
                    <option
                      key={row.id}
                      value={row.id}
                      disabled={intent === "issue" ? row.eligibility !== "eligible" : row.eligibility !== "issued"}
                    >
                      {row.learnerName} · {row.eligibilityLabel}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Action" htmlFor="certificate-intent">
                <Select id="certificate-intent" value={intent} onChange={(event) => setIntent(event.target.value as typeof intent)}>
                  <option value="issue">Issue</option>
                  <option value="revoke">Revoke</option>
                </Select>
              </Field>
              {intent === "revoke" ? (
                <Field label="Revocation reason" htmlFor="certificate-reason" required hint={data.revokeRequiresReason}>
                  <Textarea id="certificate-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
                </Field>
              ) : null}
              {data.issueDisabledReason ? <Alert tone="warning">{data.issueDisabledReason}</Alert> : null}
              <div className={styles.actions}>
                <Button variant="primary" onClick={submit} disabled={pending}>
                  {pending ? "Recording…" : intent === "issue" ? "Issue certificate" : "Revoke certificate"}
                </Button>
              </div>
            </div>
          </Card>
        </div>
      </div>
    </div>
  );
}

export function TeachOverviewScreen() {
  const { data, status, error, reload } = useScreenData("LR-14");
  if (status === "loading") return <Loading label="Loading teaching overview" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <TeachOverviewContent data={data} />;
}

function TeachOverviewContent({ data }: { data: TeachOverviewPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        title={data.greeting}
        description={`${data.scope.tenantName} · ${t(data.scope.branchLabel)} · ${t(data.period.label)}`}
      />
      <Metrics metrics={data.metrics} />
      <div className={styles.grid2}>
        {data.queues.map((queue) => (
          <Card
            key={queue.id}
            title={queue.title}
            action={
              queue.href && queue.actionLabel ? (
                <ButtonLink href={queue.href} variant="tertiary" size="sm">
                  {queue.actionLabel}
                </ButtonLink>
              ) : null
            }
          >
            {queue.items.length === 0 ? (
              <p className={styles.muted}>{t(queue.emptyText)}</p>
            ) : (
              <ul className={styles.list}>
                {queue.items.map((item) => (
                  <li key={item.id} className={styles.listItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>{t(item.title)}</span>
                      <span className={styles.listMeta}>
                        {t(item.meta)}
                        {item.due ? ` · ${t(item.due)}` : ""}
                      </span>
                    </div>
                    {item.href && item.actionLabel ? (
                      <ButtonLink href={item.href} size="sm" variant="tertiary">
                        {item.actionLabel}
                      </ButtonLink>
                    ) : (
                      <Badge tone={item.tone}>{item.due ?? "Open"}</Badge>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Card>
        ))}
      </div>
      <div className={styles.twoCol}>
        <TableCard title="Assigned courses" table={data.courseTable}>
          <DataTable table={data.courseTable} />
        </TableCard>
        <Card title="Upcoming sessions">
          <ul className={styles.list}>
            {data.upcoming.map((session) => (
              <li key={session.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{session.title}</span>
                  <span className={styles.listMeta}>
                    {session.startAt.replace("T", " ").slice(0, 16)} · {session.timezone}
                  </span>
                </div>
                <Badge tone={session.tone}>{session.statusLabel}</Badge>
              </li>
            ))}
          </ul>
        </Card>
      </div>
      {data.notes.length > 0 ? <p className={styles.muted}>{data.notes.map((note) => t(note)).join(" · ")}</p> : null}
    </div>
  );
}
