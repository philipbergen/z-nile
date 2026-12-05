#!/usr/bin/env bash
# c0456 E2: standalone prototype + mutation check against current HEAD (which has c0455, f0461 and c0463 landed).
# Works only in a mktemp -d clone outside the repository and removes it on exit.
set -euo pipefail

SRC="$(git rev-parse --show-toplevel)"
BASE_SHA="$(git -C "$SRC" rev-parse HEAD)"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/c0456-e2.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

git clone --no-hardlinks --no-checkout "$SRC" "$TMP/repo" >/dev/null 2>&1
git -C "$TMP/repo" remote remove origin
git -C "$TMP/repo" checkout --detach "$BASE_SHA" >/dev/null 2>&1

# Copy current c0456 prep files into the clone so merge-base has the updated c0456 prep
rm -rf "$TMP/repo/.trackers/z-nile/issues/c0456"
mkdir -p "$TMP/repo/.trackers/z-nile/issues/c0456"
cp -R "$SRC/.trackers/z-nile/issues/c0456/." "$TMP/repo/.trackers/z-nile/issues/c0456/"
git -C "$TMP/repo" -c user.name=proto -c user.email=proto@example.invalid add -A
git -C "$TMP/repo" -c user.name=proto -c user.email=proto@example.invalid commit --allow-empty -m "base: current main + c0456 re-prep" >/dev/null
BASE="$(git -C "$TMP/repo" rev-parse HEAD)"
git -C "$TMP/repo" update-ref refs/remotes/origin/main "$BASE"

cd "$TMP/repo"

# Apply the 6 feature.md bullets
cat <<'EOF' >> z-nile/skills/z-design/checklists/feature.md
- **Spec–Design correspondence**: every behaviour, message shape, stream and edge case the Design states has a failing spec case, every sequestered assertion traces back to a Design sentence (with exact pinned strings quoted), and every `check.sh` label states only what its command verifies.
- **Prototype check**: run sequestered specs against a scratch prototype (for risky or intricate changes) to confirm they pass and type-check cleanly; final verification is the local full gate on the machine that merges, never GitHub Actions.
- **Captured scope**: compare the draft against `./zn capture <id>` before review and before `design: ready`; keep the captured title, Problem and Solution outcomes intact, and never narrow, defer or drop a captured outcome without a recorded `Scope decision (user, YYYY-MM-DD)` line.
- **Testable mutant reasons**: before marking a verification or mutant row `reasoned` (or claiming a behaviour is unobservable), try to observe it through public outputs, events or seeds and write a concrete, checkable reason a reviewer can test.
- **Required steps on every path**: do not bury a required step inside an optional branch or behind a shortcut (such as "approve with no findings" or a skipped merge); trigger it where every execution path passes, including early exits and blocked paths.
- **Named artifacts**: for every file, table, config or data source the Design names, write its exact schema or content (with an example), where it comes from, and what happens when it is missing.
EOF

# Apply the 4 chore.md bullets
cat <<'EOF' >> z-nile/skills/z-design/checklists/chore.md
- **Other preps**: before relying on or promising anything about another open or in-flight issue, inspect its current document and sequestered specs (`git worktree list`), quote what they say, and settle any disagreement or landing order (`depends_on`) before writing the promise.
- **Runnable instructions**: every instruction added to skills or docs must be runnable in every role and directory that reads it (main checkout, worktree, capture, subagent, reviewer); route actions a role cannot run to something that can land.
- **Confirmed overrides**: confirm an `Overrides:` list by running the affected or full suite on a prototype rather than relying on grep alone, because specs pinning rendered templates, digests or counts can fail without naming the changed string.
- **Skipped checks**: list every check the everyday test loop skips for the edited files (such as `promote-check` type-checking, stylua/selene on sequestered specs, or slow-tier sweeps) and rerun each after every edit it guards.
EOF

# Apply the 5 zz-test/SKILL.md bullets under ## Spec layout -> **Good specs**:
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
    "- **Pin narrowed promoted specs whole.** When a chore narrows or respells a promoted spec (or edits a shared fake), pin the whole edited file (byte-for-byte via anchored merge-base substitution or exact digest, or via `pin.digest` and `pin.normalise` from `@tests/lib/pin` which keep every line break, keeping exact-text when strings hold runs of spaces or tabs) so deleting an assertion, joining a line onto a comment (`pin.joined`), or adding a disabling line fails; run every helper and mutant builder through `pin.normalise`, check the base blob before applying and stop if it moved, and never promote a whole-file pin over a file the issue did not edit.\n"
    "- **Test refusals on both sides of the bound.** Pair each refusal case with an accepted case at the largest allowed value and another accepted case that a stricter wrong rule would reject, so off-by-one and over-strict mutants both fail.\n"
)
p.write_text(txt.replace(anchor, anchor + added, 1))
PY

# Append the 20 graduated.tsv rows and delete the 20 lesson files
lune run .trackers/z-nile/issues/c0456/experiments/fold-plan.luau -- --tsv >> z-nile/skills/graduated.tsv
lune run .trackers/z-nile/issues/c0456/experiments/fold-plan.luau -- --files | while IFS= read -r f; do
  rm -f "$f"
done

# Narrow the 5 overridden promoted specs
python3 - <<'PY'
from pathlib import Path

# 1. c0115/layout.spec.luau
p = Path("z-nile/tests/acceptance/c0115/layout.spec.luau")
old = '''\tit("the old architecture lessons are zz-arch's", function()
\t\tfor _, slug in
\t\t\t{
\t\t\t\t"guards-trust-only-origin",
\t\t\t\t"lock-reads-live-state",
\t\t\t\t"one-reader-per-format",
\t\t\t\t"parsers-refuse-ambiguity",
\t\t\t}
\t\tdo
\t\t\tt.expect(fs.isFile(`z-nile/skills/zz-arch/lessons/{slug}.md`)).toBe(true)
\t\tend
\tend)'''
new = '''\tit("the old architecture lessons are zz-arch's", function()
\t\tfor _, slug in
\t\t\t{
\t\t\t\t"guards-trust-only-origin",
\t\t\t\t"lock-reads-live-state",
\t\t\t\t"parsers-refuse-ambiguity",
\t\t\t}
\t\tdo
\t\t\tt.expect(fs.isFile(`z-nile/skills/zz-arch/lessons/{slug}.md`)).toBe(true)
\t\tend
\t\t-- c0456 override: one-reader-per-format graduated to zz-arch/SKILL.md ## Rules
\t\tt.expect(fs.isFile("z-nile/skills/zz-arch/lessons/one-reader-per-format.md")).toBe(false)
\t\tlocal ledger = fs.readFile("z-nile/skills/graduated.tsv")
\t\tlocal row = string.match(ledger, "[^\\n]*zz%-arch/one%-reader%-per%-format[^\\n]*") or ""
\t\tt.expect(string.find(row, "graduated: z-nile/skills/zz-arch/SKILL.md ## Rules", 1, true) ~= nil).toBe(true)
\t\tt.expect(string.find(fs.readFile("z-nile/skills/zz-arch/SKILL.md"), "One reader per format.", 1, true) ~= nil).toBe(true)
\tend)'''
txt = p.read_text()
assert old in txt, "c0115/layout hunk missing"
p.write_text(txt.replace(old, new, 1))

# 2. c0119/scope-lessons.spec.luau
p = Path("z-nile/tests/acceptance/c0119/scope-lessons.spec.luau")
old = '''local lessons = require("@scripts/tracker/lessons")
-- c0120 override: the spec runs from its project's home after the move
local process = require("@lune/process")
local t = require("@tests/lib/t")
-- c0120 override: specs run from their project's home; the repository files live at the checkout's top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

return t.spec("c0119 scope lessons", function(it)
\tit("the two scope lessons are valid design lessons sourced from the R0042 correction", function()
\t\t-- c0120 override: the spec runs from its home: the checkout's files are read from the top
\t\tlocal tree = lessons.load(TOP)
\t\tlocal sources = lessons.sources(tree.items)
\t\tfor _, id in { "z-design/never-narrow-captured-scope", "zz-review/no-scope-cut-as-fix" } do
\t\t\tlocal text = tree.lessons[id]
\t\t\tt.expect(text ~= nil).toBe(true)
\t\t\tlocal lesson, problem = lessons.parse(id, text :: string)
\t\t\tt.expect(problem).toBe(nil)
\t\t\tlocal l = lesson :: lessons.Lesson
\t\t\tt.expect(l.when).toBe("design")
\t\t\tt.expect(table.find(l.tags, "scope") ~= nil).toBe(true)
\t\t\tlocal named = false
\t\t\tlocal list: { string } = sources[id] or {}
\t\t\tfor _, s in list do
\t\t\t\tif string.find(s, "R0042 note user correction 2026-10-20", 1, true) == 1 then
\t\t\t\t\tnamed = true
\t\t\t\tend
\t\t\tend
\t\t\tt.expect(named).toBe(true)
\t\tend
\t\tfor _, p in lessons.check(tree) do
\t\t\tt.expect((string.find(p, "scope", 1, true))).toBe(nil)
\t\tend
\tend)
end)'''
new = '''local fs = require("@lune/fs")
local lessons = require("@scripts/tracker/lessons")
-- c0120 override: the spec runs from its project's home after the move
local process = require("@lune/process")
local t = require("@tests/lib/t")
-- c0120 override: specs run from their project's home; the repository files live at the checkout's top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

return t.spec("c0119 scope lessons", function(it)
\tit("the two scope lessons are valid design lessons sourced from the R0042 correction", function()
\t\t-- c0120 override: the spec runs from its home: the checkout's files are read from the top
\t\tlocal tree = lessons.load(TOP)
\t\tlocal sources = lessons.sources(tree.items)
\t\tfor _, id in { "zz-review/no-scope-cut-as-fix" } do
\t\t\tlocal text = tree.lessons[id]
\t\t\tt.expect(text ~= nil).toBe(true)
\t\t\tlocal lesson, problem = lessons.parse(id, text :: string)
\t\t\tt.expect(problem).toBe(nil)
\t\t\tlocal l = lesson :: lessons.Lesson
\t\t\tt.expect(l.when).toBe("design")
\t\t\tt.expect(table.find(l.tags, "scope") ~= nil).toBe(true)
\t\t\tlocal named = false
\t\t\tlocal list: { string } = sources[id] or {}
\t\t\tfor _, s in list do
\t\t\t\tif string.find(s, "R0042 note user correction 2026-10-20", 1, true) == 1 then
\t\t\t\t\tnamed = true
\t\t\t\tend
\t\t\tend
\t\t\tt.expect(named).toBe(true)
\t\tend
\t\t-- c0456 override: z-design/never-narrow-captured-scope graduated to z-design/checklists/feature.md
\t\tt.expect(tree.lessons["z-design/never-narrow-captured-scope"]).toBe(nil)
\t\tlocal ledger = fs.readFile(`{TOP}/z-nile/skills/graduated.tsv`)
\t\tlocal row = string.match(ledger, "[^\\n]*z%-design/never%-narrow%-captured%-scope[^\\n]*") or ""
\t\tt.expect(string.find(row, "graduated: z-nile/skills/z-design/checklists/feature.md", 1, true) ~= nil).toBe(true)
\t\tt.expect(string.find(row, "R0042", 1, true) ~= nil).toBe(true)
\t\tlocal checklist = fs.readFile(`{TOP}/z-nile/skills/z-design/checklists/feature.md`)
\t\tt.expect(string.find(checklist, "**Captured scope**", 1, true) ~= nil).toBe(true)
\t\tfor _, p in lessons.check(tree) do
\t\t\tt.expect((string.find(p, "scope", 1, true))).toBe(nil)
\t\tend
\tend)
end)'''
txt = p.read_text()
assert old in txt, "c0119/scope-lessons hunk missing"
p.write_text(txt.replace(old, new, 1))

# 3. c0156/docs.spec.luau
p = Path("z-nile/tests/acceptance/c0156/docs.spec.luau")
old = '''\tit("the narrowing lesson points to pin.digest and says both pins are fixed", function()
\t\tlocal s = fs.readFile(`{TOP}/z-nile/skills/zz-test/lessons/narrowing-pins-the-whole-file.md`)
\t\tt.expect(has(s, "Is the normaliser `pin.normalise` (`@tests/lib/pin`), not a copy of its rule?"))
\t\t\t.toBe(true)
\t\tt.expect(
\t\t\thas(
\t\t\t\ts,
\t\t\t\t"For each pinned file, weaken its comparison and drop its own mutant case: does a check.sh check go red"
\t\t\t)
\t\t).toBe(true)
\t\tt.expect(has(s, "use `pin.digest` from `@tests/lib/pin`, which keeps every line break")).toBe(true)
\t\tt.expect(has(s, "so a file with a string holding a run of spaces or a tab keeps the exact-text pin"))
\t\t\t.toBe(true)
\t\tt.expect(has(s, "c0103's normalisation had the same gap, closed by c0156")).toBe(true)
\t\tt.expect(has(s, "c0103's by c0156, which moved the rule into `pin` so both pins use one copy."))
\t\t\t.toBe(true)
\t\tt.expect(has(s, "c0103's collapses whitespace")).toBe(false)
\t\tt.expect(has(s, "c0103's normalisation has the same gap")).toBe(false)
\tend)'''
new = '''\tit("the narrowing lesson points to pin.digest and says both pins are fixed", function()
\t\t-- c0456 override: zz-test/narrowing-pins-the-whole-file graduated to z-nile/skills/zz-test/SKILL.md ## Spec layout
\t\tt.expect(fs.isFile(`{TOP}/z-nile/skills/zz-test/lessons/narrowing-pins-the-whole-file.md`)).toBe(false)
\t\tlocal ledger = fs.readFile(`{TOP}/z-nile/skills/graduated.tsv`)
\t\tlocal row = string.match(ledger, "[^\\n]*zz%-test/narrowing%-pins%-the%-whole%-file[^\\n]*") or ""
\t\tt.expect(string.find(row, "graduated: z-nile/skills/zz-test/SKILL.md ## Spec layout", 1, true) ~= nil).toBe(true)
\t\tlocal s = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
\t\tt.expect(has(s, "**Pin narrowed promoted specs whole.**")).toBe(true)
\t\tt.expect(has(s, "`pin.digest` and `pin.normalise` from `@tests/lib/pin` which keep every line break")).toBe(true)
\tend)'''
txt = p.read_text()
assert old in txt, "c0156/docs hunk missing"
p.write_text(txt.replace(old, new, 1))

# 4. c0172/merge.spec.luau
p = Path("z-nile/tests/acceptance/c0172/merge.spec.luau")
old = '''\tit("the design lesson does not send a prep to Actions", function()
\t\tlocal text = read("z-nile/skills/z-design/lessons/prove-specs-pass-on-a-prototype.md")
\t\tt.expect(has(text, "the local full gate on the machine that merges")).toBe(true)
\t\tt.expect(has(text, "ci-verify")).toBe(false)
\tend)'''
new = '''\tit("the design lesson does not send a prep to Actions", function()
\t\t-- c0456 override: prove-specs-pass-on-a-prototype graduated to z-design/checklists/feature.md
\t\tt.expect(fs.isFile(`{TOP}/z-nile/skills/z-design/lessons/prove-specs-pass-on-a-prototype.md`)).toBe(false)
\t\tlocal ledger = read("z-nile/skills/graduated.tsv")
\t\tlocal row = string.match(ledger, "[^\\n]*z%-design/prove%-specs%-pass%-on%-a%-prototype[^\\n]*") or ""
\t\tt.expect(has(row, "graduated: z-nile/skills/z-design/checklists/feature.md")).toBe(true)
\t\tlocal text = read("z-nile/skills/z-design/checklists/feature.md")
\t\tt.expect(has(text, "the local full gate on the machine that merges")).toBe(true)
\t\tt.expect(has(text, "ci-verify")).toBe(false)
\tend)'''
txt = p.read_text()
assert old in txt, "c0172/merge hunk missing"
p.write_text(txt.replace(old, new, 1))

# 5. f0461/docs.spec.luau
p = Path("z-nile/tests/acceptance/f0461/docs.spec.luau")
old = '''\t\tt.expect(fs.isFile(`{TOP}/z-nile/skills/z-design/lessons/spec-design-correspondence.md`)).toBe(true)'''
new = '''\t\t-- c0456 override: spec-design-correspondence graduated to z-design/checklists/feature.md
\t\tt.expect(fs.isFile(`{TOP}/z-nile/skills/z-design/lessons/spec-design-correspondence.md`)).toBe(false)
\t\tlocal corrRow = string.match(
\t\t\tfs.readFile(`{TOP}/z-nile/skills/graduated.tsv`),
\t\t\t"[^\\n]*z%-design/spec%-design%-correspondence[^\\n]*"
\t\t) or ""
\t\tt.expect(
\t\t\tstring.find(
\t\t\t\tcorrRow,
\t\t\t\t"graduated: z-nile/skills/z-design/checklists/feature.md # Design checklist: feature",
\t\t\t\t1,
\t\t\t\ttrue
\t\t\t) ~= nil
\t\t).toBe(true)'''
txt = p.read_text()
assert old in txt, "f0461/docs hunk missing"
p.write_text(txt.replace(old, new, 1))
PY

echo "=== Baseline: ./zn check c0456 (all 5 ACs including checkpaths lint and hash pins) ==="
./zn check c0456
echo "=== Baseline: ./zn promote-check c0456 ==="
./zn promote-check c0456
echo "=== Baseline: extra skill-doc & lesson specs ==="
(cd z-nile && lune run tests/run -- \
  tests/acceptance/c0455/live.spec.luau \
  tests/acceptance/c0457/boilerplate.spec.luau \
  tests/acceptance/c0114/docs.spec.luau \
  tests/acceptance/c0120/docs.spec.luau \
  tests/acceptance/c0184/docs.spec.luau \
  tests/acceptance/c0185/docs.spec.luau \
  tests/acceptance/c0191/docs.spec.luau \
  tests/tooling/live-gate.spec.luau \
  tests/tooling/models-skills.spec.luau)

# Mutation checks (each must fail non-zero)
echo "=== Mutant M1: restore one deleted lesson file ==="
git checkout "$BASE" -- z-nile/skills/z-design/lessons/spec-design-correspondence.md
if lune run .trackers/z-nile/issues/c0456/experiments/fold-audit.luau -- --lessons "$BASE" >/dev/null 2>&1; then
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
if lune run .trackers/z-nile/issues/c0456/experiments/fold-audit.luau -- --lessons "$BASE" >/dev/null 2>&1; then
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
if lune run .trackers/z-nile/issues/c0456/experiments/fold-audit.luau -- --diff "$BASE" >/dev/null 2>&1; then
  echo "SURVIVED M3 (--diff)"; exit 1
fi
mv "$TMP/chore.bak" z-nile/skills/z-design/checklists/chore.md
echo "KILLED M3"

echo "=== Mutant M4: drop one added bullet in zz-test/SKILL.md ==="
cp z-nile/skills/zz-test/SKILL.md "$TMP/zztest.bak"
grep -v 'Pin narrowed promoted specs whole' "$TMP/zztest.bak" > z-nile/skills/zz-test/SKILL.md
if lune run .trackers/z-nile/issues/c0456/experiments/fold-audit.luau -- --diff "$BASE" >/dev/null 2>&1; then
  echo "SURVIVED M4 (--diff)"; exit 1
fi
mv "$TMP/zztest.bak" z-nile/skills/zz-test/SKILL.md
echo "KILLED M4"

echo "=== Mutant M5: tamper with experiments/fold-lib.luau ==="
cp .trackers/z-nile/issues/c0456/experiments/fold-lib.luau "$TMP/fold-lib.bak"
printf '\n-- tampered\n' >> .trackers/z-nile/issues/c0456/experiments/fold-lib.luau
if ./zn check c0456 >/dev/null 2>&1; then
  echo "SURVIVED M5 (check.sh hash pin)"; exit 1
fi
mv "$TMP/fold-lib.bak" .trackers/z-nile/issues/c0456/experiments/fold-lib.luau
echo "KILLED M5"

echo "=== ALL E2 CHECKS AND MUTANTS PASSED ==="
