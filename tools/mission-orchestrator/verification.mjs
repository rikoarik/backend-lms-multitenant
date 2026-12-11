import { readFileSync, realpathSync } from "node:fs";
import { isAbsolute, relative, resolve, sep } from "node:path";
import { pathToFileURL } from "node:url";

const criteriaPath = "docs/backend/be00-criteria.json";
const evidencePath = "docs/backend/evidence/BE00";
const development = ["BE00-01", "BE00-02", "BE00-03", "BE00-04"];
const release = ["BE00-R01", "BE00-R02", "BE00-R03", "BE00-R04", "BE00-R05", "BE00-R06"];
const lineage = release[0];
const ownerDecision = "dev-reconciliation.md";
const openStatuses = new Set(["IN_PROGRESS", "NOT_RUN", "BLOCKED", "FAIL"]);

export function be00Scope(prompt) {
  const firstLine = prompt?.trim().split(/\r?\n/, 1)[0];
  return /^\[BE00:(development|release)\](?:\s|$)/.exec(firstLine)?.[1];
}

function loadCriteria(directory) {
  const criteria = JSON.parse(readFileSync(resolve(directory, criteriaPath), "utf8"));
  if (!criteria || criteria.version !== 1 || !Array.isArray(criteria.checks)) {
    throw new Error("expected version 1 and a checks array");
  }
  const byID = new Map();
  for (const check of criteria.checks) {
    if (!check || ![...development, ...release].includes(check.id) || byID.has(check.id)) {
      throw new Error(`unknown or duplicate check: ${check?.id}`);
    }
    byID.set(check.id, check);
  }
  return byID;
}

function isRecordText(value) {
  return typeof value === "string" && value.trim().length > 0;
}

function readEvidence(directory, filename) {
  if (typeof filename !== "string" || !/^[a-z0-9][a-z0-9.-]*\.md$/i.test(filename)) {
    throw new Error("a BE00 Markdown evidence filename is required");
  }
  const root = resolve(directory, evidencePath);
  const path = realpathSync(resolve(root, filename));
  const local = relative(realpathSync(root), path);
  if (!local || local === ".." || local.startsWith(`..${sep}`) || isAbsolute(local)) {
    throw new Error("evidence must be within the BE00 evidence directory");
  }
  const text = readFileSync(path, "utf8");
  if (!text.trim()) throw new Error(`${filename} is empty`);
  return text;
}

function checkEvidence(directory, check) {
  const text = readEvidence(directory, check.evidence);
  // The inventory is a historical record, not an execution or approval report.
  if (check.id === "BE00-01" && check.evidence === "inventory.md") return;
  if (!text.split(/\r?\n/).includes(`Verification: ${check.id} PASS`)) {
    throw new Error(`evidence must explicitly record Verification: ${check.id} PASS`);
  }
  if (check.id === "BE00-04" || check.id === "BE00-R06") {
    const reviewers = check.reviewers;
    if (!isRecordText(check.implementer) || !Array.isArray(reviewers) ||
        reviewers.length < (check.id === "BE00-R06" ? 2 : 1) || !reviewers.every(isRecordText)) {
      throw new Error("independent reviewer and implementer names are required");
    }
    const names = [check.implementer, ...reviewers].map(name => name.trim().toLowerCase());
    if (new Set(names).size !== names.length) throw new Error("reviewers must be distinct from the implementer");
  }
}

function evaluate(directory, id, check) {
  if (!check) return { id, status: "MISSING", detail: "required check is missing" };
  if (check.status === "PASS") {
    checkEvidence(directory, check);
    return { id, status: "PASS" };
  }
  if (check.status === "ACCEPTED_BLOCKER" && id === lineage && check.evidence === ownerDecision) {
    readEvidence(directory, ownerDecision);
    if (!isRecordText(check.detail)) throw new Error("accepted blocker needs a dependency and next action");
    return { id, status: check.status, detail: check.detail };
  }
  if (!openStatuses.has(check.status) || !isRecordText(check.detail)) {
    throw new Error("invalid status or missing blocker/test detail");
  }
  return { id, status: check.status, detail: check.detail };
}

function evaluateAll(directory) {
  const byID = loadCriteria(directory);
  return [...development, ...release].map(id => {
    try {
      return evaluate(directory, id, byID.get(id));
    } catch (error) {
      return { id, status: "INVALID", detail: error.message };
    }
  });
}

export function verifyBE00(directory, scope) {
  if (scope !== "development" && scope !== "release") throw new Error("Unknown BE00 verification scope");
  let checks;
  try {
    checks = evaluateAll(directory);
  } catch (error) {
    checks = [{ id: "criteria", status: "INVALID", detail: `${criteriaPath}: ${error.message}` }];
  }
  const releaseOpen = checks.filter(check => !development.includes(check.id) && check.status !== "PASS");
  const accepted = checks.filter(check => check.status === "ACCEPTED_BLOCKER");
  const blocking = checks.filter(check => {
    if (check.status === "PASS") return false;
    if (scope === "release" || development.includes(check.id)) return true;
    // Missing or malformed release tracking is an error, not permission to drop a gate.
    if (["MISSING", "INVALID"].includes(check.status)) return true;
    return check.id === lineage && check.status !== "ACCEPTED_BLOCKER";
  });
  const describe = ({ id, status, detail }) => `${id} ${status}${detail ? `: ${detail}` : ""}`;
  const summary = `BE00 ${scope}: ${blocking.length ? "INCOMPLETE" : "VERIFIED"}; ` +
    `BE00 release evidence: ${releaseOpen.length ? `BLOCKED (${releaseOpen.map(check => check.id).join(", ")})` :
      "recorded, subject to G0–G5"}`;
  return {
    passed: blocking.length === 0,
    summary,
    errors: blocking.map(describe),
    notes: [
      ...(scope === "development" ? accepted.map(check => `Non-blocking for development: ${describe(check)}`) : []),
      "BE00 verification never authorizes deployment or grants G0–G5 approval.",
    ],
    checks,
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  const [scope, ...rest] = process.argv.slice(2);
  if (!rest.length && ["development", "release"].includes(scope)) {
    const result = verifyBE00(process.cwd(), scope);
    console.log([result.summary, ...result.errors, ...result.notes].join("\n"));
    process.exitCode = result.passed ? 0 : 1;
  } else {
    console.error("Usage: node tools/mission-orchestrator/verification.mjs development|release");
    process.exitCode = 2;
  }
}
