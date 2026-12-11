# Review 001: R0280 (final mode)
Inputs: HEAD bafd032ab (top layer finish b7d6de2f3) against origin/main (`git diff origin/main...HEAD`: `z-nile/go/internal/cmd/busy/busy.go`, `z-nile/go/internal/cmd/skills/skills.go`, d0586 bookkeeping); d0586.md (Problem, Solution, Non-goals, Short note, Defect checklist), guesses.md G1-G3, check.sh; `skills.RENAMED` and `skills.MOVE_MARK` in `z-nile/engine/skills.luau` (the "c0115 rename map" block); trace.md.

Checks run: key-by-key comparison of Go `RenamedSkills` (concatenations evaluated by a script) against the Luau `skills.RENAMED`: 11 keys, identical keys and values, the six joined keys evaluate to make-issue, ticket-prep, ready-raft, launch-raft, execute-raft, stop-raft; `skillsMoveMark` evaluates to `.claude/skills/testing/SKILL.md`; `gofmt -l` (nothing), `go vet ./...` (ok), `go test -count=1 ./...` in `z-nile/go` (all ok); `./zn check d0586` (AC1 PASS, 1/1); c0115 absence, freeze, skills and lessons specs (44 passed, 0 failed); `./zn trace R0280 --check` (ok after filling); `git diff --find-renames=100% --name-status origin/main...HEAD` over check.sh, acceptance and `z-nile/tests` paths lists nothing (sequestration holds, no spec edited, no exemption added); `./zn lessons --check` ok.

## Findings

### F1 [low] The trace tooling cannot account for skills.go, one of the two changed source files
Where: `z-nile/lib/watch.luau:60` (`watch.isSource` returns false for any path containing `/skills/`), used by `z-nile/engine/front.luau:362` to build the skeleton's `## Source files`.
Evidence: `git diff origin/main...HEAD --name-only` lists `z-nile/go/internal/cmd/skills/skills.go`, but `./zn trace R0280` prints only `busy.go`; citing `skills.go:37` or `skills.go:743` in trace.md makes `./zn trace R0280 --check` report "was not changed by this stack". So the trace's code cells and Source files rows name only `busy.go:22`, although the S1 outcome (error prefix) and the `RenamedSkills` keys live in `skills.go:37-47` and `skills.go:743,757,775,787`. The directory name `cmd/skills/` is read as a skill folder.
Critique: this is a limit of the tool, not a defect of the stack, and it is the same path-prefix blind spot that let c0547's `skills.go` escape the watch net in the first place. The author will be tempted to rename the Go package, or to exempt the file; neither belongs in this raft.
Consequences: none for this raft; any fix is a change to `watch.isSource` (it would also change watch lists and the affected-spec selection), which is a separate ticket's design.
Recommendation: no change in R0280. The verdict below counts `skills.go` as reviewed from the diff directly (all hunks read: six joined keys, four stderr prefixes). The owner may want the `isSource` rule narrowed to skill folders (a `SKILL.md` home), outside this raft.
Erred: none
Upstream: none

## Substance
- Problem P1 / Solution S1 / AC1: the two failing cases of absence.spec ("no live file names an old skill", "no code or spec names a path through a .claude/skills link") now pass (6 passed, 0 failed); `skills.go` error output names no old skill (`skills: %s` at lines 743, 757, 775, 787; line 515 already said `skills: %s`); `busy.go:22` keeps the freeze mark byte-for-byte and `freeze.spec` (7 cases, plants that exact mark) passes.
- Non-goals respected: no exempt block added or widened, absence spec and every spec untouched, the old-lesson-id rule unchanged.
- Nothing else depends on the old text: `git grep "tracker skills"` outside `.trackers` finds nothing; the only `tracker {name}` is the Luau twin's own `engine/main.luau:486` (untouched); the c0547 parity spec (`parity-cmds.spec.luau:199,207`) compares success lines only (`skills: 1 skills linked`, `skills: 1 skills, one link each, ...`), which are unchanged, so the Luau/Go parity holds. `lessons.go:189` reads `skills.RenamedSkills[name]` by value, unchanged.
- Code checks 1-16: correct (value-identical), no weak test introduced (no test added; the regression guard is the existing red-to-green absence spec and the freeze spec, proportionate for an easy defect), design adherence exact to G2/G3, no performance impact (constants folded at compile time), no repository-safety, bounded-command or Overrides issue (no promoted spec changed; `Overrides: none`), no mutants required (`risk: easy`, no `Mutants:` need beyond the line), no goldfish drift, the Verification log cites real command results that I reproduced, and no extra code or bloat (the 3-line comment in busy.go explains the joined literal).
- Short note judged as design: change is as small as stated, the test proves it, and the Risk line's concern (a typo in a split key) is closed by the key-by-key check above.
- No ticket needs a higher level; d0586 stays easy.

Verdict: approve
