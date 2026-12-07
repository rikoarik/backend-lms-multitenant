"use client";

import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { WhiteLabelPayload } from "@/lib/api/types";
import { ScopeBar, ScopeNotice, ScrollableRegion, StageStepper } from "./shared";
import styles from "./tenant.module.css";

export function WhiteLabelScreen() {
  const { data, status, error, reload } = useScreenData("TN-11");
  if (status === "loading") return <LoadingState label="Loading white-label request" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <WhiteLabelContent data={data} />;
}

function WhiteLabelContent({ data }: { data: WhiteLabelPayload }) {
  const t = useT();
  const released = data.request.status === "released" || data.request.status === "approved";
  const configLocked = Boolean(data.configDisabledReason);
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings · owner only"
        title="White-label app package"
        description="A tenant-branded app shares the same codebase, backend contracts and security. Build success is not store approval."
        actions={
          <>
            <Button variant="primary" disabledReason={data.requestDisabledReason}>
              {t("Request new build")}
            </Button>
            <ButtonLink href={`/t/${data.scope.slug}/settings/branding`} variant="secondary">
              {t("Open branding")}
            </ButtonLink>
          </>
        }
        meta={
          <>
            <Badge tone={released ? "success" : "info"}>{data.request.statusLabel}</Badge>
            <span>{t("Updated {date}", { date: data.request.updatedAt })}</span>
            <Badge tone="neutral">Synthetic demo data</Badge>
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />

      <Alert tone="warning" title="Store approval is not promised">
        {data.approval.disclaimer}
      </Alert>

      <Card
        title="Request status"
        description="Each stage is auditable. Contract, entitlement and configuration must pass before any build is queued."
        action={<Badge tone="neutral">{data.request.id}</Badge>}
      >
        <div className={styles.grid2}>
          <DefinitionList
            items={[
              { label: "Package", value: data.request.packageName },
              { label: "Status", value: data.request.statusLabel },
              { label: "Requested", value: data.request.submittedAt },
              { label: "Last update", value: data.request.updatedAt },
              { label: "Requested by", value: data.request.owner },
            ]}
          />
          <StageStepper steps={data.steps} />
        </div>
      </Card>

      <Card
        title="Configuration"
        description="Validated name, icon, theme, domain, deep links and store metadata. No per-tenant fork exists."
        action={
          <Badge tone={configLocked ? "warning" : "success"}>
            {configLocked ? t("Locked · {status}", { status: t(data.request.statusLabel) }) : "Editable"}
          </Badge>
        }
      >
        <div className={styles.formGrid}>
          <DefinitionList
            items={[
              { label: "App name", value: data.config.appName },
              { label: "Bundle identifier", value: data.config.bundleId },
              { label: "Tenant domain", value: data.config.domain },
            ]}
          />
          <DefinitionList
            items={[
              { label: "Theme accent", value: data.config.themeAccent ? "Tenant accent applied" : "Platform accent (fallback)" },
              { label: "App icon", value: `${data.config.icon.value} · ${data.config.icon.status}` },
              { label: "Icon note", value: data.config.icon.note },
            ]}
          />
        </div>
        <p className={styles.filterLabel}>{t("Store metadata")}</p>
        <div className={styles.grid2}>
          {data.config.storeMetadata.map((item) => (
            <div key={item.label} className={styles.roleCard}>
              <div className={styles.roleHead}>
                <span className={styles.roleName}>{t(item.label)}</span>
                <Badge tone={item.state === "ready" ? "success" : "neutral"}>{item.state}</Badge>
              </div>
              <p className={styles.roleSummary}>{t(item.value)}</p>
            </div>
          ))}
        </div>
        <div className={styles.cardActions}>
          <Button size="sm" variant="secondary" disabledReason={data.configDisabledReason}>
            {t("Edit configuration")}
          </Button>
          <span className={styles.muted}>{data.configDisabledReason ? t(data.configDisabledReason) : null}</span>
        </div>
      </Card>

      <Card
        title="Build & release queue"
        description="Platform pipeline rows for this tenant. A store review can take days and is outside DexSkill's control."
        action={<Badge tone="neutral">{t("{count} platform rows", { count: data.queue.length })}</Badge>}
      >
        {data.queue.length === 0 ? (
          <Alert tone="info">No build is queued. The queue opens after entitlement and configuration validation.</Alert>
        ) : (
          <ScrollableRegion label="Build and release queue, scrollable" className={styles.tableWrap}>
            <table className={styles.table}>
              <caption>{t("Build and release queue")}</caption>
              <thead>
                <tr>
                  <th scope="col">{t("Platform")}</th>
                  <th scope="col">{t("Status")}</th>
                  <th scope="col">{t("Updated")}</th>
                  <th scope="col">{t("Note")}</th>
                </tr>
              </thead>
              <tbody>
                {data.queue.map((row) => (
                  <tr key={row.id}>
                    <td>
                      <span className={styles.cellPrimary}>{row.platform}</span>
                    </td>
                    <td>
                      <Badge tone={row.tone}>{row.statusLabel}</Badge>
                    </td>
                    <td>{row.updatedAt}</td>
                    <td>{t(row.note)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </ScrollableRegion>
        )}
        <div className={styles.cardActions}>
          <Button
            size="sm"
            variant="secondary"
            disabledReason="Retrying a build requires the platform pipeline and signing service; not connected in this demo."
          >
            {t("Retry build")}
          </Button>
          <Button
            size="sm"
            variant="tertiary"
            disabledReason="Store submission is performed by the platform team after a policy check."
          >
            {t("Submit to store")}
          </Button>
        </div>
      </Card>

      <Card title="Approval & policy" description="What the tenant can and cannot expect.">
        <DefinitionList
          items={[
            { label: "Current state", value: data.approval.note },
            { label: "Store policy", value: data.approval.storePolicyNote },
            { label: "Universal access", value: "Web and mobile web remain available if a store rejects the package." },
          ]}
        />
      </Card>

      <Card title="Limitations in this demo" description="No store, signing or build provider is connected.">
        <ul className={styles.bulletList} aria-label={t("White-label limitations")}>
          {data.limitations.map((item) => (
            <li key={item}>{t(item)}</li>
          ))}
        </ul>
      </Card>
    </div>
  );
}
