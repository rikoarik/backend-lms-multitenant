import { PublicShell } from "@/components/shell/PublicShell";

export default function PublicDocLayout({ children }: { children: React.ReactNode }) {
  return <PublicShell fullBleed hideSectionLinks>{children}</PublicShell>;
}
