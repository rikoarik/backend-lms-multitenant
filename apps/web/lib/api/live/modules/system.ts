/**
 * SY-01 (access) and SY-02 (recovery) — system state screens.
 *
 * Owner: Lead. These are the screens that must render when something already
 * went wrong, so they cannot depend on an API call: the whole point is that the
 * request failed. Everything below is static UI copy plus whatever verified
 * facts the caller already has (reason code, tenant name, account email).
 *
 * No server data is invented: the detail rows state what was checked and what
 * the caller's own context proves. They do not carry fake invoice numbers,
 * quota figures or session ids — the demo version used to; the live version
 * must not.
 */
import type { ScreenLoaderMap } from "../screens";
import type { ScreenPayloads } from "../../ports";
import type { ActionLinkVM, StatusTone } from "../../types";
import type { SystemReason } from "../../types";

interface Copy {
  eyebrow: string;
  title: string;
  description: string;
  tone: StatusTone;
  detail: { label: string; value: string }[];
  primary: ActionLinkVM;
  secondary?: ActionLinkVM;
  help: string;
}

const ACCESS: SystemReason[] = ["no_access", "module_disabled", "quota", "restricted", "suspended"];
const RECOVERY: SystemReason[] = ["offline", "error", "reconnect", "not_found", "update_required"];

function asReason(value: string | undefined, allowed: SystemReason[]): SystemReason {
  return allowed.find((reason) => reason === value) ?? allowed[0]!;
}

function copyFor(reason: SystemReason, tenantName: string | undefined, account: string | undefined): Copy {
  const workspace = tenantName ?? "this workspace";
  const who = account ?? "your account";
  switch (reason) {
    case "no_access":
      return {
        eyebrow: "Access",
        title: "This workspace is not available to your account",
        description:
          "Your membership may have been removed, the link may belong to another organization, or your role no longer includes this area.",
        tone: "neutral",
        detail: [
          { label: "Checked account", value: who },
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
        title: "This module is not enabled for the workspace",
        description: `${workspace} has not activated this module. Existing records are unaffected.`,
        tone: "info",
        detail: [
          { label: "Workspace", value: workspace },
          { label: "Decision", value: "Module not entitled" },
          { label: "Who can enable", value: "Owner or authorized administrator" },
        ],
        primary: { label: "View module catalog", href: "/t/…/modules", kind: "primary" },
        help: "Enabling a module never deletes historical access.",
      };
    case "quota":
      return {
        eyebrow: "Plan limit",
        title: "A plan limit was reached for this period",
        description:
          "The workspace used an included allowance. Manual work remains available where the plan allows it.",
        tone: "warning",
        detail: [
          { label: "Workspace", value: workspace },
          { label: "Decision", value: "Included allowance exhausted" },
          // The actual counter is served by the owning module, not this page.
          { label: "Exact usage", value: "Open the usage screen for the metered figure" },
        ],
        primary: { label: "Review usage", href: "/t/…/billing/usage", kind: "primary" },
        help: "This build never charges for an overage or buys an add-on automatically.",
      };
    case "restricted":
      return {
        eyebrow: "Billing restriction",
        title: "Some actions are restricted while billing is unresolved",
        description:
          "Existing records stay visible. Publishing, new enrollments and paid provider actions are restricted until billing is resolved.",
        tone: "warning",
        detail: [
          { label: "Workspace", value: workspace },
          { label: "Restriction", value: "Publish and enrollment" },
          { label: "Invoice detail", value: "Open billing for the server's figures" },
        ],
        primary: { label: "Open billing", href: "/t/…/billing", kind: "primary" },
        help: "Data is retained during restriction; nothing is deleted for non-payment.",
      };
    case "suspended":
      return {
        eyebrow: "Workspace suspended",
        title: "This workspace is suspended",
        description:
          "Owners can review billing and request restoration. Learners keep read-only access to the records their policy allows.",
        tone: "danger",
        detail: [
          { label: "Workspace", value: workspace },
          { label: "Decision", value: "Workspace suspended" },
          { label: "Data retention", value: "Active per policy" },
        ],
        primary: { label: "Open billing", href: "/t/…/billing", kind: "danger" },
        help: "Suspension is not deletion. A restore request is reviewed and audited.",
      };
    case "not_found":
      return {
        eyebrow: "Not found",
        title: "We could not find that page",
        description:
          "The link may be incomplete or the resource may have moved. No private details are shown for unknown identifiers.",
        tone: "neutral",
        detail: [
          { label: "Authorized result", value: "Nothing to display" },
        ],
        primary: { label: "Return to workspace", href: "/t/…/learn", kind: "primary" },
        secondary: { label: "Go to account", href: "/account/profile", kind: "secondary" },
        help: "If you followed a shared link, ask the sender to check its workspace.",
      };
    case "offline":
      return {
        eyebrow: "Connection",
        title: "You are offline",
        description:
          "Nothing is saved, submitted or marked complete until the connection returns. An active assessment keeps its server timer.",
        tone: "warning",
        detail: [
          { label: "Network", value: "Unreachable" },
          { label: "Pending changes", value: "None sent" },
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
          { label: "Room", value: "Token expired" },
          { label: "Recording", value: "Unchanged by this page" },
          // The real attempt counter belongs to the live module.
          { label: "Attempts", value: "Shown in the live room" },
        ],
        primary: { label: "Reconnect now", kind: "primary" },
        secondary: { label: "Leave and return later", href: "/t/…/learn/schedule", kind: "secondary" },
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
          { label: "Action", value: "Reload required" },
          { label: "Unsaved work", value: "Preserved locally where supported" },
        ],
        primary: { label: "Reload application", kind: "primary" },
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
          { label: "Retry", value: "Safe · idempotent read" },
        ],
        primary: { label: "Try again", kind: "primary" },
        secondary: { label: "Return to workspace", href: "/t/…/overview", kind: "secondary" },
        help: "If this repeats, share the reference with support. Never include passwords.",
      };
  }
}

const STEPS: Record<string, ScreenPayloads["SY-02"]["steps"]> = {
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

/**
 * These screens render without a session on purpose: a signed-out user hitting
 * `/status/access` must still see the reason. The caller passes `reason` (from
 * the query string) and optionally the account email it already knows.
 */
export const loaders: ScreenLoaderMap = {
  "SY-01": (query) => {
    const reason = asReason(query?.reason, ACCESS);
    const tenant = query?.tenantSlug ? { name: query.tenantSlug } : undefined;
    const copy = copyFor(reason, tenant?.name, undefined);
    return Promise.resolve({
      reason,
      eyebrow: copy.eyebrow,
      title: copy.title,
      description: copy.description,
      tone: copy.tone,
      contextLabel: tenant?.name ? `${tenant.name} · access check` : "Workspace access check",
      tenantName: tenant?.name,
      details: copy.detail,
      primary: copy.primary,
      secondary: copy.secondary,
      helpText: copy.help,
    } satisfies ScreenPayloads["SY-01"]);
  },

  "SY-02": (query) => {
    const reason = asReason(query?.reason, RECOVERY);
    const tenant = query?.tenantSlug ? { name: query.tenantSlug } : undefined;
    const copy = copyFor(reason, tenant?.name, undefined);
    return Promise.resolve({
      reason,
      eyebrow: copy.eyebrow,
      title: copy.title,
      description: copy.description,
      tone: copy.tone,
      contextLabel: tenant?.name ? `${tenant.name} · recovery` : "Recovery check",
      tenantName: tenant?.name,
      details: copy.detail,
      primary: copy.primary,
      secondary: copy.secondary,
      helpText: copy.help,
      steps: STEPS[reason] ?? STEPS.error!,
      checkedAt: new Date().toISOString(),
    } satisfies ScreenPayloads["SY-02"]);
  },
};
