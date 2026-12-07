import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformWhiteLabelScreen } from "@/features/platform/PlatformWhiteLabelScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading white-label queue" />}>
      <PlatformWhiteLabelScreen />
    </Suspense>
  );
}
