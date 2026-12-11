"use client";

import { useState } from "react";
import { Badge, Button } from "@/components/ui/controls";
import { Card, DataTable, PageHeader } from "@/components/ui/layout";
import { Field, Select, Textarea } from "@/components/ui/forms";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { usePorts, useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type {
  CommunityAchievementsPayload,
  CommunityFeedPayload,
  CommunityModerationPayload,
  CorporateCompetenciesPayload,
  CorporateGroupsPayload,
  CorporatePathVM,
  LearningMutationResult,
} from "@/lib/api/types";
import styles from "./corporate.module.css";

function ScopeBar({ scope }: { scope: CorporateGroupsPayload["scope"] }) {
  const t = useT();
  const showBranchBadge = scope.branchScope !== "all" || scope.branchLabel !== "All permitted branches";
  return (
    <div className={styles.scopeBar} role="group" aria-label={t("Workspace scope")}>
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
  scope: CorporateGroupsPayload["scope"];
  children: React.ReactNode;
}) {
  return (
    <div className={styles.page}>
      <PageHeader eyebrow={eyebrow} title={title} description={description} />
      <ScopeBar scope={scope} />
      {scope.scopeNotice ? (
        <Alert tone="info" title="Scope in effect">
          {scope.scopeNotice}
        </Alert>
      ) : null}
      {children}
    </div>
  );
}

export function CorporateGroupsScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("CP-01");
  if (status === "loading") return <LoadingState label="Loading corporate training" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  const catalogue = data.variant === "catalogue";
  return (
    <Page eyebrow="Corporate" title="Groups & onboarding" description={data.policy} scope={data.scope}>
      <div className={styles.twoCol}>
        <Card title={catalogue ? "Training programs" : "Groups"}>
          <DataTable table={data.table} />
        </Card>
        <Card title={catalogue ? "Learning paths" : "Onboarding path"}>
          {catalogue ? (
            <PathList paths={data.paths ?? []} />
          ) : (
            <ul className={styles.list}>
              {data.onboarding.map((step) => (
                <li key={step.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(step.label)}</span>
                    <span className={styles.listMeta}>{t(step.owner)} · {t(step.note)}</span>
                  </div>
                  <Badge tone={step.state === "done" ? "success" : step.state === "active" ? "info" : "warning"}>
                    {step.state}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </Page>
  );
}

function PathList({ paths }: { paths: CorporatePathVM[] }) {
  const t = useT();
  if (paths.length === 0) {
    return <p className={styles.muted}>{t("No learning paths are configured yet.")}</p>;
  }
  return (
    <ul className={styles.list}>
      {paths.map((path) => (
        <li key={path.id} className={styles.listItem}>
          <div className={styles.listBody}>
            <span className={styles.listTitle}>{path.name}</span>
            <span className={styles.listMeta}>
              {t("{program} · {items} items · {required} required · {days}-day validity", {
                program: path.programName,
                items: path.itemCount,
                required: path.requiredCount,
                days: path.validityDays,
              })}
            </span>
          </div>
          <Badge tone={path.tone}>{path.stateLabel}</Badge>
        </li>
      ))}
    </ul>
  );
}

export function CorporateAssignmentsScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("CP-02");
  if (status === "loading") return <LoadingState label="Loading assignments" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <Page eyebrow="Corporate" title="Training assignments" description={data.policy} scope={data.scope}>
      <Card title="Assignments">
        <DataTable table={data.table} />
      </Card>
      <Card title="Rules">
        <ul className={styles.list}>
          {data.rules.map((rule) => (
            <li key={rule} className={styles.listMeta}>
              {t(rule)}
            </li>
          ))}
        </ul>
      </Card>
    </Page>
  );
}

export function CorporateCompetenciesScreen() {
  const { data, status, error, reload } = useScreenData("CP-03");
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [learnerId, setLearnerId] = useState("");
  const [reason, setReason] = useState("");
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading competency matrix" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <CorporateCompetenciesContent
      data={data}
      reload={reload}
      result={result}
      setResult={setResult}
      learnerId={learnerId || data.rows[0]?.learnerName || ""}
      setLearnerId={setLearnerId}
      reason={reason}
      setReason={setReason}
    />
  );
}

function CorporateCompetenciesContent({
  data,
  reload,
  result,
  setResult,
  learnerId,
  setLearnerId,
  reason,
  setReason,
}: {
  data: CorporateCompetenciesPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
  learnerId: string;
  setLearnerId: (id: string) => void;
  reason: string;
  setReason: (reason: string) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  const override = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.overrideCompliance({ learnerId, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The override could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <Page eyebrow="Corporate" title="Competency & compliance" description={data.policy} scope={data.scope}>
      <div className={styles.metrics}>
        {Object.entries(data.counts).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(key)}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <ResultAlert result={result} />
      <Card title="Matrix">
        <DataTable table={data.table} />
      </Card>
      <Card title="Override compliance" description={data.overrideDisabledReason}>
        <div className={styles.stack}>
          <Field label="Learner" htmlFor="comp-learner">
            <Select id="comp-learner" value={learnerId} onChange={(event) => setLearnerId(event.target.value)}>
              {data.rows.map((row) => (
                <option key={row.learnerName} value={row.learnerName}>
                  {row.learnerName} · {row.stateLabel}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Reason" htmlFor="comp-reason" required hint="At least 8 characters. Recorded with the row; no audit log is written here." error={reasonError}>
            <Textarea id="comp-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
          </Field>
          <div className={styles.actions}>
            <Button variant="primary" onClick={override} disabled={pending || Boolean(data.overrideDisabledReason)}>
              {pending ? "Recording…" : "Record override"}
            </Button>
          </div>
        </div>
      </Card>
    </Page>
  );
}

export function SupervisorTeamScreen() {
  const t = useT();
  const { data, status, error, reload } = useScreenData("CP-04");
  if (status === "loading") return <LoadingState label="Loading team" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <Page eyebrow="Supervisor" title="My team" description={data.policy} scope={data.scope}>
      <div className={styles.metrics}>
        {data.metrics.map((metric) => (
          <div key={metric.id} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(metric.label)}</span>
              <span className={styles.listTitle}>{metric.value}</span>
              <span className={styles.listMeta}>{t(metric.definition)}</span>
            </div>
          </div>
        ))}
      </div>
      <Card title="Team">
        <DataTable table={data.table} />
      </Card>
    </Page>
  );
}

export function CommunityFeedScreen() {
  const { data, status, error, reload } = useScreenData("CM-01");
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [postId, setPostId] = useState("");
  const [reason, setReason] = useState("spam");
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading community" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <CommunityFeedContent
      data={data}
      reload={reload}
      result={result}
      setResult={setResult}
      postId={postId || data.posts[0]?.id || ""}
      setPostId={setPostId}
      reason={reason}
      setReason={setReason}
    />
  );
}

function CommunityFeedContent({
  data,
  reload,
  result,
  setResult,
  postId,
  setPostId,
  reason,
  setReason,
}: {
  data: CommunityFeedPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
  postId: string;
  setPostId: (id: string) => void;
  reason: string;
  setReason: (reason: string) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  const report = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.reportCommunityPost({ postId, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The report could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <Page eyebrow="Community" title="Community feed" description={data.policy} scope={data.scope}>
      <div className={styles.inline}>
        <span className={styles.listTitle}>{t(data.spaceLabel)}</span>
        <Badge tone={data.visibility === "public" ? "info" : data.visibility === "private" ? "warning" : "neutral"}>
          {data.visibilityLabel}
        </Badge>
      </div>
      <ResultAlert result={result} />
      <div className={styles.twoCol}>
        <Card title="Feed">
          {data.posts.length === 0 ? (
            <EmptyState title="No posts" description="Nothing has been posted in this space yet." />
          ) : (
            <ul className={styles.list}>
              {data.posts.map((post) => (
                <li key={post.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{post.author}</span>
                    <span className={styles.listMeta}>{t(post.body)}</span>
                    <span className={styles.listMeta}>{post.at}</span>
                  </div>
                  <Badge tone={post.reported ? "warning" : "neutral"}>{post.reported ? "Reported" : "Visible"}</Badge>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <Card title="Report a post" description={data.postDisabledReason}>
          <div className={styles.stack}>
            <Field label="Post" htmlFor="report-post">
              <Select id="report-post" value={postId} onChange={(event) => setPostId(event.target.value)}>
                {data.posts.map((post) => (
                  <option key={post.id} value={post.id}>
                    {post.author}: {post.body.slice(0, 40)}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Reason" htmlFor="report-reason" required error={reasonError}>
              <Select id="report-reason" value={reason} onChange={(event) => setReason(event.target.value)}>
                {data.reportReasons.map((option) => (
                  <option key={option.value} value={option.value}>
                    {option.label}
                  </option>
                ))}
              </Select>
            </Field>
            <div className={styles.actions}>
              <Button variant="primary" onClick={report} disabled={pending}>
                {pending ? "Reporting…" : "Report post"}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </Page>
  );
}

export function CommunityGroupsScreen() {
  const { data, status, error, reload } = useScreenData("CM-02");
  if (status === "loading") return <LoadingState label="Loading groups" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <Page eyebrow="Community" title="Groups" description={data.policy} scope={data.scope}>
      <Card title="Available groups">
        <DataTable table={data.table} />
      </Card>
    </Page>
  );
}

export function CommunityAchievementsScreen() {
  const { data, status, error, reload } = useScreenData("CM-03");
  if (status === "loading") return <LoadingState label="Loading achievements" />;
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return <CommunityAchievementsContent data={data} />;
}

function CommunityAchievementsContent({ data }: { data: CommunityAchievementsPayload }) {
  const t = useT();
  return (
    <Page eyebrow="Community" title="Achievements" description={data.policy} scope={data.scope}>
      <div className={styles.twoCol}>
        <div className={styles.stack}>
          <Card title="Points">
            <p className={styles.listTitle}>{t("{points} points", { points: data.points })}</p>
            <p className={styles.muted}>{t(data.optIn.note)}</p>
          </Card>
          <Card title="Badges">
            <ul className={styles.list}>
              {data.badges.map((badge) => (
                <li key={badge.id} className={styles.listItem}>
                  <div className={styles.listBody}>
                    <span className={styles.listTitle}>{t(badge.label)}</span>
                    <span className={styles.listMeta}>
                      {badge.earnedAt ? t("Earned {date}", { date: badge.earnedAt }) : t("Locked")}
                    </span>
                  </div>
                  <Badge tone={badge.tone}>{badge.earnedAt ? "Earned" : "Locked"}</Badge>
                </li>
              ))}
            </ul>
          </Card>
        </div>
        <Card title="Leaderboard" description={data.optIn.enabled ? "You are opted in." : "Opt-in only."}>
          <ul className={styles.list}>
            {data.leaderboard.map((entry) => (
              <li key={entry.rank} className={styles.listItem}>
                <div className={styles.listBody}>
                  <span className={styles.listTitle}>
                    #{entry.rank} {entry.name}
                    {entry.isSelf ? ` ${t("(you)")}` : ""}
                  </span>
                  <span className={styles.listMeta}>{t("{points} points", { points: entry.points })}</span>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </Page>
  );
}

export function CommunityModerationScreen() {
  const { data, status, error, reload } = useScreenData("CM-04");
  const [result, setResult] = useState<LearningMutationResult | null>(null);
  const [itemId, setItemId] = useState("");
  const [decision, setDecision] = useState<"uphold" | "dismiss">("uphold");
  const [reason, setReason] = useState("");
  if (status === "loading") {
    return (
      <div className={styles.page}>
        <ResultAlert result={result} />
        <LoadingState label="Loading moderation" />
      </div>
    );
  }
  if (status === "error" || !data) return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} headingLevel="h1" />;
  return (
    <CommunityModerationContent
      data={data}
      reload={reload}
      result={result}
      setResult={setResult}
      itemId={itemId || data.items[0]?.id || ""}
      setItemId={setItemId}
      decision={decision}
      setDecision={setDecision}
      reason={reason}
      setReason={setReason}
    />
  );
}

function CommunityModerationContent({
  data,
  reload,
  result,
  setResult,
  itemId,
  setItemId,
  decision,
  setDecision,
  reason,
  setReason,
}: {
  data: CommunityModerationPayload;
  reload: () => void;
  result: LearningMutationResult | null;
  setResult: (result: LearningMutationResult | null) => void;
  itemId: string;
  setItemId: (id: string) => void;
  decision: "uphold" | "dismiss";
  setDecision: (decision: "uphold" | "dismiss") => void;
  reason: string;
  setReason: (reason: string) => void;
}) {
  const t = useT();
  const ports = usePorts();
  const [pending, setPending] = useState(false);
  const reasonError =
    result?.status === "validation_error" && result.fields.includes("reason") ? result.message : undefined;

  const decide = async () => {
    setPending(true);
    setResult(null);
    try {
      const response = await ports.actions.decideModerationItem({ itemId, decision, reason });
      setResult(response);
      if (response.status === "recorded") reload();
    } catch {
      setResult({ status: "blocked", message: "The decision could not be recorded." });
    } finally {
      setPending(false);
    }
  };

  return (
    <Page eyebrow="Community" title="Moderation" description={data.policy} scope={data.scope}>
      <div className={styles.metrics}>
        {Object.entries(data.counts).map(([key, value]) => (
          <div key={key} className={styles.listItem}>
            <div className={styles.listBody}>
              <span className={styles.listMeta}>{t(key)}</span>
              <span className={styles.listTitle}>{value}</span>
            </div>
          </div>
        ))}
      </div>
      <ResultAlert result={result} />
      <Card title="Report queue">
        <DataTable table={data.table} />
      </Card>
      <Card title="Record a decision" description={data.decisionDisabledReason}>
        <div className={styles.stack}>
          <Field label="Report" htmlFor="mod-item">
            <Select id="mod-item" value={itemId} onChange={(event) => setItemId(event.target.value)}>
              {data.items.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.author}: {item.reason}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Decision" htmlFor="mod-decision">
            <Select id="mod-decision" value={decision} onChange={(event) => setDecision(event.target.value as typeof decision)}>
              <option value="uphold">{t("Uphold the report")}</option>
              <option value="dismiss">{t("Dismiss the report")}</option>
            </Select>
          </Field>
          <Field label="Reason" htmlFor="mod-reason" required hint="At least 8 characters. Recorded with the decision." error={reasonError}>
            <Textarea id="mod-reason" value={reason} onChange={(event) => setReason(event.target.value)} rows={2} />
          </Field>
          <div className={styles.actions}>
            <Button variant="primary" onClick={decide} disabled={pending || Boolean(data.decisionDisabledReason)}>
              {pending ? "Recording…" : "Record decision"}
            </Button>
          </div>
        </div>
      </Card>
    </Page>
  );
}