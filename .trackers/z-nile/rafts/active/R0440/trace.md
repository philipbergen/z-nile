# Trace: R0440

Commit: 69f8cdbb1de666bd67d3e36a79027112c872f914

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0132:P1: tests/run's jail sweeper was killed with signal 9 during the full gate of tracker.sh done R0035 (2026-10-22), on a machine running several other worktrees' suites; no process of the run was left and the repository was unchanged; the retry passed. Find what sends the SIGKILL (a spec signalling a reused pid in its own sandbox, or the OS under memory pressure) and make the runner tell the two apart. |  |  |  |
| c0132:AC1: when the sweeper dies of a signal, the report names the launcher's pid, the run's top process and whether it lives (`alive`, including a probe the jail refuses, or `gone`), and the specs' group (the sweeper's own pid). On macOS the refused-probe case must have run jailed in this check (its marker is cleared before the spec runs). |  |  |  |
| c0132:AC2: the report says whether the watchdog lives (`alive (pid <p>)` or `gone`), lists every other process still in the specs' group with its command line, and reads them by the Design's table, all before the group is stopped; a group it can't read is `watchdog ?; group unread; reading: unread, no conclusion`; the group is still stopped afterwards. |  |  |  |
| c0132:AC3: the report says when (local time) and how many seconds after the specs started the sweeper died, and the memory the OS saw then (percent free and swap used on macOS, `?` where they can't be read). |  |  |  |
| c0132:AC4: a launcher without `PICKMAN_REAP_SWEPT=1`, or whose command exits rather than dying of a signal, prints no report and keeps its exit status (128+n, or the command's own). |  |  |  |
| c0132:AC5: the runner gives its launcher its own pid as `PICKMAN_REAP_TOP` and unsets it for the specs. |  |  |  |
| c0132:AC6: the testing skill's Sweeper bullet says how to read the report (the watchdog is outside the jail; `watchdog alive` with processes listed: the sweeper's pid alone; `watchdog alive` with nothing left: the whole group from inside the jail, or the pid alone once the specs had ended; `watchdog gone` with nothing left: the whole group from outside; `?`: unread) and to file a follow-up defect referencing c0132 with the whole report (and, for an inside reading, narrow the spec by seconds against the slowest-first schedule). |  |  |  |
| c0132:AC7: in real jailed runs on macOS (a fixture checkout under `.cache`, run from check.sh, outside the jail), the report reads a spec's group signal as `watchdog alive; 0 other …; reading: the whole group was signalled from inside the jail, …`, a spec's signal to the sweeper's pid while it keeps running as `watchdog alive; <n ≥ 1> other …; reading: the sweeper's pid alone was signalled`, and a group signal from outside as `watchdog gone; 0 other …; reading: the whole group was signalled from outside the jail`. Its own `kill -KILL -- -<group>` goes only to a group above 1 that holds the fixture's runner; `check.sh` names no guard and only paths that exist from `z-nile/` or are built from `$top` and `$fx`. Off macOS there is no jail and it checks nothing. |  |  |  |
| c0132:AC8: OC1: the next time a run fails with "the jail's sweeper was killed", its `tests/run: who:` report reads who was signalled (the sweeper's pid alone, the whole group from inside the jail, or from outside), with the memory free, and the spec files in flight when the specs still run (the pid-alone reading; the inside reading lists none, because the group signal killed them all); file a follow-up defect referencing c0132 with the whole report, name the sender (narrowing an inside reading's spec by its `<secs>s after the specs started` against the slowest-first schedule), and fix or fence it (Scope decisions 2026-10-26 and 2026-11-16; c0167 was withdrawn into c0132). |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/lib/fence.luau |  |
| z-nile/tests/lib/fencerules.luau |  |
