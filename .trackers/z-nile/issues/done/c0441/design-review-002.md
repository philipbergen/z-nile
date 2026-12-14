# Review 002: c0441 (design mode)
Inputs: worktree HEAD `174a0010bbdc0b0a78f733100cb3d69badb6941f` (`origin/main` `4fc590f4a79c692b423021792719425ea8c4b69b`, capture `76fb09b3b9493227c53498990d1a729cad7830b7`); uncommitted round-1 revision in `.trackers/z-nile/issues/c0441/c0441.md`, `.trackers/z-nile/issues/c0441/check.sh`, `.trackers/z-nile/issues/c0441/guesses.md`, `.trackers/z-nile/issues/c0441/harvest.md`, `.trackers/z-nile/issues/c0441/design-review-001.md`, `.trackers/z-nile/issues/c0441/design-refute-001.md`, `.trackers/z-nile/issues/c0441/acceptance/{split-layout,local-limit,lessons-and-docs,spec-trace,watch-trace,real-watches}.spec.luau`, `.trackers/z-nile/issues/c0441/acceptance/narrow.py`, `.trackers/z-nile/issues/c0441/experiments/E1-dag.py` (`design-review-001` F1, F5, F6, and F7 fixes verified closed; F2, F3, and F4 fixes introduce F1–F3 below)

### F1 [high] Round 1's F2 fix asserts `contains(forBoard, readySpec) == false`, which fails deterministically because `c0067/ready.spec.luau` invokes `board` at runtime
Where: `.trackers/z-nile/issues/c0441/acceptance/real-watches.spec.luau:89-93`, `z-nile/tests/acceptance/c0067/ready.spec.luau:644`, `z-nile/tests/acceptance/c0067/watch.txt:10`
Evidence: Round 1's F2 fix updated `.trackers/z-nile/issues/c0441/acceptance/real-watches.spec.luau:89-93` (following `design-review-001.md:76`'s own recommendation) to assert:
```lua
local forBoard = affectedFor("z-nile/engine/cmd/board.luau")
t.expect(contains(forBoard, boardSpec)).toBe(true)
t.expect(contains(forBoard, lessonsSpec)).toBe(false)
t.expect(contains(forBoard, readySpec)).toBe(false)
```
where `readySpec` is `z-nile/tests/acceptance/c0067/ready.spec.luau`. Running `git grep -n -C 5 "board" -- z-nile/tests/acceptance/c0067/` prints:
```
z-nile/tests/acceptance/c0067/ready.spec.luau:644:		t.expect(tr(main, { "board", "-O", "--out", `{base}/board.html` }).ok).toBe(true)
--
z-nile/tests/acceptance/c0067/watch.txt:10:z-nile/engine/board.luau
```
Round 1's regex (`design-review-001.md:60`) scanned only literal `./zn` / `tracker.sh` prefixes and missed `tr(main, { "board", ... })`. During Step 5 (`lune run z-nile/watch-trace`), `c0067/ready.spec.luau` executes `./zn board -O --out ...` via `scripts/tracker.sh`, `spectrace.record` records `"board"`, `watch-trace` adds `z-nile/engine/cmd/board.luau` to `z-nile/tests/acceptance/c0067/watch.txt`, and `affectedFor("z-nile/engine/cmd/board.luau")` returns `readySpec`. Because `real-watches.spec.luau` is sequestered before execution starts, `t.expect(contains(forBoard, readySpec)).toBe(false)` fails AC6 deterministically on `./zn check c0441`, `./zn finish c0441`, and `./zn done`.

Checking every subprocess call across all other negative pairs in `real-watches.spec.luau:81-105` confirms all others hold, and `grep -n "tr(" z-nile/tests/acceptance/c0074/done-gate.spec.luau` confirms `doneSpec` (`z-nile/tests/acceptance/c0074/done-gate.spec.luau`, the sole spec in `c0074/`) invokes only `done`, `new`, `start`, `commit`, `finish`, and `list` — never `board`.
Critique: Leaving `contains(forBoard, readySpec) == false` in sequestered `real-watches.spec.luau` guarantees an uneditable AC6 failure in Step 5 and forces a stop and re-prep. Tempting fix: delete line 92 without replacing the negative case, or special-case `c0067` in `watch-trace`.
Consequences: Flipping `contains(forBoard, readySpec)` to `true` (proving `ZN_SPEC_TRACE` captures `board` through `c0067`'s `tr(...)` helper) and adding `t.expect(contains(forBoard, doneSpec)).toBe(false)` (using already-bound `doneSpec`) preserves three verified negative exclusions on `forBoard` with zero changes to `watch-trace`.
Recommendation: In `.trackers/z-nile/issues/c0441/acceptance/real-watches.spec.luau:92`, change `t.expect(contains(forBoard, readySpec)).toBe(false)` to `t.expect(contains(forBoard, readySpec)).toBe(true)` and add `t.expect(contains(forBoard, doneSpec)).toBe(false)`.
Lesson: zz-review/run-the-evidence-you-cite
Erred: zz-review
Upstream: none

### F2 [high] Round 1's F3 fix specifies `sh.writeReplacing` inside `z-nile/tests/run.luau`, adding an external `z-nile/lib/sh.luau` dependency that crashes 6 partial-copy runner specs at load time
Where: `.trackers/z-nile/issues/c0441/c0441.md:201,425,450`, `z-nile/tests/run.luau:20-36,473-477`, `z-nile/tests/lib/speccache.luau:6-8,1286`
Evidence: Following `design-review-001.md:101`'s F3 Recommendation 2, `c0441.md:201`, `425` (AC5), and `450` (Step 3) specify that `z-nile/tests/run.luau` writes `<traceOut>` via `sh.writeReplacing` (`z-nile/lib/sh.luau`, which shells out to `perl z-nile/lib/replace-file.pl`). Today `z-nile/tests/run.luau:20-36` requires only `@lune/*` and `./lib/*` (`z-nile/tests/lib/*`), matching the invariant documented in `z-nile/tests/lib/speccache.luau:6-7`:
> Top-level requires stay within `@lune/*` and `./` (`z-nile/tests/lib/*`) so partial-copy runner fixtures never fail at load time.

Running:
```
git grep -n -E '"z-nile/tests/run\.luau".*"z-nile/tests/lib"|z-nile/tests/run\.luau.*fence\.sh' -- '*/tests/*.spec.luau' '*/tests/*/*.spec.luau' '*/tests/*/*/*.spec.luau'
```
returns 9 specs (all selected by `lune run z-nile/affected -- z-nile/tests/run.luau`), 6 of which copy `z-nile/tests/run.luau` and `z-nile/tests/lib` into minimal fixtures **without** `z-nile/lib/sh.luau` or `z-nile/lib/replace-file.pl`:
- `z-nile/tests/acceptance/c0058/fence.spec.luau:109` (`{ "z-nile/tests/run.luau", "z-nile/tests/lib", "z-nile/lib/ac.sh", "z-nile/lib/fence.sh" }`)
- `z-nile/tests/acceptance/c0058/lock.spec.luau:157` (same 4 paths)
- `z-nile/tests/acceptance/c0114/guards.spec.luau:149` (`{ "z-nile/tests/run.luau", "z-nile/tests/lib", "z-nile/.luaurc", ".luaurc", "rokit.toml" }`, asserting output mentions `"z-nile/lib/fence.sh"`)
- `z-nile/tests/acceptance/c0127/reuse.spec.luau:223` (same 4 paths as `c0058`)
- `z-nile/tests/tooling/fence-cache-entry.spec.luau:89` (`run.luau`, `tests/lib`, `fence.sh`)
- `z-nile/tests/tooling/lock-start-ids.spec.luau:145` (same 4 paths as `c0058`)
(`c0154/schedule.spec.luau:182`, `c0165/results.spec.luau:38`, and `tooling/run-record-merge.spec.luau:56` also copy `"z-nile/lib"`.) Because Lune evaluates top-level `require("../lib/sh")` before `fence.enter()` runs, requiring `sh` in `z-nile/tests/run.luau` crashes all 6 specs (including 4 promoted acceptance specs) at module load time.

Meanwhile, `z-nile/tests/run.luau:26` already requires `local speccache = require("./lib/speccache")`, whose `speccache.writeFileAtomic(HERE .. "/.cache", targetPath, content)` (`z-nile/tests/lib/speccache.luau:1286`, already used by `run.luau:473,525,706`) walks every subdirectory segment with `lstat` (creating missing subdirectories and rejecting symlinked ones), opens a temp sibling with `O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW`, and `rename(2)`s it over `targetPath`. Verified with a live Lune probe in a minimal copy containing only `z-nile/tests/lib` and `z-nile/.luaurc`: `speccache.writeFileAtomic(cache, cache .. "/sub/out.tsv", "traced\n")` over a symlink `.cache/sub/out.tsv -> .cache/target.txt` printed `ok= true target= untouched out= traced isLink= false`.
Critique: Requiring `z-nile/lib/sh.luau` from `z-nile/tests/run.luau` breaks the runner's self-containment boundary (`@lune/*` and `./lib/*` only) and turns 4 promoted acceptance specs and 2 tooling specs red during `./zn finish c0441`. Tempting fix: lazy-require `../lib/sh` inside the `traceOut` branch, which still fails in minimal runner copies (such as `watch-trace.spec.luau:21-33`'s `copyRunner` pattern when `z-nile/lib/` is absent) and duplicates `speccache.writeFileAtomic`.
Consequences: Writing `<traceOut>` via `speccache.writeFileAtomic(HERE .. "/.cache", traceOut, content)` (and exiting `1` with an error on stderr if `writeFileAtomic` returns `false`, e.g. when a parent segment under `.cache/` is a symlink) keeps `tests/run.luau`'s requires strictly within `@lune/*` and `./lib/*`, creates nested `.cache/<subpath>` directories safely without `fs.writeDir` following symlinks, and replaces any symlink at `<traceOut>` without following it. Because `fence.enter()` (`fence.luau:936,1097`) unlinks symlinks at `maxdepth 1` of `.cache`, a spec case proving `<traceOut>` replaces a symlink without touching its target must place `<traceOut>` inside a subdirectory (`.cache/<subdir>/out.tsv`) so `writeFileAtomic` itself is exercised (`spectrace.luau` in `z-nile/engine/` keeps `sh.writeReplacing` unchanged).
Recommendation:
1. In `c0441.md:201`, `425` (AC5), and `450` (Step 3), replace `sh.writeReplacing` for `z-nile/tests/run.luau`'s `<traceOut>` write with `speccache.writeFileAtomic(HERE .. "/.cache", traceOut, content)` (exiting `1` if it returns `false`), and state explicitly that `z-nile/tests/run.luau` adds zero requires outside `@lune/*` and `./lib/*`.
2. In `.trackers/z-nile/issues/c0441/acceptance/watch-trace.spec.luau`, add a subdirectory symlink case (planting `.cache/c0441-wtrace-sub/out.tsv -> ../c0441-wtrace-target.txt`, running `--trace-out .cache/c0441-wtrace-sub/out.tsv`, and asserting the symlink is replaced while `c0441-wtrace-target.txt` stays untouched) and assert that `z-nile/tests/run.luau` has no `require` outside `@lune/*` and `./lib/*`.
Lesson: zz-review/run-the-evidence-you-cite
Erred: zz-review
Upstream: none

### F3 [low] Round 1's F4 fix in `Existing work` misstates the members and pinned files of `R0100`, `c0189`, `c0248`, and `c0250`
Where: `.trackers/z-nile/issues/c0441/c0441.md:241-244`
Evidence: Running `git grep -n "main\.luau" -- .trackers/z-nile/rafts/R0100 .trackers/z-nile/issues/c0189 .trackers/z-nile/issues/c0248 .trackers/z-nile/issues/c0250 && head -n 15 .trackers/z-nile/rafts/R0100/R0100.md` shows four factual mismatches in the bullets added at `c0441.md:241-244`:
1. `c0441.md:241` describes `R0100` as `(`f0473` / `c0508`, prepared, `.trackers/z-nile/issues/c0508/check.sh` & `f0473/acceptance/preflight-wiring.spec.luau`)` pinning `cmd.ready` / `cmd.work` / `cmd.dispatch` — `f0473` and `c0508` are already in `.trackers/z-nile/issues/done/`, whereas `R0100` (`Heartbeat`) has `issues: [c0265, c0274, c0275, c0276, c0277]` and pins `function hb.judgedFor`, `function hb.boardVerdicts`, `^local hb\b`, and `^local boardview\b` in `.trackers/z-nile/rafts/R0100/check.sh:24-31`.
2. `c0441.md:242` cites `.trackers/z-nile/issues/c0189/check.sh` grepping `function cmd.worktree` / `function cmd.land` — `c0189`'s `main.luau` pin is in `.trackers/z-nile/issues/c0189/acceptance/wiring.spec.luau:169-195` (`function cmd.hooks(` and `hooksLib.CONFIG_KEY`, moving to `cmd/hooks.luau`).
3. `c0441.md:243` cites `.trackers/z-nile/issues/c0248/check.sh` grepping `commit` / `finish` / `done` hooks — `c0248`'s `main.luau` pin is in `.trackers/z-nile/issues/c0248/acceptance/completion.spec.luau:348-349` (`completion.reviewProblem(` and `reviewProblem(raft: store.Item)`, moving to `cmd/done.luau`).
4. `c0441.md:244` cites `c0250/check.sh` grepping `cmd.status` / `cmd.finish` / `cmd.done` — `c0250`'s `main.luau` pin is in `.trackers/z-nile/issues/c0250/acceptance/status.spec.luau:77-79` (`"only ./zn block blocks"` and `"only ./zn resolve unblocks"`, moving to `cmd/status.luau`).
Critique: Anyone reading `Existing work` after `c0441` lands to re-prep `R0100`, `c0189`, `c0248`, or `c0250` is pointed at the wrong files and symbols instead of the actual sequestered checks that fail.
Consequences: None (documentation correction in `c0441.md` only).
Recommendation: Update `c0441.md:241-244` to name the actual members, files, and symbols above (`R0100` `[c0265, c0274, c0275, c0276, c0277]` at `.trackers/z-nile/rafts/R0100/check.sh:24-31` -> `cmd/metrics.luau` / shared heartbeat helper; `c0189` in `R0070` at `.trackers/z-nile/issues/c0189/acceptance/wiring.spec.luau:169-195` -> `cmd/hooks.luau`; `c0248` at `.trackers/z-nile/issues/c0248/acceptance/completion.spec.luau:348-349` -> `cmd/done.luau`; `c0250` at `.trackers/z-nile/issues/c0250/acceptance/status.spec.luau:77-79` -> `cmd/status.luau`). No spec case needed.
Erred: z-design
Upstream: none

Verdict: changes
