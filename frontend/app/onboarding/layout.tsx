import { MinimalShell } from "@/components/shell/PublicShell";

export default function OnboardingLayout({ children }: { children: React.ReactNode }) {
  return (
    <MinimalShell title="DexSkill setup" exitHref="/" exitLabel="Exit setup">
      {children}
    </MinimalShell>
  );
}
