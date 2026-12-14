# Review 003: c0557 (design mode)
Inputs: worktree `HEAD` `14be3ff9fd8d6f6737fc8ca64a8be24124d518b6` (`origin/main` fetched at `75e20d280`, capture `4e8e509d35a7eba9f7b037eebc5c7bf343a69ec1`); uncommitted round-2 revision in `.trackers/z-nile/issues/c0557/{c0557.md,check.sh,design-review-001.md,design-refute-001.md,design-review-002.md,design-refute-002.md,guesses.md,harvest.md,acceptance/{game-decouple,testlib-modules,helpers-decoupled,meta-decoupled,overrides-pinned,docs-and-non-goals}.spec.luau}`. Verified with `./zn check-design c0557`, `./zn lessons --check`, `./zn lessons --uncovered c0557`, `./zn lessons --unattributed c0557`, `./zn guesses c0557 --check`, `./zn check c0557`, `./zn promote-check c0557`, `stylua --check`, `selene --quiet`, and bounded `ids.rewritePaths` compaction simulation.

Round 3 checks the answers to `design-review-002.md` in `design-refute-002.md`:
- **Round 2 F1 (`bound-every-probe.spec.luau` `extractSpan` + `agentsSpan` normalization, upfront `IS_SEQUESTERED` `baseSha` anchor checks, and `toBe(2)`/`toBe(0)` design contract)**: The `meta-decoupled.spec.luau` and `c0557.md` (`Design §4`) fixes are real and verified: `extractSpan` normalizes `startMarker` and `endMarker` via `pin.normalise(...)` with indented `"\n\tend"` in `agentsSpan`, all 38 `IS_SEQUESTERED` merge-base anchor assertions (3 in `meta-decoupled.spec.luau`, 35 in `overrides-pinned.spec.luau`) execute and pass live during `./zn check c0557` before hitting the expected pre-implementation red assertions, `c0557.md:164-165` names `t.expect(bare.code).toBe(2)`, `t.expect(has(bare.stderr, "./zn run --time")).toBe(true)`, `t.expect(wrapped.code).toBe(0)`, and `"zz-review/bound-every-probe\t"`, `docs-and-non-goals.spec.luau:31-32` rightly checks literal `"c0557"` and `"c0524"` in `z-nile/go-migration.md` (which compaction does not ID-rewrite), and `harvest.md` covers `design-review-002 F1` cleanly. **However**, the round-2 consequence edit removing `renamed.id` from `acceptance/overrides-pinned.spec.luau` and `acceptance/helpers-decoupled.spec.luau` kept the split-path `accPath` helpers (`"{home}/tests/" .. "acceptance/{id}/{file}"`) and split `ownPrefix`, introducing a compaction-survival defect (`F1` below).

### F1 [medium] Round-2 removal of `renamed.id` in `acceptance/overrides-pinned.spec.luau` and `acceptance/helpers-decoupled.spec.luau` kept split `accPath` / `ownPrefix` builders, hiding real promoted-spec folders from `./zn compact` path rewriting
Where: `.trackers/z-nile/issues/c0557/acceptance/overrides-pinned.spec.luau:37-39,48-86,96,247`, `.trackers/z-nile/issues/c0557/acceptance/helpers-decoupled.spec.luau:93-95,149-155`, `z-nile/engine/compact.luau:116-122,141-143`, `z-nile/engine/ids.luau:125-155`
Evidence:
1. To avoid the pre-compaction `.trackers/compaction.txt` collision (`renamed.id("c0041") -> "c0005"`), round 2's revision removed `renamed.id` from `overrides-pinned.spec.luau` and `helpers-decoupled.spec.luau`, leaving:
   - `overrides-pinned.spec.luau:37-39`:
     ```luau
     local function accPath(home: string, id: string, file: string): string
     	return `{home}/tests/` .. `acceptance/{id}/{file}`
     end
     ```
     called across all 29 `PROMOTED_REWIRE` entries (lines 50–85) and `GO_STATUS_SPEC = accPath("z-nile", "c0447", "go-status.spec.luau")` (line 96), plus line 247:
     ```luau
     local ownPrefix = "z-nile/tests/" .. "acceptance/c0557/"
     ```
   - `helpers-decoupled.spec.luau:93-95,149-155`:
     ```luau
     local function accPath(id: string, file: string): string
     	return `z-nile/tests/` .. `acceptance/{id}/{file}`
     end
     ```
     called for `c0049`, `c0184` (`docs`, `homes`), `c0185` (`graph`, `library`, `place`), and `c0246` (`paths`).
2. When `./zn compact` (or Go's `idutil.Apply` / `idutil.RewritePaths`) runs on the repository, `compact.apply` (`z-nile/engine/compact.luau:116-122`) moves every `<home>/tests/acceptance/<old>` directory whose number shifts — on today's tracker tree: `c0170 -> c0149`, `f0205 -> f0182`, `f0208 -> f0185`, `c0184 -> c0162`, `c0185 -> c0163`, `c0246 -> c0212`, `c0447 -> c0334`, and `c0557 -> c0442` — and runs `ids.rewritePaths(text, map, homes)` (`z-nile/engine/ids.luau:125-155`) on every tracked `.luau` file.
3. `ids.rewritePaths` matches only static source occurrences of `tests/acceptance/([fdcR]%d%d%d%d)%f[^%w]` (at token start or preceded by `<home>/`). Because `accPath` both splits `"tests/" .. "acceptance/"` and passes `id` as a separate string argument, `ids.rewritePaths` rewrites **zero** paths in either file (`ids.rewritePaths(text, map, homes) == text`). Immediately after `./zn compact`, promoted `overrides-pinned.spec.luau:185` fails with `missing overridden promoted spec pickman/tests/acceptance/c0170/layout.spec.luau` and promoted `helpers-decoupled.spec.luau:161` throws `NotFound` reading `z-nile/tests/acceptance/c0184/docs.spec.luau`.
Critique: As `zz-test/split-paths-still-need-renamed-id` (`c0153` note) states, two-part `"tests/" .. "acceptance/"` splitting exists solely to stop `./zn compact` from rewriting synthetic test data (`zz-test/SKILL.md:50`), whereas `renamed.id` is only for pre-compaction IDs: *"for today's ids, write the full `tests/acceptance/<id>/…` path (a compaction rewrites those in every tracked text file)"*. Note also the tempting half-fix: merely changing `accPath`'s body to `` `{home}/tests/acceptance/{id}/{file}` `` still fails compaction, because `ids.rewritePaths` scans static source text (`{id}` does not match `[fdcR]%d%d%d%d`, and `"c0170"` / `"c0184"` at `accPath(...)` call sites is not preceded by `tests/acceptance/`).
Consequences:
1. Removing `accPath` from both `overrides-pinned.spec.luau` and `helpers-decoupled.spec.luau` and writing each real promoted-spec path (and `ownPrefix = "z-nile/tests/acceptance/c0557/"`) as one full literal string `"<home>/tests/acceptance/<id>/<file>.spec.luau"` causes `ids.rewritePaths` (and Go's `idutil.RewritePaths`, `c0554.md:108`) to rewrite every moved folder automatically (`pickman`, `portal`, and `z-nile` are all registered homes in `z-nile/projects.toml`), while keeping today's post-compaction IDs (`c0041`, etc.) exact before compaction.
2. Keeping `accDirs` (`"pickman/tests/" .. "acceptance"`, etc., which carry no `<id>`) unchanged avoids any `repo-fence.spec.luau`, `c0049/spec-isolation.spec.luau`, or `c0524` `FORBIDDEN_PATTERNS` hit (same convention as `z-nile/tests/acceptance/c0447/{go-parity,overrides}.spec.luau`).
Recommendation:
1. In `.trackers/z-nile/issues/c0557/acceptance/overrides-pinned.spec.luau`, delete `accPath` and write all 29 `PROMOTED_REWIRE` paths, `GO_STATUS_SPEC = "z-nile/tests/acceptance/c0447/go-status.spec.luau"`, and `ownPrefix = "z-nile/tests/acceptance/c0557/"` as single unsplit literal `"<home>/tests/acceptance/<id>/..."` strings.
2. In `.trackers/z-nile/issues/c0557/acceptance/helpers-decoupled.spec.luau`, delete `accPath` and write all 7 promoted spec paths (`"z-nile/tests/acceptance/c0049/spec-isolation.spec.luau"`, `"z-nile/tests/acceptance/c0184/docs.spec.luau"`, `"z-nile/tests/acceptance/c0184/homes.spec.luau"`, `"z-nile/tests/acceptance/c0185/graph.spec.luau"`, `"z-nile/tests/acceptance/c0185/library.spec.luau"`, `"z-nile/tests/acceptance/c0185/place.spec.luau"`, `"z-nile/tests/acceptance/c0246/paths.spec.luau"`) as single unsplit literal strings.
3. Re-run `stylua --check`, `selene --quiet`, `./zn check c0557`, and `./zn promote-check c0557`.
Lesson: zz-test/split-paths-still-need-renamed-id
Erred: zz-test
Upstream: z-design

Verdict: changes
