"use client";

import { useMemo, useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, PageHeader } from "@/components/ui/layout";
import { Field, Input, SearchInput, Select, Textarea } from "@/components/ui/forms";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { MemberStatus, MemberVM, MembersPayload, TenantMutationResult } from "@/lib/api/types";
import { DemoDataBadge, NoticeList, ScopeBar, ScopeNotice, ScrollableRegion } from "./shared";
import styles from "./tenant.module.css";

const STATUS_TONE: Record<MemberStatus, "success" | "info" | "warning" | "neutral" | "danger"> = {
  active: "success",
  invited: "info",
  suspended: "warning",
  expired: "neutral",
  revoked: "danger",
};

const STATUS_LABEL: Record<MemberStatus, string> = {
  active: "Active",
  invited: "Invited",
  suspended: "Suspended",
  expired: "Expired invitation",
  revoked: "Revoked",
};

interface InviteForm {
  email: string;
  role: string;
  branchId: string;
  message: string;
}

export function MembersScreen() {
  const { data, status, error, reload } = useScreenData("TN-03");
  // Kept above the data boundary so the confirmation survives the roster reload.
  const [result, setResult] = useState<TenantMutationResult | null>(null);
  if (status === "loading") return <LoadingState label="Loading members" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <MembersContent data={data} reload={reload} result={result} onResult={setResult} />;
}

function MembersContent({
  data,
  reload,
  result,
  onResult: setResult,
}: {
  data: MembersPayload;
  reload: () => void;
  result: TenantMutationResult | null;
  onResult: (result: TenantMutationResult | null) => void;
}) {
  const t = useT();
  const { isDemo } = useApp();
  const ports = usePorts();
  const [search, setSearch] = useState("");
  const [role, setRole] = useState("all");
  const [branch, setBranch] = useState("all");
  const [memberStatus, setMemberStatus] = useState<"all" | MemberStatus>("all");
  const [invite, setInvite] = useState<InviteForm | null>(null);
  const [pending, setPending] = useState(false);
  const [importing, setImporting] = useState(false);
  const [importResult, setImportResult] = useState<TenantMutationResult | null>(null);
  const [toSuspend, setToSuspend] = useState<MemberVM | null>(null);
  const [suspendReason, setSuspendReason] = useState("");
  const [selectedMember, setSelectedMember] = useState<MemberVM | null>(null);

  const rows = useMemo(() => {
    const needle = search.trim().toLowerCase();
    return data.members.filter((item) => {
      if (needle && !`${item.name} ${item.email}`.toLowerCase().includes(needle)) return false;
      if (role !== "all" && !item.roleLabels.some((label) => label.toLowerCase() === role)) return false;
      if (branch !== "all" && !item.branchLabels.includes(branch)) return false;
      if (memberStatus !== "all" && item.status !== memberStatus) return false;
      return true;
    });
  }, [data.members, search, role, branch, memberStatus]);

  const totals = useMemo(
    () => ({
      all: data.members.length,
      active: data.members.filter((item) => item.status === "active").length,
      invited: data.members.filter((item) => item.status === "invited").length,
      suspended: data.members.filter((item) => item.status === "suspended").length,
    }),
    [data.members],
  );

  const openInvite = () => {
    setResult(null);
    setInvite({
      email: "",
      role: data.inviteRoles[0]?.value ?? "",
      branchId: data.inviteAllBranches ? "all" : (data.filters.branches[0]?.value ?? ""),
      message: "",
    });
  };

  const sendInvite = async () => {
    if (!invite) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.inviteMember({
        email: invite.email,
        role: invite.role,
        branchId: invite.branchId,
        message: invite.message,
      });
      setResult(response);
      if (response.status !== "validation_error") setInvite(null);
      if (response.status === "saved") reload();
    } catch {
      setResult({ status: "blocked", message: "The invitation could not be submitted." });
    } finally {
      setPending(false);
    }
  };

  const runImport = async () => {
    setImporting(true);
    setImportResult(null);
    try {
      const response = await ports.actions.importMembers({
        fileName: data.csvPreview.fileName,
        validRows: data.csvPreview.summary.valid,
        skippedRows: data.csvPreview.summary.errors + data.csvPreview.summary.warnings,
        rows: data.csvPreview.rows.map((row) => ({
          name: row.name,
          email: row.email ?? "",
          role: row.role ?? "",
          branch: row.branch,
        })),
      });
      setImportResult(response);
    } catch {
      setImportResult({ status: "blocked", message: "The import preview could not be prepared." });
    } finally {
      setImporting(false);
    }
  };

  const suspend = async () => {
    if (!toSuspend) return;
    setPending(true);
    try {
      const response = await ports.actions.requestTenantChange({
        kind: "member_suspend",
        memberId: toSuspend.id,
        reason: suspendReason.trim() || "No reason supplied in demo.",
      });
      setResult(response);
      setToSuspend(null);
      setSelectedMember(null);
      setSuspendReason("");
    } catch {
      setResult({ status: "blocked", message: "The suspension request could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  const suspendDisabledFor = (member: MemberVM): string | undefined => {
    if (member.status === "suspended") return "This member is already suspended.";
    if (data.suspendDisabledReason) return data.suspendDisabledReason;
    if (member.status === "expired") return "An expired invitation has no active membership to suspend.";
    return undefined;
  };

  const inviteError = (name: string): string | undefined =>
    result?.status === "validation_error" && result.fields.includes(name) ? "Check this value." : undefined;

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Organization"
        title="Members"
        description="Membership is scoped to this workspace. Roles, branches and invitation state are shown from the tenant record; no other tenant's people appear here."
        actions={
          <Button variant="primary" icon="plus" onClick={openInvite} disabledReason={data.inviteDisabledReason}>
            Invite member
          </Button>
        }
        meta={
          <>
            <span>{t("{count} shown", { count: totals.all })}</span>
            <span>{t("{count} active", { count: totals.active })}</span>
            <span>{t("{count} invited", { count: totals.invited })}</span>
            <span>{t("{count} suspended", { count: totals.suspended })}</span>
            <DemoDataBadge />
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />
      <NoticeList notices={data.notices} />
      {result ? (
        <Alert tone={result.status === "validation_error" ? "danger" : result.status === "recorded" ? "warning" : "info"} title="Member action">
          {result.message}
        </Alert>
      ) : null}

      <Card title="Member directory" description="Search and filters apply inside the current branch scope only.">
        <div className={styles.filterRow}>
          <SearchInput
            label="Search members by name or email"
            placeholder="Search name or email"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="member-role-filter">
              {t("Role")}
            </label>
            <Select id="member-role-filter" value={role} onChange={(event) => setRole(event.target.value)}>
              <option value="all">All roles</option>
              {data.filters.roles.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="member-branch-filter">
              {t("Branch")}
            </label>
            <Select id="member-branch-filter" value={branch} onChange={(event) => setBranch(event.target.value)}>
              <option value="all">All branches</option>
              {data.filters.branches.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="member-status-filter">
              {t("Status")}
            </label>
            <Select
              id="member-status-filter"
              value={memberStatus}
              onChange={(event) => setMemberStatus(event.target.value as "all" | MemberStatus)}
            >
              <option value="all">All statuses</option>
              {data.filters.statuses.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
          <Button
            variant="tertiary"
            size="sm"
            onClick={() => {
              setSearch("");
              setRole("all");
              setBranch("all");
              setMemberStatus("all");
            }}
          >
            {t("Clear filters")}
          </Button>
        </div>

        <p className={styles.memberCount} role="status">
          {t("Showing {shown} of {total} members in this scope", { shown: rows.length, total: data.members.length })}
        </p>

        <ScrollableRegion label="Member directory, scrollable" className={`${styles.tableWrap} ${styles.memberTable}`}>
          <table className={styles.table}>
            <caption>
              {t("{shown} of {total} members in scope", { shown: rows.length, total: data.members.length })}
            </caption>
            <thead>
              <tr>
                <th scope="col">{t("Member")}</th>
                <th scope="col">{t("Roles")}</th>
                <th scope="col">{t("Branches")}</th>
                <th scope="col">{t("Status")}</th>
                <th scope="col">{t("Last active")}</th>
                <th scope="col" className={styles.alignEnd}>
                  {t("Action")}
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={6}>
                    <span className={styles.cellPrimary}>{t("No members match these filters")}</span>
                    <span className={styles.cellSub}>
                      {t("Clear the filters, or invite a person if the roster is genuinely empty.")}
                    </span>
                  </td>
                </tr>
              ) : (
                rows.map((member) => (
                  <tr key={member.id}>
                    <td>
                      <button
                        type="button"
                        className={styles.nameButton}
                        onClick={() => setSelectedMember(member)}
                        aria-label={t("View details for {name}", { name: member.name })}
                      >
                        {member.name}
                      </button>
                      <span className={styles.cellSub}>{member.email}</span>
                    </td>
                    <td>{member.roleLabels.map((label) => t(label)).join(", ")}</td>
                    <td>{member.branchLabels.map((label) => t(label)).join(", ")}</td>
                    <td>
                      <Badge tone={STATUS_TONE[member.status]}>{t(STATUS_LABEL[member.status])}</Badge>
                      {member.note ? <span className={styles.cellSub}>{t(member.note)}</span> : null}
                    </td>
                    <td>{member.lastActiveAt}</td>
                    <td className={styles.alignEnd}>
                      <Button
                        size="sm"
                        variant="secondary"
                        disabled={member.status === "suspended"}
                        disabledReason={
                          member.status === "suspended"
                            ? "This member is already suspended."
                            : (data.suspendDisabledReason ??
                              (member.status === "expired"
                                ? "An expired invitation has no active membership to suspend."
                                : undefined))
                        }
                        onClick={() => {
                          setSuspendReason("");
                          setToSuspend(member);
                        }}
                      >
                        {t("Suspend")}
                      </Button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </ScrollableRegion>

        <ul className={styles.memberCards} aria-label={t("Member list")}>
          {rows.length === 0 ? (
            <li className={styles.memberCard}>
              <span className={styles.cellPrimary}>{t("No members match these filters")}</span>
              <span className={styles.cellSub}>{t("Clear the filters, or invite a person if the roster is genuinely empty.")}</span>
            </li>
          ) : (
            rows.map((member) => (
              <li key={member.id} className={styles.memberCard}>
                <div className={styles.memberCardHead}>
                  <div>
                    <button
                      type="button"
                      className={styles.nameButton}
                      onClick={() => setSelectedMember(member)}
                      aria-label={t("View details for {name}", { name: member.name })}
                    >
                      {member.name}
                    </button>
                    <span className={styles.cellSub}>{member.email}</span>
                  </div>
                  <Badge tone={STATUS_TONE[member.status]}>{t(STATUS_LABEL[member.status])}</Badge>
                </div>
                <p className={styles.memberCardMeta}>
                  {member.roleLabels.map((label) => t(label)).join(", ")} · {member.branchLabels.map((label) => t(label)).join(", ")}
                </p>
                <p className={styles.memberCardMeta}>{t("Last active")} {member.lastActiveAt}</p>
                {member.note ? <p className={styles.memberCardMeta}>{t(member.note)}</p> : null}
                <div className={styles.rowActions}>
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={member.status === "suspended"}
                    disabledReason={
                      member.status === "suspended"
                        ? "This member is already suspended."
                        : (data.suspendDisabledReason ??
                          (member.status === "expired"
                            ? "An expired invitation has no active membership to suspend."
                            : undefined))
                    }
                    onClick={() => {
                      setSuspendReason("");
                      setToSuspend(member);
                    }}
                  >
                    {t("Suspend")}
                  </Button>
                </div>
              </li>
            ))
          )}
        </ul>

        <p className={styles.fieldNote}>
          {t("{note} Suspension blocks sign-in and enrollment; it never deletes assessment history.", {
            note: t(data.note),
          })}
        </p>
      </Card>

      <Card
        title="CSV import preview"
        description="Preview before import. Invalid rows are reported; valid rows are never merged silently."
        action={<Badge tone={data.csvPreview.summary.errors > 0 ? "warning" : "success"}>{data.csvPreview.fileName}</Badge>}
      >
        <div className={styles.cardIntro}>
          {t("{valid} valid · {warnings} warning · {errors} error", {
            valid: data.csvPreview.summary.valid,
            warnings: data.csvPreview.summary.warnings,
            errors: data.csvPreview.summary.errors,
          })}
        </div>
        <ScrollableRegion label="Import preview, scrollable" className={styles.tableWrap}>
          <table className={styles.table}>
            <caption>{t("Preview of the first {count} rows", { count: data.csvPreview.rows.length })}</caption>
            <thead>
              <tr>
                {data.csvPreview.columns.map((column) => (
                  <th key={column} scope="col">
                    {t(column)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.csvPreview.rows.map((row, index) => (
                <tr key={`${row.email ?? "row"}-${index}`}>
                  {data.csvPreview.columns.map((column) => (
                    <td key={column}>
                      {row[column] ? row[column] : <span className={styles.cellSub}>{t("Missing")}</span>}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollableRegion>
        <ul className={styles.bulletList} aria-label={t("Import issues")}>
          {data.csvPreview.issues.map((issue) => (
            <li key={`${issue.row}-${issue.field}`}>
              {t("Row {row}, {field}: {message} ({severity})", {
                row: issue.row,
                field: t(issue.field),
                message: t(issue.message),
                severity: t(issue.severity),
              })}
            </li>
          ))}
        </ul>
        <div className={styles.cardActions}>
          <Button
            variant="primary"
            size="sm"
            loading={importing}
            onClick={() => void runImport()}
          >
            {t("Import {count} valid rows", { count: data.csvPreview.summary.valid })}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabledReason="A generated error report requires the server import job; no file is produced in this demo."
          >
            Download error report
          </Button>
        </div>
        {importResult ? (
          <Alert tone={importResult.status === "validation_error" ? "danger" : "info"}>{importResult.message}</Alert>
        ) : null}
      </Card>

      <Alert tone="info" title="No cross-tenant data">
        {t(
          "A person may belong to several workspaces. This list shows only the membership for {tenant}; other organizations never appear, and removing a membership does not delete the person's global account.",
          { tenant: data.scope.tenantName },
        )}
      </Alert>

      <ConfirmDialog
        open={invite !== null}
        title="Invite a member"
        confirmLabel="Send invitation"
        onCancel={() => setInvite(null)}
        onConfirm={() => void sendInvite()}
        pending={pending}
      >
        {invite ? (
          <div className={styles.dialogForm}>
            <p className={styles.dialogNote}>
              {isDemo
                ? t("Invitations require email verification. No email is sent and no membership is created in this demo.")
                : t(
                    "The invitation is created by the API and must be accepted by the invited address. Email delivery is not connected, so the API returns the invitation token to the caller.",
                  )}
            </p>
            <Field label="Email address" htmlFor="invite-email" required error={inviteError("email")}>
              <Input
                id="invite-email"
                type="email"
                value={invite.email}
                onChange={(event) => setInvite({ ...invite, email: event.target.value })}
                placeholder="person@example.org"
              />
            </Field>
            <div className={styles.formGrid}>
              <Field label="Role" htmlFor="invite-role" required error={inviteError("role")}>
                <Select
                  id="invite-role"
                  value={invite.role}
                  onChange={(event) => setInvite({ ...invite, role: event.target.value })}
                >
                  {data.inviteRoles.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field
                label="Branch scope"
                htmlFor="invite-branch"
                hint={isDemo ? undefined : "The invitation API stores no branch scope, so this selection is not sent."}
              >
                <Select
                  id="invite-branch"
                  value={invite.branchId}
                  disabled={!isDemo}
                  onChange={(event) => setInvite({ ...invite, branchId: event.target.value })}
                >
                  {data.inviteAllBranches ? <option value="all">All permitted branches</option> : null}
                  {data.filters.branches.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <Field
              label="Note to the recipient"
              htmlFor="invite-message"
              hint={isDemo
                ? "Optional. Never include passwords or payment details."
                : "The invitation API accepts no note, so this text is not sent."}
            >
              <Textarea
                id="invite-message"
                value={invite.message}
                disabled={!isDemo}
                onChange={(event) => setInvite({ ...invite, message: event.target.value })}
                rows={3}
              />
            </Field>
            <p className={styles.dialogNote}>
              {t(data.inviteRoles.find((option) => option.value === invite.role)?.note ?? "")}
            </p>
          </div>
        ) : null}
      </ConfirmDialog>

      <ConfirmDialog
        open={selectedMember !== null}
        title="Member details"
        confirmLabel="Close"
        onCancel={() => setSelectedMember(null)}
        onConfirm={() => setSelectedMember(null)}
      >
        {selectedMember ? (
          <div className={styles.dialogForm}>
            <p>
              <strong>{selectedMember.name}</strong> ({selectedMember.email})
            </p>
            <p className={styles.dialogNote}>
              <Badge tone={STATUS_TONE[selectedMember.status]}>{t(STATUS_LABEL[selectedMember.status])}</Badge>
            </p>
            <p className={styles.dialogNote}>{t("Roles")}: {selectedMember.roleLabels.map((label) => t(label)).join(", ")}</p>
            <p className={styles.dialogNote}>{t("Branches")}: {selectedMember.branchLabels.map((label) => t(label)).join(", ")}</p>
            <p className={styles.dialogNote}>{t("Last active")}: {selectedMember.lastActiveAt}</p>
            {selectedMember.note ? <p className={styles.dialogNote}>{t(selectedMember.note)}</p> : null}
            <div className={styles.rowActions}>
              <Button
                size="sm"
                variant="secondary"
                disabled={Boolean(suspendDisabledFor(selectedMember))}
                disabledReason={suspendDisabledFor(selectedMember)}
                onClick={() => {
                  setSuspendReason("");
                  setToSuspend(selectedMember);
                }}
              >
                {t("Suspend")}
              </Button>
              <Button size="sm" variant="tertiary" onClick={() => setSelectedMember(null)}>
                {t("Close")}
              </Button>
            </div>
          </div>
        ) : null}
      </ConfirmDialog>

      <ConfirmDialog
        open={toSuspend !== null}
        title="Suspend this member?"
        confirmLabel="Record suspension"
        onCancel={() => setToSuspend(null)}
        onConfirm={() => void suspend()}
        pending={pending}
        destructive
      >
        {toSuspend ? (
          <div className={styles.dialogForm}>
            <p>
              <strong>{toSuspend.name}</strong> ({toSuspend.email}){" "}
              {t("loses sign-in and enrollment in this workspace. Assessment and attendance history stays auditable.")}
            </p>
            <Field label="Reason" htmlFor="suspend-reason" hint="Recorded with the audit entry in production.">
              <Input
                id="suspend-reason"
                value={suspendReason}
                onChange={(event) => setSuspendReason(event.target.value)}
                placeholder="e.g. duplicate enrollment review"
              />
            </Field>
            <p className={styles.dialogNote}>
              {t("This demo records the intent only. No account, session or enrollment is changed server-side.")}
            </p>
          </div>
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
