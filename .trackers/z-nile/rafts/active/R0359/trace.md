# Trace: R0359

Commit: 46cdb795ea7f52b0732b94f31bd8141f404b7683

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0194:P1: The user, 2026-11-01: "why is mds_stores running, I've added code/pickman to spotlight privacy, are these trees being built somewhere else" and "It needs to be a sub of pickman, like pickman/.tmp/..." and then "change it to .cache/.tmp". |  |  |  |
| c0194:P2: **What happens now.** Temporary trees go to the macOS per-user temp folder (`$TMPDIR`, `/var/folders/<..>/T/`), outside the repository, so excluding `~/code/pickman` from Spotlight doesn't cover them. On 2026-11-01 that folder held: |  |  |  |
| c0194:P3: 61 `tmp.*` folders, 14 GB in all; |  |  |  |
| c0194:P4: 34 of them full repo clones (`repo/`, `gate.log`, `game.rbxl`): agents' experiment and prototype clones made with `mktemp -d` and never removed, some from 2026-10-28; |  |  |  |
| c0194:P5: 26,434 `.luau` files in Spotlight's index, so `mds`/`mds_stores` kept indexing every clone and every suite run in them. The tooling itself also writes there: |  |  |  |
| c0194:P6: the spec runner's per-run temp folder (`z-nile/tests/lib/fence.luau:830`, `pickman-run.XXXXXX`, and it points `TMPDIR` there for every spec); |  |  |  |
| c0194:P7: `./zn`'s remap scratch worktree (`z-nile/engine/main.luau:3084`, `tracker-remap-base.XXXXXX`); |  |  |  |
| c0194:P8: `z-nile/lib/par.sh:34` (`par.XXXXXX`). |  |  |  |
| c0194:P9: **What should happen.** |  |  |  |
| c0194:P10: Every temporary tree the tooling, the gate or an agent makes lives under `.cache/.tmp/`, never in the system temp folder: an agent's scratch clone in the main checkout's (`~/code/pickman/.cache/.tmp/<kind>.<random>`), a run's in its own checkout's `.cache/.tmp/`. |  |  |  |
| c0194:P11: `.cache/` is already ignored by git and inside the user's Spotlight exclusion; `.cache/.tmp/` also gets a `.metadata_never_index` marker and, with c0179, stays out of fseventsd. |  |  |  |
| c0194:P12: Nothing builds a tree outside the repository any more. The skills name `.cache/.tmp/` as the place for an experiment's or prototype's scratch clone; c0189's "scratch clone" wording points there too. |  |  |  |
| c0194:P13: Temporary trees don't pile up: each one is removed when its run or experiment ends, and stale ones (no live process, older than a limit) are found and removed, reported like c0191's reaper. |  |  |  |
| c0194:S1: Ideas from capture; z-design decides. |  |  |  |
| c0194:S2: **One helper** for a fresh temp folder (Luau and sh), for example `<checkout>/.cache/.tmp/<kind>.XXXXXX`, created exclusively and never through a link (like `.cache` writers, c0077). The runner, `./zn` remap and `par.sh` use it. Every `TMPDIR` the runner hands to specs points inside it. |  |  |  |
| c0194:S3: **The jail.** It already lets specs write inside the checkout's `.cache` (not the `.cache` entry itself, review 004 F1), so a run's temp under `.cache/.tmp/` needs no new hole. But the runner today keeps the run's temp deliberately outside `.cache` (`fence.luau:827`: "a spec's `mktemp -d` must land outside .cache", review 004 F2). The prep finds why (for example `.cache` sweeps, the tripwire's `.cache` checks, or specs that list `.cache`), and shows by experiment that `.cache/.tmp/` keeps every guard as tight, or designs the nearest equivalent with the user. |  |  |  |
| c0194:S4: **Agents' `TMPDIR`.** Set it for every session in the repository, for example `setup.sh` writing `env.TMPDIR` into `.claude/settings.local.json`, or a checked-in hook. Then a plain `mktemp -d` from any agent or subagent lands in `.cache/.tmp/` too. Docs: z-design experiments, zz-execute Phase 1, zz-test and AGENTS.md, in the same words. |  |  |  |
| c0194:S5: **Index marker:** `.metadata_never_index` in `.cache/.tmp/` (check it works for a folder, not only a volume root); `./zn`'s board refresh, `sync` and any `.cache` cleanup never remove a live temp tree. |  |  |  |
| c0194:S6: **Cleanup:** removal at the end of each run (as today), and a stale sweep (no process with a working directory inside, older than a limit) at gate start and from c0191's reaper. A one-off sweep of today's `$TMPDIR` leftovers: report them to the user first, since some belong to other sessions. |  |  |  |
| c0194:AC1: Go `z-nile/go/internal/tmp`, `z-nile/go/internal/proc` (`StartID`), and `./zn tmp` make trees only under `<checkout or home>/.cache/.tmp` (refusing a link or file at `.cache`/`.tmp` and writing nothing through it), keep every ancestor `.luaurc` alias and every ancestor Rokit tool out of the trees below (`verify`, from the tree alone, says so), sweep only trees nobody works in (an hour after a dead owner, a day unowned; nothing when it cannot tell), list, without removing, the old trees in the system temp folder, report every tree swept, remove through a physically checked folder, and jail an unguarded-code run in the spec jail's rule set for the clone (the command runs in the tree, with the lists the clone's runner needs, and may write only `/dev`, its `TMPDIR` and the `.cache` folders it names, never the clone's sources or git directory or a `.cache` folder made inside them). |  |  |  |
| c0194:AC2: a plain `mktemp`, `-d` or `-t` in an agent session goes to `TMPDIR` through `z-nile/shim/mktemp`, a template is honoured, and the runner embeds the same text. |  |  |  |
| c0194:AC3: the runner's temp folder is a fresh `pickman-run.*` (with an owner record) under the home's `.cache/.tmp` (or `zp-<hex>/w-<n>/pickman-run.*` when pooled via `testpool`), whose Spotlight marker it writes; the jail lets specs write only that folder in it (the live case returns off the macOS jail; on macOS `check.sh` requires that it ran); the fixture helper refuses a temporary tree and any repository under another `.cache` than the checkout's; a run clears the run folders nothing owns and keeps a live run's; an outer sandbox is accepted only while every `.cache/.tmp` it is asked about (the home's, the checkout's, the main checkout's, `TMPDIR`'s: a pure list) is closed to the specs, the run's own home folder holding nothing but run folders. |  |  |  |
| c0194:AC4: `par.sh`, the gate, setup, `remap`, `deploy-beta` and the runner make no tree by another route (a scan of the tooling), the gate sweeps at its start, the SessionStart hook gives a session `TMPDIR` and the shim (quiet, fail-open), puts only `z-nile/shim` on PATH and that folder holds exactly `mktemp` (so git, gh and `./zn` still run, interactive and dispatched), and `./zn tmp` reaches the command line. |  |  |  |
| c0194:AC5: AGENTS.md, SETUP.md, zz-rules, zz-test, z-design and zz-execute name `.cache/.tmp/` in the same words (a scratch clone, never a `git worktree add`; a prototype worktree under `.worktree/`); `zz-arch` documents `internal/tmp` and `internal/cmd/tmp`; the main checkout's command list names `./zn tmp` and the hook; Merging's clone is made by `./zn tmp new gate`, proved by `./zn tmp verify` and removed by `./zn tmp rm`; unguarded-code runs go through `./zn tmp jail` (from the tree); nothing still sends a clone to `$TMPDIR`. |  |  |  |
| c0194:AC6: the guards, Go-only cutover gate (`./zn reach-check`, `c0524/cutover-tree.spec.luau`, `c0524/gate-and-hooks.spec.luau`), `c0610/cleanup-and-scratch.spec.luau`, `f0616/runner-and-signal-jail.spec.luau`, `c0493/cachepaths-shared.spec.luau`, and surrounding specs stay green (the gate spec, the fixture helper, cache paths, the nested runners, `par.sh`, the gate's own writers, merge rules as edited, the worktree hook cases, `remap`). The live-jail cases (`runner.spec :: the specs can write their own folder and nothing else under .cache/.tmp`, in AC3, and `repo-fence.spec`'s, here) cannot run in a jailed clone; they run in the raft's own gate on the raft branch, before code review. |  |  |  |
| c0194:AC7: None. |  |  |  |
| c0194:AC8: OC1 (user, once, after landing): in a new Claude Code session in the main checkout, `echo $TMPDIR` and `mktemp -d` both name `<repo>/.cache/.tmp/…`; `./zn tmp leftovers` lists the old `/var/folders` trees, and the user decides which to remove (`--remove`). Spotlight (`mds_stores`) stays idle while a gate runs. |  |  |  |

## Source files

| file | claims |
|---|---|
| .claude/settings.json |  |
| pickman/scripts/deploy-beta.luau |  |
| scripts/hooks/session-tmp.sh |  |
| z-nile/check.sh |  |
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/front.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/remap/remap.go |  |
| z-nile/go/internal/cmd/remap/remap_test.go |  |
| z-nile/go/internal/cmd/tmp/tmp.go |  |
| z-nile/go/internal/proc/startid.go |  |
| z-nile/go/internal/proc/startid_darwin.go |  |
| z-nile/go/internal/proc/startid_linux.go |  |
| z-nile/go/internal/proc/startid_other.go |  |
| z-nile/go/internal/proc/startid_test.go |  |
| z-nile/go/internal/testpool/pool.go |  |
| z-nile/go/internal/testpool/profile.go |  |
| z-nile/go/internal/tmp/jail.go |  |
| z-nile/go/internal/tmp/leftovers.go |  |
| z-nile/go/internal/tmp/rules.go |  |
| z-nile/go/internal/tmp/tmp.go |  |
| z-nile/go/internal/tmp/tmp_test.go |  |
| z-nile/lib/par.sh |  |
| z-nile/lib/tmp.sh |  |
| z-nile/scripts/fsevents-meter.sh |  |
| z-nile/setup.sh |  |
| z-nile/shim/mktemp |  |
| z-nile/tests/lib/cachepaths.luau |  |
| z-nile/tests/lib/fence.luau |  |
| z-nile/tests/lib/fencerules.luau |  |
| z-nile/tests/lib/fixture.luau |  |
| z-nile/tests/lib/loops.luau |  |
| z-nile/tests/lib/scratch.luau |  |
