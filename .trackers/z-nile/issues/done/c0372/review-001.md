Commit: bfd9c996df559a75b964414514f6a84297d1b24b
Patch: 916d113e2265615c0f41dfc0cf17660dfd84b58d
# Review 001: c0372 (code mode)
Inputs: bfd9c996df559a75b964414514f6a84297d1b24b (finished layer `c0372: Land means implementation merge`, `HEAD` `0451f7de13f054e2bd69b5bc2a40690d9de46020`), `git diff origin/main...HEAD` (96 files, +1362/-258; merge-base `b9e698ef60`), `.trackers/z-nile/issues/active/c0372/{c0372.md,check.sh,acceptance/nomenclature_test.go,guesses.md,decisions.md,approval.md,explainer.html,harvest.md,provenance.md,results.txt}`, `.trackers/z-nile/rafts/active/R0500/{R0500.md,final-review-001.md,final-refute-001.md,final-review-002.md,handoff.md,harvest.md}`, `./zn capture c0372`, `taste.md`, `z-nile/README.md`, and promoted specs (`c0117`, `c0119`, `c0172`, `c0239`, `c0324`, `c0522`, `c0594`, `c0734`, `d0696`, `f0618`).

Acceptance audit: c0372 pass — acceptance/nomenclature_test.go: minimal single-line adaptation at line 428 (`!strings.Contains(err2, "./zn publish")` -> `!strings.Contains(err2, "zn publish")`), covered by build guess `G6` in `guesses.md` and the owner's 2026-12-26 Option A ruling in `R0500.md`; `check.sh`, `Overrides:`, and line 371 (`AGENTS.md` doc check) are untouched, and AC4 continues to verify `zn land` alias exit 0, `merged <sha> on main` stdout, and `zn publish` notice on stderr with zero exceptions to `c0734`.

### F1 [low] Six residual non-`done` "land" / `` `land` `` phrases remain in `z-raft/SKILL.md` and `zz-rules/SKILL.md`
Where: `z-nile/skills/z-raft/SKILL.md:66`, `z-nile/skills/zz-rules/SKILL.md:94,120,172,175,271`
Evidence:
1. `z-nile/skills/z-raft/SKILL.md:66` (`## Progress display`): `Stages: plan, claim and group, design each raft, coherence review, land, report.` — a rafting PR merges/publishes rather than landing (whereas `z-idea/SKILL.md:37` was updated to `challenge rounds, publish.`).
2. `z-nile/skills/zz-rules/SKILL.md:94` (`close --carry` table row): `--carry ... publishes nothing (needs no origin): the branch's pull request lands it.` — contradicts `z-nile/go/internal/cmd/closecmd/closecmd.go:145`, `z-nile/go/cmd/zn/main.go:73`, `z-nile/go/internal/cmd/stateutil/render.go:45`, and `z-nile/tests/acceptance/c0522/new-status-close.spec.luau:255`, which `c0372` updated to `merges`/`merged`.
3. `z-nile/skills/zz-rules/SKILL.md:120` (`unfold` table row): `The route back to z-design for a rafted issue, during a rafting or after it landed` — mirrors `z-nile/skills/z-raft/SKILL.md:23`, which was updated to `during a rafting or after it merged.`.
4. `z-nile/skills/zz-rules/SKILL.md:172`: `a review file lands (verdict and findings by severity)` — a review file is committed/pushed on the branch, not landed.
5. `z-nile/skills/zz-rules/SKILL.md:175` (`## Provenance` -> `**Merging.**`): `the commands that merge for you do the same: \`land\`, \`fold\`, \`recombine\`, \`new raft\`` — still names the deprecated alias `` `land` `` instead of `` `publish` ``.
6. `z-nile/skills/zz-rules/SKILL.md:271` (`**Cutover.**`): `Land such preps first, and renumber on a clash (see Conflicts).` — uses `Land` for prep PRs.
Critique: Leaving these six lines in the same skill files that define `**Land vs merge**` (`zz-rules/SKILL.md:133`) creates minor wording drift against Behavioral rule 3 (`c0372.md:54`). None of them break a command, test, or acceptance criterion, and no promoted spec pins any of these six substrings (verified via repo-wide `git grep` across `z-nile/tests/`).
Consequences: Updating these six prose lines changes no CLI behavior, frontmatter, or promoted pins; `./zn skills --check` remains unaffected because `SKILL.md` frontmatter is unchanged.
Recommendation: Optionally update those six lines to `merge`/`publish` wording (e.g., `coherence review, merge, report.`, `the branch's pull request merges it.`, `during a rafting or after it merged`, `a review file is posted` or `committed`, `` `publish` ``, `Merge such preps first`) in a cleanup commit or defer as a low clarity follow-up.
Erred: zz-execute
Upstream: zz-review

### F2 [low] Six user-facing refusal strings in `z-nile/go/internal/plumbing/` still use "land" for staged captures, preps, and rafts
Where: `z-nile/go/internal/plumbing/pack.go:43`, `z-nile/go/internal/plumbing/stage.go:247`, `z-nile/go/internal/plumbing/validate.go:41,44,68,106,141`
Evidence:
- `z-nile/go/internal/plumbing/stage.go:247`: `"%s has a %s stage open, not a %s one: land it, or zn stage drop %s"`
- `z-nile/go/internal/plumbing/pack.go:43`: `"%s: a link is never a stage's to land"`
- `z-nile/go/internal/plumbing/validate.go:41`: `"%s: git's configuration or a setting that grants authority is never a stage's to land"`
- `z-nile/go/internal/plumbing/validate.go:44`: `"%s: a link is never a stage's to land"`
- `z-nile/go/internal/plumbing/validate.go:68`: `const worktreeAdvice = "land via worktree and pull request (zn worktree prep-<slug>), so the doc-pin gates run"`
- `z-nile/go/internal/plumbing/validate.go:106`: `"%s: another item's file (%s) is never %s's prep's to land: %s"`
- `z-nile/go/internal/plumbing/validate.go:141`: `"%s: a link is never a prep's to land"`
Critique: `c0372` updated the parallel refusal wording in `z-nile/go/internal/cmd/stagegate/stagegate.go:647` (`never a raft's to publish`), but `z-nile/go/internal/plumbing/` was omitted from `c0372.md`'s Concrete edits and Touched modules, so users hitting stage-open or stage-validation errors from `zn stage` or `zn publish --capture|--prep|--raft` still see `land it` / `prep's to land` / `land via worktree and pull request`. None of these strings break `c0734` (all use bare `zn`) or fail any acceptance criterion.
Consequences: Verified via `git grep` across `z-nile/go/` and `z-nile/tests/` that no Go test or promoted acceptance spec asserts any of these six phrases; changing `land` to `publish`/`merge` there requires only `go test ./internal/plumbing ./internal/cmd/stagegate ./internal/cmd/land` (and adding `z-nile/go/internal/plumbing/` to `Touched modules` if changed in this raft).
Recommendation: Optionally update the six user-facing refusal strings in `pack.go:43`, `stage.go:247`, and `validate.go:41,44,68,106,141` from `land` to `publish`/`merge` (keeping bare `zn` for `c0734`), or defer as a low wording cleanup.
Erred: z-design
Upstream: zz-review

## Code mode check summary
- **Correctness**:
  - `ZN_PROOF_CACHE=off ./zn check c0372`: 5/5 PASS (`AC1`–`AC5`).
  - `z-nile/check.sh --affected`: `GATE PASSED (affected)` (`proof-cache: hit gate-affected (2d7b0744815b)`).
  - Uncached `go test -count=1` on all 15 touched Go packages (`cmd/zn`, `internal/cmd/{approve,closecmd,deliveryutil,dispatch,gostatus,guess,idea,land,stage,stagegate,stateutil,status,work}`, `internal/dispatch`) plus `internal/modtest`: all PASS.
  - Uncached `go test -count=1 ./internal/porttest -run 'TestPortGolden/(land|dispatch)'` and `./internal/znguards/repoguards -run 'TestCachePaths|TestRepoFence|TestArchitecture'`: all PASS.
  - `./zn run --time 60 -- node z-nile/tests/tooling/app-surfaces.node.js z-nile/app .`: `ok`.
  - `./zn explain c0372`: `ok` (`e72e317b108aaa2c5c6160f3a7d4e4cd4be1c58bd7ff711adec4f90a93f02e5c`); `./zn guesses c0372 --check`: `ok`; `./zn decision check c0372`: `c0372: ok (4 decisions)`; `./zn skills --check`: `31 skills, one link each, .agents/skills.json ok`; `./zn promote-check R0500`: `promote-check OK`.
  - Promoted checks verified: `./zn check c0324` (`ok`), `./zn check d0696` (4/4 PASS), `f0618` `ac7_hygiene_test.go` (3/3 PASS), and `./zn check c0734` (`AC1`/`AC2`/`AC4` PASS; `AC3` flags zero files touched by `c0372`/`R0500`, reporting only 13 pre-existing `./zn` literals on `origin/main` in `readycheck.go:34`, `hooks/{hooks,plan}.go`, `rebalance.go`, `restack.go`).
  - Audited `commands.go`, `wave_b3.go`, `land.go` (`RunAlias` normalizes `env` before writing stderr and delegates to `Run` so `gitx.StartSession` runs identically), `boundcmd`, `wrapper`, `guardutil`, `hook`, `watchmap`, and `goaffected`: no command-name switch or special case on `"land"` was missed for `"publish"`.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `M .trackers/z-nile/issues/active/c0372/acceptance/nomenclature_test.go` (audited above as `pass`, covered by build guess `G6` and owner ruling Option A) and `A .trackers/z-nile/issues/active/c0372/acceptance/watch.txt` (generated by `./zn finish`). `check.sh` and `Overrides:` are unchanged.
- **Weak tests**: `commands_test.go`, `wave_b3_test.go`, `wave_ported_test.go`, `gostatus_test.go`, `land_test.go` (`TestRunAliasNormalizesEnvAndDelegates` tests both `nil` `Stderr` and delegation), `staged_test.go`, `fanout_test.go`, `porttest` goldens, and `acceptance/nomenclature_test.go` are deterministic and cover positive, refusal, alias delegation, and byte-for-byte golden parity.
- **Design adherence**: Matches `c0372.md` and the owner's 2026-12-26 Option A ruling; build-time deviations (`D1`–`D4`, `G4`–`G6`) are recorded and approved (`approval.md` matches `e72e317b108aaa2c5c6160f3a7d4e4cd4be1c58bd7ff711adec4f90a93f02e5c`). Residual wording items are noted in F1 and F2 as `low`.
- **Architecture rules (`zz-arch`)**: Standard library Go only, `gofmt`/`go vet` clean, `RunAlias` has a one-line doc comment (`land.go:106`), `commands.go` sorted, `cachepaths.luau` synced (`TestCachePaths` PASS). No guard condition or fail-closed refusal weakened.
- **Performance**: Zero additional git processes, network calls, or file reads (`RunAlias` writes one static line to stderr and delegates in-process).
- **Repository safety**: No guard files (`fence.luau`, `fence.sh`, `ac.sh`, `fencerules.luau`, `sigguard`, `proc`) modified; `broker.go`, `brokerland.go`, `gitguard.go`, and `stagegate.go` alter error messages only. All fixtures use throwaway dirs under `.cache` / `t.TempDir()` with `@example.invalid` identities.
- **Lessons & harvest**: Checked `./zn lessons`; `c0372/harvest.md` and `R0500/harvest.md` cover prior design and final review findings (`lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`).
- **Ruling line / Bounded commands / Regressions & Overrides / Mutants**: No unauthorized ruling lines added (`R0500.md` carries the owner's 2026-12-26 Option A ruling); no unbounded commands introduced; every modified promoted spec under `z-nile/tests/acceptance/` is listed on `c0372.md`'s `Overrides:` line and all 10 `porttest`/`c0594` golden pairs verified byte-for-byte identical via `cmp`; mutants suspended per `origin/main:z-nile/settings.toml`.
- **Comprehension goldfish / Evidence verification / Code simplification / Avoid list / Taste**: Full `./zn capture c0372` scope verified end to end; `results.txt` and Verification log match observed test results; thin `land.RunAlias` delegation avoids code duplication; `z-nile/README.md` Avoid list and `taste.md` (Go tooling, offline/fast, no invented scope, zero purple in `explainer.html`) satisfied.

## Judged criteria
- none (`c0372.md` lists `none` under `### Judged`)

Verdict: approve
