import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformBillingScreen } from "@/features/platform/PlatformBillingScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading reconciliation" />}>
      <PlatformBillingScreen />
    </Suspense>
  );
}
