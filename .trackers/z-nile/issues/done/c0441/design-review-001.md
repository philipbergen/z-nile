# Review 001: c0441 (design mode)
Inputs: commit `174a0010b` (working tree over `origin/main` `f9a618a33`), `.trackers/z-nile/issues/c0441/c0441.md`, `.trackers/z-nile/issues/c0441/check.sh`, `.trackers/z-nile/issues/c0441/guesses.md`, `.trackers/z-nile/issues/c0441/acceptance/{split-layout,local-limit,lessons-and-docs,spec-trace,watch-trace,real-watches}.spec.luau`, `.trackers/z-nile/issues/c0441/acceptance/narrow.py`, `.trackers/z-nile/issues/c0441/experiments/E1-dag.py`, capture `76fb09b3b` (`./zn capture c0441`)

### F1 [high] `watchrewrite.rewrite` and `watch-trace.luau` drop `z-nile/engine/main.luau` without adding the split engine files on whole-engine scanners and backtick, loop-interpolated, or home-relative text-reading specs
Where: `.trackers/z-nile/issues/c0441/c0441.md:206-221`, `.trackers/z-nile/issues/c0441/guesses.md:5` (G4), `.trackers/z-nile/issues/c0441/acceptance/watch-trace.spec.luau:122-205`
Evidence: `z-nile/check.sh --affected` is the gate run before and at merge for tooling PRs (`z-nile/skills/zz-test/SKILL.md:22`), and `select.affected` reads watch files alone (`z-nile/lib/select.luau:3`). `watchrewrite.rewrite` (`c0441.md:207-214`) removes `"z-nile/engine/main.luau"` and adds only (a) `tracedCommands` closures from runtime `./zn` invocations, (b) `input.literalPaths` from `watch.pathLiterals` (`z-nile/lib/watch.luau:403-411`, which matches only plain double-quoted `"..."` strings starting with a registered home prefix like `"z-nile/..."`), and (c) `input.readsMainDirectly` (whose detection rule `c0441.md:212` never defines).

1. **Whole-engine scanners with zero runtime `./zn` calls**: `c0441.md:221` special-cases only `z-nile/tests/acceptance/c0081/watch.txt`. Rerunning a corpus scan over all 218 watch files naming `z-nile/engine/main.luau`:
   ```
   python3 -c '
   import pathlib, re
   root = pathlib.Path(".")
   for wf in sorted((root / "z-nile/tests").rglob("*watch.txt")):
       if "z-nile/engine/main.luau" not in wf.read_text().splitlines(): continue
       specs = sorted(wf.parent.glob("*.spec.luau")) if wf.name == "watch.txt" else [wf.parent / (wf.name[:-len(".watch.txt")] + ".spec.luau")]
       exec_zn = any(re.search(r"(exec|run|tracker)\b.*(\./zn|\.\./zn|tracker\.sh|z-nile/engine/main)", l) and not l.strip().startswith("--") for s in specs for l in s.read_text().splitlines())
       txt = "\n".join(s.read_text() for s in specs)
       if not exec_zn and re.search(r"(readDir|ls-files|walk\(|cachepaths\.)", txt):
           dq = sorted(set(m.group(1) for m in re.finditer(r"\"(z-nile/engine/[^\"\n]+)\"", txt)))
           print(wf, [s.name for s in specs], "dq=", dq)
   '
   ```
   finds whole-engine/repo scanners that execute zero `./zn` commands and lose `z-nile/engine/main.luau` without gaining the 77 split engine files:
   - `z-nile/tests/tooling/repo-fence.watch.txt` (`repo-fence.spec.luau:404-433,655-686`, repository-safety banned-name and `@example.invalid` scan across all homes; `dq` holds only the 5 `ALLOWED` keys `boundcmd`, `credential`, `gate`, `light`, `reap`, missing `main.luau`, all 60 `cmd/*.luau`, and all 17 new shared modules).
   - `z-nile/tests/acceptance/c0077/watch.txt` (`cache-paths.spec.luau`, unreviewed `.cache` writer scan across tracked `.luau`/`.sh` files; `dq=[]`).
   - `z-nile/tests/acceptance/d0297/watch.txt` (`cli.spec.luau`, scans `z-nile/engine` for `--own-acceptance`; `dq=[]`).
   - `z-nile/tests/meta/architecture.watch.txt` (`architecture.spec.luau`, `--!strict` and require resolution scan; `dq=[]`, so `lune run z-nile/affected` misses it).
   - `z-nile/tests/acceptance/c0191/watch.txt` (`docs.spec.luau:146`, walks `z-nile/engine` for `reapLib.scope(` and `guarded(true)`, and `engine-cpu.spec.luau`, which overwrites its fixture's `main.luau` with `print("engine ran")` so `spectrace` never runs; `dq` holds only `boundcmd`, `cmd/sync`, `main`, `reap`).

2. **Backtick, loop-interpolated, and home-relative text-reading specs**: running
   ```
   git grep -n "fs.readFile" -- z-nile/tests/tooling/tracker-guarded.spec.luau
   grep -n "fs.readFile" .trackers/z-nile/issues/c0441/acceptance/narrow.py
   ```
   shows:
   - `z-nile/tests/tooling/tracker-guarded.spec.luau:10`: `fs.readFile(\`{engine.TOP}/z-nile/engine/main.luau\`)` (backtick interpolation; zero runtime `./zn` calls; 71 other paths in `tracker-guarded.watch.txt` so the non-empty guard at `c0441.md:214` never fires). Unless `readsMainDirectly` parses backtick/interpolated paths, `tracker-guarded.watch.txt` drops `z-nile/engine/main.luau`, the only file it tests (`READ_ONLY`).
   - Six of `c0441`'s own 13 `narrow.py` overrides read the moved files via backticks, loop variables, or home-relative `"engine/..."` in folders whose specs never invoke those commands at runtime:
     - `c0118/metrics.spec.luau` (`narrow.py:199`): `` `{TOP}/z-nile/engine/cmd/metrics.luau` `` (zero `./zn` calls in `c0118/`) — `c0118/watch.txt` drops `main.luau` and never watches `cmd/metrics.luau`.
     - `c0239/done.spec.luau` & `land.spec.luau` (`narrow.py:227,249`): `` `{root}/z-nile/engine/cmd/done.luau` `` & `` `{root}/z-nile/engine/cmd/land.luau` `` (`c0239/` runs `stop`, never `done` or `land`) — `c0239/watch.txt` misses `cmd/done.luau` and `cmd/land.luau`.
     - `c0322/wiring.spec.luau` (`narrow.py:266,280,292`): `"engine/recording.luau"` and `"engine/cmd/finish.luau"` (home-relative `"engine/..."`, rejected by `watch.pathLiterals`; zero `./zn` calls in `c0322/`) — `c0322/watch.txt` drops `main.luau` and watches neither `recording.luau` nor `cmd/finish.luau`.
     - `c0369/docs.spec.luau` (`narrow.py`): `` `{TOP}/z-nile/engine/cmd/done.luau` `` (`c0369/` runs `approve`, never `done`) — `c0369/watch.txt` misses `cmd/done.luau`.
     - `c0466/wiring.spec.luau` (`narrow.py`): loops `` `{TOP}/z-nile/engine/cmd/{c.name}.luau` `` for `"finish"`, `"land"`, `"status"` plus `` `{TOP}/z-nile/engine/cmd/model.luau` `` (zero `./zn` calls in `c0466/`) — `c0466/watch.txt` misses all four `cmd/*.luau` files.
     - `c0493/promote-isolation.spec.luau` (`narrow.py:529`): `` `{TOP}/z-nile/engine/cmd/done.luau` `` (`c0493/` runs `promote-check` and `--help`, never `done`) — `c0493/watch.txt` misses `cmd/done.luau`.
Critique: Rewriting `main.luau` watch entries from runtime `ZN_SPEC_TRACE` + `watch.pathLiterals` silently unhooks both the repository-safety / `.cache` guard scans (`repo-fence.spec.luau`, `c0077/cache-paths.spec.luau`) and six of `c0441`'s own narrowed acceptance specs from `z-nile/check.sh --affected`. The tempting fix is to hand-patch those watch files in Step 5 after `watch-trace`.
Consequences: Hand-patching watch files leaves `watchrewrite` / `watch-trace` wrong if re-run, and still leaves a brand-new `z-nile/engine/cmd/<future>.luau` added by a later ticket unwatched by `repo-fence.watch.txt` and `c0077/watch.txt` on `--affected` (the exact brand-new-file gap G3 noted for `local-limit`). Conversely, wiring `repo-fence.spec.luau` and `c0077/cache-paths.spec.luau` into `z-nile/check.sh`'s `picked z-nile` fast check list (alongside `tests/meta` and `c0049/spec-isolation.spec.luau`) guarantees brand-new engine files are scanned on `--affected`, while expanding whole-engine walker watch files (`repo-fence`, `c0077`, `c0081`, `c0191`, `d0297`, `meta/architecture`) in `watch-trace` keeps `lune run z-nile/affected -- z-nile/engine/cmd/<name>.luau` accurate as well (which in turn adds ~5 specs to every `affectedFor("z-nile/engine/cmd/<name>.luau")` count — reinforcing F2).
Recommendation:
1. Define a dedicated pure engine-path extractor in `z-nile/lib/watchrewrite.luau` (used for both `literalPaths` and `readsMainDirectly`) that scans double-quoted, single-quoted, and backtick strings in covered spec texts, strips leading `{...}/` interpolation prefixes, normalizes both `z-nile/engine/...` and home-relative `engine/...` (when the spec is under `z-nile/tests/`), expands `z-nile/engine/cmd/{...}.luau` against command-name string literals in that spec when all resolved files exist in `g`, and expands whole-`z-nile/engine` walker watch files (`repo-fence.watch.txt`, `c0077/watch.txt`, `c0081/watch.txt`, `c0191/watch.txt`, `d0297/watch.txt`, `meta/architecture.watch.txt`) to all `z-nile/engine/**/*.luau` nodes in `g`.
2. In `z-nile/check.sh`, run `tests/tooling/repo-fence.spec.luau` and `tests/acceptance/c0077/cache-paths.spec.luau` whenever `picked z-nile` in `--affected` mode (beside `tests/meta` and `c0049/spec-isolation.spec.luau`), so a brand-new `z-nile/engine/cmd/<new>.luau` with no existing watch entry cannot bypass the repository-safety or `.cache` guard scans on a tooling merge gate.
3. Pin these rules in promoted spec cases (not only `check.sh`): add unit cases in `z-nile/tests/tooling/watchrewrite.spec.luau` for backtick, home-relative `"engine/..."`, loop-interpolated `cmd/{name}.luau`, and whole-engine scanner inputs, add a backtick `main.luau` reader case in `acceptance/watch-trace.spec.luau`, and assert in `acceptance/real-watches.spec.luau` that `affected` selects `tracker-guarded.spec.luau` for `z-nile/engine/main.luau`, `c0118/metrics.spec.luau` for `cmd/metrics.luau`, `c0322/wiring.spec.luau` and `c0466/wiring.spec.luau` for `cmd/finish.luau`, and `repo-fence.spec.luau`, `c0077/cache-paths.spec.luau`, and `c0081/publish-guard.spec.luau` for `cmd/lessons.luau`.
Lesson: zz-test/specs-read-sources-through-the-selector
Erred: zz-test
Upstream: z-design

### F2 [high] `acceptance/real-watches.spec.luau` hard-codes `< 40` affected-spec caps that genuine `lessons` and `board` watchers already exceed, and `./zn finish` (`watchcmd.capture`) floods the 8 touched `tests/tooling/*.watch.txt` files with all 60 `cmd/*.luau` modules
Where: `.trackers/z-nile/issues/c0441/acceptance/real-watches.spec.luau:50-59`, `.trackers/z-nile/issues/c0441/c0441.md:437-441`
Evidence: `real-watches.spec.luau:53` asserts `t.expect(#forLessons < 40).toBe(true)` on `lune run z-nile/affected -- z-nile/engine/cmd/lessons.luau`, and `real-watches.spec.luau:58` asserts `t.expect(#forBoard < 40).toBe(true)` on `z-nile/engine/cmd/board.luau`. Because each `tests/acceptance/<id>/watch.txt` selects every `*.spec.luau` in its folder, counting the specs in acceptance folders that genuinely invoke `./zn lessons` or `./zn board`:
```
python3 -c '
import pathlib, re
root = pathlib.Path(".")
for cmd in ["lessons", "board"]:
    pat = re.compile(rf"(?:\./zn|\.\./zn|tracker\.sh)[\"\x27`,\s]+{cmd}\b")
    folders = {s.parent for s in (root / "z-nile/tests/acceptance").rglob("*.spec.luau") if pat.search(s.read_text())}
    n = sum(len(list(f.glob("*.spec.luau"))) for f in folders)
    print(cmd, len(folders), "folders,", n, "specs:", sorted(f.name for f in folders))
'
```
prints:
- `lessons 7 folders, 51 specs: ['c0111', 'c0115', 'c0116', 'c0117', 'c0136', 'c0455', 'c0457']` (51 specs before adding specs that trigger `dispatcher.luau:2086`'s nested `./zn lessons --uncovered`, whole-engine watchers like `c0081`'s 8 specs, `./zn finish c0441`'s 8 touched `tests/tooling/*.watch.txt` files, and `./zn done`'s 6 promoted `c0441` specs -> 73+ specs).
- `board 7 folders, 40 specs: ['c0042', 'c0048', 'c0057', 'c0115', 'c0118', 'c0120', 'c0259']` (40 specs before adding `tooling/board.spec.luau`, `tooling/theme-write.spec.luau`, whole-engine watchers, `finish`'s 8 tooling specs, and `done`'s 6 promoted `c0441` specs -> 64+ specs).

Both `< 40` assertions are guaranteed to fail during execution when `real-watches.spec.luau` is already sequestered and uneditable. In addition, Step 5 (`c0441.md:439`) runs `watch-trace` *before* `./zn finish c0441`, and `./zn finish` calls `watchcmd.capture` (`z-nile/engine/watchcmd.luau:181-189`), which unions every non-test source file changed by `c0441` (all 60 `cmd/*.luau` files and 17 shared modules) into the `.watch.txt` of all 8 added/edited `z-nile/tests/tooling/*.spec.luau` files (`locallimit`, `spectrace`, `watchrewrite`, `bounded-review`, `check-design-wiring`, `gatequeue`, `light-publish`, `rework-shipped`), overwriting Step 5's narrowed watches for those 8 tooling specs so `gatequeue.spec.luau` runs on every future edit to any `cmd/<name>.luau`.
Critique: Hard-coding `< 40` violates `zz-test` ("Pin rules, not today's set") and guarantees an unfixable sequestered-spec failure in execution; simply raising `40` to a higher integer like `120` leaves a brittle live-count ceiling in a promoted spec that will break as future tickets add `lessons` or `board` specs. Meanwhile, ignoring `watchcmd.capture`'s union step at `finish` silently bloats the watch files of `c0441`'s 8 touched `tests/tooling/*.spec.luau` files.
Consequences: Replacing magic integer caps with relational and negative-membership assertions in `real-watches.spec.luau` stays green as the suite grows while still failing if a future change regresses per-command selectivity (e.g., making every CLI spec watch every `cmd/*.luau`). Handling the 8 touched `tests/tooling/*.watch.txt` files requires noticing that `./zn finish` commits `watchcmd.capture` as the final layer commit: if the executor re-runs `watch-trace` after `finish`, the layer is no longer a single finished commit unless `finish` is run again (which re-unions `sources`)!
Recommendation:
1. In the promoted `acceptance/real-watches.spec.luau`, remove the `< 40` live-count caps and pin selectivity by rule: assert positive membership for each tested command, assert pairwise exclusion across several unrelated command specs (`forLessons` excludes `c0067/ready.spec.luau`, `tooling/board.spec.luau`, `f0472/happy.spec.luau`, `tooling/rework-shipped.spec.luau`; `forBoard` excludes `c0111/lessons-cli.spec.luau`, `c0067/ready.spec.luau`, `f0472/happy.spec.luau`; `forDone` excludes `c0111/lessons-cli.spec.luau`, `tooling/board.spec.luau`; `forBusy` excludes `tooling/board.spec.luau`, `f0472/happy.spec.luau`), and assert `#forLessons * 2 < #forMain` and `#forBoard * 2 < #forMain` where `forMain = affectedFor("z-nile/engine/main.luau")`.
2. In `z-nile/engine/watchcmd.luau` (or `cmd/finish.luau`), specify how `watchcmd.capture` avoids unioning all 60 `z-nile/engine/cmd/*.luau` files into modified `z-nile/tests/tooling/*.watch.txt` specs that neither require, read, nor invoke them (or have `watchcmd.capture` exclude `z-nile/engine/cmd/*.luau` files not referenced by a non-acceptance spec's requires/literals/existing watch when `cmd/` is mass-created), and pin in `acceptance/real-watches.spec.luau` that `z-nile/tests/tooling/locallimit.spec.luau` and `z-nile/tests/tooling/gatequeue.spec.luau` are NOT selected by `affectedFor("z-nile/engine/cmd/lessons.luau")`.
Erred: zz-test
Upstream: z-design

### F3 [high] `tests/run.luau --trace-out` calls `validateCachePath` in `parseArgs()`, rejecting relative `.cache/...` paths and running after `gatequeue.pl` acquires the machine-wide lock
Where: `.trackers/z-nile/issues/c0441/c0441.md:191-199,218`, `.trackers/z-nile/issues/c0441/acceptance/watch-trace.spec.luau:62-78`
Evidence:
1. `c0441.md:192-193` specifies:
   > New optional flag `--trace-out <path>` in `parseArgs()`:
   > Validated immediately via `validateCachePath(path)` (must resolve inside `<home>/.cache/`; otherwise prints usage error and exits `2` before taking any lock).
   In `z-nile/tests/run.luau:291-300`, `validateCachePath(p)` accepts *only* absolute paths starting with `HERE .. "/.cache/"`:
   ```lua
   local prefix = HERE .. "/.cache/"
   if string.sub(p, 1, #prefix) ~= prefix or string.find(p, "..", 1, true) then
       return nil
   end
   ```
   Both `acceptance/watch-trace.spec.luau:71-74` (`outRel = ".cache/c0441-wtrace-out.tsv"`) and `watch-trace.luau` (`c0441.md:218`: `cd z-nile && lune run tests/run -- --trace-out .cache/spec-trace-out.tsv`) pass a home-relative `.cache/...` path, on which `validateCachePath` returns `nil` and exits `2`.
2. In `z-nile/tests/run.luau:107-168`, when `ZN_MEASURED ~= "1"`, the runner wraps itself in `z-nile/lib/gatequeue.pl` (acquiring the machine-wide lock at line 128) *before* `parseArgs()` runs at line 328; only the pre-lock loop at `z-nile/tests/run.luau:87-103` runs before `gatequeue.pl`. `watch-trace.spec.luau:66` sets `ZN_MEASURED = "1", ZN_GATE_QUEUE = "off"`, skipping lines 107–168 and leaving the unmeasured lock-order guarantee untested.
3. `c0441.md:198` specifies writing `<traceOut>` via `temp file + fs.move` ("one line per passing spec"), without stating that `<traceOut>` is not written (or is removed) when any spec fails (`failed > 0`), and without using `sh.writeReplacing` (so a symlink planted in `.cache/` by a spec is never followed when the unjailed/outer or coordinator process writes `<traceOut>`, `c0077`).
Critique: Implementing Design 4B as written breaks AC5 and `watch-trace.luau` on relative `.cache/...` paths and violates its own pre-lock exit-2 contract whenever `ZN_MEASURED` is unset. Tempting fix: prepend `HERE .. "/"` inside `parseArgs()` alone.
Consequences: Normalizing only in `parseArgs()` at line 328 still blocks behind another checkout's gate in `gatequeue.pl` before rejecting a bad `--trace-out /tmp/x` when `ZN_MEASURED` is unset. Normalizing both relative `.cache/<rest>` and absolute `<HERE>/.cache/<rest>` (while rejecting empty `<rest>`, trailing `/`, or any `..` segment) in a helper called both in the pre-lock check (`tests/run.luau:87-103`) and in `parseArgs()` preserves the relative flag across `tests/run`'s `ZN_MEASURED` re-exec (line 152) and `PICKMAN_OPEN_GUARD` re-exec (line 766). Also check before editing `USAGE` in `tests/run.luau:98,181` whether any existing spec pins `USAGE` verbatim.
Recommendation:
1. In Design 4B (`c0441.md:191-199`), specify a `resolveTraceOut(HERE, raw)` helper that accepts `<HERE>/.cache/<subpath>` or `.cache/<subpath>` (requiring non-empty `<subpath>`, no `..` segments, and not `.cache` itself), called both in the pre-lock check at `z-nile/tests/run.luau:87-103` (before `ZN_MEASURED` / `gatequeue.pl`) and in `parseArgs()`.
2. Specify that `<traceOut>` is written only when `failed == 0` (removing any pre-existing file at `<traceOut>` or leaving none when `failed > 0`) and is written via `sh.writeReplacing` so symlinks in `.cache/` are replaced, never followed.
3. In the promoted `acceptance/watch-trace.spec.luau`, test both relative `.cache/...` and absolute `{f.main}/z-nile/.cache/...`, assert `<traceOut>` is not written when a spec fails, and run the bad-path `/tmp/outside-trace.tsv` refusal with `ZN_MEASURED` unset against a held `ZN_GATE_QUEUE_DIR` lock (`ZN_GATE_WAIT = "0"`, which would exit `75` if `gatequeue.pl` ran first) to prove exit `2` happens before the lock.
Lesson: zz-test/pin-fail-safes-where-they-act
Erred: zz-test
Upstream: z-design

### F4 [medium] Chore checklist `Existing work` misses prepared items (`R0100`, `c0189`/`R0070`, `c0248`, `c0250`) whose sequestered checks pin moved `main.luau` internals and leaves superseded `c0180` open in `preparing`
Where: `.trackers/z-nile/issues/c0441/c0441.md:28,226-231,236`
Evidence: `z-nile/skills/z-design/checklists/chore.md:6` requires **Existing work** to name "which prepared, active or mid-prep items, open branches and sequestered `check.sh` files fail the new rule or layout on the day it lands, and what each does then." `c0441.md:226-231` checks only `R0099`, `R0239`, `c0447`, `c0180`, and whether open `check.sh` files exceed 150 `^local` lines. Running a search across all non-`done` items' `check.sh` and `acceptance/` files:
```
git grep -n "main\.luau" -- ".trackers/**/check.sh" ".trackers/**/acceptance/**" | grep -v "/done/" | grep -v "/c0441/" | grep -v "/c0180/"
```
returns 23 items. Nineteen stay green (`c0280`, `c0210`, `c0249`, `c0256`, `c0258`, `c0265`, `c0274`, `c0300`, `c0394`, `f0339` check `USAGE`, which stays in `main.luau`; `c0083` checks `affected`/`homes` on `z-nile/engine/main.luau`; `c0137`, `c0194`, `c0252`, `c0253`, `c0257`, `c0275`, `c0277`, `c0348`, `d0434` use fixture/string/watch/absence pins; `f0427` is `status: new, design: reviewed`; `c0181` is `closed`). Four **prepared (`design: ready`)** items fail on the day `c0441` lands because their sequestered files pin non-`USAGE` internals moved out of `main.luau`:
1. `R0100` (`status: prepared-marble-otter-silver`, `.trackers/z-nile/rafts/R0100/check.sh:24-31`): greps `main.luau` for `function hb.judgedFor`, `function hb.boardVerdicts`, `^local hb\b`, and `^local boardview\b` (`boardview` moves to `cmd/metrics.luau`, and `c0441` forbids command helpers in `main.luau`).
2. `c0189` (`status: prepared-crimson-marble-mongoose`, `raft: R0070`, `.trackers/z-nile/issues/c0189/acceptance/wiring.spec.luau:170-195`): slices `function cmd.hooks(` ... `\nfunction cmd.` and asserts `hooksLib.CONFIG_KEY` in `z-nile/engine/main.luau`.
3. `c0248` (`status: prepared-heron-pink-violet`, `.trackers/z-nile/issues/c0248/acceptance/completion.spec.luau:348-349`): asserts `completion.reviewProblem(` and `reviewProblem(raft: store.Item)` in `z-nile/engine/main.luau` (moved to `cmd/done.luau`).
4. `c0250` (`status: prepared-jolly-toucan-crimson`, `.trackers/z-nile/issues/c0250/acceptance/status.spec.luau:77-79`): asserts `"only ./zn block blocks"` and `"only ./zn resolve unblocks"` in `z-nile/engine/main.luau` (moved to `cmd/status.luau`).

In addition, `c0441.md:28,230` states that `c0180` (`status: preparing-heron-falcon-otter`, `.trackers/z-nile/issues/c0180/c0180.md:13`) is superseded by `c0441` per the 2026-12-05 user decision, but `c0441` neither closes `c0180` (`./zn close c0180 --reason "..." --carry`) nor states when `c0180` is closed.
Critique: If a worker readies `R0100`, `R0070` (`c0189`), `c0248`, or `c0250` after `c0441` lands without knowing their sequestered specs/checks pin pre-split `main.luau`, those items enter `active/` with uneditable red sequestered checks and have to abort via `./zn stop`. Leaving `c0180` in `preparing-*` leaves a zombie claimed chore on the board.
Consequences: `c0441` cannot edit other items' backlog folders in its own layer without entangling unrelated scopes, except closing superseded `c0180` with `--carry` if desired (check whether `--carry` is allowed in a regular layer's `finish`/publish rules or whether `c0180` should be closed on `origin/main` once `c0441` lands). Naming the four prepared items and their exact post-landing action (`rework --stage design` / re-prep to point their source pins at `cmd/<name>.luau` before `./zn ready`) in `Existing work` satisfies the chore checklist without touching their folders.
Recommendation: Update **Existing work** (`c0441.md:226-231`) with the full search result: list `R0100` (`R0100/check.sh:24-31`), `c0189` in `R0070` (`c0189/acceptance/wiring.spec.luau:170-195`), `c0248` (`c0248/acceptance/completion.spec.luau:348-349`), and `c0250` (`c0250/acceptance/status.spec.luau:77-79`), stating that if `c0441` lands first each re-preps its sequestered `main.luau` source pins to `cmd/<name>.luau` before readying (and if any lands before `c0441`, `c0441` splits its new command/helper and overrides its promoted spec). State explicitly how and when superseded `c0180` is closed (`./zn close c0180 --reason "Superseded by c0441 (2026-12-05 user decision)" --carry` in `c0441`, or `./zn close c0180` after `c0441` lands, verifying `Touched modules` if `--carry` is used). This is documentation in `c0441.md` (no spec case needed).
Erred: z-design
Upstream: none

### F5 [medium] `check.sh` AC8 runs slow-tier `c0074/done-gate.spec.luau` without documenting the `zz-test/check-sh-never-runs-the-slow-tier` exception, `Regression guard` relies on `--full` for slow-tier at-risk specs, and `watch-trace`'s `--watch` fallback leaves skipped slow-spec watch files unrewritten
Where: `.trackers/z-nile/issues/c0441/check.sh:36-67`, `.trackers/z-nile/issues/c0441/c0441.md:218-219,342,355,443`
Evidence:
1. `z-nile/tests/slow.tsv` lists `tests/acceptance/c0074/done-gate.spec.luau` (`15.380 s`), `tests/acceptance/c0120/gate-homes.spec.luau` (`5.510 s`), and `tests/acceptance/c0114/gate-cover.spec.luau` (`43.279 s`).
2. `c0441/check.sh:40` runs `tests/acceptance/c0074/done-gate.spec.luau` inside AC8 on every `check`, `finish`, `restack`, and `done`. Under `zz-test/check-sh-never-runs-the-slow-tier`, an overridden slow spec may run once in `check.sh` only when its measured seconds (`15.4 s`) and the reason the rule gives way (it is an overridden slow spec that `--full` and `--affected` skip) are stated in the design and in a comment beside the line in `check.sh`.
3. `c0441.md:355` lists `c0120/gate-homes.spec.luau` and `c0114/gate-cover.spec.luau` as at-risk specs in **Regression guard**, and `c0441.md:443` (Step 6) relies on `z-nile/check.sh --full` to confirm zero regressions — but `z-nile/check.sh --full` excludes `slow.tsv` (`z-design/guards-name-slow-tier-specs`).
4. In E3 (`c0441.md:342`), the fallback for a flaking or pre-existing red slow spec during `watch-trace` says: "`watch-trace` fails closed and can be re-run with `--watch` on the remaining files." Re-running `--watch` only on "the remaining files" leaves the skipped watch file unrewritten (still watching only `z-nile/engine/main.luau` and none of its exercised `cmd/<name>.luau` closures, or failing if a pre-existing red exists on `origin/main`).
Critique: Leaving slow-tier membership unnoted in `check.sh` and `Regression guard` obscures both `check.sh`'s repeated 15.4 s cost and the fact that `check.sh --full` never runs `c0114/gate-cover.spec.luau` or `c0120/gate-homes.spec.luau`. Worse, E3's fallback silently abandons rewriting any watch file whose slow spec flakes once or has an unrelated red on `origin/main`.
Consequences: If a single slow spec flakes under 8-worker concurrency in Step 5, re-running `lune run z-nile/watch-trace -- --watch <that-watch-file>` in isolation rewrites *that* file cleanly; only if a spec is already red on `origin/main` itself would `watch-trace` be blocked forever unless documented. And running `z-nile/check.sh --slow -- tests/acceptance/c0120/gate-homes.spec.luau tests/acceptance/c0114/gate-cover.spec.luau` once in Step 6 (~49 s) and quoting it in `Verification log` avoids adding 49 s to `check.sh` on every restack while satisfying `z-design/guards-name-slow-tier-specs`.
Recommendation:
1. Beside `tests/acceptance/c0074/done-gate.spec.luau` in `.trackers/z-nile/issues/c0441/check.sh:40` and in `c0441.md` (`Regression guard`), add a comment stating its `slow.tsv` duration (`15.4 s`) and why `zz-test/check-sh-never-runs-the-slow-tier` gives way (it is one of `c0441`'s 13 overridden specs, which neither `--affected` nor `--full` runs).
2. In `c0441.md:355` and Step 6 (`c0441.md:443`), explicitly mark `c0120/gate-homes.spec.luau` (`5.5 s`) and `c0114/gate-cover.spec.luau` (`43.3 s`) as `slow.tsv` specs, run `z-nile/check.sh --slow -- tests/acceptance/c0120/gate-homes.spec.luau tests/acceptance/c0114/gate-cover.spec.luau` in Step 6, and record the result in `Verification log`.
3. Fix E3's fallback (`c0441.md:342`) so that on a transient slow-spec flake under concurrency, the executor re-runs `watch-trace -- --watch <flaked-watch-file>` (after rewriting the rest) so **zero** watch files are left unrewritten; if a spec is deterministically red on `origin/main` as well, escalate/stop rather than leaving stale `main.luau` watches.
Lesson: zz-test/check-sh-never-runs-the-slow-tier
Erred: zz-test
Upstream: z-design

### F6 [medium] `light.PROTECTED` in `z-nile/engine/light.luau` omits the new gate check, watch-trace modules, and extracted repository/approval guard modules
Where: `.trackers/z-nile/issues/c0441/c0441.md:109-128,134-155,178-221,257-315`
Evidence: `z-nile/engine/light.luau:31-78` defines `light.PROTECTED.files` ("The files that protect the repository and the pipeline: a change to any of them is never light, whatever its size"), which already includes `z-nile/check.sh`, `z-nile/affected.luau`, `z-nile/guard-bash.luau`, `z-nile/specs.luau`, `z-nile/lib/watch.luau`, `z-nile/lib/select.luau`, `z-nile/tests/run.luau`, `z-nile/engine/approval.luau`, `z-nile/engine/contract.luau`, `z-nile/engine/publish.luau`, and `z-nile/engine/boundcmd.luau`. `c0441` introduces a new gate check (`z-nile/local-limit.luau`, `z-nile/lib/locallimit.luau`), new watch-selector trace/rewrite modules (`z-nile/engine/spectrace.luau`, `z-nile/lib/watchrewrite.luau`, `z-nile/watch-trace.luau`), and extracts repository/main-checkout/approval-gap guards (`z-nile/engine/guard.luau`, `z-nile/engine/mainguards.luau`, `z-nile/engine/gitroot.luau`, `z-nile/engine/guesscheck.luau`), none of which are added to `light.PROTECTED.files`.
Critique: Without `light.PROTECTED` entries, a future `risk: easy` ticket (< 150 lines) can modify `locallimit.MAX`, `spectrace.validPath`, `watchrewrite.rewrite`, `refuseInMainCheckout` (`gitroot.luau`), `guarded` (`guard.luau`), `mainCheckoutGuards` (`mainguards.luau`), or `approvalGap` (`guesscheck.luau`) on the light path with no design review.
Consequences: Adding those paths to `light.PROTECTED.files` in `z-nile/engine/light.luau` requires listing `z-nile/engine/light.luau` in `Touched modules` (`c0441.md:257-315`) and checking `z-nile/tests/tooling/light-path.spec.luau:478-526` (`light-path.spec.luau` iterates `light.PROTECTED.files` and asserts `light.judgeDiff` flags every entry, and `repo-fence.spec.luau:148` allows `credential.` in `light.luau` — none of the new filenames contain `repo-fence` banned substrings).
Recommendation: Add `z-nile/local-limit.luau`, `z-nile/watch-trace.luau`, `z-nile/lib/locallimit.luau`, `z-nile/lib/watchrewrite.luau`, `z-nile/engine/spectrace.luau`, `z-nile/engine/gitroot.luau`, `z-nile/engine/guard.luau`, `z-nile/engine/mainguards.luau`, and `z-nile/engine/guesscheck.luau` to `light.PROTECTED.files` in `z-nile/engine/light.luau`, add `z-nile/engine/light.luau` to `Touched modules`, and add an assertion in `acceptance/local-limit.spec.luau` or `acceptance/lessons-and-docs.spec.luau` (via `z-nile/tests/tooling/light-path.spec.luau` in AC8, since z-nile acceptance specs cannot `@znile`-require `light.luau` under `c0460`) pinning their presence in `light.PROTECTED.files`.
Erred: z-design
Upstream: none

### F7 [low] `c0441.md` omits `f0399.readyOnMembers` from both `guesscheck.luau` and `cmd/ready.luau`, diverges between Design 1 and Step 1 on `main.luau`'s top requires, and lists both individual `z-nile/tests/` files and all of `z-nile/tests/` in `Touched modules`
Where: `.trackers/z-nile/issues/c0441/c0441.md:57-63,101,127,284-308,420`, `.trackers/z-nile/issues/c0441/experiments/E1-dag.py:13-19`
Evidence:
1. `z-nile/engine/main.luau:7896` defines `function f0399.readyOnMembers(raft: store.Item, members: { store.Item }, onId: string): { string }`, called only by `cmd.ready` at lines 8018 and 8200. `E1-dag.py:13-19` did not match `^function f0399\.\w+\(`, silently attaching `readyOnMembers` to the preceding `cmd.guesses` block, and `c0441.md:127` omits `readyOnMembers` from `guesscheck.luau` ("formerly `f0399`") without naming it under `cmd/ready.luau` (`c0441.md:101`).
2. Design 1 (`c0441.md:57-63`) lists 7 top-level requires in `main.luau` including `spectrace`, whereas Step 1 (`c0441.md:420`, the moves-only commit) lists 6 requires without `spectrace` (added in Step 3, `c0441.md:429`) — a helpful split, worth noting explicitly in Step 1 so the executor knows `guardRepoRoot` in `main.luau` calls `cli.fail` (`main.luau:273`) while `spectrace` lands in Step 3.
3. `Touched modules` (`c0441.md:284-308`) lists 24 individual files under `z-nile/tests/` and then `z-nile/tests/` as a whole directory at line 308 (to cover the 218 rewritten watch files), making `wsplan.overlaps` treat all of `z-nile/tests/` as overlapping any concurrent z-nile raft.
Critique: None of these breaks a careful implementer, but an executor mechanically moving `f0399.*` into `guesscheck.luau` would pull `layergit`, `stack`, and `status` into `guesscheck.luau` (or miss `readyOnMembers` when splitting `f0399`).
Consequences: Keeping `readyOnMembers` as a local helper inside `z-nile/engine/cmd/ready.luau` (its sole caller) avoids adding `layergit` and `stack` to `guesscheck.luau` and keeps the shared-module DAG minimal.
Recommendation: Note in `c0441.md:101,127` (and `E1-dag.py`) that `f0399.readyOnMembers` moves into `z-nile/engine/cmd/ready.luau` as a private helper rather than `guesscheck.luau`, note in Step 1 (`c0441.md:420`) that `guardRepoRoot` uses `cli.fail` and `spectrace` joins `main.luau` in Step 3, and add a short parenthetical or keep `z-nile/tests/` documented as intentional for the 218 watch files.
Erred: none
Upstream: none

Verdict: changes
