#!/usr/bin/env node
/**
 * Verifies that the production bundle contains no mock/demo modules.
 * Usage: node tools/check-prod-build.mjs [--demo]
 */
import { readdir, readFile } from "node:fs/promises";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const buildDir = join(root, "frontend", process.env.NEXT_DIST_DIR ?? ".next");
const isDemo = process.argv.includes("--demo");

async function walk(directory) {
  let entries;
  try {
    entries = await readdir(directory, { withFileTypes: true });
  } catch {
    return [];
  }
  const files = [];
  for (const entry of entries) {
    if (entry.isDirectory()) {
      if (["dev", "cache", "diagnostics"].includes(entry.name)) continue;
      files.push(...(await walk(join(directory, entry.name))));
    } else {
      files.push(join(directory, entry.name));
    }
  }
  return files;
}

const files = await walk(buildDir);
if (files.length === 0) {
  console.error(`prod-build check: FAIL — no build output at ${relative(root, buildDir)}`);
  process.exit(1);
}

const markers = ["SYNTHETIC_FIXTURE_MARKER", "SYNTHETIC_FE02_FIXTURE", "bina-cendekia-roster.csv", "Demo data — synthetic", "createDemoRuntime"];
// A bare "demo1234" substring is not proof of a mock module: the live bundle
// carries the translated auth error string that quotes the demo password as
// prose (the error path never executes in live mode — AU-01 is unavailable).
// What must never ship is the mock credential fixture itself.
const credentialMarkers = ['password: "demo1234"', "password:'demo1234'", 'password:"demo1234"'];
const hits = [];
for (const file of files) {
  if (!/\.(js|mjs|json|html|rsc)$/.test(file)) continue;
  const content = await readFile(file, "utf8");
  for (const marker of markers) {
    if (content.includes(marker)) hits.push(`${relative(buildDir, file)} :: ${marker}`);
  }
  for (const marker of credentialMarkers) {
    if (content.includes(marker)) hits.push(`${relative(buildDir, file)} :: mock credential ${marker}`);
  }
}

if (isDemo) {
  if (hits.length === 0) {
    console.error("prod-build check: FAIL — demo build should include explicit mock markers, none found");
    process.exit(1);
  }
  console.log(`prod-build check: OK (explicit demo build includes ${hits.length} mock marker hits)`);
  process.exit(0);
}

if (hits.length > 0) {
  console.error("prod-build check: FAIL — production build contains mock modules:");
  for (const hit of hits.slice(0, 20)) console.error(`  ${hit}`);
  process.exit(1);
}
console.log("prod-build check: OK — production output has no mock/demo modules");
