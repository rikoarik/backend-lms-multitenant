import { TenantOverviewScreen } from "@/features/tenant/TenantOverviewScreen";
import { WorkspaceLanding } from "@/components/shell/WorkspaceLanding";

export default function Screen() {
  return (
    <WorkspaceLanding area="authoring">
      <TenantOverviewScreen />
    </WorkspaceLanding>
  );
}
