import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), "guard-line-length-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  for (const dir of ["backend", "frontend", "shared", "tools"]) mkdirSync(join(root, dir));

  const script = join(root, "tools/guard-line-length.mjs");
  const baseline = join(root, "tools/line-length-baseline.json");
  const source = join(root, "frontend/example.ts");
  copyFileSync(new URL("./guard-line-length.mjs", import.meta.url), script);

  function run(...args) {
    const result = spawnSync(process.execPath, [script, ...args], { encoding: "utf8" });
    if (result.error) throw result.error;
    return result;
  }
  function recordBaseline() {
    const inventory = run("--inventory");
    assert.equal(inventory.status, 0, inventory.stderr);
    writeFileSync(baseline, inventory.stdout);
  }
  return { run, recordBaseline, baseline, source };
}

const legacyLine = `// ${"x".repeat(118)}`;

test("accepts 120 columns and rejects 121 after expanding tabs", (t) => {
  const { run, recordBaseline, source } = fixture(t);
  const atLimit = `\t// ${"x".repeat(113)}`;
  writeFileSync(source, `${atLimit}\n`);
  recordBaseline();
  assert.equal(run().status, 0);

  writeFileSync(source, `${atLimit}x\n`);
  const result = run();
  assert.equal(result.status, 1);
  assert.match(result.stderr, /frontend\/example\.ts:1: 121 columns \(max 120\)/);
});

 test("allows unchanged lines to move but rejects a copy or replacement", (t) => {
  const { run, recordBaseline, source } = fixture(t);
  writeFileSync(source, `${legacyLine}\n`);
  recordBaseline();

  writeFileSync(source, `\n${legacyLine}\n`);
  assert.equal(run().status, 0);
  writeFileSync(source, `${legacyLine}\n${legacyLine}\n`);
  assert.match(run().stderr, /frontend\/example\.ts:2: 121 columns/);
  writeFileSync(source, `${legacyLine.replace("x", "y")}\n`);
  assert.match(run().stderr, /frontend\/example\.ts:1: 121 columns/);
});

 test("prunes resolved entries without allowing new violations", (t) => {
  const { run, recordBaseline, baseline, source } = fixture(t);
  writeFileSync(source, `${legacyLine}\n`);
  recordBaseline();
  const originalBaseline = readFileSync(baseline, "utf8");
  writeFileSync(source, `${legacyLine}x\n`);
  assert.equal(run("--prune").status, 1);
  assert.equal(readFileSync(baseline, "utf8"), originalBaseline);

  writeFileSync(source, "// resolved\n");
  assert.equal(run().status, 1);
  assert.match(run().stderr, /1 resolved entries/);
  assert.equal(run("--prune").status, 0);
  assert.deepEqual(JSON.parse(readFileSync(baseline, "utf8")).files, {});
  assert.equal(run().status, 0);
});
