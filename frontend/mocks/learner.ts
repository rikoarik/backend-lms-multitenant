import { PortError } from "@/lib/api/errors";
import type {
  LessonOutlineVM,
  LearnerAttemptPayload,
  LearnerAssignmentPayload,
  LearnerCertificatesPayload,
  LearnerCourseVM,
  LearnerHomePayload,
  LearnerNotificationsPayload,
  LearnerOfferingPayload,
  LearnerProgressPayload,
  LearnerResultPayload,
  LearnerSchedulePayload,
  LearnerScopeVM,
  LessonPlayerPayload,
  MyLearningPayload,
  NotificationVM,
  RoleKey,
  VerificationPayload,
} from "@/lib/api/types";
import type { TenantSeed } from "./fixtures";

export const LEARNER_FIXTURE_MARKER = "SYNTHETIC_FE05_FIXTURE";
export const LEARNER_NOW = "2026-12-03T09:00:00+07:00";

export interface LearnerContextInput {
  tenant: TenantSeed;
  actor: string;
  roleLabel: string;
  branchLabel: string;
  locale: "en" | "id";
  timeZone: string;
}

const TONE = {
  completed: "success",
  in_progress: "info",
  not_started: "neutral",
  issued: "success",
  pending: "warning",
  revoked: "danger",
  eligible: "info",
  withheld: "warning",
  released: "success",
  draft: "neutral",
  submitted: "info",
  returned: "accent",
  resubmitted: "info",
  late: "warning",
  not_enrolled: "neutral",
  enrolled: "success",
  invitation_required: "warning",
  full: "warning",
  denied: "danger",
  in_progress_attempt: "info",
  not_started_attempt: "neutral",
  reconnecting: "warning",
  expired: "danger",
  submitting: "info",
  submitted_attempt: "success",
} as const;

function scopeOf(ctx: LearnerContextInput): LearnerScopeVM {
  return {
    tenantName: ctx.tenant.name,
    slug: ctx.tenant.slug,
    preset: ctx.tenant.preset,
    lifecycle: ctx.tenant.lifecycle,
    roleLabel: ctx.roleLabel,
    branchLabel: ctx.branchLabel,
    locale: ctx.locale,
    timeZone: ctx.timeZone,
  };
}

function isNusantara(ctx: LearnerContextInput): boolean {
  return ctx.tenant.slug === "nusantara";
}

function labels(ctx: LearnerContextInput) {
  if (isNusantara(ctx)) {
    return {
      first: "Algebra foundations",
      firstOffering: "JKT-2026-A",
      second: "Leadership essentials",
      secondOffering: "BDG-2026-B",
      third: "Science practicals",
      firstLesson: "les_alg_1",
      secondLesson: "les_alg_2",
    };
  }
  if (ctx.tenant.slug === "aurora") {
    return {
      first: "Workplace safety",
      firstOffering: "AUR-2026-A",
      second: "Service excellence",
      secondOffering: "AUR-2026-B",
      third: "Emergency response",
      firstLesson: "les_aur_safety_1",
      secondLesson: "les_aur_safety_2",
    };
  }
  return {
    first: "Getting started",
    firstOffering: "STARTER-2026",
    second: "Working together",
    secondOffering: "STARTER-2026-B",
    third: "Advanced practice",
    firstLesson: "les_starter_1",
    secondLesson: "les_starter_2",
  };
}

function courses(ctx: LearnerContextInput): LearnerCourseVM[] {
  const l = labels(ctx);
  return [
    {
      id: "course_first",
      title: l.first,
      offeringTitle: l.firstOffering,
      status: "in_progress",
      statusLabel: "In progress",
      tone: TONE.in_progress,
      enrolledAt: "2026-11-21",
      progressPercent: 58,
      gradeLabel: null,
      gradeNote: "Grade not published yet.",
      href: `/t/${ctx.tenant.slug}/learn/offerings/offering_first`,
    },
    {
      id: "course_second",
      title: l.second,
      offeringTitle: l.secondOffering,
      status: "completed",
      statusLabel: "Completed",
      tone: TONE.completed,
      enrolledAt: "2026-09-02",
      progressPercent: 100,
      gradeLabel: "86 / 100",
      gradeNote: "Published result.",
      href: `/t/${ctx.tenant.slug}/learn/offerings/offering_second`,
    },
    {
      id: "course_third",
      title: l.third,
      offeringTitle: "Open enrollment",
      status: "not_started",
      statusLabel: "Not started",
      tone: TONE.not_started,
      enrolledAt: "2026-12-01",
      progressPercent: 0,
      gradeLabel: null,
      gradeNote: "No activity yet.",
      href: `/t/${ctx.tenant.slug}/learn/offerings/offering_third`,
    },
  ];
}

export function assertLearnerAccess(screenId: string, roles: RoleKey[]): void {
  if (screenId === "LE-12") return;
  const preview = roles.some((role) => ["owner", "admin", "branch_admin", "instructor"].includes(role));
  if (!roles.includes("learner") && !preview) {
    throw new PortError("denied", "This area is available to learners in this workspace.");
  }
}

export function buildLearnerHome(ctx: LearnerContextInput): LearnerHomePayload {
  const l = labels(ctx);
  const all = courses(ctx);
  return {
    scope: scopeOf(ctx),
    greeting: `Welcome back, ${ctx.actor.split(" ")[0]}`,
    resumes: [
      {
        courseId: "course_first",
        courseTitle: l.first,
        offeringTitle: l.firstOffering,
        lessonsDone: 7,
        lessonsTotal: 12,
        progressPercent: 58,
        nextLessonId: l.firstLesson,
        nextLessonTitle: isNusantara(ctx) ? "Linear equations" : "First response",
        href: `/t/${ctx.tenant.slug}/learn/offerings/offering_first/lessons/${l.firstLesson}`,
        stateLabel: "In progress",
        tone: TONE.in_progress,
      },
      {
        courseId: "course_second",
        courseTitle: l.second,
        offeringTitle: l.secondOffering,
        lessonsDone: 3,
        lessonsTotal: 6,
        progressPercent: 50,
        nextLessonId: l.secondLesson,
        nextLessonTitle: isNusantara(ctx) ? "Feedback models" : "Service recovery",
        href: `/t/${ctx.tenant.slug}/learn/offerings/offering_second/lessons/${l.secondLesson}`,
        stateLabel: "Continue",
        tone: TONE.in_progress,
      },
    ],
    tasks: [
      {
        id: "task_quiz_3",
        title: "Quiz 3 closes today",
        detail: "Algebra check-in · 16:00 Asia/Jakarta",
        dueAt: "Today 16:00",
        kind: "assessment",
        kindLabel: "Assessment",
        tone: "warning",
        href: `/t/${ctx.tenant.slug}/learn/assessments/as_algebra_check`,
      },
      {
        id: "task_reflection",
        title: "Reflection 2 due tomorrow",
        detail: "Leadership essentials · rubric attached",
        dueAt: "Tomorrow",
        kind: "assignment",
        kindLabel: "Assignment",
        tone: "info",
        href: `/t/${ctx.tenant.slug}/learn/assignments/asg_reflection_2`,
      },
      {
        id: "task_live",
        title: "Live session Thursday 19:00",
        detail: l.first + " · join opens 15 minutes before",
        dueAt: "Thursday",
        kind: "live",
        kindLabel: "Live",
        tone: "accent",
        href: `/t/${ctx.tenant.slug}/learn/schedule`,
      },
    ],
    activity: {
      labels: ["Thu", "Fri", "Sat", "Sun", "Mon", "Tue", "Wed"],
      values: [2, 0, 3, 1, 0, 4, 2],
      unit: "lessons",
      timeZone: ctx.timeZone,
      summary: "12 lesson completions in the last seven days.",
    },
    courses: all,
    empty: {
      noEnrollment: "You are not enrolled in a course in this workspace. Browse eligible discovery or ask an administrator for an invitation.",
      noTasks: "Nothing is due in the next seven days.",
    },
    notices: [
      {
        id: "notice_progress",
        tone: "info",
        title: "Server-authoritative progress",
        description: "Offline completion stays pending until the server confirms it. This demo never invents a completed lesson.",
      },
    ],
    notes: [
      "Grades appear only after an authorized release; withheld results are not shown as zero.",
      "The AI panel is a shell in this package. It never auto-sends and never writes an answer.",
    ],
  };
}

export function buildMyLearning(ctx: LearnerContextInput): MyLearningPayload {
  const l = labels(ctx);
  return {
    scope: scopeOf(ctx),
    enrolled: courses(ctx),
    discovery: [
      {
        id: "disc_data",
        title: "Data literacy basics",
        summary: "Public, free introductory course with no prerequisite.",
        visibilityLabel: "Public · free",
        priceLabel: "Free",
        state: "eligible",
        stateLabel: "Eligible",
        tone: "success",
        prerequisite: null,
        actionLabel: "View offering",
        href: `/t/${ctx.tenant.slug}/learn/offerings/offering_data`,
      },
      {
        id: "disc_facilitation",
        title: "Facilitation clinic",
        summary: "Private cohort; enrollment requires an invitation from the instructor.",
        visibilityLabel: "Private · invitation required",
        priceLabel: "Included",
        state: "invitation",
        stateLabel: "Invitation required",
        tone: "warning",
        prerequisite: null,
        actionLabel: "Request invitation",
        href: `/t/${ctx.tenant.slug}/learn/offerings/offering_facilitation`,
        disabledReason: "Only an administrator can issue an invitation; this demo does not send a request.",
      },
      {
        id: "disc_advanced",
        title: "Advanced algebra",
        summary: "Locked until the prerequisite course is completed.",
        visibilityLabel: "Tenant · members",
        priceLabel: "Included",
        state: "locked",
        stateLabel: "Prerequisite locked",
        tone: "neutral",
        prerequisite: `${l.first} completion`,
        actionLabel: "Locked",
        href: `/t/${ctx.tenant.slug}/learn/offerings/offering_advanced`,
        disabledReason: `Complete ${l.first} before enrolling.`,
      },
    ],
    filters: {
      states: [
        { value: "all", label: "All" },
        { value: "in_progress", label: "In progress" },
        { value: "completed", label: "Completed" },
        { value: "not_started", label: "Not started" },
      ],
    },
    notices: [],
    notes: ["A free enrollment is confirmed by the server; no seat is promised by this screen."],
  };
}

function offeringState(offeringId: string): { state: LearnerOfferingPayload["state"]; tone: LearnerOfferingPayload["tone"]; label: string } {
  if (offeringId.includes("advanced")) return { state: "denied", tone: "neutral", label: "Prerequisite not met" };
  if (offeringId.includes("facilitation")) return { state: "invitation_required", tone: "warning", label: "Invitation required" };
  if (offeringId.includes("full")) return { state: "full", tone: "warning", label: "Full — waitlist" };
  if (offeringId.includes("second")) return { state: "enrolled", tone: "success", label: "Enrolled" };
  if (offeringId.includes("first")) return { state: "enrolled", tone: "success", label: "Enrolled" };
  return { state: "not_enrolled", tone: "neutral", label: "Not enrolled" };
}

export function buildLearnerOffering(ctx: LearnerContextInput, offeringId: string): LearnerOfferingPayload {
  const l = labels(ctx);
  const mapped = offeringState(offeringId);
  const title = offeringId.includes("data")
    ? "Data literacy basics"
    : offeringId.includes("facilitation")
      ? "Facilitation clinic"
      : offeringId.includes("advanced")
        ? "Advanced algebra"
        : l.first;
  return {
    scope: scopeOf(ctx),
    course: {
      id: offeringId,
      title,
      summary: "Short, practical lessons with a completion check and an optional live session.",
      instructor: isNusantara(ctx) ? "Sari Wulandari" : "Dewi Anggraini",
      modeLabel: offeringId.includes("data") ? "Self-paced" : "Instructor-led cohort",
      scheduleLabel: offeringId.includes("data") ? "Open enrollment · 180 days access" : "2026-12-08 → 2027-01-30",
      durationLabel: "6 weeks · about 3 hours per week",
      capacity: 30,
      enrolled: offeringId.includes("full") ? 30 : 24,
      accessDuration: "Until 2027-02-28",
      priceLabel: offeringId.includes("data") ? "Free" : "Included in your plan",
      visibilityLabel: offeringId.includes("data") ? "Public" : "Tenant members",
      refundPolicy: "This demo has no payment. Refund policy is displayed but no charge or refund occurs.",
      outcomes: ["Explain the core model", "Complete a guided practice", "Pass the completion check"],
    },
    state: mapped.state,
    stateLabel: mapped.label,
    tone: mapped.tone,
    enroll: {
      disabledReason:
        mapped.state === "invitation_required"
          ? "An invitation is required. This demo does not send or accept invitations."
          : mapped.state === "denied"
            ? "Complete the prerequisite before enrolling."
            : undefined,
      requirements: ["Verified membership", "Prerequisite met", "Seat available at confirmation"],
      policy: "Enrollment is confirmed by the server. No confirmation is fabricated here.",
      waitlistPosition: mapped.state === "full" ? 4 : null,
      confirmLabel: mapped.state === "enrolled" ? "Open course" : "Enroll",
    },
    notices: [],
    notes: ["Price and visibility are different concerns; a free private course can still require an invitation."],
  };
}

export function buildLessonPlayer(ctx: LearnerContextInput, offeringId: string, lessonId: string): LessonPlayerPayload {
  const l = labels(ctx);
  const title = isNusantara(ctx) ? "Linear equations" : "First response";
  const outline: LessonOutlineVM[] = [
    {
      id: l.firstLesson,
      title,
      kind: "content",
      kindLabel: "Lesson",
      required: true,
      durationLabel: "12 min",
      blocksCount: 6,
      state: "ready",
      stateLabel: "Ready",
      tone: "success",
    },
    {
      id: l.secondLesson,
      title: isNusantara(ctx) ? "Practice set A" : "Safety check",
      kind: "content",
      kindLabel: "Lesson",
      required: true,
      durationLabel: "10 min",
      blocksCount: 4,
      state: "ready",
      stateLabel: "Ready",
      tone: "success",
    },
    {
      id: "lesson_locked",
      title: "Guided practice",
      kind: "quiz",
      kindLabel: "Quiz",
      required: true,
      durationLabel: "15 min",
      blocksCount: 1,
      state: "missing_media",
      stateLabel: "Locked",
      tone: "warning",
    },
  ];
  return {
    scope: scopeOf(ctx),
    offering: {
      id: offeringId,
      courseTitle: l.first,
      scheduleLabel: "2026-12-08 → 2027-01-30",
      instructor: isNusantara(ctx) ? "Sari Wulandari" : "Dewi Anggraini",
    },
    lesson: {
      id: lessonId,
      title,
      blocks: [
        {
          id: "blk_video",
          kind: "video",
          kindLabel: "Video",
          title: "Balance model walkthrough",
          captions: "English captions available",
          transcript: "Transcript available as text.",
          sourceStatusLabel: "Ready",
          required: true,
          note: "Captions and transcript are attached; no provider stream is started in this demo.",
        },
        {
          id: "blk_text",
          kind: "paragraph",
          kindLabel: "Article",
          title: "Why both sides change",
          body: "Apply the same operation to both sides to keep the equation balanced.",
          required: true,
          note: "Plain text, no embedded HTML.",
        },
        {
          id: "blk_pdf",
          kind: "pdf",
          kindLabel: "PDF",
          title: "Practice worksheet",
          sourceStatusLabel: "Ready",
          required: false,
          note: "Document viewer with a text layer; no download is generated here.",
        },
        {
          id: "blk_audio",
          kind: "audio",
          kindLabel: "Audio",
          title: "Instructor summary",
          transcript: "Transcript available.",
          required: false,
          note: "Playback metadata only.",
        },
        {
          id: "blk_embed",
          kind: "embed",
          kindLabel: "Embed",
          title: "Allowlisted simulation",
          sourceStatusLabel: "Allowlisted",
          required: false,
          note: "Only an allowlisted provider could load here; this demo does not call it.",
        },
      ],
      note: "Practice content never includes an answer key.",
    },
    outline,
    progress: { completed: 7, total: 12, percent: 58, label: "7 of 12 lessons complete" },
    offline: {
      lastSyncedAt: "2026-12-03 08:52",
      pendingCompletion: true,
      message: "Offline: showing the last synced progress. A completion stays pending until the server confirms it.",
    },
    ai: {
      contextLabel: `${l.first} · ${title}`,
      quotaLabel: "3 of 10 questions left today",
      sources: [
        { id: "src_lesson", label: "Current lesson", kind: "lesson" },
        { id: "src_course", label: "Course outline", kind: "course" },
      ],
      state: "available",
      policy: "Answers are grounded in authorized course content only. No auto-send; a learner must ask.",
      feedbackEnabled: true,
    },
    policies: ["No answer key is shown in practice content.", "Completion requires a server confirmation."],
    notices: [],
    notes: ["The AI shell never sends a message on its own and never changes progress."],
  };
}

export function buildLearnerSchedule(ctx: LearnerContextInput): LearnerSchedulePayload {
  const event = (
    id: string,
    title: string,
    type: "class" | "assessment" | "live" | "deadline",
    typeLabel: string,
    startAt: string,
    dateLabel: string,
    timeLabel: string,
    status: "scheduled" | "canceled" | "completed",
    statusLabel: string,
    tone: "success" | "warning" | "danger" | "info" | "neutral" | "accent",
    note?: string,
  ) => ({
    id,
    title,
    type,
    typeLabel,
    startAt,
    endAt: startAt,
    dateLabel,
    timeLabel,
    timezone: ctx.timeZone,
    status,
    statusLabel,
    tone,
    note,
  });
  const liveEvent = event("ev_live", "Live review session", "live", "Live", "2026-12-04T19:00:00+07:00", "Thu 4 Dec", "19:00–20:00", "scheduled", "Upcoming", "success", "Join opens 15 minutes before; no live token is exposed here.");
  const assessmentEvent = event("ev_assessment", "Algebra check-in", "assessment", "Assessment", "2026-12-03T16:00:00+07:00", "Wed 3 Dec", "16:00–16:30", "scheduled", "Open window", "warning", "One attempt; timer is server-authoritative.");
  const endedEvent = event("ev_live_ended", "Cohort clinic", "live", "Live", "2026-11-28T19:00:00+07:00", "Fri 28 Nov", "19:00–20:00", "completed", "Ended", "neutral");
  const classEvent = event("ev_class", "Study group", "class", "Class", "2026-12-05T10:00:00+07:00", "Fri 5 Dec", "10:00–11:00", "canceled", "Canceled", "danger", "Canceled by the instructor; no replacement is promised.");
  return {
    scope: scopeOf(ctx),
    agenda: [
      { date: "2026-12-03", label: "Wednesday 3 December", events: [assessmentEvent] },
      { date: "2026-12-04", label: "Thursday 4 December", events: [liveEvent] },
      { date: "2026-12-05", label: "Friday 5 December", events: [classEvent] },
      { date: "2026-11-28", label: "Friday 28 November", events: [endedEvent] },
    ],
    timezoneNote: `All times are shown in ${ctx.timeZone}.`,
    policies: ["Join eligibility is checked by the live service; this page only states it.", "A canceled session is never shown as joinable."],
    notices: [],
    notes: ["No live room token, secret or recording URL is present in this demo."],
  };
}

function attemptState(assessmentId: string): { state: LearnerAttemptPayload["state"]; label: string; tone: LearnerAttemptPayload["tone"] } {
  if (assessmentId.includes("expired")) return { state: "expired", label: "Expired", tone: "danger" };
  if (assessmentId.includes("submitted")) return { state: "submitted", label: "Submitted", tone: "success" };
  if (assessmentId.includes("reconnect")) return { state: "reconnecting", label: "Reconnecting", tone: "warning" };
  if (assessmentId.includes("review")) return { state: "not_started", label: "Not started", tone: "neutral" };
  return { state: "in_progress", label: "In progress", tone: "info" };
}

export function buildLearnerAttempt(ctx: LearnerContextInput, assessmentId: string): LearnerAttemptPayload {
  const mapped = attemptState(assessmentId);
  const l = labels(ctx);
  const questions = [1, 2, 3, 4, 5].map((number) => ({
    id: `q_${number}`,
    number,
    prompt:
      number === 1
        ? "Solve 2x + 3 = 11."
        : number === 2
          ? "Which operation keeps the equation balanced?"
          : number === 3
            ? "Simplify 6/8."
            : number === 4
              ? "Explain one step in your own words."
              : "Select every true statement.",
    typeLabel: number === 4 ? "Short answer" : number === 5 ? "Multiple choice" : "Single choice",
    options:
      number === 4
        ? []
        : [
            { value: "a", label: "Option A" },
            { value: "b", label: "Option B" },
            { value: "c", label: "Option C" },
          ],
    points: number === 4 ? 5 : 2,
    answered: number <= 3,
    flagged: number === 3,
  }));
  return {
    scope: scopeOf(ctx),
    assessment: {
      id: assessmentId,
      title: isNusantara(ctx) ? "Algebra check-in" : "Safety check",
      courseTitle: l.first,
      instructions: "Answer every question. The timer is controlled by the server, not this page.",
      questionCount: 5,
      timeLimitMinutes: 30,
      attemptsAllowed: 1,
      allowedResources: ["Calculator", "Course notes"],
      aiRestriction: "AI assistance is disabled during an assessment attempt.",
      serverTimeNote: "Server time is authoritative; refreshing this page does not reset the timer.",
    },
    state: mapped.state,
    stateLabel: mapped.label,
    tone: mapped.tone,
    timer: {
      label: "28:14 remaining",
      secondsRemaining: 1694,
      authoritativeNote: "The server owns the deadline. Reconnecting continues the same attempt.",
    },
    autosavedAt: mapped.state === "in_progress" ? "2026-12-03 09:01 (Asia/Jakarta)" : null,
    questions,
    review:
      mapped.state === "submitted"
        ? {
            answered: 4,
            unanswered: 1,
            flagged: 1,
            items: questions.map((question) => ({
              id: question.id,
              label: `Question ${question.number}`,
              state: question.answered ? (question.flagged ? "flagged" : "answered") : "unanswered",
            })),
          }
        : null,
    reconnectNote: mapped.state === "reconnecting" ? "Connection lost. The timer continues; answers are held locally until reconnect." : undefined,
    submitPolicy: "Submission is final after server acknowledgement. This demo records no answer.",
    notices: [],
    notes: ["No correct answer is present in the attempt payload."],
  };
}

export function buildLearnerResult(ctx: LearnerContextInput, assessmentId: string): LearnerResultPayload {
  const withheld = !assessmentId.includes("released");
  const pending = assessmentId.includes("pending");
  const state: LearnerResultPayload["state"] = pending ? "pending" : withheld ? "withheld" : "released";
  const l = labels(ctx);
  return {
    scope: scopeOf(ctx),
    assessment: {
      id: assessmentId,
      title: isNusantara(ctx) ? "Algebra check-in" : "Safety check",
      courseTitle: l.first,
    },
    state,
    stateLabel: pending ? "Grading incomplete" : withheld ? "Result withheld" : "Result released",
    tone: pending ? "warning" : withheld ? "warning" : "success",
    scoreLabel: state === "released" ? "80 / 100" : null,
    scoreNote:
      state === "released"
        ? "Released under the course policy."
        : "The score is not shown until the release policy allows it. It is not zero.",
    releasePolicy: "Results are released after the assessment window closes and any manual review is complete.",
    questions:
      state === "released"
        ? [
            {
              id: "q_1",
              prompt: "Solve 2x + 3 = 11.",
              answer: "x = 4",
              correctAnswer: "x = 4",
              points: 2,
              awarded: 2,
              feedback: "Correct.",
            },
            {
              id: "q_4",
              prompt: "Explain one step in your own words.",
              answer: "Subtract three, then divide by two.",
              correctAnswer: null,
              points: 5,
              awarded: 3,
              feedback: "Method is right; name the operation explicitly.",
            },
          ]
        : [],
    history: [
      { attempt: 1, submittedAt: "2026-12-03 16:28", scoreLabel: state === "released" ? "80 / 100" : null, stateLabel: state === "released" ? "Released" : "Withheld" },
    ],
    notices: [],
    notes: ["A withheld or pending result is never rendered as zero."],
  };
}

function assignmentState(assignmentId: string): { state: LearnerAssignmentPayload["state"]; label: string; tone: LearnerAssignmentPayload["tone"] } {
  if (assignmentId.includes("returned")) return { state: "returned", label: "Returned with feedback", tone: "accent" };
  if (assignmentId.includes("late")) return { state: "late", label: "Late", tone: "warning" };
  if (assignmentId.includes("submitted")) return { state: "submitted", label: "Submitted", tone: "info" };
  if (assignmentId.includes("resubmitted")) return { state: "resubmitted", label: "Resubmitted", tone: "info" };
  return { state: "draft", label: "Draft", tone: "neutral" };
}

export function buildLearnerAssignment(ctx: LearnerContextInput, assignmentId: string): LearnerAssignmentPayload {
  const mapped = assignmentState(assignmentId);
  const l = labels(ctx);
  return {
    scope: scopeOf(ctx),
    assignment: {
      id: assignmentId,
      title: isNusantara(ctx) ? "Reflection 2" : "Safety reflection",
      courseTitle: l.second,
      prompt: "Write a short reflection on one feedback conversation and the next step you agreed.",
      deadline: "2026-12-04 23:59 (Asia/Jakarta)",
      timezone: ctx.timeZone,
      rubric: [
        { id: "rub_1", criterion: "Specificity", weight: 50, levels: [{ label: "Proficient", descriptor: "Concrete example" }, { label: "Developing", descriptor: "Generic example" }] },
        { id: "rub_2", criterion: "Reflection", weight: 50, levels: [{ label: "Proficient", descriptor: "Clear next step" }, { label: "Developing", descriptor: "Vague next step" }] },
      ],
      fileRules: ["PDF or DOCX", "Maximum 10 MB", "One file"],
      feedback: mapped.state === "returned" ? "Good specificity. Add the agreed follow-up date." : null,
      gradeLabel: mapped.state === "returned" ? "Pending regrade" : null,
    },
    submissionText: "",
    state: mapped.state,
    stateLabel: mapped.label,
    tone: mapped.tone,
    upload: {
      disabledReason: "File upload needs a storage provider. This demo accepts no file and records no submission.",
      acceptedTypes: "PDF, DOCX",
      maxSizeLabel: "10 MB",
    },
    history: [
      { at: "2026-12-02 20:10", action: "Draft saved", note: "Held locally in this demo session." },
    ],
    notices: [],
    notes: ["No file is uploaded; the UI states the provider requirement."],
  };
}

export function buildLearnerProgress(ctx: LearnerContextInput): LearnerProgressPayload {
  const all = courses(ctx);
  return {
    scope: scopeOf(ctx),
    summary: {
      courses: all.length,
      completed: all.filter((course) => course.status === "completed").length,
      inProgress: all.filter((course) => course.status === "in_progress").length,
      certificates: 1,
    },
    courses: all.map((course) => ({
      id: course.id,
      title: course.title,
      progressPercent: course.progressPercent,
      completedLessons: Math.round((course.progressPercent / 100) * 12),
      totalLessons: 12,
      statusLabel: course.statusLabel,
      tone: course.tone,
      gradeLabel: course.gradeLabel,
      gradeNote: course.gradeNote,
      certificateState: course.status === "completed" ? "eligible" : "pending",
      certificateLabel: course.status === "completed" ? "Eligible" : "Not yet eligible",
    })),
    emptyNote: "No learning activity in this workspace yet.",
    notices: [],
    notes: ["Only published grades appear. A withheld grade is not shown as zero."],
  };
}

export function buildLearnerCertificates(ctx: LearnerContextInput): LearnerCertificatesPayload {
  const l = labels(ctx);
  const prefix = ctx.tenant.slug === "aurora" ? "AUR" : ctx.tenant.slug === "nusantara" ? "ALG" : "GEN";
  return {
    scope: scopeOf(ctx),
    certificates: [
      {
        id: "lcert_1",
        courseTitle: l.second,
        state: "issued",
        stateLabel: "Issued",
        tone: "success",
        issuedAt: "2026-09-20",
        verificationToken: `VERIFY-${prefix}-0142`,
        downloadDisabledReason: "PDF generation needs a certificate provider; no document is produced in this demo.",
      },
      {
        id: "lcert_2",
        courseTitle: l.first,
        state: "pending",
        stateLabel: "Pending",
        tone: "warning",
        issuedAt: null,
        verificationToken: null,
        downloadDisabledReason: "Completion rule is not met yet.",
      },
      {
        id: "lcert_3",
        courseTitle: l.third,
        state: "revoked",
        stateLabel: "Revoked",
        tone: "danger",
        issuedAt: "2026-06-12",
        verificationToken: `VERIFY-${prefix}-REV`,
        revokedReason: "Issued against an incomplete completion record.",
        downloadDisabledReason: "A revoked certificate cannot be downloaded.",
      },
    ],
    counts: { issued: 1, pending: 1, revoked: 1 },
    policy: "Certificates are issued only after the completion rule is met. Revocation keeps a reason.",
    notes: ["The public verification page exposes only holder, course, issue date, status and issuer."],
  };
}

export function buildLearnerNotifications(ctx: LearnerContextInput): LearnerNotificationsPayload {
  const l = labels(ctx);
  const notifications: NotificationVM[] = [
    {
      id: "n_1",
      title: "Assessment closes today at 16:00",
      body: `${l.first} · one attempt remaining.`,
      category: "assessment",
      categoryLabel: "Assessment",
      at: "2026-12-03 08:00",
      read: false,
      href: `/t/${ctx.tenant.slug}/learn/assessments/as_algebra_check`,
    },
    {
      id: "n_2",
      title: "Live session reminder",
      body: "Join opens 15 minutes before the session.",
      category: "live",
      categoryLabel: "Live",
      at: "2026-12-03 07:30",
      read: false,
      href: `/t/${ctx.tenant.slug}/learn/schedule`,
    },
    {
      id: "n_3",
      title: "Grade released",
      body: `${l.second} · result released under the course policy.`,
      category: "grade",
      categoryLabel: "Grade",
      at: "2026-12-02 18:00",
      read: true,
    },
  ];
  return {
    scope: scopeOf(ctx),
    notifications,
    preferences: [
      { id: "pref_assessment", label: "Assessment reminders", email: true, inApp: true, locked: false, note: "Closing reminders are recommended." },
      { id: "pref_live", label: "Live session reminders", email: true, inApp: true, locked: false, note: "" },
      { id: "pref_grade", label: "Grade released", email: false, inApp: true, locked: false, note: "Grades always appear in-app." },
      { id: "pref_security", label: "Security notices", email: true, inApp: true, locked: true, note: "Security notices cannot be disabled." },
    ],
    quietHours: { from: "21:00", to: "07:00", timeZone: ctx.timeZone, note: "Reminders are held during quiet hours; security notices are not held." },
    emptyNote: "No unread notifications.",
    policy: "Preferences are per learner; security notices are mandatory.",
    notices: [],
    notes: ["No email or push is sent by this demo."],
  };
}

export function buildVerification(token: string): VerificationPayload {
  const issuer = token.includes("-AUR-") ? "Aurora Skills Academy" : token.includes("-GEN-") ? "Practice Academy" : "Nusantara Institute";
  const holder = token.includes("-AUR-") ? "Ayu Lestari" : token.includes("-GEN-") ? "Demo Learner" : "Dimas Aryo";
  if (token === "VERIFY-ALG-0142" || token === "VERIFY-AUR-0142" || token === "VERIFY-GEN-0142") {
    return {
      state: "valid",
      stateLabel: "Valid certificate",
      tone: "success",
      holderName: holder,
      courseTitle: token.includes("-AUR-") ? "Service excellence" : "Leadership essentials",
      issuedAt: "2026-09-20",
      statusLabel: "Issued",
      issuer,
      message: "This certificate is valid and was issued by the named issuer.",
      tokenLabel: token,
      privacyNote: "Only the minimum verification data is shown. No account, email or assessment detail is exposed.",
    };
  }
  if (token === "VERIFY-OLD-0099") {
    return {
      state: "expired",
      stateLabel: "Expired",
      tone: "warning",
      holderName: null,
      courseTitle: "Algebra foundations",
      issuedAt: "2023-01-10",
      statusLabel: "Expired",
      issuer,
      message: "This verification token has expired. The holder's identity is not disclosed.",
      tokenLabel: token,
      privacyNote: "Only the minimum verification data is shown.",
    };
  }
  if (token.endsWith("-REV")) {
    return {
      state: "revoked",
      stateLabel: "Revoked",
      tone: "danger",
      holderName: holder,
      courseTitle: token.includes("-AUR-") ? "Emergency response" : "Science practicals",
      issuedAt: "2026-06-12",
      statusLabel: "Revoked",
      issuer,
      message: "This certificate was revoked. Contact the issuer for an explanation.",
      tokenLabel: token,
      privacyNote: "Only the minimum verification data is shown.",
    };
  }
  return {
    state: "not_found",
    stateLabel: "Not found",
    tone: "neutral",
    holderName: null,
    courseTitle: null,
    issuedAt: null,
    statusLabel: null,
    issuer: null,
    message: "No certificate matches this token. Check the token or contact the issuer.",
    tokenLabel: token,
    privacyNote: "No learner data is returned for an unknown token.",
  };
}
