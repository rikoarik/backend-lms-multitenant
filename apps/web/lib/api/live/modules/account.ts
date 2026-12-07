/**
 * Account-level screens: AU-01 (sign-in shell) and AU-02 (profile).
 * Owner: Lead (unassigned in the team split).
 *
 * AU-01 payload is UI configuration, not business data: product name, support
 * address, which variants are reachable, and (in demo builds only) seeded demo
 * accounts. A live build has no demo credentials, so those fields are empty.
 *
 * AU-02 is backed only by `GET /auth/me`. There is no preferences, session-
 * device, export or deletion endpoint in the contract, so those panels report
 * what the API actually does instead of showing demo data.
 */
import { PortError } from "../../errors";
import type { ScreenLoaderMap } from "../screens";
import type { ActionPort, ScreenPayloads } from "../../ports";
import { getSession, initialsOf, withSession } from "../session";

const VARIANTS: ScreenPayloads["AU-01"]["variant"][] = [
  "sign-in",
  "mfa",
  "reset-request",
  "reset-confirm",
  "expired",
];

function asVariant(value: string | undefined): ScreenPayloads["AU-01"]["variant"] {
  return VARIANTS.find((variant) => variant === value) ?? "sign-in";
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
          ? "Enter the 6-digit code from your authenticator app. Multi-factor enrollment is not enabled in this build."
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
      const session = await getSession();
      if (!session) {
        throw new PortError("unavailable", "Sign in to view your account.", { retryable: false });
      }
      const user = session.user;
      return {
        user: {
          ...user,
          initials: user.initials || initialsOf(user.name),
        },
        // No preferences endpoint exists. These are the provisional app defaults
        // recorded in ADR-003, not stored account settings.
        preferences: {
          locale: user.locale,
          timeZone: user.timeZone,
          emailNotifications: false,
          productUpdates: false,
        },
        // `GET /auth/me` returns no device/session list.
        sessions: [],
        dataCategories: [
          "Profile and identity (returned by GET /auth/me)",
          "Workspace memberships (returned by GET /account/workspaces)",
          "Session devices, export jobs and deletion requests are not exposed by this API yet, so none are shown.",
        ],
      } satisfies ScreenPayloads["AU-02"];
    }, "Your account could not be loaded."),
};
export const actions: Partial<ActionPort> = {};
