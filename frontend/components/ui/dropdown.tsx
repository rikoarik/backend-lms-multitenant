"use client";

import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
} from "react";
import { cx } from "@/lib/ui/cx";
import { useT } from "@/lib/i18n/provider";
import { Icon } from "./icons";
import styles from "./ui.module.css";

/**
 * Accessible single-select dropdown.
 *
 * Implements the WAI-ARIA combobox/listbox pattern with `aria-activedescendant` so focus stays on the
 * trigger. Values are typed: `T` is the union of permitted option values, which prevents a caller from
 * selecting a value the option list never offered.
 */
export interface DropdownOption<T extends string> {
  readonly value: T;
  readonly label: string;
  readonly description?: string;
  readonly disabled?: boolean;
}

export interface DropdownProps<T extends string> {
  readonly value: T | "";
  readonly options: readonly DropdownOption<T>[];
  readonly onValueChange: (value: T) => void;
  readonly id?: string;
  readonly ariaLabel?: string;
  readonly ariaLabelledBy?: string;
  readonly describedBy?: string;
  readonly invalid?: boolean;
  readonly required?: boolean;
  readonly disabled?: boolean;
  readonly placeholder?: string;
  readonly size?: "sm" | "md";
  readonly className?: string;
}

function firstEnabledIndex<T extends string>(options: readonly DropdownOption<T>[], from: number, step: 1 | -1): number {
  if (options.length === 0) return -1;
  let index = from;
  for (let attempt = 0; attempt < options.length; attempt += 1) {
    index = (index + step + options.length) % options.length;
    if (!options[index]?.disabled) return index;
  }
  return -1;
}

export function Dropdown<T extends string>({
  value,
  options,
  onValueChange,
  id,
  ariaLabel,
  ariaLabelledBy,
  describedBy,
  invalid,
  required,
  disabled,
  placeholder,
  size = "md",
  className,
}: DropdownProps<T>) {
  const t = useT();
  const generatedId = useId();
  const triggerId = id ?? `dropdown-${generatedId}`;
  const listId = `${triggerId}-listbox`;
  const optionId = useCallback((index: number) => `${triggerId}-option-${index}`, [triggerId]);

  const [open, setOpen] = useState(false);
  const selectedIndex = useMemo(
    () => options.findIndex((option) => option.value === value),
    [options, value],
  );
  const [activeIndex, setActiveIndex] = useState(selectedIndex);
  const [alignEnd, setAlignEnd] = useState(false);
  const wrapperRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const typeahead = useRef<{ buffer: string; at: number }>({ buffer: "", at: 0 });

  const selected = selectedIndex >= 0 ? options[selectedIndex] : undefined;
  const placeholderText = placeholder ? t(placeholder) : t("Select an option");
  const translatedAriaLabel = ariaLabel ? t(ariaLabel) : undefined;

  const measureAlignment = useCallback(() => {
    const rect = triggerRef.current?.getBoundingClientRect();
    if (rect && typeof window !== "undefined") {
      const spaceRight = window.innerWidth - rect.left;
      const spaceLeft = rect.right;
      setAlignEnd(spaceRight < 320 && spaceLeft > spaceRight);
    } else {
      setAlignEnd(false);
    }
  }, []);

  const close = useCallback((restoreFocus = false) => {
    setOpen(false);
    if (restoreFocus) triggerRef.current?.focus();
  }, []);

  const openList = useCallback(() => {
    if (disabled) return;
    measureAlignment();
    const initial = selectedIndex >= 0 ? selectedIndex : firstEnabledIndex(options, -1, 1);
    setActiveIndex(initial);
    setOpen(true);
  }, [disabled, measureAlignment, options, selectedIndex]);

  const choose = useCallback(
    (index: number) => {
      const option = options[index];
      if (!option || option.disabled) return;
      onValueChange(option.value);
      close(true);
    },
    [close, onValueChange, options],
  );

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (!wrapperRef.current?.contains(event.target as Node)) close();
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [close, open]);

  useEffect(() => {
    if (!open) return;
    const node = document.getElementById(optionId(activeIndex));
    node?.scrollIntoView({ block: "nearest" });
  }, [activeIndex, open, optionId]);

  const onKeyDown = (event: ReactKeyboardEvent<HTMLButtonElement>) => {
    if (disabled) return;
    if (!open) {
      if (["ArrowDown", "ArrowUp", "Enter", " "].includes(event.key)) {
        event.preventDefault();
        openList();
        return;
      }
    }
    switch (event.key) {
      case "ArrowDown":
        event.preventDefault();
        setActiveIndex((current) => firstEnabledIndex(options, current < 0 ? -1 : current, 1));
        return;
      case "ArrowUp":
        event.preventDefault();
        setActiveIndex((current) => firstEnabledIndex(options, current < 0 ? 0 : current, -1));
        return;
      case "Home":
        event.preventDefault();
        setActiveIndex(firstEnabledIndex(options, -1, 1));
        return;
      case "End":
        event.preventDefault();
        setActiveIndex(firstEnabledIndex(options, 0, -1));
        return;
      case "Enter":
      case " ":
        event.preventDefault();
        if (open) choose(activeIndex);
        else openList();
        return;
      case "Escape":
        if (open) {
          event.preventDefault();
          close(true);
        }
        return;
      case "Tab":
        if (open) close();
        return;
      default: {
        const now = Date.now();
        const state = typeahead.current;
        const buffer = (now - state.at < 700 ? state.buffer : "") + event.key.toLowerCase();
        typeahead.current = { buffer, at: now };
        const match = options.findIndex(
          (option) => !option.disabled && t(option.label).toLowerCase().startsWith(buffer),
        );
        if (match >= 0) {
          event.preventDefault();
          if (!open) {
            measureAlignment();
            setOpen(true);
          }
          setActiveIndex(match);
        }
      }
    }
  };

  return (
    <div ref={wrapperRef} className={cx(styles.dropdown, className)}>
      <button
        type="button"
        ref={triggerRef}
        id={triggerId}
        className={cx(
          styles.dropdownTrigger,
          size === "sm" && styles.dropdownTriggerSm,
          invalid && styles.dropdownTriggerInvalid,
        )}
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        aria-activedescendant={open && activeIndex >= 0 ? optionId(activeIndex) : undefined}
        aria-label={translatedAriaLabel}
        aria-labelledby={ariaLabelledBy}
        aria-describedby={describedBy}
        aria-invalid={invalid || undefined}
        aria-required={required || undefined}
        disabled={disabled}
        onClick={() => (open ? close() : openList())}
        onKeyDown={onKeyDown}
      >
        <span className={cx(styles.dropdownValue, !selected && styles.dropdownPlaceholder)}>
          {selected ? t(selected.label) : placeholderText}
        </span>
        <Icon name="chevron-down" size={16} className={cx(styles.dropdownChevron, open && styles.dropdownChevronOpen)} />
      </button>
      {open ? (
        <div className={cx(styles.dropdownPopover, alignEnd && styles.dropdownPopoverEnd)} role="presentation">
          <ul id={listId} className={styles.dropdownList} role="listbox" aria-label={translatedAriaLabel}>
            {options.map((option, index) => {
              const isSelected = index === selectedIndex;
              const isActive = index === activeIndex;
              return (
                <li
                  key={option.value}
                  id={optionId(index)}
                  role="option"
                  aria-selected={isSelected}
                  aria-disabled={option.disabled || undefined}
                  className={cx(
                    styles.dropdownOption,
                    isActive && styles.dropdownOptionActive,
                    isSelected && styles.dropdownOptionSelected,
                    option.disabled && styles.dropdownOptionDisabled,
                  )}
                  onPointerDown={(event) => event.preventDefault()}
                  onPointerMove={() => {
                    if (!option.disabled) setActiveIndex(index);
                  }}
                  onClick={() => choose(index)}
                >
                  <span className={styles.dropdownOptionLabel}>{t(option.label)}</span>
                  {option.description ? (
                    <span className={styles.dropdownOptionDescription}>{t(option.description)}</span>
                  ) : null}
                  {isSelected ? (
                    <span className={styles.dropdownOptionCheck} aria-hidden="true">
                      <Icon name="check" size={16} />
                    </span>
                  ) : null}
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}
    </div>
  );
}
