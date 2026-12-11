"use client";

import Link from "next/link";
import { Alert } from "@/components/ui/states";
import { PageHeader } from "@/components/ui/layout";
import { ButtonLink } from "@/components/ui/controls";
import { useT } from "@/lib/i18n/provider";

/**
 * Explicit placeholder for families outside the verified FE slice.
 * It never simulates completion and is replaced per package during implementation.
 */
export function PendingScreen({
  screenId,
  title,
  packageId,
  role,
  fr,
}: {
  screenId: string;
  title: string;
  packageId: string;
  role: string;
  fr: string;
}) {
  const t = useT();
  return (
    <div>
      <PageHeader
        eyebrow={`${screenId} · ${packageId}`}
        title={title}
        description={t("Primary role: {role}. Source requirements: FR-{fr}.", {
          role: t(role),
          fr: fr.replaceAll(",", ", FR-"),
        })}
        meta={<span>{t("Route reserved from the baseline registry. This family is not part of the verified slice yet.")}</span>}
      />
      <div style={{ marginTop: "var(--space-6)", display: "grid", gap: "var(--space-4)" }}>
        <Alert tone="warning" title="Implementation pending">
          The route exists so navigation and authorization tests remain real, but no product workflow is
          simulated here. Do not treat this page as evidence of feature completion.
        </Alert>
        <div>
          <ButtonLink href="/account/workspaces" variant="secondary" icon="arrow-left">
            Back to workspaces
          </ButtonLink>{" "}
          <Link href="/status/recovery">{t("Open system states")}</Link>
        </div>
      </div>
    </div>
  );
}
