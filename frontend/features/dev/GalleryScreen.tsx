"use client";

import { useState } from "react";
import { MinimalShell } from "@/components/shell/PublicShell";
import { Badge, Button, ButtonLink, Progress, Segmented } from "@/components/ui/controls";
import { Card, DataTable, DefinitionList, MetricCard, PageHeader } from "@/components/ui/layout";
import { Alert, EmptyState, ErrorState, LoadingState } from "@/components/ui/states";
import { Chart, Checklist, Tabs, Timeline } from "@/components/ui/feedback";
import { Checkbox, Field, Input, SearchInput, Select, Textarea } from "@/components/ui/forms";
import { ConfirmDialog } from "@/components/ui/dialog";
import { useT } from "@/lib/i18n/provider";
import styles from "./gallery.module.css";

const table = {
  caption: "Example member table",
  columns: [
    { key: "name", label: "Name", sortable: true },
    { key: "role", label: "Role" },
    { key: "status", label: "Status" },
    { key: "last", label: "Last active", priority: "meta" as const },
  ],
  rows: [
    {
      id: "m1",
      href: "#",
      cells: {
        name: { text: "Ayu Lestari", sub: "ayu@example.org" },
        role: { text: "Teacher" },
        status: { text: "Active", kind: "badge" as const, tone: "success" as const },
        last: { text: "2026-12-03 08:40" },
      },
    },
    {
      id: "m2",
      cells: {
        name: { text: "Budi Santoso", sub: "budi@example.org" },
        role: { text: "Learner" },
        status: { text: "Invited", kind: "badge" as const, tone: "warning" as const },
        last: { text: "—" },
      },
    },
  ],
  total: 2,
  page: 1,
  pageSize: 20,
  emptyTitle: "No members yet",
  emptyDescription: "Invite or import people to get started.",
};

const chart = {
  title: "Learning activity",
  description: "Synthetic example. Unit: completed lessons. Period: 7 days.",
  unit: "lessons",
  kind: "bar" as const,
  points: [
    { label: "Mon", value: 14 },
    { label: "Tue", value: 22 },
    { label: "Wed", value: 18 },
    { label: "Thu", value: 27 },
    { label: "Fri", value: 31 },
    { label: "Sat", value: 9 },
    { label: "Sun", value: 6 },
  ],
  summary: "127 total",
  tableEquivalent: [
    { label: "Mon", value: "14" },
    { label: "Tue", value: "22" },
  ],
};

export function GalleryScreen() {
  const t = useT();
  const [segment, setSegment] = useState("one");
  const [open, setOpen] = useState(false);
  const [checked, setChecked] = useState(true);

  return (
    <MinimalShell title="Component gallery" exitHref="/" exitLabel="Back to demo">
      <div className={styles.page}>
        <PageHeader
          eyebrow="FE00 evidence"
          title="Shared component gallery"
          description="Domain-agnostic primitives with representative states. Used before replicating patterns across screen families."
          meta={<Badge tone="info">Synthetic content</Badge>}
        />

        <section className={styles.section}>
          <h2 className={styles.sectionTitle}>{t("Buttons and badges")}</h2>
          <div className={styles.row}>
            <Button variant="primary">Primary</Button>
            <Button variant="secondary">Secondary</Button>
            <Button variant="tertiary">Tertiary</Button>
            <Button variant="danger">Destructive</Button>
            <Button variant="primary" loading>
              Loading
            </Button>
            <Button variant="secondary" disabledReason="Example disabled reason is announced.">
              Disabled
            </Button>
            <ButtonLink href="/status/access" variant="secondary" icon="shield">
              Link button
            </ButtonLink>
          </div>
          <div className={styles.row}>
            <Badge tone="neutral">Neutral</Badge>
            <Badge tone="accent">Accent</Badge>
            <Badge tone="success" icon="check">
              Success
            </Badge>
            <Badge tone="warning" icon="warning">
              Warning
            </Badge>
            <Badge tone="danger" icon="alert">
              Danger
            </Badge>
            <Badge tone="info" icon="info">
              Info
            </Badge>
          </div>
        </section>

        <section className={styles.section}>
          <h2 className={styles.sectionTitle}>{t("Metrics and charts")}</h2>
          <div className={styles.metrics}>
            <MetricCard label="Active learners" value="1,840" delta="4.2%" trend="up" definition="Distinct learners with activity" period="last 30 days" />
            <MetricCard label="Completion" value="72" unit="%" delta="1.1%" trend="flat" definition="Completed enrollments ÷ active enrollments" period="rolling 30 days" />
            <MetricCard label="Pending review" value="24" definition="Submissions waiting for a human evaluator" />
          </div>
          <Chart chart={chart} />
        </section>

        <section className={styles.section}>
          <h2 className={styles.sectionTitle}>{t("Forms")}</h2>
          <div className={styles.grid2}>
            <Card title="Field states">
              <div className={styles.stack}>
                <Field label="Organization name" htmlFor="g-name" required hint="Sentence case, no abbreviation required.">
                  <Input id="g-name" defaultValue="Example Academy" />
                </Field>
                <Field label="Slug" htmlFor="g-slug" error="This slug is already used.">
                  <Input id="g-slug" defaultValue="nusantara" invalid />
                </Field>
                <Field label="Template" htmlFor="g-template">
                  <Select id="g-template" defaultValue="school">
                    <option value="school">School</option>
                    <option value="corporate">Corporate</option>
                  </Select>
                </Field>
                <Checkbox id="g-check" label="Email notifications" description="Example supporting text." checked={checked} onChange={(event) => setChecked(event.target.checked)} />
                <SearchInput label="Search members" placeholder="Search name or email" />
                <Field label="Reason" htmlFor="g-reason" hint="Audit reason is required for high-risk changes.">
                  <Textarea id="g-reason" rows={3} />
                </Field>
              </div>
            </Card>
            <Card title="Progress, tabs and segmented controls">
              <div className={styles.stack}>
                <Progress label="Course completion" value={7} max={12} valueLabel="7 of 12 lessons" />
                <Progress label="Storage" value={82} max={100} tone="success" />
                <Tabs tabs={[{ id: "a", label: "Overview", href: "#" }, { id: "b", label: "Activity", count: 4, href: "#" }]} active="a" />
                <Segmented label="Example view" value={segment} onChange={setSegment} options={[{ value: "one", label: "One" }, { value: "two", label: "Two" }]} />
                <DefinitionList items={[{ label: "Period", value: "7 days" }, { label: "Time zone", value: "Asia/Jakarta" }]} />
              </div>
            </Card>
          </div>
        </section>

        <section className={styles.section}>
          <h2 className={styles.sectionTitle}>{t("Data table")}</h2>
          <DataTable table={table} />
        </section>

        <section className={styles.section}>
          <h2 className={styles.sectionTitle}>{t("States")}</h2>
          <div className={styles.grid2}>
            <Card title="Empty">
              <EmptyState title="No offerings yet" description="Create an offering to schedule the first cohort." action={<Button variant="primary" disabledReason="Gallery only: no offering is created here.">Create offering</Button>} />
            </Card>
            <Card title="Error">
              <ErrorState code="timeout" context="Retry is safe and idempotent for reads; screens wire a real retry." />
            </Card>
            <Card title="Loading">
              <LoadingState label="Loading example" rows={4} />
            </Card>
            <Card title="Alerts">
              <div className={styles.stack}>
                <Alert tone="info" title="Information">No auto-send occurs in this panel.</Alert>
                <Alert tone="warning" title="Attention">Draft is unsaved.</Alert>
                <Alert tone="danger" title="Failed">Nothing was submitted twice.</Alert>
                <Alert tone="success" title="Confirmed">Only shown after an authoritative result.</Alert>
              </div>
            </Card>
          </div>
        </section>

        <section className={styles.section}>
          <h2 className={styles.sectionTitle}>{t("Checklist, timeline and dialog")}</h2>
          <div className={styles.grid2}>
            <Card title="Checklist">
              <Checklist
                items={[
                  { id: "c1", label: "Create a course", description: "Draft exists.", state: "done" },
                  { id: "c2", label: "Publish an offering", description: "Schedule still required.", state: "active" },
                  { id: "c3", label: "Invite learners", description: "Blocked until offering is published.", state: "blocked" },
                ]}
              />
            </Card>
            <Card title="Timeline and confirmation">
              <Timeline
                events={[
                  { id: "t1", actor: "Rani", action: "published version", target: "Course v3", at: "2026-12-03 08:20", scope: "Nusantara" },
                  { id: "t2", actor: "System", action: "blocked publish", at: "2026-12-03 08:18", reason: "Missing captions" },
                ]}
              />
              <div className={styles.row}>
                <Button variant="danger" onClick={() => setOpen(true)}>
                  Open confirmation
                </Button>
              </div>
            </Card>
          </div>
        </section>

        <ConfirmDialog
          open={open}
          title="Publish this version?"
          confirmLabel="Publish"
          onCancel={() => setOpen(false)}
          onConfirm={() => setOpen(false)}
          destructive
        >
          Published versions are immutable. Editing creates a new draft. This gallery does not change any record.
        </ConfirmDialog>
      </div>
    </MinimalShell>
  );
}
