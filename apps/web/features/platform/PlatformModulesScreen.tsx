"use client";

import { useState } from "react";
import { useScreenData } from "@/lib/api/context";
import type { PlatformModulesPayload } from "@/lib/api/types";
import { moduleDependency, moduleLabel } from "@/lib/platform";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice } from "./shared";
import styles from "./platform.module.css";

export function PlatformModulesScreen() {
  const { data, status, error, reload } = useScreenData("PL-04");
  if (status === "loading") return <LoadingState label="Loading module catalog" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <ModulesContent data={data} />;
}

function ModulesContent({ data }: { data: PlatformModulesPayload }) {
  const t = useT();
  const initial =
    data.modules.find((module) => module.status === "available")?.key ?? data.modules[0]?.key ?? "";
  const [selected, setSelected] = useState(initial);
  const selectedModule = data.modules.find((item) => item.key === selected) ?? null;
  const dependency = selectedModule ? moduleDependency(selectedModule.key, data.modules) : null;
  const enabledKeys = data.modules.filter((item) => item.status === "enabled").map((item) => item.key);

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console"
        title="Module catalog"
        description="First-party modules and dependencies. Activation requires a server entitlement check and dependency closure."
        meta={
          <>
            <Badge tone="success">{t("{count} enabled", { count: data.summary.enabled })}</Badge>
            <Badge tone="info">{t("{count} available", { count: data.summary.available })}</Badge>
            <Badge tone="neutral">{t("{count} locked", { count: data.summary.locked })}</Badge>
          </>
        }
      />
      <AccessNotice access={data.access} />
      <Alert tone="info" title="Dependency rule">
        {data.dependencyRule}
      </Alert>

      <div className={styles.grid3}>
        {data.modules.map((item) => (
          <Card key={item.key} title={item.name} description={item.category}>
            <div className={styles.lifecycleRow}>
              <Badge
                tone={item.status === "enabled" ? "success" : item.status === "available" ? "info" : "neutral"}
              >
                {item.statusLabel}
              </Badge>
              <Badge tone="neutral">{t("{count} tenants", { count: item.tenantsUsing })}</Badge>
            </div>
            <p className={styles.muted}>{t(item.description)}</p>
            <p className={styles.muted}>
              {t("Depends on")}:{" "}
              {item.dependencies.length ? item.dependencies.map((key) => t(moduleLabel(key))).join(", ") : t("None")}
            </p>
            <p className={styles.muted}>
              {t("Dependents")}:{" "}
              {item.dependents.length ? item.dependents.map((key) => t(moduleLabel(key))).join(", ") : t("None")}
            </p>
            <Button
              size="sm"
              variant={item.key === selected ? "primary" : "secondary"}
              aria-pressed={item.key === selected}
              onClick={() => setSelected(item.key)}
            >
              Review impact
            </Button>
          </Card>
        ))}
      </div>

      {selectedModule && dependency ? (
        <Card
          title={t("Activation impact · {name}", { name: t(selectedModule.name) })}
          description="Computed dependency closure. Enabling a module never rewrites history or widens a role grant."
          action={<Badge tone={selectedModule.status === "enabled" ? "success" : selectedModule.status === "locked" ? "neutral" : "info"}>{selectedModule.statusLabel}</Badge>}
        >
          <div className={styles.grid2}>
            <DefinitionList
              items={[
                {
                  label: "Dependency closure",
                  value: dependency.closure.length
                    ? dependency.closure.map((key) => t(moduleLabel(key))).join(" + ")
                    : "No dependencies",
                },
                {
                  label: "Missing dependencies",
                  value: dependency.missing.length ? dependency.missing.map((key) => t(moduleLabel(key))).join(", ") : "None",
                },
                {
                  label: "Enabled today",
                  value: selectedModule.dependencies.length
                    ? selectedModule.dependencies
                        .map((key) => `${t(moduleLabel(key))} (${enabledKeys.includes(key) ? t("enabled") : t("not enabled")})`)
                        .join(" · ")
                    : "Core module",
                },
                {
                  label: "Would block if disabled",
                  value: dependency.dependentsClosure.length
                    ? dependency.dependentsClosure.map((key) => t(moduleLabel(key))).join(", ")
                    : "No dependent module",
                },
                { label: "Tenants using it", value: `${selectedModule.tenantsUsing}` },
              ]}
            />
            <div>
              <p className={styles.filterLabel}>{t("Activation impact")}</p>
              <ul className={styles.grantList} aria-label={t("Activation impact")}>
                {selectedModule.activationImpact.map((impact) => (
                  <li key={impact} className={styles.grantRow}>
                    <p className={styles.muted}>{t(impact)}</p>
                  </li>
                ))}
              </ul>
              <div className={styles.actions}>
                <Button variant="primary" disabledReason={data.activation.disabledReason}>
                  {data.activation.confirmLabel}
                </Button>
              </div>
              <p className={styles.muted}>{t(data.activation.policy)}</p>
              <p className={styles.muted}>{t(data.activation.disabledReason)}</p>
            </div>
          </div>
        </Card>
      ) : (
        <Alert tone="info">No module is available in the catalog.</Alert>
      )}

      <Card title="Tenant usage" description="Module usage per tenant. Counts are metadata, not content.">
        <ul className={styles.grantList}>
          {data.tenantUsage.map((tenant) => (
            <li key={tenant.tenantId} className={styles.grantRow}>
              <div className={styles.grantBody}>
                <p className={styles.grantTitle}>{tenant.tenantName}</p>
                <p className={styles.muted}>
                  {tenant.moduleKeys.length
                    ? tenant.moduleKeys.map((key) => t(moduleLabel(key))).join(", ")
                    : t("No modules assigned")}
                </p>
              </div>
              <Badge tone="neutral">{t("{count} modules", { count: tenant.moduleKeys.length })}</Badge>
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
