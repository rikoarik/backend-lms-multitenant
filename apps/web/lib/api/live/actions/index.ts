/**
 * Action port registry.
 *
 * Domain teams fill their own module under `./modules` and it is merged here.
 * The composition root spreads these *after* its inline ports, so a registered
 * action replaces the `unavailable(...)` stub without editing the 4,600-line
 * adapter.
 *
 * Rules:
 * - only define the action keys your team owns;
 * - never redefine a key another module already implements;
 * - map failures through `mutationFailure`/`toPortError` so a rejected call is
 *   reported as blocked/validation, not silently swallowed.
 */
import type { ActionPort } from "../../ports";
import { actions as sectors } from "../modules/sectors";
import { actions as corporate } from "../modules/corporate";
import { actions as commerce } from "../modules/commerce";
import { actions as ai } from "../modules/ai";
import { actions as tenant } from "../modules/tenant";
import { actions as integrations } from "../modules/integrations";
import { actions as learner } from "../modules/learner";
import { actions as teach } from "../modules/teach";
import { actions as marketing } from "../modules/marketing";
import { actions as account } from "../modules/account";
import { actions as platform } from "../modules/platform";

export const actionPorts: Partial<ActionPort> = {
  ...tenant,
  ...sectors,
  ...corporate,
  ...commerce,
  ...ai,
  ...integrations,
  ...learner,
  ...teach,
  ...marketing,
  ...account,
  ...platform,
};
