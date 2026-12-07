#!/usr/bin/env bash
# check-evidence.sh — verify that every sha256 recorded in manifest.json still
# matches the file on disk, and report declared paths that no longer exist.
#
# The WP16 manifest is the only machine-readable index of what was run. It had
# drifted from the tree (a modified script kept the committed hash, and the newer
# ops evidence was never indexed), so a reader could not tell which artefact a
# claim referred to. Run this after touching any evidence file.
#
# Read-only: no network, no database. Exit 1 on drift or a missing file.
set -uo pipefail

dir=$(cd "$(dirname "$0")" && pwd)
manifest="${1:-$dir/manifest.json}"

if [[ ! -f "$manifest" ]]; then
  echo "manifest not found: $manifest" >&2
  exit 2
fi
if ! command -v python3 >/dev/null 2>&1; then
  echo "python3 is required" >&2
  exit 2
fi

python3 - "$manifest" "$dir" "$(cd "$dir/../../../.." && pwd)" <<'PY'
import hashlib
import json
import os
import sys

manifest_path, here, repo = sys.argv[1], sys.argv[2], sys.argv[3]
with open(manifest_path, encoding="utf-8") as fh:
    doc = json.load(fh)

def resolve(rel):
    # Manifest paths are repo-relative; some older entries are evidence-relative.
    for root in (repo, here):
        candidate = os.path.join(root, rel)
        if os.path.isfile(candidate):
            return candidate
    return None

entries = []
stack = [("", doc)]
while stack:
    prefix, node = stack.pop()
    if isinstance(node, dict):
        if isinstance(node.get("path"), str):
            entries.append((prefix, node["path"], node.get("sha256")))
        for key, val in node.items():
            stack.append((f"{prefix}.{key}" if prefix else key, val))
    elif isinstance(node, list):
        for i, val in enumerate(node):
            stack.append((f"{prefix}[{i}]", val))

drift = missing = unpinned = ok = 0
for key, rel, expected in sorted(entries):
    full = resolve(rel)
    if full is None:
        print(f"MISSING  {key}: {rel}")
        missing += 1
        continue
    if not expected or str(expected).upper().startswith("TBD"):
        print(f"UNPINNED {key}: {rel} (sha256={expected!r})")
        unpinned += 1
        continue
    digest = hashlib.sha256()
    with open(full, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            digest.update(chunk)
    actual = digest.hexdigest()
    if actual == expected:
        print(f"OK       {key}: {rel}")
        ok += 1
    else:
        print(f"DRIFT    {key}: {rel}")
        print(f"         manifest {expected}")
        print(f"         actual   {actual}")
        drift += 1

print(f"\n{ok} ok, {drift} drift, {missing} missing, {unpinned} unpinned")
sys.exit(1 if (drift or missing) else 0)
PY
