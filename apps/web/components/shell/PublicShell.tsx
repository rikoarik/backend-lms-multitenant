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
}: {
  children: ReactNode;
  fullBleed?: boolean;
  hideSectionLinks?: boolean;
}) {
  const t = useT();
  return (
    <div className={fullBleed ? styles.publicShellStudio : styles.publicShell}>
      <PublicHeader hideSectionLinks={hideSectionLinks} />
      <main id="main-content" className={fullBleed ? styles.publicMainBleed : styles.publicMain} tabIndex={-1}>
        {children}
      </main>
      <footer className={styles.publicFooter}>
        <div className={styles.publicFooterInner}>
          {fullBleed ? (
            <div className={styles.publicFooterMonument} aria-hidden="true">
              DexSkill
            </div>
          ) : null}
          <div className={styles.publicFooterBar}>
            <div className={styles.publicFooterMeta}>
              <span className={styles.publicFooterBrand}>{t("DexSkill · Universal LMS")}</span>
              <span>
                {t("Synthetic frontend demonstration. No production service, payment or identity provider is connected.")}
              </span>
            </div>
            <nav className={styles.publicFooterLinks} aria-label={t("Footer navigation")}>
              <Link href="/onboarding/setup">{t("Setup wizard")}</Link>
              <Link href="/auth/sign-in">{t("Demo sign in")}</Link>
              <Link href="/status/access">{t("Access states")}</Link>
              <Link href="/status/recovery">{t("System states")}</Link>
              <Link href="/account/workspaces">{t("Workspaces")}</Link>
            </nav>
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
