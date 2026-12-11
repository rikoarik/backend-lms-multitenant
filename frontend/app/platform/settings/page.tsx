import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformSettingsScreen } from "@/features/platform/PlatformSettingsScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading platform settings" />}>
      <PlatformSettingsScreen />
    </Suspense>
  );
}
