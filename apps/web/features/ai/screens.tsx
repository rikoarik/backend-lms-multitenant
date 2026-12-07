"use client";

import { useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DefinitionList, PageHeader } from "@/components/ui/layout";
import { Field, Input, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type {
  AIAuthoringPayload,
  AIReviewPayload,
  AISettingsPayload,
  AITutorPayload,
  LearningMutationResult,
} from "@/lib/api/types";
import styles from "./ai.module.css";

function ScopeBar({ scope }: { scope: AITutorPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("AI workspace scope")}>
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

export function AITutorScreen() {
  const { data, status, error, reload } = useScreenData("AI-01");
  if (status === "loading") return <LoadingState label="Loading AI tutor" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <AITutorContent data={data} reload={reload} />;
}

function ConsentControl({ reload }: { reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const grant = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.updateAIConsent({ granted: true });
      setResult(response);
      if (response.status === "saved") reload();
    } catch {
      setResult({ status: "blocked", message: "Consent could not be recorded." });
    } finally {
      setPending(false);
    }
  };
  return (
    <div className={styles.stack}>
      <ResultAlert result={result} />
      <div className={styles.actions}>
        <Button variant="primary" onClick={grant} disabled={pending}>
          {pending ? t("Recording consent…") : t("Grant AI consent")}
        </Button>
      </div>
      <p className={styles.muted}>
        {t("Consent applies to this workspace only. A guardian can also record it from the workspace settings.")}
      </p>
    </div>
  );
}

function AITutorContent({ data, reload }: { data: AITutorPayload; reload: () => void }) {
  const t = useT();
  const ports = usePorts();
  const [message, setMessage] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<LearningMutationResult | null>(null);

  const send = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.sendTutorMessage({ message });
      setResult(response);
      if (response.status === "recorded") reload();
      setMessage("");
    } catch {
      setResult({ status: "blocked", message: "The message could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="AI study helper"
        title="Contextual tutor"
        description={data.policy}
        actions={<Badge tone="info">{data.quota.remainingLabel}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      {data.restriction !== "none" ? (
        <Alert tone="warning" title="AI help restricted">
          {data.restrictionReason}
        </Alert>
      ) : null}
      {data.restriction === "consent" ? <ConsentControl reload={reload} /> : null}
      <div className={styles.twoCol}>
        <Card title="Conversation" description={data.contextLabel}>
          {data.messages.length === 0 ? (
            <EmptyState title="No messages yet" description="Ask a question about the lesson you have open." />
          ) : (
            <ul className={styles.list}>
              {data.messages.map((entry) => (
                <li key={entry.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>
                      {entry.role === "learner" ? t("You") : t("Tutor")} · {t(entry.state)}
                    </span>
                    <span className={styles.listMeta}>{t(entry.content)}</span>
                    <span className={styles.listMeta}>{entry.at}</span>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <div className={styles.stack}>
          <Card title="Ask a question">
            <div className={styles.stack}>
              <Field label="Message" htmlFor="tutor-message" required>
                <Textarea
                  id="tutor-message"
                  value={message}
                  onChange={(event) => setMessage(event.target.value)}
                  rows={3}
                  disabled={Boolean(data.composerDisabledReason)}
                />
              </Field>
              {data.composerDisabledReason ? <Alert tone="warning">{data.composerDisabledReason}</Alert> : null}
              <div className={styles.actions}>
                <Button
                  variant="primary"
                  onClick={send}
                  disabled={pending || Boolean(data.composerDisabledReason) || !data.scope.roleLabel.toLowerCase().includes("learner")}
                  disabledReason={
                    !data.scope.roleLabel.toLowerCase().includes("learner")
                      ? "Only a learner can ask the tutor. Staff can preview the panel."
                      : undefined
                  }
                >
                  {pending ? "Sending…" : "Send"}
                </Button>
              </div>
            </div>
          </Card>
          <Card title="Sources" description="Only authorized content may be retrieved.">
            <ul className={styles.list}>
              {data.sources.map((source) => (
                <li key={source.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{source.label}</span>
                    <span className={styles.listMeta}>{source.snippet}</span>
                  </div>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function AIAuthoringScreen() {
  const { data, status, error, reload } = useScreenData("AI-02");
  // Held above the loading gate so a refetch does not discard the confirmation.
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading authoring job" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <AIAuthoringContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function AIAuthoringContent({
  data,
  reload,
  result,
  setResult,
}: {
  data: AIAuthoringPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [prompt, setPrompt] = useState(data.prompt);
  const [kind, setKind] = useState(data.drafts[0]?.kind ?? "outline");
  const [pending, setPending] = useState(false);

  const run = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.runAuthoringJob({ prompt, kind });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The authoring job could not be queued." });
    } finally {
      setPending(false);
    }
  };

  const insert = async (title: string) => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.insertDraft({ draftId: title });
      setResult(response);
      if (response.status === "saved") reload();
    } catch {
      setResult({ status: "blocked", message: "The draft could not be inserted." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="AI authoring"
        title="Draft assistant"
        description={data.policy}
        actions={<Badge tone={data.job.tone}>{data.job.stateLabel}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title="Request a draft" description="Output is a draft; nothing is published automatically.">
          <div className={styles.stack}>
            <div className={styles.formGrid}>
              <Field label="Kind" htmlFor="authoring-kind">
                <Select id="authoring-kind" value={kind} onChange={(event) => setKind(event.target.value as typeof kind)}>
                  <option value="outline">{t("Outline")}</option>
                  <option value="lesson">{t("Lesson")}</option>
                  <option value="question">{t("Question")}</option>
                  <option value="rubric">{t("Rubric")}</option>
                </Select>
              </Field>
              <div className={styles.formGridWide}>
                <Field label="Prompt" htmlFor="authoring-prompt" required hint="At least 8 characters.">
                  <Textarea id="authoring-prompt" value={prompt} onChange={(event) => setPrompt(event.target.value)} rows={3} />
                </Field>
              </div>
            </div>
            <p className={styles.muted}>
              {t("Quota: {remaining}. Job progress: {progress}%.", {
                remaining: t(data.quota.remainingLabel),
                progress: data.job.progress,
              })}
            </p>
            {data.job.error ? <Alert tone="danger">{data.job.error}</Alert> : null}
            <div className={styles.actions}>
              <Button variant="primary" onClick={run} disabled={pending}>
                {pending ? t("Queuing…") : t("Run draft job")}
              </Button>
            </div>
          </div>
        </Card>
        <Card title="Preview" description={data.preview ? data.preview.title : "No draft yet"}>
          {data.preview ? <p className={styles.muted}>{data.preview.body}</p> : <p className={styles.muted}>{t("Run a job to see a read-only preview.")}</p>}
        </Card>
      </div>
      <Card title="Drafts" description={data.insertDisabledReason}>
        {data.drafts.length === 0 ? (
          <EmptyState title="No drafts" description="A completed job produces drafts that a human can insert." />
        ) : (
          <ul className={styles.list}>
            {data.drafts.map((draft) => (
              <li key={draft.title} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>
                    {draft.kindLabel}: {draft.title}
                  </span>
                  <span className={styles.listMeta}>{draft.body}</span>
                </div>
                {draft.inserted ? (
                  <Badge tone="success">{t("Inserted")}</Badge>
                ) : (
                  <Button size="sm" variant="tertiary" onClick={() => insert(draft.title)} disabled={pending || Boolean(data.insertDisabledReason)}>
                    {t("Insert")}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function AIReviewScreen() {
  const { data, status, error, reload } = useScreenData("AI-03");
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading suggestion queue" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <AIReviewContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function AIReviewContent({
  data,
  reload,
  result,
  setResult,
}: {
  data: AIReviewPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [selected, setSelected] = useState(data.suggestions[0]?.id ?? "");
  const [reason, setReason] = useState("");
  const [pending, setPending] = useState(false);

  const decide = async (decision: "accept" | "reject") => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.decideSuggestion({ suggestionId: selected, decision, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The decision could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="AI review"
        title="Suggestion queue"
        description={data.policy}
        actions={<Badge tone="info">{t("{count} pending", { count: data.counts.pending })}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title="Suggestions">
          <ul className={styles.list}>
            {data.suggestions.map((suggestion) => (
              <li key={suggestion.id} className={styles.listItem}>
                <button
                  type="button"
                  className={styles.selectable}
                  aria-current={suggestion.id === selected ? "true" : undefined}
                  onClick={() => setSelected(suggestion.id)}
                >
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{suggestion.title}</span>
                    <span className={styles.listMeta}>{suggestion.rationale}</span>
                    <span className={styles.listMeta}>{suggestion.proposedChange}</span>
                  </div>
                  <Badge tone={suggestion.tone}>{suggestion.stateLabel}</Badge>
                </button>
              </li>
            ))}
          </ul>
        </Card>
        <Card title="Decision" description={data.decisionDisabledReason}>
          <div className={styles.stack}>
            <Field label="Reason" htmlFor="suggestion-reason" required hint="Required when rejecting; at least 8 characters.">
              <Textarea id="suggestion-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={3} />
            </Field>
            <div className={styles.actions}>
              <Button variant="primary" onClick={() => decide("accept")} disabled={pending || Boolean(data.decisionDisabledReason)}>
                Accept
              </Button>
              <Button variant="tertiary" onClick={() => decide("reject")} disabled={pending || Boolean(data.decisionDisabledReason)}>
                Reject
              </Button>
            </div>
          </div>
        </Card>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}

export function AISettingsScreen() {
  const { data, status, error, reload } = useScreenData("AI-04");
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading AI settings" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <AISettingsContent data={data} reload={reload} result={result} setResult={setResult} />;
}

function AISettingsContent({
  data,
  reload,
  result,
  setResult,
}: {
  data: AISettingsPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
}) {
  const ports = usePorts();
  const [retention, setRetention] = useState(data.retention.days);
  const [pending, setPending] = useState(false);

  const save = async (fn: () => Promise<LearningMutationResult>) => {
    setPending(true);
    setResult(null);
    try {
      const response = await fn();
      setResult(response);
      if (response.status === "saved") reload();
    } catch {
      setResult({ status: "blocked", message: "The setting could not be saved." });
    } finally {
      setPending(false);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="AI settings"
        title="Tenant AI configuration"
        description={data.policy}
        actions={<Badge tone={data.consent.granted ? "success" : "warning"}>{data.consent.granted ? "Consent recorded" : "Consent required"}</Badge>}
      />
      <ScopeBar scope={data.scope} />
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title="Providers" description="Credentials are never returned.">
          <ul className={styles.list}>
            {data.providers.map((provider) => (
              <li key={provider.id} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>{provider.name}</span>
                  <span className={styles.listMeta}>{provider.maskedPlaceholder}</span>
                </div>
                <Badge tone={provider.tone}>{provider.stateLabel}</Badge>
              </li>
            ))}
          </ul>
          <p className={styles.muted}>{data.verifyDisabledReason}</p>
        </Card>
        <div className={styles.stack}>
          <Card title="Quota">
            <DefinitionList
              items={[
                { label: "Used", value: `${data.quota.used} / ${data.quota.limit}` },
                { label: "Remaining", value: data.quota.remainingLabel },
                { label: "Resets", value: data.quota.resetsAt },
              ]}
            />
          </Card>
          <Card title="Retention and consent">
            <div className={styles.stack}>
              <Field label="Retention (days)" htmlFor="ai-retention" required>
                <Input
                  id="ai-retention"
                  type="number"
                  min={1}
                  max={365}
                  value={retention}
                  onChange={(event) => setRetention(Number(event.target.value))}
                />
              </Field>
              <p className={styles.muted}>{data.retention.note}</p>
              <p className={styles.muted}>{data.consent.note}</p>
              <div className={styles.actions}>
                <Button variant="primary" onClick={() => save(() => ports.actions.updateAIRetention({ days: retention }))} disabled={pending}>
                  Save retention
                </Button>
                <Button
                  variant="tertiary"
                  onClick={() => save(() => ports.actions.updateAIConsent({ granted: !data.consent.granted }))}
                  disabled={pending}
                >
                  {data.consent.granted ? "Withdraw consent" : "Grant consent"}
                </Button>
              </div>
            </div>
          </Card>
        </div>
      </div>
      {data.notices.map((notice) => (
        <Alert key={notice.id} tone={notice.tone} title={notice.title}>
          {notice.description}
        </Alert>
      ))}
    </div>
  );
}