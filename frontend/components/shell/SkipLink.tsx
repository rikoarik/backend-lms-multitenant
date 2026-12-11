"use client";

import { useT } from "@/lib/i18n/provider";

export function SkipLink() {
  const t = useT();
  return (
    <a href="#main-content" className="skip-link">
      {t("Skip to main content")}
    </a>
  );
}
