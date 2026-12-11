"use client";

import { usePathname } from "next/navigation";
import { MinimalShell } from "@/components/shell/PublicShell";

export default function StatusLayout({ children }: { children: React.ReactNode }) {
  const access = usePathname() === "/status/access";
  return (
    <MinimalShell title={access ? "DexSkill" : "System state gallery"} exitHref="/" exitLabel={access ? "Home" : "Back to demo"}>
      {children}
    </MinimalShell>
  );
}
