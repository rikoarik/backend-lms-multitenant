"use client";

import Link from "next/link";
import { useRef, useState, type KeyboardEvent } from "react";
import { Icon } from "@/components/ui/icons";
import type { PresetKey } from "@/lib/api/types";
import { useT } from "@/lib/i18n/provider";
import styles from "./coming-soon.module.css";

/**
 * Sector vocabulary used by the live preview. Keys are the canonical IDs the platform
 * stores; values are the tenant-facing labels a preset writes into navigation and tables.
 * Source: mocks/fixtures.ts PRESETS.
 */
const SECTOR_TERMS: {
  key: PresetKey;
  label: string;
  branches: number;
  terms: { canonical: string; value: string }[];
}[] = [
  {
    key: "school",
    label: "School",
    branches: 2,
    terms: [
      { canonical: "learner", value: "Student" },
      { canonical: "instructor", value: "Teacher" },
      { canonical: "course", value: "Subject" },
      { canonical: "group", value: "Class" },
      { canonical: "organization", value: "School" },
    ],
  },
  {
    key: "higher_ed",
    label: "Higher education",
    branches: 4,
    terms: [
      { canonical: "learner", value: "Student" },
      { canonical: "instructor", value: "Lecturer" },
      { canonical: "course", value: "Course" },
      { canonical: "group", value: "Class" },
      { canonical: "organization", value: "Campus" },
    ],
  },
  {
    key: "training_center",
    label: "Training center",
    branches: 6,
    terms: [
      { canonical: "learner", value: "Participant" },
      { canonical: "instructor", value: "Trainer" },
      { canonical: "course", value: "Program" },
      { canonical: "group", value: "Batch" },
      { canonical: "organization", value: "Academy" },
    ],
  },
  {
    key: "corporate",
    label: "Company",
    branches: 5,
    terms: [
      { canonical: "learner", value: "Employee" },
      { canonical: "instructor", value: "Supervisor" },
      { canonical: "course", value: "Path" },
      { canonical: "group", value: "Team" },
      { canonical: "organization", value: "Company" },
    ],
  },
  {
    key: "creator",
    label: "Creator",
    branches: 1,
    terms: [
      { canonical: "learner", value: "Customer" },
      { canonical: "instructor", value: "Mentor" },
      { canonical: "course", value: "Track" },
      { canonical: "group", value: "Cohort" },
      { canonical: "organization", value: "Studio" },
    ],
  },
  {
    key: "community",
    label: "Community",
    branches: 12,
    terms: [
      { canonical: "learner", value: "Member" },
      { canonical: "instructor", value: "Facilitator" },
      { canonical: "course", value: "Study circle" },
      { canonical: "group", value: "Group" },
      { canonical: "organization", value: "Community" },
    ],
  },
];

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
  const [activeKey, setActiveKey] = useState<PresetKey>("school");
  const tabRefs = useRef<Record<string, HTMLButtonElement | null>>({});
  const active = SECTOR_TERMS.find((sector) => sector.key === activeKey) ?? SECTOR_TERMS[0]!;

  const selectSector = (key: PresetKey, focus: boolean) => {
    setActiveKey(key);
    if (focus) tabRefs.current[key]?.focus();
  };

  const handleTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    const count = SECTOR_TERMS.length;
    let nextIndex: number | null = null;
    if (event.key === "ArrowDown" || event.key === "ArrowRight") nextIndex = (index + 1) % count;
    else if (event.key === "ArrowUp" || event.key === "ArrowLeft") nextIndex = (index - 1 + count) % count;
    else if (event.key === "Home") nextIndex = 0;
    else if (event.key === "End") nextIndex = count - 1;
    if (nextIndex === null) return;
    event.preventDefault();
    const next = SECTOR_TERMS[nextIndex];
    if (next) selectSector(next.key, true);
  };

  return (
    <div className={styles.page}>
      <div className={styles.inner}>
        <section className={styles.hero} aria-labelledby="coming-soon-title">
          <h1 id="coming-soon-title" className={styles.headline}>
            {t("One learning platform, six ways to run it")}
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

        <section className={styles.preview} aria-labelledby="preview-title">
          <div className={styles.previewHead}>
            <h2 id="preview-title" className={styles.previewTitle}>
              {t("Canonical ID to sector vocabulary")}
            </h2>
            <span className={styles.scopeLine}>
              {t(active.label)} · {active.branches} {active.branches === 1 ? t("branch") : t("branches")}
            </span>
          </div>

          <div className={styles.previewBody}>
            <div className={styles.sectorTabs} role="tablist" aria-label={t("Preview a sector preset")}>
              {SECTOR_TERMS.map((sector, index) => {
                const selected = sector.key === activeKey;
                return (
                  <button
                    key={sector.key}
                    type="button"
                    role="tab"
                    id={`sector-tab-${sector.key}`}
                    aria-selected={selected}
                    aria-controls="sector-terms-panel"
                    tabIndex={selected ? 0 : -1}
                    ref={(node) => {
                      tabRefs.current[sector.key] = node;
                    }}
                    className={styles.sectorTab}
                    data-active={selected ? "true" : "false"}
                    onClick={() => selectSector(sector.key, false)}
                    onKeyDown={(event) => handleTabKeyDown(event, index)}
                  >
                    {t(sector.label)}
                  </button>
                );
              })}
            </div>

            <div
              id="sector-terms-panel"
              role="tabpanel"
              aria-labelledby={`sector-tab-${active.key}`}
              className={styles.termsPanel}
            >
              <dl className={styles.termList}>
                {active.terms.map((term) => (
                  <div key={term.canonical} className={styles.termRow}>
                    <dt className={styles.termCanonical}>{term.canonical}</dt>
                    <dd className={styles.termValue}>{t(term.value)}</dd>
                  </div>
                ))}
              </dl>
              <p className={styles.termNote}>
                {t("Templates change these labels and the default modules. Permissions, audit trail, and the data model stay the same.")}
              </p>
            </div>
          </div>
        </section>

        <section className={styles.pillars} aria-label={t("Engine")}>
          {PILLARS.map((pillar) => (
            <article key={pillar.title} className={styles.pillarRow}>
              <span className={styles.pillarIcon} aria-hidden="true">
                <Icon name={pillar.icon} size={16} />
              </span>
              <h2 className={styles.pillarTitle}>{t(pillar.title)}</h2>
              <p className={styles.pillarText}>{t(pillar.text)}</p>
            </article>
          ))}
        </section>

        <section className={styles.statusBand} aria-label={t("Release status")}>
          <div className={styles.statusMeta}>
            <p className={styles.statusLabel}>{t("Release status")}</p>
            <p className={styles.statusText}>
              {t("Private preview is active. Full production launch and approved commercial plans are coming soon.")}
            </p>
          </div>
          <div className={styles.statusRight}>
            <span className={styles.statusValue}>{t("Private preview")}</span>
            <span className={styles.statusEmail}>support@dexskill.example</span>
          </div>
        </section>
      </div>
    </div>
  );
}
