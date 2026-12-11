"use client";

import { useEffect, useId, useRef, type ReactNode } from "react";
import { Button } from "./controls";
import styles from "./ui.module.css";
import { useT } from "@/lib/i18n/provider";

export function ConfirmDialog({
  open,
  title,
  children,
  confirmLabel,
  onConfirm,
  onCancel,
  destructive,
  pending,
}: {
  open: boolean;
  title: string;
  children: ReactNode;
  confirmLabel: string;
  onConfirm: () => void;
  onCancel: () => void;
  destructive?: boolean;
  pending?: boolean;
}) {
  const t = useT();
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const bodyId = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog
      ref={ref}
      className={styles.dialog}
      aria-labelledby={titleId}
      aria-describedby={bodyId}
      onCancel={(event) => {
        event.preventDefault();
        onCancel();
      }}
    >
      <div className={styles.dialogHeader}>
        <h2 id={titleId} className={styles.dialogTitle}>
          {t(title)}
        </h2>
        <Button variant="tertiary" size="sm" aria-label={t("Close dialog")} onClick={onCancel} disabled={pending}>
          {t("Close")}
        </Button>
      </div>
      <div id={bodyId} className={styles.dialogBody}>{typeof children === "string" ? t(children) : children}</div>
      <div className={styles.dialogFooter}>
        <Button variant="secondary" onClick={onCancel} disabled={pending}>
          {t("Cancel")}
        </Button>
        <Button variant={destructive ? "danger" : "primary"} onClick={onConfirm} loading={pending}>
          {t(confirmLabel)}
        </Button>
      </div>
    </dialog>
  );
}
