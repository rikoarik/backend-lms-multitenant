"use client";

import { useState } from "react";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, DataTable, PageHeader, DefinitionList } from "@/components/ui/layout";
import { Field, Input, Select } from "@/components/ui/forms";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { BranchRecordVM, BranchesPayload, TenantMutationResult } from "@/lib/api/types";
import { DemoDataBadge, NoticeList, ScopeBar, ScopeNotice } from "./shared";
import styles from "./tenant.module.css";

interface BranchForm {
  id?: string;
  name: string;
  code: string;
  capacity: string;
  status: "active" | "inactive";
  timeZone: string;
}

const EMPTY_FORM: BranchForm = { name: "", code: "", capacity: "", status: "active", timeZone: "Asia/Jakarta" };

export function BranchesScreen() {
  const { data, status, error, reload } = useScreenData("TN-02");
  const { isDemo, refreshSession } = useApp();
  const [result, setResult] = useState<TenantMutationResult | null>(null);
  if (status === "loading") return <LoadingState label="Loading branches" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return (
    <BranchesContent
      data={data}
      result={result}
      setResult={setResult}
      onSaved={async () => {
        if (isDemo) return;
        reload();
        try {
          await refreshSession();
        } catch {
          setResult({ status: "blocked", message: "The branch was created, but the workspace selector could not be refreshed. Reload the page to update it." });
        }
      }}
    />
  );
}

function BranchesContent({ data, result, setResult, onSaved }: {
  data: BranchesPayload;
  result: TenantMutationResult | null;
  setResult: (result: TenantMutationResult | null) => void;
  onSaved: () => Promise<void>;
}) {
  const t = useT();
  const { isDemo } = useApp();
  const ports = usePorts();
  const slug = data.scope.slug;
  const [form, setForm] = useState<BranchForm | null>(null);
  const [editTarget, setEditTarget] = useState("");
  const [pending, setPending] = useState(false);

  const openCreate = () => {
    setResult(null);
    setForm({ ...EMPTY_FORM });
  };

  const openEdit = (branch: BranchRecordVM) => {
    setResult(null);
    setForm({
      id: branch.id,
      name: branch.name,
      code: branch.code,
      capacity: String(branch.capacity),
      status: branch.status,
      timeZone: branch.timeZone,
    });
  };

  const save = async () => {
    if (!form) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.saveBranch({
        id: form.id,
        name: form.name,
        code: form.code.toUpperCase(),
        capacity: Number(form.capacity),
        status: form.status,
        timeZone: form.timeZone,
      });
      setResult(response);
      if (response.status !== "validation_error") setForm(null);
      if (response.status === "saved") await onSaved();
    } catch {
      setResult({ status: "blocked", message: "The branch change could not be submitted." });
    } finally {
      setPending(false);
    }
  };

  const fieldError = (name: string): string | undefined =>
    result?.status === "validation_error" && result.fields.includes(name) ? "Check this value." : undefined;

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Organization"
        title="Branches & groups"
        description="A branch is the unit of enrollment, capacity and scoped administration. Departments and groups organize learners inside a branch."
        actions={
          <Button variant="primary" icon="plus" onClick={openCreate} disabledReason={data.createDisabledReason}>
            {t("Add branch")}
          </Button>
        }
        meta={
          <>
            <span>{t("{count} branch records", { count: data.branches.length })}</span>
            {data.limits.maxBranches > 0 ? (
              <span>{t("{used} of {max} active branches used", { used: data.limits.used, max: data.limits.maxBranches })}</span>
            ) : (
              <span>{t("{used} active branches · plan limit not returned by the API", { used: data.limits.used })}</span>
            )}
            <DemoDataBadge />
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />
      <NoticeList notices={data.warnings} />
      {result ? (
        <Alert tone={result.status === "validation_error" ? "danger" : "warning"} title="Branch change">
          {result.message}
        </Alert>
      ) : null}

      <Card
        title="Branch records"
        description="Branch records come from the workspace API. Capacity and department counts are not part of the branch projection."
        action={
          <div className={styles.toolbarRow}>
            <div className={styles.filterField}>
              <label className={styles.filterLabel} htmlFor="branch-edit-select">
                {t("Edit an existing branch")}
              </label>
              <Select id="branch-edit-select" value={editTarget} onChange={(event) => setEditTarget(event.target.value)}>
                <option value="">{t("Select a branch…")}</option>
                {data.branches.map((branch) => (
                  <option key={branch.id} value={branch.id}>
                    {branch.name} ({branch.code})
                  </option>
                ))}
              </Select>
            </div>
            <Button
              size="sm"
              variant="secondary"
              disabled={!editTarget || !isDemo}
              disabledReason={
                !editTarget
                  ? "Choose a branch to edit first."
                  : isDemo
                    ? undefined
                    : "Editing a branch has no API endpoint in this build; only creation is supported."
              }
              onClick={() => {
                const target = data.branches.find((branch) => branch.id === editTarget);
                if (target) openEdit(target);
              }}
            >
              {t("Edit branch")}
            </Button>
          </div>
        }
      >
        <DataTable table={data.table} />
        <div className={styles.cardActions}>
          <span className={styles.muted}>{t(data.limits.note)}</span>
        </div>
      </Card>

      <Card
        title="Department & group mapping"
        description="Groups are how cohorts, classes and batches are formed inside a department."
        action={
          <Button size="sm" variant="secondary" disabledReason={data.mappingDisabledReason}>
            {t("Change mapping")}
          </Button>
        }
      >
        <div className={styles.grid2}>
          {data.departments.map((department) => (
            <div key={department.id} className={styles.roleCard}>
              <div className={styles.roleHead}>
                <div>
                  <h3 className={styles.roleName}>{department.name}</h3>
                  <p className={styles.roleSummary}>{department.branchName}</p>
                </div>
                <Badge tone="neutral">{department.groups.length} {t("groups")}</Badge>
              </div>
              <DefinitionList
                items={department.groups.map((group) => ({
                  label: group.name,
                  value: t("{count} members · lead {lead}", { count: group.members, lead: group.lead }),
                }))}
              />
            </div>
          ))}
          {data.departments.length === 0 ? (
            <p className={styles.muted}>{t("No departments are configured in this branch scope.")}</p>
          ) : null}
        </div>
        <p className={styles.fieldNote}>{t(data.note)}</p>
      </Card>

      <Alert tone="info" title="Inactive branch behavior">
        Inactive branches keep history and reports, accept no new learners, and are excluded from the branch switcher.
        Reactivation requires a server-side check for member and offering scope.
      </Alert>

      <Card
        title="Branch limits"
        description="Plan limits are server configuration, not a UI constant."
        action={<Badge tone="info">{data.scope.planName}</Badge>}
      >
        <DefinitionList
          items={[
            {
              label: "Active branches",
              value:
                data.limits.maxBranches > 0
                  ? t("{used} of {max}", { used: data.limits.used, max: data.limits.maxBranches })
                  : String(data.limits.used),
            },
            { label: "Plan branch limit", value: data.limits.maxBranches > 0 ? String(data.limits.maxBranches) : t("Not returned by the API") },
            { label: "Retired records", value: String(data.branches.filter((branch) => branch.status === "inactive").length) },
            { label: "Canonical workspace route", value: `/t/${slug}` },
          ]}
        />
      </Card>

      <ConfirmDialog
        open={form !== null}
        title={form?.id ? "Edit branch" : "Create branch"}
        confirmLabel={form?.id ? "Save branch" : "Create branch"}
        onCancel={() => setForm(null)}
        onConfirm={() => void save()}
        pending={pending}
      >
        {form ? (
          <div className={styles.dialogForm}>
            <p className={styles.dialogNote}>
              {isDemo
                ? t(
                    "This form validates locally. A production save requires server checks for plan limits, member scope and audit; nothing is persisted in this demo.",
                  )
                : t(
                    "The API stores the branch code, name and time zone. Capacity and status are not part of branch creation and are not sent.",
                  )}
            </p>
            <Field label="Branch name" htmlFor="branch-name" required error={fieldError("name")}>
              <Input
                id="branch-name"
                value={form.name}
                onChange={(event) => setForm({ ...form, name: event.target.value })}
                placeholder="e.g. Bandung Campus"
              />
            </Field>
            <div className={styles.formGrid}>
              <Field label="Short code" htmlFor="branch-code" required hint="2–6 uppercase letters or digits." error={fieldError("code")}>
                <Input
                  id="branch-code"
                  value={form.code}
                  onChange={(event) => setForm({ ...form, code: event.target.value.toUpperCase() })}
                  placeholder="BDG"
                />
              </Field>
              {isDemo ? (
                <>
                  <Field label="Learner capacity" htmlFor="branch-capacity" required error={fieldError("capacity")}>
                    <Input
                      id="branch-capacity"
                      type="number"
                      min={1}
                      value={form.capacity}
                      onChange={(event) => setForm({ ...form, capacity: event.target.value })}
                      placeholder="500"
                    />
                  </Field>
                  <Field label="Status" htmlFor="branch-status" hint="Inactive branches stay read-only.">
                    <Select
                      id="branch-status"
                      value={form.status}
                      onChange={(event) => setForm({ ...form, status: event.target.value === "inactive" ? "inactive" : "active" })}
                    >
                      <option value="active">{t("Active")}</option>
                      <option value="inactive">{t("Inactive")}</option>
                    </Select>
                  </Field>
                </>
              ) : null}
              <Field label="Time zone" htmlFor="branch-tz">
                <Select
                  id="branch-tz"
                  value={form.timeZone}
                  onChange={(event) => setForm({ ...form, timeZone: event.target.value })}
                >
                  <option value="Asia/Jakarta">Asia/Jakarta (WIB)</option>
                  <option value="Asia/Makassar">Asia/Makassar (WITA)</option>
                  <option value="Asia/Jayapura">Asia/Jayapura (WIT)</option>
                  <option value="UTC">UTC</option>
                </Select>
              </Field>
            </div>
            <p className={styles.dialogNote}>
              {t("Need the organization settings?")}{" "}
              <ButtonLink href={`/t/${slug}/organization/members`} size="sm" variant="tertiary">
                Manage members
              </ButtonLink>
            </p>
          </div>
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
