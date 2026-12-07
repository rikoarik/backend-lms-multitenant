import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformSupportScreen } from "@/features/platform/PlatformSupportScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading support cases" />}>
      <PlatformSupportScreen />
    </Suspense>
  );
}
