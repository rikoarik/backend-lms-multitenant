"use client";

import Link from "next/link";
import { Icon } from "@/components/ui/icons";
import { useT } from "@/lib/i18n/provider";
import styles from "./coming-soon.module.css";

const PILLARS = [
  {
    icon: "building" as const,
    title: "Multi-tenant workspaces",
    text: "Separate organizations, branches, roles, and branding on one shared learning engine.",
  },
  {
    icon: "layers" as const,
    title: "Six sector presets",
    text: "Adapts terminology and default modules for schools, campuses, training centers, companies, creators, and communities.",
  },
  {
    icon: "shield" as const,
    title: "Verifiable operations",
    text: "Explicit boundaries for enrollment, grading, examinations, live classes, commerce, and reporting.",
  },
] as const;

export function ComingSoonScreen() {
  const t = useT();

  return (
    <div className={styles.page}>
      <div className={styles.inner}>
        <section className={styles.hero} aria-labelledby="coming-soon-title">
          <span className={styles.eyebrow}>{t("Coming soon")}</span>
          <h1 id="coming-soon-title" className={styles.headline}>
            {t("One learning platform, coming soon.")}
          </h1>
          <p className={styles.lead}>
            {t(
              "DexSkill brings schools, universities, training centers, companies, creators, and communities into one multi-tenant workspace with separate roles, branding, and auditability.",
            )}
          </p>
          <div className={styles.actions}>
            <Link href="/auth/sign-in" className={styles.primaryCta}>
              <span>{t("Sign in to preview")}</span>
              <Icon name="arrow-right" size={16} />
            </Link>
            <Link href="/onboarding/setup" className={styles.secondaryCta}>
              <span>{t("Try setup wizard")}</span>
            </Link>
          </div>
        </section>

        <section className={styles.pillars} aria-label={t("Engine")}>
          {PILLARS.map((pillar) => (
            <article key={pillar.title} className={styles.pillarCard}>
              <span className={styles.pillarIcon} aria-hidden="true">
                <Icon name={pillar.icon} size={20} />
              </span>
              <h2 className={styles.pillarTitle}>{t(pillar.title)}</h2>
              <p className={styles.pillarText}>{t(pillar.text)}</p>
            </article>
          ))}
        </section>

        <section className={styles.statusBand} aria-label={t("Release status")}>
          <div className={styles.statusMeta}>
            <p className={styles.statusEyebrow}>{t("Release status")}</p>
            <p className={styles.statusText}>
              {t("Private preview is active. Full production launch and approved commercial plans are coming soon.")}
            </p>
          </div>
          <div className={styles.statusRight}>
            <span className={styles.statusBadge}>{t("Private preview")}</span>
            <span className={styles.statusEmail}>support@dexskill.example</span>
          </div>
        </section>
      </div>
    </div>
  );
}
