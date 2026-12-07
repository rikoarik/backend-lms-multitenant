#!/usr/bin/env node
/**
 * Selects the typed data runtime before dev/test/build.
 * - demo: imports the isolated mock adapter (local demo only)
 * - live: imports the fail-closed live stub (no mock code reachable)
 *
 * The generated file is intentionally git-ignored; the selection is part of every
 * command so a production build can never inherit a demo runtime by accident.
 */
import { mkdir, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const mode = process.argv[2];
if (mode !== "demo" && mode !== "live") {
  console.error("usage: node tools/select-runtime.mjs <demo|live>");
  process.exit(1);
}

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const target = join(root, "apps/web/lib/api/runtime.ts");
const slot = join(root, "apps/web/components/shell/DemoBannerSlot.tsx");
const header = `// GENERATED FILE — written by tools/select-runtime.mjs. Do not edit or commit.`;
const body =
  mode === "demo"
    ? `import { createDemoRuntime } from "./runtime.demo";

export type { AppRuntime } from "./runtime.contract";

export const createRuntime = createDemoRuntime;
`
    : `import { createLiveRuntime } from "./runtime.live";

export type { AppRuntime } from "./runtime.contract";

export const createRuntime = createLiveRuntime;
`;

await mkdir(dirname(target), { recursive: true });
await writeFile(target, `${header}\n// mode: ${mode}\n${body}`, "utf8");

const slotBody =
  mode === "demo"
    ? `export { DemoBanner as DemoBannerSlot } from "./DemoBanner";\n`
    : `export function DemoBannerSlot() {\n  return null;\n}\n`;
await mkdir(dirname(slot), { recursive: true });
await writeFile(slot, `${header}\n// mode: ${mode}\n${slotBody}`, "utf8");
console.log(`runtime: ${mode} -> apps/web/lib/api/runtime.ts`);
