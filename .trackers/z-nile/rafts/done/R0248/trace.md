# Trace: R0248

Commit: 0ff84a290515a3f0ff65143a86daa705387291d4

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0441:P1: main.luau is split before it hits the 200-local limit again | .trackers/z-nile/issues/active/c0441/c0441.md:54 (the per-command split); .trackers/z-nile/issues/active/c0441/c0441.md:135 (the gate check that warns before the limit) | .trackers/z-nile/issues/active/c0441/check.sh:13 (`check "AC1:`); .trackers/z-nile/issues/active/c0441/check.sh:16 (`check "AC2:`); .trackers/z-nile/issues/active/c0441/acceptance/split-layout.spec.luau:78 ("main.luau has <= 100 ^local lines and keeps all non-dispatch requires at the top") | z-nile/engine/main.luau:228; z-nile/lib/locallimit.luau:27; z-nile/check.sh:326 |
| c0441:AC1: `z-nile/engine/main.luau` is split into lazy-loaded `z-nile/engine/cmd/<name>.luau` modules and acyclic shared helper modules with `<= 100` `^local` lines in `main.luau`, every non-dispatch `require` at the top of `main.luau`, `<= 150` `^local` lines in every file under `z-nile/engine/`, and preserved CLI command outputs and exit codes. | .trackers/z-nile/issues/active/c0441/c0441.md:54; .trackers/z-nile/issues/active/c0441/c0441.md:57; .trackers/z-nile/issues/active/c0441/c0441.md:96; .trackers/z-nile/issues/active/c0441/c0441.md:110 | .trackers/z-nile/issues/active/c0441/check.sh:13 (`check "AC1:`); .trackers/z-nile/issues/active/c0441/acceptance/split-layout.spec.luau:78 ("main.luau has <= 100 ^local lines and keeps all non-dispatch requires at the top"); .trackers/z-nile/issues/active/c0441/acceptance/split-layout.spec.luau:244 ("lazy loading isolates command modules and preserves command stdout and exit codes") | z-nile/engine/main.luau:228; z-nile/engine/main.luau:476; z-nile/engine/cli.luau:7; z-nile/engine/cmd/sync.luau:1; z-nile/engine/guesscheck.luau:1 |
| c0441:AC2: `lune run z-nile/local-limit` (wired into `z-nile/check.sh` for `z-nile` alongside `--touches z-nile/engine` whole-engine guard injection, protected in `light.PROTECTED.files` with all nine new/extracted guard/gate/trace/rewrite modules, and allowed bare by `guard-bash`) fails with exit 1 naming the file and count when any `.luau` file recursively under `z-nile/engine/` has `> 150` `^local` lines, passes at `150` and with indented locals, and fails closed with exit 2 on an empty or missing directory. | .trackers/z-nile/issues/active/c0441/c0441.md:135 | .trackers/z-nile/issues/active/c0441/check.sh:16 (`check "AC2:`); .trackers/z-nile/issues/active/c0441/acceptance/local-limit.spec.luau:42 ("passes on the real z-nile/engine/ directory"); .trackers/z-nile/issues/active/c0441/acceptance/local-limit.spec.luau:76 ("fails closed on a missing or empty directory (no vacuous pass)"); z-nile/tests/tooling/gate-engine-guards.spec.luau:174 ("fails the gate when the local-limit count is red"); z-nile/tests/tooling/gate-engine-guards.spec.luau:182 ("an affected run that touches z-nile/engine adds the four guard specs, each once") | z-nile/lib/locallimit.luau:16; z-nile/lib/locallimit.luau:27; z-nile/local-limit.luau:48; z-nile/check.sh:223; z-nile/check.sh:326; z-nile/check.sh:395; z-nile/engine/boundcmd.luau:40; z-nile/engine/light.luau:39 |
| c0441:AC3: `zz-arch/main-luau-local-limit` and `zz-arch/engine-main-local-limit` are retired in `z-nile/skills/graduated.tsv` (`./zn lessons --check` passes and `./zn lessons main.luau local` returns neither), all 200-local-limit comments under `z-nile/engine/` are removed, and restated rules in `zz-arch`, `zz-rules`, and `zz-test` match the split engine. | .trackers/z-nile/issues/active/c0441/c0441.md:160 | .trackers/z-nile/issues/active/c0441/check.sh:19 (`check "AC3:`); .trackers/z-nile/issues/active/c0441/acceptance/lessons-and-docs.spec.luau:30 ("retires both local-limit lessons in graduated.tsv and excludes both from ./zn lessons"); .trackers/z-nile/issues/active/c0441/acceptance/lessons-and-docs.spec.luau:59 ("removes all 200-local-limit comments across z-nile/engine/"); .trackers/z-nile/issues/active/c0441/acceptance/lessons-and-docs.spec.luau:93 ("updates restated rules in zz-arch, zz-rules, and zz-test") | z-nile/engine/liveemit.luau:10; z-nile/engine/mergerecords.luau:5; z-nile/engine/lifecycle.luau:9; z-nile/engine/cmd/approve.luau:1 |
| c0441:AC4: `ZN_SPEC_TRACE` in `main.luau` records dispatched commands, `usage`, failing commands, and nested `:`-separated trace directories via `sh.writeReplacing`, is a no-op when unset or empty, and fails closed with exit 2 and zero written files on any relative, `..`, symlinked, missing, empty-segment, or out-of-scope entry. | .trackers/z-nile/issues/active/c0441/c0441.md:183 | .trackers/z-nile/issues/active/c0441/check.sh:22 (`check "AC4:`); .trackers/z-nile/issues/active/c0441/acceptance/spec-trace.spec.luau:27 ("records commands, usage, failing commands, and nested trace dirs; no-op when unset") | z-nile/engine/spectrace.luau:26; z-nile/engine/spectrace.luau:63; z-nile/engine/main.luau:424 |
| c0441:AC5: `lune run tests/run -- --trace-out <cache-path>` validates both relative `.cache/...` and absolute `<home>/.cache/...` paths before acquiring the machine-wide `gatequeue.pl` lock (exiting `2` on bad paths), keeps `z-nile/tests/run.luau` requires strictly within `@lune/*` and `./lib/*`, bypasses `speccache`, writes via `speccache.writeFileAtomic` (replacing subdirectory symlinks without touching their target) only when `failed == 0` (removing any pre-existing file on failure), and records per-spec traced commands; `lune run z-nile/watch-trace` rewrites watch files to exercised `cmd/<name>.luau` + transitive require closure + backtick/home-relative/interpolated engine refs + `WHOLE_ENGINE_WATCHES` expansions (unioning acceptance folders, dropping unused `main.luau`) and fails closed on any failing spec. | .trackers/z-nile/issues/active/c0441/c0441.md:195; .trackers/z-nile/issues/active/c0441/c0441.md:207 | .trackers/z-nile/issues/active/c0441/check.sh:25 (`check "AC5:`) | z-nile/tests/run.luau:86; z-nile/tests/run.luau:118; z-nile/tests/run.luau:1026; z-nile/tests/run.luau:1141; z-nile/lib/watchrewrite.luau:41; z-nile/lib/watchrewrite.luau:158; z-nile/watch-trace.luau:140 |
| c0441:AC6: All real repository watch files pass `lune run z-nile/watch-check`, at least 50 watch files reference valid `z-nile/engine/cmd/<name>.luau` modules, whole-engine guards and text-reading specs stay connected to their engine modules, and editing a single command module (`lessons`, `board`, `done`, `busy`) selects its own specs and stays `< #forMain / 2` without pulling in unrelated command or tooling specs. | .trackers/z-nile/issues/active/c0441/c0441.md:207; .trackers/z-nile/issues/active/c0441/c0441.md:233 | .trackers/z-nile/issues/active/c0441/check.sh:28 (`check "AC6:`); .trackers/z-nile/issues/active/c0441/acceptance/real-watches.spec.luau:33 ("watch-check passes cleanly on the repository") | z-nile/lib/watchrewrite.luau:23; z-nile/lib/watchrewrite.luau:202; z-nile/engine/watchcmd.luau:218 |
| c0441:AC7: All 13 overridden promoted acceptance specs equal their `origin/main` merge base plus exactly the reviewed `c0441` hunks, byte for byte (`acceptance/narrow.py` with sha256 pin). | .trackers/z-nile/issues/active/c0441/c0441.md:382 | .trackers/z-nile/issues/active/c0441/check.sh:31 (`check "AC7:`) | z-nile/tests/lib/cachepaths.luau:146 (no engine line implements a pin of specs: the thirteen narrowed specs are the change, listed below the Source files table) |
| c0441:AC8: All 13 overridden promoted specs, 5 updated tooling specs + `light-path.spec.luau`, structural meta specs (`architecture`, `scanning-loops`, `c0077/cache-paths`, `c0460/requires`), and CLI doc/wiring regression specs pass. | .trackers/z-nile/issues/active/c0441/c0441.md:369 | .trackers/z-nile/issues/active/c0441/check.sh:39 (`check "AC8:`) | z-nile/tests/lib/loops.luau:565; z-nile/tests/lib/cachepaths.luau:150; z-nile/engine/recording.luau:1; z-nile/engine/cmd/done.luau:1 |
| c0441:AC9: None. | .trackers/z-nile/issues/active/c0441/c0441.md:434-435 (vacuous: empty Judged list; not a criterion, the tool derives a claim from "None.") | .trackers/z-nile/issues/active/c0441/check.sh:13 (vacuous: empty Judged list; no Judged criterion to test) | z-nile/engine/main.luau:228 (vacuous: empty Judged list; no Judged criterion to implement) |
| c0441:AC10: None. | .trackers/z-nile/issues/active/c0441/c0441.md:437-438 (vacuous: empty Observed list; not a criterion, the tool derives a claim from "None.") | .trackers/z-nile/issues/active/c0441/check.sh:13 (vacuous: empty Observed list; no Observed criterion to test) | z-nile/engine/main.luau:228 (vacuous: empty Observed list; no Observed criterion to implement) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | c0441:AC2 |
| z-nile/engine/approvewalk.luau | c0441:AC1 |
| z-nile/engine/boardrefresh.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/boundcmd.luau | c0441:AC2 |
| z-nile/engine/checks.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cli.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/approve.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/audit.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/board.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/busy.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/capture.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/check-design.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/check.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/close.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/commit.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/compact.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/dispatch.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/doctor.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/done.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/find.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/finish.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/focus.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/fold.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/gate-queue.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/go-status.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/guess.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/guesses.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/idea.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/land.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/lessons.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/list.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/members.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/metrics.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/migrate.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/model.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/new.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/promote-check.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/prompt.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/provenance.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/raft-plan.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/ready.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/reap.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/recombine.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/record.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/release.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/remap.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/renumber.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/restack.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/rework.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/rounds.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/salvage.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/skills.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/spend.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/stack.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/stamp.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/start.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/status.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/stop.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/sync.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/trace.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/unfold.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/watch-bootstrap.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/watch-kick.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/watch-net.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/who.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/work.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/workstreams.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/worktree-prune.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/cmd/worktree.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/doctor.luau | c0441:AC1 |
| z-nile/engine/front.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/gitroot.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/guard.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/guesscheck.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/idalloc.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/idea.luau | c0441:AC1 |
| z-nile/engine/lifecycle.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/light.luau | c0441:AC2 |
| z-nile/engine/liveemit.luau | c0441:AC3 |
| z-nile/engine/main.luau | c0441:P1, c0441:AC1, c0441:AC4 |
| z-nile/engine/mainguards.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/mergerecords.luau | c0441:AC3 |
| z-nile/engine/origin.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/projroot.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/promoted.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/reap.luau | c0441:AC1 |
| z-nile/engine/recording.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/render.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/spectrace.luau | c0441:AC4 |
| z-nile/engine/stack.luau | c0441:AC1 |
| z-nile/engine/stamps.luau | c0441:P1, c0441:AC1 |
| z-nile/engine/tributaries.luau | c0441:AC1 |
| z-nile/engine/watchcmd.luau | c0441:AC6 |
| z-nile/engine/wsplan.luau | c0441:P1, c0441:AC1 |
| z-nile/lib/locallimit.luau | c0441:P1, c0441:AC2 |
| z-nile/lib/watchrewrite.luau | c0441:AC5, c0441:AC6 |
| z-nile/local-limit.luau | c0441:P1, c0441:AC2 |
| z-nile/tests/lib/cachepaths.luau | c0441:AC8 |
| z-nile/tests/lib/loops.luau | c0441:AC8 |
| z-nile/tests/run.luau | c0441:AC5 |
| z-nile/watch-trace.luau | c0441:AC5 |

Notes (the reviewer's, on what the matcher could not cite):
- AC5, AC7 and AC8 cite only the ticket's own check line. AC5's two cases and four other cases (the second case of spec-trace, the second and fourth of local-limit, the second and third of real-watches, the second and third of split-layout) open their title on the line after the opening call, so no line holds the call and the title together.
- AC7 and AC8 are proved by the ticket's check lines 31 and 39, which pin and run the thirteen promoted specs this stack narrowed under z-nile/tests/acceptance (the folders of c0074, c0081, c0115, c0118, c0239 twice, c0322, c0369, c0455, c0466, c0493, f0464, f0472). The checker does not accept another item's promoted spec as a test cell, and counts those specs as tests, so they are not rows above.
- The tooling specs the stack added or changed (bounded-review, check-design-wiring, gate-engine-guards, gatequeue, light-publish, locallimit, rework-shipped, spectrace, trace-out-cache, watchcmd-multi, watchrewrite, all under z-nile/tests/tooling) and the watch files are tests and generated lists, not source rows.
- The six rows approvewalk, doctor, idea, reap, stack and tributaries are comment-only changes (final-review-001 F4): each comment now names the command module the split moved its caller to, so they serve AC1.
- AC9 and AC10 are no criteria: the Judged and Observed lists are empty.
