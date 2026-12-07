import { TeachOverviewScreen } from "@/features/learning/screens-records";
import { WorkspaceLanding } from "@/components/shell/WorkspaceLanding";

export default function Screen() {
  return (
    <WorkspaceLanding area="authoring">
      <TeachOverviewScreen />
    </WorkspaceLanding>
  );
}
