#!/usr/bin/env node
// Backend guards — WP00-WP01 provisional: import boundaries, no BFF, no handler direct sql, config.
import { readdir, readFile } from "node:fs/promises";
import { join, dirname, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const violations = [];

async function walk(dir) {
  let out = [];
  try {
    const entries = await readdir(dir, { withFileTypes: true });
    for (const e of entries) {
      // Build output never counts as authored source. Match any `.next*` directory so a
      // custom NEXT_DIST_DIR (`.next-final2`, `.next-live`, …) cannot trip the guard.
      if (e.name.startsWith(".next")) continue;
      if (["node_modules", "test-results", "playwright-report", "dist"].includes(e.name)) continue;
      const full = join(dir, e.name);
      if (e.isDirectory()) out.push(...(await walk(full)));
      else out.push(full);
    }
  } catch {}
  return out;
}

const sharedInfraAllow = ["backend/internal/shared/db/", "backend/internal/shared/httpapi/"];
const internalFiles = await walk(join(root, "backend/internal"));
if (!internalFiles.some((file) => file.endsWith(".go"))) {
  violations.push("backend/internal: no Go sources found");
}
for (const f of internalFiles) {
  if (!/\.(go)$/.test(f)) continue;
  const content = await readFile(f, "utf8");
  const rel = relative(root, f);
  const isSharedInfra = sharedInfraAllow.some((p) => rel.includes(p));
  if (isSharedInfra) continue;

  // 1) Domain must not import transport / chi / http framework / DB driver / provider SDK
  if (rel.includes("/domain/")) {
    if (/github\.com\/go-chi\/chi|\b"net\/http"\b|pgx\/|openai|stripe|aws-sdk/.test(content)) {
      violations.push(`${rel}: domain must not import http framework / DB driver / provider SDK`);
    }
    // domain must not transitively import via local transport packages
    if (/internal\/.*\/transport\/http/.test(content)) {
      violations.push(`${rel}: domain must not import transport/http`);
    }
  }

  // 2) Handler layer must not import sql/pgx/pglow directly — only via internal/shared/db ports
  if (rel.includes("/transport/http/")) {
    if (/\bpgx\b|\b"database\/sql"\b|\bsql\.DB\b|\bpgxpool\b/.test(content)) {
      violations.push(`${rel}: handler must not import sql/pgx directly — use internal/shared/db ports`);
    }
  }

  // 3) Domain must never import chi directly (already; also enforce no pgx in domain)
  if (rel.includes("/domain/") && /pgx|chi\.Mux|http\.Handle/.test(content)) {
    // secondary heuristic — skip noisy if already caught
    if (!violations.some((v) => v.startsWith(rel) && v.includes("domain"))) {
      violations.push(`${rel}: domain must not import chi/pgx/http handler`);
    }
  }

  // 4) Application layer should not import net/http transport, only shared/httpapi is the adapter root
  if (rel.includes("/application/") && /"net\/http"/.test(content)) {
    violations.push(`${rel}: application must not import net/http — use ports via transport adapter`);
  }
}

// Frontend — no BFF, no DB/ORM
const webFiles = await walk(join(root, "frontend"));
if (!webFiles.some((file) => file.endsWith(".tsx"))) {
  violations.push("frontend: no TSX sources found");
}
for (const f of webFiles) {
  if (!/\.(ts|tsx|js|mjs)$/.test(f)) continue;
  const content = await readFile(f, "utf8");
  const rel = relative(root, f);
  if (/\b(?:pg|@prisma|prisma|typeorm)\b/.test(content) && !rel.includes("e2e") && !rel.includes(".test.")) {
    violations.push(`${rel}: web must not import DB/ORM`);
  }
  if (rel.startsWith("frontend/app/") && /route\.(ts|js)$/.test(rel)) {
    violations.push(`${rel}: route handlers not permitted (no BFF)`);
  }
}

// Config hygiene
const envExamplePath = join(root, ".env.example");
try {
  const envExample = await readFile(envExamplePath, "utf8");
  if (/sk_live|ghp_|AKIA|BEGIN PRIVATE|password\s*=\s*[^$]/i.test(envExample)) {
    violations.push(`.env.example appears to contain real secrets`);
  }
} catch {}

// OpenAPI skeleton hygiene: provisional paths must carry x-provisional
const openapiPath = join(root, "shared/contracts/openapi/v1.yaml");
try {
  const openapi = await readFile(openapiPath, "utf8");
  // naive check — for each operation under paths that is not healthz/openapi, ensure x-provisional
  const lines = openapi.split("\n");
  let currentOp = null;
  let insideProvisionalBlock = false;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (/^\s{2}\/[^:]+:/.test(line)) {
      currentOp = line.trim().replace(":", "");
      insideProvisionalBlock = false;
    }
    if (/(get|post|put|patch|delete):\s*$/.test(line.trim())) {
      insideProvisionalBlock = false;
    }
    if (/x-provisional:\s*true/.test(line)) {
      insideProvisionalBlock = true;
    }
    // heuristic end-of-op: next operation or next top path — handled loosely
    // Do full check below by counting ops vs provisional markers
  }
  const opCount = (openapi.match(/^\s{4}(get|post|put|patch|delete):/gm) || []).length;
  const provCount = (openapi.match(/x-provisional:\s*true/g) || []).length;
  // healthz + openapi.yaml are exempt — expect at least opCount-2 provisional markers
  if (opCount > 2 && provCount < opCount - 2) {
    violations.push(`shared/contracts/openapi/v1.yaml: expected x-provisional on all WP01 paths (ops=${opCount}, provisional=${provCount})`);
  }
} catch {
  violations.push("shared/contracts/openapi/v1.yaml: unable to read the API contract");
}

if (violations.length) {
  console.error(`backend guard: FAIL — ${violations.length} violation(s)`);
  for (const v of violations) console.error(`  ${v}`);
  process.exit(1);
}
console.log("backend guard: OK — import boundaries, handler no direct sql, domain no chi/pgx, x-provisional, config lint");
