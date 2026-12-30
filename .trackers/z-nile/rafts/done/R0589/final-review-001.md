# Review 001: R0589 (final mode)
Inputs: commit 08968e6169 (top code commit ecc7151e5e), git diff origin/main...HEAD, R0589.md, d0848.md, guesses.md, decisions.md, d0848/check.sh, d0848/acceptance/withdrawn_hang_test.go, taste.md, z-nile/README.md (Avoid), z-nile/settings.toml

### F1 [medium] Case 2 schedules full-history withdrawn git log on every non-deletion commit, and Case 3/4 skip retry after failure
Where: z-nile/go/internal/trackerindex/index.go:278-320, z-nile/go/internal/trackerindex/index.go:1555-1571
Evidence:
1. After a cold start converges at `sha1` (`idx.withdrawnSHA == sha1`), a non-deletion commit `sha2` lands on `origin/main` (either a code-only commit hitting Case 3 `treeSkips` at `index.go:293-306`, or a non-deletion tracker edit hitting Case 4 `tryIncrementalRebuildLocked` at `index.go:308-319`). Neither Case 3 nor Case 4 updates `idx.withdrawnSHA` (unlike `idx.doneAtSHA = fast.MainCommitSHA` in `tryIncrementalRebuildLocked` at `index.go:2030`). On the next overlay/bus tick, `Get` enters Case 2 (`index.go:279-282`) and calls `idx.maybeScheduleWithdrawnLocked(fast.MainCommitSHA)`, which sees `idx.withdrawnSHA (sha1) != sha2` and launches a full-history `git log --diff-filter=D` (28,147 lines, 1.4-3.7s) and clones `Snapshot` (resetting `unitsOnce` / `/api/units` ETag), even though zero tracker files were deleted.
2. Conversely, if `sha1`'s withdrawn scan failed (`idx.withdrawnFailedSHA == sha1`) and `sha2` is a non-deletion commit hitting Case 3 or Case 4, `Get` does not call `maybeScheduleWithdrawnLocked(sha2)` until an unrelated overlay delta hits Case 2, contradicting R6 ("`Invalidate()` or a new `mainSHA` retries") on direct `Get()` calls after `sha2`.
Critique: This stems from the build-time deviation adding `maybeScheduleWithdrawnLocked` to Case 2 without coordinating Cases 3 and 4. Simply removing the Case 2 call would break `Invalidate()` retry on the same `mainSHA`; unconditionally calling `maybeScheduleWithdrawnLocked` in Cases 3 and 4 would make the spurious full-history scan happen immediately on every code commit.
Consequences: Advancing `idx.withdrawnSHA` in Cases 3 and 4 is only valid when `idx.withdrawnSHA == prevMainSHA` (proving withdrawn stubs were already current at `prevMainSHA`, and Case 3/4 guarantees zero tracker deletions occurred between `prevMainSHA` and `fast.MainCommitSHA`). When `idx.withdrawnSHA != prevMainSHA` (cold scan in flight or prior SHA failed), `withdrawnSHA` must not advance; instead, scheduling `fast.MainCommitSHA` ensures R6 retries immediately on the new `mainSHA`. Lock order (`idx.mu -> withdrawnMu`) stays unchanged.
Recommendation: Add a helper `syncWithdrawnOnNonDeletionLocked(prevMainSHA, newMainSHA string)` called in Case 3 (`treeSHA == idx.snap.Key.TrackerTreeSHA`) and Case 4 (when `tryIncrementalRebuildLocked` succeeds): under `idx.withdrawnMu`, if `prevMainSHA != "" && idx.withdrawnSHA == prevMainSHA`, set `idx.withdrawnSHA = newMainSHA` (avoiding any `git log` spawn); otherwise, if `idx.cfg.AsyncWithdrawn`, schedule `newMainSHA` via the shared worker-scheduling helper. Add two unit tests in `z-nile/go/internal/trackerindex/withdrawn_test.go`: (1) after cold convergence at `sha1`, a non-deletion code commit `sha2` (Case 3) followed by `Invalidate()` + `Get()` (Case 2) triggers zero additional withdrawn scans; (2) after a failed scan at `sha1`, a non-deletion commit `sha2` retries the scan on `Get()` without `Invalidate()`.
Erred: zz-execute
Upstream: z-design

### F2 [low] Dead write-only fields `idx.withdrawn`/`idx.withdrawnCut` and duplicated worker-scheduling logic
Where: z-nile/go/internal/trackerindex/types.go:555-556, z-nile/go/internal/trackerindex/index.go:1555-1571, z-nile/go/internal/trackerindex/index.go:1637-1638,1664-1703
Evidence: `idx.withdrawn` and `idx.withdrawnCut` are written at `index.go:1637-1638`, `1678-1679`, `1689-1690`, and `1702-1703` and are never read anywhere in `z-nile/go/internal/trackerindex/`. In addition, `requestWithdrawnLocked` (`index.go:1664-1676`) duplicates the exact `withdrawnMu` / `withdrawnTarget` / `withdrawnRunning` / `withdrawnWg.Add(1)` / `go idx.runWithdrawnWorker(mainSHA)` block from `maybeScheduleWithdrawnLocked` (`index.go:1555-1571`).
Critique: Unread struct fields suggest a second cache path that does not exist, and two separate goroutine-spawn sites risk diverging in `withdrawnClosed` / `withdrawnWg` discipline during future edits.
Consequences: none (both fields are unexported and unread; `Snapshot.Withdrawn` and `Snapshot.WithdrawnCut` are the sole live views).
Recommendation: Delete `idx.withdrawn` and `idx.withdrawnCut` from `Index` and their four write pairs, and factor the single-flight scheduling check into one helper called by both `maybeScheduleWithdrawnLocked` and `requestWithdrawnLocked`.
Erred: zz-execute
Upstream: none

## Checks summary
- **Design check (unreviewed `normal` ticket)**: Checked against zz-review Design mode (capture fidelity, Steelman, Producer/Consumer/Lifecycle Matrix, E1-E5 bounded experiments including stub-fixture sanity check E3, Behavioral rules R1-R9, Avoid list, Taste, `guesses.md` G1, `decisions.md` D1-D2). Design is sound and scoped cleanly; no level raise needed.
- **Correctness & Evidence**: Ran `ZN_PROOF_CACHE=off zn check d0848` (PASS 3/3: AC1, AC2, AC3), `pickman_signal_jail -- go test -race -count=1 ./internal/trackerindex ./internal/livecmd` (PASS: `trackerindex` 6.3s, `livecmd` 5.9s), `gofmt -l`, `go vet ./internal/trackerindex ./internal/livecmd`, `go run ./cmd/sigguard .` (clean), and `z-nile/check.sh --affected` (GATE PASSED).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on `check.sh` and `acceptance/**` lists only `A .trackers/z-nile/issues/active/d0848/acceptance/watch.txt` (generated by `zn finish`); `check.sh` and `acceptance/withdrawn_hang_test.go` are untouched.
- **Weak tests**: `acceptance/withdrawn_hang_test.go` and `withdrawn_test.go` test real `znlive` + `git` shim behavior under `-race` with negative/blocking assertions; missing non-deletion advance cases covered by F1.
- **Design adherence & Architecture**: Opt-in `Config.AsyncWithdrawn`, `defer idx.Close()`, lock-free `Stats()`, strict `idx.mu -> withdrawnMu` lock order, stdlib-only Go, one-line doc comments on exported identifiers, goroutine owner/exit comments present, `trackerfmt.ParseWithdrawn` single reader preserved.
- **Performance**: Cold start and deletion advances no longer block `idx.mu`; spurious non-deletion re-scan flagged in F1.
- **Repository safety & Bounded commands**: All fixtures run in `t.TempDir()` / `.cache/d0848-check.XXXXXX` with `@example.invalid` commits under `pickman_signal_jail`; `withdrawnScanTimeout = 60s` bounds background scans; no guards weakened.
- **Regressions & Overrides**: `Overrides: none`; no promoted acceptance specs edited.
- **Mutants / Lessons / Ruling lines / Avoid / Taste**: `mutants` and `lessons_harvest` suspended in `origin/main:z-nile/settings.toml`; `reworks: f0617` present; no ruling lines added; no Avoid or `taste.md` conflicts.

## Judged criteria (final mode)
none

Verdict: changes
