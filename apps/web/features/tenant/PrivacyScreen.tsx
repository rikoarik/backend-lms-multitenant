"use client";

import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { PolicyFieldVM, PrivacyPayload } from "@/lib/api/types";
import { ScopeBar, ScopeNotice } from "./shared";
import styles from "./tenant.module.css";

export function PrivacyScreen() {
  const { data, status, error, reload } = useScreenData("TN-09");
  if (status === "loading") return <LoadingState label="Loading privacy policy" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <PrivacyContent data={data} />;
}

function PolicyFields({ fields }: { fields: PolicyFieldVM[] }) {
  const t = useT();
  return (
    <div className={styles.grid2}>
      {fields.map((field) => (
        <div key={field.id} className={styles.roleCard}>
          <div className={styles.roleHead}>
            <h3 className={styles.roleName}>{t(field.label)}</h3>
            <Badge tone="neutral">{field.editable ? t("Editable") : t("Read-only")}</Badge>
          </div>
          <p className={styles.roleSummary}>{t(field.description)}</p>
          <p className={styles.cellPrimary}>{t(field.value)}</p>
          {field.disabledReason ? <p className={styles.fieldNote}>{t(field.disabledReason)}</p> : null}
        </div>
      ))}
    </div>
  );
}

function PrivacyContent({ data }: { data: PrivacyPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings"
        title="Privacy, consent & retention"
        description="Consent, guardian visibility and retention follow approved tenant policy. The UI explains the current record and never invents a default."
        actions={
          <Button variant="primary" disabledReason={data.requestDisabledReason}>
            {t("Request tenant export")}
          </Button>
        }
        meta={
          <>
            <span>{t("Last policy review {date}", { date: data.consent.lastReviewedAt })}</span>
            <Badge tone="neutral">Synthetic demo data</Badge>
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />

      <Alert tone="warning" title="Policy changes are not a UI toggle">
        {data.consent.saveDisabledReason}
      </Alert>

      <Card title={data.consent.title} description={data.consent.summary}>
        <PolicyFields fields={data.consent.fields} />
      </Card>

      <Card title={data.guardian.title} description={data.guardian.summary}>
        <PolicyFields fields={data.guardian.fields} />
      </Card>

      <Card title={data.retention.title} description={data.retention.explanation}>
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <caption>{t("Retention categories and candidate windows")}</caption>
            <thead>
              <tr>
                <th scope="col">{t("Category")}</th>
                <th scope="col">{t("Retention")}</th>
                <th scope="col">{t("Basis")}</th>
                <th scope="col">{t("Note")}</th>
              </tr>
            </thead>
            <tbody>
              {data.retention.rows.map((row) => (
                <tr key={row.id}>
                  <td>
                    <span className={styles.cellPrimary}>{t(row.category)}</span>
                  </td>
                  <td>{t(row.period)}</td>
                  <td>{t(row.basis)}</td>
                  <td>{row.note ? t(row.note) : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <Card
        title="Tenant export requests"
        description="Exports are scoped, asynchronous and delivered through an expiring signed link."
        action={<Badge tone="neutral">{t("{count} records", { count: data.exportRequests.length })}</Badge>}
      >
        <DataTable table={data.exportTable} />
        <div className={styles.cardActions}>
          <Button size="sm" variant="secondary" disabledReason={data.requestDisabledReason}>
            {t("New export request")}
          </Button>
          <Button size="sm" variant="tertiary" disabledReason="A signed download link is issued by the export job; no file exists in this demo.">
            {t("Download latest export")}
          </Button>
        </div>
        <p className={styles.fieldNote}>{t(data.requestDisabledReason)}</p>
      </Card>

      <Card title="What this page does not do" description="Boundaries that protect other people and other tenants.">
        <ul className={styles.bulletList} aria-label={t("Privacy boundaries")}>
          {data.notes.map((note) => (
            <li key={note}>{t(note)}</li>
          ))}
        </ul>
      </Card>
    </div>
  );
}
