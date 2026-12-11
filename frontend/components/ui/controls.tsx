"use client";

import Link from "next/link";
import { useId } from "react";
import type { ButtonHTMLAttributes, ReactNode } from "react";
import type { IconName, StatusTone } from "@/lib/api/types";
import { cx } from "@/lib/ui/cx";
import { useT } from "@/lib/i18n/provider";
import { Icon } from "./icons";
import styles from "./ui.module.css";

type Variant = "primary" | "secondary" | "tertiary" | "danger";
type Size = "md" | "sm";

const variantClass: Record<Variant, string | undefined> = {
  primary: styles.primary,
  secondary: styles.secondary,
  tertiary: styles.tertiary,
  danger: styles.danger,
};

interface ButtonBase {
  variant?: Variant;
  size?: Size;
  icon?: IconName;
  iconAfter?: IconName;
  loading?: boolean;
  disabledReason?: string;
  fullWidth?: boolean;
  className?: string;
  children: ReactNode;
}

function content(button: ButtonBase, workingLabel = "Working…") {
  return (
    <>
      {button.icon ? <Icon name={button.icon} size={button.size === "sm" ? 16 : 20} className={styles.buttonIcon} /> : null}
      <span>{button.loading ? workingLabel : button.children}</span>
      {button.iconAfter ? (
        <Icon
          name={button.iconAfter}
          size={button.size === "sm" ? 16 : 20}
          className={cx(styles.buttonIcon, styles.buttonIconAfter)}
        />
      ) : null}
    </>
  );
}

function classes(button: ButtonBase) {
  return cx(
    styles.button,
    variantClass[button.variant ?? "secondary"],
    button.size === "sm" && styles.buttonSm,
    button.fullWidth && styles.fullWidth,
    button.className,
  );
}

export function Button({
  variant = "secondary",
  size = "md",
  icon,
  iconAfter,
  loading,
  disabledReason,
  fullWidth,
  className,
  children,
  ...props
}: ButtonBase & ButtonHTMLAttributes<HTMLButtonElement>) {
  const t = useT();
  const label = typeof children === "string" ? t(children) : children;
  const reason = disabledReason ? t(disabledReason) : undefined;
  const describedId = useId();
  const described = reason ? describedId : undefined;
  return (
    <>
      <button
        {...props}
        type={props.type ?? "button"}
        className={classes({ variant, size, fullWidth, className, children })}
        aria-busy={loading || undefined}
        aria-describedby={described}
        title={reason}
        disabled={props.disabled || loading || Boolean(reason)}
      >
        {content({ icon, iconAfter, loading, size, children: label }, t("Working…"))}
      </button>
      {reason ? (
        <span id={describedId} className="visually-hidden">
          {reason}
        </span>
      ) : null}
    </>
  );
}

export function ButtonLink({
  href,
  variant = "secondary",
  size = "md",
  icon,
  iconAfter,
  disabledReason,
  fullWidth,
  className,
  children,
}: ButtonBase & { href: string; disabledReason?: string }) {
  const t = useT();
  const label = typeof children === "string" ? t(children) : children;
  const reason = disabledReason ? t(disabledReason) : undefined;
  if (reason) {
    return (
      <span
        className={classes({ variant, size, fullWidth, className, children })}
        aria-disabled="true"
        title={reason}
        role="link"
      >
        {content({ icon, iconAfter, size, children: label }, t("Working…"))}
        <span className="visually-hidden"> ({reason})</span>
      </span>
    );
  }
  return (
    <Link href={href} className={classes({ variant, size, fullWidth, className, children })}>
      {content({ icon, iconAfter, size, children: label }, t("Working…"))}
    </Link>
  );
}

export function IconButton({
  label,
  icon,
  variant = "tertiary",
  size = "md",
  className,
  ...props
}: {
  label: string;
  icon: IconName;
  variant?: Variant;
  size?: Size;
  className?: string;
} & ButtonHTMLAttributes<HTMLButtonElement>) {
  const t = useT();
  return (
    <button
      type="button"
      aria-label={t(label)}
      title={t(label)}
      className={cx(
        styles.button,
        variantClass[variant],
        styles.iconOnly,
        size === "sm" && styles.iconButtonSm,
        className,
      )}
      {...props}
    >
      <Icon name={icon} size={size === "sm" ? 16 : 20} />
    </button>
  );
}

export function Badge({ tone = "neutral", icon, children }: { tone?: StatusTone; icon?: IconName; children: ReactNode }) {
  const t = useT();
  const toneMap: Record<StatusTone, string | undefined> = {
    neutral: styles.toneNeutral,
    accent: styles.toneAccent,
    success: styles.toneSuccess,
    warning: styles.toneWarning,
    danger: styles.toneDanger,
    info: styles.toneInfo,
  };
  return (
    <span className={cx(styles.badge, toneMap[tone])}>
      {icon ? <Icon name={icon} size={16} /> : null}
      {typeof children === "string" ? t(children) : children}
    </span>
  );
}

export function Avatar({ initials, size = "md" }: { initials: string; size?: "sm" | "md" | "lg" }) {
  return (
    <span
      className={cx(styles.avatar, size === "sm" && styles.avatarSm, size === "lg" && styles.avatarLg)}
      aria-hidden="true"
    >
      {initials}
    </span>
  );
}

export function Progress({
  label,
  value,
  max = 100,
  valueLabel,
  tone = "accent",
}: {
  label: string;
  value: number;
  max?: number;
  valueLabel?: string;
  tone?: "accent" | "success";
}) {
  const t = useT();
  const safeMax = max > 0 ? max : 1;
  const clamped = Math.min(safeMax, Math.max(0, value));
  const percent = Math.round((clamped / safeMax) * 100);
  return (
    <div className={styles.progress}>
      <div className={styles.progressHeader}>
        <span>{t(label)}</span>
        <span className={styles.progressValue}>{valueLabel ? t(valueLabel) : `${percent}%`}</span>
      </div>
      <progress
        className={cx(styles.nativeProgress, tone === "success" && styles.nativeProgressSuccess)}
        aria-label={t(label)}
        aria-valuetext={valueLabel ? t(valueLabel) : `${percent}%`}
        value={clamped}
        max={safeMax}
      />
    </div>
  );
}

export function SegmentedProgress({
  value,
  label,
  segments = 12,
}: {
  value: number;
  label: string;
  segments?: number;
}) {
  const t = useT();
  const clamped = Math.min(100, Math.max(0, Math.round(value)));
  const filled = Math.round((clamped / 100) * segments);
  return (
    <div className={styles.segMeter} role="progressbar" aria-label={t(label)} aria-valuemin={0} aria-valuemax={100} aria-valuenow={clamped}>
      <div className={styles.segTicks} aria-hidden="true">
        {Array.from({ length: segments }, (_, index) => (
          <span
            key={index}
            className={cx(styles.segTick, index < filled && styles.segTickFilled)}
          />
        ))}
      </div>
      <span className={styles.segMeterLabel}>{clamped}%</span>
    </div>
  );
}

export function Segmented<T extends string>({
  label,
  options,
  value,
  onChange,
  disabled,
  size = "md",
}: {
  label: string;
  options: { value: T; label: string; ariaLabel?: string }[];
  value: T;
  onChange: (value: T) => void;
  disabled?: boolean;
  size?: "sm" | "md";
}) {
  const t = useT();
  return (
    <div className={cx(styles.segmented, size === "sm" && styles.segmentedSm)} role="group" aria-label={t(label)}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          className={cx(
            styles.segment,
            size === "sm" && styles.segmentSm,
            option.value === value && styles.segmentActive,
          )}
          aria-pressed={option.value === value}
          aria-label={option.ariaLabel ? t(option.ariaLabel) : undefined}
          title={option.ariaLabel ? t(option.ariaLabel) : undefined}
          onClick={() => onChange(option.value)}
          disabled={disabled}
        >
          {t(option.label)}
        </button>
      ))}
    </div>
  );
}
