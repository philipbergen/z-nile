# Idea review 001

## Findings

- F1: Solution 1 makes every Go test refuse to start wherever the sandbox cannot be enforced, which would stop ordinary Go tests on unjailed Linux. The incident needs only mutant runs to be jailed, and no non-goal says whether building a Linux jail is in scope.
- F2: The Solution is not the smallest. It stacks a sandbox for all Go tests, injected kill functions, a single kill function, a static gate check and review rules against one escape. A jail on mutant runs plus a refusal of ids of 1 or less at each kill site would close the fatal path, and nothing says what the other layers catch beyond that.
- F3: Solution 4 cannot be judged true or false as written, because "obtain by starting the process itself" has no stated test for grandchild pids, process group ids, the test's own pid or ids read from a file that a child wrote. Existing tests signal `os.Getpid()` and a grandchild pid, so a literal reading would fail tests that may be safe.
- F4: Solution 6 lists a test that signals an unstarted target as "caught only by review", but Solution 4 says the gate fails such a test. Both cannot be true.
- F5: Solution 3 refuses a target id of 1 or less for every group kill, without saying how an id of 0 meant as "my own group" is treated. `stopOwnGroup` in `z-nile/go/cmd/zn/main.go` calls `syscall.Kill(0, SIGSTOP)` on purpose. "Every group kill in the Go port" also leaves out the lifeline script's shell `kill -TERM -$1`, a kill site that the Go function cannot cover.
- F6: "The R0286 checker's leftover state" (Problem 7 and Solution 5) never names the state, so a reader cannot check that it exists or was cleared. Clearing it also does not show that the fatal mutant "cannot run again" if `TestDriveKillsGroup` on R0286's branch still makes the real calls when that raft resumes.
- F7: Solution 6 extends the mutant ban to delete, reset and push guards, but no Problem sentence reports any fault with those.
- F8: The non-goals are weak fences. No proposed work could change what a player sees, so the first excludes nothing. The second is unclear against "every mutant run" being sandboxed, which reads as including Luau mutant runs. Neither one excludes a Linux jail, re-reviewing the rest of R0286, or investigating how R0286's reviews passed this.

## Verdict

revise
