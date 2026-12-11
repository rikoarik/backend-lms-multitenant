"use client";

import Link from "next/link";
import { useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { useScreenData } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import type { MarketingPayload, PresetKey, TemplateCardVM } from "@/lib/api/types";
import { Button } from "@/components/ui/controls";
import { Alert } from "@/components/ui/states";
import { marketingContent } from "@/lib/marketing-content";
import { Icon } from "@/components/ui/icons";
import { PROOF_ICONS, SECTOR_PREVIEW } from "./sectorPresets";
import { useMarketingMotion } from "./useMarketingMotion";
import styles from "./marketing.module.css";

const ACTIVITY_DAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"] as const;

export function MarketingScreen({ liveDemoAvailable }: { liveDemoAvailable: boolean }) {
  const { data, status, reload } = useScreenData("ON-01");
  const t = useT();
  const pricingNote = data?.pricingNote;
  const pricingFeedback = status === "error" ? (
    <div className={styles.pricingFeedback}>
      <Alert tone="danger" action={<Button variant="secondary" onClick={reload}>Try again</Button>}>
        Could not load the published plans.
      </Alert>
    </div>
  ) : (
    <p className={`${styles.pricingFeedback} ${styles.pricingNote}`} role="status">
      {status === "loading"
        ? t("Loading published plans…")
        : pricingNote
          ? t(pricingNote)
          : t("Prices are read from the published plan catalogue; commercial terms are not final.")}
    </p>
  );

  return (
    <MarketingContent
      data={data ?? marketingContent}
      plans={data?.plans ?? []}
      pricingFeedback={pricingFeedback}
      liveDemoAvailable={liveDemoAvailable}
    />
  );
}

function MarketingContent({ data, plans, pricingFeedback, liveDemoAvailable }: {
  data: Omit<MarketingPayload, "plans" | "pricingNote">;
  plans: MarketingPayload["plans"];
  pricingFeedback: ReactNode;
  liveDemoAvailable: boolean;
}) {
  const t = useT();
  const rootRef = useRef<HTMLDivElement | null>(null);
  const defaultSector: PresetKey = data.templates[0]?.key ?? "school";
  const [activeSector, setActiveSector] = useState<PresetKey>(defaultSector);
  const [openFaq, setOpenFaq] = useState<number>(0);

  useMarketingMotion(rootRef);

  const selectedTemplate: TemplateCardVM | undefined =
    data.templates.find((item) => item.key === activeSector) ?? data.templates[0];
  const preview = SECTOR_PREVIEW[activeSector];
  const trialDays = plans[0]?.trialDays;
  const trialLabel = trialDays ? t("Start a {days}-day trial", { days: trialDays }) : t("Start a trial");

  const handleSectorKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number, vertical = false) => {
    const count = data.templates.length;
    if (count === 0) return;
    const prevKey = vertical ? "ArrowUp" : "ArrowLeft";
    const nextKey = vertical ? "ArrowDown" : "ArrowRight";

    let nextIndex: number | null = null;
    if (event.key === nextKey) nextIndex = (index + 1) % count;
    else if (event.key === prevKey) nextIndex = (index - 1 + count) % count;
    else if (event.key === "Home") nextIndex = 0;
    else if (event.key === "End") nextIndex = count - 1;

    if (nextIndex !== null) {
      event.preventDefault();
      const target = data.templates[nextIndex];
      if (target) setActiveSector(target.key);
    }
  };

  return (
    <div ref={rootRef} className={styles.page}>
      {/* SECTION 1: Poster Headline + Apple Hardware Workspace Stage + Floating Liquid Glass Sector Dock */}
      <section className={styles.heroBand} aria-labelledby="hero-title">
        <div className={styles.container}>
          <div className={styles.heroHeader}>
            <h1 id="hero-title" className={styles.heroTitle} data-hero-settle>
              {t(data.headline)}
            </h1>

            <div className={styles.heroMetaGrid} data-hero-settle>
              <div className={styles.heroCopyCol}>
                <p className={styles.heroSub}>{t(data.subhead)}</p>
                <p className={styles.heroNote}>
                  {t("Start a trial workspace in a few steps. Plans and prices come from the published plan catalogue.")}
                </p>
              </div>

              <div className={styles.heroActionCol}>
                <Link href="/onboarding/setup" className={styles.primaryAction}>
                  <span className={styles.actionFill} aria-hidden="true" />
                  <span className={styles.actionInner}>
                    <span>{trialLabel}</span>
                    <Icon name="arrow-right" size={20} className={styles.actionArrow} />
                  </span>
                </Link>

                <Link href="/auth/sign-in" className={styles.secondaryAction}>
                  <span className={styles.rollText}>
                    <span>{t("Sign in to a workspace")}</span>
                    <span aria-hidden="true">{t("Sign in to a workspace")}</span>
                  </span>
                </Link>
                {liveDemoAvailable ? (
                  <Link href="/demo" className={styles.secondaryAction}>
                    <span className={styles.rollText}>
                      <span>{t("Try the live demo")}</span>
                      <span aria-hidden="true">{t("Try the live demo")}</span>
                    </span>
                  </Link>
                ) : null}
              </div>
            </div>
          </div>

          <div className={styles.stageCluster} data-hero-settle>
            <div
              id="hero-workspace-panel"
              role="tabpanel"
              data-hero-stage
              className={styles.stageFrame}
              aria-label={t("Illustrative {label} preview", {
                label: selectedTemplate ? t(selectedTemplate.label) : t("workspace"),
              })}
            >
                <div className={styles.stageChrome}>
                <div className={styles.stageOrg}>
                  <span className={styles.stageMonogram}>{preview.orgInitials}</span>
                  <span className={styles.stageOrgName}>{preview.orgName}</span>
                </div>
                <span className={styles.stageDomain}>{preview.domainLabel}</span>
                <span className={styles.stageBadge}>{t("Product preview")}</span>
              </div>

              <div key={activeSector} className={styles.stageBody}>
                <aside className={styles.stageRail} aria-hidden="true">
                  <span className={styles.stageRailGroup}>{selectedTemplate ? t(selectedTemplate.label) : t("Workspace")}</span>
                  {preview.navItems.map((item) => (
                    <span
                      key={item.label}
                      className={styles.stageRailItem}
                      data-active={item.active ? "true" : "false"}
                    >
                      <Icon name={item.icon} size={16} />
                      <span>{t(item.label)}</span>
                    </span>
                  ))}
                </aside>

                <div className={styles.stageCenter}>
                  <div className={styles.stageGreetingRow}>
                    <div>
                      <span className={styles.stageContext}>{t(preview.statusLabel)}</span>
                      <p className={styles.stageGreeting}>{t(preview.greeting)}</p>
                    </div>
                    <span className={styles.stageStatus}>{t("Trial once verified")}</span>
                  </div>

                  <div className={styles.stageMetrics}>
                    {preview.metrics.map((metric) => (
                      <div key={metric.label} className={styles.stageMetricCard}>
                        <span className={styles.stageMetricLabel}>{t(metric.label)}</span>
                        <strong className={styles.stageMetricValue}>{metric.value}</strong>
                        <span className={styles.stageMetricNote}>{t(metric.note)}</span>
                      </div>
                    ))}
                  </div>

                  <div className={styles.stageLowerSplit}>
                    <div className={styles.stageChartPanel}>
                      <div className={styles.stagePanelHead}>
                        <span className={styles.stagePanelTitle}>{t(preview.activityLabel)}</span>
                      </div>
                      <div className={styles.stageBars} aria-hidden="true">
                        {preview.activityBars.map((bar, idx) => (
                          <div key={ACTIVITY_DAYS[idx]} className={styles.stageBarCol}>
                            <div className={styles.stageBarTrack}>
                              <span
                                className={styles.stageBarFill}
                                data-peak={idx === 4 ? "true" : "false"}
                                style={{ transform: `scaleY(${bar / 100})` }}
                              />
                            </div>
                            <span className={styles.stageBarDay}>{t(ACTIVITY_DAYS[idx]!)}</span>
                          </div>
                        ))}
                      </div>
                    </div>

                    <div className={styles.stageAgendaPanel}>
                      <div className={styles.stagePanelHead}>
                        <span className={styles.stagePanelTitle}>{t("Today’s queue")}</span>
                      </div>
                      <div className={styles.stageAgendaList}>
                        {preview.agenda.map((row) => (
                          <div key={row.title} className={styles.stageAgendaRow}>
                            <div className={styles.stageAgendaCopy}>
                              <span className={styles.stageAgendaTitle}>{t(row.title)}</span>
                              <span className={styles.stageAgendaMeta}>{t(row.meta)}</span>
                            </div>
                            <span className={row.accent ? styles.stageTagAccent : styles.stageTagMuted}>
                              {t(row.tag)}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  </div>
                </div>

                {selectedTemplate ? (
                  <aside className={styles.stageSchemaRail} aria-label={t("Live canonical terminology mapping")}>
                    <div className={styles.stageSchemaHead}>
                      <span className={styles.stagePanelTitle}>{t("Live vocabulary")}</span>
                      <span className={styles.stageSchemaCount}>{t("{count} modules", { count: selectedTemplate.defaultModules.length })}</span>
                    </div>
                    <dl className={styles.stageTermList}>
                      {Object.entries(selectedTemplate.terminology).map(([canonical, label]) => (
                        <div key={canonical} className={styles.stageTermRow}>
                          <dt>{t(canonical)}</dt>
                          <dd>{t(label)}</dd>
                        </div>
                      ))}
                    </dl>
                    <p className={styles.stageFootnote}>{t("Illustrative values. Not real learner or institution data.")}</p>
                  </aside>
                ) : null}
              </div>
            </div>

            {/* Apple Liquid Glass Floating Sector Dock */}
            <div className={styles.dockWrap}>
              <div className={styles.liquidDock} role="tablist" aria-label={t("Switch live sector workspace preview")}>
                {data.templates.map((template, index) => {
                  const meta = SECTOR_PREVIEW[template.key];
                  const active = template.key === activeSector;
                  return (
                    <button
                      key={template.key}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      aria-controls="hero-workspace-panel"
                      className={styles.dockItem}
                      data-active={active ? "true" : "false"}
                      onClick={() => setActiveSector(template.key)}
                      onKeyDown={(event) => handleSectorKeyDown(event, index, false)}
                    >
                      <Icon name={meta.icon} size={16} />
                      <span>{t(meta.shortLabel)}</span>
                    </button>
                  );
                })}
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* SECTION 2: Editorial Manifesto + Ruled Proof Ledger (asymmetric, zero uniform cards) */}
      <section id="architecture" className={styles.ledgerBand} aria-labelledby="architecture-title">
        <div className={styles.container}>
          <div className={styles.ledgerGrid}>
            <div className={styles.ledgerAside} data-reveal-item>
              <h2 id="architecture-title" className={styles.statementTitle}>
                {t("One engine underneath. Zero leakage between tenants.")}
              </h2>
              <p className={styles.ledgerIntro}>
                {t(
                  "Every workspace runs on the same permission boundaries, audit trail and course engine, while adapting defaults and labels to the institution.",
                )}
              </p>
            </div>

            <div className={styles.ledgerRows}>
              {data.proofPoints.map((point, index) => (
                <article key={point.title} className={styles.ledgerRow} data-reveal-item>
                  <span className={styles.ledgerIcon} aria-hidden="true">
                    <Icon name={PROOF_ICONS[index] ?? "shield"} size={24} />
                  </span>
                  <div className={styles.ledgerRowCopy}>
                    <h3 className={styles.ledgerRowTitle}>{t(point.title)}</h3>
                    <p className={styles.ledgerRowDetail}>{t(point.detail)}</p>
                  </div>
                </article>
              ))}
            </div>
          </div>
        </div>
      </section>

      {/* SECTION 3: Full-Bleed Obsidian Engine Stage (Apple Pro dark architectural showcase) */}
      <section
        id="templates"
        data-obsidian-stage
        className={styles.obsidianBand}
        aria-labelledby="templates-title"
      >
        <div className={styles.container}>
          <div className={styles.obsidianHead} data-reveal-item>
            <h2 id="templates-title" className={styles.obsidianTitle}>
              {t("Six sectors, one product, no forks.")}
            </h2>
            <p className={styles.obsidianLead}>
              {t(
                "Templates change defaults, terminology and enabled modules. Canonical IDs, permissions and the data model stay identical across every workspace.",
              )}
            </p>
          </div>

          <div className={styles.obsidianGrid} data-reveal-item>
            <div
              className={styles.sectorIndex}
              role="tablist"
              aria-label={t("Inspect organization sector blueprints")}
              aria-orientation="vertical"
            >
              {data.templates.map((template, index) => {
                const active = template.key === selectedTemplate?.key;
                const meta = SECTOR_PREVIEW[template.key];
                return (
                  <button
                    key={template.key}
                    type="button"
                    role="tab"
                    id={`sector-tab-${template.key}`}
                    aria-selected={active}
                    aria-controls="sector-detail-panel"
                    className={styles.indexRow}
                    data-active={active ? "true" : "false"}
                    onClick={() => setActiveSector(template.key)}
                    onKeyDown={(event) => handleSectorKeyDown(event, index, true)}
                  >
                    <span className={styles.indexIcon} aria-hidden="true">
                      <Icon name={meta.icon} size={20} />
                    </span>
                    <span className={styles.indexCopy}>
                      <span className={styles.indexTitle}>{t(template.label)}</span>
                      <span className={styles.indexBest}>{t(template.bestFor)}</span>
                    </span>
                    <span className={styles.indexCount}>{t("{count} modules", { count: template.defaultModules.length })}</span>
                  </button>
                );
              })}
            </div>

            {selectedTemplate ? (
              <article
                key={selectedTemplate.key}
                id="sector-detail-panel"
                role="tabpanel"
                aria-labelledby={`sector-tab-${selectedTemplate.key}`}
                className={styles.specimenCard}
              >
                <div className={styles.specimenTop}>
                  <div>
                    <p className={styles.specimenBest}>
                      {t("Designed for {audience}", { audience: t(selectedTemplate.bestFor).toLowerCase() })}
                    </p>
                    <h3 className={styles.specimenTitle}>{t(selectedTemplate.label)}</h3>
                  </div>
                  <span className={styles.specimenPill}>
                    {t("{count} active defaults", { count: selectedTemplate.defaultModules.length })}
                  </span>
                </div>

                <p className={styles.specimenDesc}>{t(selectedTemplate.description)}</p>

                <div className={styles.specimenBlock}>
                  <h4 className={styles.specimenLabel}>{t("Canonical ID to sector vocabulary")}</h4>
                  <dl className={styles.specimenTerms}>
                    {Object.entries(selectedTemplate.terminology).map(([canonical, label]) => (
                      <div key={canonical} className={styles.specimenTermCell}>
                        <dt>{t(canonical)}</dt>
                        <dd>{t(label)}</dd>
                      </div>
                    ))}
                  </dl>
                </div>

                <div className={styles.specimenBlock}>
                  <h4 className={styles.specimenLabel}>{t("Default module stack")}</h4>
                  <ul
                    className={styles.specimenModules}
                    aria-label={t("{label} default modules", { label: t(selectedTemplate.label) })}
                  >
                    {selectedTemplate.defaultModules.map((mod) => (
                      <li key={mod} className={styles.specimenModuleChip}>
                        <Icon name="check" size={16} />
                        <span>{t(mod)}</span>
                      </li>
                    ))}
                  </ul>
                </div>

                <div className={styles.specimenFooter}>
                  <Link href="/onboarding/setup" className={styles.obsidianAction}>
                    <span className={styles.obsidianActionFill} aria-hidden="true" />
                    <span className={styles.actionInner}>
                      <span>{t("Configure a {label} workspace", { label: t(selectedTemplate.label).toLowerCase() })}</span>
                      <Icon name="arrow-right" size={20} className={styles.actionArrow} />
                    </span>
                  </Link>
                </div>
              </article>
            ) : null}
          </div>
        </div>
      </section>

      {/* SECTION 4: Architectural Plans Comparison (porcelain flanks + Obsidian Pro centerpiece) */}
      <section id="plans" className={styles.plansBand} aria-labelledby="plans-title">
        <div className={styles.container}>
          <div className={styles.plansHead} data-reveal-item>
            <h2 id="plans-title" className={styles.statementTitle}>
              {t("Start small, add branches and modules later.")}
            </h2>
            {pricingFeedback}
          </div>

          {plans.length > 0 ? (
            <div className={styles.planGrid}>
              {plans.map((plan) => (
                <article
                  key={plan.id}
                  data-reveal-item
                  className={plan.highlighted ? styles.planFeatured : styles.planStandard}
                >
                  <div className={styles.planTop}>
                    <div className={styles.planTitleRow}>
                      <h3 className={styles.planName}>{t(plan.name)}</h3>
                      {plan.highlighted ? <span className={styles.planTag}>{t("Recommended")}</span> : null}
                    </div>
                    <p className={styles.planAudience}>{t(plan.audience)}</p>
                    <p className={styles.planPrice}>
                      {t(plan.priceLabel)}
                      <span>{t(plan.priceNote)}</span>
                    </p>
                  </div>
  
                  <div className={styles.planBody}>
                    <ul className={styles.planFeatures}>
                      {plan.features.map((feature) => (
                        <li key={feature}>
                          <Icon name="check" size={16} />
                          <span>{t(feature)}</span>
                        </li>
                      ))}
                    </ul>
                    <ul className={styles.planLimits}>
                      {plan.limits.map((limit) => (
                        <li key={limit}>{t(limit)}</li>
                      ))}
                    </ul>
                  </div>
  
                  <div className={styles.planFooter}>
                    <Link
                      href="/onboarding/setup"
                      className={plan.highlighted ? styles.planCtaFeatured : styles.planCtaStandard}
                    >
                      <span className={plan.highlighted ? styles.obsidianActionFill : styles.actionFill} aria-hidden="true" />
                      <span className={styles.actionInner}>
                        <span>{t(plan.ctaLabel)}</span>
                        <Icon name="arrow-right" size={16} className={styles.actionArrow} />
                      </span>
                    </Link>
                    <p className={styles.planTrial}>
                      {t("{days}-day trial · example terms", { days: plan.trialDays })}
                    </p>
                  </div>
                </article>
              ))}
            </div>
          ) : null}
        </div>
      </section>

      {/* SECTION 5: Sticky Editorial Split FAQ (pure hairline list, zero box-in-box) */}
      <section id="faq" className={styles.faqBand} aria-labelledby="faq-title">
        <div className={styles.container}>
          <div className={styles.faqGrid}>
            <div className={styles.faqAside} data-reveal-item>
              <h2 id="faq-title" className={styles.statementTitle}>
                {t("What the product does, and what it doesn't.")}
              </h2>
              <p className={styles.faqLead}>
                {t(
                  "Plans, workspaces and learning records come from the live platform. A module that is not connected yet is shown as unavailable, never simulated.",
                )}
              </p>
            </div>

            <div className={styles.faqList} data-reveal-item>
              {data.faqs.map((faq, index) => (
                <FaqRow
                  key={faq.question}
                  question={faq.question}
                  answer={faq.answer}
                  open={openFaq === index}
                  onToggle={() => setOpenFaq((current) => (current === index ? -1 : index))}
                />
              ))}
            </div>
          </div>
        </div>
      </section>

      {/* SECTION 6: Focused Finale CTA Band */}
      <section className={styles.finaleBand} aria-labelledby="closing-title">
        <div className={styles.container}>
          <div className={styles.finaleCard} data-reveal-item>
            <div className={styles.finaleCopy}>
              <h2 id="closing-title" className={styles.finaleTitle}>
                {t("Set up a workspace in a few steps.")}
              </h2>
              <p className={styles.finaleDesc}>
                {t(
                  "Pick a sector template, name the first branch and review the trial terms, or sign in to a workspace you already belong to.",
                )}
              </p>
            </div>
            <div className={styles.finaleActions}>
              <Link href="/onboarding/setup" className={styles.primaryAction}>
                <span className={styles.actionFill} aria-hidden="true" />
                <span className={styles.actionInner}>
                  <span>{trialLabel}</span>
                  <Icon name="arrow-right" size={20} className={styles.actionArrow} />
                </span>
              </Link>
              <Link href="/auth/sign-in" className={styles.secondaryAction}>
                <span className={styles.rollText}>
                  <span>{t("Sign in to a workspace")}</span>
                  <span aria-hidden="true">{t("Sign in to a workspace")}</span>
                </span>
              </Link>
            </div>
          </div>
        </div>
      </section>
    </div>
  );
}

function FaqRow({
  question,
  answer,
  open,
  onToggle,
}: {
  question: string;
  answer: string;
  open: boolean;
  onToggle: () => void;
}) {
  const t = useT();
  const panelId = useId();
  const buttonId = useId();

  return (
    <div className={styles.faqItem} data-open={open ? "true" : "false"}>
      <h3 className={styles.faqHeading}>
        <button
          id={buttonId}
          type="button"
          className={styles.faqTrigger}
          aria-expanded={open}
          aria-controls={panelId}
          onClick={onToggle}
        >
          <span>{t(question)}</span>
          <span className={styles.faqPlus} aria-hidden="true">
            <Icon name="plus" size={20} />
          </span>
        </button>
      </h3>
      <div id={panelId} role="region" aria-labelledby={buttonId} className={styles.faqPanelWrap}>
        <div className={styles.faqPanelInner}>
          <p className={styles.faqAnswer}>{t(answer)}</p>
        </div>
      </div>
    </div>
  );
}
