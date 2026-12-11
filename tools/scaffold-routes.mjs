#!/usr/bin/env node
/**
 * Scaffolds thin route files from the 96-family registry. Existing files are never overwritten.
 * Placeholder screens are explicitly labelled and do not count as feature closure.
 */
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const web = join(root, "frontend");
const registry = JSON.parse(await readFile(join(web, "lib/screen-registry.json"), "utf8"));
let created = 0;
let kept = 0;

for (const family of registry.families) {
  if (family.route === "/") {
    kept += 1;
    continue;
  }
  const relative = family.route.replace(/^\/+/, "").replace(/:([A-Za-z0-9_]+)/g, "[$1]");
  const file = join(web, "app", relative, "page.tsx");
  try {
    await readFile(file, "utf8");
    kept += 1;
    continue;
  } catch {
    // create below
  }
  await mkdir(dirname(file), { recursive: true });
  const content = `import { PendingScreen } from "@/components/patterns/PendingScreen";

export default function Screen() {
  return (
    <PendingScreen
      screenId="${family.id}"
      title="${family.title.replaceAll('"', "'")}"
      packageId="${family.package}"
      role="${family.role.replaceAll('"', "'")}"
      fr="${family.fr}"
    />
  );
}
`;
  await writeFile(file, content, "utf8");
  created += 1;
}

console.log(`routes: created ${created}, preserved ${kept}`);
