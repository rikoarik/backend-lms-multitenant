"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Icon } from "@/components/ui/icons";
import { LanguageSwitcher } from "@/components/ui/LanguageSwitcher";
import { useT } from "@/lib/i18n/provider";
import styles from "./shell.module.css";

const NAV_ITEMS = [
  { href: "/#architecture", label: "Engine" },
  { href: "/#templates", label: "Sectors" },
  { href: "/#plans", label: "Plans" },
  { href: "/#faq", label: "FAQ" },
] as const;

export function PublicHeader({ hideSectionLinks = false }: { hideSectionLinks?: boolean }) {
  const t = useT();
  const [scrolled, setScrolled] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const firstMobileLinkRef = useRef<HTMLAnchorElement | null>(null);

  useEffect(() => {
    const sentinel = sentinelRef.current;
    if (!sentinel || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(
      (entries) => {
        const entry = entries[0];
        if (entry) setScrolled(!entry.isIntersecting);
      },
      { threshold: 0 },
    );
    observer.observe(sentinel);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (!menuOpen) return;
    firstMobileLinkRef.current?.focus();
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setMenuOpen(false);
        triggerRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [menuOpen]);

  return (
    <>
      <div ref={sentinelRef} className={styles.scrollSentinel} aria-hidden="true" />
      <header className={styles.publicHeader} data-scrolled={scrolled ? "true" : "false"}>
        <div className={styles.publicHeaderInner}>
          <Link href="/" className={styles.publicBrand} aria-label={t("DexSkill home")}>
            <span className={styles.brandLogo}>DS</span>
            <span className={styles.publicBrandText}>
              <span className={styles.brandName}>DexSkill</span>
              <span className={styles.brandSub}>{t("Learning platform")}</span>
            </span>
          </Link>

          <nav className={styles.publicNav} aria-label={t("Public")}>
            {!hideSectionLinks ? (
              <div className={styles.publicNavLinks}>
                {NAV_ITEMS.map((item) => (
                  <Link key={item.href} href={item.href} className={styles.publicNavLink}>
                    <span className={styles.rollLabel}>
                      <span>{t(item.label)}</span>
                      <span aria-hidden="true">{t(item.label)}</span>
                    </span>
                  </Link>
                ))}
              </div>
            ) : null}

            <div className={styles.publicNavActions}>
              <span className={styles.publicLangDesktop}>
                <LanguageSwitcher />
              </span>
              <Link href="/auth/sign-in" className={styles.publicSignIn}>
                <span className={styles.rollLabel}>
                  <span>{t("Sign in")}</span>
                  <span aria-hidden="true">{t("Sign in")}</span>
                </span>
              </Link>
              <Link href="/onboarding/setup" className={styles.publicCta}>
                <span className={styles.publicCtaFill} aria-hidden="true" />
                <span className={styles.publicCtaText}>{t("Start a trial")}</span>
              </Link>
              <button
                ref={triggerRef}
                type="button"
                className={styles.publicMenuButton}
                aria-label={menuOpen ? t("Close navigation menu") : t("Open navigation menu")}
                aria-expanded={menuOpen}
                aria-controls="public-mobile-nav"
                onClick={() => setMenuOpen((open) => !open)}
              >
                <Icon name={menuOpen ? "close" : "menu"} size={20} />
              </button>
            </div>
          </nav>
        </div>

        <div
          id="public-mobile-nav"
          className={styles.publicMobileWrap}
          data-open={menuOpen ? "true" : "false"}
          aria-hidden={!menuOpen}
          inert={menuOpen ? undefined : true}
        >
          <nav className={styles.publicMobileNav} aria-label={t("Mobile section navigation")}>
            {!hideSectionLinks
              ? NAV_ITEMS.map((item, index) => (
                  <Link
                    key={item.href}
                    ref={index === 0 ? firstMobileLinkRef : undefined}
                    href={item.href}
                    className={styles.publicMobileLink}
                    onClick={() => setMenuOpen(false)}
                    tabIndex={menuOpen ? undefined : -1}
                  >
                    <span>{t(item.label)}</span>
                    <Icon name="chevron-right" size={16} />
                  </Link>
                ))
              : null}
            <div className={styles.publicMobileActions}>
              <Link
                ref={hideSectionLinks ? firstMobileLinkRef : undefined}
                href="/auth/sign-in"
                className={styles.publicMobileSecondary}
                onClick={() => setMenuOpen(false)}
                tabIndex={menuOpen ? undefined : -1}
              >
                {t("Sign in")}
              </Link>
              <Link
                href="/onboarding/setup"
                className={styles.publicMobilePrimary}
                onClick={() => setMenuOpen(false)}
                tabIndex={menuOpen ? undefined : -1}
              >
                {t("Start a trial")}
              </Link>
              <div className={styles.publicMobileLang}>
                <span className={styles.publicMobileLangLabel}>{t("Interface language")}</span>
                <LanguageSwitcher />
              </div>
            </div>
          </nav>
        </div>

        <span className={styles.scrollProgress} data-scroll-progress aria-hidden="true" />
      </header>
    </>
  );
}
