import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformOverviewScreen } from "@/features/platform/PlatformOverviewScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading platform overview" />}>
      <PlatformOverviewScreen />
    </Suspense>
  );
}
