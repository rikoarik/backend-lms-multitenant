#!/usr/bin/env node
/**
 * Merge validator for the integration mission — Lead-owned, read-only.
 *
 * Catches the failure mode that file ownership alone does not prevent:
 * two teams registering the same screen or action. Also flags a team module
 * that imports the demo fixtures (which would leak mock data into live).
 *
 * Usage: node tools/guard-integration.mjs
 * Exit 0 = clean, 1 = collision or leak found.
 */
import { readdir, readFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const modulesDir = join(root, "frontend/lib/api/live/modules");
const violations = [];

let files = [];
try {
  files = (await readdir(modulesDir)).filter(
    (name) => name.endsWith(".ts") && !name.endsWith(".test.ts") && !name.endsWith(".client.ts"),
  );
} catch {
  console.log("integration guard: OK — no domain modules yet");
  process.exit(0);
}

const screenOwners = new Map();
const actionOwners = new Map();

for (const file of files) {
  const content = await readFile(join(modulesDir, file), "utf8");

  // A live module must never reach the demo fixtures.
  if (/from\s+["']@\/mocks\//.test(content) || /from\s+["']\.\.\/\.\.\/\.\.\/mocks/.test(content)) {
    violations.push(`${file}: imports demo fixtures — live adapters must never reach mocks/`);
  }
  if (/\bruntime\.demo\b/.test(content)) {
    violations.push(`${file}: references runtime.demo — live adapters must not depend on the demo runtime`);
  }

  const loadersStart = content.indexOf("export const loaders");
  if (loadersStart !== -1) {
    const body = content.slice(loadersStart);
    for (const match of body.matchAll(/^ {2}"([A-Z]{2}-\d{2})":/gm)) {
      const screen = match[1];
      const owner = screenOwners.get(screen);
      if (owner) violations.push(`screen ${screen} registered twice: ${owner} and ${file}`);
      else screenOwners.set(screen, file);
    }
  }

  const actionsStart = content.indexOf("export const actions");
  if (actionsStart !== -1) {
    const body = content.slice(actionsStart);
    for (const match of body.matchAll(/^ {2}([a-zA-Z]+):/gm)) {
      const action = match[1];
      const owner = actionOwners.get(action);
      if (owner) violations.push(`action ${action} registered twice: ${owner} and ${file}`);
      else actionOwners.set(action, file);
    }
  }
}

if (violations.length > 0) {
  console.log(`integration guard: FAIL — ${violations.length} violation(s)`);
  for (const violation of violations) console.log(`  ${violation}`);
  process.exit(1);
}

console.log(
  `integration guard: OK — ${files.length} module(s), ${screenOwners.size} screen(s), ${actionOwners.size} action(s), no duplicates, no mock leakage`,
);
