"use client";

import { useState } from "react";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Field, Input, Textarea } from "@/components/ui/forms";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { TenantMutationResult, WhiteLabelPayload } from "@/lib/api/types";
import { DemoDataBadge, ScopeBar, ScopeNotice, ScrollableRegion, StageStepper } from "./shared";
import styles from "./tenant.module.css";

type WlField = "packageName" | "appName" | "bundleId" | "domain" | "themeAccent" | "iconRef" | "note";

const WL_FIELD_IDS: Record<WlField, string> = {
  packageName: "wl-package-name",
  appName: "wl-app-name",
  bundleId: "wl-bundle-id",
  domain: "wl-domain",
  themeAccent: "wl-theme-accent",
  iconRef: "wl-icon-ref",
  note: "wl-note",
};

const WL_FIELD_LABELS: Record<WlField, string> = {
  packageName: "Package name",
  appName: "App name",
  bundleId: "Bundle identifier",
  domain: "Tenant domain",
  themeAccent: "Theme accent",
  iconRef: "App icon",
  note: "Note",
};

export function WhiteLabelScreen() {
  const { data, status, error, reload } = useScreenData("TN-11");
  if (status === "loading") return <LoadingState label="Loading white-label request" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <WhiteLabelContent data={data} reload={reload} />;
}

function WhiteLabelContent({ data, reload }: { data: WhiteLabelPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const released = data.request.status === "released" || data.request.status === "approved";
  const configLocked = Boolean(data.configDisabledReason);

  const [values, setValues] = useState<Record<WlField, string>>({
    packageName: "",
    appName: "",
    bundleId: "",
    domain: "",
    themeAccent: "",
    iconRef: "",
    note: "",
  });
  const [fieldError, setFieldError] = useState<{ field: WlField; message: string } | null>(null);
  const [result, setResult] = useState<TenantMutationResult | null>(null);
  const [busy, setBusy] = useState(false);

  const setValue = (field: WlField, value: string) => {
    setValues((current) => ({ ...current, [field]: value }));
    setFieldError(null);
  };

  const runSubmit = async () => {
    if (busy) return;
    const fail = (field: WlField, message: string) => {
      setFieldError({ field, message });
      setResult(null);
    };
    const packageName = values.packageName.trim();
    if (!packageName || [...packageName].length < 2 || [...packageName].length > 80) {
      fail("packageName", "Package name must be 2-80 characters.");
      return;
    }
    const appName = values.appName.trim();
    if (!appName || [...appName].length < 2 || [...appName].length > 60) {
      fail("appName", "App name must be 2-60 characters.");
      return;
    }
    const bundleId = values.bundleId.trim();
    const bundlePattern = /^[A-Za-z][A-Za-z0-9]*(\.[A-Za-z0-9][A-Za-z0-9-]*)+$/;
    if (!bundleId || !bundlePattern.test(bundleId)) {
      fail("bundleId", "Bundle identifier must be a reverse-DNS identifier such as id.example.app.");
      return;
    }
    const domain = values.domain.trim().toLowerCase();
    if (domain && !/^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$/.test(domain)) {
      fail("domain", "Domain must be a hostname without scheme, port or path.");
      return;
    }
    const accent = values.themeAccent.trim().toUpperCase();
    if (accent && !/^#[0-9A-F]{6}$/.test(accent)) {
      fail("themeAccent", "Theme accent must be a 6-digit hex colour such as #1767C5.");
      return;
    }
    const iconRef = values.iconRef.trim();
    if (iconRef && (iconRef.length > 200 || /[/\\]/.test(iconRef) || iconRef.includes(".."))) {
      fail("iconRef", "App icon must be a file reference, not a path.");
      return;
    }
    if ([...values.note.trim()].length > 500) {
      fail("note", "Note must be at most 500 characters.");
      return;
    }
    setFieldError(null);
    setBusy(true);
    setResult(null);
    try {
      const response = await ports.actions.submitWhiteLabel?.({
        packageName: values.packageName.trim(),
        appName: values.appName.trim(),
        bundleId: values.bundleId.trim(),
        domain: domain || undefined,
        themeAccent: accent || undefined,
        iconRef: iconRef || undefined,
        note: values.note.trim() || undefined,
      });
      if (response) {
        setResult(response);
        if (response.status === "validation_error" && response.fields?.length) {
          const field = response.fields[0];
          if (field !== undefined && field in WL_FIELD_IDS) {
            setFieldError({ field: field as WlField, message: response.message });
          }
        } else if (
          response.status === "saved" ||
          response.status === "queued" ||
          response.status === "recorded"
        ) {
          reload();
        }
      }
    } catch {
      setResult({ status: "blocked", message: "The white-label request could not be submitted." });
    } finally {
      setBusy(false);
    }
  };

  const fieldProps = (field: WlField) => ({
    id: WL_FIELD_IDS[field],
    value: values[field],
    onChange: (event: { target: { value: string } }) => setValue(field, event.target.value),
    invalid: fieldError?.field === field,
  });

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings · owner only"
        title="White-label app package"
        description="A tenant-branded app shares the same codebase, backend contracts and security. Build success is not store approval."
        actions={
          <>
            <Button
              variant="primary"
              disabledReason={data.requestDisabledReason}
              loading={busy}
              onClick={() => void runSubmit()}
            >
              {t("Submit white-label request")}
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
            <DemoDataBadge />
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />

      <Alert tone="warning" title="Store approval is not promised">
        {data.approval.disclaimer}
      </Alert>

      {result ? (
        <Alert
          tone={result.status === "requires_reauth" ? "warning" : result.status === "blocked" ? "danger" : "info"}
          title="Request result"
        >
          {result.message}
        </Alert>
      ) : null}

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

      {data.submitAllowed !== undefined ? (
        <Card
          title="Submit a white-label request"
          description="Records a request for platform review only. No build, signing or store submission is queued."
        >
          {data.submitAllowed ? (
            <div className={styles.dialogForm}>
              <div className={styles.formGrid}>
                <Field
                  label={WL_FIELD_LABELS.packageName}
                  htmlFor={WL_FIELD_IDS.packageName}
                  required
                  hint="2-80 characters."
                  error={fieldError?.field === "packageName" ? t(fieldError.message) : undefined}
                >
                  <Input {...fieldProps("packageName")} placeholder={t("Package name")} />
                </Field>
                <Field
                  label={WL_FIELD_LABELS.appName}
                  htmlFor={WL_FIELD_IDS.appName}
                  required
                  hint="2-60 characters."
                  error={fieldError?.field === "appName" ? t(fieldError.message) : undefined}
                >
                  <Input {...fieldProps("appName")} placeholder={t("App name")} />
                </Field>
                <Field
                  label={WL_FIELD_LABELS.bundleId}
                  htmlFor={WL_FIELD_IDS.bundleId}
                  required
                  hint="Reverse-DNS identifier such as id.example.app."
                  error={fieldError?.field === "bundleId" ? t(fieldError.message) : undefined}
                >
                  <Input {...fieldProps("bundleId")} placeholder="id.example.app" />
                </Field>
                <Field
                  label={WL_FIELD_LABELS.domain}
                  htmlFor={WL_FIELD_IDS.domain}
                  hint="Optional hostname without scheme, port or path."
                  error={fieldError?.field === "domain" ? t(fieldError.message) : undefined}
                >
                  <Input {...fieldProps("domain")} placeholder="app.example.com" />
                </Field>
                <Field
                  label={WL_FIELD_LABELS.themeAccent}
                  htmlFor={WL_FIELD_IDS.themeAccent}
                  hint="Optional 6-digit hex colour such as #1767C5."
                  error={fieldError?.field === "themeAccent" ? t(fieldError.message) : undefined}
                >
                  <Input {...fieldProps("themeAccent")} placeholder="#1767C5" />
                </Field>
                <Field
                  label={WL_FIELD_LABELS.iconRef}
                  htmlFor={WL_FIELD_IDS.iconRef}
                  hint="Optional file reference, not a path."
                  error={fieldError?.field === "iconRef" ? t(fieldError.message) : undefined}
                >
                  <Input {...fieldProps("iconRef")} placeholder={t("App icon")} />
                </Field>
              </div>
              <Field
                label={WL_FIELD_LABELS.note}
                htmlFor={WL_FIELD_IDS.note}
                hint="Optional note for the platform reviewer, at most 500 characters."
                error={fieldError?.field === "note" ? t(fieldError.message) : undefined}
              >
                <Textarea {...fieldProps("note")} rows={3} placeholder={t("Note")} />
              </Field>
              <div className={styles.cardActions}>
                <Button size="sm" variant="primary" loading={busy} onClick={() => void runSubmit()}>
                  {t("Submit white-label request")}
                </Button>
              </div>
              <p className={styles.fieldNote}>
                {t(
                  "Submitting records a request only; entitlement review and any decision belong to the" +
                    " platform operator.",
                )}
              </p>
            </div>
          ) : (
            <p className={styles.fieldNote}>
              {data.requestDisabledReason ? t(data.requestDisabledReason) : null}
            </p>
          )}
        </Card>
      ) : null}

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
