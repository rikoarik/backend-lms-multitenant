import { MinimalShell } from "@/components/shell/PublicShell";

export default function StatusLayout({ children }: { children: React.ReactNode }) {
  return (
    <MinimalShell title="System state gallery" exitHref="/" exitLabel="Back to demo">
      {children}
    </MinimalShell>
  );
}
