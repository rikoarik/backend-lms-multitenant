import type { Metadata } from "next";
import localFont from "next/font/local";
import "@lms/design-tokens/css";
import "@/styles/globals.css";
import { AppProviders } from "@/lib/api/context";
import { DemoBannerSlot } from "@/components/shell/DemoBannerSlot";
import { SkipLink } from "@/components/shell/SkipLink";
import { I18nProvider } from "@/lib/i18n/provider";
import { getRequestLocale } from "@/lib/i18n/server";

const switzer = localFont({
  src: [
    { path: "./fonts/switzer-400-normal.woff2", weight: "400", style: "normal" },
    { path: "./fonts/switzer-500-normal.woff2", weight: "500", style: "normal" },
    { path: "./fonts/switzer-600-normal.woff2", weight: "600", style: "normal" },
    { path: "./fonts/switzer-700-normal.woff2", weight: "700", style: "normal" },
  ],
  variable: "--font-switzer",
  display: "swap",
});

const azeretMono = localFont({
  src: [
    { path: "./fonts/azeret-mono-400-normal.woff2", weight: "400", style: "normal" },
    { path: "./fonts/azeret-mono-500-normal.woff2", weight: "500", style: "normal" },
  ],
  variable: "--font-azeret-mono",
  display: "swap",
});

export const metadata: Metadata = {
  title: {
    default: "DexSkill",
    template: "%s · DexSkill",
  },
  description:
    "One multi-tenant learning platform for schools, universities, training centers, companies, creators and communities. Frontend demonstration with synthetic data.",
  openGraph: {
    type: "website",
    siteName: "DexSkill",
    title: "DexSkill",
    description:
      "One learning platform for schools, universities, training centers, companies, creators and communities, with separate workspaces, roles and branding.",
  },
  twitter: {
    card: "summary_large_image",
    title: "DexSkill",
    description: "One multi-tenant learning platform across six institutional sectors.",
  },
};

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const locale = await getRequestLocale();
  // suppressHydrationWarning on <html>/<body>: browser extensions (ColorZilla's
  // cz-shortcut-listen, Grammarly, dark-mode addons) inject attributes before React
  // hydrates. Suppression is one level deep and only covers attribute/text mismatch
  // on these two elements, so real hydration bugs elsewhere still surface.
  return (
    <html
      lang={locale}
      data-scroll-behavior="smooth"
      className={`${switzer.variable} ${azeretMono.variable}`}
      suppressHydrationWarning
    >
      <body suppressHydrationWarning>
        <I18nProvider initialLocale={locale}>
          <AppProviders>
            <SkipLink />
            <DemoBannerSlot />
            {children}
          </AppProviders>
        </I18nProvider>
      </body>
    </html>
  );
}
