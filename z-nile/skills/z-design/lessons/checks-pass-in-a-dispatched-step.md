---
title: A check that runs promoted specs is proven in a dispatched step's environment too
when: design
tags: [check-sh, dispatch, environment]
from: c0302 design review 001 F1
check: Do this item's checks pass under `ZN_DISPATCH=1` with `z-nile/bin` first on `PATH` (d0298's `dispatched` helper), is any spec they run known to be red there, and does that spec's fix depend on this item? When a run has to leave the step's variables out, does the design give the command that does it (the variables unset, `z-nile/bin` off `PATH`), so that every Phase 1 and implementation step can run where z-code runs?
---
A raft runs interactively or under `./zn dispatch`, and a dispatched step's environment reaches the specs a check.sh starts. A spec that is red only there makes the check unpassable headless, and no edit can clear it because check.sh is sequestered.

**Why:** c0302 design review 001 F1: its check ran `c0008/done-order`, which fails one case in a dispatched step's environment on main. d0298 fixes that and depends on c0302, so on the dispatched path the two waited on each other.

**How to apply:** run the checks once in the dispatched environment during prep and record it. If a spec is red there for a reason another item owns, start that run without the step's variables and say so, with a control that shows the red.

**Note** (c0286 prep, 2026-11-15): stripping only the step's `ZN_DISPATCH*` and `ZN_PUBLISH_*` variables is not enough for a spec that starts a nested `./zn dispatch` in a fixture (`c0117/dispatch-cli`, `control-cli`, `tests/tooling/dispatch-guards`). With `z-nile/bin` still first on `PATH` and `ZN_REAL_GIT` set, the fixture's dispatch took the wrapper `z-nile/bin/git` as its real git, the wrapper called itself without end, and the run exhausted the machine's processes twice (about 8,800 of 10,666). Strip `ZN_REAL_GIT`, `ZN_REAL_GH` and every `z-nile/bin` entry of `PATH` too, check `command -v git` first, and watch `ps -ax | wc -l` while the suite runs.

**Also:** d0297 design review 001 F2: E7 and two implementation steps said "outside a dispatched step (an interactive session, or the merge's gate)". A dispatched raft has no such session, and the merge's gate comes after `done`. The fix was a committed script (`experiments/nostep.sh`) that unsets d0298's `STEP_VARS` and drops `z-nile/bin` from `PATH`, run in prep on the prototype and on `main` alike.

**Note** (R0161 final-review-001 F3, 2026-11-28): a change under `z-nile/go` puts `go test ./...` in the affected gate, and two things keep RC0 red there. In a dispatched step, `internal/host` fails on the git wrapper (its environment drops `ZN_REAL_GIT` and keeps `z-nile/bin` on PATH). Under any `check.sh`, `ac.sh`'s fence sets `core.hooksPath` through `GIT_CONFIG_KEY_n`, which beat `TestInitRunsNoGlobalHooks`'s control until d0477. And the step's inherited CPU limit (1800 s) can stop the gate before it ends. Run a Go-touching raft's `check.sh` in prep through `f0459/experiments/nostep.sh`, and say in the design where `done` can pass.
