import type { ActionLinkVM, RecoveryPayload, StatusTone, SystemReason, SystemStatePayload } from "@/lib/api/types";

interface SystemCopy {
  eyebrow: string;
  title: string;
  description: string;
  tone: StatusTone;
  detail: { label: string; value: string }[];
  primary: ActionLinkVM;
  secondary?: ActionLinkVM;
  help: string;
}

interface SystemContext {
  slug?: string;
  account?: string;
}

export function buildSystemState(reason: SystemReason, tenantName?: string, context?: SystemContext): SystemStatePayload {
  const copy = copies(reason, tenantName, context);
  return {
    reason,
    eyebrow: copy.eyebrow,
    title: copy.title,
    description: copy.description,
    tone: copy.tone,
    contextLabel: tenantName ? `${tenantName} · access check` : "Workspace access check",
    tenantName,
    details: copy.detail,
    primary: copy.primary,
    secondary: copy.secondary,
    helpText: copy.help,
    requestId: reason === "error" ? "req_demo_8f31" : undefined,
  };
}

export function buildRecoveryState(reason: SystemReason, tenantName?: string, context?: SystemContext): RecoveryPayload {
  const base = buildSystemState(reason, tenantName, context);
  const stepsByReason: Record<string, RecoveryPayload["steps"]> = {
    offline: [
      { label: "Local cache loaded", state: "done" },
      { label: "Network connection", state: "pending" },
      { label: "Changes synced", state: "pending" },
    ],
    reconnect: [
      { label: "Session token expired", state: "done" },
      { label: "Re-establish connection", state: "active" },
      { label: "Restore live controls", state: "pending" },
    ],
    error: [
      { label: "Request sent", state: "done" },
      { label: "Server response failed", state: "done" },
      { label: "Safe retry available", state: "active" },
    ],
    not_found: [
      { label: "Link resolved", state: "done" },
      { label: "Resource lookup", state: "done" },
      { label: "No authorized result", state: "done" },
    ],
    update_required: [
      { label: "Version check", state: "done" },
      { label: "Update required", state: "active" },
      { label: "Reload application", state: "pending" },
    ],
  };
  return {
    ...base,
    steps: stepsByReason[reason] ?? stepsByReason.error ?? [],
    checkedAt: "2026-12-03T08:59:00+07:00",
    lastSyncedAt: "2026-12-03T08:41:00+07:00",
  };
}

function copies(reason: SystemReason, tenantName?: string, context?: SystemContext): SystemCopy {
  const workspace = tenantName ?? "this workspace";
  const ws = context?.slug ? `/t/${context.slug}` : "/t/nusantara";
  const account = context?.account ?? "your account";
  switch (reason) {
    case "no_access":
      return {
        eyebrow: "Access",
        title: "This workspace isn't available to your account",
        description:
          "Your membership may have been removed, the link may belong to another organization, or your role no longer includes this area.",
        tone: "neutral",
        detail: [
          { label: "Checked account", value: account },
          { label: "Requested resource", value: "Tenant workspace" },
          { label: "Decision", value: "No active membership" },
        ],
        primary: { label: "Switch workspace", href: "/account/workspaces", kind: "primary" },
        secondary: { label: "Sign in with another account", href: "/auth/sign-in", kind: "secondary" },
        help: "For privacy, this page does not reveal whether the resource exists.",
      };
    case "module_disabled":
      return {
        eyebrow: "Module not enabled",
        title: "Commerce is not enabled for this workspace",
        description: `${workspace} has not activated this module. Course access and existing records are unaffected.`,
        tone: "info",
        detail: [
          { label: "Module", value: "Commerce" },
          { label: "Plan", value: "Growth (module add-on required)" },
          { label: "Who can enable", value: "Owner or authorized administrator" },
        ],
        primary: { label: "View module catalog", href: `${ws}/modules`, kind: "primary" },
        secondary: { label: "Contact owner", href: `${ws}/settings/audit`, kind: "secondary" },
        help: "Enabling a module never deletes historical access or invoices.",
      };
    case "quota":
      return {
        eyebrow: "Plan limit",
        title: "AI message limit reached for this period",
        description:
          "The workspace used its included AI allowance. Manual learning, grading and authoring remain available.",
        tone: "warning",
        detail: [
          { label: "Used", value: "5,000 of 5,000 messages" },
          { label: "Resets", value: "2027-01-01 (Asia/Jakarta)" },
          { label: "Add-on", value: "AI boost · request required" },
        ],
        primary: { label: "Review usage", href: `${ws}/billing/usage`, kind: "primary" },
        secondary: { label: "Manage plan", href: `${ws}/billing`, kind: "secondary" },
        help: "This demo never charges for an overage or buys an add-on automatically.",
      };
    case "restricted":
      return {
        eyebrow: "Billing restriction",
        title: "Some actions are restricted while the invoice is past due",
        description:
          "Existing learning records remain visible. Publishing, new enrollments and paid provider actions are restricted until billing is resolved.",
        tone: "warning",
        detail: [
          { label: "Invoice", value: "INV-2026-0114 · Rp 3.4 jt" },
          { label: "Due", value: "2026-11-28" },
          { label: "Restriction", value: "Publish and enrollment" },
        ],
        primary: { label: "Open billing", href: `${ws}/billing`, kind: "primary" },
        secondary: { label: "Contact support", href: `${ws}/settings/audit`, kind: "secondary" },
        help: "Data is retained during restriction; nothing is deleted for non-payment.",
      };
    case "suspended":
      return {
        eyebrow: "Workspace suspended",
        title: "This workspace is suspended",
        description:
          "Owners can review billing and request restoration. Learners keep read-only access to records their policy allows.",
        tone: "danger",
        detail: [
          { label: "Reason", value: "Subscription suspended by owner" },
          { label: "Since", value: "2026-11-30" },
          { label: "Data retention", value: "Active per policy" },
        ],
        primary: { label: "Open billing", href: `${ws}/billing`, kind: "danger" },
        secondary: { label: "Contact support", href: `${ws}/settings/audit`, kind: "secondary" },
        help: "Suspension is not deletion. A restore request is reviewed and audited.",
      };
    case "not_found":
      return {
        eyebrow: "Not found",
        title: "We couldn't find that page",
        description:
          "The link may be incomplete or the resource may have moved. No private details are shown for unknown identifiers.",
        tone: "neutral",
        detail: [
          { label: "Requested path", value: "/t/…/learning/…" },
          { label: "Authorized result", value: "Nothing to display" },
        ],
        primary: { label: "Return to workspace", href: `${ws}/learn`, kind: "primary" },
        secondary: { label: "Go to account", href: "/account/profile", kind: "secondary" },
        help: "If you followed a shared link, ask the sender to check its workspace.",
      };
    case "offline":
      return {
        eyebrow: "Connection",
        title: "You're offline",
        description:
          "The page structure is available from cache, but nothing is saved, submitted or marked complete until the connection returns.",
        tone: "warning",
        detail: [
          { label: "Last synced", value: "08:41 (Asia/Jakarta)" },
          { label: "Pending changes", value: "None" },
          { label: "Assessment timer", value: "Server authoritative" },
        ],
        primary: { label: "Try to reconnect", kind: "primary" },
        secondary: { label: "Open account", href: "/account/profile", kind: "secondary" },
        help: "Do not close an active assessment; the server timer continues.",
      };
    case "reconnect":
      return {
        eyebrow: "Live session",
        title: "Reconnecting to the live room",
        description:
          "Audio and video stopped. Chat and recording state are preserved; controls return only after a new room token is verified.",
        tone: "warning",
        detail: [
          { label: "Session", value: "Algebra foundations · Live 3" },
          { label: "Recording", value: "Consent recorded · still active" },
          { label: "Attempt", value: "2 of 3" },
        ],
        primary: { label: "Reconnect now", kind: "primary" },
        secondary: { label: "Leave and return later", href: `${ws}/learn/schedule`, kind: "secondary" },
        help: "A failed token is never replaced by an unscoped guest link.",
      };
    case "update_required":
      return {
        eyebrow: "Application update",
        title: "This version is no longer supported",
        description:
          "Reload to get the current web build. Unsaved drafts are preserved locally where the editor supports recovery.",
        tone: "info",
        detail: [
          { label: "Current build", value: "2026.11.28-demo" },
          { label: "Minimum", value: "2026.12.01" },
          { label: "Drafts at risk", value: "1 unsaved lesson block" },
        ],
        primary: { label: "Reload application", kind: "primary" },
        secondary: { label: "Copy draft to clipboard", kind: "secondary" },
        help: "No assessment result or payment is confirmed by reloading.",
      };
    case "error":
    default:
      return {
        eyebrow: "Request failed",
        title: "Something went wrong while loading this area",
        description:
          "The request failed before it was confirmed. Nothing was submitted twice and your previous screen is unchanged.",
        tone: "danger",
        detail: [
          { label: "Reference", value: "req_demo_8f31" },
          { label: "Failed at", value: "2026-12-03 08:59 (Asia/Jakarta)" },
          { label: "Retry", value: "Safe · idempotent read" },
        ],
        primary: { label: "Try again", kind: "primary" },
        secondary: { label: "Return to workspace", href: `${ws}/overview`, kind: "secondary" },
        help: "If this repeats, share the reference with support. Never include passwords.",
      };
  }
}
