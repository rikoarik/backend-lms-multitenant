"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import type { PlatformSupportPayload } from "@/lib/api/types";
import { Badge } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Timeline } from "@/components/ui/feedback";
import { Select } from "@/components/ui/forms";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice, SupportAccessPanel, SupportBanner, usePlatformScreen } from "./shared";
import styles from "./platform.module.css";

export function PlatformSupportScreen() {
  const params = useSearchParams();
  const caseId = params.get("case") ?? undefined;
  const { data, status, error, reload } = usePlatformScreen("PL-07", { id: caseId });
  if (status === "error") {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  if (!data) return <LoadingState label="Loading support cases" />;
  return <SupportContent data={data} reload={reload} />;
}

function SupportContent({ data, reload }: { data: PlatformSupportPayload; reload: () => void }) {
  const t = useT();
  const router = useRouter();
  const pathname = usePathname();
  const [statusFilter, setStatusFilter] = useState("all");
  const [severityFilter, setSeverityFilter] = useState("all");

  const visibleCases = data.cases.filter((item) => {
    if (statusFilter !== "all" && item.status !== statusFilter) return false;
    if (severityFilter !== "all" && item.severity !== severityFilter) return false;
    return true;
  });
  const visibleIds = new Set(visibleCases.map((item) => item.id));
  const table = {
    ...data.table,
    rows: data.table.rows.filter((row) => visibleIds.has(row.id)),
    total: visibleCases.length,
  };
  const openDetail = (id: string) => router.replace(`${pathname}?case=${id}`, { scroll: false });

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console"
        title="Support & restricted access"
        description="Case queue, scoped support grants and platform audit. No tenant-private content is shown by default."
        meta={
          <>
            <Badge tone="neutral">{data.access.roleLabel}</Badge>
            <span>{t("{count} cases · as of {asOf}", { count: data.cases.length, asOf: data.asOf })}</span>
          </>
        }
      />
      <AccessNotice access={data.access} />
      <SupportBanner grant={data.supportAccess.current} reload={reload} />
      <SupportAccessPanel panel={data.supportAccess} access={data.access} reload={reload} />

      <Card
        title="Case queue"
        description="Filters narrow the queue; a case detail never copies tenant content."
        flush
      >
        <div className={styles.filterRowFlush}>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="case-status">
              {t("Status")}
            </label>
            <Select id="case-status" value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}>
              {data.filters.statuses.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="case-severity">
              {t("Severity")}
            </label>
            <Select
              id="case-severity"
              value={severityFilter}
              onChange={(event) => setSeverityFilter(event.target.value)}
            >
              {data.filters.severities.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="case-open">
              {t("Open case")}
            </label>
            <Select
              id="case-open"
              value={data.detail?.id ?? ""}
              onChange={(event) => openDetail(event.target.value)}
            >
              {data.cases.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.id} · {item.tenantName}
                </option>
              ))}
            </Select>
          </div>
        </div>
        <DataTable table={table} />
      </Card>

      <div className={styles.grid2}>
        <Card title="Case detail" description="Metadata only. No learner rows, messages, media or AI content.">
          {data.detail ? (
            <DefinitionList
              items={[
                { label: "Case", value: data.detail.id },
                { label: "Tenant", value: `${data.detail.tenantName} (/t/${data.detail.tenantSlug})` },
                { label: "Subject", value: data.detail.subject },
                {
                  label: "Status",
                  value: (
                    <Badge
                      tone={
                        data.detail.status === "resolved" ? "success" : data.detail.status === "pending" ? "info" : "accent"
                      }
                    >
                      {data.detail.statusLabel}
                    </Badge>
                  ),
                },
                { label: "Severity", value: data.detail.severityLabel },
                { label: "Assignee", value: data.detail.assignee },
                { label: "Opened", value: data.detail.openedAt.slice(0, 16).replace("T", " ") },
                { label: "Updated", value: data.detail.updatedAt.slice(0, 16).replace("T", " ") },
                { label: "Summary", value: data.detail.summary },
                { label: "Boundary", value: data.detail.scopeNote },
              ]}
            />
          ) : (
            <p className={styles.muted}>{t("Select a case from the queue.")}</p>
          )}
        </Card>
        <Card title="Platform audit" description="Append-only platform actions with actor, target, time and reason.">
          <Timeline events={data.audit} />
        </Card>
      </div>

      <Card title="Boundaries">
        <ul className={styles.grantList}>
          {data.boundaries.map((boundary) => (
            <li key={boundary} className={styles.grantRow}>
              <p className={styles.muted}>{t(boundary)}</p>
            </li>
          ))}
        </ul>
      </Card>

      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}
    </div>
  );
}
