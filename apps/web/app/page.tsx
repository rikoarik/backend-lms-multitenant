import { PublicShell } from "@/components/shell/PublicShell";
import { ComingSoonScreen } from "@/features/marketing/ComingSoonScreen";

export default function HomePage() {
  return (
    <PublicShell fullBleed hideSectionLinks>
      <ComingSoonScreen />
    </PublicShell>
  );
}
