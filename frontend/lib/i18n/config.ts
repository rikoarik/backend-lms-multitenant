import type { Locale } from "@/lib/api/types";

/** Interface locales supported by the web presentation layer. */
export const LOCALES: readonly Locale[] = ["en", "id"] as const;

export const DEFAULT_LOCALE: Locale = "en";

/** Cookie read by the server layout so SSR renders the persisted interface language. */
export const LOCALE_COOKIE = "lms.locale";

export const LOCALE_LABEL: Record<Locale, string> = {
  en: "English",
  id: "Bahasa Indonesia",
};

export const LOCALE_SHORT: Record<Locale, string> = {
  en: "EN",
  id: "ID",
};

export function isLocale(value: unknown): value is Locale {
  return value === "en" || value === "id";
}

export function resolveLocale(value: unknown, fallback: Locale = DEFAULT_LOCALE): Locale {
  return isLocale(value) ? value : fallback;
}
