import type { Locale } from "@/lib/api/types";
import { idCatalog } from "./catalog/id";
import type { Catalog } from "./catalog/types";

export type MessageVars = Record<string, string | number>;

const catalogs: Record<Locale, Catalog> = {
  en: {},
  id: idCatalog,
};

/** Message id is the canonical English source string. Missing translations fall back to English. */
export function translate(locale: Locale, message: string, vars?: MessageVars): string {
  const template = catalogs[locale]?.[message] ?? message;
  return interpolate(template, vars);
}

export function interpolate(template: string, vars?: MessageVars): string {
  if (!vars) return template;
  return template.replace(/\{(\w+)\}/g, (match, name: string) => {
    const value = vars[name];
    return value === undefined ? match : String(value);
  });
}

export function hasTranslation(locale: Locale, message: string): boolean {
  return Boolean(catalogs[locale]?.[message]);
}

export function catalogFor(locale: Locale): Catalog {
  return catalogs[locale] ?? {};
}

export function catalogKeys(locale: Locale): string[] {
  return Object.keys(catalogFor(locale));
}
