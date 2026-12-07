import { PublicShell } from "@/components/shell/PublicShell";
import { MarketingScreen } from "@/features/marketing/MarketingScreen";

export default function HomePage() {
  return (
    <PublicShell fullBleed hideSectionLinks>
      <MarketingScreen />
    </PublicShell>
  );
}
