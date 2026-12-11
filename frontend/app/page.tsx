import { PublicShell } from "@/components/shell/PublicShell";
import { MarketingScreen } from "@/features/marketing/MarketingScreen";
import { SupportChatFab } from "@/features/support/SupportChatFab";
import { getLiveDemoUrl } from "@/lib/live-demo";

export default function HomePage() {
  return (
    <PublicShell fullBleed withSupportFab hideSectionLinks>
      <MarketingScreen liveDemoAvailable={getLiveDemoUrl() !== null} />
      <SupportChatFab />
    </PublicShell>
  );
}
