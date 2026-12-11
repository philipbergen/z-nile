# Review 001: R0281 (final mode)
Inputs: HEAD 099101ad8 (code commit cfbec4520), `git diff origin/main...HEAD` against origin/main 182d7c88d; d0583.md, guesses.md, idea-review-001.md, both check.sh files, trace.md.

The healthy login path is fixed: a run that never prompts is no longer failed at 30 s. The new test brings back a load-dependent failure of its own (F1), and the other side of the new rule, that a prompted run is failed, neither works (F2, already so on main) nor has a test (F3).

### F1 [high] The new Go test fails under the same load this ticket is meant to survive
Where: z-nile/go/cmd/zn/front_round6_test.go:290 and :306
Evidence: The case sets `withinOuter = 60 * time.Second`, and its first stub ssh sleeps 3 + 31 = 34 s, which leaves 26 s of wall clock for everything else `zn new issue` does. That is the same call as in the login test, and the reported defect is that under load it ran past 30 s (test total 46-59 s, capture). A load that takes 26 s or more outside the sleep fails this case with `did not end within 1m0s without a prompt`. Unloaded, the whole case took 39.0, 42.6 and 44.8 s in my three runs (41.9 s in the Verification log). With the `/bin/sleep 31` removed it took 11.3 s and passed, and the mutant "fail at `withinBound` whether or not it prompted" was still killed (`did not end within 1.000481417s without a prompt`).
Critique: The capture asks to make this independent of machine load, and the diff adds a second wall-clock bound, much tighter than the 8 minutes the rule itself uses, to the same package. The 31 s only existed to turn the case red against the old 30 s constant, which no longer exists. It also adds about 30 s of serial time to a package the gate limits to 300 s, in both the Go stage and the new spec. The tempting fix is to raise 60 s to 120 s.
Consequences: Raising the bound keeps the 30 s of idle sleep. Removing the sleep means the case can no longer be run red against the old constant; the Verification log already records that red run, and the mutant above keeps the rule guarded.
Recommendation: Delete `/bin/sleep 31`, set only `withinBound = time.Second` in the case and leave `withinOuter` at its package value (see F4), and correct the comment at lines 286-288.
Lesson: zz-test/hold-on-markers-not-sleeps
Erred: zz-execute
Upstream: none

### F2 [medium] A run that does prompt is not failed at the bound: runWithin hangs until the package timeout
Where: z-nile/go/cmd/zn/front_round6_test.go:390-406 (`<-done` at :401); the comment at :361-363
Evidence: I made the stub skip SSH_ASKPASS (the regression this test exists to catch) on a scratch copy. Instrumented, runWithin printed `KILL asked= true elapsed= 30.00197725s` and killed the one pid recorded so far, then the run ended only with `panic: test timed out after 1m40s` (the `-timeout` I gave it; with `-timeout 300s` it panicked at 5m0s). zn retries the push, the next stub ssh loops on the prompt too, and nothing kills it because `<-done` blocks after a single kill pass. The same mutant on `git show origin/main:z-nile/go/cmd/zn/front_round6_test.go` also panics at the timeout, so the defect predates this diff, which rewrote the function and kept it.
Critique: Neither `t.Fatalf` message can print in the one scenario it describes. The comment ("A failed run's stub ssh processes are killed ... and the test fails") and the design's "fails with the same kill-the-stubs cleanup" are not true, and a `go test` panic runs no cleanup, so stubs can be left looping. The tempting fix is to drop `<-done` and call `t.Fatalf` at once, which leaves the zn goroutine and its stubs running.
Consequences: Killing in a loop until `done` is received can signal a pid again after it has been reused, so each pid should be killed once. The loop needs its own limit in case the run is stuck somewhere other than in a stub.
Recommendation: After the bound trips, repeat until `done` or a short limit (say 30 s): re-read the pid files, kill each pid not yet killed, wait 100 ms. Then call `t.Fatalf`. Prove it with the case F3 asks for.
Lesson: zz-test/a-limit-test-fails-fast-without-the-limit
Erred: zz-execute
Upstream: z-design

### F3 [medium] No test covers the prompted side of the rule; removing it entirely passes everything
Where: z-nile/go/cmd/zn/front_round6_test.go:289-320 and :331; z-nile/tests/tooling/login-within.spec.luau:19
Evidence: On scratch copies, both named tests PASS with (a) the `touch .../prompted` line deleted from `sshStub`, and (b) the condition at :390 changed to `if elapsed < withinOuter {`, so a prompt never fails a run. `./zn check d0583` rests on exactly these two tests. The design's red case was "a stub that waits 3 s before its prompt"; the built stub never prompts, and no deviation is recorded.
Critique: The Solution has two halves: elapsed time alone does not fail a run, and reaching the prompt does. Only the first is tested, which is why F2 went unnoticed. The tempting fix is to assert only that the `prompted` file appears, which would pass with F2 still there.
Consequences: runWithin ends in `t.Fatalf`, which a test cannot assert on directly. It needs its waiting part split into a function that returns an error, with runWithin calling `t.Fatalf` on it. The new case must have its own short deadline so a wrong implementation fails quickly rather than at the package timeout.
Recommendation: Add a case whose stub prompts on every attempt (SSH_ASKPASS ignored), with `withinBound` about 1 s, that expects the split-out function to report the prompt failure within a few seconds and every stub to be gone. Add it to the spec's `-run` pattern and `--- PASS` assertions. Check that mutants (a) and (b) above turn it red.
Lesson: zz-test/a-limit-test-fails-fast-without-the-limit
Erred: z-design
Upstream: none

### F4 [medium] The 8-minute outer bound is longer than the gate's 300 s `go test` timeout, so it never applies there
Where: z-nile/go/cmd/zn/front_round6_test.go:355-359; z-nile/check.sh:342
Evidence: The gate runs `go test -count=1 -timeout 300s ./...`. `withinOuter` is 8 minutes, and the comment at :355 and the design's Change line reason from "go test's own timeout is ten minutes". Under the gate, a run that never prompts and never ends panics the whole `cmd/zn` binary at 300 s: no `did not end within ... without a prompt` message and no stub cleanup. Before this diff it was killed and reported at 30 s.
Critique: The new branch is dead code in the main place the test runs. The tempting fix is to raise the gate's timeout, which changes a guard on every package to suit one test.
Consequences: A shorter fixed value brings back some load sensitivity, and the package timeout covers all tests together, not one call (this test makes two calls). Deriving the bound from `t.Deadline()` follows whatever `-timeout` the caller gave; with `-timeout 0` there is no deadline and a fallback value is needed.
Recommendation: Set the outer bound from `t.Deadline()` minus a margin that leaves time for the kill pass (for example 30 s), capped at `withinOuter`, with `withinOuter` as the fallback when there is no deadline; correct the comment. Leave z-nile/check.sh alone.
Erred: z-design
Upstream: none

### F5 [low] The failure message reports time since the run started as time since the prompt
Where: z-nile/go/cmd/zn/front_round6_test.go:390 and :403
Evidence: `elapsed` is `time.Since(start)`, and the message reads `did not end within %v of its prompt`. A run that reaches its prompt at 45 s under load is failed on the next tick and reports "within 45s of its prompt" after about 0.1 s at the prompt.
Critique: It misleads whoever reads the failure. The tempting fix is only to reword it.
Consequences: Timing the bound from the first tick that sees `prompted` instead would add one variable and make the message true; rewording changes nothing else.
Recommendation: Either measure from when `prompted` is first seen, or say "did not end after %v, and its stub had prompted".
Erred: zz-execute
Upstream: none

## Code checks
- Correctness: F1, F2, F5. I ran `z-nile/check.sh --affected` (GATE PASSED, 717 passed, 0 failed, 91 spec files) and `./zn check d0583` (1/1).
- Sequestration: the `--find-renames=100%` diff over tracker `check.sh` and acceptance paths lists nothing. No prep reference is needed.
- Weak tests: F1 (depends on the wall clock), F3 (no case for the failing side).
- Design adherence: the code matches the Change line, except the red case's stub (F3). No captured outcome is dropped by design; F1 leaves load independence incomplete.
- Architecture rules: test-only change in `cmd/zn` and one tooling spec; no product code, requires or dependency edges change.
- Performance: the 100 ms poll with two `stat` calls is negligible. The new case's test time is in F1.
- Judged criteria: none (below).
- Repository safety: the spec writes only its Go build cache under the project home's `.cache/d0583-go`; the Go tests work in temporary fixtures with a stub ssh and an `example.invalid` remote. No guard file is changed.
- Everything in the first round: the whole diff was judged, including results.txt, spend records, the spec's watch file and the trace.
- Lessons: cited on F1, F2 and F3. The raft added no harvest entries to judge.
- Ruling line: the diff adds no `shipped:` or `Ruled (user, ...)` line.
- Bounded commands: the new spec's `go test` runs under the spec runner; the diff starts nothing detached. My mutants ran through `./zn run` on scratch copies under `.cache`, since removed, and no stub processes were left.
- Overrides: `Overrides: none` holds; no promoted spec is changed and the affected gate is green.
- Mutants: not owed (`risk: easy`). The ones I ran: prompt marker deleted (survives, F3), prompt never fails a run (survives, F3), fail at the bound without a prompt (killed), stub ignores SSH_ASKPASS (hangs, F2).
- Comprehension goldfish: the idea review's two points (other checks still apply; a run that never ends still fails) are kept in the Solution and the code; F4 is about how the second one fails.
- Evidence verification: the Verification log's green run and `./zn check` result reproduce. I did not reproduce its red runs on the old code.
- Code simplification: the `prompted` slice with `os.Remove(prompted[len(prompted)-1])` would read more plainly with a local variable; nothing else worth raising.

## Design (no design review: easy short note)
The change is as small as the note says: one test helper, one line in the stub, one new spec, in the two files it names. The Test line proves only the not-prompted side (F3), and the Risk line misses that the gate's timeout is 300 s, not 10 minutes (F4). Guesses G1 and G2 give their reasons. The ticket is still easy: the protected file it touches is a test file, no product code, gate or guard behaviour changes, and every fix above stays inside the same two files, so I raise no level.

## Trace
trace.md is filled and `./zn trace R0281 --check` prints `ok: R0281`. The test cells cite the ticket's check.sh line, because the spec's case name contains `;`, which the trace's `::` form cuts off. d0583:P1 is only partly proven while F1 stands.

## Judged criteria (final mode)
- none: d0583 has no Judged criteria.

Verdict: changes
