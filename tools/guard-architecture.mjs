#!/usr/bin/env node
/**
 * Architecture guard: no BFF, no server business routes, no fixture leakage into features,
 * no cross-feature internals, no backend/provider SDKs, thin route files.
 */
import { readdir, readFile, stat } from "node:fs/promises";
import { dirname, extname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const web = join(root, "apps/web");
const violations = [];

async function walk(directory) {
  let entries;
  try {
    entries = await readdir(directory, { withFileTypes: true });
  } catch {
    return [];
  }
  const files = [];
  for (const entry of entries) {
    if (["node_modules", ".next", "test-results", "playwright-report"].includes(entry.name)) continue;
    const full = join(directory, entry.name);
    if (entry.isDirectory()) files.push(...(await walk(full)));
    else files.push(full);
  }
  return files;
}

const routeFiles = (await walk(join(web, "app"))).filter((file) =>
  /(?:^|\/)(?:route|default)\.(?:ts|tsx|js|mjs)$/.test(file),
);
for (const file of routeFiles) {
  violations.push(`${relative(root, file)}: route handlers are not permitted (no BFF/business API)`);
}

const files = await walk(web);

for (const file of files) {
  const ext = extname(file);
  if (![".ts", ".tsx", ".mjs"].includes(ext)) continue;
  const rel = relative(root, file).replaceAll("\\", "/");
  const content = await readFile(file, "utf8");

  if (content.includes('"use server"') || content.includes("'use server'")) {
    violations.push(`${rel}: Server Actions are not permitted for business logic`);
  }
  if (/from\s+["']next\/server["']/.test(content)) {
    violations.push(`${rel}: next/server import is not permitted`);
  }
  if (/\b(?:prisma|@prisma\/client|typeorm|sequelize|mongoose|pg|mysql2|better-sqlite3)\b/.test(content)) {
    violations.push(`${rel}: database access is out of scope`);
  }
  if (/from\s+["'](?:stripe|@stripe|openai|@anthropic-ai|livekit-server-sdk|@aws-sdk)/.test(content)) {
    violations.push(`${rel}: provider SDK import is out of scope`);
  }
  if (/dangerouslySetInnerHTML/.test(content)) {
    violations.push(`${rel}: dangerouslySetInnerHTML is not permitted`);
  }

  const importsMocks = /from\s+["'](?:@\/mocks|\.\.?\/.*mocks)\//.test(content) || /from\s+["']@\/mocks["']/.test(content);
  const mockAllowed =
    rel.startsWith("apps/web/mocks/") ||
    rel.includes("runtime.demo.ts") ||
    rel.endsWith(".test.ts") ||
    rel.endsWith(".test.tsx") ||
    rel.startsWith("apps/web/e2e/");
  if (importsMocks && !mockAllowed) {
    violations.push(`${rel}: fixtures/mocks may only be imported by the demo runtime or tests`);
  }

  const featureMatch = rel.match(/^apps\/web\/features\/([^/]+)\/(.*)$/);
  if (featureMatch) {
    const owner = featureMatch[1];
    const importPattern = /from\s+["']@\/features\/([^/"']+)/g;
    let match;
    while ((match = importPattern.exec(content)) !== null) {
      if (match[1] !== owner) {
        violations.push(`${rel}: feature "${owner}" imports internals of feature "${match[1]}" — use public/shared contracts`);
      }
    }
  }

  if (rel.startsWith("apps/web/features/") || rel.startsWith("apps/web/components/") || rel.startsWith("apps/web/app/")) {
    if (/from\s+["'][^"']*lib\/api\/runtime(?:\.demo|\.live)?["']/.test(content)) {
      violations.push(`${rel}: runtime must be wired only through lib/api/context`);
    }
  }

  if (rel.startsWith("apps/web/app/") && rel.endsWith("page.tsx") && !rel.endsWith("layout.tsx")) {
    const lines = content.split("\n").length;
    const info = await stat(file);
    if (lines > 70 || info.size > 4096) {
      violations.push(`${rel}: route file is not thin (${lines} lines) — move composition into features/`);
    }
  }
}

if (violations.length > 0) {
  console.error(`architecture guard: FAIL — ${violations.length} violation(s)`);
  for (const violation of violations) console.error(`  ${violation}`);
  process.exit(1);
}
console.log("architecture guard: OK — no BFF, fixture leakage, cross-feature imports or DB/provider code");
