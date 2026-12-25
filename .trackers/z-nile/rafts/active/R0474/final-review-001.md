# Review 001: R0474 (final mode)
Inputs: commit `f47b5f053249f8b5d683c3523fa5035ff330376b` (stack tip `7ddfd34c35`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0474/R0474.md`, `.trackers/z-nile/issues/active/c0667/c0667.md`, `.trackers/z-nile/issues/active/c0667/check.sh`, `.trackers/z-nile/issues/active/c0667/acceptance/question_escape_test.go`, `z-nile/go/internal/cmd/lessons/lessons.go`, `z-nile/go/internal/cmd/lessons/lessons_test.go`, `z-nile/skills/zz-execute/SKILL.md`, `z-nile/skills/zz-rules/SKILL.md`, `taste.md`, `z-nile/README.md`

## Findings
None.

## Code checks
- **Correctness**: Verified `ParseHarvest`, `findingNum`, `Sources`, `Uncovered`, `Unattributed`, `validSteps`, `Check`, and `recursProblem` in `z-nile/go/internal/cmd/lessons/lessons.go`. `isQuestionEntry` and `isReviewEntry` fail closed on mismatched refs (`questions.md F1`, `design-review-001 Q1`) and duplicates; `findingNum` strips `Q` or `F` so `Sources` sorts `Q2` before `Q10`; `Check` exempts only `questions.md` entries from the `item.Reviews` existence check and from `tree.Skills` for `erred host` while enforcing `(erred ...)` presence, rejecting `upstream host`, `erred host` with lessons and no upstream, `host/` lessons, `erred host` on review findings/notes, `erred none` with upstream or lessons, and `when: build` lessons on design steps. Verified downstream consumer `z-nile/go/internal/cmd/dream/dream.go:329` consumes `questions.md Q<n>` via `lessons.ParseHarvest`. Independently ran `go test -v ./internal/cmd/lessons/...` (pass), `go vet ./internal/cmd/lessons/...` (clean), `gofmt -l internal/cmd/lessons` (empty), `ZN_ROOT="$PWD" go -C z-nile/go test -count=1 -v ../../.trackers/z-nile/issues/active/c0667/acceptance/question_escape_test.go` (3/3 tests + 12/12 subtests pass, 43.8s), `./zn check c0667` (pass), and `z-nile/check.sh --affected` (`GATE PASSED (affected)`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned empty. Pass.
- **Weak tests**: `TestQuestionsEscapeHarvest` (`t.Parallel()`) covers R1–R4 with positive and negative assertions (mismatches, duplicates, numeric sort, `Uncovered`, `Unattributed`, `erred host` on review/note/question, `host/` lesson, ungrouped entry, `when: build` on design step, `recurs:` on `questions.md Q3`), with no wall clock or randomness. `acceptance/question_escape_test.go` exercises the compiled `zn lessons` binary black-box on isolated temp fixtures. Pass.
- **Design adherence**: Implementation matches `c0667.md` Design R1–R5 with zero deviations. Scope matches `./zn capture c0667` (the `| none` escape value was added via `idea-review-001.md` F1 / `idea-refute-001.md`). Pass.
- **Unreviewed design check (`c0667`, `risk: normal`, no `design-review-NNN.md`)**: `c0667` is human-approved (`approval.md`, 2026-12-19), narrowly scoped to `internal/cmd/lessons` and two skill files, carries explicit behavioral rules R1–R5 with `Mutants: mutants.md`, grounded unknowns E1–E3, `Overrides: none`, and black-box Go acceptance tests (one per AC1–AC3 plus hygiene for AC4). No `Level:` raise warranted.
- **Architecture rules (`zz-arch`)**: Go only (standard library only, no CGO, `gofmt -l` empty, `go vet` clean), pure functions over text/data, single reader for `harvest.md` (`internal/cmd/lessons`), guards fail closed with actionable error messages naming item, file, ref, and rule. Pass.
- **Performance**: Zero new git calls, file reads, or processes; O(lines + entries). Pass.
- **Repository safety**: No guard files touched (`fence.luau`, `fence.sh`, `git-hooks/`, `ac.sh`, `repo-fence.spec.luau`, `fencerules.luau`, `pickman_signal_jail`, `sigguard`). Unit tests are pure in-memory; acceptance tests run under `TMPDIR` in `z-nile/.cache`, `pickman_signal_jail`, `fixture@example.invalid`, and isolated git config. Pass.
- **Everything in the first round**: Full diff, tests, skills, and design reviewed in round 1.
- **Lessons**: `./zn lessons harvest questions escape review` returned `(none)`; no existing lessons violated.
- **Ruling line in the diff**: No `shipped:` or `Ruled (user, ...)` lines added. Pass.
- **Bounded commands**: No unbounded processes, `nohup`, `setsid`, or bare `lune run` added; `check.sh` runs `go test -timeout 120s` under `pickman_signal_jail`. Pass.
- **Regressions and Overrides**: `Overrides: none`; no promoted acceptance specs modified; existing review-finding and note rules remain intact. Pass.
- **Mutants**: Skipped per `origin/main:z-nile/settings.toml` (`[gate] mutants = "suspended"`). Pass.
- **Comprehension goldfish / Evidence verification / Code simplification**: All verification log claims confirmed by direct re-execution; diff is minimal (+39 lines in `lessons.go`, +137 in `lessons_test.go`, +6/-4 in skill docs) with no dead code or unnecessary indirection. Pass.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no entry applies. Pass.
- **Taste**: Checked `taste.md`; aligns with Go-only tooling (`f0512`) and all other rulings. Pass.

## Judged criteria (final mode)
none

Verdict: approve
