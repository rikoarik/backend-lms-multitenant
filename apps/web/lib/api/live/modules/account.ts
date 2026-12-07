/**
 * Account-level screens and actions: AU-01 (sign-in shell), AU-02 (profile,
 * preferences, sessions, deletion request) and AU-03 (workspaces and
 * invitations).
 *
 * Owner: Team Account & Auth.
 *
 * AU-01 is UI configuration only. AU-02 is backed by
 * `GET /auth/me`, `GET|PUT /account/preferences`, `GET /account/sessions`,
 * `DELETE /account/sessions/{id}` and `GET|POST /account/deletion-request`.
 * AU-03 is backed by `GET /account/workspaces`, `GET /account/invitations` and
 * `POST /tenant-invitations/{id}/decline`.
 *
 * Honesty rules applied here:
 * - the API records no parsed user agent or geolocation, so those cells say so;
 * - a deletion request is reported with its recorded status, never as "deleted";
 * - MFA verification stays unimplemented because the provider flow is A13/G1.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { ApiError, liveApi, readToken, toPortError } from "../client";
import { getSession, initialsOf, mapUser, withSession } from "../session";
import { humanize } from "../shared";
import type { InvitationVM, SessionDeviceVM } from "../../types";

const VARIANT: ScreenPayloads["AU-01"]["variant"][] = [
  "sign-in",
  "mfa",
  "reset-request",
  "reset-confirm",
  "expired",
];

function asVariant(value: string | undefined): ScreenPayloads["AU-01"]["variant"] {
  return VARIANT.find((variant) => variant === value) ?? "sign-in";
}

function toSessionVM(session: {
  id: string;
  device: string;
  browser: string;
  location: string;
  lastActiveAt: string;
  createdAt: string;
  current: boolean;
}): SessionDeviceVM {
  return {
    id: session.id,
    // Honest labels for fields this build does not capture. They are not
    // guesses about a device or a place.
    device: session.device.trim() || "Unrecognised device",
    browser: session.browser.trim() || "Not recorded",
    location: session.location.trim() || "Not recorded",
    lastActiveAt: session.lastActiveAt || session.createdAt,
    current: session.current,
  };
}

export const loaders: ScreenLoaderMap = {
  "AU-01": (query) => {
    const variant = asVariant(query?.tab);
    return Promise.resolve({
      variant,
      // Provisional product copy; the final name is a G1 branding decision.
      productName: "Dexotic LMS",
      supportEmail: "support@dexotic.example",
      mfaHint:
        variant === "mfa"
          ? "Multi-factor enrollment and verification require an approved identity provider (A13). No code can be verified in this build."
          : undefined,
      // Live builds expose no demo credentials.
      demoResetToken: "",
      demoAccounts: [],
      notice:
        variant === "expired" ? "Your session expired. Sign in again to continue." : undefined,
    } satisfies ScreenPayloads["AU-01"]);
  },

  "AU-02": () =>
    withSession(async () => {
      if (!readToken()) {
        throw new PortError("unavailable", "Sign in to view your account.", { retryable: false });
      }
      const [me, preferencesData, sessionsData, deletionData] = await Promise.all([
        liveApi.me(),
        liveApi.accountPreferences(),
        liveApi.accountSessions(),
        liveApi.accountDeletionRequest(),
      ]);
      const user = mapUser(me.user);
      const preferences = preferencesData.preferences;
      const deletion = deletionData.request;

      return {
        user: {
          ...user,
          // The saved preference is the server truth for this screen; the
          // session VM's provisional defaults must not override it.
          locale: preferences.locale === "en" ? "en" : "id",
          timeZone: preferences.timeZone,
          initials: user.initials || initialsOf(user.name),
        },
        preferences: {
          locale: preferences.locale === "en" ? "en" : "id",
          timeZone: preferences.timeZone,
          emailNotifications: preferences.emailNotifications,
          productUpdates: preferences.productUpdates,
        },
        sessions: sessionsData.sessions.map(toSessionVM),
        // No export endpoint exists yet, so no export job is claimed.
        exportRequest: undefined,
        deletionRequest:
          deletion && (deletion.status === "pending_verification" || deletion.status === "scheduled")
            ? { status: deletion.status, requestedAt: deletion.requestedAt }
            : undefined,
        dataCategories: [
          "Profile and verified email (GET /auth/me)",
          "Display and notification preferences (GET /account/preferences)",
          "Active sessions (GET /account/sessions)",
          "Workspace memberships (GET /account/workspaces)",
          "Recorded deletion request (GET /account/deletion-request)",
        ],
      } satisfies ScreenPayloads["AU-02"];
    }, "Your account could not be loaded."),

  "AU-03": () =>
    withSession(async () => {
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to view your workspaces.", { retryable: false });
      }
      const data = await liveApi.accountInvitations();
      const invitations: InvitationVM[] = data.invitations.map((invitation) => ({
        id: invitation.id,
        tenantName: invitation.tenantName,
        slug: invitation.slug,
        preset: invitation.preset as InvitationVM["preset"],
        // The inviter profile is not readable by a non-member, so the API
        // returns no name and the screen says so instead of inventing one.
        invitedBy: invitation.invitedBy.trim() || "Not disclosed",
        role: humanize(invitation.role),
        expiresAt: invitation.expiresAt,
        status: invitation.status,
      }));
      return {
        memberships: session.memberships,
        invitations,
        // No last-used projection exists for a workspace yet.
        recentTenants: [],
        canCreate: true,
      } satisfies ScreenPayloads["AU-03"];
    }, "Your workspaces could not be loaded."),
};

export const actions: Partial<ActionPort> = {
  updatePreferences: async (input) => {
    try {
      await liveApi.updateAccountPreferences(input);
      return {
        status: "saved",
        message: "Preferences saved. The interface language applies immediately.",
      };
    } catch (error) {
      if (error instanceof ApiError && (error.status === 400 || error.status === 403)) {
        return { status: "error", message: error.message };
      }
      throw toPortError(error, "Preferences could not be saved.");
    }
  },

  revokeSession: async (input) => {
    try {
      await liveApi.revokeAccountSession(input.sessionId);
      return {
        status: "revoked",
        message: "Session revoked. That token can no longer authenticate a request.",
      };
    } catch (error) {
      if (error instanceof ApiError && [400, 403, 404, 409].includes(error.status)) {
        return { status: "error", message: error.message };
      }
      throw toPortError(error, "The session could not be revoked.");
    }
  },

  requestAccountDeletion: async (input) => {
    try {
      const { request } = await liveApi.requestAccountDeletion(input.confirmation);
      if (!request) {
        return { status: "error", message: "The API returned no deletion request record." };
      }
      if (request.status === "scheduled") {
        return {
          status: "scheduled",
          message: "Deletion is scheduled according to the approved retention policy.",
        };
      }
      return {
        status: "recorded",
        message:
          `Deletion request recorded with status ${humanize(request.status)}. ` +
          "Nothing has been deleted: the retention and verification decision is still pending.",
      };
    } catch (error) {
      if (error instanceof ApiError && (error.status === 400 || error.status === 403)) {
        return { status: "error", message: error.message };
      }
      throw toPortError(error, "The deletion request could not be recorded.");
    }
  },

  declineInvitation: async (invitationId) => {
    try {
      await liveApi.declineInvitation(invitationId);
      return { status: "declined", message: "Invitation declined. The workspace was not joined." };
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 404) {
          return { status: "expired", message: error.message };
        }
        if (error.status === 400) {
          return { status: "expired", message: error.message };
        }
        if (error.status === 403) {
          throw toPortError(error, "Only the invited address can decline this invitation.");
        }
      }
      throw toPortError(error, "The invitation could not be declined.");
    }
  },
};
