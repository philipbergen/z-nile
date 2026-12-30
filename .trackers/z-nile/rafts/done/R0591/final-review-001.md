# Review 001: R0591 (final mode)
Inputs: commit ccf91556ae (top layer b6c35d8dca, `git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0591/R0591.md`, `.trackers/z-nile/issues/active/c0835/{c0835.md,check.sh,decisions.md,explainer.html,acceptance/narrowed_test.go}`, `z-nile/tests/acceptance/{c0522,c0523,c0547}/cmd-dispatch.spec.luau`, `zn capture c0835`, `taste.md`, `z-nile/README.md`, `z-nile/settings.toml`.

## Summary of checks
- **Correctness**: Passed. Directly ran `go test -count=1 -v -run '^TestC0835AC1_NarrowedSpecsPinned$' .trackers/z-nile/issues/active/c0835/acceptance/narrowed_test.go` (`PASS`, 0.55s), `ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0522/cmd-dispatch.spec.luau tests/acceptance/c0523/cmd-dispatch.spec.luau tests/acceptance/c0547/cmd-dispatch.spec.luau` (`3 passed, 0 failed, 3 spec files`, uncached), `stylua --check` and `selene --quiet` (0 errors, 0 warnings), and `zn check c0835` (proof-cache hit). Verified in `z-nile/go/cmd/zn/front.go:37` (`allowedInAHost`) that all 20 kept commands (`3` in `c0522`, `9` in `c0523`, `8` in `c0547`) are refused on `origin/main`, and verified in `c0523/cmd-dispatch.spec.luau` that `allCmds` at line 40 is referenced only by `R13_HostRefusal_with_and_without_payload` (other subtests and the Luau-level loop keep their full command lists).
- **Sequestration**: Passed. `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered `check.sh` and `acceptance/**` paths is empty.
- **Weak tests**: Passed. `acceptance/narrowed_test.go` verifies whole-file normalised SHA-256 digests against `merge-base`, joined-comment and deleted-assertion mutants, owner `check.sh` references, undeclared promoted-spec changes, and zero runtime edits, and transitions to structural kept/removed checks after promotion.
- **Design adherence**: Passed. All three edited specs match `### Exact edits` in `c0835.md` verbatim (one anchored hunk per file, tagged with `// c0835 override:`).
- **Architecture rules**: Passed. Test-only chore; `narrowed_test.go` uses Go stdlib only (`taste.md` / `f0512`).
- **Performance**: Passed. No runtime code touched; 11 fewer refused host sub-cases in tests.
- **Repository safety**: Passed. `narrowed_test.go` is strictly read-only; no guards (`fence.sh`, `sigguard`, `GuardRepoRoot`, `allowedInAHost`) were modified; no real-repository writes.
- **Lessons**: Passed. Checked `zn lessons --for R0591 --diff --mode final --when build --full`; no lesson repeated; `lessons_harvest = "suspended"` in `z-nile/settings.toml`.
- **Ruling line**: Passed. No `shipped:` or `Ruled (user, ...), shipped: no:` line added in `git diff origin/main...HEAD`.
- **Bounded commands**: Passed. Design experiments E1/E2 ran under `zn run --time`; no unbounded background commands in diff or `check.sh`.
- **Regressions and Overrides**: Passed. All three modified promoted specs are named on `Overrides:` in `c0835.md:114` (`this chore`). Inspected `c0637/narrowed.spec.luau` and `c0763/c0547_specs_test.go`; both check disjoint regions.
- **Mutants**: Skipped (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Comprehension goldfish / Evidence verification / Code simplification**: Passed. Diff is minimal (+6/-10 lines across the 3 specs); verification log matches direct runs.
- **Avoid list / Taste**: Passed. Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no violation.
- **Unreviewed normal design (`c0835`)**: Audited against `zz-review` Design mode checks. Capture fidelity matches `zn capture c0835` (`d0e0b9c3`) with owner rulings recorded; `explainer.html` passes `zn explain c0835` with distinct Before/After inline SVGs, zero purple, and all 4 touched paths; Producer/Consumer/Lifecycle Matrix is complete; E1/E2 stub checks ran in isolated clones. Risk level `normal` is appropriate (no `Level:` raise needed).

## Judged criteria (final mode)
None.

Verdict: approve
