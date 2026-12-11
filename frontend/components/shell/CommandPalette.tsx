"use client";

import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import { usePathname, useRouter } from "next/navigation";
import { useApp } from "@/lib/api/context";
import { useI18n } from "@/lib/i18n/provider";
import {
  SPOTLIGHT_GROUP_ORDER,
  buildSpotlightItems,
  filterSpotlightItems,
  formatSpotlightSubtitle,
  type SpotlightGroup,
  type SpotlightItem,
} from "@/lib/spotlight";
import { Icon } from "@/components/ui/icons";
import { cx } from "@/lib/ui/cx";
import styles from "./spotlight.module.css";

const RECENT_STORAGE_KEY = "lms.spotlight.recent";
const MAX_RECENT = 4;

interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
  variant: "tenant" | "platform" | "account";
  collapsed: boolean;
  onToggleCollapsed: () => void;
  returnFocusRef: RefObject<HTMLButtonElement | null>;
}

interface PaletteRow {
  rowKey: string;
  section: SpotlightGroup;
  item: SpotlightItem;
}

function readRecentIds(): string[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.sessionStorage.getItem(RECENT_STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((entry): entry is string => typeof entry === "string") : [];
  } catch {
    return [];
  }
}

function saveRecentId(id: string) {
  if (typeof window === "undefined") return;
  try {
    const next = [id, ...readRecentIds().filter((existing) => existing !== id)].slice(0, MAX_RECENT);
    window.sessionStorage.setItem(RECENT_STORAGE_KEY, JSON.stringify(next));
  } catch {
    /* Storage can be unavailable; spotlight still works without recent memory. */
  }
}

function CommandPaletteDialog({
  onClose,
  variant,
  collapsed,
  onToggleCollapsed,
}: CommandPaletteProps) {
  const { session, activeMembership, switchTenant, switchBranch, switchMode, isDemo } = useApp();
  const { locale, setLocale, t } = useI18n();
  const pathname = usePathname();
  const router = useRouter();

  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);
  const [recentIds] = useState<string[]>(() => readRecentIds());

  const inputRef = useRef<HTMLInputElement>(null);
  const optionRefs = useRef<Record<string, HTMLButtonElement | null>>({});
  const listId = useId();

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  const allItems = useMemo(
    () =>
      buildSpotlightItems({
        session,
        activeMembership,
        variant,
        pathname,
        locale,
        collapsed,
        isDemo,
      }),
    [session, activeMembership, variant, pathname, locale, collapsed, isDemo],
  );

  const { rows, sections } = useMemo(() => {
    const trimmed = query.trim();
    const filtered = filterSpotlightItems(allItems, trimmed, t);

    if (trimmed) {
      const grouped = new Map<SpotlightGroup, PaletteRow[]>();
      const flatRows: PaletteRow[] = [];
      for (const item of filtered) {
        const row: PaletteRow = { rowKey: item.id, section: item.group, item };
        flatRows.push(row);
        const list = grouped.get(item.group) ?? [];
        list.push(row);
        grouped.set(item.group, list);
      }
      return {
        rows: flatRows,
        sections: Array.from(grouped.entries()).map(([section, entries]) => ({ section, entries })),
      };
    }

    const byId = new Map(filtered.map((item) => [item.id, item]));
    const recentItems = recentIds
      .map((id) => byId.get(id))
      .filter((item): item is SpotlightItem => Boolean(item));
    const recentSet = new Set(recentItems.map((item) => item.id));

    const sectionList: Array<{ section: SpotlightGroup; entries: PaletteRow[] }> = [];
    const flatRows: PaletteRow[] = [];

    if (recentItems.length > 0) {
      const entries = recentItems.map((item) => ({
        rowKey: `recent:${item.id}`,
        section: "Recent" as const,
        item,
      }));
      sectionList.push({ section: "Recent", entries });
      flatRows.push(...entries);
    }

    for (const groupName of SPOTLIGHT_GROUP_ORDER) {
      const groupItems = filtered.filter((item) => item.group === groupName && !recentSet.has(item.id));
      if (groupItems.length === 0) continue;
      const entries = groupItems.map((item) => ({
        rowKey: item.id,
        section: groupName,
        item,
      }));
      sectionList.push({ section: groupName, entries });
      flatRows.push(...entries);
    }

    return { rows: flatRows, sections: sectionList };
  }, [allItems, query, recentIds, t]);

  const clampedIndex = rows.length === 0 ? -1 : Math.min(activeIndex, rows.length - 1);
  const activeRow = clampedIndex >= 0 ? rows[clampedIndex] : undefined;

  useEffect(() => {
    if (!activeRow) return;
    const node = optionRefs.current[activeRow.rowKey];
    node?.scrollIntoView?.({ block: "nearest" });
  }, [activeRow]);

  const executeItem = (item: SpotlightItem) => {
    saveRecentId(item.id);
    onClose();
    const { action } = item;
    if (action.kind === "navigate") {
      if (action.mode && session?.mode !== action.mode) {
        void switchMode(action.mode).catch(() => undefined);
      }
      router.push(action.href);
      return;
    }
    if (action.kind === "switch-tenant") {
      void switchTenant(action.tenantId)
        .then(() => {
          router.push(action.href);
        })
        .catch(() => undefined);
      return;
    }
    if (action.kind === "switch-branch") {
      void switchBranch(action.branchId).catch(() => undefined);
      return;
    }
    if (action.kind === "switch-mode") {
      void switchMode(action.mode)
        .then(() => {
          router.push(action.href);
        })
        .catch(() => undefined);
      return;
    }
    if (action.kind === "set-locale") {
      setLocale(action.locale);
      return;
    }
    if (action.kind === "toggle-sidebar") {
      onToggleCollapsed();
    }
  };

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      onClose();
      return;
    }
    if (rows.length === 0) return;

    if (event.key === "ArrowDown") {
      event.preventDefault();
      setActiveIndex((prev) => (prev + 1) % rows.length);
      return;
    }
    if (event.key === "ArrowUp") {
      event.preventDefault();
      setActiveIndex((prev) => (prev - 1 + rows.length) % rows.length);
      return;
    }
    if (event.key === "Home") {
      event.preventDefault();
      setActiveIndex(0);
      return;
    }
    if (event.key === "End") {
      event.preventDefault();
      setActiveIndex(rows.length - 1);
      return;
    }
    if (event.key === "Enter" && activeRow) {
      event.preventDefault();
      executeItem(activeRow.item);
    }
  };

  const optionIdFor = (rowKey: string) =>
    `${listId}-${rowKey.replace(/[^a-zA-Z0-9_-]/g, "_")}`;

  let runningIndex = -1;

  return (
    <div
      className={styles.backdrop}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t("Quick search")}
        className={styles.panel}
        onKeyDown={handleKeyDown}
      >
        <div className={styles.header}>
          <Icon name="search" size={20} className={styles.searchIcon} />
          <input
            ref={inputRef}
            type="text"
            role="combobox"
            aria-autocomplete="list"
            aria-expanded="true"
            aria-controls={listId}
            aria-activedescendant={activeRow ? optionIdFor(activeRow.rowKey) : undefined}
            aria-label={t("Search menus, settings, workspaces, and actions")}
            className={styles.input}
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setActiveIndex(0);
            }}
            placeholder={t("Search menus, settings, workspaces, or actions…")}
          />
          {query ? (
            <button
              type="button"
              className={styles.clearBtn}
              aria-label={t("Clear search")}
              onClick={() => {
                setQuery("");
                setActiveIndex(0);
                inputRef.current?.focus();
              }}
            >
              <Icon name="x" size={16} />
            </button>
          ) : null}
          <button
            type="button"
            className={styles.escBtn}
            aria-label={t("Close search")}
            onClick={onClose}
          >
            <kbd>ESC</kbd>
          </button>
        </div>

        <div id={listId} role="listbox" aria-label={t("Search results")} className={styles.results}>
          {rows.length === 0 ? (
            <div className={styles.empty}>
              <p>{t("No matching menus, settings, or actions.")}</p>
              <button
                type="button"
                className={styles.emptyButton}
                onClick={() => {
                  setQuery("");
                  setActiveIndex(0);
                  inputRef.current?.focus();
                }}
              >
                {t("Clear search")}
              </button>
            </div>
          ) : (
            sections.map(({ section, entries }) => (
              <div key={section} className={styles.group}>
                <p className={styles.groupLabel}>{t(section)}</p>
                {entries.map((entry) => {
                  runningIndex += 1;
                  const idx = runningIndex;
                  const selected = idx === clampedIndex;
                  const subtitle = formatSpotlightSubtitle(entry.item, t);
                  const optionId = optionIdFor(entry.rowKey);
                  return (
                    <button
                      key={entry.rowKey}
                      id={optionId}
                      ref={(node) => {
                        optionRefs.current[entry.rowKey] = node;
                      }}
                      type="button"
                      role="option"
                      aria-selected={selected}
                      className={cx(styles.item, selected && styles.itemActive)}
                      onMouseEnter={() => setActiveIndex(idx)}
                      onClick={() => executeItem(entry.item)}
                    >
                      <span className={styles.itemIcon}>
                        <Icon name={entry.item.icon} size={16} />
                      </span>
                      <span className={styles.itemBody}>
                        <span className={styles.itemTitle}>{t(entry.item.label)}</span>
                        {subtitle ? <span className={styles.itemSubtitle}>{subtitle}</span> : null}
                      </span>
                      <span className={styles.itemMeta}>
                        {entry.item.badge ? (
                          <span className={styles.itemBadge}>{t(entry.item.badge)}</span>
                        ) : null}
                        <span className={styles.enterHint} aria-hidden="true">
                          ↵
                        </span>
                      </span>
                    </button>
                  );
                })}
              </div>
            ))
          )}
        </div>

        <div className={styles.footer}>
          <div className={styles.hints}>
            <span className={styles.hintItem}>
              <kbd>↑↓</kbd> <span>{t("Navigate")}</span>
            </span>
            <span className={styles.hintItem}>
              <kbd>↵</kbd> <span>{t("Open")}</span>
            </span>
            <span className={styles.hintItem}>
              <kbd>ESC</kbd> <span>{t("Close")}</span>
            </span>
          </div>
          <span className={styles.count}>
            {rows.length === 1 ? t("1 result") : t("{count} results", { count: rows.length })}
          </span>
        </div>
      </div>
    </div>
  );
}

export function CommandPalette(props: CommandPaletteProps) {
  const { open, returnFocusRef } = props;
  const wasOpen = useRef(false);

  useEffect(() => {
    if (open) {
      wasOpen.current = true;
    } else if (wasOpen.current) {
      wasOpen.current = false;
      returnFocusRef.current?.focus();
    }
  }, [open, returnFocusRef]);

  if (!open) return null;
  return <CommandPaletteDialog {...props} />;
}
