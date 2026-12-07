import { Suspense } from "react";
import { SystemStateScreen } from "@/features/system/SystemStateScreen";

export default function RecoveryStatusPage() {
  return (
    <Suspense fallback={null}>
      <SystemStateScreen screen="SY-02" />
    </Suspense>
  );
}
