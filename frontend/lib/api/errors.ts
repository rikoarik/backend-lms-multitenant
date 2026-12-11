import type { PortErrorCode } from "./types";

/** Typed port failure. UI maps codes to distinct states; never a silent fallback. */
export class PortError extends Error {
  readonly code: PortErrorCode;
  readonly retryable: boolean;
  readonly requestId?: string;

  constructor(code: PortErrorCode, message: string, options?: { retryable?: boolean; requestId?: string }) {
    super(message);
    this.name = "PortError";
    this.code = code;
    this.retryable = options?.retryable ?? (code === "timeout" || code === "offline" || code === "error");
    this.requestId = options?.requestId;
  }
}

export function isPortError(error: unknown): error is PortError {
  return error instanceof PortError;
}

export const portErrorCopy: Record<PortErrorCode, { title: string; description: string; action: string }> = {
  session_expired: {
    title: "Session expired",
    description: "Your session expired; sign in again.",
    action: "Sign in",
  },
  denied: {
    title: "You do not have access to this area",
    description:
      "Your current role or branch scope does not include this page. Ask an administrator if you need access.",
    action: "Return to your workspace",
  },
  not_found: {
    title: "This item is no longer available",
    description:
      "It may have been moved, archived or removed, or the link may be incomplete. No private details can be shown.",
    action: "Go back",
  },
  timeout: {
    title: "The request took too long",
    description: "The service did not answer in time. Your previous screen is unchanged and no action was submitted twice.",
    action: "Try again",
  },
  offline: {
    title: "You are offline",
    description: "Check your connection. Cached page structure is shown, but nothing is saved or submitted until you reconnect.",
    action: "Reconnect",
  },
  error: {
    title: "Something went wrong",
    description: "The request failed before it was confirmed. Your input has been preserved where possible.",
    action: "Try again",
  },
  quota: {
    title: "Plan limit reached",
    description: "This action is outside the current plan or add-on quota. Existing content remains available.",
    action: "View usage",
  },
  suspended: {
    title: "Workspace access is suspended",
    description: "The organization cannot use this area while its subscription is suspended. Owners can review billing.",
    action: "Open billing",
  },
  unavailable: {
    title: "Live services are not configured",
    description: "This build has no live API connection and deliberately does not fall back to synthetic data.",
    action: "Contact support",
  },
};
