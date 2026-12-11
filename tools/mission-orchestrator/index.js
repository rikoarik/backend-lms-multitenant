import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
import { be00Scope } from "./verification.mjs";

const verifiedBundle = "83b1fd6e3f0a97a868d3646539cf8c02c953e302c80fb91041ae99c97598d299";
const scopeInstruction = "For [BE00:development] or [BE00:release], use docs/backend/mission.md and the " +
  "matching BE00 verifier scope instead of the repository-wide TODO/checklist counts. Never treat " +
  "accepted dependencies as passed or a completed mission as deployment approval.";

function replaceOnce(source, original, replacement) {
  const offset = source.indexOf(original);
  if (offset < 0 || source.indexOf(original, offset + original.length) >= 0) {
    throw new Error(`Unexpected orchestrator bundle: ${original}`);
  }
  return source.slice(0, offset) + replacement + source.slice(offset + original.length);
}

export function scopedBundle(source, verifierURL, zodURL) {
  const digest = createHash("sha256").update(source).digest("hex");
  if (digest !== verifiedBundle) throw new Error("Unreviewed opencode-orchestrator bundle; expected 2.0.21");

  // Both the idle check and the last check before continuation call this function.
  source = replaceOnce(source, "function verifyMissionCompletion(directory) {", `
function verifyMissionCompletion(directory) {
  const state = readLoopState(directory);
  const scope = state?.active && be00Scope(state.prompt);
  if (scope) {
    const result = verifyBE00(directory, scope);
    return { ...createVerificationResult(), ...result, todoIncomplete: result.errors.length };
  }`);
  source = replaceOnce(source, "function buildVerificationSummary(result) {", `
function buildVerificationSummary(result) {
  if (result.summary) return [result.summary, ...result.errors, ...result.notes].join("\\n");`);
  source = replaceOnce(source, "async function handleMissionComplete(directory, loopState) {", `
async function handleMissionComplete(directory, loopState) {
  const scope = be00Scope(loopState.prompt);
  const summary = scope ? 'BE00 ' + scope + ' evidence verified; no deployment or G0–G5 approval' :
    'Mission verification passed';`);
  source = replaceOnce(
    source,
    'lastVerificationSummary: "Mission verification passed"',
    "lastVerificationSummary: summary",
  );
  source = replaceOnce(source, 'summary: "Mission verification passed"', "summary");
  source = replaceOnce(source, "`All tasks verified after ${loopState.iteration} iteration(s)`", `
      be00Scope(loopState.prompt) ? 'BE00 ' + be00Scope(loopState.prompt) + ' scope verified; no release approval' :
        \`All tasks verified after \${loopState.iteration} iteration(s)\``);
  const directives = [
    "If .opencode/verification-checklist.md exists, every item must pass.",
    "If a verification checklist exists, every item must pass. Report blockers and unperformed checks honestly.",
    "If a verification checklist exists, every item must pass. Missing evidence is not success.",
    "An empty file is not proof, and running delegated work is not done.",
  ];
  for (const directive of directives) source = replaceOnce(source, directive, `${directive} ${scopeInstruction}`);

  const imports = `import { verifyBE00, be00Scope } from ${JSON.stringify(verifierURL)};\n`;
  return imports + source.replaceAll('from "zod"', `from ${JSON.stringify(zodURL)}`);
}

function loadOrchestrator() {
  const require = createRequire(import.meta.url);
  const entry = require.resolve("opencode-orchestrator");
  const zod = createRequire(entry).resolve("zod");
  const source = scopedBundle(
    readFileSync(entry, "utf8"),
    new URL("./verification.mjs", import.meta.url).href,
    pathToFileURL(zod).href,
  );
  return import(`data:text/javascript;base64,${Buffer.from(source).toString("base64")}`);
}

export default {
  id: "dexotic-mission-orchestrator",
  async setup(context) {
    // Keep a single upstream runtime, including its mission state, guards and tool registrations.
    const { default: orchestrator } = await loadOrchestrator();
    return orchestrator.setup(context);
  },
};
