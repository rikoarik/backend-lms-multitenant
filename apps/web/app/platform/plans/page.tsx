import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformPlansScreen } from "@/features/platform/PlatformPlansScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading plans" />}>
      <PlatformPlansScreen />
    </Suspense>
  );
}
