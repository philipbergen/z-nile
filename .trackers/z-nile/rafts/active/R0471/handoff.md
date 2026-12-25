## 2026-12-24, f0423, step

### Decided and why
- Implemented all four parts of `f0423` strictly per Design (tributary scope in `approve`, `rework --lessons` + `ruled` staging exemption + `done` guard + hints in `guess`/`brief.md`, pre-final-review wait for unapproved guesses in `work`, and `mockup/index.html` brief line + skill updates).
- Synced `z-nile/go/internal/cmd/work/z-work.md` to match updated `z-nile/skills/z-work/SKILL.md` so `TestDefaultWorkSkill` passes.
- Stopped without editing sequestered `.trackers/z-nile/issues/active/f0423/check.sh` or `acceptance/f0423_test.go` (zz-execute Hard Rule 3) and escalated in `questions.md` + `BLOCKED:` PR comment.

### Done and left
- Done: all production Go edits (`approve`, `rework`, `lessons`, `done`, `guess`, `work`), 3 updated Go unit tests (`approve_test.go`, `rework_test.go`, `main_test.go`), 6 skill doc updates + `z-work.md`.
- Verified green: all unit tests in `approve`, `rework`, `lessons`, `done`, `guess`, `TestDefaultWorkSkill`, `TestReworkEnvGuards`; `TestF0423AC1`, `AC4`, `AC5`, `AC6` all printed `--- PASS: ...` inside `go test`.
- Blocked/left: sequestered `check.sh:25` (`grep -qE -- "^--- PASS: ${pat#^}"` leaves trailing `$`, never matching ` (X.XXs)`); sequestered `acceptance/f0423_test.go` uses em-dash rework headings (`## W1 — code — ...` instead of `## W1 (code, ...)`) in AC2/AC3 and leaves `f0010` without `f0010.md` before `done --stage` in AC3. After those sequestered bugs are fixed, finish `f0423`, write `mutants.md`, trace, and run final review.

### Key files
- `z-nile/go/internal/cmd/approve/walk.go`, `gather.go`, `run.go`, `approve_test.go`
- `z-nile/go/internal/cmd/rework/lessons.go`, `rework.go`, `rework_test.go`
- `z-nile/go/internal/cmd/lessons/lessons.go`, `done/done.go`, `guess/guess.go`
- `z-nile/go/internal/cmd/work/work.go`, `workread.go`, `z-work.md`, `cmd/zn/main_test.go`
- `z-nile/skills/{z-design,z-work,zz-execute,zz-review,z-approve,zz-rules}/SKILL.md`
- `.trackers/z-nile/issues/active/f0423/check.sh`, `acceptance/f0423_test.go` (sequestered, untouched)

### Tried and failed
- `./zn check f0423`: 0/6 criteria passed solely due to the three sequestered harness bugs above (`AC1`, `AC4`, `AC5`, `AC6` all ran and printed `--- PASS:`).
- Initial `go test` on `internal/cmd/work` and `cmd/zn` failed on `TestDefaultWorkSkill` (unsynced `z-work.md`) and `TestReworkEnvGuards` (expected exit 1 instead of 0 for `--lessons` with no missing rework lessons); both fixed and re-verified green.

## 2026-12-24, f0423, step

### Decided and why
- Kept all sequestered files (`.trackers/z-nile/issues/active/f0423/check.sh` and `acceptance/f0423_test.go`) untouched per zz-execute Hard Rule 3, and did not weaken `trackerfmt.ParseRework` to accept malformed headings.
- Commit `d297daa048` fixed the earlier `check.sh` regex and em-dash headings, so AC1, AC4, AC5, and AC6 now pass, but it replaced the headings with `## W1 (<stage>, <when>, guess <G1|none>)`, which `ParseRework` rejects as a malformed walkthrough suffix (`guess` must be a `- guess: <G1|none>` field line, not inside the heading).

### Done and left
- Done: verified `./zn check f0423` passes 4/6 criteria (AC1, AC4, AC5, AC6 PASS).
- Blocked/left: 4 lines in sequestered `acceptance/f0423_test.go` (lines 247, 289, 299, 335) need `, guess ...` moved out of the heading onto a `- guess: ...` field line. Once fixed on `origin/main` and merged/restacked into `R0471/1/f0423`, run `./zn finish f0423`, write `mutants.md`, build `trace.md`, and run final review.

### Key files
- `.trackers/z-nile/issues/active/f0423/acceptance/f0423_test.go` (lines 247, 289, 299, 335 — sequestered, untouched)
- `z-nile/go/internal/trackerfmt/rework.go` (`reworkHeadingRe`, `reworkWalkRe`, `ParseRework` — canonical parser, untouched)

### Tried and failed
- `./zn check f0423`: 4/6 passed; AC2 failed `line 3: malformed walkthrough suffix ", guess G1"` (`f0423_test.go:254`) and AC3 failed `line 3: malformed walkthrough suffix ", guess none"` (`f0423_test.go:347`).
