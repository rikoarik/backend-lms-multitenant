#!/usr/bin/env node
/**
 * Baseline integrity gate. Baseline specification files are read-only for this mission.
 * Usage: node tools/check-baseline.mjs [--write]
 */
import { createHash } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const files = [
  "PRD.md",
  "DESIGN.md",
  "app-flow.md",
  "testing-guide.md",
  "implementation-plan.md",
  "AGENTS.md",
  "ORCHESTRATION.md",
  "FRONTEND-PLAN.md",
];
const ledger = join(root, "docs/frontend/baseline.sha256");
const write = process.argv.includes("--write");

const lines = [];
for (const file of files) {
  const content = await readFile(join(root, file));
  lines.push(`${createHash("sha256").update(content).digest("hex")}  ${file}`);
}

if (write) {
  await writeFile(ledger, `${lines.join("\n")}\n`, "utf8");
  console.log(`baseline: wrote ${lines.length} hashes to docs/frontend/baseline.sha256`);
  process.exit(0);
}

const expected = (await readFile(ledger, "utf8")).trim().split("\n");
const actual = lines;
const failures = actual.filter((line, index) => line !== expected[index]);
if (failures.length > 0 || expected.length !== actual.length) {
  console.error("baseline: FAIL — baseline specification files changed:");
  for (const failure of failures) console.error(`  ${failure}`);
  process.exit(1);
}
console.log(`baseline: OK — ${files.length} specifications unchanged`);
