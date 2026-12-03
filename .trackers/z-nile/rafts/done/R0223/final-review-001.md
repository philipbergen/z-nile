# Review 001: R0223 (final mode)
Inputs: `HEAD` `51d86bf83` (finish commit `9bbd168a9dfc70fb158b80a4cbbc638d7afc403b`, `origin/main` `678909cf1`), `.trackers/z-nile/rafts/active/R0223/{R0223.md,check.sh,trace.md}`, `.trackers/z-nile/issues/active/c0489/{c0489.md,check.sh,guesses.md,approval.md,harvest.md,mutants.md,design-review-003.md,design-refute-003.md}`, `.trackers/z-nile/issues/active/c0489/acceptance/{layout-and-treehash,host-and-docs}.spec.luau`, `./zn capture c0489` (`a59d3367f414bddfa73592bfa3ff1c0441e9f3eb`), and `git diff origin/main...HEAD`.

### F1 [high] Compaction ID rewriting and legacy counter/freeze fallbacks break on home-moved docs and pre-c0114 counters
Where: `z-nile/engine/compact.luau:41-44,128-130`, `z-nile/engine/main.luau:820-824,3068-3093,3145,3779-3781,3876-3879`, `z-nile/engine/publish.luau:105-110,811-819,927-938`, `z-nile/engine/audit.luau:587-612`
Evidence:
1. `compact.apply` (`z-nile/engine/compact.luau:41-44,128-130`) decides whether to rewrite item IDs in a tracked file via:
   ```luau
   local function rewritesIds(path: string, roots: { string }): boolean
       return projects.rootOf(path, roots) ~= nil
           and (string.match(path, "%.md$") ~= nil or string.match(path, "%.sh$") ~= nil)
   end
   ```
   Before `c0489`, `<project>/.tracker/{architecture,game-design}.md` lived under `roots`, so `./zn compact` and `./zn remap` rewrote item IDs in them via `ids.rewrite(text, map)`. Moving those documents to `<home>/architecture.md` and `<home>/game-design.md` puts them outside `roots`, so `compact.apply` falls through to `ids.rewritePaths` (which only rewrites `tests/acceptance/<id>` paths) and leaves item IDs (`c0100` -> `c0005`, etc.) unmapped. Running `bash z-nile/check.sh --slow` fails directly on this:
   ```
   FAIL tests/acceptance/c0081/compact.spec.luau :: rewrites ids in tracker documents and check.sh files in one pass
        z-nile/tests/acceptance/c0081/compact.spec:316: expected true, got false
   ```
   (`t.expect(has(read(wt, "pickman/architecture.md"), "c0005 added the store.")).toBe(true)`).
2. Replacing `ids.FILE = "z-nile/next"` / `ids.OLD_FILE = "tracker/next"` with `ids.FILE = ".trackers/next"` / `ids.OLD_FILE = "z-nile/next"` left `ids.LEGACY_COUNTERS = { "z-nile/next", "tracker/next" }` checked only in `audit`'s `old-counter` loop and `publish.allowed`. Meanwhile, `localCounters()` (`main.luau:820-824`), `audit.run`'s `counter-unmigrated` fallback (`audit.luau:588,602-610`), `publish.commit`'s `oldText` and tombstone migration (`publish.luau:811,937`), `cmd.compact`'s tombstone write (`main.luau:3779-3781`), and `refuseWindow` (`main.luau:3876-3879`) only inspect `ids.OLD_FILE` (`z-nile/next`) and ignore `tracker/next` when both `.trackers/next` and `z-nile/next` are absent. Running `bash z-nile/check.sh --slow` fails:
   ```
   FAIL tests/acceptance/c0114/window.spec.luau :: in the window the branch publishes nothing, and merges of main are plain (line 116)
   FAIL tests/acceptance/c0114/window.spec.luau :: the first publish after landing moves the counter in its lease push (line 140)
   FAIL tests/acceptance/c0114/window.spec.luau :: later publishes count on .trackers/next, and tracker/next is never written again (line 39)
   FAIL tests/tooling/window-new-raft.spec.luau :: right after the landing, offline says origin is as last fetched, and publishing fetches and works (line 87)
   FAIL tests/acceptance/c0114/compact-roots.spec.luau :: renumbers both roots from one sequence and rewrites the ids in every root's documents (line 59: error next-missing .trackers/next)
   ```
3. `c0120Move()` (`main.luau:3068-3093`) still scans only `"z-nile/.tracker/issues/{,active/,done/}c0120"` (missing `".trackers/z-nile/issues/{,active/,done/}c0120"`), and `FREEZES[1].paths` (`main.luau:3145`) lists `{ "tracker", "src", "tests", "pickman" }` without `".trackers/pickman"`, failing in `--slow`:
   ```
   FAIL tests/tooling/busy-holds-move.spec.luau :: ignores a branch holding the pinned move, and lists a look-alike or an unpinned one (line 61)
   FAIL tests/acceptance/c0120/freeze.spec.luau :: the exemption is off without paths, and once origin/main holds the move (line 184)
   ```
Critique: `./zn compact` / `./zn remap` silently corrupt cross-references in `<home>/architecture.md` and `<home>/game-design.md` (which routinely cite issue IDs like `(c0185)` and `(f0203)`), and historical pre-`c0114` counter/freeze paths break because single-hop `OLD_FILE` replaced two-era `LEGACY_COUNTERS` without preserving `tracker/next` fallback. Patching only the failing specs would mask a real compaction regression on the repository's moved design documents.
Consequences: Extending `rewritesIds` in `compact.luau` to cover `<home>/architecture.md` and `<home>/game-design.md` for every registered project home (`p.home ~= "."`) must NOT widen ID rewriting to arbitrary `.md` files (`README.md`, skill lessons, or `AGENTS.md` stay on `ids.rewritePaths` only, preserving `R0270` / `c0081`'s scope). Supporting two-hop counter fallback (`ids.LEGACY_COUNTERS` in order: `z-nile/next`, then `tracker/next`) means `publish.counterOf` / `publish.commit`, `trackerstate.judge`, `cmd.compact`, `audit.run`, and `localCounters` must tombstone whichever legacy counter file (`z-nile/next` or `tracker/next`) actually supplied the pre-migration counter, while `trackerstate.judge` still permits a legacy counter edit ONLY when `base[ids.FILE] == nil` and either `result[ids.FILE] == nil` (pre-cutover) or `opts.read(result[legacyFile]) == ids.TOMBSTONE` (atomic cutover).
Recommendation:
1. In `z-nile/engine/compact.luau`, pass `homes` to `rewritesIds(path, roots, homes)` so `<home>/architecture.md` and `<home>/game-design.md` (for registered `homes`) also run `ids.rewrite(text, map)` alongside files under `roots`.
2. In `z-nile/engine/{main,publish,audit,trackerstate}.luau`, resolve the unmigrated fallback counter across `ids.LEGACY_COUNTERS` (`z-nile/next` first, then `tracker/next` when `z-nile/next` is absent) in `localCounters`, `audit.run` (`counter-unmigrated`), `publish.commit` / `publish.counterOf` (tombstoning the matched legacy counter path), `trackerstate.judge`, `cmd.compact`, and `refuseWindow`.
3. In `z-nile/engine/main.luau`, add `.trackers/z-nile/issues/{,active/,done/}c0120` to `c0120Move()` and `".trackers/pickman"` to `FREEZES[1].paths`.
4. Add unit tests for `compact.apply` on `<home>/{architecture,game-design}.md` and `tracker/next` fallback in `z-nile/tests/tooling/unified-trackers.spec.luau`, and verify `c0081/compact.spec.luau`, `c0114/{compact-roots,window}.spec.luau`, `c0120/freeze.spec.luau`, `tests/tooling/{window-new-raft,busy-holds-move}.spec.luau` pass.
Erred: zz-execute
Upstream: z-design

### F2 [high] Slow-tier specs (`z-nile/tests/slow.tsv`) were never executed: unedited `Overrides:` entry `c0114/finished.spec.luau` and 17 other slow specs fail on `c0489` regressions
Where: `.trackers/z-nile/issues/active/c0489/c0489.md:251-254`, `z-nile/tests/acceptance/c0114/finished.spec.luau:40-57,127,164`, `z-nile/tests/acceptance/c0001/tracker-lifecycle.spec.luau:214`, `z-nile/tests/acceptance/c0034/locator.spec.luau:138`, `z-nile/tests/acceptance/c0081/allocate.spec.luau:141-145`, `z-nile/tests/acceptance/c0114/compact-roots.spec.luau:30,59`, `z-nile/tests/acceptance/c0114/roots-cli.spec.luau:82`, `z-nile/tests/acceptance/c0114/classified.spec.luau:32-37,367`, `z-nile/tests/acceptance/c0114/gate-cover.spec.luau:122`, `z-nile/tests/acceptance/c0116/{claims,compact-record,plan-cli,recombine}.spec.luau`, `z-nile/tests/acceptance/c0116/issue-design.spec.luau:137`, `z-nile/tests/acceptance/c0117/wrapper.spec.luau:157`, `z-nile/tests/acceptance/c0120/homes.spec.luau:394-396,424`, `z-nile/tests/acceptance/c0183/capture.spec.luau:43-44,60`, `z-nile/tests/acceptance/c0374/reads-homes.luau:26,69-73`, `z-nile/tests/tooling/dispatch-guards.spec.luau:435`
Evidence:
1. Comparing `c0489.md` `Overrides:` (197 paths) against `git diff --name-only origin/main...HEAD -- '*/tests/acceptance/**'` (189 modified paths) via:
   ```bash
   ./zn run --time 15 -- python3 -c 'import re, subprocess; doc = open(".trackers/z-nile/issues/active/c0489/c0489.md").read(); s = doc[doc.index("\nOverrides:"):doc.index("\n## Test plan")]; ov = set(re.findall(r"`([a-z0-9_-]+/tests/acceptance/[^`]+)`", s)); diff = set(subprocess.check_output(["git", "diff", "--name-only", "origin/main...HEAD", "--", "*/tests/acceptance/**"], text=True).splitlines()); print("Unlisted:", sorted(diff - ov)); print("Unedited in Overrides:", sorted(ov - diff))'
   ```
   prints 8 listed-but-unedited files:
   `['z-nile/tests/acceptance/c0114/finished.spec.luau', 'z-nile/tests/acceptance/c0118/page.spec.luau', 'z-nile/tests/acceptance/c0120/finished.spec.luau', 'z-nile/tests/acceptance/c0184/docs.spec.luau', 'z-nile/tests/acceptance/c0193/tree.spec.luau', 'z-nile/tests/acceptance/c0244/homes.spec.luau', 'z-nile/tests/acceptance/c0246/paths.spec.luau', 'z-nile/tests/acceptance/c0374/reads-homes.luau']`.
   Per `zz-review` Code mode item 12, *"a line naming one the diff turns red without the change, is **high**."* `z-nile/tests/acceptance/c0114/finished.spec.luau` was left untouched while `z-nile/tests/acceptance/c0114/rewrites.luau` rewrote `rewrites.FINISHED` to `.trackers/z-nile/...` (which did not exist at pre-`c0120` commit `PRE`), and `movedIds(".")` (`finished.spec.luau:46`) still scans `{base}/z-nile/.tracker/...`, failing 3 of 5 cases in `bash z-nile/check.sh --slow`:
   ```
   FAIL tests/acceptance/c0114/finished.spec.luau :: every check.sh finished when c0114 lands is already rewritten
        still naming a moved path: .trackers/z-nile/issues/done/c0001/check.sh (missing), ...
   FAIL tests/acceptance/c0114/finished.spec.luau :: a raft that finishes later with old paths in its check.sh leaves this spec green
   FAIL tests/acceptance/c0114/finished.spec.luau :: each special edit names a listed finished file and applies once
   ```
2. `z-nile/check.sh --full` skips `z-nile/tests/slow.tsv`; running `bash z-nile/check.sh --slow` fails across 17 additional slow-tier specs broken by incomplete `c0489` edits (aside from 4 non-`c0489` items noted below):
   - `c0001/tracker-lifecycle.spec.luau:214`: `git show --numstat` still excludes `:(exclude)pickman/.tracker` instead of `:(exclude).trackers/pickman` (`expected 8, got 25`).
   - `c0034/locator.spec.luau:138`: replaced `:(exclude)z-nile/next` with `:(exclude).trackers/next`, copying live `z-nile/next` into the fixture so `new issue` mints `c0490` instead of `c0010` (`check c0010` fails with unknown id instead of `AC_LIST`).
   - `c0081/allocate.spec.luau:141-145`: `lastChanged()` is sorted, and `".trackers/next"` now sorts before `".trackers/pickman/issues/c0891/..."`.
   - `c0081/compact.spec.luau:316`, `c0114/compact-roots.spec.luau:30,59`, `c0114/window.spec.luau:39,116,140`, `c0120/freeze.spec.luau:184,237`, `tests/tooling/window-new-raft.spec.luau:87`, `tests/tooling/busy-holds-move.spec.luau:61,81`: fail on `F1` plus `trackerfix.new` seeding `.trackers/next` alongside `tracker/next` in pre-`c0114` fixtures (`compact-roots`, `window`, `window-new-raft` need `.trackers/next` removed from `origin/main` when simulating pre-`c0114` state).
   - `c0114/roots-cli.spec.luau:82`: `P` was changed to `".trackers/pickman"`, so `fs.readFile("{TOP}/{P}/architecture.md")` fails with `No such file or directory` (the file is at `{TOP}/pickman/architecture.md` and belongs at `pickman/architecture.md` in `seed`).
   - `c0114/classified.spec.luau:32-37,367` (and `c0116/retired.spec.luau:160`, which runs it): `copyTree()` loops over `projects.roots(...)` (now `.trackers/<name>` instead of `<name>/.tracker`), so the copied tree lacks `<home>` directories (`pickman/`, `arcade/`, ...) that `ac.sh`'s `pickman_fence_all` requires, and skips `.trackers/z-nile` even though `git ls-files z-nile` no longer includes it. *(Note: the `two rafts share the slug agy-session-adapter-and-gemini-lineup: R0160, R0161` failure at `classified.spec.luau:258`, `c0193/scanners.spec.luau:100` `skills.oldLessonIds`, `c0120/finished.spec.luau:1081` `c0468`/`c0469`, and `c0120/gate-homes.spec.luau` outer-sandbox `xcrun_db` all predate `c0489` on `origin/main` or come from the outer sandbox, and are not `c0489` regressions.)*
   - `c0114/gate-cover.spec.luau:122`: asserts `check.sh` contains `--ignore='**/.tracker/**' --ignore='**/.cache/**'` without `--ignore='**/.trackers/**'`.
   - `c0116/claims.spec.luau:97`, `c0116/compact-record.spec.luau:67`, `c0116/recombine.spec.luau:85` — and 9 more specs found by `git grep -n "rafts/active/\*/prompt\.md" -- '*/tests/**'`:
     `z-nile/tests/acceptance/c0116/plan-cli.spec.luau:49`, `z-nile/tests/acceptance/c0136/renumber-streams.spec.luau:38`, `z-nile/tests/acceptance/c0278/close-cli.spec.luau:76`, `z-nile/tests/acceptance/c0278/readers.spec.luau:84`, `z-nile/tests/acceptance/d0298/carry.spec.luau:100`, `z-nile/tests/acceptance/d0298/ready-order.spec.luau:50`, `z-nile/tests/tooling/raft-plan-deps.spec.luau:19`, `z-nile/tests/tooling/recombine-members.spec.luau:37`, `z-nile/tests/tooling/tributary-source.spec.luau:36` — all seed `[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/*/.tracker/rafts/active/*/prompt.md\n"` instead of `/.trackers/*/rafts/active/*/prompt.md\n`, leaving `prompt.md` untracked (`?? .trackers/pickman/rafts/active/.../prompt.md`) in `f.main` after `ready`.
   - `c0116/issue-design.spec.luau:137`: `local tr = "{SB}/pickman/.tracker"` instead of `"{SB}/.trackers/pickman"`.
   - `c0117/wrapper.spec.luau:157`: `fs.writeFile("{repo}/z-nile/projects.toml", ...)` throws `os error 2` because line 155 changed from `fs.writeDir("{repo}/z-nile/.tracker/...")` to `fs.writeDir("{repo}/.trackers/z-nile/...")` without `fs.writeDir("{repo}/z-nile")`.
   - `c0120/homes.spec.luau:394,396,424`: expects `.tracker/issues/f0010` instead of `../.trackers/pickman/issues/f0010` when run from `pickman/`, and `(z-nile/.tracker has no architecture.md: this project has none)` instead of `(z-nile has no architecture.md: this project has none)`.
   - `c0183/capture.spec.luau:43-44,60`: seeds and matches `{n}/.tracker/issues/...` instead of `.trackers/{n}/issues/...`.
   - `tests/tooling/dispatch-guards.spec.luau:435`: expects `"raft R0040 belongs to pickman/.tracker"` instead of `"raft R0040 belongs to .trackers/pickman"`.
   - `c0374/reads-homes.luau:26,69-73` (listed in `Overrides:`): still hardcodes `ITEM = "{HOME}/.tracker/issues/done/c9999/check.sh"` instead of `{FX}/repo/.trackers/z-nile/issues/done/c9999/check.sh`.
Critique: Because `z-nile/check.sh --full` excludes `slow.tsv`, bulk regex replacements over `Overrides:` and `tests/tooling/` were never executed against the slow tier. Merging `R0223` as-is will turn post-merge `watch-net` (`z-nile/check.sh --slow`) red across 18 specs and leave stale unedited entries in `Overrides:`.
Consequences: Note that `z-nile/engine/contract.luau:26` hashes only `Problem`, `Solution`, `Design`, `Acceptance criteria`, and `Test plan` (not `## Regression guard`), so trimming the 5 genuinely unchanged specs (`c0118/page.spec.luau`, `c0120/finished.spec.luau`, `c0193/tree.spec.luau`, `c0244/homes.spec.luau`, `c0246/paths.spec.luau`) from `c0489.md`'s `Overrides:` list keeps `c0489/approval.md` intact (`./zn guesses c0489 --check` / `./zn approve c0489 --check`). In `c0114/rewrites.luau` + `c0114/finished.spec.luau`, remember `c0114/finished.spec.luau` reads `c0114`'s historical result at `PRE` (`z-nile/.tracker/...`), whereas `movedIds(".")` checks the current working tree (`.trackers/z-nile/...`): keep `rewrites.FINISHED` / `rewrites.SPECIAL` on `z-nile/.tracker/...` (as `c0114` left them at `PRE`) while updating `movedIds` and Case 5's `trackerfix` paths in `c0114/finished.spec.luau` for `.trackers/z-nile`.
Recommendation: Fix `c0114/finished.spec.luau` (with `c0114/rewrites.luau`), all 17 `c0489`-regressed slow-tier specs above, all 12 stale `/*/.tracker/rafts/active/*/prompt.md` `.gitignore` seeds, and `c0374/reads-homes.luau` (plus `c0184/docs.spec.luau` in `F4`); remove the 5 genuinely untouched specs from `c0489.md` `Overrides:` (confirming `./zn approve c0489 --check` still holds); and run every modified slow-tier spec via `(cd z-nile && lune run tests/run -- <slow-specs...>)` before `./zn finish c0489`.
Lesson: z-design/confirm-overrides-with-a-suite-run
Erred: zz-execute
Upstream: z-design

### F3 [medium] `repo-fence.spec.luau` `homeOfRoot(root)` and `.tracker/` skip were not updated for `.trackers/<project>` roots
Where: `z-nile/tests/tooling/repo-fence.spec.luau:678-699,734-738`
Evidence:
1. At `z-nile/tests/tooling/repo-fence.spec.luau:678-681`, the comment was updated for `.trackers/pickman` while the function body still takes the parent directory before the last `/`:
   ```luau
   -- a root's home: the folder holding it (`.trackers/pickman` is pickman/'s), as the registry derives it
   local function homeOfRoot(root: string): string
       return string.match(root, "^(.*)/[^/]+$") or "."
   end
   ```
   For every unified root (`".trackers/pickman"`, `".trackers/z-nile"`, `".trackers/arcade"`, ...), `homeOfRoot(root)` returns `".trackers"` instead of `"pickman"` / `"z-nile"` / `"arcade"`. Consequently, line 695 (`homeOfRoot(root) == home`) is always `false`, so any future unfinished ticket in `issues/`, `issues/active/`, `rafts/`, or `rafts/active/` that registers a sequestered spec in `ALLOWED` at its post-promotion path `<home>/tests/acceptance/<id>/<file>` will fail `"every allow-list key names a file, or an unfinished item's spec where done will promote it"`.
2. At `z-nile/tests/tooling/repo-fence.spec.luau:734-738` (`"every caller of the fence outside fence.sh takes its folders from pickman_fence_all"`), sequestered item scripts/helpers are skipped with:
   ```luau
   or string.find(path, ".tracker/", 1, true) ~= nil
   ```
   `".trackers/"` does not match `".tracker/"`, so any sequestered `.sh` or `.luau` helper under `.trackers/<project>/...` that fences a fixture will be falsely flagged.
Critique: Both checks currently pass vacuously only because every key in `ALLOWED` today is already promoted on disk and no current sequestered helper calls `pickman_fence` directly; the first future ticket that uses either documented mechanism will fail the repository-fence gate.
Consequences: `repo-fence.spec.luau` also runs in fixtures without `z-nile/engine/projects.luau` (`lines 278-296`), so `homeOfRoot(root)` must stay self-contained when `projects.luau` is absent (`string.match(root, "^%.trackers/([^/]+)$") or string.match(root, "^([^/]+)/%.tracker$") or "."`).
Recommendation: Update `homeOfRoot(root)` at `repo-fence.spec.luau:679-681` to match `^%.trackers/([^/]+)$` and `^([^/]+)/%.tracker$` (falling back to `"."` for `"tracker"`), add `or string.find(path, ".trackers/", 1, true) ~= nil` at line 736, and assert `homeOfRoot` / sequestered allow-list resolution in `repo-fence.spec.luau` or `unified-trackers.spec.luau`.
Erred: zz-execute
Upstream: none

### F4 [medium] `README.md`, `zz-rules`, sequestration pathspecs, and CLI messages retain stale `.tracker`, root `architecture.md`, and `z-nile/next` references
Where: `z-nile/README.md:236`, `z-nile/tests/acceptance/c0184/docs.spec.luau:78`, `z-nile/skills/zz-rules/SKILL.md:69,123`, `z-nile/skills/zz-review/SKILL.md:116`, `z-nile/skills/zz-test/SKILL.md:92`, `z-nile/skills/zz-execute/SKILL.md:64`, `z-nile/tests/acceptance/c0114/docs.spec.luau:270`, `z-nile/engine/main.luau:88,3755`
Evidence:
1. Running:
   ```bash
   git grep -n -E '(\.tracker([^s]|$)|z-nile/(next|compaction\.txt|watch-passed)|In its root.*architecture\.md)' -- AGENTS.md SETUP.md 'z-nile/README*' 'z-nile/skills/*/SKILL.md' 'z-nile/templates/**' ':(exclude).trackers/**' 'pickman/skills/**' 'arcade/skills/**' 'portal/skills/**' 'snake/skills/**' 'invaders/skills/**' 'asteroids/skills/**' z-nile/engine/main.luau
   ```
   surfaces:
   - `z-nile/README.md:229,236`: line 229 defines `"A project with code has a home, <name>/, with its tracker root at .trackers/<name>/"`, and line 236 still states `- In its root, \`architecture.md\`, with one \`deps\` block.` (`architecture.md` now lives in `<name>/architecture.md`, its home, violating `c0489` AC7; `z-nile/tests/acceptance/c0184/docs.spec.luau:78` was placed in `c0489.md` `Overrides:` specifically for this line and left untouched).
   - `z-nile/skills/zz-rules/SKILL.md:69` and `:123`: still define tooling-only PRs as `(no path under a game home outside that home's \`.tracker/\`)` and `(no path under a game home — \`pickman\`, \`arcade\`, \`portal\`, \`snake\`, \`invaders\`, \`asteroids\` — outside \`<home>/.tracker/\`)`, even though game homes no longer contain `.tracker/`.
   - `z-nile/engine/main.luau:88`: `./zn --help` for `renumber` still prints `<new> defaults to the next free number (z-nile/next, by one)` instead of `(.trackers/next, by one)`.
   - `z-nile/engine/main.luau:3755`: `compact` busy-branch error still prints `compact: these branches change a project root (tracker/, z-nile/.tracker/, ...) or tests/acceptance/:` instead of naming `.trackers/<project>/`.
2. In `z-nile/skills/zz-review/SKILL.md:116`, `z-nile/skills/zz-test/SKILL.md:92`, `z-nile/skills/zz-execute/SKILL.md:64`, and `z-nile/tests/acceptance/c0114/docs.spec.luau:270`, the documented sequestration command kept retired `'tracker/**/check.sh' 'tracker/**/acceptance/**'` while dropping `'*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'`. Running the documented command on `R0223` itself:
   ```bash
   git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'
   ```
   filters out the `origin/main` `*/.tracker/` sources so Git cannot pair renames, reporting 1,000+ `A` lines instead of `R100` and hiding any deletion from `*/.tracker/`. Including `'*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` pairs every `R100` rename cleanly.
Critique: `c0489` AC7 requires `README.md` and `zz-rules/SKILL.md` to have no stale `.tracker/` or root doc references, and dropping `'*/.tracker/**'` from the sequestration pathspec while keeping `'tracker/**'` breaks rename pairing across the retired `<project>/.tracker/` era.
Consequences: Both `z-nile/tests/acceptance/c0184/docs.spec.luau` and `z-nile/tests/acceptance/c0114/docs.spec.luau` are already listed in `c0489.md` `Overrides:`, and `z-nile/tests/acceptance/c0239/docs.spec.luau:127` only pins the prefix `"A pull request that changes only tooling"`, so updating all of these lines requires zero new `Overrides:` entries.
Recommendation:
1. Update `z-nile/README.md:236` to `- In its home, \`architecture.md\`, with one \`deps\` block.` (and update `z-nile/tests/acceptance/c0184/docs.spec.luau:78` in lockstep).
2. Remove `outside that home's \`.tracker/\`` / `outside \`<home>/.tracker/\`` from `z-nile/skills/zz-rules/SKILL.md:69,123` (keeping `"A pull request that changes only tooling"` intact for `c0239/docs.spec.luau`).
3. Keep `'*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` alongside `'tracker/**'` and `'.trackers/**'` in `z-nile/skills/{zz-review,zz-test,zz-execute}/SKILL.md` and `z-nile/tests/acceptance/c0114/docs.spec.luau:270`.
4. Update `z-nile/engine/main.luau:88,3755` (and clean up stale `.tracker` comments in `z-nile/go/internal/host/{front,init,unusual}.go` if touched).
Lesson: z-design/restated-rules-move-together
Erred: zz-execute
Upstream: none

### F5 [medium] `mutants.md` omits several behavioural rules from `c0489` Design and `unified-trackers.spec.luau` lacks direct assertions on `mutants.owed` and `light.judgeDiff`
Where: `.trackers/z-nile/issues/active/c0489/mutants.md:1-26`, `.trackers/z-nile/issues/active/c0489/c0489.md:87,97,107,122-127`, `z-nile/engine/mutants.luau:179-185`, `z-nile/engine/light.luau:244-291`, `z-nile/tests/tooling/unified-trackers.spec.luau`
Evidence:
Auditing `.trackers/z-nile/issues/active/c0489/mutants.md` (22 rows) against `c0489.md` `## Design` (`zz-review` Code mode item 13: *"every behavioural rule in the Design has a row, every named spec case can actually fail on an assertion, and no plausible mutant is missing"*) shows four Design behavioural rules without rows in `mutants.md`:
1. `c0489.md:87` (`audit.leftovers`): flags tracked files under retired `<project>/.tracker/` roots with `old-root` while exempting `tracker/next` and `z-nile/next` tombstones (`z-nile/engine/audit.luau:113-145` — `mutants.md` row 22 only covers `old-counter`).
2. `c0489.md:97` (`treehash.blastPaths` project home emission): emits bare `p.home` (no trailing slash) for unified `.trackers/<name>` non-`z-nile` projects vs `p.home .. "/"` + `p.root .. "/"` for legacy `<home>/.tracker` registries (`z-nile/engine/treehash.luau:171-182` — `mutants.md` row 16 only mutates `addUnifiedTrackers`).
3. `c0489.md:122-127` (`host.Locate` / `isInRepoTracker` fail-closed conditions): `mutants.md` row 25 only mutates condition 3 (`z-nile/engine/main.luau` regular-file check), omitting condition 1 (`.trackers` symlink check on disk and `120000` in index, `front.go:221-224,237-242`), condition 2 (`!exists(".trackers/.git")`, `front.go:225-227`), and condition 4 (tracked `z-nile/projects.toml` when `HEAD` exists, `front.go:233-236`).
4. `c0489.md:107` (`mutants.owed` and `light.judgeDiff` / `exempt`): `z-nile/engine/mutants.luau:181` and `z-nile/engine/light.luau:247-248,281-282` added `.trackers/` exemptions, and neither module has a unit assertion on `.trackers/` paths in `z-nile/tests/tooling/unified-trackers.spec.luau` or a row in `mutants.md` (for example, removing `or string.sub(path, 1, 10) == ".trackers/"` in `light.luau:248` or `:282` survives the affected test suite today!).
Critique: Leaving `light.luau` and `mutants.luau`'s `.trackers/` branches untested allows a mutant on leading `.trackers/...` paths (which is how every repo-relative unified tracker path is spelled: `.trackers/pickman/...`, never `/.trackers/...` without a leading slash!) to survive undetected: in `light.luau:247`, `string.find(".trackers/pickman/...", "/.trackers/", 1, true)` is `nil`, so `string.sub(path, 1, 10) == ".trackers/"` on line 248 and `~= ".trackers/"` on line 282 are the ONLY lines handling real unified tracker paths in `light.luau`, and nothing in the test suite exercises them!
Consequences: Adding unit assertions in `z-nile/tests/tooling/unified-trackers.spec.luau` for `mutants.owed` and `light.judgeDiff` (including `.trackers/<p>/issues/<id>/acceptance/x.spec.luau` not triggering the promoted-spec refusal, `.trackers/<p>/.models.toml` still triggering the `.models.toml` refusal at line 274, and `.trackers/` lines counting as 0 toward `light.BOUND`) plus mutant rows for items 1–4 (and `F1`'s `compact.luau` home-doc ID rewrite) closes every surviving mutant gap without touching sequestered files.
Recommendation: Add direct unit assertions for `mutants.owed`, `light.judgeDiff`, and `audit.leftovers` in `z-nile/tests/tooling/unified-trackers.spec.luau`, kill and record mutants for items 1–4 (plus `F1`'s `compact.apply` home-doc rule) in `.trackers/z-nile/issues/active/c0489/mutants.md` using a `.cache/` scratch copy (`zz-review/mutant-runs-get-their-own-copy`), and re-run `./zn finish c0489`.
Erred: zz-execute
Upstream: none

## Code mode checks
- **Correctness**: Ran `z-nile/check.sh --affected` (PASS, 389.6s), `./zn check c0489` (PASS, 8/8), `./zn check R0223` (PASS, 3/3), and `bash z-nile/check.sh --slow` (FAIL: uncovered `F1` and `F2`), plus code audit uncovering `F3`.
- **Sequestration**: Checked `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'`. Every `acceptance/**` file across all 7 projects is `R100` mode-preserving byte-for-byte (only `.trackers/z-nile/issues/active/c0489/acceptance/watch.txt` added by `./zn finish`), `c0489/check.sh` and `R0223/check.sh` are `R100`, and only the exact 19 owner-authorized `check.sh` files (`G2`/`G5`: 17 `done/**/check.sh` + `c0137/check.sh` + `c0181/check.sh`) were mechanically rewritten. Documented pathspec omission recorded in `F4`.
- **Weak tests**: Audited `layout-and-treehash.spec.luau`, `host-and-docs.spec.luau`, `unified-trackers.spec.luau`, and Go `internal/host` / `cmd/zn` tests; missing `mutants.owed` / `light.judgeDiff` unit coverage recorded in `F5`.
- **Design adherence & scope fidelity**: Compared `./zn capture c0489` (`a59d3367f414bddfa73592bfa3ff1c0441e9f3eb`) with `c0489.md` (`Problem`, `Non-goals`, and `Solution` match verbatim; `guesses.md` `G1`–`G5` approved in `approval.md`; `TestMain` `z-nile/bin` PATH strip recorded in `c0489.md` Verification log). AC7 / Design gaps recorded in `F1`, `F4`, `F5`.
- **Architecture rules (`zz-arch`)**: Pure/adapter split respected across `projects`, `ids`, `publish`, `trackerstate`, `treehash`, `select`, `watch`, and Go `host`; scanning loops pass `c0193/tree.spec.luau`.
- **Performance**: Non-`z-nile` `blastPaths` uses single O(1) `REV:<project>` tree entries; zero `<project>/src/` runtime files changed.
- **Repository safety**: Checked `fence.sh`, `ac.sh`, `fence.luau`, `cachepaths.luau`, `repo-fence.spec.luau`, `c0489/check.sh`, `R0223/check.sh`, `unified-trackers.spec.luau`, and Go `front_test.go` against `zz-test` "Caught only by review". All test writes stay confined to `.cache/` or jailed `$TMPDIR`; `repo-fence.spec.luau` `homeOfRoot` / `.trackers/` skip defect recorded in `F3`.
- **Everything in the first round**: Full stack, docs, Go host, slow tier, `Overrides:`, `repo-fence`, and `mutants.md` audited in Round 001.
- **Lessons**: Checked `c0489/harvest.md` (all 28 design-review findings from rounds 1–3 harvested with `(erred z-design)`) and searched `zz-review`, `z-design`, and `zz-test` lessons.
- **A ruling line in the diff**: Zero `shipped:` or `Ruled (user, ...)` lines added in `git diff origin/main...HEAD`.
- **Bounded commands**: Verified `c0489/check.sh`, `R0223/check.sh`, specs, and recorded experiments start no unbounded background processes.
- **Regressions and the Overrides check**: All 189 modified promoted `*/tests/acceptance/**` files are named in `c0489.md` `Overrides:` (0 unlisted modified files); unedited red `Overrides:` entry `c0114/finished.spec.luau` and slow-tier regressions recorded in `F2`.
- **Mutants**: Audited all 22 rows of `c0489/mutants.md`; missing behavioural rules recorded in `F5`.

## Judged criteria (final mode)
none

Verdict: changes
