import { PublicShell } from "@/components/shell/PublicShell";

export default function StorefrontLayout({ children }: { children: React.ReactNode }) {
  return <PublicShell>{children}</PublicShell>;
}
