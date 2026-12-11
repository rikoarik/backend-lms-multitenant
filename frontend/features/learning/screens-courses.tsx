"use client";

import { Suspense, useEffect, useState } from "react";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Checkbox, Field, Input, Select, Textarea } from "@/components/ui/forms";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { isPortError } from "@/lib/api/errors";
import { useT } from "@/lib/i18n/provider";
import type {
  BuilderPayload,
  CourseCatalogPayload,
  CourseVersionsPayload,
  CourseVisibility,
  EnrollmentsPayload,
  OfferingAccess,
  LearningMutationResult,
  OfferingsPayload,
} from "@/lib/api/types";
import { Checklist, NoticeList, ResultAlert, ScopeBar, ScopeNotice, TableCard } from "./shared";
import styles from "./learning.module.css";

function Loading({ label }: { label: string }) {
  return <LoadingState label={label} />;
}

export function CoursesScreen() {
  return (
    <Suspense fallback={<Loading label="Loading course catalogue" />}>
      <CoursesScreenInner />
    </Suspense>
  );
}

function CoursesScreenInner() {
  const params = useSearchParams();
  const selectedId = params.get("id") ?? undefined;
  const { data, status, error, reload } = useScreenData("LR-01", { id: selectedId });
  if (status === "loading") return <Loading label="Loading course catalogue" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <CoursesContent data={data} />;
}

function CoursesContent({ data }: { data: CourseCatalogPayload }) {
  const t = useT();
  const { isDemo } = useApp();
  const ports = usePorts();
  const router = useRouter();
  const [creating, setCreating] = useState(false);
  const [pending, setPending] = useState(false);
  const [title, setTitle] = useState("");
  const [objective, setObjective] = useState("");
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const create = async () => {
    if (pending) return;
    setPending(true);
    setResult(null);
    let navigating = false;
    try {
      const response = await ports.actions.saveCourseDraft({ courseId: "", title, objective, autosave: false });
      if (response.status === "saved" && response.requestId) {
        navigating = true;
        router.push(`/t/${data.scope.slug}/learning/courses/${encodeURIComponent(response.requestId)}/builder`);
      } else if (response.status === "saved") {
        setResult({ status: "blocked", message: "The course was created, but its identifier was not returned. Refresh the catalogue before trying again." });
      } else {
        setResult(response);
      }
    } catch {
      setResult({ status: "blocked", message: "Course creation could not be confirmed. Check the catalogue before trying again." });
    } finally {
      if (!navigating) setPending(false);
    }
  };
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Courses"
        description="Author, version and publish learning content. Previews never expose unpublished changes to learners."
        actions={
          <Button onClick={() => { setResult(null); setCreating(true); }} disabledReason={data.createDisabledReason ?? (isDemo ? "Course creation needs the Go API in this release." : undefined)}>
            New course
          </Button>
        }
      />
      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />
      <NoticeList notices={data.notices} />
      <div className={styles.twoCol}>
        <TableCard title="Course catalogue" description={t("{count} courses in this scope.", { count: data.courses.length })} table={data.table}>
          <DataTable table={data.table} />
        </TableCard>
        <Card title="Selected course" description={data.selected ? data.selected.title : "No course selected"}>
          {data.selected ? (
            <div className={styles.stack}>
              <div className={styles.inline}>
                <Badge tone={data.selected.tone}>{data.selected.statusLabel}</Badge>
                <Badge tone="neutral">{data.selected.visibilityLabel}</Badge>
                <Badge tone="info">{data.selected.branchLabel}</Badge>
              </div>
              <DefinitionList
                items={[
                  { label: "Objective", value: data.selected.objective },
                  { label: "Owner", value: data.selected.owner },
                  { label: "Prerequisite", value: data.selected.prerequisite },
                  { label: "Completion rule", value: data.selected.completionRule },
                  { label: "Published version", value: data.selected.publishedVersion ? `v${data.selected.publishedVersion}` : "Not published" },
                  { label: "Draft version", value: data.selected.draftVersion ? `v${data.selected.draftVersion}` : "None" },
                  { label: "Last saved", value: data.selected.lastSavedAt },
                ]}
              />
              <Checklist items={data.selected.validation} title="Publish validation" />
              <div className={styles.actions}>
                <ButtonLink href={`/t/${data.scope.slug}/learning/courses/${data.selected.id}/builder`} variant="primary">
                  Open builder
                </ButtonLink>
                <ButtonLink href={`/t/${data.scope.slug}/learning/courses/${data.selected.id}/versions`} variant="tertiary">
                  Versions
                </ButtonLink>
              </div>
            </div>
          ) : (
            <p className={styles.muted}>{t("Select a course from the catalogue to inspect its safe metadata.")}</p>
          )}
        </Card>
      </div>
      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
      <ConfirmDialog open={creating} title="New course" confirmLabel="Create course" pending={pending}
        onCancel={() => { if (!pending) setCreating(false); }} onConfirm={() => void create()}>
        <div className={styles.stack}>
          <ResultAlert result={result} onDismiss={() => setResult(null)} />
          <Field label="Course title" htmlFor="new-course-title" required>
            <Input id="new-course-title" value={title} onChange={(event) => setTitle(event.target.value)} disabled={pending} />
          </Field>
          <Field label="Learning objective" htmlFor="new-course-objective">
            <Textarea id="new-course-objective" value={objective} onChange={(event) => setObjective(event.target.value)} disabled={pending} rows={3} />
          </Field>
        </div>
      </ConfirmDialog>
    </div>
  );
}

export function BuilderScreen() {
  const params = useParams<{ slug: string; courseId: string }>();
  const { data, status, error, reload } = useScreenData("LR-02", { id: params.courseId });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <Loading label="Loading course builder" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <BuilderContent key={data.course.id} data={data} reload={reload} result={result} setResult={setResult} />;
}

function BuilderContent({ data, reload, result, setResult }: {
  data: BuilderPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const router = useRouter();
  const [title, setTitle] = useState(data.course.title);
  const [objective, setObjective] = useState(data.course.objective);
  const [saved, setSaved] = useState({ title: data.course.title, objective: data.course.objective });
  const [autosave, setAutosave] = useState(true);
  const [visibility, setVisibility] = useState(data.course.visibility);
  const [sectionId, setSectionId] = useState(data.sections[0]?.id ?? "");
  const [sectionTitle, setSectionTitle] = useState("");
  const [lessonTitle, setLessonTitle] = useState("");
  const [lessonBody, setLessonBody] = useState("");
  const [pending, setPending] = useState(false);
  const [exitOpen, setExitOpen] = useState(false);
  const { revision, locked, lockedReason } = data.draft;
  const editing = pending || locked;
  const hasLesson = Boolean(sectionTitle || lessonTitle || lessonBody);
  const dirty = title !== saved.title || objective !== saved.objective || visibility !== data.course.visibility || hasLesson;

  useEffect(() => {
    if (!dirty) return;
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", handler);
    return () => window.removeEventListener("beforeunload", handler);
  }, [dirty]);

  const save = async () => {
    if (editing) return;
    if (hasLesson && ((!sectionId && !sectionTitle.trim()) || !lessonTitle.trim() || !lessonBody.trim())) {
      setResult({ status: "validation_error", message: "Choose a section or give it a title, then enter the lesson title and text.", fields: [] });
      return;
    }
    const outlineEdit = revision !== undefined && (visibility !== data.course.visibility || hasLesson) ? {
      expectedDraftRevision: revision,
      visibility,
      textLesson: hasLesson ? { sectionId: sectionId || undefined, sectionTitle, title: lessonTitle, body: lessonBody } : undefined,
    } : undefined;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.saveCourseDraft({
        courseId: data.course.id,
        title,
        objective,
        baseVersionId: data.draft.baseVersionId ?? undefined,
        autosave,
        outlineEdit,
      });
      setResult(response);
      if (response.status === "saved") {
        if (revision !== undefined) reload();
        else setSaved({ title, objective });
      }
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The draft could not be saved." });
    } finally {
      setPending(false);
    }
  };

  const leave = () => {
    if (dirty) {
      setExitOpen(true);
      return;
    }
    router.push(`/t/${data.scope.slug}/learning/courses`);
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Course builder"
        title={saved.title}
        description={saved.objective}
        actions={
          <div className={styles.actions}>
            <Button variant="tertiary" onClick={leave}>
              Back to courses
            </Button>
            {revision !== undefined && (dirty || pending) ? (
              <Button variant="secondary" disabled disabledReason="Save your draft changes before opening versions.">Versions</Button>
            ) : (
              <ButtonLink href={`/t/${data.scope.slug}/learning/courses/${data.course.id}/versions`} variant="secondary">
                Versions
              </ButtonLink>
            )}
            <Button variant="primary" onClick={save} disabled={editing} disabledReason={locked ? lockedReason : undefined}>
              {pending ? "Saving…" : "Save draft"}
            </Button>
          </div>
        }
      />
      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      {data.draft.locked ? (
        <Alert tone="warning" title="Editing locked">
          {data.draft.lockedReason}
        </Alert>
      ) : null}
      <NoticeList notices={data.notices} />
      <div className={styles.twoCol}>
        <div className={styles.stack}>
          <Card title="Outline" description="Sections and lessons in this draft. A quiz lesson never reveals its answer key here.">
            <div className={styles.stack}>
              {data.sections.length === 0 && <p className={styles.muted}>{t("No lessons in this draft yet.")}</p>}
              {data.sections.map((section) => (
                <div key={section.id} className={styles.tight}>
                  <span className={styles.sectionLabel}>{section.title}</span>
                  <ul className={styles.list}>
                    {section.lessons.map((lesson) => (
                      <li key={lesson.id} className={styles.listItem}>
                        <div className={styles.listBody}>
                          <span className={styles.listTitle}>{t(lesson.title)}</span>
                          <span className={styles.listMeta}>
                            {t(lesson.kindLabel)} · {t(lesson.durationLabel)} · {t("{count} blocks", { count: lesson.blocksCount })}
                          </span>
                        </div>
                        <Badge tone={lesson.tone}>{lesson.stateLabel}</Badge>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </Card>
          {revision !== undefined && !locked ? (
            <Card title="Add a text lesson" description="Save the draft to add this lesson to the outline.">
              <div className={styles.stack}>
                {data.sections.length > 0 ? (
                  <Field label="Lesson section" htmlFor="builder-section">
                    <Select id="builder-section" value={sectionId} disabled={editing} onChange={(event) => {
                      setSectionId(event.target.value);
                      setSectionTitle("");
                    }}>
                      {data.sections.map((section) => <option key={section.id} value={section.id}>{section.title}</option>)}
                      <option value="">{t("New section")}</option>
                    </Select>
                  </Field>
                ) : null}
                {!sectionId ? (
                  <Field label="Section title" htmlFor="builder-section-title" required>
                    <Input id="builder-section-title" value={sectionTitle} maxLength={200} disabled={editing} onChange={(event) => setSectionTitle(event.target.value)} />
                  </Field>
                ) : null}
                <Field label="Lesson title" htmlFor="builder-lesson-title" required>
                  <Input id="builder-lesson-title" value={lessonTitle} maxLength={200} disabled={editing} onChange={(event) => setLessonTitle(event.target.value)} />
                </Field>
                <Field label="Lesson text" htmlFor="builder-lesson-text" required>
                  <Textarea id="builder-lesson-text" value={lessonBody} maxLength={20000} rows={5} disabled={editing} onChange={(event) => setLessonBody(event.target.value)} />
                </Field>
              </div>
            </Card>
          ) : null}
          {data.lesson || revision === undefined ? (
            <Card title={data.lesson ? data.lesson.title : "Lesson detail"} description={data.lesson?.note}>
              {data.lesson ? (
                <ul className={styles.list}>
                  {data.lesson.blocks.map((block) => (
                    <li key={block.id} className={styles.listItem}>
                      <div className={styles.listBody}>
                        <span className={styles.listTitle}>
                          {t(block.kindLabel)}: {t(block.title)}
                        </span>
                        {block.body ? <span className={`${styles.listMeta} ${styles.lessonText}`}>{revision === undefined ? t(block.body) : block.body}</span> : null}
                        <span className={styles.listMeta}>
                          {block.required ? t("Required") : t("Optional")} · {t(block.note)}
                        </span>
                        {block.captions ? <span className={styles.listMeta}>{t("Captions")}: {t(block.captions)}</span> : null}
                        {block.sourceStatusLabel ? <span className={styles.listMeta}>{t("Source")}: {t(block.sourceStatusLabel)}</span> : null}
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className={styles.muted}>{t("Select a lesson to inspect its blocks.")}</p>
              )}
            </Card>
          ) : null}
        </div>
        <div className={styles.stack}>
          <Card title="Draft settings">
            <div className={styles.stack}>
              <div className={styles.formGrid}>
                <Field label="Course title" htmlFor="builder-title" required>
                  <Input id="builder-title" value={title} onChange={(event) => setTitle(event.target.value)} disabled={editing} />
                </Field>
                <Field label="Base version" htmlFor="builder-base">
                  <Input id="builder-base" value={data.draft.baseVersion ? `v${data.draft.baseVersion}` : t("New draft")} readOnly />
                </Field>
                <div className={styles.formGridWide}>
                  <Field label="Learning objective" htmlFor="builder-objective" required>
                    <Textarea
                      id="builder-objective"
                      value={objective}
                      onChange={(event) => setObjective(event.target.value)}
                      disabled={editing}
                      rows={3}
                    />
                  </Field>
                </div>
                {revision !== undefined ? (
                  <div className={styles.formGridWide}>
                    <Field label="Course visibility" htmlFor="builder-visibility" hint="Publish a version to apply this visibility. Offering access is set separately.">
                      <Select id="builder-visibility" value={visibility} disabled={editing} onChange={(event) => setVisibility(event.target.value as CourseVisibility)}>
                        <option value="private">{t("Private")}</option>
                        <option value="tenant">{t("Workspace members")}</option>
                        {data.course.visibility === "public" ? <option value="public">{t("Public")}</option> : null}
                      </Select>
                    </Field>
                  </div>
                ) : null}
              </div>
              <Checkbox
                id="builder-autosave"
                label="Autosave draft in this session"
                description={data.draft.autosaveNote}
                disabled={editing}
                checked={autosave}
                onChange={(event) => setAutosave(event.target.checked)}
              />
              <p className={styles.muted}>{t(data.preview.note)}</p>
            </div>
          </Card>
          <Card title="Validation">
            <Checklist items={data.validation} title="Before publishing" />
          </Card>
        </div>
      </div>
      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
      <ConfirmDialog
        open={exitOpen}
        title="Discard unsaved changes?"
        confirmLabel="Discard and leave"
        destructive
        onConfirm={() => {
          setExitOpen(false);
          router.push(`/t/${data.scope.slug}/learning/courses`);
        }}
        onCancel={() => setExitOpen(false)}
      >
        {t("Leaving now discards the changes you have not saved.")}
      </ConfirmDialog>
    </div>
  );
}

export function VersionsScreen() {
  const params = useParams<{ slug: string; courseId: string }>();
  const { data, status, error, reload } = useScreenData("LR-03", { id: params.courseId });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <Loading label="Loading course versions" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <VersionsContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function VersionsContent({ data, reload, result, setResult }: {
  data: CourseVersionsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const { isDemo } = useApp();
  const [versionId, setVersionId] = useState(data.versions.find((version) => !version.immutable)?.id ?? "");
  const [reason, setReason] = useState("");
  const [confirm, setConfirm] = useState(false);
  const [pending, setPending] = useState(false);

  const publish = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.publishCourseVersion({ courseId: data.course.id, versionId, reason, confirm });
      setResult(response);
      if (response.status === "published") reload();
    } catch {
      setResult({ status: "blocked", message: "The publish request could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Course versions"
        title={data.course.title}
        description="Published versions are immutable. Existing offerings keep the version pinned when they started."
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <div className={styles.twoCol}>
        <Card title="Version history">
          <ul className={styles.list}>
            {data.versions.map((version) => (
              <li key={version.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>
                    {version.versionLabel} · {t(version.statusLabel)}
                  </span>
                  <span className={styles.listMeta}>
                    {version.author} · {version.publishedAt ?? t("Not published")}
                  </span>
                  <span className={styles.listMeta}>{version.changeSummary.map((item) => t(item)).join(" · ")}</span>
                </div>
                <Badge tone={version.tone}>{version.immutable ? "Immutable" : "Editable"}</Badge>
              </li>
            ))}
          </ul>
        </Card>
        <div className={styles.stack}>
          <Card title="Publish a version">
            <div className={styles.stack}>
              <Field label="Version" htmlFor="publish-version" required>
                <Select id="publish-version" value={versionId} onChange={(event) => setVersionId(event.target.value)}>
                  {data.versions.map((version) => (
                    <option key={version.id} value={version.id} disabled={version.immutable}>
                      {`${version.versionLabel} · ${t(version.statusLabel)}`}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Reason" htmlFor="publish-reason" required hint={isDemo ? "At least 8 characters; recorded in the demo audit." : "Describe the changes in this version."}>
                <Textarea id="publish-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={3} />
              </Field>
              <Checkbox
                id="publish-confirm"
                label="I understand published versions cannot be edited"
                checked={confirm}
                onChange={(event) => setConfirm(event.target.checked)}
              />
              {data.publish.disabledReason ? <Alert tone="warning">{data.publish.disabledReason}</Alert> : null}
              <p className={styles.muted}>{t(data.publish.policy)}</p>
              <div className={styles.actions}>
                <Button onClick={publish} disabled={pending} disabledReason={data.publish.disabledReason} variant="primary">
                  {pending ? "Publishing…" : "Publish version"}
                </Button>
              </div>
            </div>
          </Card>
          <Card title="Validation">
            <Checklist items={data.validation} title={data.publish.requirements.join(" · ")} />
          </Card>
          <Card title="Migration impact">
            <DefinitionList
              items={[
                { label: "In-progress learners", value: `${data.migration.inProgressLearners}` },
                { label: "Offerings", value: `${data.migration.offerings.length}` },
              ]}
            />
            <ul className={styles.list}>
              {data.migration.offerings.map((offering) => (
                <li key={offering.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(offering.label)}</span>
                    <span className={styles.listMeta}>
                      {t(offering.branchLabel)} · {t("{count} learners", { count: offering.learners })}
                    </span>
                  </div>
                </li>
              ))}
            </ul>
            <p className={styles.muted}>{data.migration.notes.map((note) => t(note)).join(" ")}</p>
          </Card>
        </div>
      </div>
      <Card title="Publish audit">
        <ul className={styles.timeline}>
          {data.audit.map((event) => (
            <li key={event.id} className={styles.timelineItem}>
              <span className={styles.listTitle}>{t(event.action)}</span>
              <span className={styles.listMeta}>
                {event.actor} · {event.at} {event.reason ? `· ${t(event.reason)}` : ""}
              </span>
            </li>
          ))}
        </ul>
      </Card>
      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
    </div>
  );
}

export function OfferingsScreen() {
  return (
    <Suspense fallback={<Loading label="Loading offerings" />}>
      <OfferingsScreenInner />
    </Suspense>
  );
}

function OfferingsScreenInner() {
  const params = useSearchParams();
  const selectedId = params.get("id") ?? undefined;
  const { data, status, error, reload } = useScreenData("LR-04", { id: selectedId });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <Loading label="Loading offerings" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <OfferingsContent key={JSON.stringify(data.selected)} data={data} reload={reload} result={result} setResult={setResult} />;
}

function OfferingsContent({ data, reload, result, setResult }: {
  data: OfferingsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const { isDemo } = useApp();
  const router = useRouter();
  const courseOptions = data.courses;
  const selected = data.selected;
  const [courseId, setCourseId] = useState(selected?.courseId ?? courseOptions[0]?.id ?? "");
  const [mode, setMode] = useState<"instructor_led" | "self_paced" | "cohort">(selected?.mode ?? "cohort");
  const [cohort, setCohort] = useState(selected?.cohort ?? "");
  const [startAt, setStartAt] = useState(selected?.startAt?.slice(0, 16) ?? (isDemo ? "2027-01-11T09:00" : ""));
  const [endAt, setEndAt] = useState(selected?.endAt?.slice(0, 16) ?? (isDemo ? "2027-03-19T17:00" : ""));
  const [capacity, setCapacity] = useState<number | "">(selected?.capacity ?? (isDemo ? 24 : ""));
  const [enrollmentPolicy, setEnrollmentPolicy] = useState(selected?.enrollmentPolicy ?? (isDemo ? data.defaults.enrollmentPolicy : "invite"));
  const [access, setAccess] = useState<OfferingAccess | undefined>(selected ? selected.access : "invite");
  const [accessDuration, setAccessDuration] = useState(selected?.accessDuration ?? data.defaults.accessDuration);
  const [timezone, setTimezone] = useState(selected?.timezone ?? data.defaults.timezone);
  const [pending, setPending] = useState(false);

  const save = async () => {
    if (pending) return;
    if (capacity === "") {
      setResult({ status: "validation_error", message: "Capacity is required.", fields: ["capacity"] });
      return;
    }
    setPending(true);
    setResult(null);
    let navigating = false;
    try {
      const response = await ports.actions.saveOffering({
        id: selected?.id,
        courseId,
        mode,
        cohort,
        startAt,
        endAt,
        capacity,
        enrollmentPolicy,
        access: isDemo ? undefined : access,
        accessDuration,
        timezone,
      });
      setResult(response);
      if (response.status === "saved" && !isDemo) {
        if (!selected && !response.requestId) {
          setResult({ status: "blocked", message: "The offering was saved, but its identifier was not returned. Refresh the list before trying again." });
        } else if (!selected && response.requestId) {
          navigating = true;
          router.replace(`/t/${data.scope.slug}/learning/offerings?id=${encodeURIComponent(response.requestId)}`);
        } else reload();
      }
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The offering could not be saved." });
    } finally {
      if (!navigating) setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Learning"
        title="Offerings"
        description={isDemo
          ? "Schedule cohorts and self-paced access. Capacity is server-authoritative; the demo never promises a seat."
          : "Schedule cohorts and self-paced courses, and choose how learners can enroll."}
        actions={<ButtonLink href={`/t/${data.scope.slug}/learning/calendar`} variant="secondary">Calendar</ButtonLink>}
      />
      <ScopeBar scope={data.scope} />
      <NoticeList notices={data.notices} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <TableCard title="Offerings" description={data.scheduleNote} table={data.table}>
        <DataTable table={data.table} />
        {selected ? <ButtonLink href={selected.rosterHref} variant="secondary">Open roster</ButtonLink> : null}
      </TableCard>
      <div className={styles.twoCol}>
        <Card title="Create or edit an offering" description={data.savePolicy}>
          <div className={styles.stack}>
            <div className={styles.formGrid}>
              <Field label="Course" htmlFor="offering-course" required>
                <Select id="offering-course" value={courseId} disabled={!isDemo && Boolean(selected)} onChange={(event) => setCourseId(event.target.value)}>
                  {courseOptions.map((course) => (
                    <option key={course.id} value={course.id}>
                      {course.title}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Mode" htmlFor="offering-mode" required>
                <Select id="offering-mode" value={mode} onChange={(event) => setMode(event.target.value as "instructor_led" | "self_paced" | "cohort")}>
                  <option value="cohort">Cohort</option>
                  <option value="instructor_led">Instructor-led</option>
                  <option value="self_paced">Self-paced</option>
                </Select>
              </Field>
              <Field label="Cohort label" htmlFor="offering-cohort">
                <Input id="offering-cohort" value={cohort} onChange={(event) => setCohort(event.target.value)} />
              </Field>
              <Field label="Capacity" htmlFor="offering-capacity" required>
                <Input
                  id="offering-capacity"
                  type="number"
                  min={0}
                  value={capacity}
                  onChange={(event) => setCapacity(event.target.value === "" ? "" : Number(event.target.value))}
                />
              </Field>
              {!isDemo && access !== undefined ? (
                <Field label="Offering access" htmlFor="offering-access-kind" hint="For self-enrollment without payment, choose free access and open enrollment.">
                  <Select id="offering-access-kind" value={access} disabled={pending || selected?.access === "paid"} onChange={(event) => setAccess(event.target.value as OfferingAccess)}>
                    <option value="invite">{t("Invitation only")}</option>
                    <option value="open">{t("Free for eligible learners")}</option>
                    {selected?.access === "paid" ? <option value="paid">{t("Paid access")}</option> : null}
                  </Select>
                </Field>
              ) : null}
              <Field label="Enrollment policy" htmlFor="offering-policy">
                {isDemo ? (
                  <Input id="offering-policy" value={enrollmentPolicy} onChange={(event) => setEnrollmentPolicy(event.target.value)} />
                ) : (
                  <Select id="offering-policy" value={enrollmentPolicy} disabled={pending} onChange={(event) => setEnrollmentPolicy(event.target.value)}>
                    <option value="invite">{t("Invitation only")}</option>
                    <option value="open">{t("Open enrollment")}</option>
                    <option value="approval">{t("Approval policy")}</option>
                  </Select>
                )}
              </Field>
              <Field label="Access duration" htmlFor="offering-access">
                <Input id="offering-access" value={accessDuration} onChange={(event) => setAccessDuration(event.target.value)} />
              </Field>
              <Field label="Timezone" htmlFor="offering-timezone" required={isDemo || Boolean(startAt || endAt)}>
                <Input id="offering-timezone" value={timezone} onChange={(event) => setTimezone(event.target.value)} />
              </Field>
              <Field label="Starts" htmlFor="offering-start" required={isDemo}>
                <Input id="offering-start" type="datetime-local" value={startAt} onChange={(event) => setStartAt(event.target.value)} />
              </Field>
              <Field label="Ends" htmlFor="offering-end" required={isDemo}>
                <Input id="offering-end" type="datetime-local" value={endAt} onChange={(event) => setEndAt(event.target.value)} />
              </Field>
            </div>
            <div className={styles.actions}>
              <Button variant="primary" onClick={save} disabled={pending} disabledReason={data.createDisabledReason}>
                {pending ? "Saving…" : "Save offering"}
              </Button>
            </div>
          </div>
        </Card>
        <Card title="Offering policy">
          <ul className={styles.list}>
            {data.notes.map((note) => (
              <li key={note} className={styles.listMeta}>
                {t(note)}
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </div>
  );
}

export function EnrollmentsScreen() {
  const params = useParams<{ slug: string; offeringId: string }>();
  const { data, status, error, reload } = useScreenData("LR-05", { id: params.offeringId });
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") return <Loading label="Loading roster" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <EnrollmentsContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function EnrollmentsContent({ data, reload, result, setResult }: {
  data: EnrollmentsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [email, setEmail] = useState("");
  const [reason, setReason] = useState("");
  const [intent, setIntent] = useState<"invite" | "waitlist" | "withdraw" | "revoke">("invite");
  const [pending, setPending] = useState(false);

  const submit = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.enrollMember({ offeringId: data.offering.id, learnerEmail: email, intent, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch (error) {
      setResult({ status: "blocked", message: isPortError(error) ? error.message : "The enrollment change could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Roster"
        title={data.offering.courseTitle}
        description={`${data.offering.scheduleLabel} · ${data.offering.timezone}`}
        actions={<ButtonLink href={`/t/${data.scope.slug}/learning/offerings`} variant="secondary">All offerings</ButtonLink>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} onDismiss={() => setResult(null)} />
      <div className={styles.grid3}>
        <div className={styles.listItem}>
          <div className={styles.listBody}>
            <span className={styles.listMeta}>{t("Enrolled")}</span>
            <span className={styles.listTitle}>
              {data.counts.enrolled} / {data.counts.capacity}
            </span>
          </div>
        </div>
        <div className={styles.listItem}>
          <div className={styles.listBody}>
            <span className={styles.listMeta}>{t("Waitlisted")}</span>
            <span className={styles.listTitle}>{data.counts.waitlisted}</span>
          </div>
        </div>
        <div className={styles.listItem}>
          <div className={styles.listBody}>
            <span className={styles.listMeta}>{t("Invited")}</span>
            <span className={styles.listTitle}>{data.counts.invited}</span>
          </div>
        </div>
      </div>
      <TableCard title="Roster" description={`${t(data.offering.branchLabel)} · ${t(data.offering.statusLabel)}`} table={data.table}>
        <DataTable table={data.table} />
      </TableCard>
      <div className={styles.twoCol}>
        <Card title="Invite or change enrollment" description={data.revokePolicy}>
          <div className={styles.stack}>
            <div className={styles.formGrid}>
              <Field label="Learner email" htmlFor="enroll-email" required>
                <Input id="enroll-email" type="email" value={email} onChange={(event) => setEmail(event.target.value)} />
              </Field>
              <Field label="Action" htmlFor="enroll-intent">
                <Select id="enroll-intent" value={intent} onChange={(event) => setIntent(event.target.value as typeof intent)}>
                  <option value="invite">Invite</option>
                  <option value="waitlist">Waitlist</option>
                  <option value="withdraw">Withdraw</option>
                  <option value="revoke">Revoke</option>
                </Select>
              </Field>
              <div className={styles.formGridWide}>
                <Field label="Reason" htmlFor="enroll-reason">
                  <Textarea id="enroll-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
                </Field>
              </div>
            </div>
            {intent === "invite" && data.inviteDisabledReason ? <Alert tone="warning">{data.inviteDisabledReason}</Alert> : null}
            <div className={styles.actions}>
              <Button variant="primary" onClick={submit} disabled={pending || (intent === "invite" && Boolean(data.inviteDisabledReason))}>
                {pending ? "Submitting…" : "Submit enrollment change"}
              </Button>
            </div>
          </div>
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
      <NoticeList notices={data.notices} />
    </div>
  );
}
