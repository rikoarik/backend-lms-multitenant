"use client";

import Link from "next/link";
import { useState } from "react";
import { useParams } from "next/navigation";
import {
  BookOpen,
  CalendarBlank,
  ChatCenteredText,
  CheckCircle,
  ClipboardText,
  GraduationCap,
  PaperPlaneRight,
  VideoCamera,
  X,
} from "@phosphor-icons/react/dist/ssr";
import { Badge, Button, ButtonLink, Progress, SegmentedProgress } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Chart } from "@/components/ui/feedback";
import { Checkbox, Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { isPortError } from "@/lib/api/errors";
import { useT } from "@/lib/i18n/provider";
import type {
  ChartVM,
  LearnerAssignmentPayload,
  LearnerAttemptPayload,
  LearnerCertificatesPayload,
  LearnerHomePayload,
  LearnerNotificationsPayload,
  LearnerOfferingPayload,
  LearnerProgressPayload,
  LearnerResultPayload,
  LearnerSchedulePayload,
  LearningMutationResult,
  LessonPlayerPayload,
  MyLearningPayload,
  VerificationPayload,
} from "@/lib/api/types";
import styles from "./learner.module.css";

function courseInitials(title: string): string {
  const words = title.trim().split(/\s+/).filter(Boolean);
  const [a = "", b = ""] = words;
  if (!a) return "DS";
  if (!b) return a.slice(0, 2).toUpperCase();
  return `${a.charAt(0)}${b.charAt(0)}`.toUpperCase();
}

function taskIcon(kind: string) {
  const lower = kind.toLowerCase();
  if (lower.includes("live")) return VideoCamera;
  if (lower.includes("assessment") || lower.includes("quiz")) return ClipboardText;
  return CalendarBlank;
}

function Loading({ label }: { label: string }) {
  return <LoadingState label={label} />;
}

function ScopeBar({ scope }: { scope: LearnerHomePayload["scope"] }) {
  const t = useT();
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Learner workspace scope")}>
      <span className={styles.scopeItem}>{scope.tenantName}</span>
      <span className={styles.scopeItem}>{t(scope.roleLabel)}</span>
      <span className={styles.scopeItem}>{t(scope.branchLabel)}</span>
      <Badge tone="info">{scope.lifecycle}</Badge>
      <Badge tone="neutral">{scope.timeZone}</Badge>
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

export function LearnerHomeScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("LE-01");
  if (status === "loading") return <Loading label={t("Loading learner home")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerHomeContent data={data} />;
}

interface AssistantMsg {
  id: string;
  role: "assistant" | "user";
  text: string;
}

function LearnerHomeContent({ data }: { data: LearnerHomePayload }) {
  const t = useT();
  const params = useParams<{ slug?: string }>();
  const slug = typeof params.slug === "string" ? params.slug : "nusantara";
  const [aiOpen, setAiOpen] = useState(true);
  const [taskFilter, setTaskFilter] = useState<"todo" | "all">("todo");
  const [promptInput, setPromptInput] = useState("");
  const [messages, setMessages] = useState<AssistantMsg[]>([
    {
      id: "welcome",
      role: "assistant",
      text: t("What can I help you focus on today?"),
    },
  ]);

  const totalWeekly = data.activity.values.reduce((acc, value) => acc + value, 0);
  const weeklyChart: ChartVM = {
    kind: "bar",
    title: t("This week"),
    description: `${t(data.activity.summary)} (${data.activity.timeZone})`,
    unit: t(data.activity.unit),
    summary: `${totalWeekly} ${t(data.activity.unit)}`,
    points: data.activity.labels.map((label, index) => ({
      label,
      value: data.activity.values[index] ?? 0,
    })),
    tableEquivalent: data.activity.labels.map((label, index) => ({
      label,
      value: String(data.activity.values[index] ?? 0),
    })),
  };

  const askAssistant = (question: string) => {
    const clean = question.trim();
    if (!clean) return;
    const firstResume = data.resumes[0];
    const reply =
      clean.toLowerCase().includes("7") || clean.toLowerCase().includes("summary") || clean.toLowerCase().includes("ringkas")
        ? t("Synthetic summary: {summary} Active courses: {count}.", {
            summary: t(data.activity.summary),
            count: data.courses.length,
          })
        : firstResume
          ? t("Suggested next step: resume {course} ({lesson}, {percent}% complete).", {
              course: t(firstResume.courseTitle),
              lesson: t(firstResume.nextLessonTitle),
              percent: firstResume.progressPercent,
            })
          : t("You have {count} courses in {tenant}.", {
              count: data.courses.length,
              tenant: data.scope.tenantName,
            });
    setMessages((prev) => [
      ...prev,
      { id: `u-${Date.now()}`, role: "user", text: clean },
      { id: `a-${Date.now() + 1}`, role: "assistant", text: reply },
    ]);
    setPromptInput("");
  };

  const visibleTasks = taskFilter === "todo" ? data.tasks.slice(0, 4) : data.tasks;

  return (
    <div className={aiOpen ? styles.uxeraLayout : styles.uxeraLayoutFull}>
      <div className={styles.uxeraMain}>
        <header className={styles.uxHeader}>
          <div className={styles.uxHeaderCopy}>
            <h1 className={styles.uxGreeting}>{t(data.greeting)}</h1>
            <p className={styles.uxSub}>
              {t(data.activity.summary)} · {data.scope.tenantName}
            </p>
          </div>
          {!aiOpen ? (
            <button type="button" className={styles.aiReopenBtn} onClick={() => setAiOpen(true)}>
              <ChatCenteredText size={16} weight="bold" aria-hidden="true" />
              <span>{t("AI Assistant")}</span>
            </button>
          ) : null}
        </header>

        {/* Active Courses (Uxera 2-column gradient cards) */}
        <section aria-labelledby="le-continue" className={styles.uxSection}>
          <div className={styles.uxSectionBar}>
            <h2 id="le-continue" className={styles.uxSectionTitle}>
              {t("Continue learning")}
            </h2>
            <Link href={`/t/${slug}/learn/courses`} className={styles.uxViewMore}>
              {t("View more")}
            </Link>
          </div>
          {data.resumes.length === 0 ? (
            <EmptyState title="No active course" description={data.empty.noEnrollment} />
          ) : (
            <div className={styles.activeCourseGrid}>
              {data.resumes.map((item, index) => (
                <article key={item.courseId} className={styles.activeCourseCard}>
                  <div className={styles.activeCourseTop}>
                    <span className={styles.courseIconBadge} aria-hidden="true">
                      {index % 2 === 0 ? <BookOpen size={16} weight="bold" /> : <GraduationCap size={16} weight="bold" />}
                    </span>
                    <span className={styles.courseCodePill}>{item.offeringTitle}</span>
                  </div>
                  <div className={styles.activeCourseCopy}>
                    <h3 className={styles.activeCourseTitle}>{t(item.courseTitle)}</h3>
                    <p className={styles.activeCourseNext}>
                      {t("Next:")} {t(item.nextLessonTitle)} · {item.lessonsDone}/{item.lessonsTotal} {t("lessons")}
                    </p>
                  </div>
                  <div className={styles.activeCourseFoot}>
                    <div className={styles.activeCourseBar}>
                      <Progress
                        label="Progress"
                        value={item.progressPercent}
                        max={100}
                        tone={index % 2 === 0 ? "accent" : "success"}
                      />
                    </div>
                    <ButtonLink href={item.href} size="sm" variant="tertiary">
                      Resume
                    </ButtonLink>
                  </div>
                </article>
              ))}
            </div>
          )}
        </section>

        {/* Middle Row: Course Activity Line Chart + To Do Lists */}
        <div className={styles.uxMiddleGrid}>
          <div className={styles.uxChartSlot}>
            <Chart chart={weeklyChart} />
          </div>

          <section aria-labelledby="le-tasks" className={styles.todoCard}>
            <div className={styles.todoHeader}>
              <h2 id="le-tasks" className={styles.uxSectionTitle}>
                {t("Tasks")}
              </h2>
              <div className={styles.todoTabs} role="group" aria-label={t("Task filter")}>
                <button
                  type="button"
                  className={taskFilter === "todo" ? styles.todoTabActive : styles.todoTab}
                  aria-pressed={taskFilter === "todo"}
                  onClick={() => setTaskFilter("todo")}
                >
                  {t("Todo")}
                </button>
                <button
                  type="button"
                  className={taskFilter === "all" ? styles.todoTabActive : styles.todoTab}
                  aria-pressed={taskFilter === "all"}
                  onClick={() => setTaskFilter("all")}
                >
                  {t("All")} ({data.tasks.length})
                </button>
              </div>
            </div>

            {visibleTasks.length === 0 ? (
              <p className={styles.muted}>{t(data.empty.noTasks)}</p>
            ) : (
              <ul className={styles.todoList}>
                {visibleTasks.map((task) => {
                  const Glyph = taskIcon(task.kindLabel);
                  return (
                    <li key={task.id} className={styles.todoItem}>
                      <span className={styles.todoIcon} aria-hidden="true">
                        <Glyph size={16} weight="bold" />
                      </span>
                      <div className={styles.todoBody}>
                        <span className={styles.todoTitle}>{t(task.title)}</span>
                        <span className={styles.todoMeta}>{t(task.detail)}</span>
                      </div>
                      <div className={styles.todoEnd}>
                        <span className={styles.todoDue}>{t(task.dueAt)}</span>
                        <Badge tone={task.tone}>{t(task.kindLabel)}</Badge>
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>
        </div>

        {/* Bottom Row: My Courses List Table with Uxera Segmented Progress */}
        <section aria-labelledby="le-courses" className={styles.coursesCard}>
          <div className={styles.uxSectionBar}>
            <h2 id="le-courses" className={styles.uxSectionTitle}>
              {t("My courses")}
            </h2>
            <span className={styles.muted}>{data.courses.length} {t("enrolled")}</span>
          </div>
          <div className={styles.coursesTableWrap} tabIndex={0} role="region" aria-label={t("My courses list")}>
            <table className={styles.coursesTable}>
              <thead>
                <tr>
                  <th scope="col">{t("Course")}</th>
                  <th scope="col">{t("Enrolled")}</th>
                  <th scope="col">{t("Progress")}</th>
                  <th scope="col">{t("Status")}</th>
                  <th scope="col" className={styles.alignEnd}>
                    {t("Action")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.courses.map((course) => (
                  <tr key={course.id}>
                    <td>
                      <div className={styles.courseCell}>
                        <span className={styles.courseMono} aria-hidden="true">
                          {courseInitials(course.title)}
                        </span>
                        <div className={styles.courseCellBody}>
                          <span className={styles.courseCellTitle}>{t(course.title)}</span>
                          <span className={styles.courseCellSub}>{course.offeringTitle}</span>
                        </div>
                      </div>
                    </td>
                    <td className={styles.courseDate}>{course.enrolledAt}</td>
                    <td>
                      <SegmentedProgress value={course.progressPercent} label={t("{title} progress", { title: t(course.title) })} />
                    </td>
                    <td>
                      <div className={styles.courseStatusCell}>
                        <Badge tone={course.tone}>{t(course.statusLabel)}</Badge>
                        {course.gradeLabel ? <span className={styles.courseGrade}>{course.gradeLabel}</span> : null}
                      </div>
                    </td>
                    <td className={styles.alignEnd}>
                      <Link href={course.href} className={styles.courseOpenLink}>
                        {t("Open")}
                      </Link>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <p className={styles.uxFootNote}>
          <CheckCircle size={14} weight="bold" aria-hidden="true" />
          <span>{t("Server-authoritative progress · Synthetic demo data")}</span>
        </p>
      </div>

      {/* Right Companion Rail: Uxera AI Assistant */}
      {aiOpen ? (
        <aside className={styles.aiRail} aria-label={t("DexSkill AI Assistant")}>
          <div className={styles.aiRailHeader}>
            <div className={styles.aiRailBrand}>
              <span className={styles.aiSparkleBadge} aria-hidden="true">
                <ChatCenteredText size={16} weight="bold" />
              </span>
              <span className={styles.aiRailTitle}>{t("DexSkill AI Assistant")}</span>
            </div>
            <button
              type="button"
              className={styles.aiCloseBtn}
              aria-label={t("Close AI assistant")}
              onClick={() => setAiOpen(false)}
            >
              <X size={16} weight="bold" aria-hidden="true" />
            </button>
          </div>

          <div className={styles.aiRailBody}>
            <span className={styles.aiDayPill}>{t("Today")}</span>

            <div className={styles.aiThread}>
              {messages.map((msg) => (
                <div
                  key={msg.id}
                  className={msg.role === "user" ? styles.aiBubbleUser : styles.aiBubbleBot}
                >
                  <p>{msg.text}</p>
                  {msg.id === "welcome" ? (
                    <div className={styles.aiQuickPrompts}>
                      <button
                        type="button"
                        className={styles.aiPromptBtn}
                        onClick={() => askAssistant(t("Recommend my next lesson"))}
                      >
                        {t("Recommend my next lesson")}
                      </button>
                      <button
                        type="button"
                        className={styles.aiPromptBtn}
                        onClick={() => askAssistant(t("Summarize my last 7 days"))}
                      >
                        {t("Summarize my last 7 days")}
                      </button>
                    </div>
                  ) : null}
                </div>
              ))}
            </div>
          </div>

          <form
            className={styles.aiComposer}
            onSubmit={(event) => {
              event.preventDefault();
              askAssistant(promptInput);
            }}
          >
            <input
              type="text"
              value={promptInput}
              onChange={(event) => setPromptInput(event.target.value)}
              placeholder={t("Ask anything…")}
              aria-label={t("Ask study assistant")}
              className={styles.aiInput}
            />
            <button type="submit" className={styles.aiSendBtn} aria-label={t("Send message")}>
              <PaperPlaneRight size={15} weight="bold" aria-hidden="true" />
            </button>
          </form>
        </aside>
      ) : null}
    </div>
  );
}

export function MyLearningScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("LE-02");
  if (status === "loading") return <Loading label={t("Loading my learning")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <MyLearningContent data={data} />;
}

function MyLearningContent({ data }: { data: MyLearningPayload }) {
  const t = useT();
  const [filter, setFilter] = useState("all");
  const enrolled = data.enrolled.filter((course) => filter === "all" || course.status === filter);
  return (
    <div className={styles.page}>
      <PageHeader eyebrow="My learning" title="Courses & discovery" description="Enrolled courses and eligible discovery. An invitation or prerequisite is stated, not bypassed." />
      <ScopeBar scope={data.scope} />
      <div className={styles.twoCol}>
        <Card title={t("Enrolled")} description={t("{count} courses in this filter.", { count: enrolled.length })}>
          <div className={styles.stack}>
            <Field label={t("Filter")} htmlFor="learning-filter">
              <Select id="learning-filter" value={filter} onChange={(event) => setFilter(event.target.value)}>
                {data.filters.states.map((option) => (
                  <option key={option.value} value={option.value}>
                    {t(option.label)}
                  </option>
                ))}
              </Select>
            </Field>
            {enrolled.length === 0 ? <p className={styles.muted}>{t("No enrolled courses in this filter.")}</p> : null}
            <ul className={styles.list}>
              {enrolled.map((course) => (
                <li key={course.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(course.title)}</span>
                    <span className={styles.listMeta}>
                      {course.offeringTitle} · {course.progressPercent}%
                    </span>
                    <span className={styles.listMeta}>{course.gradeLabel ? t(course.gradeLabel) : t(course.gradeNote)}</span>
                  </div>
                  <Badge tone={course.tone}>{t(course.statusLabel)}</Badge>
                  <ButtonLink href={course.href} size="sm" variant="tertiary">{t("Open course")}</ButtonLink>
                </li>
              ))}
            </ul>
          </div>
        </Card>
        <Card title={t("Eligible discovery")} description={t("Nothing here reserves a seat.")}>
          {data.discovery.length === 0 ? <p className={styles.muted}>{t("No eligible discovery in this workspace.")}</p> : null}
          <ul className={styles.list}>
            {data.discovery.map((course) => (
              <li key={course.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{t(course.title)}</span>
                  <span className={styles.listMeta}>{t(course.summary)}</span>
                  <span className={styles.listMeta}>
                    {t(course.visibilityLabel)} · {t(course.priceLabel)}
                    {course.prerequisite ? ` · ${t("prerequisite")}: ${t(course.prerequisite)}` : ""}
                  </span>
                  {course.disabledReason ? <span className={styles.listMeta}>{t(course.disabledReason)}</span> : null}
                </div>
                <div className={styles.tight}>
                  <Badge tone={course.tone}>{t(course.stateLabel)}</Badge>
                  <ButtonLink href={course.href} size="sm" variant="tertiary" disabledReason={course.disabledReason}>
                    {t(course.actionLabel)}
                  </ButtonLink>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </div>
  );
}

export function LearnerOfferingScreen() {
  const t = useT();
  const params = useParams<{ slug: string; offeringId: string }>();
  const { data, status, error, reload } = useScreenData("LE-03", { id: params.offeringId });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <Loading label={t("Loading offering")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerOfferingContent data={data} offeringId={params.offeringId} reload={reload} result={result} setResult={setResult} />;
}

function LearnerOfferingContent({ data, offeringId, reload, result, setResult }: {
  data: LearnerOfferingPayload; offeringId: string; reload: () => void;
  result: LearningMutationResult | null; setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const { isDemo } = useApp();
  const enroll = async (intent: "enroll" | "waitlist") => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.enrollInOffering({ offeringId, intent });
      setResult(response);
      if (response.status === "recorded" && !isDemo) reload();
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The enrollment request could not be recorded." });
    } finally {
      setPending(false);
    }
  };
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={t(data.course.visibilityLabel)}
        title={t(data.course.title)}
        description={t(data.course.summary)}
        actions={<ButtonLink href={`/t/${data.scope.slug}/learn/courses`} variant="secondary">{t("My learning")}</ButtonLink>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title={t("Offering details")}>
          <DefinitionList
            items={[
              { label: t("Instructor"), value: data.course.instructor },
              { label: t("Mode"), value: t(data.course.modeLabel) },
              { label: t("Schedule"), value: t(data.course.scheduleLabel) },
              { label: t("Duration"), value: t(data.course.durationLabel) },
              { label: t("Capacity"), value: `${data.course.enrolled} / ${data.course.capacity}` },
              { label: t("Access"), value: t(data.course.accessDuration) },
              { label: t("Price"), value: t(data.course.priceLabel) },
              { label: t("Refunds"), value: t(data.course.refundPolicy) },
            ]}
          />
          <ul className={styles.list}>
            {data.course.outcomes.map((outcome) => (
              <li key={outcome} className={styles.listMeta}>
                {t(outcome)}
              </li>
            ))}
          </ul>
        </Card>
        <Card title={t("Enrollment")} description={data.enroll.policy}>
          <div className={styles.stack}>
            <Badge tone={data.tone}>{t(data.stateLabel)}</Badge>
            <ul className={styles.list}>
              {data.enroll.requirements.map((requirement) => (
                <li key={requirement} className={styles.listMeta}>
                  {t(requirement)}
                </li>
              ))}
            </ul>
            {data.enroll.disabledReason ? <Alert tone="warning">{t(data.enroll.disabledReason)}</Alert> : null}
            <div className={styles.actions}>
              {data.state === "enrolled" && !isDemo ? (
                <ButtonLink href={`/t/${data.scope.slug}/learn/offerings/${encodeURIComponent(offeringId)}/lessons/start`} variant="primary">{t("Open course")}</ButtonLink>
              ) : <Button
                variant="primary"
                onClick={() => enroll(data.state === "full" || data.enroll.waitlistPosition !== null ? "waitlist" : "enroll")}
                disabled={pending || Boolean(data.enroll.disabledReason) || data.state === "enrolled" || data.enroll.waitlistPosition !== null}
              >
                {pending ? t("Submitting…") : data.state === "enrolled" ? t("Enrolled") : t(data.enroll.confirmLabel)}
              </Button>}
            </div>
            {data.enroll.waitlistPosition ? <p className={styles.muted}>{t("Waitlist position")}: {data.enroll.waitlistPosition}</p> : null}
          </div>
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

export function LessonPlayerScreen() {
  const t = useT();
  const params = useParams<{ slug: string; offeringId: string; lessonId: string }>();
  const { data, status, error, reload } = useScreenData("LE-04", { id: params.offeringId, secondId: params.lessonId });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <Loading label={t("Loading lesson")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LessonPlayerContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function LessonPlayerContent({ data, reload, result, setResult }: {
  data: LessonPlayerPayload; reload: () => void; result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const { isDemo } = useApp();
  const [offline, setOffline] = useState(false);
  const [pending, setPending] = useState(false);
  const currentLesson = data.outline.find((lesson) => lesson.id === data.lesson.id);
  const offeringHref = `/t/${data.scope.slug}/learn/offerings/${encodeURIComponent(data.offering.id)}`;
  const canComplete = currentLesson?.kind === "content" && data.lesson.blocks.length > 0 &&
    data.lesson.blocks.every((block) => block.kind === "heading" || block.kind === "paragraph");
  const complete = async () => {
    setPending(true);
    try {
      const response = await ports.actions.completeLesson({ offeringId: data.offering.id, lessonId: data.lesson.id });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "Lesson completion could not be saved." });
    } finally { setPending(false); }
  };
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={t(data.offering.courseTitle)}
        title={t(data.lesson.title)}
        description={`${data.offering.instructor} · ${t(data.offering.scheduleLabel)}`}
        actions={<ButtonLink href={`/t/${data.scope.slug}/learn`} variant="secondary">{t("Back to learning")}</ButtonLink>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.inline}>
        {isDemo ? <Checkbox id="simulate-offline" label={t("Simulate offline")} checked={offline} onChange={(event) => setOffline(event.target.checked)} /> : null}
        <Badge tone={data.progress.percent === 100 ? "success" : "info"}>{data.progress.label}</Badge>
      </div>
      {offline ? <Alert tone="warning" title={t("Offline")}>{data.offline.message}</Alert> : null}
      <div className={styles.twoCol}>
        <div className={styles.stack}>
          <Card title={t("Lesson content")}>
            {data.lesson.blocks.length === 0 ? <EmptyState title={t("No lesson content")} description={t("This lesson has no authorized blocks yet.")} /> : null}
            <ul className={styles.list}>
              {data.lesson.blocks.map((block) => (
                <li key={block.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>
                      {t(block.kindLabel)}: {t(block.title)}
                    </span>
                    {block.body ? <span className={`${styles.listMeta} ${styles.lessonText}`}>{isDemo ? t(block.body) : block.body}</span> : null}
                    <span className={styles.listMeta}>
                      {block.required ? t("Required") : t("Optional")} · {t(block.note)}
                    </span>
                    {block.captions ? <span className={styles.listMeta}>{t("Captions")}: {t(block.captions)}</span> : null}
                    {block.transcript ? <span className={styles.listMeta}>{t("Transcript")}: {t(block.transcript)}</span> : null}
                    {block.sourceStatusLabel ? <span className={styles.listMeta}>{t("Source")}: {t(block.sourceStatusLabel)}</span> : null}
                  </div>
                </li>
              ))}
            </ul>
          </Card>
          <Card title="AI study helper (shell)" description={data.ai.policy}>
            <div className={styles.stack}>
              <div className={styles.inline}>
                <Badge tone={data.ai.state === "available" ? "info" : "warning"}>{t(data.ai.contextLabel)}</Badge>
                <span className={styles.listMeta}>{t(data.ai.quotaLabel)}</span>
              </div>
              <span className={styles.sectionLabel}>{t("Authorized sources")}</span>
              <ul className={styles.list}>
                {data.ai.sources.map((source) => (
                  <li key={source.id} className={styles.listMeta}>
                    {t(source.label)} · {t(source.kind)}
                  </li>
                ))}
              </ul>
              {data.ai.restrictionReason ? <Alert tone="warning">{t(data.ai.restrictionReason)}</Alert> : null}
              <Alert tone="info" title="No message is sent">
                {t(
                  "This package implements the panel shell only. It does not call an AI provider, auto-send a prompt or fabricate an answer. Full flows belong to FE07.",
                )}
              </Alert>
            </div>
          </Card>
        </div>
        <div className={styles.stack}>
          <Card title={t("Outline")}>
            <ul className={styles.list}>
              {data.outline.map((lesson) => (
                <li key={lesson.id} className={styles.listItem} aria-current={lesson.id === data.lesson.id}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(lesson.title)}</span>
                    <span className={styles.listMeta}>
                      {t(lesson.kindLabel)} · {t(lesson.durationLabel)}
                    </span>
                  </div>
                  <Badge tone={lesson.tone}>{t(lesson.stateLabel)}</Badge>
                  {!isDemo ? (
                    <ButtonLink
                      href={`${offeringHref}/lessons/${encodeURIComponent(lesson.id)}`}
                      size="sm"
                      variant="tertiary"
                    >
                      {t("Open lesson")}
                    </ButtonLink>
                  ) : null}
                </li>
              ))}
            </ul>
          </Card>
          <Card title={t("Progress")}>
            <div className={styles.progressTrack}>
              <Progress value={data.progress.percent} label={data.progress.label} />
            </div>
            <p className={styles.muted}>
              {data.offline.lastSyncedAt ? `${t("Last synced")} ${data.offline.lastSyncedAt}.` : ""}{" "}
              {data.offline.pendingCompletion ? t("Completion is pending server confirmation.") : ""}
            </p>
            {!isDemo && canComplete ? (
              <Button onClick={() => void complete()} disabled={pending || currentLesson?.stateLabel === "Completed"}>
                {t("Mark lesson complete")}
              </Button>
            ) : null}
            {!isDemo && !canComplete ? (
              <p className={styles.muted}>{t("Lesson completion requires verified activity for this lesson.")}</p>
            ) : null}
          </Card>
          <Card title={t("Policies")}>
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
    </div>
  );
}

export function LearnerScheduleScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("LE-05");
  if (status === "loading") return <Loading label={t("Loading schedule")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerScheduleContent data={data} />;
}

function LearnerScheduleContent({ data }: { data: LearnerSchedulePayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={t("My learning")} title={t("Schedule")} description={data.timezoneNote} />
      <ScopeBar scope={data.scope} />
      {data.agenda.length === 0 ? <EmptyState title={t("Nothing scheduled")} description={t("No sessions or deadlines in this workspace.")} /> : null}
      <div className={styles.agenda}>
        {data.agenda.map((day) => (
          <div key={day.date} className={styles.agendaDay}>
            <span className={styles.dayLabel}>{t(day.label)}</span>
            <ul className={styles.list}>
              {day.events.map((event) => (
                <li key={event.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(event.title)}</span>
                    <span className={styles.listMeta}>
                      {event.timeLabel} · {t(event.typeLabel)} · {event.timezone}
                    </span>
                    {event.note ? <span className={styles.listMeta}>{t(event.note)}</span> : null}
                  </div>
                  <Badge tone={event.tone}>{t(event.statusLabel)}</Badge>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>
      <Card title={t("Policies")}>
        <ul className={styles.list}>
          {data.policies.map((policy) => (
            <li key={policy} className={styles.listMeta}>
              {t(policy)}
            </li>
          ))}
        </ul>
        <p className={styles.muted}>{data.notes.map((note) => t(note)).join(" ")}</p>
      </Card>
    </div>
  );
}

export function AttemptScreen() {
  const t = useT();
  const params = useParams<{ slug: string; assessmentId: string }>();
  const { data, status, error, reload } = useScreenData("LE-06", { id: params.assessmentId });
  if (status === "loading") return <Loading label={t("Loading assessment")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <AttemptContent data={data} reload={reload} />;
}

function AttemptContent({ data, reload }: { data: LearnerAttemptPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const { isDemo } = useApp();
  const [answers, setAnswers] = useState<Record<string, string[]>>(() => Object.fromEntries(
    data.questions.filter((q) => q.savedValues?.length).map((q) => [q.id, q.savedValues ?? []]),
  ));
  const [flagged, setFlagged] = useState<string[]>(() => data.questions.filter((q) => q.flagged).map((q) => q.id));
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const hasAnswer = (questionId: string) => (answers[questionId] ?? []).some((value) => value.trim() !== "");
  const review = isDemo ? data.review : data.state === "in_progress" ? {
    answered: data.questions.filter((question) => hasAnswer(question.id)).length,
    unanswered: data.questions.filter((question) => !hasAnswer(question.id)).length,
    flagged: flagged.length,
    items: data.questions.map((question) => ({
      id: question.id,
      label: `Question ${question.number}`,
      state: flagged.includes(question.id) ? "flagged" : hasAnswer(question.id) ? "answered" : "unanswered",
    })),
  } : null;
  const start = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.startAttempt({ assessmentId: data.assessment.id });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The attempt could not be started." });
    } finally {
      setPending(false);
    }
  };
  const attemptInput = () => ({
    assessmentId: data.assessment.id,
    ...(!isDemo ? { attemptId: data.attemptId, tenantSlug: data.scope.slug } : {}),
    answers: Object.entries(answers).map(([questionId, values]) => ({ questionId, values })),
    flagged,
  });
  const saveAnswers = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.saveAttempt(attemptInput());
      setResult(response);
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "Answers could not be saved." });
    } finally {
      setPending(false);
    }
  };
  const submit = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.submitAttempt(attemptInput());
      setResult(response);
      if (!isDemo && response.status === "recorded") reload();
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The attempt could not be submitted." });
    } finally {
      setPending(false);
    }
  };
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={data.assessment.courseTitle}
        title={data.assessment.title}
        description={data.assessment.instructions}
        actions={<Badge tone={data.tone}>{t(data.stateLabel)}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <Alert tone="warning" title={t("Server-authoritative timer")}>
        {t(data.timer.label)} · {t(data.timer.authoritativeNote)}
      </Alert>
      {data.reconnectNote ? <Alert tone="warning" title={t("Reconnecting")}>{t(data.reconnectNote)}</Alert> : null}
      {!isDemo && data.state === "in_progress" ? <Alert tone="warning">{t("Save your answers before reloading. Unsaved changes are lost.")}</Alert> : null}
      <div className={styles.twoCol}>
        <Card title={t("Questions")}>
          {data.questions.length === 0 ? <EmptyState title={t("No questions")} description={t("This attempt has no available questions.")} /> : null}
          <ol className={styles.list}>
            {data.questions.map((question) => (
              <li key={question.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>
                    {question.number}. {t(question.prompt)}
                  </span>
                  <span className={styles.listMeta}>
                    {t(question.typeLabel)} · {question.points} {t("points")}
                  </span>
                  {question.options.length === 0 ? (
                    <Field label={t("Your answer")} htmlFor={`${question.id}-text`}>
                      <Input
                        id={`${question.id}-text`}
                        disabled={!isDemo && data.state !== "in_progress"}
                        value={answers[question.id]?.[0] ?? ""}
                        onChange={(event) => setAnswers({ ...answers, [question.id]: event.target.value ? [event.target.value] : [] })}
                      />
                    </Field>
                  ) : (
                    <ul className={styles.optionList}>
                      {question.options.map((option) => (
                        <li key={option.value} className={styles.optionItem}>
                          <input
                            id={`${question.id}-${option.value}`}
                            type={(question.kind === "multiple_choice" || (!question.kind && question.typeLabel.toLowerCase().includes("multiple"))) ? "checkbox" : "radio"}
                            name={question.id}
                            disabled={!isDemo && data.state !== "in_progress"}
                            value={option.value}
                            checked={(answers[question.id] ?? []).includes(option.value)}
                            onChange={(event) => {
                              const multiple = question.kind === "multiple_choice" || (!question.kind && question.typeLabel.toLowerCase().includes("multiple"));
                              const previous = answers[question.id] ?? [];
                              const values = multiple ? (event.target.checked ? [...previous, option.value] : previous.filter((value) => value !== option.value)) : [option.value];
                              setAnswers({ ...answers, [question.id]: values });
                            }}
                          />
                          <label htmlFor={`${question.id}-${option.value}`}>{t(option.label)}</label>
                        </li>
                      ))}
                    </ul>
                  )}
                  <label className={styles.listMeta}>
                    <input
                      type="checkbox"
                      disabled={!isDemo && data.state !== "in_progress"}
                      checked={flagged.includes(question.id)}
                      onChange={(event) =>
                        setFlagged(event.target.checked ? [...flagged, question.id] : flagged.filter((id) => id !== question.id))
                      }
                    />{" "}
                    {t("Flag for review")}
                  </label>
                </div>
              </li>
            ))}
          </ol>
        </Card>
        <div className={styles.stack}>
          <Card title={t("Rules")}>
            <DefinitionList
              items={[
                { label: t("Questions"), value: `${data.assessment.questionCount}` },
                { label: t("Time limit"), value: t("{count} minutes", { count: data.assessment.timeLimitMinutes }) },
                { label: t("Attempts"), value: `${data.assessment.attemptsAllowed}` },
                { label: t("Allowed resources"), value: data.assessment.allowedResources.map((item) => t(item)).join(", ") },
                { label: t("AI"), value: t(data.assessment.aiRestriction) },
              ]}
            />
            <p className={styles.muted}>{t(data.assessment.serverTimeNote)}</p>
          </Card>
          <Card title={t("Submit review")}>
            {review ? (
              <ul className={styles.list}>
                <li className={styles.listMeta}>{t("Answered")}: {review.answered}</li>
                <li className={styles.listMeta}>{t("Unanswered")}: {review.unanswered}</li>
                <li className={styles.listMeta}>{t("Flagged")}: {review.flagged}</li>
                {review.items.map((item) => (
                  <li key={item.id} className={styles.listMeta}>
                    {t(item.label)}: {t(item.state)}
                  </li>
                ))}
              </ul>
            ) : (
              <p className={styles.muted}>
                {isDemo ? `${t("Autosaved")} ${data.autosavedAt ?? t("not yet")}. ` : ""}{t(data.submitPolicy)}
              </p>
            )}
            <div className={styles.actions}>
              {!isDemo && data.state === "not_started" ? <Button variant="primary" onClick={start} disabled={pending}>{t("Start attempt")}</Button> : null}
              {!isDemo && data.state === "in_progress" ? <Button variant="tertiary" onClick={saveAnswers} disabled={pending}>{t("Save answers")}</Button> : null}
              {isDemo || data.state === "in_progress" ? <Button variant="primary" onClick={submit} disabled={pending || data.state === "expired" || data.state === "submitted" }>
                {pending ? t("Submitting…") : t("Submit attempt")}
              </Button> : null}
              {!isDemo && data.state === "submitted" ? <ButtonLink href={`/t/${data.scope.slug}/learn/assessments/${encodeURIComponent(data.assessment.id)}/results`} variant="tertiary">{t("View result")}</ButtonLink> : null}
            </div>
          </Card>
        </div>
      </div>
    </div>
  );
}

export function LearnerResultScreen() {
  const t = useT();
  const params = useParams<{ slug: string; assessmentId: string }>();
  const { data, status, error, reload } = useScreenData("LE-07", { id: params.assessmentId });
  if (status === "loading") return <Loading label={t("Loading result")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerResultContent data={data} />;
}

function LearnerResultContent({ data }: { data: LearnerResultPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={data.assessment.courseTitle}
        title={t("{title} result", { title: data.assessment.title })}
        description={data.releasePolicy}
        actions={<Badge tone={data.tone}>{t(data.stateLabel)}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <Card title={t("Result")}>
        <p className={styles.listTitle}>{data.scoreLabel ? t(data.scoreLabel) : t(data.scoreNote)}</p>
        {data.scoreLabel ? <p className={styles.muted}>{t(data.scoreNote)}</p> : null}
      </Card>
      <Card title={t("Per-question feedback")}>
        {data.questions.length === 0 ? (
          <EmptyState title={t("Feedback is not released")} description={data.scoreNote} />
        ) : (
          <ul className={styles.list}>
            {data.questions.map((question) => (
              <li key={question.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{t(question.prompt)}</span>
                  <span className={styles.listMeta}>{t("Your answer")}: {t(question.answer)}</span>
                  {question.correctAnswer ? <span className={styles.answer}>{t("Expected")}: {t(question.correctAnswer)}</span> : null}
                  <span className={styles.listMeta}>
                    {question.awarded ?? "—"} / {question.points} · {t(question.feedback)}
                  </span>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Card title={t("Attempt history")}>
        <ul className={styles.timeline}>
          {data.history.map((entry) => (
            <li key={entry.attempt} className={styles.timelineItem}>
              <span className={styles.listTitle}>{t("Attempt")} {entry.attempt}</span>
              <span className={styles.listMeta}>
                {entry.submittedAt} · {entry.scoreLabel ? t(entry.scoreLabel) : t("Score withheld")} · {t(entry.stateLabel)}
              </span>
            </li>
          ))}
        </ul>
      </Card>
    </div>
  );
}

export function LearnerAssignmentScreen() {
  const t = useT();
  const params = useParams<{ slug: string; assignmentId: string }>();
  const { data, status, error, reload } = useScreenData("LE-08", { id: params.assignmentId });
  if (status === "loading") return <Loading label={t("Loading assignment")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerAssignmentContent data={data} />;
}

function LearnerAssignmentContent({ data }: { data: LearnerAssignmentPayload }) {
  const t = useT();
  const ports = usePorts();
  const [text, setText] = useState(data.submissionText);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const save = async () => {
    setPending(true);
    setResult(null);
    try {
      setResult(await ports.actions.saveLearnerAssignment({ assignmentId: data.assignment.id, text }));
    } catch (error) {
      setResult({
        status: "blocked",
        message: isPortError(error) ? error.message : "The draft could not be saved.",
      });
    } finally {
      setPending(false);
    }
  };
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={data.assignment.courseTitle}
        title={data.assignment.title}
        description={data.assignment.prompt}
        actions={<Badge tone={data.tone}>{t(data.stateLabel)}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title={t("Your response")}>
          <div className={styles.stack}>
            <Field label={t("Reflection")} htmlFor="assignment-text" required hint={t("At least 20 characters.")}>
              <Textarea id="assignment-text" value={text} onChange={(event) => setText(event.target.value)} rows={8} />
            </Field>
            <Alert tone="warning" title={t("Upload unavailable")}>
              {t(data.upload.disabledReason)} {t("Accepted")}: {data.upload.acceptedTypes}; {t("maximum")} {data.upload.maxSizeLabel}.
            </Alert>
            <div className={styles.actions}>
              <Button variant="primary" onClick={save} disabled={pending}>
                {pending ? t("Saving…") : t("Save draft")}
              </Button>
            </div>
          </div>
        </Card>
        <div className={styles.stack}>
          <Card title={t("Deadline and rubric")}>
            <DefinitionList items={[{ label: t("Deadline"), value: `${data.assignment.deadline} · ${data.assignment.timezone}` }]} />
            {data.assignment.rubric.length === 0 ? <p className={styles.muted}>{t("No rubric is attached to this assignment.")}</p> : null}
            <ul className={styles.list}>
              {data.assignment.rubric.map((row) => (
                <li key={row.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>
                      {t(row.criterion)} · {row.weight}
                    </span>
                    <span className={styles.listMeta}>
                      {row.levels.map((level) => `${t(level.label)}: ${t(level.descriptor)}`).join(" · ")}
                    </span>
                  </div>
                </li>
              ))}
            </ul>
          </Card>
          {data.assignment.feedback || data.assignment.gradeLabel ? (
            <Card title={t("Feedback")}>
              {data.assignment.gradeLabel ? (
                <p className={styles.muted}>
                  {t("Grade")}: {t(data.assignment.gradeLabel)}
                </p>
              ) : null}
              {data.assignment.feedback ? <p className={styles.muted}>{t(data.assignment.feedback)}</p> : null}
            </Card>
          ) : null}
          <Card title={t("History")}>
            <ul className={styles.timeline}>
              {data.history.map((entry) => (
                <li key={`${entry.at}-${entry.action}`} className={styles.timelineItem}>
                  <span className={styles.listTitle}>{t(entry.action)}</span>
                  <span className={styles.listMeta}>
                    {entry.at} · {t(entry.note)}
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

export function LearnerProgressScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("LE-09");
  if (status === "loading") return <Loading label={t("Loading progress")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerProgressContent data={data} />;
}

function LearnerProgressContent({ data }: { data: LearnerProgressPayload }) {
  const t = useT();
  const { isDemo } = useApp();
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={t("My learning")} title={t("Progress")} description={t("Completion and published grades only. A withheld grade is not shown as zero.")} />
      <ScopeBar scope={data.scope} />
      <div className={styles.metrics}>
        {Object.entries(data.summary).filter(([key]) => isDemo || key !== "certificates").map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(!isDemo && key === "completed" ? "Courses with all lessons complete" : key)}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <Card title={t("By course")}>
        {data.courses.length === 0 ? <EmptyState title={t("No progress yet")} description={data.emptyNote} /> : null}
        <ul className={styles.list}>
          {data.courses.map((course) => (
            <li key={course.id} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listTitle}>{t(course.title)}</span>
                <span className={styles.listMeta}>
                  {course.completedLessons} {t("of")} {course.totalLessons} {t("lessons")} · {course.progressPercent}%
                </span>
                <span className={styles.listMeta}>
                  {course.gradeLabel ? t(course.gradeLabel) : t(course.gradeNote)} · {t("Certificate")}: {t(course.certificateLabel)}
                </span>
              </div>
              <Badge tone={course.tone}>{t(course.statusLabel)}</Badge>
            </li>
          ))}
        </ul>
      </Card>
    </div>
  );
}

export function LearnerCertificatesScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("LE-10");
  if (status === "loading") return <Loading label={t("Loading certificates")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerCertificatesContent data={data} />;
}

function LearnerCertificatesContent({ data }: { data: LearnerCertificatesPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={t("My learning")} title={t("Certificates")} description={data.policy} />
      <ScopeBar scope={data.scope} />
      {data.certificates.length === 0 ? <EmptyState title={t("No certificates")} description={t("Complete a course to become eligible.")} /> : null}
      <ul className={styles.list}>
        {data.certificates.map((certificate) => (
          <li key={certificate.id} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listTitle}>{t(certificate.courseTitle)}</span>
              <span className={styles.listMeta}>
                {certificate.issuedAt ? `${t("Issued")} ${certificate.issuedAt}` : t("Not issued")}
                {certificate.verificationToken ? ` · ${t("token")} ${certificate.verificationToken}` : ""}
              </span>
              {certificate.revokedReason ? <span className={styles.listMeta}>{t("Revoked")}: {t(certificate.revokedReason)}</span> : null}
              <span className={styles.listMeta}>{t(certificate.downloadDisabledReason)}</span>
            </div>
            <Badge tone={certificate.tone}>{t(certificate.stateLabel)}</Badge>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function LearnerNotificationsScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("LE-11");
  if (status === "loading") return <Loading label={t("Loading notifications")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <LearnerNotificationsContent data={data} />;
}

function LearnerNotificationsContent({ data }: { data: LearnerNotificationsPayload }) {
  const t = useT();
  const ports = usePorts();
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [preferences, setPreferences] = useState(data.preferences);
  const [notifications, setNotifications] = useState(data.notifications);
  const [pending, setPending] = useState(false);
  const markRead = async (id: string) => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.markNotificationRead({ id });
      setResult(response);
      if (response.status === "recorded") {
        setNotifications((current) => current.map((notification) => notification.id === id ? { ...notification, read: true } : notification));
      }
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The notification could not be marked read." });
    } finally {
      setPending(false);
    }
  };
  const save = async (id: string) => {
    const current = preferences.find((preference) => preference.id === id);
    if (!current) return;
    setResult(null);
    setPending(true);
    try {
      const response = await ports.actions.updateNotificationPreference({ id, email: current.email, inApp: !current.inApp });
      setResult(response);
      if (response.status === "saved") {
        setPreferences(preferences.map((preference) => (preference.id === id ? { ...preference, inApp: !preference.inApp } : preference)));
      }
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The preference could not be saved." });
    } finally {
      setPending(false);
    }
  };
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={t("My learning")} title={t("Notifications")} description={data.policy} />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title={t("Inbox")}>
          {notifications.length === 0 ? (
            <p className={styles.muted}>{t(data.emptyNote)}</p>
          ) : (
            <ul className={styles.list}>
              {notifications.map((notification) => (
                <li key={notification.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(notification.title)}</span>
                    <span className={styles.listMeta}>{t(notification.body)}</span>
                    <span className={styles.listMeta}>
                      {notification.at} · {t(notification.categoryLabel)}
                    </span>
                  </div>
                  <div className={styles.tight}>
                    <Badge tone={notification.read ? "neutral" : "info"}>{notification.read ? t("Read") : t("Unread")}</Badge>
                    {!notification.read ? <Button size="sm" variant="tertiary" disabled={pending} onClick={() => markRead(notification.id)}>{t("Mark as read")}</Button> : null}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <div className={styles.stack}>
          <Card title={t("Preferences")}>
            <ul className={styles.list}>
              {preferences.map((preference) => (
                <li key={preference.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(preference.label)}</span>
                    <span className={styles.listMeta}>
                      {t("Email")}: {preference.email ? t("on") : t("off")} · {t("In-app")}: {preference.inApp ? t("on") : t("off")}
                      {preference.locked ? ` · ${t("Mandatory")}` : ""}
                    </span>
                    {preference.note ? <span className={styles.listMeta}>{t(preference.note)}</span> : null}
                  </div>
                  <Button
                    size="sm"
                    variant="tertiary"
                    onClick={() => save(preference.id)}
                    disabled={preference.locked || pending}
                  >
                    {t("Toggle in-app")}
                  </Button>
                </li>
              ))}
            </ul>
          </Card>
          <Card title={t("Quiet hours")}>
            <p className={styles.muted}>
              {data.quietHours.from}–{data.quietHours.to} · {data.quietHours.timeZone}
            </p>
            <p className={styles.muted}>{t(data.quietHours.note)}</p>
          </Card>
        </div>
      </div>
    </div>
  );
}

export function VerificationScreen() {
  const t = useT();
  const params = useParams<{ token: string }>();
  const { data, status, error, reload } = useScreenData("LE-12", { id: params.token });
  if (status === "loading") return <Loading label={t("Verifying certificate")} />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <VerificationContent data={data} />;
}

function VerificationContent({ data }: { data: VerificationPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={t("Public verification")} title={t("Certificate verification")} description={data.message} />
      <div className={styles.inline}>
        <Badge tone={data.tone}>{t(data.stateLabel)}</Badge>
        <span className={styles.listMeta}>{t("Token")} {data.tokenLabel}</span>
      </div>
      <Card title={t("Certificate")}>
        <DefinitionList
          items={[
            { label: t("Holder"), value: data.holderName ?? t("Not disclosed") },
            { label: t("Course"), value: data.courseTitle ?? t("Not disclosed") },
            { label: t("Issued"), value: data.issuedAt ?? t("Not disclosed") },
            { label: t("Status"), value: data.statusLabel ? t(data.statusLabel) : t(data.stateLabel) },
            { label: t("Issuer"), value: data.issuer ?? t("Not disclosed") },
          ]}
        />
      </Card>
      <Alert tone="info" title={t("Privacy")}>
        {t(data.privacyNote)}
      </Alert>
    </div>
  );
}
