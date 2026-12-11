import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformUsageScreen } from "@/features/platform/PlatformUsageScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading usage" />}>
      <PlatformUsageScreen />
    </Suspense>
  );
}
