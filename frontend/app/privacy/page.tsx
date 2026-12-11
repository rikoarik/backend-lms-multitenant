import type { Metadata } from "next";
import { PrivacyScreen } from "@/features/legal/PrivacyScreen";

export const metadata: Metadata = {
  title: "Privacy notice",
  description:
    "How the DexSkill private preview handles cookies, technical logs and the support chat.",
  robots: { index: false, follow: true },
};

export default function PrivacyPage() {
  return <PrivacyScreen />;
}
