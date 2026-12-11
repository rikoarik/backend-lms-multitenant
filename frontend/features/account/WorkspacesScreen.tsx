"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import type { InvitationVM, MembershipVM, WorkspacesPayload } from "@/lib/api/types";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { formatDate, formatDateTime } from "@/lib/format";
import { actionErrorMessage } from "@/lib/api/action-error";
import { useI18n } from "@/lib/i18n/provider";
import { PRESET_LABELS } from "@/lib/navigation";
import { setupHref } from "@/lib/auth-entry";
import styles from "./account.module.css";

const LIFECYCLE_LABEL: Record<MembershipVM["lifecycle"], string> = {
  provisioning: "Provisioning",
  trial: "Trial",
  active: "Active",
  past_due: "Past due",
  restricted: "Restricted",
  suspended: "Suspended",
  archived: "Archived",
};

const ROLE_LABEL: Record<string, string> = {
  owner: "Owner",
  admin: "Admin",
  branch_admin: "Branch admin",
  instructor: "Instructor",
  evaluator: "Evaluator",
  finance: "Finance",
  moderator: "Moderator",
  guardian: "Guardian",
  learner: "Learner",
};

const MODE_DISPLAY: Record<string, string> = {
  manage: "Manage",
  teach: "Teach",
  learn: "Learn",
};

function lifecycleTone(
  lifecycle: MembershipVM["lifecycle"],
): "success" | "warning" | "danger" | "neutral" | "info" {
  if (lifecycle === "active") return "success";
  if (lifecycle === "trial") return "info";
  if (lifecycle === "past_due" || lifecycle === "restricted") return "warning";
  if (lifecycle === "suspended" || lifecycle === "archived") return "danger";
  return "neutral";
}

export function WorkspacesScreen() {
  const { data, status, error, reload } = useScreenData("AU-03");
  const [notice, setNotice] = useState<{ tone: "success" | "danger" | "info"; text: string } | null>(null);
  return (
    <div>
      {notice ? (
        <div style={{ marginBottom: "var(--space-4)" }}>
          <Alert tone={notice.tone}>{notice.text}</Alert>
        </div>
      ) : null}
      {status === "loading" ? (
        <LoadingState label="Loading workspaces" />
      ) : status === "error" || !data ? (
        <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />
      ) : (
        <WorkspacesContent data={data} reload={reload} onNotice={setNotice} />
      )}
    </div>
  );
}

function WorkspacesContent({ data, reload, onNotice }: { data: WorkspacesPayload; reload: () => void; onNotice: (notice: { tone: "success" | "danger" | "info"; text: string }) => void }) {
  const { t, locale } = useI18n();
  const ports = usePorts();
  const router = useRouter();
  const { activeMembership, switchTenant, refreshSession, busy, isDemo } = useApp();
  const [pendingInvite, setPendingInvite] = useState<string | null>(null);

  const openWorkspace = async (membership: MembershipVM) => {
    onNotice({ tone: "info", text: "Opening workspace…" });
    try {
      await switchTenant(membership.tenantId);
      const route = membership.modes.includes("manage")
        ? "overview"
        : membership.modes.includes("teach")
          ? "teach"
          : "learn";
      router.push(`/t/${membership.slug}/${route}`);
    } catch (error) {
      onNotice({
        tone: "danger",
        text: actionErrorMessage(error, "The workspace could not be opened. Your current scope is unchanged."),
      });
    }
  };

  const respond = async (invitation: InvitationVM, accept: boolean) => {
    setPendingInvite(invitation.id);
    onNotice({ tone: "info", text: "Opening workspace…" });
    try {
      const result = accept
        ? await ports.actions.acceptInvitation(invitation.id)
        : await ports.actions.declineInvitation(invitation.id);
      onNotice({ tone: result.status === "expired" ? "danger" : "success", text: result.message });
      // Accepting adds a membership server-side; refresh the app session so the
      // new workspace is usable without signing in again.
      if (accept) await refreshSession().catch(() => undefined);
      reload();
    } catch (error) {
      onNotice({ tone: "danger", text: actionErrorMessage(error, "The invitation response could not be recorded.") });
    } finally {
      setPendingInvite(null);
    }
  };

  const pendingCount = data.invitations.filter((item) => item.status === "pending").length;

  return (
    <div className={styles.page}>
      <PageHeader
        title="Workspaces & invitations"
        description={isDemo ? t("{membershipsCount} {membershipWord} · {pendingCount} pending {invitationWord}", {
          membershipsCount: data.memberships.length,
          membershipWord: data.memberships.length === 1 ? t("membership") : t("memberships"),
          pendingCount,
          invitationWord: pendingCount === 1 ? t("invitation") : t("invitations"),
        }) : t("{membershipsCount} {membershipWord}", {
          membershipsCount: data.memberships.length,
          membershipWord: data.memberships.length === 1 ? t("membership") : t("memberships"),
        })}
        actions={data.canCreate ? (
          <ButtonLink href="/onboarding/setup" variant="primary" icon="plus">
            Create workspace
          </ButtonLink>
        ) : !isDemo ? (
          <ButtonLink href={setupHref} variant="secondary">Verify your email</ButtonLink>
        ) : undefined}
      />

      <section aria-labelledby="memberships-title">
        <h2 id="memberships-title" className={styles.sectionTitle}>
          {t("Your memberships")}
        </h2>
        <div className={styles.membershipGrid}>
          {data.memberships.map((membership) => {
            const current = membership.tenantId === activeMembership?.tenantId;
            return (
              <article key={membership.tenantId} className={current ? styles.membershipCurrent : styles.membership}>
                <div className={styles.membershipHead}>
                  <span className={styles.memberLogo} style={{ background: membership.brand.accent ?? undefined, color: membership.brand.foreground }}>
                    {membership.brand.logoInitials}
                  </span>
                  <div>
                    <h3 className={styles.membershipName}>{membership.tenantName}</h3>
                    <p className={styles.membershipMeta}>
                      {t(membership.planName)} · {membership.branches.length}{" "}
                      {membership.branches.length === 1 ? t("branch") : t("branches")}
                    </p>
                  </div>
                  {current ? <Badge tone="accent">Current</Badge> : null}
                </div>
                <div className={styles.badgeRow}>
                  <Badge tone={lifecycleTone(membership.lifecycle)}>{LIFECYCLE_LABEL[membership.lifecycle]}</Badge>
                  <Badge tone="neutral">{PRESET_LABELS[membership.preset]}</Badge>
                </div>
                <p className={styles.membershipMeta}>
                  {t("Roles: {roles} · Modes: {modes}", {
                    roles: membership.roles.map((role) => t(ROLE_LABEL[role] ?? role)).join(", "),
                    modes: membership.modes.map((mode) => t(MODE_DISPLAY[mode] ?? mode)).join(", "),
                  })}
                </p>
                {membership.trialEndsAt ? (
                  <p className={styles.membershipMeta}>
                    {t("Trial ends {date}", { date: formatDate(membership.trialEndsAt, locale) })}
                  </p>
                ) : null}
                <div className={styles.actions}>
                  <Button
                    variant={current ? "secondary" : "primary"}
                    size="sm"
                    loading={busy}
                    onClick={() => void openWorkspace(membership)}
                  >
                    {current ? "Go to workspace" : "Open workspace"}
                  </Button>
                </div>
              </article>
            );
          })}
          {data.memberships.length === 0 ? (
            <Card title="No memberships">
              <p className={styles.dataText}>
                {t(
                  "Your account exists globally but has no active organization membership. Use an invitation or create a workspace.",
                )}
              </p>
            </Card>
          ) : null}
        </div>
      </section>

      <section aria-labelledby="invitations-title">
        <h2 id="invitations-title" className={styles.sectionTitle}>
          {t("Invitations")}
        </h2>
        <div className={styles.stack}>
          {data.invitations.map((invitation) => (
            <Card key={invitation.id} className={styles.invitation}>
              <div className={styles.invitationRow}>
                <div>
                  <p className={styles.membershipName}>{invitation.tenantName}</p>
                  <p className={styles.membershipMeta}>
                    {t("Invited by {by} as {role} · expires {at}", {
                      by: invitation.invitedBy,
                      role: t(invitation.role),
                      at: formatDateTime(invitation.expiresAt, locale),
                    })}
                  </p>
                </div>
                <Badge tone={invitation.status === "accepted" ? "success" : invitation.status === "pending" ? "warning" : "neutral"}>
                  {invitation.status}
                </Badge>
                <div className={styles.actions}>
                  <Button
                    size="sm"
                    variant="primary"
                    loading={pendingInvite === invitation.id}
                    disabled={invitation.status !== "pending"}
                    disabledReason={
                      invitation.status === "expired"
                        ? "This invitation expired; ask for a new one."
                        : invitation.status === "accepted"
                          ? "This invitation was already accepted."
                          : undefined
                    }
                    onClick={() => void respond(invitation, true)}
                  >
                    Accept
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={invitation.status !== "pending" || pendingInvite === invitation.id}
                    onClick={() => void respond(invitation, false)}
                  >
                    Decline
                  </Button>
                </div>
              </div>
            </Card>
          ))}
          {data.invitations.length === 0 ? (
            <p className={styles.dataText}>{t(isDemo
              ? "No invitations. New invitations appear after an administrator verifies your email."
              : "No pending invitations. This list only shows invitations addressed to your verified email.")}</p>
          ) : null}
        </div>
      </section>

      <section aria-labelledby="recent-title">
        <h2 id="recent-title" className="visually-hidden">
          {t("Recent workspaces")}
        </h2>
        <Card title="Recent workspaces">
          <ul className={styles.recentList}>
            {data.recentTenants.map((tenant) => (
              <li key={tenant.tenantId} className={styles.recentItem}>
                <span>{tenant.name}</span>
                <span className={styles.recentMeta}>
                  {t("Last used {at}", { at: formatDateTime(tenant.lastUsedAt, locale) })}
                </span>
                <Button
                  size="sm"
                  variant="tertiary"
                  disabled={!data.memberships.some((membership) => membership.slug === tenant.slug)}
                  disabledReason="This recent workspace is not an active membership."
                  onClick={() => {
                    const membership = data.memberships.find((item) => item.slug === tenant.slug);
                    if (membership) void openWorkspace(membership);
                  }}
                >
                  Open
                </Button>
              </li>
            ))}
          </ul>
        </Card>
      </section>
    </div>
  );
}
