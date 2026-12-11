"use client";

import Link from "next/link";
import { Icon } from "@/components/ui/icons";
import { useT } from "@/lib/i18n/provider";
import { marketingContent } from "@/lib/marketing-content";
import { buildWhatsAppUrl, SUPPORT_OPEN_EVENT } from "@/lib/support";
import { DocBreadcrumb } from "./DocPage";
import styles from "./help.module.css";

export function HelpScreen() {
  const t = useT();
  const whatsAppHref = buildWhatsAppUrl(t("Hi DexSkill team, I'd like to ask about the product."));

  return (
    <div className={styles.page}>
      <DocBreadcrumb current={t("Help")} />
      <div className={styles.masthead}>
        <header className={styles.intro}>
          <h1>{t("Help with DexSkill")}</h1>
          <p>{t("Find your workspace, set up your first branch, or check what’s available in the private preview.")}</p>
          <a className={styles.jump} href="#questions">
            {t("Browse common questions")}
            <Icon name="chevron-down" aria-hidden="true" />
          </a>
        </header>

        <section className={styles.guide} aria-labelledby="guide-title">
          <span className={styles.guideIcon} aria-hidden="true"><Icon name="chat" /></span>
          <h2 id="guide-title">{t("Ask the product guide")}</h2>
          <p>{t("Get answers about sectors, roles, modules, plans and how DexSkill works.")}</p>
          <button
            type="button"
            className={styles.guideButton}
            onClick={(event) => event.currentTarget.dispatchEvent(new Event(SUPPORT_OPEN_EVENT, { bubbles: true }))}
          >
            {t("Open product guide")}
          </button>
        </section>
      </div>

      <nav className={styles.shortcuts} aria-label={t("Workspace shortcuts")}>
        <Link href="/onboarding/setup">
          <Icon name="building" aria-hidden="true" />
          <span><strong>{t("Set up a workspace")}</strong><span>{t("Choose a sector and add your first branch.")}</span></span>
          <Icon name="arrow-right" aria-hidden="true" />
        </Link>
        <Link href="/auth/sign-in">
          <Icon name="user" aria-hidden="true" />
          <span><strong>{t("Sign in to a workspace")}</strong><span>{t("Return to a workspace you already belong to.")}</span></span>
          <Icon name="arrow-right" aria-hidden="true" />
        </Link>
      </nav>

      <div className={styles.resources}>
        <section className={styles.questions} id="questions" aria-labelledby="questions-title">
          <h2 id="questions-title">{t("Common questions")}</h2>
          <div className={styles.faq}>
            {marketingContent.faqs.map((faq) => (
              <details key={faq.question}>
                <summary>
                  {t(faq.question)}
                  <Icon name="chevron-down" aria-hidden="true" />
                </summary>
                <p>{t(faq.answer)}</p>
              </details>
            ))}
          </div>
        </section>

        <aside className={styles.support} aria-labelledby="team-title">
          <h2 id="team-title">{t("Talk to the team")}</h2>
          {whatsAppHref ? (
            <>
              <p>{t("For questions the guide can’t answer, contact the DexSkill team on WhatsApp.")}</p>
              <a href={whatsAppHref} target="_blank" rel="noreferrer">{t("Continue on WhatsApp")}</a>
            </>
          ) : (
            <p>{t("WhatsApp support isn’t available in this preview.")}</p>
          )}
          <div className={styles.policyLinks}>
            <Link href="/privacy">{t("Privacy notice")}</Link>
            <Link href="/terms">{t("Preview terms")}</Link>
          </div>
        </aside>
      </div>
    </div>
  );
}
