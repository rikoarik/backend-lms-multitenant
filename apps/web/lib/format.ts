import type { Locale } from "@/lib/api/types";

const LOCALES: Record<Locale, string> = { en: "en-GB", id: "id-ID" };

export function formatDateTime(iso: string, locale: Locale = "en", timeZone = "Asia/Jakarta"): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(LOCALES[locale], {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone,
  }).format(date);
}

export function formatDate(iso: string, locale: Locale = "en", timeZone = "Asia/Jakarta"): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(LOCALES[locale], {
    dateStyle: "medium",
    timeZone,
  }).format(date);
}

export function plural(locale: Locale, count: number, one: string, other: string): string {
  const rule = new Intl.PluralRules(LOCALES[locale]).select(count);
  return rule === "one" ? one : other;
}
