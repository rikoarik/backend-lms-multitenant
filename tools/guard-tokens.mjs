#!/usr/bin/env node
/**
 * Token guard: no raw visual values outside the canonical token package.
 * Scope: frontend/{app,components,features,lib,styles} (mocks/tests excluded).
 * Allow genuine structural exceptions through tools/token-allowlist.json only.
 */
import { readdir, readFile } from "node:fs/promises";
import { dirname, extname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));
const roots = ["frontend/app", "frontend/components", "frontend/features", "frontend/lib", "frontend/styles"];
const exts = new Set([".css", ".tsx", ".ts"]);
const allowedExtensions = new Set([".css", ".tsx", ".ts"]);

let allowlist = [];
try {
  allowlist = JSON.parse(await readFile(join(root, "tools/token-allowlist.json"), "utf8"));
} catch {
  allowlist = [];
}

async function walk(directory) {
  let entries;
  try {
    entries = await readdir(directory, { withFileTypes: true });
  } catch {
    return [];
  }
  const files = [];
  for (const entry of entries) {
    if (entry.name === "node_modules" || entry.name === ".next") continue;
    const full = join(directory, entry.name);
    if (entry.isDirectory()) files.push(...(await walk(full)));
    else if (exts.has(extname(entry.name))) files.push(full);
  }
  return files;
}

const colorPatterns = [
  /#[0-9a-fA-F]{3,8}\b/,
  /\brgba?\(/,
  /\bhsla?\(/,
  /\boklch\(/,
  /\boklab\(/,
  /\blab\(/,
  /\blch\(/,
];

const tailwindPalette =
  /\b(?:bg|text|border|ring|from|via|to|fill|stroke|shadow|outline|divide|decoration|accent|caret)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}\b/;

const inlineStyleColors =
  /(?:color|background|backgroundColor|borderColor|outlineColor|fill|stroke|fontSize|fontWeight|padding|paddingTop|paddingBottom|paddingLeft|paddingRight|margin|marginTop|marginBottom|marginLeft|marginRight|gap|rowGap|columnGap|borderRadius|boxShadow|fontFamily)\s*:\s*["'`](?!var\(--)[^"'`]*["'`]/;

const pxInCss = /(?:^|[\s:,(])(-?\d+(?:\.\d+)?)px\b/;
const cssAllowedLiteralProps = /^(?:--|flex|grid|z-index|opacity|transform|transition|animation|aspect-ratio)/;

const violations = [];

function isAllowed(relPath, line, rule) {
  return allowlist.some(
    (entry) =>
      (entry.file === relPath || relPath.startsWith(entry.file)) &&
      entry.rule === rule &&
      (!entry.contains || line.includes(entry.contains)),
  );
}

for (const base of roots) {
  for (const file of await walk(join(root, base))) {
    const relPath = relative(root, file).replaceAll("\\", "/");
    const extension = extname(file);
    if (!allowedExtensions.has(extension)) continue;
    if (/\.test\.(ts|tsx)$/.test(relPath)) continue;
    const content = await readFile(file, "utf8");
    // Block comments are prose, not declarations: replace each `/* … */` span with spaces so the
    // line numbers stay accurate and a comment mentioning a value cannot trip a rule.
    const code = content.replace(/\/\*[\s\S]*?\*\//g, (block) => block.replace(/[^\n]/g, " "));
    const lines = code.split("\n");

    lines.forEach((line, index) => {
      const at = `${relPath}:${index + 1}`;
      const inMedia = line.trimStart().startsWith("@media") || line.trimStart().startsWith("@container");
      const isComment = line.trimStart().startsWith("//") || line.trimStart().startsWith("*");

      for (const pattern of colorPatterns) {
        if (pattern.test(line) && !isAllowed(relPath, line, "raw-color")) {
          violations.push(`${at} raw color literal — use a token var (${line.trim()})`);
          break;
        }
      }

      if (extension === ".tsx" || extension === ".ts") {
        if (import.meta.url && inlineStyleColors.test(line) && !isAllowed(relPath, line, "inline-style")) {
          if (!line.includes("var(--")) {
            violations.push(`${at} inline styling literal — use CSS modules/tokens (${line.trim()})`);
          }
        }
        if (tailwindPalette.test(line) && !isAllowed(relPath, line, "tailwind-palette")) {
          violations.push(`${at} Tailwind palette utility bypasses semantic tokens (${line.trim()})`);
        }
      }

      if (extension === ".css" && !inMedia && !isComment) {
        if (pxInCss.test(line) && !cssAllowedLiteralProps.test(line.trim()) && !isAllowed(relPath, line, "css-px")) {
          violations.push(`${at} hardcoded px value — use space/size tokens (${line.trim()})`);
        }
        if (/\bfont-family\s*:/.test(line) && !line.includes("var(--font-")) {
          violations.push(`${at} literal font-family — use --font-sans/--font-mono (${line.trim()})`);
        }
        if (/\bbox-shadow\s*:/.test(line) && !line.includes("var(--shadow-") && !line.includes("none")) {
          violations.push(`${at} literal box-shadow — use --shadow-card/--shadow-overlay`);
        }
        if (/\bborder-radius\s*:/.test(line) && !line.includes("var(--radius-") && !line.includes("50%")) {
          violations.push(`${at} literal border-radius — use --radius-* (${line.trim()})`);
        }
        if (
          /\bfont-weight\s*:/.test(line) &&
          !/font-weight\s*:\s*var\(--(?:weight|text)-[a-z0-9-]+\)/.test(line)
        ) {
          violations.push(`${at} literal font-weight — use --weight-* or --text-*-weight (${line.trim()})`);
        }
        if (/\bfont-size\s*:/.test(line) && !line.includes("var(--text-") && !line.includes("inherit")) {
          violations.push(`${at} literal font-size — use --text-* (${line.trim()})`);
        }
      }
    });
  }
}

if (violations.length > 0) {
  console.error(`token guard: FAIL — ${violations.length} violation(s)`);
  for (const violation of violations.slice(0, 80)) console.error(`  ${violation}`);
  if (violations.length > 80) console.error(`  … ${violations.length - 80} more`);
  process.exit(1);
}

console.log("token guard: OK — no raw visual values outside canonical token sources");
