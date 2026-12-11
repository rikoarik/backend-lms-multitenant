/**
 * Pure view-model helpers shared by every live adapter module.
 *
 * Nothing here touches the network or the session: these are formatting and
 * table-shaping functions so each domain adapter can compose a reviewed view
 * model without duplicating string/date/table logic. Keep it free of imports
 * from `runtime.live.ts` so adapters can import it without a cycle.
 */
import type { ColumnVM, NoticeVM, RowVM, StatusTone, TableVM } from "../types";

const LEARNING_TONE: Record<string, StatusTone> = {
  draft: "neutral",
  published: "success",
  archived: "warning",
  scheduled: "info",
  active: "success",
  full: "warning",
  canceled: "danger",
  closed: "neutral",
  superseded: "neutral",
  invited: "info",
  waitlisted: "warning",
  enrolled: "success",
  withdrawn: "neutral",
  revoked: "danger",
  expired: "neutral",
  ready: "success",
  processing: "info",
  missing: "warning",
  quarantined: "warning",
  empty: "neutral",
  pending: "warning",
  completed: "success",
  failed: "danger",
  running: "info",
  paused: "neutral",
  suspended: "danger",
  trial: "info",
  past_due: "warning",
};

export function isResourceId(value: unknown): value is string {
  return typeof value === "string" && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(value) &&
    value !== "00000000-0000-0000-0000-000000000000";
}

export function humanize(value: string): string {
  return value.replaceAll("_", " ").replace(/\b\w/g, (letter) => letter.toUpperCase());
}

export function toneFor(value: string): StatusTone {
  return LEARNING_TONE[value] ?? "neutral";
}

export function dateOnly(value?: string | null): string {
  if (!value) return "—";
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : parsed.toISOString().slice(0, 10);
}

export function dateTimeLabel(value?: string | null): string {
  if (!value) return "—";
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString();
}

export function tableOf(
  caption: string,
  columns: ColumnVM[],
  rows: RowVM[],
  emptyTitle: string,
  emptyDescription: string,
): TableVM {
  return {
    caption,
    columns,
    rows,
    total: rows.length,
    page: 1,
    pageSize: Math.max(rows.length, 1),
    emptyTitle,
    emptyDescription,
  };
}

/**
 * A notice that only appears when there is something to say. Screens must never
 * show an empty banner, so callers spread this into a filtered array.
 */
export function notice(
  id: string,
  tone: StatusTone,
  title: string,
  description: string,
): NoticeVM {
  return { id, tone, title, description };
}

/** Drop undefined entries so optional notices collapse cleanly. */
export function notices(...items: (NoticeVM | undefined | null | false)[]): NoticeVM[] {
  return items.filter((item): item is NoticeVM => Boolean(item));
}
