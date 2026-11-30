# Trace: R0199

Commit: 9f02516d13f3976088299f9e8976699aa0a2bf66

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0083:P1: Two kinds of spec live in one suite: |  |  |  |
| c0083:P2: **game specs**, for the code that ships (`src/`): `tests/unit`, `contract`, `integration`, `scenario`, `place`, `runtime` and the game issues' promoted acceptance specs (`f`/`d` ids); |  |  |  |
| c0083:P3: **harness specs**, for the tooling around it: the tracker CLI, the gate (`scripts/check.sh`), the spec runner and its guards, setup and the build. That's `tests/tooling` and most chores' promoted acceptance specs (c0001, c0008, c0053, c0058 and others). |  |  |  |
| c0083:P4: Today `scripts/affected` sends any change under `scripts/` or `tests/lib/` to a full run of both. A tracker-only change runs every game spec. A game change runs every harness spec too, whenever the gate falls back to a full run. And `check.sh --full` (the Stop hook's and `done`'s gate) always runs both. The harness specs are the slow ones (fixture clones, nested runs, jailed runs), so game work pays for them on every gate. |  |  |  |
| c0083:P5: The user wants (2026-10-04): "put all the build/tracker related tests in a separate test suite and set up so that it doesn't run unless files in the tracker/build harness is being changed", "and vice versa": the game suite doesn't run unless game files change. |  |  |  |
| c0083:S1: Decide each spec's suite by where it lives: for example `tests/harness/` (moved from `tests/tooling` and the chores' `tests/acceptance/c*`) and `tests/game/`, or a header tag. Promotion (`tracker.sh done`) must then route a chore's acceptance specs to the harness side and a feature's or defect's to the game side. |  |  |  |
| c0083:S2: Map the paths each side owns: harness = `scripts/`, `tests/lib/` runner and guard files, `tracker/templates`, `.claude/skills`?, `rokit.toml`, hooks, `setup.sh`; game = `src/`, `default.project.json`, the game test libraries. Decide the shared paths (`tests/lib/t.luau`, `.luaurc`, `selene.toml`), where a change must still run both. |  |  |  |
| c0083:S3: `scripts/affected` and `check.sh` select per suite (`--suite harness/game/all`, or by changed paths), including `--full`: "full" then means every spec of each affected suite. Something must still run both: decide when (a nightly or manual `--all`, `done` of a raft that touched both, a change to shared paths). |  |  |  |
| c0083:S4: Watch the interactions: `done` runs the full gate after promotion (R0026 c0074); the Stop hook's gate; raft `check.sh` RC0 lines (`check.sh --full`); the gate spec scan (repo-fence), which reads every spec file; the test-selector graph. |  |  |  |
| c0083:AC1: `suites.of` names z-nile the harness suite and each game project the game suite (an unlisted one the harness); `projects` lists one suite's projects in registry order; `changed` names the suites a change touches by location (a game home's files the game's, every other path the harness's, a tracker document none, the union over every path); and for every path every watch list on the real tree names, it contains that spec's suite. |  |  |  |
| c0083:AC2: `suites.of` and `watch.forSuite` agree for every registered project. |  |  |  |
| c0083:AC3: `lune run z-nile/affected -- --suite harness/game/all/changed` prints the project names of that choice (`changed` for the paths given, or for the branch's change and `--base`), none for an untouched change, and exits 2 on a bad or missing value. |  |  |  |
| c0083:AC4: `check.sh --suite harness/game` runs one suite's projects alone in `--plan`, `--full` and `--affected`; `--full --suite changed` is every spec of each touched suite with today's static stages plus theirs, and `--affected --suite changed` is the bare gate; a bare gate and `--suite all` are the same in every mode; a bad value, `--project` or `--slow` beside it exits 2 before any tool runs. |  |  |  |
| c0083:AC5: a watch file that names the other suite's path fails `watch-check` naming the spec and the path; the real tree has none. |  |  |  |
| c0083:AC6: on the real tree a game change selects no tooling spec and a tooling change no game spec. |  |  |  |
| c0083:AC7: zz-test names the suites, `--suite`, the watch-check rule and when both suites run. |  |  |  |
| c0083:AC8: no promoted spec changes outside c0083's folder (Overrides: none). |  |  |  |
| c0083:AC9: promotion routes an item's acceptance specs by its project, not by its type. |  |  |  |
| c0083:AC10: Merging still runs a game pull request's clean-clone bare `--full`. |  |  |  |
| c0083:AC11: None. |  |  |  |
| c0083:AC12: None (no Studio change). |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/affected.luau |  |
| z-nile/check.sh |  |
| z-nile/lib/context.luau |  |
| z-nile/lib/suites.luau |  |
