#!/usr/bin/env node
/**
 * Integration coverage report — Lead-owned, read-only.
 *
 * Measures the real backend→frontend gap instead of trusting prose:
 *  - screens: view-model families vs. families with a live loader
 *  - actions: ActionPort methods vs. methods still throwing `unavailable`
 *  - contract: OpenAPI operations vs. operations referenced by any web call file
 *
 * A screen counts as wired if it appears either in the legacy inline chain in
 * `runtime.live.ts` or as a key in a per-team module under `live/modules`.
 * This is a coverage signal, not a proof of correctness: only a passing test
 * makes a screen LIVE_VERIFIED.
 *
 * Usage: node tools/report-integration.mjs [--json]
 */
import { readdir, readFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const web = join(root, "frontend");
const apiDir = join(web, "lib/api");
const modulesDir = join(apiDir, "live/modules");

const asJson = process.argv.includes("--json");

const ports = await readFile(join(apiDir, "ports.ts"), "utf8");
const liveRoot = await readFile(join(apiDir, "runtime.live.ts"), "utf8");
const types = await readFile(join(apiDir, "types.ts"), "utf8");
const contract = await readFile(join(root, "shared/contracts/openapi/v1.yaml"), "utf8");

// --- screens ---------------------------------------------------------------
const payloadBlock = ports.slice(
  ports.indexOf("export interface ScreenPayloads"),
  ports.indexOf("export type ScreenId"),
);
const screens = [...payloadBlock.matchAll(/"([A-Z]{2}-\d{2})":\s*(\w+);/g)].map((m) => ({
  id: m[1],
  type: m[2],
}));

const wired = new Set([...liveRoot.matchAll(/screen === "([A-Z]{2}-\d{2})"/g)].map((m) => m[1]));

let moduleFiles = [];
try {
  moduleFiles = (await readdir(modulesDir)).filter(
    (name) => name.endsWith(".ts") && !name.endsWith(".test.ts") && !name.endsWith(".client.ts"),
  );
} catch {
  moduleFiles = [];
}

const perModule = {};
for (const file of moduleFiles) {
  const content = await readFile(join(modulesDir, file), "utf8");
  const ids = [...content.matchAll(/"([A-Z]{2}-\d{2})":/g)].map((m) => m[1]);
  for (const id of ids) wired.add(id);
  perModule[file.replace(/\.ts$/, "")] = [...new Set(ids)];
}

const screenRows = screens.map((screen) => ({
  ...screen,
  wired: wired.has(screen.id),
  module: Object.keys(perModule).find((name) => perModule[name].includes(screen.id)) ?? "runtime.live.ts",
}));

// --- actions --------------------------------------------------------------
const actionBlock = ports.slice(
  ports.indexOf("export interface ActionPort"),
  ports.indexOf("export interface AppPorts"),
);
const actions = [...actionBlock.matchAll(/^ {2}([a-zA-Z]+)\(/gm)].map((m) => m[1]);

const stubbed = new Set([...liveRoot.matchAll(/unavailable\("actions\.([a-zA-Z]+)"/g)].map((m) => m[1]));
for (const file of moduleFiles) {
  const content = await readFile(join(modulesDir, file), "utf8");
  // An action implemented in a module is a key in its `actions` object; the
  // root still lists the stub, and the registry spread overrides it.
  const actionsStart = content.indexOf("export const actions");
  if (actionsStart === -1) continue;
  const body = content.slice(actionsStart);
  for (const m of body.matchAll(/^ {2}([a-zA-Z]+):/gm)) stubbed.delete(m[1]);
}

const actionRows = actions.map((name) => ({ name, live: !stubbed.has(name) }));

// --- contract operations vs. web calls ------------------------------------
const ops = [];
{
  let currentPath = null;
  for (const line of contract.split("\n")) {
    const pathMatch = line.match(/^ {2}(\/[^\s:]+):\s*$/);
    if (pathMatch) {
      currentPath = pathMatch[1];
      continue;
    }
    const methodMatch = line.match(/^ {4}(get|post|put|patch|delete):\s*$/);
    if (currentPath && methodMatch) ops.push({ path: currentPath, method: methodMatch[1] });
  }
}

const callFiles = [join(apiDir, "live/client.ts")];
try {
  for (const name of await readdir(modulesDir)) {
    if (name.endsWith(".client.ts")) callFiles.push(join(modulesDir, name));
  }
} catch {
  /* no modules yet */
}

const normalise = (raw) =>
  raw
    .replace(/\$\{encodeURIComponent\(([^)]+)\)\}/g, "{$1}")
    .replace(/\$\{[^}]+\}/g, "{param}")
    .replace(/\/?\?.*$/, "")
    .replace(/\$\{.*$/, "")
    .replace(/\{slug\}/, "{tenantSlug}")
    .replace(/\{classId\}/, "{classId}");

/**
 * Module client files build paths through a local helper, e.g.
 * `const base = (slug) => \`/tenants/${...}/school\`` then `` `${base(slug)}/academic` ``.
 * Resolve those helpers so coverage reflects real reach, not regex luck.
 */
function collectClientPaths(content) {
  const prefixes = new Map();
  for (const match of content.matchAll(/const\s+(\w+)\s*=\s*\([^)]*\)\s*=>\s*[`"](\/[^`"]+)[`"]/g)) {
    prefixes.set(match[1], match[2]);
  }

  const resolved = new Set();
  const add = (raw) => {
    let value = String(raw);
    // Expand `${helper(...)}` using the helper's own path prefix.
    value = value.replace(/\$\{(\w+)\([^)]*\)\}/g, (whole, name) => prefixes.get(name) ?? whole);
    // A bare `${query}` / `${x}` interpolation is a query-string tail, not a
    // path segment — drop it so the path shape still matches the contract.
    value = value.replace(/\$\{\w+\}/g, "");
    for (const candidate of [value, normalise(value)]) {
      if (candidate.startsWith("/")) resolved.add(candidate);
    }
  };

  for (const match of content.matchAll(/[`"](\/(?:tenants|platform|auth|account|storefronts|media|certificates|healthz|openapi)[^`"]*)[`"]/g)) {
    add(match[1]);
  }
  for (const match of content.matchAll(/[`"](\$\{\w+\([^)]*\)\}[^`"]*)[`"]/g)) {
    add(match[1]);
  }
  // Also expand the helper declarations themselves (they describe real prefixes).
  for (const prefix of prefixes.values()) add(prefix);
  return resolved;
}

const calledPaths = new Set();
for (const file of callFiles) {
  const content = await readFile(file, "utf8");
  for (const found of collectClientPaths(content)) {
    calledPaths.add(found);
    const normalised = normalise(found);
    if (normalised) calledPaths.add(normalised);
  }
}

const opCovered = (op) => {
  const shape = op.path.replace("{tenantSlug}", "{tenantSlug}");
  if (calledPaths.has(shape)) return true;
  // tolerate a different placeholder name for the tenant segment
  const loose = shape.replace(/\{[^}]+\}/g, "{}");
  for (const candidate of calledPaths) {
    if (candidate.replace(/\{[^}]+\}/g, "{}") === loose) return true;
  }
  return false;
};

const opRows = ops.map((op) => ({ ...op, covered: opCovered(op) }));

// --- summary --------------------------------------------------------------
const summary = {
  screens: { total: screens.length, wired: screenRows.filter((row) => row.wired).length },
  actions: { total: actions.length, live: actionRows.filter((row) => row.live).length },
  operations: { total: opRows.length, covered: opRows.filter((row) => row.covered).length },
};

const byModule = {};
for (const row of screenRows) {
  const prefix = row.id.split("-")[0];
  byModule[prefix] ??= { total: 0, wired: 0, missing: [] };
  byModule[prefix].total += 1;
  if (row.wired) byModule[prefix].wired += 1;
  else byModule[prefix].missing.push(row.id);
}

if (asJson) {
  console.log(
    JSON.stringify(
      {
        summary,
        byModule,
        screens: screenRows,
        actions: actionRows,
        operations: opRows,
        moduleCoverage: perModule,
      },
      null,
      2,
    ),
  );
} else {
  const pct = (part, total) => (total === 0 ? "n/a" : `${Math.round((part / total) * 100)}%`);
  console.log("# Integration coverage\n");
  console.log(
    `screens   ${summary.screens.wired}/${summary.screens.total} (${pct(summary.screens.wired, summary.screens.total)})`,
  );
  console.log(
    `actions   ${summary.actions.live}/${summary.actions.total} (${pct(summary.actions.live, summary.actions.total)})`,
  );
  console.log(
    `contract  ${summary.operations.covered}/${summary.operations.total} (${pct(summary.operations.covered, summary.operations.total)})\n`,
  );
  console.log("## By module\n");
  console.log("| Module | wired | total | missing |");
  console.log("| --- | ---: | ---: | --- |");
  for (const [prefix, data] of Object.entries(byModule).sort((a, b) => a[0].localeCompare(b[0]))) {
    console.log(`| ${prefix} | ${data.wired} | ${data.total} | ${data.missing.join(", ") || "—"} |`);
  }
  const liveModules = Object.entries(perModule)
    .filter(([, ids]) => ids.length > 0)
    .map(([name, ids]) => `${name} (${ids.length})`);
  console.log(`\nModule adapters with loaders: ${liveModules.join(", ") || "none"}`);
  const stubbedActions = actionRows.filter((row) => !row.live).map((row) => row.name);
  console.log(`\nStill stubbed actions (${stubbedActions.length}): ${stubbedActions.join(", ")}`);
}
