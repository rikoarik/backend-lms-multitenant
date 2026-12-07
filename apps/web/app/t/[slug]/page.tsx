"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useEffect } from "react";
import { useApp } from "@/lib/api/context";
import { LoadingState } from "@/components/ui/states";
import { useT } from "@/lib/i18n/provider";

/**
 * Canonical tenant home `/t/:slug` resolves to the user's permitted workspace mode.
 * It never renders another tenant's data when the membership is absent.
 */
export default function TenantHomePage() {
  const t = useT();
  const { session, sessionStatus } = useApp();
  const params = useParams<{ slug?: string }>();
  const slug = typeof params.slug === "string" ? params.slug : "";
  const router = useRouter();
  const membership = session?.memberships.find((item) => item.slug === slug);

  useEffect(() => {
    if (!membership) return;
    const route = membership.modes.includes("manage")
      ? "overview"
      : membership.modes.includes("teach")
        ? "teach"
        : "learn";
    router.replace(`/t/${membership.slug}/${route}`);
  }, [membership, router]);

  if (sessionStatus === "loading" || membership) {
    return <LoadingState label="Resolving workspace home" rows={3} />;
  }

  return (
    <div>
      <h1 className="type-h1">{t("No workspace access")}</h1>
      <p className="type-body" style={{ marginTop: "var(--space-3)", color: "var(--color-text-secondary)" }}>
        {t("Your account has no active membership for this workspace. For privacy, no workspace details are shown.")}
      </p>
      <p style={{ marginTop: "var(--space-4)" }}>
        <Link href="/account/workspaces">{t("Switch workspace")}</Link>
      </p>
    </div>
  );
}
