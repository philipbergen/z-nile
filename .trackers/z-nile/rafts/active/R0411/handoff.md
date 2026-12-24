## 2026-12-22, d0328, step

### Decided and why
- Stopped and escalated to human (`questions.md` + `BLOCKED:` PR comment on #1566) without editing the sequestered `.trackers/z-nile/issues/active/d0328/check.sh`.
- `d0328/check.sh` line 34 uses `grep -qE -- "^--- PASS: ${want#^}" "$log"`, while lines 48–49 pass `'^TestD0328AC1_SpendMeasuresWorktreeClaudeSession$'` and `'^TestD0328AC2_SessionSpanAndRunningMapOnlySlashAndDot$'`. Stripping only the leading `^` leaves the trailing `$`, so the regex never matches Go's actual `--- PASS: <name> (<duration>)` output even when the tests pass.

### Done and left
- Done:
  - Opened layer 1 (`R0411/1/d0328`) and draft PR #1566.
  - Added `TestClaudeProjectDir` in `z-nile/go/internal/cmd/guardutil/guardutil_test.go`, confirmed it failed red for the expected assertion reasons (trailing `/` and unmapped `.`).
  - Added `claudeFolderReplacer` and `claudeProjectDir(home, cwd string) string` in `z-nile/go/internal/cmd/guardutil/sessionread.go`, and updated `SessionRunning` and `SessionSpan` to call `claudeProjectDir(h, normCwd)`.
  - Ran `./zn check d0328`: AC1 test `TestD0328AC1_SpendMeasuresWorktreeClaudeSession` printed `--- PASS: ... (1.18s)`, AC2 test `TestD0328AC2_SessionSpanAndRunningMapOnlySlashAndDot` printed `--- PASS: ... (0.03s)`, and AC3 hygiene passed (`gofmt`, `go vet`, `sigguard`, `guardutil`/`spendutil`/`spend` tests).
  - AC1 and AC2 were reported `FAIL` solely because of the trailing `$` bug in `d0328/check.sh:34`.
- Left:
  - Fix the sequestered `d0328/check.sh` (via human decision/rework on `check.sh`), re-run `./zn check d0328` (expect 3/3 PASS), build `mutants.md`, `./zn finish d0328`, trace/final-review, and hand off for landing.

### Key files
- `z-nile/go/internal/cmd/guardutil/sessionread.go` (`claudeFolderReplacer`, `claudeProjectDir`, `SessionRunning`, `SessionSpan`)
- `z-nile/go/internal/cmd/guardutil/guardutil_test.go` (`TestClaudeProjectDir`)
- `.trackers/z-nile/issues/active/d0328/check.sh` (lines 34, 48, 49 — sequestered, NOT edited)

### Tried and failed
- `./zn check d0328`: failed on AC1 and AC2 despite `--- PASS:` and `ok znile/internal/d0328accept` because `grep -qE -- "^--- PASS: ${want#^}"` leaves the trailing `$` before ` (<duration>)`.
