"use client";

import { useScreenData } from "@/lib/api/context";
import type { PlatformSettingsPayload } from "@/lib/api/types";
import { Badge } from "@/components/ui/controls";
import { Card, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice, ConfigRowList } from "./shared";
import styles from "./platform.module.css";

export function PlatformSettingsScreen() {
  const { data, status, error, reload } = useScreenData("PL-09");
  if (status === "loading") return <LoadingState label="Loading platform settings" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  return <SettingsContent data={data} />;
}

function SettingsContent({ data }: { data: PlatformSettingsPayload }) {
  const t = useT();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console"
        title="Configuration & security"
        description="Provider states and platform boundaries. Secret values are never returned."
        meta={<Badge tone="neutral">{data.access.roleLabel}</Badge>}
      />
      <AccessNotice access={data.access} />
      <Alert tone="info" title="Secret handling">{data.secretNote}</Alert>

      {data.groups.map((group) => (
        <Card key={group.id} title={group.label} description={group.description}>
          <ConfigRowList rows={group.rows} />
        </Card>
      ))}

      <div className={styles.grid2}>
        <Card title="Change restrictions">
          <ul className={styles.grantList}>
            <li className={styles.grantRow}><p className={styles.muted}>{t(data.rotationDisabledReason)}</p></li>
            <li className={styles.grantRow}><p className={styles.muted}>{t(data.verificationDisabledReason)}</p></li>
          </ul>
        </Card>
        <Card title={data.security.title}>
          <ul className={styles.grantList}>
            {data.security.points.map((point) => (
              <li key={point} className={styles.grantRow}><p className={styles.muted}>{t(point)}</p></li>
            ))}
          </ul>
        </Card>
      </div>

      {data.notes.map((note) => (
        <Alert key={note} tone="info">{note}</Alert>
      ))}
    </div>
  );
}
