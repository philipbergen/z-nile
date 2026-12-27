# Review 001: R0541 (final mode)
Inputs: e5a4644ebcd6f22294cb8112fdfabf21af6e3184 (layer commit 5a0ed1eb510b09f721e303514aec89548dc2d5f7); `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0541/R0541.md`; `.trackers/z-nile/issues/active/f0670/{f0670.md,check.sh,decisions.md,explainer.html,idea-review-001.md,acceptance/*.go}`; `taste.md`; `z-nile/README.md` (`## Avoid / Tried & rejected`); `z-nile/settings.toml`; `trace.md` (verified with `./zn trace R0541 --check --file ...`, `ok: R0541`).

## Findings
None.

## Code checks
- **Correctness**: Reviewed the full `git diff origin/main...HEAD` (21 source/test files across `cmd/zn`, `internal/cmd/dispatch`, `internal/cmd/done`, `internal/cmd/proofcache`, `internal/host`, `internal/proofcache`, and `z-nile/tests/lib/cachepaths.luau`). `host.openWithEnv` defaults to `os.Environ()` when `env` is empty and `Init` forwards `InitOptions.Env` to `hostRepo` (and thus `cloneTracker`), `checkTrackerFolderWithEnv`, and `openTrackerWithEnv`. `proofcache.lookPathInEnv` resolves executables from `environ`'s `PATH` without falling back to the parent process `PATH`, skipping empty/relative entries, directories, and non-executable files. Verified live: `z-nile/check.sh --affected` passed (99.7s; `go test` 93.5s, all 172 packages green, `gofmt`/`go vet`/`sigguard`/`znguards`/`modtest` green), `./zn check f0670` passed (`proof-cache: hit item-check f0670 (b59fc6a5ecaa)`), and live runs of `TestF0670AC2`–`AC4`, `TestInitControlsUnderInheritedGitConfig`, `TestLookPathInEnv`, and `TestProofCacheKeyRoundTrip` all passed.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/f0670/acceptance/watch.txt`, which `./zn finish` generates automatically from the layer's changed source files (permitted by `zz-test` and `approve/plumbing.go:checkSequesteredUnchanged`). `check.sh` and `ac2`/`ac3`/`ac4` are unchanged from `origin/main`.
- **Weak tests**: `TestLookPathInEnv` exercises missing/empty/relative `PATH`, directory and non-executable entries, first executable match, missing binary, and explicit path separator. Split subtests preserve every assertion and `d0607`'s `TestInitControlsUnderInheritedGitConfig/{none,all}` control checks.
- **Design adherence**: Implementation matches `f0670.md` Design and all 21 Touched modules; no scope outcomes dropped or shrunk.
- **Architecture rules**: Standard-library-only Go, `gofmt`/`go vet`/`sigguard` clean, exported `InitOptions.Env` documented in one line, pure/edge split respected, `cachepaths.luau` updated only for the two `openWithEnv` calls in `init.go` while keeping `InitLocal`'s `Open(...)` line.
- **Performance**: Zero production hot-path overhead; `TestReleaseWrapperScript` skips 430 non-compiled `*_test.go` and `testdata/` files; uncached `go test` passes within `gobudget --budget 140s` (2m9.68s in `.cache/f0670-gobudget.txt`; 93.5s in affected gate).
- **Judged criteria**: None (`### Judged` is `none`).
- **Repository safety**: All modified and acceptance tests operate read-only against the repo or inside `t.TempDir()` / `gittest` fixtures; no guards weakened; no signal/kill calls added.
- **Everything in the first round**: Full diff, acceptance specs, and design audited in round 1.
- **Lessons**: `[gate] lessons_harvest = "suspended"` in `z-nile/settings.toml`; `./zn lessons` checked with no repeated defect; no ungrounded `one-off` or `upkeep` escapes.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` line added in the diff.
- **Bounded commands**: All experiments ran under `./zn run --time`; no unbounded background commands or bare `lune run` added.
- **Regressions and Overrides**: `Overrides: none`; no promoted acceptance specs modified or broken (`d0607`, `f0615`, `f0643`, `c0077` remain green).
- **Mutants**: `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Comprehension goldfish**: End-to-end scope and all four ACs verified against the final commit.
- **Evidence verification**: `f0670.md` Verification log, `.cache/f0670-gobudget.txt`, `results.txt`, and `trace.md` match observed command outputs and file lines.
- **Code simplification**: Minimal diff with two focused optional env seams and clean parallel subtest splits.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no listed approach used.
- **Taste**: Checked `taste.md`; Go tooling only, no purple in `explainer.html`, offline/fast tests.

## Design audit (`f0670`, `risk: normal`, no `design-review-NNN.md`)
- Audited `f0670.md` against Design mode checks 0–17: `Mutants: mutants.md` present with behavioural rules in Design; E1–E7 unknowns bounded with fallbacks; AC1–AC4 deterministic and falsifiable (`E4` stub-fixture sanity check recorded); scope narrowings backed by `idea-review-001.md` (`e051d030ef`) and dated user `Scope decision` lines (2026-12-25, 2026-12-26); Producer/Consumer/Lifecycle Matrix complete; `./zn explain f0670` passes (`contract 095b91ca... ok`) with distinct Before/After SVGs and accurate module list. No `Level:` raise warranted.

## Judged criteria (final mode)
- None (`f0670` has no Judged criteria).

Verdict: approve
