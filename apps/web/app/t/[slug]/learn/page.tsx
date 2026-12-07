import { LearnerHomeScreen } from "@/features/learner/screens";
import { WorkspaceLanding } from "@/components/shell/WorkspaceLanding";

export default function Screen() {
  return (
    <WorkspaceLanding area="learning">
      <LearnerHomeScreen />
    </WorkspaceLanding>
  );
}
