# Review 002: R0637 (final mode)
Inputs: commit 1b85fce8eca09d60bac0265d8656732fee1ba861 (layer finish, fixes for round 1) / ba4fa1d8148aa7e9ff3b3c24769e18630dd8991d (HEAD), round 1's code at 4d5c7a0ea895137b49992d4cc0df36820bd5dbff, `git diff 4d5c7a0ea895 1b85fce8ec -- z-nile` (the fix delta), `git diff origin/main...HEAD`, `final-review-001.md`, `final-refute-001.md`, `trace-001.md`, `f0884.md`, `f0884/check.sh`, `f0884/acceptance/`

## Round 2 summary (delta-only, c0666)
- **Trace**: re-filled from `zn trace R0637` (`Commit: 1b85fce8ec…`). Code cells now cite where the fixes landed (`index.go:122-141` Close, `index.go:296-375` persist and background rebuild, `index.go:1952-1954` withdrawn-worker persist, `disksnap.go:77-199` decode and load). `zn trace R0637 --check --file …/trace.md` reports `ok: R0637`; no stale lines.
- **Correctness**: `ZN_PROOF_CACHE=off zn check f0884` passed 4/4 (AC1–AC4, AC4 includes `go test -race` on `internal/trackerindex` and `internal/livecmd`). Following the d0426 kernel-zone guidance, I ran targeted specs, not the gate. Round 1 ran `z-nile/check.sh --affected` on code that differs only by the fix delta, and the raft's `check.sh` runs it again at merge. I read each fix against lock order: `persistSnapshot` takes only `diskWriteMu`, and every caller calls it outside `idx.mu` and `withdrawnMu`. `Close` persists after both `rebuildWg.Wait()` and `withdrawnWg.Wait()`. The withdrawn worker persists only after `idx.mu.Unlock()`. I found no new lock-order or race defect.
- **Mutants of the fix delta** (I ran them on a scratch copy of `z-nile/go` under `.cache/.tmp/`, each through `zn run --time 300`, with targeted `go test -count=N -run`):
  - C, putting back the `!hit` guard: KILLED (`disksnap_test.go:474`, "DiskWrites … = 0, want 1").
  - D, removing the `lastPersistedSnap` dedupe: KILLED (`disksnap_test.go:491`, "= 2, want 1", 5/5 runs).
  - E, disabling the parent-dir symlink refusal: KILLED.
  - F, dropping `O_NONBLOCK`: SURVIVED. I accept this: it closes a Lstat→open race that no deterministic test can reach, and the new FIFO case proves the Lstat non-regular branch.
  - A, removing the withdrawn-worker persist: SURVIVED.
  - B, the full revert of round 1's F3 code: SURVIVED.
  - G, dropping the `cur := idx.snapPtr.Load()` re-read: SURVIVED.
  - A, B and G are the basis of F1 below.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**' …` lists only `A .trackers/z-nile/issues/active/f0884/acceptance/watch.txt`, the ticket watch map that `zn finish` writes (zz-test skill, Capture). `check.sh` and `acceptance/f0884_test.go` are unchanged.
- **Weak tests**: see F1.
- **Design adherence**: see F2 (the Design text still describes the code before the fixes).
- **Other Code checks, delta only**: no new findings from Architecture rules, Performance, Repository safety, Ruling line, Bounded commands, Overrides, Mutants, Avoid list or Taste.
  - Architecture rules and Performance: the fixes add no allocations on the request path and no subprocess.
  - Repository safety: the new tests use `t.TempDir()`/`setupSWRTestRepo` fixtures and `gittest`, and add no signal or kill calls.
  - Ruling line: no ruling lines were added.
  - Bounded commands: nothing unbounded was added.
  - Overrides: `Overrides: none` still holds, since no promoted spec was touched.
  - Mutants: `mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
  - Avoid list and Taste: nothing new applies.
  - Lessons: harvest is suspended.

Acceptance audit: f0884 pass — `acceptance/watch.txt` is the only acceptance/ change against origin/main. It is the watch map that `zn finish` writes from the layer's changed source files; no spec, fixture or `check.sh` was edited.

## Round 1 answers
- final-review-001 F1 (LoadDiskSnapshot parent symlink, O_NONBLOCK): **accepted, fixed**. `disksnap.go:125-135` checks `Lstat(filepath.Dir(path))`: a missing parent returns `(nil,false,nil)`, and a symlink or non-directory parent returns `(nil,false,err)` without unlinking anything. `disksnap.go:155` adds `O_NONBLOCK`. The new cases at `disksnap_test.go:318-343` kill mutant E.
- final-review-001 F2 (persist skipped on `hit == true`): **accepted, fixed**. `index.go:365` now reads `if snap != nil`. `TestBackgroundRefresh_PersistsAfterSyncGetHitAndDedupes` kills both the old guard (C) and the removal of the dedupe (D).
- final-review-001 F3 (Close/withdrawn ordering): **the code fix is accepted**, at `index.go:140`, `index.go:302-310` and `index.go:1952-1954`. **The test is re-raised as F1**: it cannot fail on round 1's code.
- final-review-001 F4 (missing boundary and decode tests): **accepted, fixed**. It adds the oversized sparse file (`disksnap_test.go:350-365`), `DecodeDiskSnapshot` over the cap, crafted inner-schema and nil-snapshot payloads behind a valid header and SHA-256, the invalid `WriteDiskSnapshot` names, and `t.Fatalf` on encode errors.

### F1 [medium] F3's fix has no test that can fail: the withdrawn-worker persist, the Close reordering and the `cur` re-read all survive as mutants
Where: z-nile/go/internal/trackerindex/disksnap_test.go:495-551 (`TestAsyncWithdrawn_PersistsWithdrawnStubsAcrossRestart`); code at z-nile/go/internal/trackerindex/index.go:140, 302-310, 1952-1954
Evidence: each mutant below ran on a scratch copy with `go test -count=3 -run TestAsyncWithdrawn_PersistsWithdrawnStubsAcrossRestart`, and each one passed:
- Mutant A deletes `if withdrawnChanged && updated != nil && !idx.isWithdrawnClosed() { idx.persistSnapshot(updated) }`.
- Mutant B is A plus moving `idx.persistSnapshot(idx.snapPtr.Load())` in `Close` back to before the withdrawn shutdown, which is exactly round 1's code.
- Mutant G replaces `cur := idx.snapPtr.Load()` in `persistSnapshot` with `cur := snap` (the old overwrite-order behaviour). It passed that test, `TestBackgroundRefresh_*` and `TestIndexClose_*` (`-count=3`).

The test has two weaknesses:
- Its wait loop at `disksnap_test.go:516-522` has no failure on timeout.
- It calls `idx1.Close()` before checking the disk.

So `Close`'s final flush writes the withdrawn-populated `snapPtr` in every variant, because `lastPersistedSnap` differs from it. The restart assertion therefore proves only "Close flushes", which round 1's code already did. The crash-safety case, F3(b), goes unproved: after the async withdrawn scan converges, a SIGKILL must leave the stubs on disk. So does the rule that an older snapshot never overwrites a newer published one.

Critique: the refute says "verified with `zn check f0884`" and counts F3 as fixed with a test. But removing any of the three F3 changes leaves every suite green, so a later refactor can silently drop the withdrawn persist or the `cur` guard. The tempting fix is to add a `time.Sleep` before `Close`. That still leaves `Close` masking the result.

Consequences: checking the disk before `Close` means the test must wait deterministically for the withdrawn publish and its persist. The wait should poll `LoadDiskSnapshot(snapPath, repo)` for the f0010 stub with a deadline that fails the test (`t.Fatalf` on timeout), not a silent fallthrough. Reading the file while the index is still live is safe, because `WriteDiskSnapshot` renames atomically. The `cur` guard needs a deterministic unit case that does not race two goroutines, and it can call `persistSnapshot` directly from the package test.

Recommendation: in `disksnap_test.go`:
1. In `TestAsyncWithdrawn_PersistsWithdrawnStubsAcrossRestart`, make the wait loop `t.Fatalf` on timeout. Before `idx1.Close()`, assert that `LoadDiskSnapshot(snapPath, repo)` returns a snapshot whose `Withdrawn` holds `f0010`. This kills A and B.
2. Add `TestPersistSnapshot_NeverOverwritesNewerPublished`. Build an `Index` with `SnapshotPath`, take two distinct snapshots `s1` and `s2` (for example, `cloneSnapshotWithWithdrawn` of one built snapshot with different cuts), `idx.snapPtr.Store(s2)`, call `idx.persistSnapshot(s1)`, then assert that the file decodes to `s2`'s `WithdrawnCut` and `DiskWrites == 1`. Call `idx.persistSnapshot(s1)` again and assert `DiskWrites` stays 1. This kills G.

Re-run mutants A, B and G to show all three are KILLED, and record it in the Verification log. This needs no change to `check.sh` or `acceptance/`.
Erred: zz-test
Upstream: zz-review

### F2 [low] The Design's rules 3 and 6 and the Verification log still describe the code before round 1's fixes
Where: .trackers/z-nile/issues/active/f0884/f0884.md:43, :46, :166-168
Evidence:
- Rule 6 (`f0884.md:46`) still says `runBackgroundRebuild` persists on "`err == nil && !hit && snap != nil`". It says `Close()` "waits for `rebuildWg.Wait()`, then calls `idx.persistSnapshot`". It does not mention the withdrawn-worker persist, or that `persistSnapshot` writes the current `snapPtr` rather than its argument.
- Rule 3 (`f0884.md:43`) still says the file is opened "with `os.O_RDONLY|syscall.O_NOFOLLOW`", with no parent-directory check.
- The Verification log (`f0884.md:166-168`) has no entry for the round 1 fixes.

The code now does the opposite of rule 6 at `index.go:365`, and differs from it at `index.go:140` and `index.go:1952-1954`.

Critique: `f0884.md` moves to `done/` as the record of how the snapshot behaves. A reader or a later mutants table built from rule 6 would bring back the `!hit` bug that round 1 fixed. The refute file records the reasons, but the Design text is what later work reads.

Consequences: none beyond the text. The fix is documentation inside the ticket's own document (not `check.sh` or `acceptance/`), so it changes no spec.

Recommendation: update rules 3 and 6 in `f0884.md` to describe the code as fixed:
- Rule 3: the parent-directory `Lstat` refusal, and `O_NONBLOCK`.
- Rule 6: persist on every non-nil background result; `persistSnapshot` writes the current `snapPtr` under `diskWriteMu`; the withdrawn worker persists on change; `Close` flushes after both waits.

Append a Verification log line for the round 1 fixes and the mutant re-runs from F1.
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
- none: `f0884` has no Judged or Observed criteria, and trace rows `f0884:AC5` and `f0884:AC6` are vacuous.

## Open to the human
This is the settling round: round 2 is the code maximum for a `risk: normal` raft.
- final-review-002 F1: the test for round 1's F3 fix cannot fail. Mutants A, B and G survive, so the withdrawn persist, the `Close` ordering and the overwrite guard are unproven, though the code itself reads correct. Answer: add the disk check before `Close` and the direct `persistSnapshot` ordering case described in F1's Recommendation, then re-run the three mutants. Decision: require that test work before landing, or accept landing with the F3 code proven only by reading.
- final-review-002 F2 (low): the Design text (rules 3 and 6) and the Verification log are out of date with the fixed code. Answer: update them in `f0884.md`. Decision: fix before landing or accept as is.

Verdict: changes
