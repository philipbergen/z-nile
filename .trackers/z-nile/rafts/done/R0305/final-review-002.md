# Review 002: R0305 (final mode)
Inputs: commit f5f2c9a475 (top layer 54dc36b69d, origin/main 3dc43a1ab); `.trackers/z-nile/rafts/active/R0305/{final-review-001.md,final-refute-001.md,harvest.md,trace.md}`; `git diff cb91e7818f..54dc36b69d -- z-nile/go/internal/cmd/dispatch/times.go z-nile/go/internal/cmd/leadfacts/`

## Round 2 verification
- **F1 (`leadfacts.docVersions` `--reverse`) — closed**: verified `"--reverse"` added to `cli.GitRun` in `z-nile/go/internal/cmd/leadfacts/leadfacts.go:204` and `TestDocVersionsSameSecondOrder` added in `z-nile/go/internal/cmd/leadfacts/leadfacts_test.go:121-173` (commits an unruled `## Open to the human` bullet and its ruling commit at the same `GIT_COMMITTER_DATE` in an isolated `t.TempDir()` repo and asserts `leadtime.OpenSpans` leaves no unclosed span to `end`). Ran `go test -v ./internal/cmd/leadfacts/...` (`TestDocVersionsSameSecondOrder` PASS, 0.66s).
- **F2 (`dispatch.logAttempt` `attempts-since` warning) — closed**: verified `z-nile/go/internal/cmd/dispatch/times.go:101-106` logs `d.warn("dispatch: the attempts-since marker could not be written: %v", err)` when either `os.MkdirAll` or `fsx.ReplaceFile` fails, preserving non-fatal behavior. Ran `go test -v ./internal/cmd/dispatch/...` (PASS).
- **Trace, checks, and hygiene**: `./zn trace R0305 --check` passes (`ok: R0305`; `trace.md` references `54dc36b69d` and all cited lines remain accurate). Ran `./zn check f0532` (6/6 passed), `./zn check f0626` (passed), `gofmt -l` and `go vet` on `internal/cmd/leadfacts` and `internal/cmd/dispatch` (clean), and sequestration check (`git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only the two `A` `acceptance/watch.txt` files). `harvest.md` entries for `final-review-001` F1 and F2 match the round-1 attributions.

No new findings.

## Judged criteria (final mode)
none

Verdict: approve
