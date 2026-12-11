"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import type { CellVM, ColumnVM, TableVM } from "@/lib/api/types";
import { cx } from "@/lib/ui/cx";
import { useT } from "@/lib/i18n/provider";
import { Badge } from "./controls";
import { Icon } from "./icons";
import styles from "./ui.module.css";

export function Card({
  title,
  description,
  action,
  footer,
  flush,
  children,
  className,
}: {
  title?: string;
  description?: string;
  action?: ReactNode;
  footer?: ReactNode;
  flush?: boolean;
  children: ReactNode;
  className?: string;
}) {
  const t = useT();
  return (
    <section className={cx(styles.card, className)}>
      {title || action ? (
        <div className={styles.cardHeader}>
          <div className={styles.cardTitleWrap}>
            {title ? <h2 className={styles.cardTitle}>{t(title)}</h2> : null}
            {description ? <p className={styles.cardDescription}>{t(description)}</p> : null}
          </div>
          {action ? <div className={styles.cardAction}>{action}</div> : null}
        </div>
      ) : null}
      <div className={cx(styles.cardBody, flush && styles.cardBodyFlush)}>{children}</div>
      {footer ? <div className={styles.cardFooter}>{footer}</div> : null}
    </section>
  );
}

export function PageHeader({
  eyebrow,
  title,
  description,
  actions,
  meta,
}: {
  eyebrow?: string;
  title: string;
  description?: string;
  actions?: ReactNode;
  meta?: ReactNode;
}) {
  const t = useT();
  return (
    <header className={styles.pageHeader}>
      <div className={styles.pageTitleWrap}>
        {eyebrow ? <p className={styles.eyebrow}>{t(eyebrow)}</p> : null}
        <h1 className={styles.pageTitle}>{t(title)}</h1>
        {description ? <p className={styles.pageDescription}>{t(description)}</p> : null}
        {meta ? <div className={styles.pageMeta}>{meta}</div> : null}
      </div>
      {actions ? <div className={styles.pageActions}>{actions}</div> : null}
    </header>
  );
}

export function SectionHeader({ title, description, action }: { title: string; description?: string; action?: ReactNode }) {
  const t = useT();
  return (
    <div className={styles.sectionHeader}>
      <div>
        <h2 className={styles.sectionTitle}>{t(title)}</h2>
        {description ? <p className={styles.sectionDesc}>{t(description)}</p> : null}
      </div>
      {action}
    </div>
  );
}

export function Toolbar({ children }: { children: ReactNode }) {
  return <div className={styles.toolbar}>{children}</div>;
}

export function DefinitionList({ items }: { items: { label: string; value: ReactNode }[] }) {
  const t = useT();
  return (
    <dl className={styles.definitionList}>
      {items.map((item) => (
        <div key={item.label} style={{ display: "contents" }}>
          <dt>{t(item.label)}</dt>
          <dd>{typeof item.value === "string" ? t(item.value) : item.value}</dd>
        </div>
      ))}
    </dl>
  );
}

function Cell({ cell }: { cell: CellVM }) {
  const t = useT();
  const text = t(cell.text, cell.textVars);
  const body =
    cell.kind === "badge" ? (
      <Badge tone={cell.tone ?? "neutral"}>{text}</Badge>
    ) : cell.href ? (
      <Link href={cell.href} className={styles.rowLink}>
        {text}
      </Link>
    ) : (
      <span className={cx(cell.kind === "mono" && styles.cellMono)}>{text}</span>
    );
  return (
    <>
      {body}
      {cell.sub ? <span className={styles.cellSub}>{t(cell.sub)}</span> : null}
    </>
  );
}

function columnClass(column: ColumnVM): string | undefined {
  return cx(column.align === "end" && styles.numeric, column.priority === "meta" && styles.colMeta);
}

export function DataTable({ table }: { table: TableVM }) {
  const t = useT();
  const start = (table.page - 1) * table.pageSize + 1;
  const end = Math.min(table.page * table.pageSize, table.total);
  const hasActions = table.rows.some((row) => Boolean(row.href));
  return (
    <div>
      <div className={styles.tableWrap} tabIndex={0} role="region" aria-label={t(table.caption)}>
        <table className={styles.table}>
          <caption className="visually-hidden">{t(table.caption)}</caption>
          <thead>
            <tr>
              {table.columns.map((column) => (
                <th key={column.key} scope="col" className={cx(styles.th, columnClass(column))}>
                  {t(column.label)}
                  {column.sortable ? <span className="visually-hidden"> {t("(sortable in full data view)")}</span> : null}
                </th>
              ))}
              {hasActions ? (
                <th scope="col" className={cx(styles.th, styles.numeric)}>
                  <span className="visually-hidden">{t("Actions")}</span>
                </th>
              ) : null}
            </tr>
          </thead>
          <tbody>
            {table.rows.length === 0 ? (
              <tr>
                <td className={styles.td} colSpan={table.columns.length + (hasActions ? 1 : 0)}>
                  <strong>{t(table.emptyTitle)}</strong>
                  <span className={styles.cellSub}>{t(table.emptyDescription)}</span>
                </td>
              </tr>
            ) : (
              table.rows.map((row) => (
                <tr key={row.id} className={styles.row}>
                  {table.columns.map((column) => {
                    const cell = row.cells[column.key];
                    return (
                      <td key={column.key} className={cx(styles.td, columnClass(column))}>
                        {cell ? <Cell cell={cell} /> : "—"}
                      </td>
                    );
                  })}
                  {hasActions ? (
                    <td className={cx(styles.td, styles.numeric)}>
                      {row.href ? (
                        <Link
                          href={row.href}
                          className={styles.rowActionLink}
                          aria-label={row.actionLabel ? t(row.actionLabel) : t("Open {id}", { id: row.id })}
                        >
                          <Icon name="chevron-right" size={16} />
                        </Link>
                      ) : (
                        <span className={styles.colMeta}>—</span>
                      )}
                    </td>
                  ) : null}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      <div className={styles.tableFooter}>
        <span>
          {table.total === 0 ? t("0 results") : `${start}–${end} ${t("of")} ${table.total}`}
        </span>
        <span className={styles.pager}>
          <span className={styles.colMeta}>{t("Page")} {table.page}</span>
          <span aria-hidden="true">·</span>
          <span>{t("Rows")} {table.pageSize}</span>
        </span>
      </div>
    </div>
  );
}

export function MetricCard({
  label,
  value,
  unit,
  delta,
  trend = "flat",
  definition,
  period,
}: {
  label: string;
  value: string;
  unit?: string;
  delta?: string;
  trend?: "up" | "down" | "flat";
  definition: string;
  period?: string;
}) {
  const t = useT();
  const trendClass = trend === "up" ? styles.trendUp : trend === "down" ? styles.trendDown : styles.trendFlat;
  return (
    <div className={styles.metric} title={t(definition)}>
      <div className={styles.metricTop}>
        <span className={styles.metricLabel}>{t(label)}</span>
        {period ? <span className={styles.metricPeriod}>{t(period)}</span> : null}
      </div>
      <div className={styles.metricRow}>
        <span className={styles.metricValue}>{t(value)}</span>
        {unit ? <span className={styles.metricUnit}>{t(unit)}</span> : null}
      </div>
      {delta ? (
        <span className={cx(styles.metricDelta, trendClass)}>
          {trend === "up" ? "↑" : trend === "down" ? "↓" : "→"} {t(delta)}
        </span>
      ) : null}
      <span className="visually-hidden">{t(definition)}</span>
    </div>
  );
}
