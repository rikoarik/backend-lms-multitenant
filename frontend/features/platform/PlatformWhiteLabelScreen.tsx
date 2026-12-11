"use client";

import { useState } from "react";
import { usePorts, useScreenData } from "@/lib/api/context";
import type { PlatformChangeResult, PlatformWhiteLabelPayload } from "@/lib/api/types";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { ConfirmDialog } from "@/components/ui/dialog";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { useT } from "@/lib/i18n/provider";
import { AccessNotice } from "./shared";
import styles from "./platform.module.css";

export function PlatformWhiteLabelScreen() {
  const { data, status, error, reload } = useScreenData("PL-08");
  if (status === "loading") return <LoadingState label="Loading white-label queue" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <WhiteLabelContent data={data} reload={reload} />;
}

function WhiteLabelContent({ data, reload }: { data: PlatformWhiteLabelPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [tenantId, setTenantId] = useState(data.request.tenantOptions[0]?.value ?? "");
  const [packageName, setPackageName] = useState("");
  const [platform, setPlatform] = useState<"iOS" | "Android">("iOS");
  const [reason, setReason] = useState("");
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<PlatformChangeResult | null>(null);

  const submit = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.requestPlatformChange({
        kind: "white_label_build",
        tenantId,
        packageName,
        platform,
        reason: reason.trim(),
      });
      setResult(response);
      if (response.status !== "validation_error") {
        setConfirmOpen(false);
        setReason("");
        setPackageName("");
        reload();
      }
    } catch {
      setResult({ status: "blocked", message: "The build request could not be submitted." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Platform console"
        title="White-label provisioning"
        description="Build and release queue. Store approval is external and never promised."
        meta={
          <>
            <Badge tone="neutral">{data.access.roleLabel}</Badge>
            <span>{t("As of {asOf}", { asOf: data.asOf })}</span>
            {data.summary.map((item) => (
              <Badge key={item.label} tone={item.tone}>
                {`${t(item.label)}: ${item.count}`}
              </Badge>
            ))}
          </>
        }
      />
      <AccessNotice access={data.access} />
      <Alert tone="warning" title={data.disclaimer.title}>
        {data.disclaimer.body}
      </Alert>
      {result ? (
        <Alert
          tone={result.status === "validation_error" || result.status === "blocked" ? "danger" : "info"}
          title="Build request"
        >
          {result.message}
        </Alert>
      ) : null}

      <Card title="Build & release queue" description="Platform pipeline metadata only; no binary or signing key is shown." flush>
        <DataTable table={data.table} />
      </Card>

      <div className={styles.grid2}>
        <Card title="Request a build" description="Contract review and the platform pipeline are required.">
          <div className={styles.formGrid}>
            <Field label="Tenant" htmlFor="wl-tenant">
              <Select id="wl-tenant" value={tenantId} onChange={(event) => setTenantId(event.target.value)}>
                {data.request.tenantOptions.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Platform" htmlFor="wl-platform">
              <Select
                id="wl-platform"
                value={platform}
                onChange={(event) => setPlatform(event.target.value === "Android" ? "Android" : "iOS")}
              >
                {data.request.platformOptions.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Package name" htmlFor="wl-package" hint="e.g. Nusantara Institute iOS">
              <Input
                id="wl-package"
                value={packageName}
                onChange={(event) => setPackageName(event.target.value)}
                placeholder="Tenant-branded app package"
              />
            </Field>
            <Field label="Reason" htmlFor="wl-reason" hint="At least 8 characters; stored with the audit entry.">
              <Input
                id="wl-reason"
                value={reason}
                onChange={(event) => setReason(event.target.value)}
                placeholder="e.g. release the approved v1.5 package"
              />
            </Field>
          </div>
          <ul className={styles.grantList} aria-label={t("Build requirements")}>
            {data.request.requirements.map((item) => (
              <li key={item} className={styles.grantRow}>
                <p className={styles.muted}>{t(item)}</p>
              </li>
            ))}
          </ul>
          <div className={styles.actions}>
            <Button
              variant="primary"
              disabledReason={data.request.disabledReason}
              onClick={() => setConfirmOpen(true)}
            >
              {data.request.confirmLabel}
            </Button>
            {data.request.disabledReason ? (
              <span className={styles.muted}>{t(data.request.disabledReason)}</span>
            ) : null}
          </div>
        </Card>
        <div className={styles.disclaimer}>
          <p className={styles.grantTitle}>{t(data.disclaimer.title)}</p>
          <p className={styles.muted}>{t(data.disclaimer.body)}</p>
          <ul className={styles.grantList}>
            {data.disclaimer.points.map((point) => (
              <li key={point}>
                <p className={styles.muted}>{t(point)}</p>
              </li>
            ))}
          </ul>
        </div>
      </div>

      {data.notes.map((note) => (
        <Alert key={note} tone="info">
          {note}
        </Alert>
      ))}

      <ConfirmDialog
        open={confirmOpen}
        title="Queue a white-label build?"
        confirmLabel="Queue request"
        pending={pending}
        onCancel={() => setConfirmOpen(false)}
        onConfirm={() => void submit()}
      >
        <div className={styles.stack}>
          <Alert tone="warning" title="Store approval is not promised">
            A queued build can still be rejected by the store. No release date is promised and no build starts from
            this request.
          </Alert>
          <Field label="Confirmation note" htmlFor="wl-confirm-note" hint="The reason recorded above is submitted with the request.">
            <Textarea
              id="wl-confirm-note"
              rows={2}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
              placeholder="Record the reason if it is still empty."
            />
          </Field>
          <p className={styles.muted}>
            {data.request.tenantOptions.find((option) => option.value === tenantId)?.label ?? t("Tenant")} ·{" "}
            {packageName || t("Unnamed package")} · {platform}
          </p>
        </div>
      </ConfirmDialog>
    </div>
  );
}
