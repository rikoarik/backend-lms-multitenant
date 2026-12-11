"use client";

import Link from "next/link";
import { useT } from "@/lib/i18n/provider";
import { DocPage, DocSection } from "./DocPage";
import styles from "./legal.module.css";

export function PrivacyScreen() {
  const t = useT();

  return (
    <DocPage
      current={t("Privacy")}
      title={t("Privacy notice")}
      lead={t("How this preview handles personal data, cookies and the support chat.")}
      sections={[
        { id: "processing", label: t("What this site processes") },
        { id: "cookies", label: t("Cookies") },
        { id: "demo-data", label: t("Demo data") },
        { id: "choices", label: t("Your choices") },
        { id: "contact", label: t("Contact") },
      ]}
      notice={t(
        "This is a preview notice. The final privacy policy, retention periods, legal entity and contact details are pending review.",
      )}
    >
      <DocSection id="processing" index="01" title={t("What this site processes")}>
        <ul className={styles.ledger}>
          <li>
            {t(
              "The public site does not require an account. It stores one functional cookie for your language preference and may record standard technical logs such as request time, route and error code.",
            )}
          </li>
          <li>
            {t(
              "The support panel processes the text you type in this browser. This build does not call a generative model provider.",
            )}
          </li>
          <li>
            {t(
              "If a model provider is connected later, this notice and the panel will say so before messages are processed by it.",
            )}
          </li>
          <li>
            {t("Please do not send personal, learner, payment or health data through the support panel.")}
          </li>
        </ul>
      </DocSection>

      <DocSection id="cookies" index="02" title={t("Cookies")}>
        <p className={styles.prose}>
          {t(
            "This build uses a locale cookie (lms.locale) to remember Indonesian or English. The public pages do not set analytics or advertising cookies.",
          )}
        </p>
      </DocSection>

      <DocSection id="demo-data" index="03" title={t("Demo data")}>
        <p className={styles.prose}>
          {t(
            "Organisations, users, prices and learning records shown in the demo are synthetic. Do not treat them as real customer data.",
          )}
        </p>
      </DocSection>

      <DocSection id="choices" index="04" title={t("Your choices")}>
        <p className={styles.prose}>
          {t(
            "You can use the public pages without signing in, clear the locale cookie from your browser, and choose not to use the support panel.",
          )}
        </p>
      </DocSection>

      <DocSection id="contact" index="05" title={t("Contact")}>
        <p className={styles.prose}>
          {t("Use the Help page to reach the team when a support channel is enabled.")}{" "}
          <Link href="/help">{t("Help and support")}</Link>.
        </p>
        <p className={styles.muted}>
          <Link href="/help">{t("Back to help")}</Link> · <Link href="/terms">{t("Read the terms")}</Link>
        </p>
      </DocSection>
    </DocPage>
  );
}
