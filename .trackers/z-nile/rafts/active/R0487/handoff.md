## 2026-12-25, c0300, step

### Decided and why
- Implemented the design in `c0300.md` verbatim (`layercommits.go`, detached-HEAD rebase with `--reapply-cherry-picks --empty=keep` and `KeepsCommits`, `settledProvenance` scoping, `continueRun` emptied checks via `guardutil.ParseLayer` and `<git-dir>/rebase-merge/onto`, and the 3 restated rules).
- Fixed trailing-newline splitting in `ChangeKey` (`strings.TrimSuffix(patch, "\n")`) after `TestChangeKeyIgnoresRenamePathsAndSectionOrder` caught an extra empty line on the last section.
- Adapted `.trackers/z-nile/issues/active/c0300/acceptance/restack_test.go:728-729` (AC4) from `./zn restack R0010` to `zn restack R0010` to match landed commit `53bbc03a6d` (`c0734`), recorded as build guess `G1` (`check.sh` and `Overrides:` unchanged). Final reviewer must audit with an unfenced `Acceptance audit:` line.

### Done and left
- Done: all production edits, unit tests, 4 regression tests, restated rules, `G1` guess, `go test`/`go vet`/`gofmt` passing, AC1/AC2/AC3/AC5 passed under `./zn check c0300`, AC4 passed directly under `go test` (`4.78s`). `mutants.md` skipped because `z-nile/settings.toml` sets `mutants = "suspended"`.
- Left: restart host `znlive` (or run outside the outer sandbox), re-run `./zn check c0300` (5/5), run `./zn finish c0300`, run `./zn trace R0487` and final review (with `Acceptance audit:` for `G1`), and finish `R0487`.

### Key files
- `z-nile/go/internal/cmd/restack/layercommits.go`
- `z-nile/go/internal/cmd/restack/layercommits_test.go`
- `z-nile/go/internal/cmd/restack/restack.go`
- `z-nile/go/internal/cmd/restack/restack_test.go`
- `z-nile/go/internal/cmd/restack/plan.go`
- `z-nile/go/cmd/zn/main.go`
- `z-nile/skills/zz-rules/SKILL.md`
- `.trackers/z-nile/issues/active/c0300/acceptance/restack_test.go`
- `.trackers/z-nile/issues/active/c0300/guesses.md`

### Tried and failed
- Re-running `./zn check c0300` after the AC4 adaptation failed on AC2 with `znlive pool-exec: refused error: context canceled` because `znlive` exited when `/Users/philipbergen/code/pickman/.cache/bin/zn` was replaced (`daemon.log`). Subsequent `./zn check c0300` runs fail with `signal-jail: signal confinement could not be enforced on macOS` because this outer sandbox cannot autostart `znlive`.
