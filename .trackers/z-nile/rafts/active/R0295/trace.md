# Trace: R0295

Commit: 9da7d596c123ff61cbafe253e884c60031765324

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0535:P1: The done-tree affected gate ran all 388 z-nile spec files for R0239, whose diff adds only a root README.md and tracker files, although its own `--affected` checks selected no spec. | .trackers/z-nile/issues/active/d0535/d0535.md:34 (root cause 1: --base forkBase hands the selector main's changes) | .trackers/z-nile/issues/active/d0535/acceptance/done-own-diff.spec.luau:122 :: a raft that adds only a root README gates its own diff after main gained code in its blast radius | z-nile/engine/cmd/done.luau:375 |
| d0535:S1: On the done tree, a raft whose diff selects no spec runs no spec, the whole-suite fallback that R0239 hit is removed for that case, and a bounded run that fails names the failing spec as its cause instead of "stopped at the CPU limit". | .trackers/z-nile/issues/active/d0535/d0535.md:44 (Fix 1) and .trackers/z-nile/issues/active/d0535/d0535.md:50 (Fix 2) | .trackers/z-nile/issues/active/d0535/check.sh:12 (AC1, done-own-diff); .trackers/z-nile/issues/active/d0535/check.sh:13 (AC2, bounded-own-status); .trackers/z-nile/issues/active/d0535/check.sh:15 (AC4, runner-failed-recap) | z-nile/engine/cmd/done.luau:375; z-nile/lib/bounded.pl:185; z-nile/tests/run.luau:442 |
| d0535:AC1: `./zn done` gates the done tree with plain `z-nile/check.sh --affected` (no `--base`) after main gained code in the raft's blast radius, both for a raft that adds only a root README and for a raft whose code selects specs. | .trackers/z-nile/issues/active/d0535/d0535.md:45 | .trackers/z-nile/issues/active/d0535/acceptance/done-own-diff.spec.luau:122 :: a raft that adds only a root README gates its own diff after main gained code in its blast radius; .trackers/z-nile/issues/active/d0535/check.sh:12 (runs both cases, the second being the raft whose code selects specs) | z-nile/engine/cmd/done.luau:375; z-nile/go/internal/cmd/done/done.go:548 (Go mirror, no spec: final-review F4) |
| d0535:AC2: `bounded.pl --own-status` keeps a status 1 at or above 90% of the CPU limit as the command's own (status 1, the note, no "stopped at the CPU limit"), still names the limit for 128+SIGXCPU, and without the option status 1 stays the limit's. | .trackers/z-nile/issues/active/d0535/d0535.md:51 | .trackers/z-nile/issues/active/d0535/acceptance/bounded-own-status.spec.luau:59 (with --own-status a status of 128+SIGXCPU near the allowance is still the CPU limit); .trackers/z-nile/issues/active/d0535/check.sh:13 (runs that case with the status-1 case at line 44, whose title has a comma the table cannot quote, and the quiet case) | z-nile/lib/bounded.pl:185; z-nile/go/internal/cmd/run/run.go:205 |
| d0535:AC3: the gate's self-wrap in `z-nile/check.sh`, the spec runner's self-wrap in `z-nile/tests/run.luau` and the watch net's `./zn run` in `reap.NET_SCRIPT` pass `--own-status`. | .trackers/z-nile/issues/active/d0535/d0535.md:52 | .trackers/z-nile/issues/active/d0535/acceptance/own-status-callers.spec.luau:34 (the gate's own bounded run in z-nile/check.sh passes --own-status); .trackers/z-nile/issues/active/d0535/acceptance/own-status-callers.spec.luau:40 (the spec runner's own bounded run in z-nile/tests/run.luau passes --own-status); .trackers/z-nile/issues/active/d0535/acceptance/own-status-callers.spec.luau:47 (the watch net's ./zn run in reap.NET_SCRIPT passes --own-status) | z-nile/check.sh:47; z-nile/tests/run.luau:469; z-nile/engine/reap.luau:359 |
| d0535:AC4: a failing spec run prints `failed: <spec file>` for each failed or unloaded spec file, in file order, on the lines just before its summary, which stays the last line; a passing run prints none. | .trackers/z-nile/issues/active/d0535/d0535.md:56 | .trackers/z-nile/issues/active/d0535/acceptance/runner-failed-recap.spec.luau:73 (a passing run prints no failed: line); .trackers/z-nile/issues/active/d0535/check.sh:15 (runs that case with the failing-run case at line 57, whose title has a comma the table cannot quote) | z-nile/tests/run.luau:442; z-nile/tests/run.luau:929; z-nile/tests/run.luau:1374; z-nile/tests/run.luau:1486 |
| d0535:AC5: zz-test's "Bounded commands" documents `--own-status` and zz-execute says the done gate selects from the done tree's own changes. | .trackers/z-nile/issues/active/d0535/d0535.md:47 and .trackers/z-nile/issues/active/d0535/d0535.md:57 | .trackers/z-nile/issues/active/d0535/acceptance/docs.spec.luau:16 (zz-test's Bounded commands names --own-status and its status-1 rule); .trackers/z-nile/issues/active/d0535/acceptance/docs.spec.luau:22 (zz-execute says done's gate selects from the done tree's own changes) | z-nile/lib/bounded.pl:179 (the comment whose rule the zz-test sentence documents); z-nile/engine/cmd/done.luau:373 (the comment whose rule the zz-execute sentence documents) |
| d0535:AC6: none | .trackers/z-nile/issues/active/d0535/d0535.md:147 (the "none" under Judged; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/d0535/check.sh:16 (the last check command; no line tests a "none", and this cell proves nothing) | z-nile/engine/cmd/done.luau:375 (vacuous: no code implements a "none"; the claim comes from the Acceptance criteria section read whole) |
| d0535:AC7: none | .trackers/z-nile/issues/active/d0535/d0535.md:150 (the "none" under Observed; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/d0535/check.sh:16 (the last check command; no line tests a "none", and this cell proves nothing) | z-nile/engine/cmd/done.luau:375 (vacuous: no code implements a "none"; the claim comes from the Acceptance criteria section read whole) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | d0535:AC3, d0535:S1 |
| z-nile/engine/cmd/done.luau | d0535:AC1, d0535:P1, d0535:S1 |
| z-nile/engine/reap.luau | d0535:AC3 |
| z-nile/engine/stack.luau | d0535:AC1 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | d0535:AC1 |
| z-nile/go/internal/cmd/done/done.go | d0535:AC1 |
| z-nile/go/internal/cmd/done/landing_test.go | d0535:AC1 |
| z-nile/go/internal/cmd/reap/reap.go | d0535:AC3 |
| z-nile/go/internal/cmd/run/run.go | d0535:AC2 |
| z-nile/go/internal/cmd/run/run_test.go | d0535:AC2 |
| z-nile/lib/bounded.pl | d0535:AC2, d0535:S1 |
| z-nile/tests/run.luau | d0535:AC3, d0535:AC4, d0535:S1 |
