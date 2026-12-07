"use client";

import { LOCALES, LOCALE_LABEL, LOCALE_SHORT } from "@/lib/i18n/config";
import { useI18n } from "@/lib/i18n/provider";
import { Segmented } from "./controls";

/**
 * Interface-language control. The choice is written to the `lms.locale` cookie so the
 * server layout can render the correct `lang` attribute on the next request.
 */
export function LanguageSwitcher({ compact = true }: { compact?: boolean }) {
  const { locale, setLocale, t } = useI18n();
  return (
    <Segmented
      label={t("Interface language")}
      size={compact ? "sm" : "md"}
      value={locale}
      onChange={setLocale}
      options={LOCALES.map((value) => ({
        value,
        label: compact ? LOCALE_SHORT[value] : LOCALE_LABEL[value],
        ariaLabel: LOCALE_LABEL[value],
      }))}
    />
  );
}
