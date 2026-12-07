#!/usr/bin/env node
/**
 * Route integrity: the registry is the 96-family source; every route must resolve to a thin
 * page file, IDs/routes must be unique, and counts must match FRONTEND-PLAN.
 */
import { readdir, readFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const web = join(root, "apps/web");
const registry = JSON.parse(await readFile(join(web, "lib/screen-registry.json"), "utf8"));
const families = registry.families;
const violations = [];

if (families.length !== 96) violations.push(`expected 96 families, found ${families.length}`);
const ids = new Set();
const routes = new Set();
for (const family of families) {
  if (ids.has(family.id)) violations.push(`duplicate screen id ${family.id}`);
  ids.add(family.id);
  if (routes.has(family.route)) violations.push(`duplicate route ${family.route}`);
  routes.add(family.route);
  const relative = family.route === "/"
    ? ""
    : family.route.replace(/^\/+/, "").replace(/:([A-Za-z0-9_]+)/g, "[$1]");
  const file = join(web, "app", relative, "page.tsx");
  try {
    const content = await readFile(file, "utf8");
    if (!content.includes("@/")) violations.push(`${family.id} page does not import a feature/pattern component`);
  } catch {
    violations.push(`${family.id} missing route file app/${relative}/page.tsx`);
  }
}

// Every dynamic tenant segment must be served by the tenant layout.
const layouts = ["app/t/[slug]/layout.tsx", "app/platform/layout.tsx", "app/account/layout.tsx", "app/onboarding/layout.tsx"];
for (const layout of layouts) {
  try {
    await readFile(join(web, layout), "utf8");
  } catch {
    violations.push(`missing shell layout ${layout}`);
  }
}

if (violations.length > 0) {
  console.error(`route guard: FAIL — ${violations.length} issue(s)`);
  for (const violation of violations) console.error(`  ${violation}`);
  process.exit(1);
}
console.log(`route guard: OK — 96 unique families, all routes have thin page files and shell layouts`);
