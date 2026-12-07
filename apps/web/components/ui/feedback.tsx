"use client";

import Link from "next/link";
import { useId, useState, type ReactNode } from "react";
import { tokenValues } from "@lms/design-tokens/values";
import type { ChartVM, ChecklistItemVM, TabVM, TimelineEventVM } from "@/lib/api/types";
import { cx } from "@/lib/ui/cx";
import { useI18n, useT } from "@/lib/i18n/provider";
import { formatDateTime } from "@/lib/format";
import { Icon } from "./icons";
import styles from "./ui.module.css";

export function Chart({ chart }: { chart: ChartVM }) {
  const t = useT();
  const gradId = useId();
  const peakIndex = chart.points.reduce(
    (best, point, index) => (point.value > (chart.points[best]?.value ?? -1) ? index : best),
    0,
  );
  const [activeIndex, setActiveIndex] = useState<number>(peakIndex);

  const translatedTitle = t(chart.title);
  const translatedDescription = t(chart.description);
  const translatedUnit = t(chart.unit);

  if (chart.points.length === 0) {
    return (
      <div className={styles.chartCard}>
        <div className={styles.chartHeader}>
          <h3 className={styles.chartTitle}>{translatedTitle}</h3>
        </div>
        <p className={styles.metricDef}>
          {t("No data in this period. The chart is intentionally blank, not an estimated line.")}
        </p>
      </div>
    );
  }

  const maxRaw = Math.max(...chart.points.map((point) => point.value), 1);
  const max = Math.ceil(maxRaw / 4) * 4 || 4;
  const mid = Math.round(max / 2);
  const selectedIndex = Math.min(activeIndex, chart.points.length - 1);
  const activePoint = chart.points[selectedIndex] ?? chart.points[0];

  const padLeft = 36;
  const padRight = 16;
  const padTop = 18;
  const padBottom = 10;
  const width = 560;
  const height = 196;
  const plotW = width - padLeft - padRight;
  const plotH = height - padTop - padBottom;

  const coords = chart.points.map((point, index) => {
    const ratioX = chart.points.length === 1 ? 0.5 : index / (chart.points.length - 1);
    const x = padLeft + ratioX * plotW;
    const y = padTop + plotH - (point.value / max) * plotH;
    return { x, y, point, index };
  });

  const linePath = coords.map((c, i) => `${i === 0 ? "M" : "L"} ${c.x.toFixed(1)} ${c.y.toFixed(1)}`).join(" ");
  const first = coords[0];
  const last = coords[coords.length - 1];
  const areaPath =
    first && last
      ? `${linePath} L ${last.x.toFixed(1)} ${(padTop + plotH).toFixed(1)} L ${first.x.toFixed(1)} ${(padTop + plotH).toFixed(1)} Z`
      : "";
  const activeCoord = coords[selectedIndex] ?? coords[0];
  const calloutLeftPct = activeCoord ? Math.min(82, Math.max(18, (activeCoord.x / width) * 100)) : 50;

  return (
    <div className={styles.chartCard}>
      <div className={styles.chartHeader}>
        <h3 className={styles.chartTitle}>{translatedTitle}</h3>
        {chart.summary ? <span className={styles.chartSummaryPill}>{t(chart.summary)}</span> : null}
      </div>

      <div
        className={styles.lineChartStage}
        role="img"
        aria-label={`${translatedTitle}. ${translatedDescription}. ${chart.points
          .map((point) => `${point.label}: ${point.value} ${translatedUnit}`)
          .join("; ")}`}
      >
        {activePoint ? (
          <div className={styles.chartCallout} style={{ left: `${calloutLeftPct}%` }}>
            <span className={styles.chartCalloutDate}>{activePoint.label}</span>
            <strong className={styles.chartCalloutVal}>
              {activePoint.value} {translatedUnit}
            </strong>
          </div>
        ) : null}

        <svg viewBox={`0 0 ${width} ${height}`} className={styles.lineChartSvg} preserveAspectRatio="none">
          <defs>
            <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={tokenValues.color.primitive["chart-area-top"]} />
              <stop offset="100%" stopColor={tokenValues.color.primitive["chart-area-bottom"]} />
            </linearGradient>
          </defs>

          {[0, 0.5, 1].map((step) => {
            const y = padTop + plotH * (1 - step);
            const labelVal = step === 0 ? 0 : step === 0.5 ? mid : max;
            return (
              <g key={step}>
                <line
                  x1={padLeft}
                  x2={width - padRight}
                  y1={y}
                  y2={y}
                  className={styles.chartGridLine}
                />
                <text x={padLeft - 8} y={y + 4} textAnchor="end" className={styles.chartAxisText}>
                  {labelVal}
                </text>
              </g>
            );
          })}

          {areaPath ? <path d={areaPath} fill={`url(#${gradId})`} /> : null}
          {linePath ? <path d={linePath} fill="none" className={styles.chartLinePath} /> : null}

          {activeCoord ? (
            <line
              x1={activeCoord.x}
              x2={activeCoord.x}
              y1={activeCoord.y}
              y2={padTop + plotH}
              className={styles.chartDropLine}
            />
          ) : null}

          {coords.map((c) => {
            const isActive = c.index === selectedIndex;
            return (
              <g
                key={c.point.label}
                className={styles.chartPointGroup}
                onMouseEnter={() => setActiveIndex(c.index)}
                onClick={() => setActiveIndex(c.index)}
              >
                <circle cx={c.x} cy={c.y} r={14} className={styles.chartHitTarget} />
                <circle
                  cx={c.x}
                  cy={c.y}
                  r={isActive ? 5 : 3}
                  className={isActive ? styles.chartPointActive : styles.chartPoint}
                />
              </g>
            );
          })}
        </svg>

        <div className={styles.chartLabels} aria-hidden="true">
          {chart.points.map((point, index) => (
            <button
              key={point.label}
              type="button"
              tabIndex={-1}
              className={cx(styles.chartLabelBtn, index === selectedIndex && styles.chartLabelBtnActive)}
              onClick={() => setActiveIndex(index)}
            >
              {point.label}
            </button>
          ))}
        </div>
      </div>

      <details className={styles.chartTable}>
        <summary>{t("View {title} as a table", { title: translatedTitle.toLowerCase() })}</summary>
        <p className={styles.chartTableNote}>{translatedDescription}</p>
        <table>
          <thead>
            <tr>
              <th scope="col" className={styles.th}>
                {t("Period")}
              </th>
              <th scope="col" className={cx(styles.th, styles.numeric)}>
                {translatedUnit}
              </th>
            </tr>
          </thead>
          <tbody>
            {chart.tableEquivalent.map((row) => (
              <tr key={row.label}>
                <td className={styles.td}>{row.label}</td>
                <td className={cx(styles.td, styles.numeric)}>{row.value}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </div>
  );
}

export function Tabs({ tabs, active }: { tabs: TabVM[]; active: string }) {
  const t = useT();
  return (
    <nav className={styles.tabs} aria-label={t("Sections")}>
      {tabs.map((tab) =>
        tab.href ? (
          <Link
            key={tab.id}
            href={tab.href}
            className={cx(styles.tab, tab.id === active && styles.tabActive)}
            aria-current={tab.id === active ? "page" : undefined}
          >
            {t(tab.label)}
            {typeof tab.count === "number" ? <span className={styles.tabCount}>{tab.count}</span> : null}
          </Link>
        ) : (
          <span key={tab.id} className={cx(styles.tab, tab.id === active && styles.tabActive)}>
            {t(tab.label)}
          </span>
        ),
      )}
    </nav>
  );
}

export function Timeline({ events }: { events: TimelineEventVM[] }) {
  const { t, locale } = useI18n();
  if (events.length === 0) return <p className={styles.metricDef}>{t("No activity recorded for this scope.")}</p>;
  return (
    <ol className={styles.timeline} aria-label={t("Activity")}>
      {events.map((event) => (
        <li key={event.id} className={styles.timelineItem}>
          <span className={styles.timelineDot} aria-hidden="true" />
          <div className={styles.timelineContent}>
            <p className={styles.timelineTitle}>
              <strong>{event.actor}</strong> {t(event.action)}
              {event.target ? <> · {event.target}</> : null}
            </p>
            <p className={styles.timelineMeta}>
              {formatDateTime(event.at, locale)}
              {event.scope ? ` · ${t(event.scope)}` : ""}
            </p>
            {event.reason ? <p className={styles.timelineReason}>{t("Reason")}: {t(event.reason)}</p> : null}
          </div>
        </li>
      ))}
    </ol>
  );
}

export function Checklist({
  items,
  onToggle,
  disabled,
  busyId,
}: {
  items: ChecklistItemVM[];
  onToggle?: (id: string) => void;
  disabled?: boolean;
  busyId?: string | null;
}) {
  const t = useT();
  return (
    <ul className={styles.checklist}>
      {items.map((item) => {
        const isDone = item.state === "done";
        return (
          <li
            key={item.id}
            className={cx(styles.checkItem, item.state === "active" && styles.checkItemActive)}
          >
            <span className={cx(styles.checkMark, isDone && styles.checkMarkDone)} aria-hidden="true">
              <Icon name={isDone ? "check" : item.state === "blocked" ? "lock" : "clock"} size={16} />
            </span>
            <div style={{ minWidth: 0 }}>
              <p className={styles.checkTitle}>
                {t(item.label)}{" "}
                <span className="visually-hidden">({t(item.state)})</span>
              </p>
              <p className={styles.checkDesc}>{t(item.description)}</p>
              <div className={styles.stateActions}>
                {item.href && !isDone ? (
                  <Link href={item.href} className={styles.rowLink}>
                    {t("Open step")}
                  </Link>
                ) : null}
                {onToggle && !isDone ? (
                  <button
                    type="button"
                    className={styles.tab}
                    onClick={() => onToggle(item.id)}
                    disabled={disabled || busyId === item.id || item.state === "blocked"}
                  >
                    {busyId === item.id ? t("Updating…") : t("Mark done in demo")}
                  </button>
                ) : null}
                {item.help ? <span className={styles.hint}>{t(item.help)}</span> : null}
              </div>
            </div>
          </li>
        );
      })}
    </ul>
  );
}

export function KeyValue({ label, children }: { label: string; children: ReactNode }) {
  const t = useT();
  return (
    <div className={styles.field}>
      <span className={styles.metricLabel}>{t(label)}</span>
      <span className={styles.timelineTitle}>{children}</span>
    </div>
  );
}
