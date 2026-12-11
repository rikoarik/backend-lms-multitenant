import type { IconName, PresetKey } from "@/lib/api/types";

export interface SectorPreviewData {
  shortLabel: string;
  nounPlural: string;
  icon: IconName;
  orgInitials: string;
  orgName: string;
  domainLabel: string;
  greeting: string;
  statusLabel: string;
  navItems: { icon: IconName; label: string; active?: boolean }[];
  metrics: { label: string; value: string; note: string }[];
  activityLabel: string;
  activityBars: number[];
  agenda: { title: string; meta: string; tag: string; accent?: boolean }[];
}

export const SECTOR_PREVIEW: Record<PresetKey, SectorPreviewData> = {
  school: {
    shortLabel: "School",
    nounPlural: "schools",
    icon: "graduation",
    orgInitials: "NI",
    orgName: "Nusantara Institute",
    domainLabel: "nusantara.dexskill.demo",
    greeting: "Good morning, Rani",
    statusLabel: "School preset · 2 branches",
    navItems: [
      { icon: "home", label: "Overview", active: true },
      { icon: "book", label: "Subjects" },
      { icon: "users", label: "Classes" },
      { icon: "calendar", label: "Attendance" },
      { icon: "shield", label: "Guardians" },
    ],
    metrics: [
      { label: "Active students", value: "1,840", note: "of 2,000 seats" },
      { label: "Term completion", value: "72%", note: "rolling 30 days" },
      { label: "Needs review", value: "24", note: "submissions" },
    ],
    activityLabel: "7-day subject participation (illustrative)",
    activityBars: [54, 68, 82, 74, 91, 63, 78],
    agenda: [
      { title: "Continue: Algebra foundations", meta: "Grade 10 · Subject", tag: "Resume", accent: true },
      { title: "Quiz 3 closes at 16:00", meta: "Asia/Jakarta · Class 10A", tag: "Scheduled" },
      { title: "Guardian consent queue", meta: "Live session recording", tag: "3 pending" },
    ],
  },
  higher_ed: {
    shortLabel: "University",
    nounPlural: "universities",
    icon: "book",
    orgInitials: "CU",
    orgName: "Cendekia University",
    domainLabel: "cendekia.dexskill.demo",
    greeting: "Good morning, Prof. Adi",
    statusLabel: "Higher education · 4 faculties",
    navItems: [
      { icon: "home", label: "Overview", active: true },
      { icon: "layers", label: "Courses" },
      { icon: "graduation", label: "Semesters" },
      { icon: "chart", label: "Grade lock" },
      { icon: "database", label: "CSV sync" },
    ],
    metrics: [
      { label: "Enrolled students", value: "3,420", note: "odd semester" },
      { label: "Credit units mapped", value: "148", note: "SKS catalog" },
      { label: "Draft grade rosters", value: "12", note: "awaiting lock" },
    ],
    activityLabel: "7-day coursework submissions (illustrative)",
    activityBars: [48, 62, 79, 88, 95, 72, 66],
    agenda: [
      { title: "Review: Algorithms CS-204 rubric", meta: "Lecturer grading queue", tag: "Open queue", accent: true },
      { title: "Midterm CBT slot opens 13:30", meta: "Proctored exam session", tag: "Verified ID" },
      { title: "Semester grade report export", meta: "Faculty lock policy", tag: "CSV ready" },
    ],
  },
  training_center: {
    shortLabel: "Training",
    nounPlural: "training centers",
    icon: "calendar",
    orgInitials: "KL",
    orgName: "Karya LPK Studio",
    domainLabel: "karya.dexskill.demo",
    greeting: "Good morning, Hendra",
    statusLabel: "Training center · 6 active batches",
    navItems: [
      { icon: "home", label: "Overview", active: true },
      { icon: "users", label: "Batches" },
      { icon: "video", label: "Live lab" },
      { icon: "shield", label: "Certificates" },
      { icon: "credit-card", label: "Commerce" },
    ],
    metrics: [
      { label: "Active participants", value: "620", note: "6 live batches" },
      { label: "Practical attendance", value: "91%", note: "verified log" },
      { label: "Ready to certify", value: "38", note: "rules passed" },
    ],
    activityLabel: "7-day cohort lab hours (illustrative)",
    activityBars: [64, 72, 85, 92, 88, 76, 84],
    agenda: [
      { title: "Batch 14: Cloud ops capstone", meta: "Trainer rubric review", tag: "Evaluate", accent: true },
      { title: "Live lab check-in at 18:30", meta: "Asia/Jakarta · Room B", tag: "Mandatory" },
      { title: "Issue verifiable certificates", meta: "Public token verification", tag: "38 eligible" },
    ],
  },
  corporate: {
    shortLabel: "Corporate",
    nounPlural: "companies",
    icon: "building",
    orgInitials: "MT",
    orgName: "Meridian Logistics",
    domainLabel: "learn.meridian.demo",
    greeting: "Good morning, Sinta",
    statusLabel: "Corporate L&D · 5 branches",
    navItems: [
      { icon: "home", label: "Overview", active: true },
      { icon: "workflow", label: "SOP paths" },
      { icon: "users", label: "Teams" },
      { icon: "chart", label: "Compliance" },
      { icon: "settings", label: "Automation" },
    ],
    metrics: [
      { label: "Active employees", value: "2,150", note: "5 regional hubs" },
      { label: "SOP compliance", value: "88%", note: "Q4 target 95%" },
      { label: "Due this week", value: "41", note: "mandatory paths" },
    ],
    activityLabel: "7-day SOP sign-offs (illustrative)",
    activityBars: [70, 78, 84, 80, 94, 52, 60],
    agenda: [
      { title: "Assign: Cold-chain safety SOP v3", meta: "Warehouse operations", tag: "Track due", accent: true },
      { title: "Branch competency audit", meta: "Supervisor scoped view", tag: "Export ready" },
      { title: "Automated overdue reminder", meta: "Active rule · audited", tag: "Enabled" },
    ],
  },
  creator: {
    shortLabel: "Creator",
    nounPlural: "creators",
    icon: "credit-card",
    orgInitials: "AK",
    orgName: "Aksara Craft",
    domainLabel: "aksara.dexskill.demo",
    greeting: "Good morning, Nadia",
    statusLabel: "Creator academy · storefront live",
    navItems: [
      { icon: "home", label: "Overview", active: true },
      { icon: "book", label: "Courses" },
      { icon: "credit-card", label: "Storefront" },
      { icon: "users", label: "Cohorts" },
      { icon: "shield", label: "Certificates" },
    ],
    metrics: [
      { label: "Active customers", value: "940", note: "3 paid tracks" },
      { label: "Cohort finish rate", value: "79%", note: "last 60 days" },
      { label: "Pending orders", value: "7", note: "awaiting receipt" },
    ],
    activityLabel: "7-day lesson completions (illustrative)",
    activityBars: [58, 66, 74, 86, 90, 82, 77],
    agenda: [
      { title: "Editorial UI Cohort 05", meta: "Public storefront listing", tag: "Open seats", accent: true },
      { title: "Weekly critique room at 20:00", meta: "Mentor live Q&A", tag: "Live room" },
      { title: "Portfolio feedback queue", meta: "14 customer submissions", tag: "Review" },
    ],
  },
  community: {
    shortLabel: "Community",
    nounPlural: "communities",
    icon: "users",
    orgInitials: "KB",
    orgName: "Komunitas Belajar",
    domainLabel: "komunitas.dexskill.demo",
    greeting: "Good morning, Laras",
    statusLabel: "Community · 12 study groups",
    navItems: [
      { icon: "home", label: "Overview", active: true },
      { icon: "users", label: "Groups" },
      { icon: "calendar", label: "Events" },
      { icon: "book", label: "Classes" },
      { icon: "flag", label: "Moderation" },
    ],
    metrics: [
      { label: "Active members", value: "1,290", note: "12 study groups" },
      { label: "Event RSVP rate", value: "84%", note: "this week" },
      { label: "Moderation queue", value: "3", note: "open reports" },
    ],
    activityLabel: "7-day group discussions (illustrative)",
    activityBars: [60, 74, 68, 82, 93, 89, 86],
    agenda: [
      { title: "Open study circle at 19:30", meta: "Frontend architecture group", tag: "Join room", accent: true },
      { title: "Opt-in leaderboard digest", meta: "Privacy-first points", tag: "Scheduled" },
      { title: "Moderation review queue", meta: "3 flagged thread replies", tag: "Mod queue" },
    ],
  },
};

export const PROOF_ICONS: IconName[] = ["building", "layers", "shield"];
