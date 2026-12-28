# Review 001: R0580 (final mode)
Inputs: commit 601f981a93 (top of R0580/1/c0839; code commit f41dc7d3e6583835eb57fd60cbc092ba629db043), .trackers/z-nile/rafts/active/R0580/R0580.md, .trackers/z-nile/issues/active/c0839/c0839.md, .trackers/z-nile/issues/active/c0839/check.sh, git diff origin/main...HEAD

### F1 [high] Narrowing internal/cmd/skills to z-nile/skills/z-design/checklists leaves zz-review/SKILL.md and z-idea/SKILL.md unwatched
Where: z-nile/go/internal/goaffected/goaffected.go:93, z-nile/go/internal/cmd/skills/matrix_test.go:56, z-nile/go/internal/goaffected/goaffected_test.go:307
Evidence: `TestProducerConsumerMatrixInSkills` in `z-nile/go/internal/cmd/skills/matrix_test.go` reads `z-nile/skills/zz-review/SKILL.md` (line 80) and `z-nile/skills/z-idea/SKILL.md` (line 89) in addition to `z-nile/skills/z-design/checklists/{feature,defect,chore}.md`. However, `WatchedScripts()` at `goaffected.go:93` only maps `z-nile/skills/z-design/checklists` to `internal/cmd/skills`, and `goaffected_test.go:307` explicitly asserts that changing `z-nile/skills/z-idea/SKILL.md` selects only `./internal/wrapper` (omitting `./internal/cmd/skills`).
Critique: Editing `z-nile/skills/zz-review/SKILL.md` or `z-nile/skills/z-idea/SKILL.md` in a way that violates `TestProducerConsumerMatrixInSkills` will not trigger `internal/cmd/skills` under `--affected` gating, allowing regressions to slip past the affected gate. `TestOutsideReadsAreWatched` did not catch this because it validates only the `// affected:` comment's listed prefixes rather than every relative path passed to `read(...)`. The author might be tempted to revert `internal/cmd/skills` back to `z-nile/skills`, which would lose the narrowing benefit for all other skills.
Consequences: Adding `internal/cmd/skills` to the existing `z-nile/skills/zz-review/SKILL.md` row and adding a `z-nile/skills/z-idea/SKILL.md` row for `internal/cmd/skills` keeps `internal/cmd/skills` narrowed to the exact paths `matrix_test.go` reads. Updating `matrix_test.go:56` to list all three paths keeps `// affected:` accurate, and updating `goaffected_test.go` to expect `./internal/cmd/skills` for `z-nile/skills/z-idea/SKILL.md` and `z-nile/skills/zz-review/SKILL.md` (while using an unrelated skill such as `z-nile/skills/z-raft/SKILL.md` for the negative case) verifies both inclusion and exclusion.
Recommendation: In `z-nile/go/internal/goaffected/goaffected.go`, add `"internal/cmd/skills"` to the `"z-nile/skills/zz-review/SKILL.md"` row and add `{"z-nile/skills/z-idea/SKILL.md", []string{"internal/cmd/skills"}}`. Update `z-nile/go/internal/cmd/skills/matrix_test.go:56` to `// affected: z-nile/skills/z-design/checklists, z-nile/skills/zz-review/SKILL.md, z-nile/skills/z-idea/SKILL.md`. Update `TestSelectNarrowedWatchedScripts` in `z-nile/go/internal/goaffected/goaffected_test.go` to assert that `z-nile/skills/z-idea/SKILL.md` and `z-nile/skills/zz-review/SKILL.md` select `./internal/cmd/skills`, and add a negative case (e.g., `z-nile/skills/z-raft/SKILL.md`) asserting `./internal/cmd/skills` is not selected.
Erred: zz-execute
Upstream: none

## Code checks
- **Correctness**: F1 (`internal/cmd/skills` misses `zz-review/SKILL.md` and `z-idea/SKILL.md`). `board_test.go`, `sync_test.go`, and `raftcheck_test.go` narrowing matches their actual reads (`z-nile/vendor/marked.umd.js`, `z-nile/templates/board.html`, `z-nile/templates/raft/check.sh`).
- **Sequestration**: pass — `git diff --find-renames=100% --name-status origin/main...HEAD` shows no changes to `check.sh` or `acceptance/`.
- **Weak tests**: F1 (`goaffected_test.go:307` pins the wrong expectation for `z-nile/skills/z-idea/SKILL.md`).
- **Design adherence & unreviewed design**: `c0839` is `risk: easy` with a short note; the scope is small and appropriate for `easy` (no `Level:` raise needed).
- **Architecture rules, Performance, Repository safety, Bounded commands, Overrides, Avoid list, Taste, Ruling line**: pass (`Overrides: none`, no guards weakened, no unbounded commands, no `taste.md` or Avoid violations).
- **Mutants**: n/a (`risk: easy`).
- **Lessons**: pass — no repeated lesson.

## Judged criteria (final mode)
none

Verdict: changes
