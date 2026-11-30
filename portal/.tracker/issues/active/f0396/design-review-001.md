# Design Review 001 — f0396

Verdict: changes

## Findings

### F1 [high] — No prototype or mutation check was run during prep, leaving all 13 `Rules and mutants` rows `reasoned` and `promote-check` untried against `StartLevel` types

`f0396.md:176` states: `"Mutation check: not run against a prototype during prep (checked rows are reasoned; each mutant is a targeted single-line fault verified by inspection against the assertion in the named spec case)."`

`f0396`'s dependency (`f0208`) is already in `done/` on `main`, and every portal module `f0396` integrates with (`Plays.luau`, `PlayButtons.luau`, `CarouselView.luau`, `Main.server.luau`, `Main.client.luau`) exists in the worktree. Per `z-design` step 4 and lesson `z-design/prove-specs-pass-on-a-prototype`:
1. Build a prototype (`experiments/prototype.patch` committed in `portal/.tracker/issues/f0396/experiments/`) and run `f0396`'s 4 acceptance specs plus `portal`'s promoted acceptance specs (`f0205`, `f0206`, `f0208`) on it to prove `Overrides: none`.
2. Run `./zn promote-check f0396` with the prototype's `Logic/StartLevel`, `PickmanBests`, and `LevelPicker` in place so strict type-checking validates `acceptance/{start-level,server,client,place}.spec.luau` against the real exported types (rather than `any` from a missing `@logic/StartLevel`).
3. Run each mutant in `### Rules and mutants` (`f0396.md:195-210`) against the prototype, verify that every mutant fails on an assertion, mark `checked` as `run`, and record the results in `## Unknowns & experiments`.

Erred: z-design
Upstream: none

### F2 [high] — `acceptance/place.spec.luau`'s `boots(main, spec)` helper is vacuous when `Main` already boots other adapters and does not verify `CarouselView` boots before `LevelPicker`

In `portal/.tracker/issues/f0396/acceptance/place.spec.luau:18-23,44-49`:
```luau
local function code(src: string): string
	local s = string.gsub(src, "%-%-%[(=*)%[.-%]%1%]", "")
	s = string.gsub(s, "%-%-[^\n]*", "")
	s = string.gsub(s, '"[^"\n]*"', '""')
	return s
end
...
local function boots(main: any, spec: string): boolean
	if table.find(place.requireSpecs(main.Source), spec) == nil then
		return false
	end
	return string.find(code(main.Source), 'require%(""%)%.start%(%)') ~= nil
end
```
Because `code(main.Source)` replaces every string literal with `""`, `string.find(code(main.Source), 'require%(""%)%.start%(%)')` matches the already-present `require("./Cards").start()` in `Main.server.luau` and `require("./CarouselView").start()` in `Main.client.luau`. As a result:
1. A mutant in `Main.server.luau` or `Main.client.luau` that requires `"./PickmanBests"` or `"./LevelPicker"` without calling `.start()` on it still passes `boots(main, ...)` (so row 13's mutant in `f0396.md:209` is not killed if `require` is present without `.start()`).
2. `LevelPicker.start()` (`f0396.md:80`) calls `CarouselView.card(StartLevel.TITLE):FindFirstChild("Buttons")`, which returns `nil` if `LevelPicker.start()` runs before `CarouselView.start()`. Unlike `portal/tests/acceptance/f0206/place.spec.luau:57-102,161-184` (added for R0117 F1), `f0396/acceptance/place.spec.luau` neither uses a runtime spy to verify `PickmanBests.start()` and `LevelPicker.start()` are each called once, nor verifies that `CarouselView.start()` runs before `LevelPicker.start()`.

Replace `boots` in `acceptance/place.spec.luau` with a spy runner (as in `f0206/place.spec.luau:57-102,161-184`) that verifies `Main.server` calls `PickmanBests.start()` once and `Main.client` calls `LevelPicker.start()` once after `CarouselView.start()` and `PlayButtons.start()`.

Erred: zz-test
Upstream: none
