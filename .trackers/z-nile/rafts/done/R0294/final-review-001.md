# Review 001: R0294 (final mode)
Inputs: c7a16a2754860c2ec183ed2d0a48ca438c4dc3fe (layer c0545 finished as 2815345f7ca54f32bdf26cfb8f3bcec6aaffd1c1; the two commits above it are tracker-only), origin/main fa9e71953 (fetched with `./zn sync --fetch`; merge base b4736cbbe, and main moved only tracker files since then). Read: R0294.md, c0545.md, guesses.md (G1 to G10), mutants.md, check.sh and the four acceptance specs plus narrow.py, design-review-001/002 and their refutes, harvest.md, `git diff origin/main...HEAD` (89 files), trace.md (filled in this round).

Reviewer model: claude-opus-5-5 (`./zn model final-review --for R0294`). The builder's model is recorded as a guess (claude-sonnet-5-5), so this is not a same-model review.

## Code checks

- **Correctness**: I ran `./zn check R0294` and got 3/3 PASS: RC0 project gate `--affected`, RC0 c0545 checks (5/5), and RC0 promote-check, in 3:13 wall. z-nile's Luau specs are suspended (c0581, G10), so the gate skips specs that did not change. Because of that I ran the specs this diff can turn red by name with `ZN_LUAU_SPECS=run`: restack-guard, autospend-cli, kzone, c0441 real-watches and watch-trace, runner-children-env, watchrewrite, c0581 suspend and runner-suspended, c0521 cli-parity and go-hygiene, c0466 preflight, c0120 check-paths, c0371 check-paths-homes, c0523 commit-finish-restack-salvage-done and c0520 proc-fsx. Result: 104 passed, 0 failed, 16 files. I also ran `go test` for internal/cmd/{check,done,finish,restack,salvage,deliveryutil}, internal/proc, internal/host and cmd/zn: all ok. `gofmt -l` printed nothing.
  - I traced each removed branch in my head. `ac.sh` `check` now prints a plain `FAIL` for 75 and `finish` returns 1. In Luau, done, finish, land, check, restack and salvage now take their ordinary red path. Restack keeps the tip unpushed with `state.red` set, so the restack-guard sub-case's push-nothing assertion holds. In watchcmd, the fast suite falls through to the red-suite `fail` (watchcmd.luau:1188), and the slow tier falls through to its failure path. `tests/run.luau`'s outermost block now builds only the bounded.pl call, and the subject, branch and head variables are still read. `check.sh`'s outermost block is the kzone guard (unchanged, still skipped for `--plan`), `set +e`, the direct bounded call and `code=$?`. The Go side mirrors each of these, and the Go tests check that a raw `exit 75` check is code 1 for check, done and finish.
  - The design's G4 exemption still holds: `origin/main:.trackers/z-nile/issues/d0426/check.sh` is still blob 521a2936e4d039c5c5baf89ee2607a255cbe45c7.
- **Sequestration**: the three-dot name-status diff lists only `A .trackers/z-nile/issues/active/c0545/acceptance/watch.txt`. It holds 33 paths, and every one is a source or helper this layer changed: no spec, tracker file or doc. It is the watch map `./zn finish` generates (lesson zz-review/finish-watch-is-generated), not an edit to a sequestered file. No check.sh or acceptance spec changed.
- **Weak tests**: the new and rewritten cases have negative and positive halves:
  - restack-guard: exit 1, the `check.sh failed` text and the layer-1 remote unchanged, then `--abort` keeps the worker's commit.
  - runner-suspended: the measure row count is unchanged for a run that skips everything and grows for a run that runs something.
  - watchnet: settle "1", the red-suite text, no "did not start", and the remote ref unchanged.
  - The kzone "no zprint" case is now hermetic: PATH is a fixture bin holding only `awk`.
  - One gap: R3 for Luau done, finish, land, check and salvage rests on a token scan (F4).
- **Design adherence**: every bullet of "What is removed" is in the diff, and everything in "What stays" stays (kzone.sh, the three `ZN_GATE_QUEUE = "off"` promoted fixtures, go-migration.md, netfix's stub). One deviation adds scope: G8 extends the removal to the Go port (c0520 to c0523) and the c0521 and c0581 promoted specs, which landed after prep. It is recorded with alternatives, and it widens the work rather than cutting it. G9 (three test-only `GIT_CONFIG_GLOBAL` lines in internal/host) is recorded with a reason. The Go removal leaves the lock primitive behind (F2) and three stale comments (F1).
- **Architecture rules**: the change only deletes code and narrows callers. No new requires or dependency edges, Logic purity is untouched, and the Go and Luau engines stay parallel (the usage text is removed from both `main.luau` and `stateutil/render.go`).
- **Performance**: there is no per-frame or tick code. The only runtime effect is that gates and spec runs no longer wait on a machine-wide lock, which is the goal. The kernel-zone guard still refuses at 10,000,000 before every gate run except `--plan`.
- **Judged criteria**: none. c0545 has no Judged or Observed criteria, and the trace rows AC6 and AC7 say so as vacuous.
- **Repository safety**: no spec, check.sh or script in the diff writes outside a `.cache` fixture:
  - concurrency, watchnet and removal's CLI case use trackerfix and netfix fixtures.
  - removal's ac.sh case sources ac.sh at the real top. That goes through `pickman_fence_all` and runs only `sh -c 'exit 75'`.
  - kzone's fixture bin is under `.cache/kzone-spec`.
  - The guards are untouched: `tests/lib/fence.luau`, `lib/fence.sh`, `lib/git-hooks/`, ac.sh's fence lines and repo-fence.spec all have no diff. The one ac.sh hunk removes only the 75 branch.
  - I went through the "Caught only by review" list and found nothing.
- **Everything in the first round**: the whole diff is judged above. The findings below are all of them.
- **Lessons**: `./zn lessons` searches I ran: sequestration/watch.txt, absence scan, comment, removal, override promoted, Go parity. F1 repeats zz-test/absence-scans-cover-every-form, and F4 touches zz-test/source-text-pins-read-the-code. The harvest's lessons (z-design/old-stops-join-the-new-one, zz-test/absence-scans-cover-every-form, zz-test/source-pins-name-what-the-design-names, and four one-offs) come from the design rounds and are filed as design-phase lessons. None is a restated finding.
- **Ruling line**: the diff adds no `shipped:` line and no `Ruled (user, …)` line.
- **Bounded commands**: the diff starts no `nohup`, no `setsid`, no `alarm` around lune, and no bare `lune run` in a check.sh. The probes the Verification log reports (E3) ran through `./zn run`. My own python edits of trace.md ran through `./zn run --time 60`.
- **Regressions and the Overrides check**: every promoted spec the diff changes is on c0545's `Overrides:` line:
  - pinned by AC4's narrow.py: c0466/preflight, c0120/check-paths, c0441/watch-trace;
  - added in execution under G8: c0521 gatequeue-cmd (deleted), cli-parity, go-hygiene, c0581 suspend, runner-suspended.
  - I read the five G8 hunks line by line. Each removes exactly the gate-queue case, target or guard entry. runner-suspended swaps the `ZN_GATE_QUEUE=off` stderr line for a check of the measure row bounded.pl appends, with both directions asserted. All of them pass. c0545 is a chore, so it may change them in its own raft.
- **Mutants**: mutants.md has a row for each of R1 to R6, and every named case fails on an assertion. The rows for R1 (check.sh and tests/run), R2, R3 (ac.sh, restack, watch net), R4, R5 and R6 are each plausible and recorded as killed. The R3 rows leave out one plausible mutant (F4).
- **Comprehension goldfish**: d0426's captured prose survives as advice, as G5 decided: zz-test SKILL.md:114 and the lesson's How to apply keep "one gate at a time on the machine, subagents included", "the gate once" and "never rerun a gate when nothing changed". The Non-goal holds: kzone.sh is unchanged. Each fix from design-review-001/002 is in the code: the check.sh block has no comment between `set +e` and the call, the restack sub-case is rewritten as designed, and watchnet pins the 75-is-red path.
- **Evidence verification**: the Verification log's claims match what I observed: 3/3 for R0294, 5/5 for c0545, the named specs green with `ZN_LUAU_SPECS=run`, the Go tests passing, and the d0426 blob. "Mutants ... all killed" cites mutants.md's table. I did not rerun the mutants because none of the rows is in doubt.
- **Code simplification**: see F2 and F3.

## Trace
I filled trace.md from the committed skeleton (commit line 2815345f7, the finished layer). `./zn trace R0294 --check` prints `ok: R0294`, with no stale line. The substance holds:
- Each design cell points at the section that answers its claim.
- AC1 to AC5 cite their `check "ACn:` line and a named spec case.
- AC3 and AC4 have no source line of their own: AC3 is documentation, and AC4's hunks live in the overridden specs. Their code cells say so in words.
- AC6 and AC7 are the "None." of Judged and Observed, marked vacuous.
- Every changed source file names the claims it serves, and the G9 host tests name AC5 (the static gate that finish runs).

### F1 [low] Three Go doc comments still promise exit 75 after its handling was removed
Where: z-nile/go/internal/cmd/check/check.go:14, z-nile/go/internal/cmd/deliveryutil/checks.go:21, z-nile/go/internal/cmd/restack/restack.go:30
Evidence: check.go:14 reads "Run executes `./zn check <id>` and returns its exit code (preserving 75 on lock-held)". checks.go:21 says RunCheck "streams bash <item.Dir>/check.sh preserving exit 75". restack.go:30 lists "(0, 1, 3, 75, or 137)". After this diff, RunCheck returns 1 for every red check (checks.go:45-48), and check_test now asserts that a check exiting 75 returns 1. The same layer fixed the matching comments in done.go, finish.go and salvage.go ("(0 or 1)"), which shows these three were simply missed. AC1's absence scan reads only Luau engine files, so nothing caught them.
Critique: a reader of the Go port is told the opposite of what the code does, and the next person who ports a caller may bring the 75 branch back from the comment. The tempting fix is to edit the three comments and stop there.
Consequences: a comment fix alone leaves the Go tree unguarded by any absence scan. AC1's scan is sequestered and cannot be widened in execution.
Recommendation: reword the three comments to what the code does now: check "returns 0 or 1", RunCheck "streams ... check.sh: true on exit 0", restack "(0, 1, 3 or 137)". In the same commit, run `git grep -nE '\b75\b|lock-held|not started' -- z-nile/go/internal/cmd` and reword any other leftover, and record the sweep in the Verification log. No spec change is needed.
Lesson: zz-test/absence-scans-cover-every-form
Erred: zz-execute
Upstream: none

### F2 [low] The Go port of the queue lock stays as dead code with no recorded decision
Where: z-nile/go/internal/proc/flock.go:16-209, z-nile/go/internal/proc/bounded.go:16-18, z-nile/go/internal/proc/timing.go:1
Evidence: `git grep -nE "AcquireLock|QueueLock|LockOptions|ErrLockHeld|ErrStarterGone|ExitLockHeld" z-nile/go` finds no caller outside internal/proc. Its only production caller was internal/cmd/gatequeue (origin/main gatequeue.go:599, 692, 768), which this diff deletes. What is left:
- flock.go's comments still describe "the queue lock".
- `ExitLockHeld = 75` stays in bounded.go. Its comment was edited to "matching bounded.pl", but bounded.pl has no 75.
- timing.go's package doc still says "exclusive flock queue locking".
- The code is kept alive only by proc_test.go:138 and the promoted c0520/proc-fsx.spec.luau.

G8 says "Remove the Go implementation and its exit-75 handling and tests", and no guess records keeping these 200 lines.
Critique: this is a judgement call in the diff with no guess. The machine-wide lock primitive and its exit 75 survive the chore that removed the machine-wide lock, and `ExitLockHeld = 75` is exactly the cross-cutting code that lesson a-moved-caller-keeps-its-cross-cutting-rule warns about. The tempting fix is to delete flock.go.
Consequences: deleting flock.go turns the promoted c0520/proc-fsx.spec.luau red. That needs a new `Overrides:` entry and a narrowed hunk in that spec, plus a guess, just as G8 did for c0521. Keeping it needs a guess and comments that stop calling it the queue's lock.
Recommendation: decide by guess (Tier 2) and record it.
- (a) Delete flock.go, `ExitLockHeld`, `ErrStarterGone` and proc_test's AcquireLock case. Narrow c0520/proc-fsx.spec.luau to drop its lock section, and name it on the Overrides line under G8. Run proc-fsx and `go test ./internal/proc`.
- (b) Keep it as a generic flock primitive, and reword flock.go:16-19 and 50, bounded.go:16 (move `ExitLockHeld` to flock.go, or drop the "matching" claim) and timing.go:1 so nothing says "queue".

(a) matches G8's own wording and the captured Solution's "all callers ... tests".
Erred: zz-execute
Upstream: none

### F3 [low] RunCheck's exit-code return, and salvage's runAffectedSpecs code, are now discarded by every caller
Where: z-nile/go/internal/cmd/deliveryutil/checks.go:24-49; callers check.go:36, done.go:191, finish.go:179, restack.go:517, salvage.go:278; z-nile/go/internal/cmd/salvage/salvage.go:313 and :731; z-nile/engine/salvagecmd.luau:305 and :499
Evidence: after the 75 branches went, every RunCheck caller writes `ok, _, err := deliveryutil.RunCheck(...)`, and RunCheck can only return 0 or 1 in that slot (checks.go:45-48). The same goes for salvage's `specOK, _, specErr, ...` (Go) and `specOk, _, specErr` (Luau).
Critique: the middle return existed only to carry 75. Keeping it invites a future caller to branch on it again. The tempting fix is to leave it for parity.
Consequences: dropping it changes five Go call sites and one Luau and one Go signature. Behaviour and Luau/Go parity are unchanged, because both sides lose the same value.
Recommendation: make `RunCheck` return `(bool, error)` and `runAffectedSpecs` return `(bool, string?)` (Luau) and `(bool, string, error)` (Go), and update the callers. The existing check, done, finish and restack Go tests and restack-guard cover it.
Erred: zz-execute
Upstream: none

### F4 [low] R3 for the Luau done, finish, land, check and salvage callers is proved only by a scan for the old names
Where: .trackers/z-nile/issues/active/c0545/c0545.md (Rules R3, "the rest by the token scan"); acceptance/removal.spec.luau:60-90; mutants.md R3 rows
Evidence: AC1's scan forbids the tokens `NOT_STARTED` and `exitIfNotStarted`. Suppose someone adds `if sh.lastCode == 75 then process.exit(75) end` after the failed `checks.runCheck` in z-nile/engine/cmd/finish.luau:122. That mutant passes removal.spec, watchnet.spec, restack-guard and every AC5 spec: no Luau spec runs finish, done, land, check or salvage against a check or gate that exits 75. The Go side has those cases (check_test, done guards_test, finish_test). Exposure is low, because ac.sh's `finish` turns a failed check into 1 before it reaches these callers, but nothing pins it.
Critique: the scan proves the names are gone, not the behaviour. That is the gap the lesson names: a pin that forbids a thing misses it written another way. The tempting fix is a wider word list.
Consequences: widening the sequestered scan is not open in execution. A behavioural case per caller costs a fixture each.
Recommendation: no change to c0545's sequestered files. Add one row per caller to mutants.md for the literal-75 mutant, with the result "survives (pinned in Go only; Luau reached only through ac.sh, which returns 1)", so the table says what is left to review. Name that gap in harvest.md as a design lesson, if it is not already covered by zz-test/source-text-pins-read-the-code.
Lesson: zz-test/source-text-pins-read-the-code
Erred: z-design
Upstream: zz-review

## Judged criteria (final mode)
- None: c0545 has no Judged criteria.

Verdict: approve
