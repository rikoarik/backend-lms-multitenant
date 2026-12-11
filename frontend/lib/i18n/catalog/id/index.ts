import { common } from "./common";
import { shell } from "./shell";
import { marketing } from "./marketing";
import { support } from "./support";
import { legal } from "./legal";
import { auth } from "./auth";
import { onboarding } from "./onboarding";
import { account } from "./account";
import { platform } from "./platform";
import { tenant } from "./tenant";
import { learning } from "./learning";
import { learner } from "./learner";
import { ai } from "./ai";
import { live } from "./live";
import { exams } from "./exams";
import { commerce } from "./commerce";
import { school } from "./school";
import { corporate } from "./corporate";
import { reporting } from "./reporting";
import { generated2 } from "./generated-2";
import { generated3 } from "./generated-3";
import { generated4 } from "./generated-4";
import { generated6 } from "./generated-6";
import { generated1 } from "./generated-1";
import { extra } from "./generated-extra";
import { generated5 } from "./generated-5";
import type { Catalog } from "../types";

/**
 * Indonesian message catalog keyed by the canonical English source string.
 * A missing key falls back to the English source, so the interface never renders a raw key.
 */
export const idCatalog: Catalog = {
  ...generated5,
  ...extra,
  ...generated1,
  ...generated6,
  ...generated4,
  ...generated3,
  ...generated2,
  ...common,
  ...shell,
  ...marketing,
  ...support,
  ...legal,
  ...auth,
  ...onboarding,
  ...account,
  ...platform,
  ...tenant,
  ...learning,
  ...learner,
  ...ai,
  ...live,
  ...exams,
  ...commerce,
  ...school,
  ...corporate,
  ...reporting,
};
