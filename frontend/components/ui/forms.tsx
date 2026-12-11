"use client";

import { Children, createContext, isValidElement, useContext, useId, useMemo, useState } from "react";
import type { InputHTMLAttributes, ReactNode, Ref, SelectHTMLAttributes, TextareaHTMLAttributes } from "react";
import { cx } from "@/lib/ui/cx";
import { Dropdown, type DropdownOption } from "./dropdown";
import { Icon } from "./icons";
import styles from "./ui.module.css";
import { useT } from "@/lib/i18n/provider";

interface FieldA11y {
  describedBy?: string;
  invalid?: boolean;
  required?: boolean;
}

const FieldContext = createContext<FieldA11y | null>(null);

export function Field({
  label,
  htmlFor,
  hint,
  error,
  liveFeedback,
  required,
  children,
}: {
  label: string;
  htmlFor: string;
  hint?: string;
  error?: string;
  liveFeedback?: { message: string; tone?: "success" | "danger" };
  required?: boolean;
  children: ReactNode;
}) {
  const t = useT();
  const hintId = useId();
  const errorId = useId();
  const describedBy = error ? errorId : hint || liveFeedback ? hintId : undefined;
  const feedbackClass = liveFeedback?.tone === "success" ? styles.successText
    : liveFeedback?.tone === "danger" ? styles.errorText : styles.hint;

  const a11y: FieldA11y = {
    describedBy,
    invalid: Boolean(error) || liveFeedback?.tone === "danger",
    required: Boolean(required),
  };

  return (
    <div className={styles.field}>
      <label className={styles.label} htmlFor={htmlFor}>
        {t(label)}
        {required ? (
          <span className={styles.required} aria-hidden="true">
            {" "}
            *
          </span>
        ) : null}
      </label>
      <FieldContext.Provider value={a11y}>{children}</FieldContext.Provider>
      {error ? (
        <span id={errorId} className={styles.errorText} role="alert">
          {t(error)}
        </span>
      ) : null}
      {liveFeedback ? (
        <span id={hintId} className={feedbackClass} role="status" hidden={Boolean(error)}>
          {t(liveFeedback.message)}
        </span>
      ) : !error && hint ? (
        <span id={hintId} className={styles.hint}>
          {t(hint)}
        </span>
      ) : null}
    </div>
  );
}

export function Input({ invalid, className, ...props }: InputHTMLAttributes<HTMLInputElement> & { invalid?: boolean; ref?: Ref<HTMLInputElement> }) {
  const t = useT();
  const field = useContext(FieldContext);
  const describedBy = props["aria-describedby"] ?? field?.describedBy;
  const required = props.required ?? field?.required;
  return (
    <input
      {...props}
      className={cx(styles.input, className)}
      placeholder={typeof props.placeholder === "string" ? t(props.placeholder) : props.placeholder}
      aria-label={typeof props["aria-label"] === "string" ? t(props["aria-label"]) : props["aria-label"]}
      aria-describedby={describedBy}
      aria-invalid={props["aria-invalid"] ?? (invalid || field?.invalid || undefined)}
      required={required}
    />
  );
}

/** Minimal structural change event so callers keep `event.target.value` without a native select. */
export interface SelectChange {
  readonly target: { readonly value: string };
}

export type SelectProps = Omit<
  SelectHTMLAttributes<HTMLSelectElement>,
  "onChange" | "value" | "defaultValue" | "multiple" | "size" | "children"
> & {
  value?: string | number;
  defaultValue?: string | number;
  onChange?: (change: SelectChange) => void;
  invalid?: boolean;
  children?: ReactNode;
};

function extractOptionText(node: ReactNode): string {
  if (node == null || typeof node === "boolean") return "";
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(extractOptionText).join("");
  if (isValidElement<{ children?: ReactNode }>(node)) return extractOptionText(node.props.children);
  return "";
}

export function Select({ invalid, className, children, onChange, id, value, defaultValue, disabled, required, ...props }: SelectProps) {
  const field = useContext(FieldContext);
  const reactId = useId();
  const selectId = id ?? `select-${reactId}`;
  const options = useMemo(
    () =>
      Children.toArray(children).flatMap<DropdownOption<string>>((child) => {
        if (!isValidElement<{ value?: string | number; disabled?: boolean; children?: ReactNode }>(child)) return [];
        if (child.type !== "option") return [];
        const raw = child.props.value ?? extractOptionText(child.props.children) ?? "";
        const value = String(raw);
        const text = extractOptionText(child.props.children);
        return [
          {
            value,
            label: text || value,
            disabled: child.props.disabled,
          },
        ];
      }),
    [children],
  );
  const [uncontrolled, setUncontrolled] = useState(String(defaultValue ?? ""));
  const current = value !== undefined ? String(value) : uncontrolled;
  return (
    <Dropdown<string>
      id={selectId}
      className={className}
      value={current}
      options={options}
      ariaLabel={props["aria-label"]}
      ariaLabelledBy={props["aria-labelledby"]}
      describedBy={props["aria-describedby"] ?? field?.describedBy}
      invalid={invalid || field?.invalid}
      required={required ?? field?.required}
      disabled={disabled}
      onValueChange={(next) => {
        if (value === undefined) setUncontrolled(next);
        onChange?.({ target: { value: next } });
      }}
    />
  );
}

export function Textarea({
  invalid,
  className,
  ...props
}: TextareaHTMLAttributes<HTMLTextAreaElement> & { invalid?: boolean }) {
  const t = useT();
  const field = useContext(FieldContext);
  return (
    <textarea
      {...props}
      className={cx(styles.textarea, className)}
      placeholder={typeof props.placeholder === "string" ? t(props.placeholder) : props.placeholder}
      aria-label={typeof props["aria-label"] === "string" ? t(props["aria-label"]) : props["aria-label"]}
      aria-describedby={props["aria-describedby"] ?? field?.describedBy}
      aria-invalid={props["aria-invalid"] ?? (invalid || field?.invalid || undefined)}
      required={props.required ?? field?.required}
    />
  );
}

export function Checkbox({
  id,
  label,
  description,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { id: string; label: string; description?: string }) {
  const t = useT();
  return (
    <div className={styles.checkboxRow}>
      <input id={id} type="checkbox" className={styles.checkbox} {...props} />
      <label htmlFor={id}>
        <span style={{ color: "var(--color-text-primary)", fontWeight: "var(--weight-medium)" }}>{t(label)}</span>
        {description ? <span className={styles.cellSub}>{t(description)}</span> : null}
      </label>
    </div>
  );
}

export function SearchInput({
  label,
  placeholder,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { label: string }) {
  const t = useT();
  return (
    <div className={styles.searchWrap}>
      <span className={styles.searchIcon} aria-hidden="true">
        <Icon name="search" size={16} />
      </span>
      <input
        type="search"
        aria-label={t(label)}
        placeholder={placeholder ? t(placeholder) : t("Search")}
        className={cx(styles.input, styles.searchInput)}
        {...props}
      />
    </div>
  );
}
