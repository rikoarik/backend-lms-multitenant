"use client";

import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select } from "@/components/ui/forms";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { actionErrorMessage } from "@/lib/api/action-error";
import { useApp, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import { validateAccent } from "@/lib/config/branding";
import type { BrandingPayload, BrandingSaveResult, Locale } from "@/lib/api/types";
import { ScopeBar, ScopeNotice } from "./shared";
import styles from "./tenant.module.css";

const HEX_VALUE = /^#[0-9a-fA-F]{6}$/;

export function BrandingScreen({ tenantSlug }: { tenantSlug: string }) {
  const { scopeKey } = useApp();
  return <BrandingScope key={`${tenantSlug}:${scopeKey}`} tenantSlug={tenantSlug} />;
}

function BrandingScope({ tenantSlug }: { tenantSlug: string }) {
  const { data, status, error, reload } = useScreenData("TN-05", { tenantSlug });
  if (status === "loading") return <LoadingState label="Loading branding" />;
  if (status === "error" || !data || data.scope.slug !== tenantSlug) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  }
  return <BrandingContent data={data} tenantSlug={tenantSlug} />;
}

function BrandingContent({ data, tenantSlug }: { data: BrandingPayload; tenantSlug: string }) {
  const { ports, isDemo } = useApp();
  const t = useT();
  const [baseline, setBaseline] = useState(() => ({
    accent: data.accent.value ?? "",
    terminology: Object.fromEntries(data.terminology.map((item) => [item.key, item.value])),
    locale: data.locale.value,
    timeZone: data.timeZone.value,
    savedAt: data.savedAt,
  }));
  const [accent, setAccent] = useState(baseline.accent);
  const [terminology, setTerminology] = useState(baseline.terminology);
  const [locale, setLocale] = useState<Locale>(baseline.locale);
  const [timeZone, setTimeZone] = useState(baseline.timeZone);
  const [saving, setSaving] = useState(false);
  const [result, setResult] = useState<BrandingSaveResult | null>(null);
  const pending = useRef<AbortController | null>(null);

  const accentValue = accent.trim();
  const validation = validateAccent(accentValue);
  const editable = data.canEdit && !saving;
  const invalidAccent = accentValue !== "" && !validation.valid;
  const settingsEditable = isDemo && editable;
  const dirty = accent !== baseline.accent || (isDemo && (
    locale !== baseline.locale || timeZone !== baseline.timeZone
    || data.terminology.some(({ key }) => terminology[key] !== baseline.terminology[key])
  ));
  const swatchColor = HEX_VALUE.test(accentValue) ? accentValue : data.accent.fallback;
  const pickerValue = HEX_VALUE.test(swatchColor) ? swatchColor.toLowerCase() : undefined;

  useEffect(() => () => pending.current?.abort(), []);

  useEffect(() => {
    if (!dirty) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const touch = () => setResult(null);

  const reset = () => {
    setAccent(baseline.accent);
    setTerminology(baseline.terminology);
    setLocale(baseline.locale);
    setTimeZone(baseline.timeZone);
    setResult(null);
  };

  const save = async () => {
    if (!editable || !dirty || invalidAccent || pending.current) return;
    const request = new AbortController();
    pending.current = request;
    setSaving(true);
    setResult(null);
    try {
      const demoSettings = isDemo ? { terminology, locale, timeZone } : undefined;
      const response = await ports.actions.saveBranding(
        { tenantSlug, accent: accentValue, demoSettings }, request.signal,
      );
      if (request.signal.aborted) return;
      setResult(response);
      if (response.status === "saved") {
        setBaseline({ accent: response.accent, savedAt: response.savedAt, terminology, locale, timeZone });
        setAccent(response.accent);
      }
    } catch (error) {
      if (!request.signal.aborted) {
        setResult({ status: "blocked", message: actionErrorMessage(error, "Branding could not be submitted.") });
      }
    } finally {
      pending.current = null;
      if (!request.signal.aborted) setSaving(false);
    }
  };

  const accentNote = validation.valid
    ? "Accepted: 14px text reaches 4.5:1 contrast against this accent."
    : accentValue === ""
      ? "No tenant accent set; the platform accent is used."
      : "Rejected: use a 6-digit hex value that keeps 14px text at 4.5:1 with white or dark text.";

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Settings"
        title="Branding & terminology"
        description={
          "Tenant branding is validated configuration, not arbitrary CSS. "
          + "Accent, terminology, locale and domain come from approved settings."
        }
        actions={
          <>
            <Button
              variant="primary"
              loading={saving}
              disabled={!editable || !dirty || invalidAccent}
              disabledReason={!dirty ? "There are no unsaved changes." : undefined}
              onClick={() => void save()}
            >
              Save branding
            </Button>
            <Button variant="tertiary" onClick={reset} disabled={!dirty || saving}>
              Discard changes
            </Button>
          </>
        }
        meta={
          <>
            <span>{t("Last saved")} {t(baseline.savedAt)}</span>
            <Badge tone={data.canEdit ? "success" : "neutral"}>
              {data.canEdit ? t("Can edit") : t("Read-only role")}
            </Badge>
            <Badge tone="neutral">
              {t(baseline.savedAt === "Not saved yet" ? "Not saved yet" : "Server-stored configuration")}
            </Badge>
          </>
        }
      />

      <ScopeBar scope={data.scope} />
      <ScopeNotice scope={data.scope} />

      {dirty ? (
        <div className={styles.unsavedBar} role="status">
          <strong>{t("Unsaved changes")}</strong>
          <span>
            {t("Save or discard before leaving. Reloading the page prompts you if there are unsaved changes.")}
          </span>
          <Button
            size="sm"
            variant="primary"
            disabled={!editable || invalidAccent}
            loading={saving}
            onClick={() => void save()}
          >
            {t("Save now")}
          </Button>
          <Button size="sm" variant="secondary" disabled={saving} onClick={reset}>
            {t("Discard")}
          </Button>
        </div>
      ) : null}

      {result ? (
        <Alert tone={result.status === "saved" ? "success" : "danger"} title="Branding result">
          {t(result.message)}
        </Alert>
      ) : null}

      <Card
        title="Accent color"
        description="Only the accent is tenant-controlled. Status, warning and danger colors are never recolored."
        action={
          <Badge tone={validation.valid ? "success" : accentValue === "" ? "neutral" : "warning"}>
            {accentValue === ""
              ? t("Platform default")
              : t(validation.valid ? "Contrast passes" : "Contrast check failed")}
          </Badge>
        }
      >
        <Field
          label="Accent hex value"
          htmlFor="brand-accent"
          hint={accentNote}
          error={
            result?.status === "validation_error" && result.fields.includes("accent")
              ? result.message
              : undefined
          }
        >
          <div className={styles.accentControl}>
            <span
              className={styles.swatch}
              style={{ "--tenant-accent": swatchColor } as CSSProperties}
              data-disabled={!editable || undefined}
            >
              <input
                type="color"
                className={styles.colorPicker}
                value={pickerValue}
                disabled={!editable}
                aria-label={t("Pick accent color")}
                title={t("Pick accent color")}
                onChange={(event) => {
                  setAccent(event.target.value.toUpperCase());
                  touch();
                }}
              />
            </span>
            <div className={styles.accentInputWrap}>
              <Input
                id="brand-accent"
                value={accent}
                invalid={invalidAccent}
                onChange={(event) => {
                  setAccent(event.target.value);
                  touch();
                }}
                placeholder="6 digits, e.g. 1767C5"
                disabled={!editable}
              />
            </div>
            <Button
              size="md"
              variant="secondary"
              disabled={accent.trim() === "" || !editable}
              disabledReason={
                !editable
                  ? "Changing the accent requires organization administration."
                  : accent.trim() === ""
                    ? "The platform accent is already in use."
                    : undefined
              }
              onClick={() => {
                setAccent("");
                touch();
              }}
            >
              {t("Use platform default")}
            </Button>
          </div>
        </Field>
        <p className={styles.accentPolicy}>{t(data.accent.note)}</p>
      </Card>

      <Card
        title="Terminology"
        description="Display labels follow the template. Canonical IDs, permissions and data do not change."
        action={<Badge tone="neutral">{data.scope.preset.replaceAll("_", " ")}</Badge>}
      >
        <div className={styles.terminologyGrid}>
          {data.terminology.map((item) => (
            <Field key={item.key} label={item.label} htmlFor={`term-${item.key}`} hint={item.example}>
              <Input
                id={`term-${item.key}`}
                value={terminology[item.key] ?? ""}
                onChange={(event) => {
                  setTerminology({ ...terminology, [item.key]: event.target.value });
                  touch();
                }}
                disabled={!settingsEditable}
              />
            </Field>
          ))}
        </div>
        <p className={styles.fieldNote}>{t(data.terminologyDisabledReason)}</p>
      </Card>

      <div className={styles.grid2}>
        <Card title="Locale & time zone" description="Display preferences for this workspace.">
          <div className={styles.formGrid}>
            <Field label="Default locale" htmlFor="brand-locale" hint={data.locale.note}>
              <Select
                id="brand-locale"
                value={locale}
                onChange={(event) => {
                  setLocale(event.target.value === "id" ? "id" : "en");
                  touch();
                }}
                disabled={!settingsEditable}
              >
                {data.locale.options.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Default time zone" htmlFor="brand-tz" hint={data.timeZone.note}>
              <Select
                id="brand-tz"
                value={timeZone}
                onChange={(event) => {
                  setTimeZone(event.target.value);
                  touch();
                }}
                disabled={!settingsEditable}
              >
                {data.timeZone.options.map((option) => (
                  <option key={option} value={option}>
                    {option}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
        </Card>

        <Card
          title="Custom domain"
          description="The canonical workspace route always remains available."
          action={
            <Badge
              tone={
                data.domain.status === "verified" ? "success"
                  : data.domain.status === "pending" ? "warning" : "neutral"
              }
            >
              {data.domain.status}
            </Badge>
          }
        >
          <DefinitionList
            items={[
              { label: "Host", value: data.domain.host },
              { label: "DNS record", value: data.domain.dnsRecord },
              { label: "Last checked", value: data.domain.checkedAt ?? "Not checked" },
            ]}
          />
          <div className={styles.cardActions}>
            <Button size="sm" variant="secondary" disabledReason={data.domainDisabledReason}>
              Verify domain
            </Button>
            <span className={styles.muted}>{t(data.domain.note)}</span>
          </div>
        </Card>
      </div>

      <Card
        title="Preview"
        description={
          "Desktop and mobile preview use the current unsaved values. "
          + "Nothing is applied until the server confirms a save."
        }
      >
        <div className={styles.previewGrid}>
          <div className={styles.previewSurface}>
            <div className={styles.previewBrand}>
              <span
                className={styles.previewDot}
                style={{ "--preview-accent": swatchColor } as CSSProperties}
                aria-hidden="true"
              />
              <span className={styles.previewName}>{data.preview.productName}</span>
            </div>
            <div className={styles.previewNav}>
              {data.preview.navLabels.map((label) => (
                <span key={label}>{t(label)}</span>
              ))}
            </div>
            <p className={styles.fieldNote}>
              {t(terminology.learner ?? "Learner")} · {t(terminology.instructor ?? "Instructor")} ·{" "}
              {t(terminology.organization ?? "Organization")}
            </p>
          </div>
          <div className={styles.previewPhone}>
            <div className={styles.previewBrand}>
              <span
                className={styles.previewDot}
                style={{ "--preview-accent": swatchColor } as CSSProperties}
                aria-hidden="true"
              />
              <span className={styles.previewName}>{data.preview.productName}</span>
            </div>
            <div className={styles.previewNav}>
              {data.preview.mobileNavLabels.map((label) => (
                <span key={label}>{t(label)}</span>
              ))}
            </div>
            <p className={styles.fieldNote}>{t(data.preview.footerNote)}</p>
          </div>
        </div>
      </Card>

      <Alert tone="info" title="Branding scope">
        {t("{note} Global account and platform console keep the neutral DexSkill theme.", { note: t(data.note) })}
      </Alert>
    </div>
  );
}
