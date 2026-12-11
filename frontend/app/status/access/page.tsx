import { Suspense } from "react";
import { SystemStateScreen } from "@/features/system/SystemStateScreen";

export default function AccessStatusPage() {
  return (
    <Suspense fallback={null}>
      <SystemStateScreen screen="SY-01" />
    </Suspense>
  );
}
