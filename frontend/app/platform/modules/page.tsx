import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformModulesScreen } from "@/features/platform/PlatformModulesScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading module catalog" />}>
      <PlatformModulesScreen />
    </Suspense>
  );
}
