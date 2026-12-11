import { AppShell } from "@/components/shell/AppShell";

export default function TenantLayout({ children }: { children: React.ReactNode }) {
  return <AppShell variant="tenant">{children}</AppShell>;
}
