import registry from "./screen-registry.json";

export interface ScreenFamily {
  id: string;
  route: string;
  package: string;
  title: string;
  role: string;
  fr: string;
}

export const screenFamilies = registry.families as ScreenFamily[];

export function familyById(id: string): ScreenFamily | undefined {
  return screenFamilies.find((family) => family.id === id);
}

export function familyByPackage(packageId: string): ScreenFamily[] {
  return screenFamilies.filter((family) => family.package === packageId);
}

/** Convert a registry route pattern to a concrete href for a tenant slug. */
export function tenantHref(route: string, slug: string): string {
  return route.replace(":slug", slug);
}
