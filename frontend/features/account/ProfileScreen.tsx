"use client";

import Link from "next/link";
import { useState } from "react";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useI18n } from "@/lib/i18n/provider";
import type { AccountProfilePayload, SessionDeviceVM } from "@/lib/api/types";
import { Avatar, Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, PageHeader, DefinitionList } from "@/components/ui/layout";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { Checkbox, Field, Input, Select } from "@/components/ui/forms";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Icon } from "@/components/ui/icons";
import { formatDateTime } from "@/lib/format";
import { actionErrorMessage } from "@/lib/api/action-error";
import styles from "./account.module.css";

export function ProfileScreen() {
  const { data, status, error, reload } = useScreenData("AU-02");
  // Owned above the content so a reload after a mutation cannot unmount the
  // confirmation the user just earned.
  const [notice, setNotice] = useState<{ tone: "success" | "danger"; text: string } | null>(null);
  if (status === "loading") return <LoadingState label="Loading account" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <ProfileContent data={data} reload={reload} notice={notice} setNotice={setNotice} />;
}

function ProfileContent({
  data,
  reload,
  notice,
  setNotice,
}: {
  data: AccountProfilePayload;
  reload: () => void;
  notice: { tone: "success" | "danger"; text: string } | null;
  setNotice: (notice: { tone: "success" | "danger"; text: string } | null) => void;
}) {
  const ports = usePorts();
  const { t, locale, setLocale } = useI18n();
  const [preferences, setPreferences] = useState(data.preferences);
  const [baseline, setBaseline] = useState(data.preferences);
  const [saving, setSaving] = useState(false);
  const [sessionToRevoke, setSessionToRevoke] = useState<SessionDeviceVM | null>(null);
  const [revoking, setRevoking] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState("");
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [revokeError, setRevokeError] = useState<string | null>(null);
  const [exportState, setExportState] = useState<string | null>(null);
  const [exporting, setExporting] = useState(false);

  const savePreferences = async () => {
    setSaving(true);
    setNotice(null);
    try {
      const result = await ports.actions.updatePreferences(preferences);
      setNotice({ tone: result.status === "saved" ? "success" : "danger", text: result.message });
      if (result.status === "saved") setBaseline(preferences);
    } catch (error) {
      setNotice({ tone: "danger", text: actionErrorMessage(error, "Preferences could not be saved.") });
    } finally {
      setSaving(false);
    }
  };

  const revoke = async () => {
    if (!sessionToRevoke) return;
    setRevoking(true);
    setRevokeError(null);
    try {
      const result = await ports.actions.revokeSession({ sessionId: sessionToRevoke.id });
      if (result.status === "revoked") {
        setNotice({ tone: "success", text: result.message });
        setSessionToRevoke(null);
        reload();
      } else {
        setRevokeError(result.message);
      }
    } catch (error) {
      setRevokeError(
        actionErrorMessage(error, "The session could not be revoked. The dialog stays open so you can retry or cancel."),
      );
    } finally {
      setRevoking(false);
    }
  };

  const requestExport = async () => {
    if (exporting) return;
    setExporting(true);
    try {
      const result = await ports.actions.requestAccountExport();
      setExportState(result.message);
      reload();
    } catch (error) {
      setExportState(actionErrorMessage(error, "The export request could not be queued."));
    } finally {
      setExporting(false);
    }
  };

  const requestDeletion = async () => {
    setDeleteError(null);
    try {
      const result = await ports.actions.requestAccountDeletion({ confirmation: deleteConfirm });
      if (result.status === "scheduled" || result.status === "recorded") {
        setNotice({ tone: "success", text: result.message });
        setDeleteOpen(false);
        setDeleteConfirm("");
        reload();
        return;
      }
      setDeleteError(result.message);
    } catch (error) {
      setDeleteError(
        actionErrorMessage(error, "The deletion request could not be recorded. Nothing was scheduled; retry or cancel."),
      );
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Global account"
        title="Profile & preferences"
        description="This account stays consistent across every organization you join. Workspace roles, branding, and permissions are managed inside each organization."
        meta={
          <>
            <Badge tone="neutral">{preferences.locale === "id" ? "Bahasa Indonesia" : "English"}</Badge>
            <span>{data.user.timeZone}</span>
            <span>{t("User ID {id}", { id: data.user.id })}</span>
          </>
        }
      />
      {notice ? <Alert tone={notice.tone}>{notice.text}</Alert> : null}

      <div className={styles.grid}>
        <div className={styles.stack}>
          <Card title="Account" description="Verified identity shown to you only.">
            <div className={styles.identity}>
              <Avatar initials={data.user.initials} size="lg" />
              <div>
                <p className={styles.identityName}>{data.user.name}</p>
                <p className={styles.identityEmail}>{data.user.email}</p>
              </div>
            </div>
          </Card>

          <Card title="Preferences" description="The interface language and date formatting follow this preference. Tenant-authored content keeps the language it was created in.">
            <div className={styles.formGrid}>
              <Field label="Interface language" htmlFor="pref-locale">
                <Select
                  id="pref-locale"
                  value={preferences.locale}
                  onChange={(event) =>
                    { const next = event.target.value === "id" ? "id" : "en"; setPreferences({ ...preferences, locale: next }); setLocale(next); }
                  }
                >
                  <option value="en">English</option>
                  <option value="id">Bahasa Indonesia</option>
                </Select>
              </Field>
              <Field label="Time zone" htmlFor="pref-tz" hint="Deadlines and live sessions use this zone unless the activity specifies another.">
                <Select
                  id="pref-tz"
                  value={preferences.timeZone}
                  onChange={(event) => setPreferences({ ...preferences, timeZone: event.target.value })}
                >
                  <option value="Asia/Jakarta">Asia/Jakarta (WIB)</option>
                  <option value="Asia/Makassar">Asia/Makassar (WITA)</option>
                  <option value="Asia/Jayapura">Asia/Jayapura (WIT)</option>
                  <option value="UTC">UTC</option>
                </Select>
              </Field>
            </div>
            <div className={styles.checkStack}>
              <Checkbox
                id="pref-email"
                label="Email notifications"
                description="Deadline, enrollment and review events. Provider delivery is not connected in this demo."
                checked={preferences.emailNotifications}
                onChange={(event) => setPreferences({ ...preferences, emailNotifications: event.target.checked })}
              />
              <Checkbox
                id="pref-updates"
                label="Product updates"
                description="Occasional product announcements. Consent can be withdrawn here."
                checked={preferences.productUpdates}
                onChange={(event) => setPreferences({ ...preferences, productUpdates: event.target.checked })}
              />
            </div>
            <div className={styles.actions}>
              <Button variant="primary" loading={saving} onClick={() => void savePreferences()}>
                Save preferences
              </Button>
              <Button variant="tertiary" onClick={() => setPreferences(baseline)} disabled={saving}>
                Reset to last saved
              </Button>
            </div>
          </Card>

          <Card
            title="Active sessions"
            description="Revoke anything you do not recognize. The current session must be ended by signing out."
            action={<Badge tone="neutral">{t("{count} shown", { count: data.sessions.length })}</Badge>}
          >
            {data.sessions.length === 0 ? (
              <EmptyState
                icon="users"
                title="No other sessions"
                description="Only this device is signed in. Revoked or expired sessions do not appear."
              />
            ) : (
            <ul className={styles.sessionList}>
              {data.sessions.map((session) => (
                <li key={session.id} className={styles.session}>
                  <div className={styles.sessionHead}>
                    <span className={styles.sessionIcon} aria-hidden="true">
                      <Icon name="monitor" size={20} />
                    </span>
                    <div className={styles.sessionBody}>
                      <p className={styles.sessionTitle}>
                        {session.device} · {session.browser}{" "}
                        {session.current ? <Badge tone="success">This device</Badge> : null}
                        {session.risk ? (
                          <Badge tone="warning" icon="warning">
                            {session.risk.replaceAll("_", " ")}
                          </Badge>
                        ) : null}
                      </p>
                      <p className={styles.sessionMeta}>
                        {t("{location} · last active {at}", {
                          location: session.location,
                          at: formatDateTime(session.lastActiveAt, locale, preferences.timeZone),
                        })}
                      </p>
                    </div>
                    <div>
                      <Button
                        size="sm"
                        variant="secondary"
                        disabled={session.current}
                        disabledReason={session.current ? "Sign out to end the current session." : undefined}
                        onClick={() => setSessionToRevoke(session)}
                      >
                        Revoke
                      </Button>
                    </div>
                  </div>
                </li>
              ))}
            </ul>
            )}
          </Card>

          <Card title="Data & privacy" description="Requests are recorded with a server status. Deletion is not executed by this build.">
            <div className={styles.dataBlock}>
              <div>
                <p className={styles.dataTitle}>{t("Export account data")}</p>
                <p className={styles.dataText}>
                  {t("Included categories: {categories}. A production export is delivered through an authenticated, expiring link.", {
                    categories: data.dataCategories.map((cat) => t(cat)).join(", "),
                  })}
                </p>
              </div>
              <div>
                {data.exportRequest ? (
                  <Badge tone="info">
                    {t("{status} · requested {at}", {
                      status: t(data.exportRequest.status),
                      at: formatDateTime(data.exportRequest.requestedAt, locale, preferences.timeZone),
                    })}
                  </Badge>
                ) : null}
                <Button size="sm" variant="secondary" loading={exporting} onClick={() => void requestExport()}>
                  Request export
                </Button>
              </div>
            </div>
            {exportState ? <p className={styles.dataText}>{t(exportState)}</p> : null}

            <hr className={styles.divider} />
            <div className={styles.dangerZone}>
              <div>
                <p className={styles.dataTitle}>{t("Delete account")}</p>
                <p className={styles.dataText}>
                  {t(
                    "Deletion is blocked while you are the sole owner of a workspace. This build only records a request; nothing is deleted.",
                  )}
                </p>
              </div>
              <Button variant="danger" onClick={() => { setDeleteError(null); setDeleteConfirm(""); setDeleteOpen(true); }}>
                Request deletion
              </Button>
            </div>
            {data.deletionRequest ? (
              <Alert tone="warning" title="Deletion request recorded">
                {t(
                  "Status: {status} · requested {at}. An owner transfer or workspace closure may be required first.",
                  {
                    status: t(data.deletionRequest.status),
                    at: formatDateTime(data.deletionRequest.requestedAt, locale, preferences.timeZone),
                  },
                )}
              </Alert>
            ) : null}
          </Card>
        </div>

        <aside className={styles.aside}>
          <Card title="Memberships" description="Access is issued per organization.">
            <DefinitionList
              items={[
                { label: "Workspaces", value: "Managed from Workspaces" },
                { label: "Security", value: "MFA not enabled (A13 pending)" },
                { label: "Data region", value: "Not configured" },
              ]}
            />
            <div className={styles.actions}>
              <ButtonLink href="/account/workspaces" variant="secondary" fullWidth>
                Manage workspaces
              </ButtonLink>
            </div>
          </Card>
          <Alert tone="info" title="What is real here">
            {t(
              "Revoking a session invalidates that token on the server. "
              + "An export request records your data-subject request in the active workspace; "
              + "the tenant privacy workflow verifies and executes it. "
              + "Deleting an account only records a request; nothing is deleted until "
              + "the retention and verification flow is approved.",
            )}
          </Alert>
          <Card title="Need help?">
            <p className={styles.dataText}>
              {t("Press Cmd+K (or Ctrl+K) anywhere to jump to settings, switch workspaces, or find support tools.")}
            </p>
            <div className={styles.actions}>
              <Link href="/account/workspaces" className={styles.sideLink}>
                {t("Workspaces & invitations")}
              </Link>
              <Link href="/status/recovery" className={styles.sideLink}>
                {t("Open recovery states")}
              </Link>
            </div>
          </Card>
        </aside>
      </div>

      <ConfirmDialog
        open={sessionToRevoke !== null}
        title="Revoke this session?"
        confirmLabel="Revoke session"
        onCancel={() => { setSessionToRevoke(null); setRevokeError(null); }}
        onConfirm={() => void revoke()}
        pending={revoking}
        destructive
      >
        {sessionToRevoke ? (
          <>
            <p>
              {t("{device} in {location} will be signed out. The session token is invalidated server-side.", {
                device: sessionToRevoke.device,
                location: sessionToRevoke.location,
              })}
            </p>
            {revokeError ? (
              <div style={{ marginTop: "var(--space-3)" }}>
                <Alert tone="danger" title="Session not revoked">{revokeError}</Alert>
              </div>
            ) : null}
          </>
        ) : null}
      </ConfirmDialog>

      <ConfirmDialog
        open={deleteOpen}
        title="Request account deletion"
        confirmLabel="Record request"
        onCancel={() => { setDeleteOpen(false); setDeleteError(null); }}
        onConfirm={() => void requestDeletion()}
        destructive
      >
        <p>
          {t("This records a request only. Type")} <strong>DELETE</strong> {t("to confirm the acknowledgement.")}
        </p>
        {deleteError ? (
          <div style={{ marginTop: "var(--space-3)" }}>
            <Alert tone="danger" title="Deletion not scheduled">{deleteError}</Alert>
          </div>
        ) : null}
        <div className={styles.dialogField}>
          <Field label="Type DELETE" htmlFor="delete-confirm">
            <Input
              id="delete-confirm"
              value={deleteConfirm}
              onChange={(event) => setDeleteConfirm(event.target.value)}
              placeholder="DELETE"
            />
          </Field>
        </div>
      </ConfirmDialog>
    </div>
  );
}
