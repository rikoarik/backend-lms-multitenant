"use client";

import { useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { isPortError } from "@/lib/api/errors";
import { useT } from "@/lib/i18n/provider";
import type {
  ImportMappingPayload,
  LearningMutationResult,
  ReportCatalogPayload,
} from "@/lib/api/types";
import styles from "./reporting.module.css";

function ScopeBar({ scope }: { scope: ReportCatalogPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Reporting scope")}>
      <span className={styles.scopeItem}>{scope.tenantName}</span>
      <span className={styles.scopeItem}>{t(scope.roleLabel)}</span>
      <span className={styles.scopeItem}>{t(scope.branchLabel)}</span>
      {showBranchBadge ? (
        <Badge tone={scope.branchScope === "all" ? "neutral" : "accent"}>
          {scope.branchScope === "all" ? t("All permitted branches") : t("Single branch")}
        </Badge>
      ) : null}
    </div>
  );
}

function ResultAlert({ result }: { result: LearningMutationResult | null }) {
  const t = useT();
  if (!result) return null;
  const tone =
    result.status === "validation_error" || result.status === "blocked"
      ? "warning"
      : result.status === "queued"
        ? "info"
        : "success";
  return (
    <Alert tone={tone} title={result.status.replaceAll("_", " ")}>
      {t(result.message)}
    </Alert>
  );
}

function Page({
  eyebrow,
  title,
  description,
  scope,
  children,
}: {
  eyebrow: string;
  title: string;
  description?: string;
  scope: ReportCatalogPayload["scope"];
  children: React.ReactNode;
}) {
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={eyebrow} title={title} description={description} />
      <ScopeBar scope={scope} />
      {children}
    </div>
  );
}

/* ------------------------------------------------------------------ RP-01 */

export function ReportCatalogScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("RP-01");
  const [selectedId, setSelectedId] = useState("");
  const [savedViewId, setSavedViewId] = useState("");
  if (status === "loading") return <LoadingState label="Loading reports" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  const selected = data.definitions.find((definition) => definition.id === selectedId) ?? data.definitions[0] ?? null;
  const selectedView = data.savedViews.find((view) => view.id === savedViewId) ?? null;
  return (
    <Page eyebrow="Reporting" title="Reports" description={data.period.label} scope={data.scope}>
      {data.definitions.length === 0 ? (
        <EmptyState title="No reports configured" description="A report appears once its definition and period are configured." />
      ) : (
        <div className={styles.twoCol}>
          <Card title="Report definitions">
            <div className={styles.formRow}>
              <Field label="Report" htmlFor="report-select" hint="Definitions are explicit; a missing value is not zero.">
                <Select id="report-select" value={selectedId || data.definitions[0]?.id || ""} onChange={(event) => setSelectedId(event.target.value)}>
                  {data.definitions.map((definition) => (
                    <option key={definition.id} value={definition.id}>
                      {definition.label}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <DataTable table={data.table} />
            <p className={styles.muted}>{t(data.nullNote)}</p>
          </Card>
          <div className={styles.stack}>
            {selected ? (
              <Card title={selected.label} description={selected.description}>
                <DefinitionList
                  items={[
                    { label: "Metric", value: selected.metric },
                    { label: "Aggregation", value: selected.aggregation },
                    { label: "Period", value: selected.period },
                    { label: "Scope", value: selected.scope },
                    { label: "Exclusions", value: selected.exclusions },
                    { label: "Value", value: selected.value ?? "Not measured" },
                  ]}
                />
                <p className={styles.muted}>{t(selected.valueNote)}</p>
              </Card>
            ) : null}
            <Card title="Saved views">
              {data.savedViews.length > 0 ? (
                <div className={styles.formRow}>
                  <Field label="Saved view" htmlFor="saved-view-select" hint="Preview only; selecting a view does not apply filters or notify anyone.">
                    <Select id="saved-view-select" value={savedViewId} onChange={(event) => setSavedViewId(event.target.value)}>
                      <option value="">{t("Choose a saved view")}</option>
                      {data.savedViews.map((view) => (
                        <option key={view.id} value={view.id}>
                          {view.label}
                        </option>
                      ))}
                    </Select>
                  </Field>
                </div>
              ) : null}
              <ul className={styles.list}>
                {data.savedViews.map((view) => (
                  <li key={view.id} className={styles.listItem}>
                    <div className={styles.listBody}>
                      <span className={styles.listTitle}>{t(view.label)}</span>
                      <span className={styles.listMeta}>
                        {t(view.scopeLabel)} · {t(view.periodLabel)} · {t(view.owner)}
                      </span>
                    </div>
                    <Badge tone={view.tone}>{view.tone === "accent" ? "Shared" : "Personal"}</Badge>
                  </li>
                ))}
              </ul>
              {selectedView ? (
                <DefinitionList
                  items={[
                    { label: "Label", value: selectedView.label },
                    { label: "Scope", value: selectedView.scopeLabel },
                    { label: "Period", value: selectedView.periodLabel },
                    { label: "Owner", value: selectedView.owner },
                  ]}
                />
              ) : null}
            </Card>
          </div>
        </div>
      )}
      <Card title="Notes">
        <ul className={styles.list}>
          {data.notes.map((note) => (
            <li key={note} className={styles.listMeta}>
              {t(note)}
            </li>
          ))}
        </ul>
      </Card>
    </Page>
  );
}

/* ------------------------------------------------------------------ RP-02 */

export function ReportExportsScreen() {
  const { isDemo, scopeKey } = useApp();
  return <ReportExportsContent key={isDemo ? "demo" : scopeKey} />;
}

function ReportExportsContent() {
  const t = useT();
  const { ports, isDemo } = useApp();
  const { data, status, error, reload } = useScreenData("RP-02");
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [definitionId, setDefinitionId] = useState("");
  const [format, setFormat] = useState<"csv" | "xlsx">("csv");
  if (status === "loading") return <LoadingState label="Loading export jobs" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  const selectedDefinition = definitionId || data.options[0]?.value || "";

  async function request() {
    try {
      const outcome = await ports.actions.requestReportExport({
        definitionId: selectedDefinition, format, ...(!isDemo ? { tenantSlug: data?.scope.slug } : {}),
      });
      setResult(outcome);
      if (outcome.status === "queued" || outcome.status === "recorded") reload();
    } catch (error) {
      setResult({ status: "blocked", message: !isDemo && isPortError(error) ? error.message : "The export request could not be submitted." });
    }
  }

  return (
    <Page eyebrow="Reporting" title="Exports" description="Export jobs stay queued without a worker." scope={data.scope}>
      <ResultAlert result={result} />
      <Card title="Request an export" description={data.worker.note}>
        {data.options.length === 0 ? (
          <EmptyState
            title="No reports configured"
            description="A report appears once its definition and period are configured."
          />
        ) : (
          <>
            <div className={styles.formRow}>
              <Field label="Report" htmlFor="export-report" hint="Only reports in your scope can be exported.">
                <Select id="export-report" value={selectedDefinition} onChange={(event) => setDefinitionId(event.target.value)}>
                  {data.options.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Format" htmlFor="export-format" hint={data.formats.find((entry) => entry.value === format)?.note}>
                <Select id="export-format" value={format} onChange={(event) => setFormat(event.target.value === "xlsx" ? "xlsx" : "csv")}>
                  {data.formats.map((entry) => (
                    <option key={entry.value} value={entry.value}>
                      {entry.label}
                    </option>
                  ))}
                </Select>
              </Field>
              <div className={styles.actions}>
                <Button variant="primary" onClick={request}>{t("Queue export")}</Button>
              </div>
            </div>
            <p className={styles.muted}>{t(data.expiryPolicy)}</p>
          </>
        )}
      </Card>
      <Card title="Export jobs" description="A queued job has no file. Nothing here can be downloaded.">
        <DataTable table={data.table} />
        <ul className={styles.list}>
          {data.jobs.map((job) => (
            <li key={job.id} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listTitle}>{t(job.label)}</span>
                <span className={styles.listMeta}>{t(job.detail)}</span>
              </div>
              <div className={styles.inline}>
                <Badge tone={job.tone}>{job.stateLabel}</Badge>
                <Button variant="secondary" size="sm" disabledReason={job.downloadDisabledReason}>
                  Download
                </Button>
              </div>
            </li>
          ))}
        </ul>
      </Card>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </Page>
  );
}

/* ------------------------------------------------------------------ IN-01 */

export function IntegrationsScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("IN-01");
  if (status === "loading") return <LoadingState label="Loading integrations" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <Page eyebrow="Integrations" title="Connected services" description={data.credentialPolicy} scope={data.scope}>
      <Card title="Integrations">
        <ul className={styles.list}>
          {data.integrations.map((integration) => (
            <li key={integration.id} className={styles.listItem}>
              <div className={styles.listBody}>
                <span className={styles.listTitle}>{t(integration.name)}</span>
                <span className={styles.listMeta}>
                  {t(integration.category)} ·{" "}
                  {integration.credential.state === "configured"
                    ? t("Credential recorded")
                    : t("no credential stored")}
                </span>
              </div>
              <div className={styles.inline}>
                <Badge tone={integration.tone}>{integration.stateLabel}</Badge>
                <Button variant="secondary" size="sm" disabledReason={integration.actionDisabledReason}>
                  Verify
                </Button>
              </div>
            </li>
          ))}
        </ul>
        <p className={styles.muted}>{t(data.verifyDisabledReason)}</p>
      </Card>
      <div className={styles.twoCol}>
        <Card title="Webhook endpoints" description={data.webhooks.signatureNote}>
          <DataTable table={data.webhooks.table} />
        </Card>
        <Card title="Delivery log" description={data.webhooks.retryDisabledReason}>
          <DataTable table={data.webhooks.deliveryTable} />
          <div className={styles.actions}>
            <Button variant="secondary" size="sm" disabledReason={data.webhooks.retryDisabledReason}>
              Retry delivery
            </Button>
          </div>
        </Card>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </Page>
  );
}

/* ------------------------------------------------------------------ IN-02 */

export function ImportMappingScreen() {
  const { data, status, error, reload } = useScreenData("IN-02");
  if (status === "loading") return <LoadingState label="Loading import mapping" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <ImportMappingContent data={data} />;
}

function ImportMappingContent({ data }: { data: ImportMappingPayload }) {
  const t = useT();
  return (
    <Page eyebrow="Integrations" title="Import mapping" description={data.policy} scope={data.scope}>
      <div className={styles.metrics}>
        <Metric label="Errors" value={`${data.validation.filter((entry) => entry.severity === "error").length}`} />
        <Metric label="Warnings" value={`${data.validation.filter((entry) => entry.severity === "warning").length}`} />
        <Metric label="Queued files" value={`${data.jobs.filter((job) => job.state === "queued").length}`} />
      </div>
      <div className={styles.twoCol}>
        <Card title="Column mapping">
          <DataTable table={data.table} />
        </Card>
        <div className={styles.stack}>
          <Card title="Validation">
            <DataTable table={data.validationTable} />
          </Card>
          <Card title="Import jobs" description={data.worker.note}>
            <DataTable table={data.jobsTable} />
            <div className={styles.actions}>
              <Button variant="secondary" size="sm" disabledReason={data.retryDisabledReason}>
                Retry import
              </Button>
            </div>
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
      <Card title="Notes">
        <ul className={styles.list}>
          {data.notes.map((note) => (
            <li key={note} className={styles.listMeta}>
              {t(note)}
            </li>
          ))}
        </ul>
      </Card>
    </Page>
  );
}

/* ------------------------------------------------------------------ AT-01 */

export function AutomationRulesScreen() {
  const t = useT();
  const ports = usePorts();
  const { data, status, error, reload } = useScreenData("AT-01");
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [ruleId, setRuleId] = useState("");
  const [enabled, setEnabled] = useState(true);
  const [reason, setReason] = useState("");
  const [templateId, setTemplateId] = useState("");
  if (status === "loading") return <LoadingState label="Loading automation" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;

  const selectedRule = ruleId || data.rules[0]?.id || "";
  const selectedTemplate = data.templates.find((template) => template.id === templateId) ?? null;
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  async function toggle() {
    try {
      const outcome = await ports.actions.toggleAutomationRule({ ruleId: selectedRule, enabled, reason });
      setResult(outcome);
      if (outcome.status === "recorded" || outcome.status === "saved") {
        setReason("");
        reload();
      }
    } catch (error) {
      setResult({
        status: "blocked",
        message:
          error instanceof Error && error.message
            ? error.message
            : "The rule state could not be saved.",
      });
    }
  }

  return (
    <Page eyebrow="Automation" title="Rules" description={data.policy} scope={data.scope}>
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title="Rules">
          <DataTable table={data.table} />
          <p className={styles.muted}>{t(data.dryRunNote)}</p>
        </Card>
        <div className={styles.stack}>
          <Card title="Enable or pause" description={data.enableDisabledReason}>
            <div className={styles.formStack}>
              <Field label="Rule" htmlFor="automation-rule">
                <Select id="automation-rule" value={selectedRule} onChange={(event) => setRuleId(event.target.value)}>
                  {data.rules.map((rule) => (
                    <option key={rule.id} value={rule.id}>
                      {rule.name}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Target state" htmlFor="automation-state">
                <Select id="automation-state" value={enabled ? "enabled" : "paused"} onChange={(event) => setEnabled(event.target.value === "enabled")}>
                  <option value="enabled">Enabled</option>
                  <option value="paused">Paused</option>
                </Select>
              </Field>
              <Field label="Reason" htmlFor="automation-reason" hint="At least 8 characters." required error={reasonError}>
                <Textarea id="automation-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
              </Field>
              <div className={styles.actions}>
                <Button variant="primary" onClick={toggle}>Save rule state</Button>
              </div>
            </div>
          </Card>
          <Card title="Templates">
            <div className={styles.formRow}>
              <Field label="Template" htmlFor="automation-template" hint="Preview only; templates are configuration, nothing is scheduled here.">
                <Select id="automation-template" value={templateId} onChange={(event) => setTemplateId(event.target.value)}>
                  <option value="">{t("Choose a template")}</option>
                  {data.templates.map((template) => (
                    <option key={template.id} value={template.id}>
                      {template.label}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <ul className={styles.list}>
              {data.templates.map((template) => (
                <li key={template.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(template.label)}</span>
                    <span className={styles.listMeta}>{t(template.description)}</span>
                  </div>
                </li>
              ))}
            </ul>
            {selectedTemplate ? (
              <DefinitionList
                items={[
                  { label: "Label", value: selectedTemplate.label },
                  { label: "Description", value: selectedTemplate.description },
                ]}
              />
            ) : null}
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </Page>
  );
}

/* ------------------------------------------------------------------ AT-02 */

export function AutomationRunsScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("AT-02");
  if (status === "loading") return <LoadingState label="Loading run history" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <Page eyebrow="Automation" title="Run history" description={data.worker.note} scope={data.scope}>
      <div className={styles.metrics}>
        <Metric label="Succeeded" value={`${data.counts.succeeded}`} />
        <Metric label="Failed" value={`${data.counts.failed}`} />
        <Metric label="Skipped" value={`${data.counts.skipped}`} />
      </div>
      <Card title="Runs">
        <DataTable table={data.table} />
        <div className={styles.actions}>
          <Button variant="secondary" size="sm" disabledReason={data.retryDisabledReason}>
            Retry run
          </Button>
        </div>
      </Card>
      <Card title="Notes">
        <ul className={styles.list}>
          {data.notes.map((note) => (
            <li key={note} className={styles.listMeta}>
              {t(note)}
            </li>
          ))}
        </ul>
      </Card>
    </Page>
  );
}

function Metric({ label, value }: { label: string; value: string }) {
  const t = useT();
  return (
    <div className={styles.metric}>
      <span className={styles.metricLabel}>{t(label)}</span>
      <span className={styles.metricValue}>{value}</span>
    </div>
  );
}
