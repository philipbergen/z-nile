#!/usr/bin/env python3
"""Whole-file merge-base pin for the five promoted specs overridden by c0720.

Reconstructs each edited file from `git show <base>:z-nile/<spec>` by applying
exact anchored substitutions (each `old` must occur exactly once in `<base>`),
and compares byte-for-byte against `$PWD/<spec>`.
- If the on-disk file equals `<base>` byte-for-byte (pre-execution or clean main),
  it is skipped.
- If the on-disk file differs from `<base>`, it must equal the exact reconstructed
  text byte-for-byte (no extra edits, no deleted/commented/gutted assertions).
"""
import subprocess
import sys
from pathlib import Path

HUNKS = {
    "tests/acceptance/c0581/docs.spec.luau": [
        (
            "guard_spec loop and #named >= 7 -> preflight c0193/tree + go-guard",
            """\t\t\tlocal named: { string } = {}
\t\t\tlocal loop = string.match(read("z-nile/check.sh"), "for guard_spec in(.-); do") or ""
\t\t\tt.assert(loop ~= "", "z-nile/check.sh has no guard_spec loop")
\t\t\tfor _, text in
\t\t\t\t{
\t\t\t\t\tloop,
\t\t\t\t\tgoText("z-nile/go/internal/cmd/preflight/preflight.go"),
\t\t\t\t\tgoText("z-nile/go/internal/cmd/deliveryutil/promoted.go"),
\t\t\t\t}
\t\t\tdo
\t\t\t\tfor path in string.gmatch(text, "tests/[%w_/%-%.]-%.spec%.luau") do
\t\t\t\t\ttable.insert(named, path)
\t\t\t\tend
\t\t\tend
\t\t\tt.assert(#named >= 7, `found only {#named} guard specs: {table.concat(named, " ")}`)
\t\t\tfor _, path in named do
\t\t\t\tt.assert(table.find(suspend.GUARDS, path) ~= nil, `suspend.GUARDS does not list {path}`)
\t\t\tend""",
            """\t\t\t-- c0720 override: the six ported z-nile guards run natively in Go (internal/znguards and go-guard
\t\t\t-- preflight steps); only c0193/tree.spec.luau stays in preflight's Lune specs and suspend.GUARDS.
\t\t\tlocal preflightText = goText("z-nile/go/internal/cmd/preflight/preflight.go")
\t\t\tt.assert(has(preflightText, 'Kind: "go-guard"'), "preflight.go has no go-guard steps")
\t\t\tlocal named: { string } = {}
\t\t\tfor path in string.gmatch(preflightText, "tests/[%w_/%-%.]-%.spec%.luau") do
\t\t\t\ttable.insert(named, path)
\t\t\tend
\t\t\tt.assert(
\t\t\t\t#named >= 1,
\t\t\t\t`found only {#named} guard specs in preflight.go: {table.concat(named, " ")}`
\t\t\t)
\t\t\tfor _, path in named do
\t\t\t\tt.assert(table.find(suspend.GUARDS, path) ~= nil, `suspend.GUARDS does not list {path}`)
\t\t\tend""",
        ),
    ],
    "tests/acceptance/c0581/suspend.spec.luau": [
        (
            "suspend.GUARDS holds only remaining c0193/tree.spec.luau",
            """\tit("never skips the repository-guard specs the gate, finish and promote-check force", function()
\t\tfor _, g in
\t\t\t{
\t\t\t\t"tests/tooling/repo-fence.spec.luau",
\t\t\t\t"tests/acceptance/c0077/cache-paths.spec.luau",
\t\t\t\t"tests/meta/architecture.spec.luau",
\t\t\t\t"tests/meta/scanning-loops.spec.luau",
\t\t\t\t"tests/acceptance/c0193/tree.spec.luau",
\t\t\t\t"tests/acceptance/c0049/spec-isolation.spec.luau",
\t\t\t}
\t\tdo
\t\t\tt.assert(table.find(suspend.GUARDS, g) ~= nil, `suspend.GUARDS does not list {g}`)
\t\tend
\t\tlocal p = suspend.partition(input({
\t\t\tfiles = {
\t\t\t\t"tests/a.spec.luau",
\t\t\t\t"tests/tooling/repo-fence.spec.luau",
\t\t\t\t"./tests/meta/architecture.spec.luau",
\t\t\t},
\t\t\tchanged = {},
\t\t}))
\t\tt.expect(p.skip).toEqual({ "tests/a.spec.luau" })
\t\tt.expect(p.run)
\t\t\t.toEqual({ "tests/tooling/repo-fence.spec.luau", "./tests/meta/architecture.spec.luau" })
\tend)""",
            """\tit("never skips the repository-guard specs the gate, finish and promote-check force", function()
\t\t-- c0720 override: the six ported z-nile guard/meta specs run natively in Go and are omitted from suspend.GUARDS;
\t\t-- c0193/tree.spec.luau remains in suspend.GUARDS.
\t\tt.assert(
\t\t\ttable.find(suspend.GUARDS, "tests/acceptance/c0193/tree.spec.luau") ~= nil,
\t\t\t"suspend.GUARDS does not list tests/acceptance/c0193/tree.spec.luau"
\t\t)
\t\tfor _, ported in
\t\t\t{
\t\t\t\t"tests/tooling/repo-fence.spec.luau",
\t\t\t\t"tests/acceptance/c0077/cache-paths.spec.luau",
\t\t\t\t"tests/meta/architecture.spec.luau",
\t\t\t\t"tests/meta/scanning-loops.spec.luau",
\t\t\t\t"tests/acceptance/c0049/spec-isolation.spec.luau",
\t\t\t\t"tests/acceptance/d0603/signal-jail.spec.luau",
\t\t\t}
\t\tdo
\t\t\tt.assert(table.find(suspend.GUARDS, ported) == nil, `suspend.GUARDS still lists ported {ported}`)
\t\tend
\t\tlocal p = suspend.partition(input({
\t\t\tfiles = {
\t\t\t\t"tests/a.spec.luau",
\t\t\t\t"tests/acceptance/c0193/tree.spec.luau",
\t\t\t\t"./tests/acceptance/c0193/tree.spec.luau",
\t\t\t},
\t\t\tchanged = {},
\t\t}))
\t\tt.expect(p.skip).toEqual({ "tests/a.spec.luau" })
\t\tt.expect(p.run)
\t\t\t.toEqual({ "tests/acceptance/c0193/tree.spec.luau", "./tests/acceptance/c0193/tree.spec.luau" })
\tend)""",
        ),
    ],
    "tests/acceptance/c0581/runner-suspended.spec.luau": [
        (
            "use TMPDIR/z-nile/.cache for temp dir after c0194 jail",
            """local function makeTempDir(prefix: string): string
\tlocal base = string.gsub(process.env.TMPDIR or "", "/+$", "")
\tif base == "" then
\t\tbase = "/tmp"
\tend
\tlocal physBase = if fs.isDir(base) then physical(base) else "/tmp"
\tif physBase == TOP or string.sub(physBase, 1, #TOP + 1) == TOP .. "/" then
\t\tbase = "/tmp"
\tend
\tlocal r = process.exec("mktemp", { "-d", `{base}/{prefix}.XXXXXX` })
\tt.assert(r.ok, `mktemp failed: {r.stderr}`)
\tlocal made = physical((string.gsub(r.stdout, "%s+$", "")))
\tt.assert(made ~= TOP and string.sub(made, 1, #TOP + 1) ~= TOP .. "/", `temp dir inside TOP: {made}`)
\treturn made
end""",
            """local function makeTempDir(prefix: string): string
\tlocal base = string.gsub(process.env.TMPDIR or "", "/+$", "")
\tif base == "" then
\t\tbase = `{TOP}/z-nile/.cache`
\tend
\tif not fs.isDir(base) then
\t\tfs.writeDir(base)
\tend
\tlocal r = process.exec("mktemp", { "-d", `{base}/{prefix}.XXXXXX` })
\tt.assert(r.ok, `mktemp failed: {r.stderr}`)
\treturn physical((string.gsub(r.stdout, "%s+$", "")))
end""",
        ),
        (
            "clear PICKMAN_OPEN_GUARD so fixture runner acts as outermost",
            """\t\tPICKMAN_RESULTS = "",
\t\tPICKMAN_JOBS = "",
\t}""",
            """\t\tPICKMAN_RESULTS = "",
\t\tPICKMAN_JOBS = "",
\t\tPICKMAN_OPEN_GUARD = "",
\t}""",
        ),
        (
            "seed c0193/tree.spec.luau instead of repo-fence.spec.luau",
            '\twriteAt(repo, "z-nile/tests/tooling/repo-fence.spec.luau", spec("fence", PASSES))',
            '\t-- c0720 override: repo-fence moved to Go; seed c0193/tree.spec.luau as the remaining suspend.GUARDS spec\n\twriteAt(repo, "z-nile/tests/acceptance/c0193/tree.spec.luau", spec("tree", PASSES))',
        ),
        (
            "assert c0193/tree.spec.luau runs while old skips",
            """\tit("AC2: a repository-guard spec runs while an unchanged suite spec beside it skips", function()
\t\tlocal r = run(w, { "tests/old.spec.luau", "tests/tooling/repo-fence.spec.luau" })
\t\tt.assert(r.code == 0 and skipped(r, "old"), show(r))
\t\tt.assert(not has(r.stdout, "SKIP tests/tooling/repo-fence.spec.luau"), show(r))
\t\tt.expect(lastLine(r.stdout)).toBe("1 passed, 0 failed, 1 spec files")
\tend)""",
            """\tit("AC2: a repository-guard spec runs while an unchanged suite spec beside it skips", function()
\t\t-- c0720 override: c0193/tree.spec.luau is the remaining suspend.GUARDS spec
\t\tlocal r = run(w, { "tests/old.spec.luau", "tests/acceptance/c0193/tree.spec.luau" })
\t\tt.assert(r.code == 0 and skipped(r, "old"), show(r))
\t\tt.assert(not has(r.stdout, "SKIP tests/acceptance/c0193/tree.spec.luau"), show(r))
\t\tt.expect(lastLine(r.stdout)).toBe("1 passed, 0 failed, 1 spec files")
\tend)""",
        ),
    ],
    "tests/acceptance/d0603/gate-wiring.spec.luau": [
        (
            "signal-jail moved from suspend.GUARDS to Go internal/znguards/repoguards",
            """\tit("suspend.GUARDS lists d0603 signal-jail.spec.luau", function()
\t\tlocal want = "tests/" .. "acceptance/" .. renamed.id("d0603") .. "/signal-jail.spec.luau"
\t\tt.assert(table.find(suspend.GUARDS, want) ~= nil, `suspend.GUARDS does not list {want}`)
\tend)""",
            """\tit("suspend.GUARDS lists d0603 signal-jail.spec.luau", function()
\t\t-- c0720 override: signal-jail runs natively in Go (internal/znguards/repoguards) instead of suspend.GUARDS
\t\tlocal old = "tests/" .. "acceptance/" .. renamed.id("d0603") .. "/signal-jail.spec.luau"
\t\tt.assert(table.find(suspend.GUARDS, old) == nil, `suspend.GUARDS still lists ported {old}`)
\t\tt.assert(
\t\t\tfs.isFile(`{TOP}/z-nile/go/internal/znguards/repoguards/signaljail_test.go`),
\t\t\t"missing z-nile/go/internal/znguards/repoguards/signaljail_test.go"
\t\t)
\tend)""",
        ),
    ],
    "tests/acceptance/c0613/check-and-finish-reuse.spec.luau": [
        (
            "stubGate references pickman_fence_all for CheckRepoFence",
            """\t\t\tlocal stubGate = table.concat({
\t\t\t\t"#!/usr/bin/env bash",
\t\t\t\t'echo "GATE_RAN $*" >> "$FINISH_LOG"',
\t\t\t\t"exit 0",
\t\t\t\t"",
\t\t\t}, "\\n")""",
            """\t\t\t-- c0720 override: satisfy CheckRepoFence's pickman_fence_all check on stub z-nile/check.sh
\t\t\tlocal stubGate = table.concat({
\t\t\t\t"#!/usr/bin/env bash",
\t\t\t\t": pickman_fence_all",
\t\t\t\t'echo "GATE_RAN $*" >> "$FINISH_LOG"',
\t\t\t\t"exit 0",
\t\t\t\t"",
\t\t\t}, "\\n")""",
        ),
        (
            "copy pickman/scripts and align cachepaths/fencerules to the fixture tree",
            """\t\t\tfor _, rel in
\t\t\t\t{
\t\t\t\t\t".luaurc",
\t\t\t\t\t"pickman/.luaurc",
\t\t\t\t\t"pickman/tests/run.luau",
\t\t\t\t\t"pickman/tests/lib",
\t\t\t\t\t"z-nile/tests/run.luau",
\t\t\t\t\t"z-nile/tests/lib",
\t\t\t\t}
\t\t\tdo
\t\t\t\tcopyFromTop(f.main, rel)
\t\t\tend""",
            """\t\t\tfor _, rel in
\t\t\t\t{
\t\t\t\t\t".luaurc",
\t\t\t\t\t"pickman/.luaurc",
\t\t\t\t\t"pickman/scripts",
\t\t\t\t\t"pickman/tests/run.luau",
\t\t\t\t\t"pickman/tests/lib",
\t\t\t\t\t"z-nile/tests/run.luau",
\t\t\t\t\t"z-nile/tests/lib",
\t\t\t\t}
\t\t\tdo
\t\t\t\tcopyFromTop(f.main, rel)
\t\t\tend
\t\t\t-- c0720 override: drop stub z-nile/check.sh entries from copied cachepaths.luau and filter
\t\t\t-- fencerules.ALLOWED to files present in f.main so in-process Go preflight guards match the fixture
\t\t\tlocal cpPath = `{f.main}/z-nile/tests/lib/cachepaths.luau`
\t\t\tlocal cpStripped = string.gsub(fs.readFile(cpPath), '\\n\\t%["z%-nile/check%.sh"%] = %b{},', "")
\t\t\twriteFile(cpPath, cpStripped)
\t\t\tlocal frPath = `{f.main}/z-nile/tests/lib/fencerules.luau`
\t\t\tlocal frText = fs.readFile(frPath)
\t\t\tfrText = string.gsub(
\t\t\t\tfrText,
\t\t\t\t"return fencerules\\n$",
\t\t\t\t"for k in table.clone(ALLOWED) do\\n"
\t\t\t\t\t.. "\\tif k ~= 'z-nile/check.sh' and k ~= 'z-nile/lib/ac.sh'\\n"
\t\t\t\t\t.. "\\t\\tand k ~= 'z-nile/tests/lib/fixture.luau'\\n"
\t\t\t\t\t.. "\\t\\tand k ~= 'z-nile/tests/lib/fakecli.luau'\\n"
\t\t\t\t\t.. "\\t\\tand k ~= 'z-nile/tests/lib/cachepaths.luau'\\n"
\t\t\t\t\t.. "\\t\\tand k ~= 'scripts/hooks/post-steps.sh' then\\n"
\t\t\t\t\t.. "\\t\\tALLOWED[k] = nil\\n"
\t\t\t\t\t.. "\\tend\\n"
\t\t\t\t\t.. "end\\n"
\t\t\t\t\t.. "return fencerules\\n"
\t\t\t)
\t\t\twriteFile(frPath, frText)""",
        ),
        (
            "assert GUARD_TREE runs on Lune and ported guards run in-process",
            """\t\t\t-- All 4 preflight guard specs MUST still have executed
\t\t\tt.expect(countLines(finishLog, "GUARD_LOOPS")).toBe(1)
\t\t\tt.expect(countLines(finishLog, "GUARD_TREE")).toBe(1)
\t\t\tt.expect(countLines(finishLog, "GUARD_CACHEPATHS")).toBe(1)
\t\t\tt.expect(countLines(finishLog, "GUARD_FENCE")).toBe(1)""",
            """\t\t\t-- c0720 override: c0193/tree runs on Lune; scanning-loops, cache-paths, and repo-fence run in-process in Go
\t\t\tt.expect(countLines(finishLog, "GUARD_LOOPS")).toBe(0)
\t\t\tt.expect(countLines(finishLog, "GUARD_TREE")).toBe(1)
\t\t\tt.expect(countLines(finishLog, "GUARD_CACHEPATHS")).toBe(0)
\t\t\tt.expect(countLines(finishLog, "GUARD_FENCE")).toBe(0)""",
        ),
        (
            "add negative badFinish check after step 4 so os.Remove(resultsAbs) does not clobber results.txt",
            """\t\t\tlocal offFinish = trackerfix.tr(f, wt, { "finish", "c0020" }, offEnv)
\t\t\tt.assert(offFinish.ok, `ZN_PROOF_CACHE=off finish failed: {offFinish.stdout}{offFinish.stderr}`)
\t\t\tt.expect(countLines(finishLog, "GATE_RAN --static")).toBe(1)
\t\t\tt.expect(countLines(finishLog, "ISSUE_CHECK_RAN")).toBe(1)""",
            """\t\t\tlocal offFinish = trackerfix.tr(f, wt, { "finish", "c0020" }, offEnv)
\t\t\tt.assert(offFinish.ok, `ZN_PROOF_CACHE=off finish failed: {offFinish.stdout}{offFinish.stderr}`)
\t\t\tt.expect(countLines(finishLog, "GATE_RAN --static")).toBe(1)
\t\t\tt.expect(countLines(finishLog, "ISSUE_CHECK_RAN")).toBe(1)
\t\t\t-- c0720 override: planted non-advancing loop fails in-process Go scanning-loops preflight in zn finish
\t\t\tlocal spinPath = `{wt}/z-nile/tests/lib/c0720-spin.luau`
\t\t\twriteFile(spinPath, "--!strict\\nlocal i = 1\\nwhile i < 5 do\\n\\tprint(i)\\nend\\n")
\t\t\tfixture.git(wt, { "add", "z-nile/tests/lib/c0720-spin.luau" })
\t\t\tfixture.git(wt, { "commit", "-qm", "plant c0720-spin.luau" })
\t\t\tlocal badFinish = trackerfix.tr(f, wt, { "finish", "c0020" }, env)
\t\t\tfixture.git(wt, { "reset", "--hard", "HEAD~1" })
\t\t\tt.expect(badFinish.ok).toBe(false)
\t\t\tt.expect(has(badFinish.stderr, "preflight scanning-loops: failed")).toBe(true)""",
        ),
    ],
}


def apply_hunks(spec: str, base_text: str) -> str:
    text = base_text
    for label, old, new in HUNKS[spec]:
        count = text.count(old)
        if count != 1:
            raise ValueError(f"{spec}: hunk {label!r} matched {count} times in base (expected exactly 1)")
        text = text.replace(old, new, 1)
    return text


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: pin_overrides.py <repo-root> <home-dir>", file=sys.stderr)
        return 2
    repo_root = Path(sys.argv[1])
    home_dir = Path(sys.argv[2])
    base = subprocess.check_output(
        ["git", "-C", str(repo_root), "merge-base", "HEAD", "origin/main"],
        text=True,
    ).strip()

    errors = []
    for spec in HUNKS:
        r = subprocess.run(
            ["git", "-C", str(repo_root), "show", f"{base}:z-nile/{spec}"],
            text=True,
            capture_output=True,
        )
        if r.returncode != 0:
            errors.append(f"{spec}: missing from base {base[:12]}")
            continue
        base_text = r.stdout
        disk_path = home_dir / spec
        if not disk_path.is_file():
            errors.append(f"{spec}: missing on disk at {disk_path}")
            continue
        disk_text = disk_path.read_text()
        if disk_text == base_text:
            continue
        try:
            expected = apply_hunks(spec, base_text)
        except ValueError as exc:
            errors.append(str(exc))
            continue
        if disk_text != expected:
            errors.append(f"{spec}: differs from merge-base + exact reviewed c0720 hunks")

    if errors:
        for e in errors:
            print(f"pin_overrides: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
