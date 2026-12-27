# Review 001: R0522 (final mode)
Inputs: 6c0ecd707e42b2f70c659cc745eff5af58e2dec1 (stack top; implementation commit 548f3e90acbb89ebc44cb2cb8c3afa6d48464c0e), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0522/R0522.md`, `.trackers/z-nile/issues/active/c0793/c0793.md`, `.trackers/z-nile/issues/active/c0793/check.sh`, `z-nile/go/internal/porttest/port_cases_test.go`, `z-nile/tests/acceptance/c0594/port_cases_test.go`, `taste.md`

### F1 [high] Unrelated raft R0526 (`R0526.md` and sequestered `check.sh`) deleted in commit 548f3e90ac
Where: `.trackers/z-nile/rafts/R0526/R0526.md`, `.trackers/z-nile/rafts/R0526/check.sh` (commit `548f3e90acbb89ebc44cb2cb8c3afa6d48464c0e`)
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` outputs `D	.trackers/z-nile/rafts/R0526/check.sh`, and `git diff --stat origin/main...HEAD` shows `.trackers/z-nile/rafts/R0526/R0526.md` (43 lines) and `.trackers/z-nile/rafts/R0526/check.sh` (18 lines) deleted, while both files still exist on `origin/main` (`git ls-tree -r --name-only origin/main -- .trackers/z-nile/rafts/R0526/`).
Critique: Merging this branch would silently delete another raft (`R0526`) and its sequestered `check.sh` from `main`. A naive fix of running `git checkout origin/main -- .trackers/z-nile/rafts/R0526/` without checking `git diff origin/main...HEAD` afterward could miss other unintended tracker diffs if any existed.
Consequences: Restoring `.trackers/z-nile/rafts/R0526/` from `origin/main` returns `R0526` intact with no side effects on `c0793` or `R0522`, and clears the sequestration violation.
Recommendation: Restore `.trackers/z-nile/rafts/R0526/R0526.md` and `.trackers/z-nile/rafts/R0526/check.sh` from `origin/main` (e.g. `git checkout origin/main -- .trackers/z-nile/rafts/R0526/`), commit the fix, and verify that `git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'` outputs nothing and `git diff --stat origin/main...HEAD` touches only `R0522`/`c0793` and the two `port_cases_test.go` files.
Erred: zz-execute
Upstream: none

## Code checks summary
- **Correctness**: Pass. `delete(data, "kzone")` is inside `if !dated` in `portBoard` (`z-nile/go/internal/porttest/port_cases_test.go:481`) and byte-identical in `z-nile/tests/acceptance/c0594/port_cases_test.go:481`. `TestPortBoard` passes (`go test -v ./internal/porttest -run TestPortBoard`), `./zn check c0793` passes, and `z-nile/check.sh --affected` passes.
- **Sequestration**: Fail (see F1 — `D .trackers/z-nile/rafts/R0526/check.sh`).
- **Weak tests**: Pass. `TestPortBoard` tests both `dated=false` (asserts `asOf`, `charts`, `stats`, `kzone` stripped and `title` preserved) and `dated=true` (asserts `asOf` stripped and `charts`, `stats`, `kzone` preserved) without wall-clock or randomness dependencies.
- **Design adherence**: Pass for `c0793` code; short note matches the 1-line production/helper change and unit test. `c0793` is `risk: easy` and genuinely small; no `Level:` raise needed.
- **Architecture rules**: Pass (Go test helper in `z-nile/go/internal/porttest`).
- **Performance**: Pass (single `delete` on an already-unmarshaled map in a test helper).
- **Repository safety**: Pass (uses `t.TempDir()` in `TestPortBoard`; touches no real repo state).
- **Bounded commands**: Pass.
- **Overrides**: Pass (`Overrides: z-nile/tests/acceptance/c0594/port_cases_test.go` declared in `c0793.md`, and `c0793` is a chore).
- **Mutants**: Not required (`risk: easy`).
- **Avoid list / Taste**: Pass.

## Judged criteria (final mode)
None.

Verdict: changes
