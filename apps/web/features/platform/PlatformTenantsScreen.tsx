"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { usePorts } from "@/lib/api/context";
import type { PlatformChangeResult, PlatformTenantVM, PlatformTenantsPayload } from "@/lib/api/types";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input, SearchInput, Select } from "@/components/ui/forms";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice, SupportAccessPanel, SupportBanner, usePlatformScreen } from "./shared";
import styles from "./platform.module.css";

export function PlatformTenantsScreen() {
  const params = useSearchParams();
  const tenant = params.get("tenant") ?? undefined;
  const { data, status, error, reload } = usePlatformScreen("PL-02", { id: tenant });
  if (status === "error") {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  if (!data) return <LoadingState label="Loading tenants" />;
  return <TenantsContent data={data} reload={reload} />;
}

function TenantsContent({ data, reload }: { data: PlatformTenantsPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const router = useRouter();
  const pathname = usePathname();
  const [lifecycle, setLifecycle] = useState("all");
  const [preset, setPreset] = useState("all");
  const [query, setQuery] = useState("");
  const [action, setAction] = useState<{ kind: "suspend" | "resume"; tenant: PlatformTenantVM } | null>(null);
  const [reason, setReason] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<PlatformChangeResult | null>(null);

  // The live endpoint returns only id/name/slug, so no PlatformTenantVM can be
  // built. In that case the server rows are rendered as-is instead of being
  // filtered away by an empty list.
  const hasTenantVms = data.tenants.length > 0;
  const visible = hasTenantVms
    ? data.tenants.filter((item) => {
        if (lifecycle !== "all" && item.lifecycle !== lifecycle) return false;
        if (preset !== "all" && item.preset !== preset) return false;
        if (query.trim()) {
          const haystack = `${item.name} ${item.slug} ${item.ownerName}`.toLowerCase();
          if (!haystack.includes(query.trim().toLowerCase())) return false;
        }
        return true;
      })
    : [];
  const visibleIds = new Set(visible.map((item) => item.id));
  const needle = query.trim().toLowerCase();
  const table = hasTenantVms
    ? {
        ...data.table,
        rows: data.table.rows.filter((row) => visibleIds.has(row.id)),
        total: visible.length,
      }
    : {
        ...data.table,
        rows: data.table.rows.filter(
          (row) => !needle || Object.values(row.cells).some((cell) => cell.text.toLowerCase().includes(needle)),
        ),
        total: data.table.rows.length,
      };

  const openDetail = (slug: string) => {
    router.replace(`${pathname}?tenant=${slug}`, { scroll: false });
  };

  const runLifecycle = async () => {
    if (!action) return;
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.requestPlatformChange(
        action.kind === "suspend"
          ? { kind: "suspend", tenantId: action.tenant.id, reason, confirmation }
          : { kind: "resume", tenantId: action.tenant.id, reason },
      );
      setResult(response);
      if (response.status !== "validation_error") {
        setAction(null);
        setReason("");
        setConfirmation("");
        if (response.status !== "requires_reauth") reload();
      }
    } catch {
      setResult({ status: "blocked", message: "The lifecycle request could not be submitted." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console"
        title="Tenants"
        description="Lifecycle, plan metadata and scoped support access. Tenant-private content is never shown."
        meta={
          <>
            <Badge tone="neutral">{data.access.roleLabel}</Badge>
            <span>{t("{count} tenants · as of {asOf}", { count: data.tenants.length, asOf: data.asOf })}</span>
          </>
        }
      />
      <AccessNotice access={data.access} />
      {data.access.role === "platform_admin" ? (
        <SupportBanner grant={data.supportAccess.current} reload={reload} />
      ) : null}
      {result && (result.status !== "validation_error" || action === null) ? (
        <Alert
          tone={
            result.status === "validation_error" || result.status === "blocked"
              ? "danger"
              : result.status === "requires_reauth"
                ? "warning"
                : "info"
          }
          title="Lifecycle request"
        >
          {result.message}
        </Alert>
      ) : null}

      <Card
        title="Tenant list"
        description="Filters narrow the list; they never widen the platform grant."
        flush
      >
        <div className={styles.filterRowFlush}>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="tenant-lifecycle">
              {t("Lifecycle")}
            </label>
            <Select id="tenant-lifecycle" value={lifecycle} onChange={(event) => setLifecycle(event.target.value)}>
              {data.filters.lifecycles.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="tenant-preset">
              {t("Preset")}
            </label>
            <Select id="tenant-preset" value={preset} onChange={(event) => setPreset(event.target.value)}>
              {data.filters.presets.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </Select>
          </div>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="tenant-search">
              {t("Search")}
            </label>
            <SearchInput
              id="tenant-search"
              label="Search tenants by name, slug or owner"
              placeholder="Name, slug or owner"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
          </div>
        </div>
        <DataTable table={table} />
      </Card>

      <Card
        title={data.detail ? data.detail.tenant.name : "Tenant detail"}
        description="Owner metadata is only unmasked with an active support grant."
      >
        <div className={styles.filterRow}>
          <div className={styles.filterField}>
            <label className={styles.filterLabel} htmlFor="tenant-detail">
              {t("Inspect tenant")}
            </label>
            <Select
              id="tenant-detail"
              value={data.detail?.tenant.slug ?? ""}
              onChange={(event) => openDetail(event.target.value)}
            >
              {data.tenants.map((item) => (
                <option key={item.id} value={item.slug}>
                  {item.name}
                </option>
              ))}
            </Select>
          </div>
        </div>
        {data.detail ? (
          <div className={styles.grid2}>
            <div>
              <DefinitionList
                items={[
                  { label: "Slug", value: `/t/${data.detail.tenant.slug}` },
                  {
                    label: "Lifecycle",
                    value: <Badge tone={data.detail.tenant.lifecycle === "active" ? "success" : data.detail.tenant.lifecycle === "past_due" ? "warning" : "neutral"}>{data.detail.tenant.lifecycleLabel}</Badge>,
                  },
                  { label: "Plan version", value: `${data.detail.plan.name} ${data.detail.plan.version}` },
                  { label: "Plan limits", value: data.detail.plan.limits.map((item) => t(item)).join(" · ") },
                  {
                    label: "Owner email",
                    value: data.detail.ownerEmailVisible
                      ? data.detail.ownerEmail
                      : "Masked: active support grant required",
                  },
                  ...data.detail.usage.map((item) => ({ label: item.label, value: item.value })),
                ]}
              />
              <p className={styles.muted}>{t(data.detail.authorizationNote)}</p>
              <div className={styles.actions}>
                <Button
                  variant="danger"
                  size="sm"
                  disabledReason={data.lifecycle.suspendDisabledReason}
                  onClick={() => { setResult(null); setReason(""); setConfirmation(""); setAction({ kind: "suspend", tenant: data.detail!.tenant }); }}
                >
                  Suspend tenant
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  disabledReason={data.lifecycle.resumeDisabledReason}
                  onClick={() => { setResult(null); setReason(""); setConfirmation(""); setAction({ kind: "resume", tenant: data.detail!.tenant }); }}
                >
                  Resume tenant
                </Button>
              </div>
            </div>
            <div>
              <p className={styles.filterLabel}>{t("Permitted areas")}</p>
              <ul className={styles.grantList}>
                {data.detail.permittedAreas.map((area) => (
                  <li key={area.label} className={styles.grantRow}>
                    <div className={styles.grantBody}>
                      <p className={styles.grantTitle}>
                        {t(area.label)}{" "}
                        <Badge tone={area.available ? "success" : "neutral"}>
                          {area.available ? "Available" : "Restricted"}
                        </Badge>
                      </p>
                      <p className={styles.muted}>{t(area.detail)}</p>
                    </div>
                  </li>
                ))}
              </ul>
              <p className={styles.muted}>{t(data.lifecycle.reauthNote)}</p>
            </div>
          </div>
        ) : (
          <p className={styles.muted}>{t("Select a tenant to inspect its authorized metadata.")}</p>
        )}
      </Card>

      {data.access.role === "platform_admin" ? (
        <SupportAccessPanel
          panel={data.supportAccess}
          access={data.access}
          reload={reload}
        />
      ) : (
        <Alert tone="info" title="Read-only platform role">
          Support can request scoped access from the Support case queue. Tenant lifecycle, role approval and
          access changes require a platform administrator.
        </Alert>
      )}

      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}

      <ConfirmDialog
        open={action !== null}
        title={
          action?.kind === "suspend"
            ? t("Suspend {name}?", { name: action.tenant.name })
            : t("Resume {name}?", { name: action?.tenant.name ?? "" })
        }
        confirmLabel={action?.kind === "suspend" ? "Suspend (requires re-auth)" : "Resume (requires re-auth)"}
        destructive
        pending={pending}
        onCancel={() => setAction(null)}
        onConfirm={() => void runLifecycle()}
      >
        {action ? (
          <div className={styles.stack}>
            {result && result.status === "validation_error" ? (
              <Alert tone="danger" title="Check required details">
                {result.message}
              </Alert>
            ) : null}
            <Alert tone="warning" title="Consequences">
              <ul>
                {(action.kind === "suspend" ? data.lifecycle.suspendConsequences : data.lifecycle.resumeConsequences).map(
                  (item) => (
                    <li key={item}>{t(item)}</li>
                  ),
                )}
              </ul>
            </Alert>
            <p className={styles.muted}>
              {t("Requirements")}: {data.lifecycle.suspendRequirements.map((item) => t(item)).join(" · ")}
            </p>
            <Field label="Reason" htmlFor="lifecycle-reason" required hint="At least 8 characters; recorded in the platform audit.">
              <Input id="lifecycle-reason" value={reason} onChange={(event) => setReason(event.target.value)} />
            </Field>
            {action.kind === "suspend" ? (
              <Field label="Type the tenant slug to confirm" htmlFor="lifecycle-confirm" required hint={action.tenant.slug}>
                <Input
                  id="lifecycle-confirm"
                  value={confirmation}
                  onChange={(event) => setConfirmation(event.target.value)}
                />
              </Field>
            ) : null}
            <p className={styles.muted}>{t(data.lifecycle.reauthNote)}</p>
          </div>
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
