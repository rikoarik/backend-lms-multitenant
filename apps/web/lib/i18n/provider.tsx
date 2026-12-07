"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import type { Locale } from "@/lib/api/types";
import { DEFAULT_LOCALE, LOCALE_COOKIE, resolveLocale } from "./config";
import { translate, type MessageVars } from "./messages";

interface I18nValue {
  locale: Locale;
  setLocale: (locale: Locale) => void;
  t: (message: string, vars?: MessageVars) => string;
}

const I18nContext = createContext<I18nValue | null>(null);

function persistLocale(locale: Locale) {
  if (typeof document === "undefined") return;
  // One year, same-site; the value is a UI preference, never a credential.
  document.cookie = `${LOCALE_COOKIE}=${locale}; Path=/; Max-Age=31536000; SameSite=Lax`;
  document.documentElement.lang = locale;
}

export function I18nProvider({
  children,
  initialLocale = DEFAULT_LOCALE,
}: {
  children: ReactNode;
  initialLocale?: Locale;
}) {
  const [locale, setLocaleState] = useState<Locale>(() => resolveLocale(initialLocale));

  const setLocale = useCallback((next: Locale) => {
    const resolved = resolveLocale(next);
    setLocaleState(resolved);
    persistLocale(resolved);
  }, []);

  const value = useMemo<I18nValue>(
    () => ({
      locale,
      setLocale,
      t: (message: string, vars?: MessageVars) => translate(locale, message, vars),
    }),
    [locale, setLocale],
  );

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useI18n(): I18nValue {
  const value = useContext(I18nContext);
  if (value) return value;
  // Unit tests and isolated stories can render a primitive without the provider; English is the source locale.
  return {
    locale: DEFAULT_LOCALE,
    setLocale: () => undefined,
    t: (message: string, vars?: MessageVars) => translate(DEFAULT_LOCALE, message, vars),
  };
}

export function useT(): I18nValue["t"] {
  return useI18n().t;
}

export function useLocale(): Locale {
  return useI18n().locale;
}
