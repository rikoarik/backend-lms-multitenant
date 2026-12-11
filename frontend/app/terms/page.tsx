import type { Metadata } from "next";
import { TermsScreen } from "@/features/legal/TermsScreen";

export const metadata: Metadata = {
  title: "Preview terms",
  description:
    "Terms for evaluating the DexSkill private preview. Not the final commercial agreement.",
  robots: { index: false, follow: true },
};

export default function TermsPage() {
  return <TermsScreen />;
}
