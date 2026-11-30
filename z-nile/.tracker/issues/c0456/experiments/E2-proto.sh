#!/usr/bin/env bash
# c0456 E2: standalone prototype + mutation check against R0165/1/c0455 (which has c0455 built).
# Works only in a mktemp -d clone outside the repository and removes it on exit.
set -euo pipefail

SRC="$(git rev-parse --show-toplevel)"
C455_SHA="$(git -C "$SRC" rev-parse R0165/1/c0455)"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/c0456-e2.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

git clone --no-hardlinks --no-checkout "$SRC" "$TMP/repo" >/dev/null 2>&1
git -C "$TMP/repo" remote remove origin
git -C "$TMP/repo" checkout --detach "$C455_SHA" >/dev/null 2>&1

# Copy c0456 prep files into the clone so merge-base has c0455 + c0456 prep
mkdir -p "$TMP/repo/z-nile/.tracker/issues/c0456"
cp -R "$SRC/z-nile/.tracker/issues/c0456/." "$TMP/repo/z-nile/.tracker/issues/c0456/"
git -C "$TMP/repo" -c user.name=proto -c user.email=proto@example.invalid add -A
git -C "$TMP/repo" -c user.name=proto -c user.email=proto@example.invalid commit -m "base: c0455 + c0456 prep" >/dev/null
BASE="$(git -C "$TMP/repo" rev-parse HEAD)"
git -C "$TMP/repo" update-ref refs/remotes/origin/main "$BASE"

cd "$TMP/repo"

# Apply the 7 feature.md bullets
cat <<'EOF' >> z-nile/skills/z-design/checklists/feature.md
- **Spec–Design correspondence**: every behaviour, message shape, stream and edge case the Design states has a failing spec case, every sequestered assertion traces back to a Design sentence (with exact pinned strings quoted), and every `check.sh` label states only what its command verifies.
- **Prototype check**: run sequestered specs against a scratch prototype (for risky or intricate changes) to confirm they pass and type-check cleanly; final verification is the local full gate on the machine that merges, never GitHub Actions.
- **Captured scope**: compare the draft against `./zn capture <id>` before review and before `design: ready`; keep the captured title, Problem and Solution outcomes intact, and never narrow, defer or drop a captured outcome without a recorded `Scope decision (user, YYYY-MM-DD)` line.
- **Testable mutant reasons**: before marking a verification or mutant row `reasoned` (or claiming a behaviour is unobservable), try to observe it through public outputs, events or seeds and write a concrete, checkable reason a reviewer can test.
- **Required steps on every path**: do not bury a required step inside an optional branch or behind a shortcut (such as "approve with no findings" or a skipped merge); trigger it where every execution path passes, including early exits and blocked paths.
- **Result landing on every path**: for every mode or caller (interactive, subagent, headless/dispatched), specify where its output lands and give each path a carrier pinned by a case so no path drops its result on exit.
- **Named artifacts**: for every file, table, config or data source the Design names, write its exact schema or content (with an example), where it comes from, and what happens when it is missing.
EOF

# Apply the 4 chore.md bullets
cat <<'EOF' >> z-nile/skills/z-design/checklists/chore.md
- **Other preps**: before relying on or promising anything about another open or in-flight issue, inspect its current document and sequestered specs (`git worktree list`), quote what they say, and settle any disagreement or landing order (`depends_on`) before writing the promise.
- **Runnable instructions**: every instruction added to skills or docs must be runnable in every role and directory that reads it (main checkout, worktree, capture, subagent, reviewer); route actions a role cannot run to something that can land.
- **Confirmed overrides**: confirm an `Overrides:` list by running the affected or full suite on a prototype rather than relying on grep alone, because specs pinning rendered templates, digests or counts can fail without naming the changed string.
- **Skipped checks**: list every check the everyday test loop skips for the edited files (such as `promote-check` type-checking, stylua/selene on sequestered specs, or slow-tier sweeps) and rerun each after every edit it guards.
EOF

# Apply the 4 zz-test/SKILL.md bullets under ## Spec layout -> **Good specs**:
python3 - <<'PY'
from pathlib import Path
p = Path("z-nile/skills/zz-test/SKILL.md")
txt = p.read_text()
anchor = "- **No browsers.** `tests/run` puts recording `open` and `xdg-open` stubs first on `PATH` for the whole run (workers and nested runners included, through `PICKMAN_OPEN_GUARD`) and fails the run if any is called. Run `./zn board` with `-O`; a spec that tests opening puts its own stubs first on `PATH`. A spec that sets `PATH` for a child prepends to it, never replaces it, or the guard's stubs are lost.\n"
assert anchor in txt, "anchor missing"
added = (
    "- **Seed every enumerated case.** When code iterates a fixed set (backlog, `active/` and `done/` folders; issues and rafts; stdout and stderr), seed the fixture with at least one case of every value so skipping any branch fails the spec.\n"
    "- **Pin call-site arguments.** Unit-testing a pure function does not prove the adapter passes the right arguments; pin each argument (filter, source map, path) through the real entry point with a fixture where a wrong or empty value changes the output.\n"
    "- **Pin rules, not today's set.** Promoted specs assert membership and well-formedness rules, never equality with today's literal list of skills, projects or items; put one-time exact-set assertions in `check.sh` so ordinary future additions never turn promoted specs red.\n"
    "- **Test refusals on both sides of the bound.** Pair each refusal case with an accepted case at the largest allowed value and another accepted case that a stricter wrong rule would reject, so off-by-one and over-strict mutants both fail.\n"
)
p.write_text(txt.replace(anchor, anchor + added, 1))
PY

# Append the 20 graduated.tsv rows and delete the 20 lesson files
lune run z-nile/.tracker/issues/c0456/experiments/fold-plan.luau -- --tsv >> z-nile/skills/graduated.tsv
lune run z-nile/.tracker/issues/c0456/experiments/fold-plan.luau -- --files | while IFS= read -r f; do
  rm -f "$f"
done

echo "=== Baseline: lessons --check ==="
./zn lessons --check
echo "=== Baseline: fold-audit --lessons ==="
lune run z-nile/.tracker/issues/c0456/experiments/fold-audit.luau -- --lessons "$BASE"
echo "=== Baseline: fold-audit --diff ==="
lune run z-nile/.tracker/issues/c0456/experiments/fold-audit.luau -- --diff "$BASE"
echo "=== Baseline: graduated.spec.luau + 11 skill-doc/affected specs ==="
(cd z-nile && lune run tests/run -- \
  .tracker/issues/c0456/acceptance/graduated.spec.luau \
  tests/acceptance/c0111/skill-docs.spec.luau \
  tests/acceptance/c0114/docs.spec.luau \
  tests/acceptance/c0115/readme.spec.luau \
  tests/acceptance/c0120/docs.spec.luau \
  tests/acceptance/c0184/docs.spec.luau \
  tests/acceptance/c0185/docs.spec.luau \
  tests/acceptance/c0191/docs.spec.luau \
  tests/acceptance/c0193/docs.spec.luau \
  tests/acceptance/c0266/docs.spec.luau \
  tests/tooling/live-gate.spec.luau \
  tests/tooling/models-skills.spec.luau)

# Mutation checks (each must fail non-zero)
echo "=== Mutant M1: restore one deleted lesson file ==="
git checkout "$BASE" -- z-nile/skills/z-design/lessons/spec-design-correspondence.md
if lune run z-nile/.tracker/issues/c0456/experiments/fold-audit.luau -- --lessons "$BASE" >/dev/null 2>&1; then
  echo "SURVIVED M1 (--lessons)"; exit 1
fi
if ./zn lessons --check >/dev/null 2>&1; then
  echo "SURVIVED M1 (lessons --check)"; exit 1
fi
rm -f z-nile/skills/z-design/lessons/spec-design-correspondence.md
echo "KILLED M1"

echo "=== Mutant M2: drop last graduated.tsv row (19 instead of 20) ==="
cp z-nile/skills/graduated.tsv "$TMP/graduated.bak"
sed '$d' "$TMP/graduated.bak" > z-nile/skills/graduated.tsv
if lune run z-nile/.tracker/issues/c0456/experiments/fold-audit.luau -- --lessons "$BASE" >/dev/null 2>&1; then
  echo "SURVIVED M2 (--lessons)"; exit 1
fi
if ./zn lessons --check >/dev/null 2>&1; then
  echo "SURVIVED M2 (lessons --check)"; exit 1
fi
mv "$TMP/graduated.bak" z-nile/skills/graduated.tsv
echo "KILLED M2"

echo "=== Mutant M3: edit an existing line in chore.md ==="
cp z-nile/skills/z-design/checklists/chore.md "$TMP/chore.bak"
sed 's/No behaviour change/No behavior change/' "$TMP/chore.bak" > z-nile/skills/z-design/checklists/chore.md
if lune run z-nile/.tracker/issues/c0456/experiments/fold-audit.luau -- --diff "$BASE" >/dev/null 2>&1; then
  echo "SURVIVED M3 (--diff)"; exit 1
fi
mv "$TMP/chore.bak" z-nile/skills/z-design/checklists/chore.md
echo "KILLED M3"

echo "=== Mutant M4: drop one added bullet in zz-test/SKILL.md ==="
cp z-nile/skills/zz-test/SKILL.md "$TMP/zztest.bak"
grep -v 'Test refusals on both sides' "$TMP/zztest.bak" > z-nile/skills/zz-test/SKILL.md
if lune run z-nile/.tracker/issues/c0456/experiments/fold-audit.luau -- --diff "$BASE" >/dev/null 2>&1; then
  echo "SURVIVED M4 (--diff)"; exit 1
fi
mv "$TMP/zztest.bak" z-nile/skills/zz-test/SKILL.md
echo "KILLED M4"

echo "=== ALL E2 CHECKS AND MUTANTS PASSED ==="
