import { Suspense } from "react";
import { LoadingState } from "@/components/ui/states";
import { PlatformTenantsScreen } from "@/features/platform/PlatformTenantsScreen";

export default function Screen() {
  return (
    <Suspense fallback={<LoadingState label="Loading tenants" />}>
      <PlatformTenantsScreen />
    </Suspense>
  );
}
