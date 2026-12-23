# Trace: R0398

Commit: fc751a98a9d29932813b83239c45d4d3448c19f2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0287:P1: c0117/control-cli.spec.luau proves an orphan's death with absentAfter(grandchild-orphan, 5): a file must be gone within 5 s of wall clock, the same load-sensitive shape c0279 found in dispatch-cli.spec.luau (where it failed under load, 4 of 8 runs red at load 47 to 97). control-cli is the slowest spec in the gate (905 s). Found during c0279's prep, outside its scope (the user scoped c0279 to every load-sensitive case in dispatch-cli). What should happen: control-cli proves a process's death by the process (c0279's deadWithin, kill -0 polled on a bounded wall clock), never by a file's absence after a fixed sleep, and stays green on a loaded machine. | .trackers/z-nile/issues/active/c0287/c0287.md:21 | .trackers/z-nile/issues/active/c0287/check.sh:39 | z-nile/tests/lib/fakecli.luau:336 |
| c0287:P2: Evidence from another session (2026-11-08, landing c0273 at load 58 to 99): control-cli.spec's late-push case (line 587) failed when its 10 s poll for `late.lua` on the fixture origin ran out. The other fixed-delay waits in c0117's specs outside dispatch-cli: control-cli `absentAfter` at line 648 and polls at lines 415 and 582, and `trackerstate` line 354. Each is in scope here: every wait in c0117's specs outside dispatch-cli (c0279's file) proves its event by the event itself on a bounded wall clock, and stays green on a loaded machine. | .trackers/z-nile/issues/active/c0287/c0287.md:21 | .trackers/z-nile/issues/active/c0287/check.sh:39 | z-nile/tests/lib/fakecli.luau:336 |
| c0287:AC1: the 7 dead modes (`late`, `orphan`, `waitreview`, `slowreview`, `waitplain`, `silenttool`, `quietreview`) are removed from `z-nile/tests/lib/fakecli.luau` and have zero callers in `z-nile/tests/` and `z-nile/go/`. | .trackers/z-nile/issues/active/c0287/c0287.md:62 | .trackers/z-nile/issues/active/c0287/check.sh:39 | z-nile/tests/lib/fakecli.luau:336 |
| c0287:AC2: all 22 remaining modes in `z-nile/tests/lib/fakecli.luau` are unique with zero duplicates, and the `models` preflight handler, `FAKE_DELAY` guard, `ghdir=` log line, and `stop`/`cap`/`push`/`tool` mode bodies stay intact. | .trackers/z-nile/issues/active/c0287/c0287.md:72 | .trackers/z-nile/issues/active/c0287/check.sh:41 | z-nile/tests/lib/fakecli.luau:336 |
| c0287:AC3: `c0287`'s `acceptance/` folder is Go-only and `gofmt`-clean, and `z-nile/tests/lib/fakecli.luau` passes `stylua --check` and `selene`. | .trackers/z-nile/issues/active/c0287/c0287.md:81 | .trackers/z-nile/issues/active/c0287/check.sh:43 | z-nile/tests/lib/fakecli.luau:336 |
| c0287:AC4: (none) | .trackers/z-nile/issues/active/c0287/c0287.md:358 | .trackers/z-nile/issues/active/c0287/check.sh:43 | z-nile/tests/lib/fakecli.luau:336 |
| c0287:AC5: (none) | .trackers/z-nile/issues/active/c0287/c0287.md:361 | .trackers/z-nile/issues/active/c0287/check.sh:43 | z-nile/tests/lib/fakecli.luau:336 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/lib/fakecli.luau | c0287:P1, c0287:P2, c0287:AC1, c0287:AC2, c0287:AC3 |
