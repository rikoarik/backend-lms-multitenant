"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { LanguageSwitcher } from "@/components/ui/LanguageSwitcher";
import { useT } from "@/lib/i18n/provider";
import { PublicHeader } from "./PublicHeader";
import styles from "./shell.module.css";

export function PublicShell({
  children,
  fullBleed = false,
  hideSectionLinks = false,
  withSupportFab = false,
}: {
  children: ReactNode;
  fullBleed?: boolean;
  hideSectionLinks?: boolean;
  withSupportFab?: boolean;
}) {
  const t = useT();
  return (
    <div className={fullBleed ? styles.publicShellStudio : styles.publicShell}>
      <PublicHeader hideSectionLinks={hideSectionLinks} />
      <main id="main-content" className={fullBleed ? styles.publicMainBleed : styles.publicMain} tabIndex={-1}>
        {children}
      </main>
      <footer
        className={
          withSupportFab
            ? `${styles.publicFooter} ${styles.publicFooterWithFab}`
            : styles.publicFooter
        }
      >
        <div className={styles.publicFooterInner}>
          <div className={styles.publicFooterColumns}>
            <div className={styles.publicFooterMeta}>
              <span className={styles.publicFooterBrand}>{t("DexSkill · Universal LMS")}</span>
              <span>
                {t("One multi-tenant learning platform across six institutional sectors.")}
              </span>
            </div>
            <nav className={styles.publicFooterGroup} aria-label={t("Product")}>
              <p className={styles.publicFooterGroupTitle}>{t("Product")}</p>
              <Link href="/#templates">{t("Sectors")}</Link>
              <Link href="/#plans">{t("Plans")}</Link>
              <Link href="/#faq">{t("FAQ")}</Link>
            </nav>
            <nav className={styles.publicFooterGroup} aria-label={t("Access")}>
              <p className={styles.publicFooterGroupTitle}>{t("Access")}</p>
              <Link href="/onboarding/setup">{t("Setup wizard")}</Link>
              <Link href="/auth/sign-in">{t("Sign in")}</Link>
              <Link href="/account/workspaces">{t("Workspaces")}</Link>
            </nav>
            <nav className={styles.publicFooterGroup} aria-label={t("Help and legal")}>
              <p className={styles.publicFooterGroupTitle}>{t("Help and legal")}</p>
              <Link href="/help">{t("Help")}</Link>
              <Link href="/privacy">{t("Privacy")}</Link>
              <Link href="/terms">{t("Terms")}</Link>
            </nav>
          </div>
          <div className={styles.publicFooterBar}>
            <span className={styles.publicFooterCopyright}>© 2026 Dexotic</span>
            <span className={styles.publicFooterStatus}>{t("Private preview")}</span>
          </div>
        </div>
      </footer>
    </div>
  );
}

export function MinimalShell({
  children,
  title,
  exitHref = "/",
  exitLabel,
}: {
  children: ReactNode;
  title?: string;
  exitHref?: string;
  exitLabel?: string;
}) {
  const t = useT();
  return (
    <div className={styles.minimalShell}>
      <header className={styles.minimalTopbar}>
        <Link href="/" className={styles.publicBrand}>
          <span className={styles.brandLogo}>DS</span>
          <span className={styles.brandName}>{t(title ?? "DexSkill")}</span>
        </Link>
        <div className={styles.authTopbarMeta}>
          <LanguageSwitcher />
          <Link href={exitHref} className={styles.minimalExit}>
            {t(exitLabel ?? "Exit")}
          </Link>
        </div>
      </header>
      <main id="main-content" className={styles.minimalMain} tabIndex={-1}>
        {children}
      </main>
    </div>
  );
}

export function AuthShell({ children, eyebrow }: { children: ReactNode; eyebrow?: string }) {
  void eyebrow;
  return (
    <div className={styles.authShell} data-auth-shell="true">
      <main id="main-content" className={styles.authMain} tabIndex={-1}>
        {children}
      </main>
    </div>
  );
}
