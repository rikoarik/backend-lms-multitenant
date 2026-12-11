import type { RoleKey } from "@/lib/api/types";

/**
 * Single source of truth for FE10 school / higher-education screen grants.
 *
 * The mock port (`mocks/school.ts`) and the workspace navigation (`lib/navigation.ts`)
 * both read this map so a grant change cannot drift between the route gate and the menu.
 * Authoritative authorization remains a server (Go) responsibility; these are
 * presentation-only gates for the local demo.
 *
 * NOTE on SC-05 vs the screen registry: the registry lists SC-05 as "Admin/guardian"
 * for display only (guardians care about links via their portal). The port and the nav
 * deliberately exclude the `guardian` role here — guardians use SC-07, which resolves
 * only their own verified link. Do not "fix" this by granting guardians SC-05.
 */
export const SCHOOL_ROLES: Record<string, RoleKey[]> = {
  "SC-01": ["owner", "admin", "branch_admin"],
  "SC-02": ["owner", "admin", "branch_admin"],
  "SC-03": ["owner", "admin", "branch_admin", "instructor"],
  "SC-04": ["owner", "admin", "branch_admin", "instructor"],
  "SC-05": ["owner", "admin", "branch_admin"],
  "SC-06": ["owner", "admin", "finance"],
  "SC-07": ["guardian", "owner", "admin"],
  "HE-01": ["owner", "admin", "branch_admin"],
  "HE-02": ["owner", "admin", "branch_admin", "instructor"],
  "HE-03": ["owner", "admin", "branch_admin", "instructor"],
};
