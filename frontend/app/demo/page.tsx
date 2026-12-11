import type { Metadata } from "next";
import { MinimalShell } from "@/components/shell/PublicShell";
import { ButtonLink } from "@/components/ui/controls";
import { PageHeader } from "@/components/ui/layout";
import { getLiveDemoUrl } from "@/lib/live-demo";

export const metadata: Metadata = {
  title: "DexSkill live demo",
  robots: { index: false, follow: false },
};

export default function LiveDemoPage() {
  const demoUrl = getLiveDemoUrl();
  return (
    <MinimalShell exitLabel="Back to home">
      <PageHeader
        title="DexSkill live demo"
        description={demoUrl
          ? "Try DexSkill in a separate sandbox, away from your organization’s workspace."
          : "The live demo is not available yet."}
        actions={demoUrl ? <ButtonLink href={demoUrl} variant="primary">Open demo sandbox</ButtonLink> : undefined}
      />
    </MinimalShell>
  );
}
