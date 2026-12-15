# Review 002: c0557 (design mode)
Inputs: worktree `HEAD` `14be3ff9fd8d6f6737fc8ca64a8be24124d518b6` (`origin/main` fetched at `a65218a59`, capture `4e8e509d35a7eba9f7b037eebc5c7bf343a69ec1`); uncommitted round-1 revision in `.trackers/z-nile/issues/c0557/{c0557.md,check.sh,design-review-001.md,design-refute-001.md,guesses.md,harvest.md,acceptance/{game-decouple,testlib-modules,helpers-decoupled,meta-decoupled,overrides-pinned,docs-and-non-goals}.spec.luau}`. Verified with `./zn check-design c0557`, `./zn lessons --check`, `./zn lessons --uncovered c0557`, `./zn lessons --unattributed c0557`, `./zn check c0557`, `./zn promote-check c0557`, and bounded Python/`stylua` whole-file `pin.digest` + mutant verification across all 36 pinned spec replacements.

Round 2 checks the answers to `design-review-001.md` in `design-refute-001.md`:
- **Round 1 F1 (10 permanent Luau guard/runner specs in `z-nile/tests/`)**: Closed. All 10 specs (`c0049/spec-isolation.spec.luau`, `c0184/{docs,homes}.spec.luau`, `c0185/{graph,library,place}.spec.luau`, `c0246/paths.spec.luau`, and `z-nile/tests/tooling/{affected,game-roots,home-rojo-failclosed}.spec.luau` plus their 3 `.watch.txt` files) are added to `c0557.md` (`Solution`, `Design §4`, `Touched modules`, `Overrides:` raising promoted overrides to 30, `Implementation steps`), both top-level and child `probe.luau` `@znile/engine/projects` requires in `c0246/paths.spec.luau` and `home-rojo-failclosed.spec.luau` are covered, `helpers-decoupled.spec.luau` verifies zero forbidden requires across all 10, and `overrides-pinned.spec.luau` whole-file `pin.digest`-pins all 10 (`stylua`-invariant).
- **Round 1 F2 (`c0524` Q3A vs Q3C conflict and rework contract)**: Closed. `c0557.md` (`Non-goals`, `G2`, `Design §4`, `R6`, `Other preps`, `AC6`), `guesses.md` (`G2`), and `acceptance/docs-and-non-goals.spec.luau` accurately cite `origin/main:.trackers/z-nile/issues/c0524/c0524.md` (`ffe84b749`, PR #1170, approved `14be3ff9f` under `Q3A`) and `c0524/acceptance/overrides-guard.spec.luau`, and pin `z-nile/go-migration.md` Owner Ruling #3 (Q3C, 2026-12-07) recording the `./zn rework c0524 --stage design` requirement before `./zn ready c0524`.
- **Round 1 F4 (`netfix`, `fakecli` `spend.md`, `sealcore` boundaries, dual `stripComments` sweep)**: Closed. `netfix.SPEC_DEFAULT` and `netfix.cpuLimitOk` are exported and boundary-tested, `helpers-decoupled.spec.luau` exercises `seal.stamp` with `risk: risky`, `guesses.md`, `acceptance/a.spec.luau`, and `/issues/active/` `canonCheck` against `./zn approve c0001 --check` plus `fakecli.rows` on 10-cell/14-cell `spend.md` + `spend.d/dev.tsv`, and `testlib-modules.spec.luau` pins `sweepCount == 2`, multi-line/unclosed HTML comments, `**Scope decision` cutoff, and malformed `guesses.md` refusal.
- **Round 1 F5 (`stripLuauComments` and `z-nile/guard-bash.luau` watch entry)**: Closed. Zero-`while`-loop `stripLuauComments` (and `graph.stripComments` in `testlib-modules.spec.luau`) with string/inline/block self-checks is in place across all four specs, and `z-nile/guard-bash.luau` is specified and pinned in `bound-every-probe.watch.txt` (gated on `fs.isFile("{TOP}/z-nile/guard-bash.luau")`).
- **Harvest (`harvest.md`)**: Closed. All five `design-review-001` entries match their `Erred:`/`Upstream:` step groups and pass `./zn lessons --check`, `--uncovered c0557`, and `--unattributed c0557`.
- **Round 1 F3 (whole-file merge-base pins in `overrides-pinned.spec.luau` and `meta-decoupled.spec.luau`)**: `overrides-pinned.spec.luau` (including `c0447/go-status.spec.luau` retaining `scanners`/`loops`/`cachepaths`, the 5 non-acceptance specs, working-tree + untracked `--no-renames` diff, and mutant checks) and `z-nile/tests/meta/architecture.spec.luau`'s whole-file pin in `meta-decoupled.spec.luau` are verified sound, **but** the newly added `bound-every-probe.spec.luau` span pin and source-substring pin in `acceptance/meta-decoupled.spec.luau` introduce a defect (`F1` below) that unconditionally fails `check.sh` AC4 at execution time.

### F1 [high] New `bound-every-probe.spec.luau` span pin in `acceptance/meta-decoupled.spec.luau` unconditionally fails `agentsSpan ~= nil` against `pin.normalise` and pins undocumented `toBe(2)`/`toBe(0)` source substrings
Where: `.trackers/z-nile/issues/c0557/acceptance/meta-decoupled.spec.luau:98-108,151-154,184-199`, `.trackers/z-nile/issues/c0557/c0557.md:164-165`, `z-nile/tests/lib/pin.luau:19-28`, `z-nile/tests/meta/bound-every-probe.spec.luau:53-58`
Evidence:
1. Round 1's F3 revision added `extractSpan` over `baseNorm = pin.normalise(bpShow.stdout)` in `.trackers/z-nile/issues/c0557/acceptance/meta-decoupled.spec.luau:184-199`:
```luau
local agentsSpan = extractSpan(
	baseNorm,
	'local rule = sentence(read("AGENTS.md"))',
	"t.expect(`{path} {fs.isFile(`{TOP}/{path}`)}`).toBe(`{path} true`)\nend"
)
t.assert(agentsSpan ~= nil, "missing AGENTS.md..ENFORCING span in base bound-every-probe")
```
In `z-nile/tests/meta/bound-every-probe.spec.luau:56-58`, `end` is indented with 3 tabs (`\n\t\t\tend`). `pin.normalise` (`z-nile/tests/lib/pin.luau:22-23`) runs `string.gsub(text, "[ \t]+", " ")` followed by `string.gsub(text, " \n", "\n")` (stripping trailing spaces before `\n`, not leading spaces after `\n`), so lines 57–58 of `baseNorm` normalize to:
```text
 t.expect(`{path} {fs.isFile(`{TOP}/{path}`)}`).toBe(`{path} true`)\n end
```
with a space between `\n` and `end` (`"\n end"`). Because line 196 passes `"...\nend"` (no space before `end`), `string.find(baseNorm, endMarker, s, true)` returns `nil` unconditionally. During E3 (`./zn check c0557`), `meta-decoupled.spec.luau` stopped earlier at line 129 (`expected 0, got 2`), so lines 158–203 never ran; once `c0557` decouples `z-nile/tests/meta/*` during execution, `meta-decoupled.spec.luau:198` will unconditionally throw `"missing AGENTS.md..ENFORCING span in base bound-every-probe"` on `origin/main`'s base blob.
2. In the same Round 1 F3 edit, `meta-decoupled.spec.luau:151-152` added source-text pins:
```luau
t.expect(string.find(bpCode, "toBe(2)", 1, true) ~= nil).toBe(true)
t.expect(string.find(bpCode, "toBe(0)", 1, true) ~= nil).toBe(true)
```
whereas `c0557.md:164` (`Design §4`) specifies only `(assert code == 2 and stderr contains "./zn run --time")` and `(assert code == 0)`. An executor following `c0557.md:164` who writes `t.assert(bare.code == 2, ...)` or `t.expect(wrapped.ok).toBe(true)` satisfies `Design §4` and `bound-every-probe.spec.luau` passes, yet fails the undocumented `"toBe(2)"` / `"toBe(0)"` substring checks (`zz-test/source-pins-name-what-the-design-names`).
Critique: Because `acceptance/meta-decoupled.spec.luau` is sequestered before `./zn ready`, the executor cannot edit it during `zz-execute`: `agentsSpan == nil` guarantees an unrecoverable AC4 stop, and undocumented source-text assertion spellings (`toBe(2)`, `toBe(0)`) trap a zero-context executor who follows `c0557.md:164` (`z-nile/tests/lib/pin.luau:13`, `zz-test/source-pins-name-what-the-design-names`).
Consequences:
1. Having `extractSpan` normalize `startMarker = pin.normalise(rawStart)` and `endMarker = pin.normalise(rawEnd)` and passing indented `"\n\tend"` in `agentsSpan`'s `endMarker` produces `"...\n end"`, matching `baseNorm` cleanly.
2. Computing and asserting the `IS_SEQUESTERED` merge-base anchors (`archCount == 1`, `helpersSpan ~= nil`, `agentsSpan ~= nil` in `meta-decoupled.spec.luau`, and `cnt == r.count` / `gsCount == 1` in `overrides-pinned.spec.luau`) **before** the pre-implementation red assertions inside `it(...)` lets `./zn check c0557` execute and verify every `baseSha` anchor against `origin/main` right now in prep (while still failing cleanly on `t.expect(naming).toBe(0)` and `has new require: true` pre-implementation, with zero change to `## Test plan` case names).
3. Naming `t.expect(bare.code).toBe(2)` and `t.expect(wrapped.code).toBe(0)` (alongside `"zz-review/bound-every-probe\t"`) explicitly in `c0557.md:164-165` (`Design §4`) aligns the design contract 1-for-1 with `meta-decoupled.spec.luau:151-154`.
Recommendation:
1. In `.trackers/z-nile/issues/c0557/acceptance/meta-decoupled.spec.luau`:
   - Pass `startMarker` and `endMarker` through `pin.normalise(...)` inside `extractSpan` and indent `end` (`"t.expect(`{path} {fs.isFile(`{TOP}/{path}`)}`).toBe(`{path} true`)\n\tend"`) in `agentsSpan` so `pin.normalise` preserves `"\n end"`.
   - When `IS_SEQUESTERED`, compute `expArch`/`archCount`, `helpersSpan`, and `agentsSpan` from `baseSha` and assert `archCount == 1`, `helpersSpan ~= nil`, and `agentsSpan ~= nil` before step 1 (`go-status`), then compare `headArch` and `headNorm` against them in step 4; re-run `./zn check c0557` and confirm `meta-decoupled.spec.luau` still fails at line ~155 (`expected 0, got 2`) *after* passing all three `baseSha` anchor assertions.
2. In `.trackers/z-nile/issues/c0557/c0557.md:164-165` (`Design §4`), state the exact required assertion spellings `t.expect(bare.code).toBe(2)` and `t.expect(wrapped.code).toBe(0)` (alongside `"zz-review/bound-every-probe\t"`) so `Design §4` names every source substring `meta-decoupled.spec.luau:149-154` pins.
Lesson: zz-test/source-pins-name-what-the-design-names
Erred: zz-test
Upstream: z-design

Verdict: changes
