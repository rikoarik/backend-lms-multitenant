/**
 * Screen loader registry.
 *
 * `runtime.live.ts` is the lead-owned composition root. Domain teams must not
 * edit it: they fill their own module under `./modules` and it is merged here.
 * `data.get` consults this registry before its legacy inline chain, so a
 * registered screen wins.
 *
 * Contract for every loader:
 * - resolve the session with `withSession` (see `../session.ts`) so a missing
 *   token surfaces as `unavailable`, never as a fabricated payload;
 * - map only documented API fields; never invent a value the API did not send;
 * - return the exact `ScreenPayloads[K]` view model — no `any` casts beyond the
 *   single documented boundary cast at the call site.
 */
import type { ScreenId, ScreenPayloads, ScreenQuery } from "../../ports";
import { loaders as sectors } from "../modules/sectors";
import { loaders as corporate } from "../modules/corporate";
import { loaders as commerce } from "../modules/commerce";
import { loaders as ai } from "../modules/ai";
import { loaders as tenant } from "../modules/tenant";
import { loaders as integrations } from "../modules/integrations";
import { loaders as learner } from "../modules/learner";
import { loaders as teach } from "../modules/teach";
import { loaders as system } from "../modules/system";
import { loaders as account } from "../modules/account";
import { loaders as marketing, loadersOnboarding } from "../modules/marketing";
import { loaders as assistedOnboarding } from "../modules/onboarding";
import { loaders as platform } from "../modules/platform";

export type ScreenLoaderMap = Partial<{
  [K in ScreenId]: (query?: ScreenQuery) => Promise<ScreenPayloads[K]>;
}>;

export const screenLoaders: ScreenLoaderMap = {
  ...tenant,
  ...sectors,
  ...corporate,
  ...commerce,
  ...ai,
  ...integrations,
  ...learner,
  ...teach,
  ...system,
  ...account,
  ...marketing,
  ...loadersOnboarding,
  ...assistedOnboarding,
  ...platform,
};
