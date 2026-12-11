#!/usr/bin/env node
import { createHash } from "node:crypto";
import { readdir, readFile, writeFile } from "node:fs/promises";
import { extname, join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const baselinePath = join(root, "tools/line-length-baseline.json");
const scanRoots = ["backend", "frontend", "shared", "tools"];
const limit = 120;
const tabWidth = 4;
const extensions = new Set([
  ".go", ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs", ".css", ".sh", ".dart",
]);
const excludedDirs = new Set(["node_modules", "dist", "out", "coverage", "test-results", "playwright-report"]);
const excludedPaths = new Set([
  "frontend/promo",
  "frontend/lib/i18n/catalog",
  "frontend/next-env.d.ts",
  "frontend/lib/api/runtime.ts",
  "frontend/components/shell/DemoBannerSlot.tsx",
]);
const generatedHeader = /^(?:\/\/ Code generated .* DO NOT EDIT\.|\/\/ @generated\b)/m;

async function* sourceFiles(directory) {
  const entries = await readdir(directory, { withFileTypes: true });
  for (const entry of entries) {
    const path = join(directory, entry.name);
    const file = relative(root, path).split(sep).join("/");
    if (excludedPaths.has(file)) continue;
    if (entry.isDirectory()) {
      if (entry.name.startsWith(".") || excludedDirs.has(entry.name)) continue;
      yield* sourceFiles(path);
    } else if (entry.isFile() && extensions.has(extname(entry.name))) {
      yield { path, file };
    }
  }
}

function columns(line) {
  let width = 0;
  for (const char of line) width += char === "\t" ? tabWidth - (width % tabWidth) : 1;
  return width;
}

async function scanSources() {
  const violations = [];
  let scanned = 0;
  for (const directory of scanRoots) {
    for await (const { path, file } of sourceFiles(join(root, directory))) {
      const lines = (await readFile(path, "utf8")).split(/\r?\n/);
      if (generatedHeader.test(lines.slice(0, 5).join("\n"))) continue;
      scanned++;
      for (const [index, line] of lines.entries()) {
        const width = columns(line);
        if (width <= limit) continue;
        const fingerprint = createHash("sha256").update(line).digest("base64url").slice(0, 22);
        violations.push({ file, line: index + 1, width, fingerprint });
      }
    }
  }
  return { violations, scanned };
}

function serialize(violations) {
  const files = Object.create(null);
  for (const { file, fingerprint } of violations) (files[file] ??= []).push(fingerprint);
  const sorted = Object.fromEntries(Object.keys(files).sort().map((file) => [file, files[file].sort()]));
  return `${JSON.stringify({ limit, tabWidth, files: sorted }, null, 2)}\n`;
}

async function checkBaseline(violations, scanned, prune) {
  const baseline = JSON.parse(await readFile(baselinePath, "utf8"));
  if (baseline.limit !== limit || baseline.tabWidth !== tabWidth) {
    throw new Error("Line-length baseline uses different column settings.");
  }
  const allowed = new Map();
  let recorded = 0;
  for (const [file, fingerprints] of Object.entries(baseline.files)) {
    const counts = new Map();
    for (const fingerprint of fingerprints) {
      counts.set(fingerprint, (counts.get(fingerprint) ?? 0) + 1);
      recorded++;
    }
    allowed.set(file, counts);
  }
  for (const { file, line, width, fingerprint } of violations) {
    const counts = allowed.get(file);
    const remaining = counts?.get(fingerprint) ?? 0;
    if (remaining > 0) {
      counts.set(fingerprint, remaining - 1);
    } else {
      console.error(`${file}:${line}: ${width} columns (max ${limit})`);
      process.exitCode = 1;
    }
  }
  if (process.exitCode) return;

  const stale = recorded - violations.length;
  if (stale > 0 && !prune) {
    console.error(`line-length: ${stale} resolved entries. Run npm run guard:lines -- --prune.`);
    process.exitCode = 1;
    return;
  }
  if (stale > 0) {
    await writeFile(baselinePath, serialize(violations));
    console.log(`line-length: pruned ${stale} resolved entries`);
  }
  console.log(`line-length: OK (${scanned} files, ${violations.length} legacy lines over ${limit})`);
}

const args = process.argv.slice(2);
if (args.length > 1 || (args.length === 1 && !["--inventory", "--prune"].includes(args[0]))) {
  console.error("Usage: node tools/guard-line-length.mjs [--prune | --inventory]");
  process.exitCode = 1;
} else {
  const { violations, scanned } = await scanSources();
  if (args[0] === "--inventory") process.stdout.write(serialize(violations));
  else await checkBaseline(violations, scanned, args[0] === "--prune");
}
