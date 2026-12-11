import type { Metadata } from "next";
import { HelpScreen } from "@/features/legal/HelpScreen";
import { SupportChatFab } from "@/features/support/SupportChatFab";

export const metadata: Metadata = {
  title: "Help and support",
  description:
    "Product help for DexSkill: start the setup wizard, ask the product guide, or reach the team.",
};

export default function HelpPage() {
  return (
    <>
      <HelpScreen />
      <SupportChatFab />
    </>
  );
}
