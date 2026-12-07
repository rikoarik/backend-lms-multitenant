"use client";

import { useState } from "react";
import { usePorts, useScreenData } from "@/lib/api/context";
import { actionErrorMessage } from "@/lib/api/action-error";
import type { ActivationChecklistPayload } from "@/lib/api/types";
import { Badge, ButtonLink, Progress } from "@/components/ui/controls";
import { Card, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Checklist } from "@/components/ui/feedback";
import { useT } from "@/lib/i18n/provider";
import styles from "./onboarding.module.css";

export function ChecklistScreen() {
  const { data, status, error, reload } = useScreenData("ON-04");
  if (status === "loading") return <LoadingState label="Loading activation checklist" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <ChecklistContent data={data} />;
}

function ChecklistContent({ data }: { data: ActivationChecklistPayload }) {
  const t = useT();
  const ports = usePorts();
  const [busy, setBusy] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [completed, setCompleted] = useState<Record<string, true>>({});

  const sections = data.sections.map((section) => ({
    ...section,
    items: section.items.map((item) =>
      completed[item.id] ? { ...item, state: "done" as const } : item,
    ),
  }));
  const items = sections.flatMap((section) => section.items);
  const done = items.filter((item) => item.state === "done").length;
  const total = items.length;
  const percent = Math.round((done / Math.max(total, 1)) * 100);

  const toggle = async (id: string) => {
    setBusy(id);
    try {
      const result = await ports.actions.toggleChecklistItem(id);
      if (result.status === "updated") setCompleted((current) => ({ ...current, [id]: true }));
      setMessage(result.message);
    } catch (error) {
      setMessage(actionErrorMessage(error, "The checklist item could not be updated."));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Activation"
        title="Get this workspace ready"
        description="Steps are derived from this workspace’s real records: branding, branches, enabled modules and the plan. Ticking an item by hand is not supported because progress has a single source of truth."
        actions={
          <ButtonLink href={data.nextAction.href} variant="primary" iconAfter="arrow-right">
            {data.nextAction.label}
          </ButtonLink>
        }
        meta={
          <>
            <Badge tone={percent === 100 ? "success" : "warning"}>
              {t("{done} of {total} complete", { done, total })}
            </Badge>
            <span>{percent}%</span>
          </>
        }
      />

      <Card title="Readiness" description="Completion is not the same as production verification.">
        <Progress
          label="Activation checklist"
          value={done}
          max={total}
          valueLabel={`${done} / ${total}`}
          tone={percent === 100 ? "success" : "accent"}
        />
        {message ? <p className={styles.text} role="status">{t(message)}</p> : null}
      </Card>

      {data.blockers.length > 0 ? (
        <Alert tone="warning" title="Known blocker">
          <ul className={styles.requirements}>
            {data.blockers.map((blocker) => (
              <li key={blocker}>{t(blocker)}</li>
            ))}
          </ul>
        </Alert>
      ) : null}

      <div className={styles.checklistGrid}>
        {sections.map((section) => {
          const sectionDone = section.items.filter((item) => item.state === "done").length;
          return (
            <Card
              key={section.id}
              title={section.title}
              description={t("{done} of {total} complete", { done: sectionDone, total: section.items.length })}
              action={
                <Badge tone={sectionDone === section.items.length ? "success" : "neutral"}>
                  {sectionDone}/{section.items.length}
                </Badge>
              }
            >
              <Checklist items={section.items} onToggle={(id) => void toggle(id)} busyId={busy} />
            </Card>
          );
        })}
      </div>

      <Alert tone="info" title="Fixed demo behavior">
        Marking an item done changes only the local mock checklist. It does not publish content, invite users, create
        a branch or start a trial.
      </Alert>
    </div>
  );
}
