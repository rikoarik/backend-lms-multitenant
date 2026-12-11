"use client";

import Link from "next/link";
import { useT } from "@/lib/i18n/provider";
import { DocPage, DocSection } from "./DocPage";
import styles from "./legal.module.css";

export function TermsScreen() {
  const t = useT();

  return (
    <DocPage
      current={t("Terms")}
      title={t("Preview terms")}
      lead={t("The terms for evaluating the DexSkill private preview.")}
      sections={[
        { id: "preview", label: t("Private preview") },
        { id: "pricing", label: t("Plans and pricing") },
        { id: "use", label: t("Acceptable use") },
        { id: "content", label: t("Content") },
        { id: "warranty", label: t("No warranty") },
        { id: "changes", label: t("Changes") },
        { id: "contact", label: t("Contact") },
      ]}
      notice={t("These terms cover the private preview only. They are not the final commercial agreement.")}
    >
      <DocSection id="preview" index="01" title={t("Private preview")}>
        <p className={styles.prose}>
          {t(
            "The preview is provided for evaluation. Features, modules and limits may change, and no service-level commitment applies.",
          )}
        </p>
      </DocSection>

      <DocSection id="pricing" index="02" title={t("Plans and pricing")}>
        <p className={styles.prose}>
          {t(
            "Plans and prices come from the published catalogue. Commercial terms, taxes and payment collection are not final, and the preview does not charge a card.",
          )}
        </p>
      </DocSection>

      <DocSection id="use" index="03" title={t("Acceptable use")}>
        <ul className={styles.ledger}>
          <li>
            {t(
              "Do not attempt to bypass tenant isolation or authorization, disrupt the service, scrape it at scale, or upload unlawful content.",
            )}
          </li>
          <li>{t("Do not use the preview to misrepresent a real institution, learner or payment.")}</li>
          <li>{t("Use the demo data as a sample only, never as production records.")}</li>
        </ul>
      </DocSection>

      <DocSection id="content" index="04" title={t("Content")}>
        <p className={styles.prose}>
          {t(
            "DexSkill and its content remain the property of their owner. The preview grants no license beyond evaluation.",
          )}
        </p>
      </DocSection>

      <DocSection id="warranty" index="05" title={t("No warranty")}>
        <p className={styles.prose}>
          {t(
            "The preview is provided as is for evaluation, without warranties to the extent permitted by law.",
          )}
        </p>
      </DocSection>

      <DocSection id="changes" index="06" title={t("Changes")}>
        <p className={styles.prose}>
          {t(
            "These terms may change as the preview develops; the latest version is published on this page.",
          )}
        </p>
      </DocSection>

      <DocSection id="contact" index="07" title={t("Contact")}>
        <p className={styles.prose}>
          {t("Use the Help page for questions about these terms.")}{" "}
          <Link href="/help">{t("Help and support")}</Link>.
        </p>
        <p className={styles.muted}>
          <Link href="/help">{t("Back to help")}</Link> ·{" "}
          <Link href="/privacy">{t("Read the privacy notice")}</Link>
        </p>
      </DocSection>
    </DocPage>
  );
}
