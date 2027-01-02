# Trace: R0634

Commit: b0b456a104518c70a722d95ac22e17b05b76a8b5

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
| c0083:AC1: `zn affected --suite harness/game/all/changed` partitions projects in registry order, maps paths by location, honors `--base`, and exits 2 on bad or missing values. |  |  |  |
| c0083:AC2: `z-nile/check.sh --suite` narrows `harness`/`game`, runs `--full --suite changed` per touched suite with full static stages for root configs, keeps `--suite all` and `--affected --suite changed` bare, and exits 2 on invalid values, `--project`, or `--slow`. |  |  |  |
| c0083:AC3: `zn watch-check` refuses watch files that cross suites naming spec and path, and passes on the real tree. |  |  |  |
| c0083:AC4: on the real tree a game change selects zero tooling specs and a tooling/root change selects zero game specs. |  |  |  |
| c0083:AC5: promotion routes by project home (never by item type) and `watchmap.SuiteOf` agrees with `watchmap.ForSuite` for every registered project. |  |  |  |
| c0083:AC6: `z-nile/skills/zz-test/SKILL.md` documents suites, `--suite`, `watch-check` crossings, and when both suites run, and `z-nile/skills/zz-rules/SKILL.md` keeps Merging as bare `--full`. |  |  |  |
| c0083:AC7: no promoted spec changes outside `z-nile/tests/acceptance/c0083/` (`Overrides: none`). |  |  |  |
| c0083:AC8: None. |  |  |  |
| c0083:AC9: None (no Studio change). |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh |  |
| z-nile/go/internal/cmd/affected/affected.go |  |
| z-nile/go/internal/cmd/affected/affected_test.go |  |
| z-nile/go/internal/watchmap/context.go |  |
| z-nile/go/internal/watchmap/suites.go |  |
| z-nile/go/internal/watchmap/suites_test.go |  |
