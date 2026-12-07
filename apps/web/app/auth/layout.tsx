import { AuthShell } from "@/components/shell/PublicShell";

export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return <AuthShell eyebrow="Simulated authentication">{children}</AuthShell>;
}
