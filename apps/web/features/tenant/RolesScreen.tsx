"use client";

import { useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, PageHeader } from "@/components/ui/layout";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { GrantLevel, RolesPayload, TenantMutationResult } from "@/lib/api/types";
import { BulletList, ScopeBar, ScopeNotice, ScrollableRegion } from "./shared";
import styles from "./tenant.module.css";

const GRANT_TONE: Record<GrantLevel, "success" | "info" | "neutral"> = {
  full: "success",
  scoped: "info",
  none: "neutral",
};

const GRANT_LABEL: Record<GrantLevel, string> = {
  full: "Full",
  scoped: "Scoped",
  none: "No grant",
};

export function RolesScreen() {
  const { data, status, error, reload } = useScreenData("TN-04");
  if (status === "loading") return <LoadingState label="Loading roles" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <RolesContent data={data} />;
}

function RolesContent({ data }: { data: RolesPayload }) {
  const t = useT();
  const ports = usePorts();
  const [highRiskOpen, setHighRiskOpen] = useState(false);
  const [editingRole, setEditingRole] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<TenantMutationResult | null>(null);

  const reviewHighRisk = () => {
    setResult(null);
    setHighRiskOpen(true);
  };

  const continueTransfer = async () => {
    setPending(true);
    try {
      const response = await ports.actions.requestTenantChange({
        kind: "owner_transfer",
        recipientEmail: data.highRisk.recipientEmail,
        reason: "Role and ownership review started from the permissions page.",
      });
      setResult(response);
      setHighRiskOpen(false);
    } catch {
      setResult({ status: "blocked", message: "The ownership review could not be started." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Organization"
        title="Roles & permissions"
        description="Roles combine a set of grants with a branch scope. This page previews the effective matrix; the server remains the only authority."
        actions={
          <Button
            variant="primary"
            onClick={reviewHighRisk}
            disabledReason={
              data.scope.grants.roles ? undefined : "Changing grants requires organization administration."
            }
          >
            Review high-risk change
          </Button>
        }
        meta={
          <>
            <span>{t("{count} roles", { count: data.roles.length })}</span>
            <span>{t("{count} permission areas", { count: data.matrix.areas.length })}</span>
            <Badge tone="neutral">Preview only</Badge>
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />
      <Alert tone="warning" title="Client-side preview is not security">
        {data.disclaimer}
      </Alert>
      {result ? (
        <Alert tone={result.status === "requires_reauth" ? "warning" : "info"} title="Ownership review">
          {result.message}
        </Alert>
      ) : null}

      <section aria-labelledby="tn-role-cards">
        <h2 className="visually-hidden" id="tn-role-cards">
          {t("Roles")}
        </h2>
        <div className={styles.roleGrid}>
          {data.roles.map((role) => (
            <div key={role.id} className={styles.roleCard}>
              <div className={styles.roleHead}>
                <div>
                  <h3 className={styles.roleName}>{t(role.name)}</h3>
                  <p className={styles.roleSummary}>{t(role.summary)}</p>
                </div>
                <div className={styles.cardActions}>
                  {role.system ? <Badge tone="neutral">{t("System")}</Badge> : null}
                  {role.highRisk ? <Badge tone="warning">{t("High risk")}</Badge> : null}
                </div>
              </div>
              <div className={styles.roleMeta}>
                <span>{role.members} {t("members")}</span>
                <span>{t("Scope")}: {t(role.scopeLabel)}</span>
                <span>{t(role.grantSummary)}</span>
              </div>
              <div className={styles.cardActions}>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => setEditingRole(role.id)}
                  disabled={!data.scope.grants.roles}
                  disabledReason={
                    data.scope.grants.roles
                      ? undefined
                      : "Changing grants requires organization administration."
                  }
                >
                  {t("Preview grant change")}
                </Button>
              </div>
            </div>
          ))}
        </div>
      </section>

      <Card
        title="Permission matrix preview"
        description="Effective grants after role and branch scope intersect. Scoped means the grant is limited to assigned branches or offerings."
      >
        {data.matrix.areas.length === 0 ? (
          <Alert tone="info" title="Permission matrix not provided">
            {data.disclaimer}
          </Alert>
        ) : (
        <ScrollableRegion label="Permission matrix, scrollable" className={styles.matrixWrap}>
          <table className={styles.matrix}>
            <caption>{t("Permission area by role")}</caption>
            <thead>
              <tr>
                <th scope="col" className={styles.matrixArea}>
                  {t("Area")}
                </th>
                {data.matrix.columns.map((column) => (
                  <th key={column.id} scope="col">
                    {t(column.label)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.matrix.areas.map((area) => (
                <tr key={area.id}>
                  <th scope="row" className={styles.matrixArea}>
                    <span className={styles.cellPrimary}>{t(area.label)}</span>
                    <span className={styles.cellSub}>{t(area.description)}</span>
                  </th>
                  {data.matrix.columns.map((column) => {
                    const level = area.grants[column.id] ?? "none";
                    return (
                      <td key={column.id}>
                        <Badge tone={GRANT_TONE[level]}>{t(GRANT_LABEL[level])}</Badge>
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </ScrollableRegion>
        )}
        <div className={styles.legend}>
          {data.matrix.legend.map((item) => (
            <span key={item.level} className={styles.queueMeta}>
              <Badge tone={GRANT_TONE[item.level]}>{item.label}</Badge>
            </span>
          ))}
        </div>
      </Card>

      <Card title="Branch grants" description="A role grant without a branch scope is not effective.">
        <DataTable table={data.branchGrants} />
      </Card>

      <Card
        title="High-risk change requirements"
        description="Owner changes affect billing, export and recovery authority."
        action={
          <Button size="sm" variant="secondary" disabledReason={data.highRisk.disabledReason}>
            {data.highRisk.confirmLabel}
          </Button>
        }
      >
        <BulletList label="High-risk requirements" items={data.highRisk.requirements} />
        <p className={styles.fieldNote}>{t(data.highRisk.disabledReason)}</p>
      </Card>

      <ConfirmDialog
        open={highRiskOpen}
        title={data.highRisk.title}
        confirmLabel={data.highRisk.confirmLabel}
        onCancel={() => setHighRiskOpen(false)}
        onConfirm={() => void continueTransfer()}
        pending={pending}
        destructive
      >
        <div className={styles.dialogForm}>
          <p>{t(data.highRisk.description)}</p>
          <BulletList label="Requirements" items={data.highRisk.requirements} />
          <Alert tone="warning" title="Before you continue">
            {data.highRisk.warning}
          </Alert>
          <p className={styles.dialogNote}>
            {t(
              "This demo cannot re-authenticate or execute the transfer. Confirming records the intent only and shows the server requirement.",
            )}
          </p>
        </div>
      </ConfirmDialog>

      <ConfirmDialog
        open={editingRole !== null}
        title="Grant change preview"
        confirmLabel="Close preview"
        onCancel={() => setEditingRole(null)}
        onConfirm={() => setEditingRole(null)}
      >
        <div className={styles.dialogForm}>
          <p>
            {t(
              "A production grant change previews the added and removed capabilities, checks the delegator ceiling, and writes an audit entry. The last owner can never be removed.",
            )}
          </p>
          <Alert tone="info" title="Not executed">
            No role, branch scope or grant is changed by this demo.
          </Alert>
        </div>
      </ConfirmDialog>
    </div>
  );
}
