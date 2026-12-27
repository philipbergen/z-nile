# Review 001: R0514 (final mode)
Inputs: e8de256e391f2fe6d1c92a9f7b25a04a683e5c53 (top layer; trace skeleton 14df2bd7df), git diff origin/main...HEAD, .trackers/z-nile/rafts/active/R0514/R0514.md, .trackers/z-nile/issues/active/f0750/{f0750.md,check.sh,guesses.md,decisions.md,approval.md,explainer.html,acceptance/tributary_describe_test.go}, taste.md, z-nile/README.md

Acceptance audit: f0750 pass — acceptance/tributary_describe_test.go adds only a bounded 15s post-assertion waitForDetachQuiet teardown helper at the end of TestF0750AC4 and TestF0750AC5 to prevent a t.TempDir() RemoveAll race with detached refresh cleanup, covered by build guess G3 with all AC invariants, check.sh, and Overrides: none intact.

### F1 [high] `--tributary <name>` without `--project` fails in multi-project repositories
Where: z-nile/go/internal/cmd/tributarydesc/collect.go:53-55, z-nile/go/internal/cmd/tributarydesc/tributarydesc.go:193-214
Evidence: Running `./zn tributary-describe --tributary alpha` without `--project` from a multi-project repository root (such as `pickman` with `z-nile`/`pickman`/arcade projects, or the two-project `demo`+`other` fixture where `demo` defines `alpha` and `other` defines `gamma`) iterates all registered projects (`tributarydesc.go:173,194`). On the first project whose `tributaries.toml` does not define `alpha`, `collectProject` returns `tributary "alpha" is not defined in <root>/tributaries.toml` (`collect.go:54`), causing `RunWithOptions` to exit `1` even though `demo` defines `alpha` and `tributarydesc.go:211-214` already has the aggregate not-found check (`if f.tributary != "" && len(inputs) == 0`).
Critique: AC2 and Usage (`[--project <name>] [--tributary <name>]`) make `--project` and `--tributary` independent optional flags, and this repository itself has multiple projects. Simply removing the error from `collectProject` would lose the specific `<root>/tributaries.toml` filename when a single project IS targeted via `--project` (or `ZN_PROJECT` / cwd scoping).
Consequences: Returning `nil, true, nil` from `collectProject` when `!scoped && onlyTrib != "" && len(selected) == 0` preserves the exact `<root>/tributaries.toml` refusal whenever the run is scoped to a single project, allows unscoped `--tributary <name>` to return all matching projects in `projects.toml` order, and lets `tributarydesc.go:211-214` fail closed naming `tributaries.toml` when no project defines it.
Recommendation: Pass `scoped` (or check `explicit || scoped`) into `collectProject` for the `onlyTrib != "" && len(selected) == 0` branch: return the project-specific error when scoped to one project, and `nil, true, nil` when scanning multiple projects so `tributarydesc.go:211-214` handles a global miss. Add unit tests in `z-nile/go/internal/cmd/tributarydesc/tributarydesc_test.go` covering `--tributary alpha` without `--project` in a two-project fixture (`demo` + `other`) succeeding with only `demo/alpha`, and `--tributary missing` without `--project` exiting `1`.
Erred: zz-execute
Upstream: z-design

### F2 [medium] Empty `tributaries.toml` silently exits 0 instead of failing closed when `--project` targeted
Where: z-nile/go/internal/cmd/tributarydesc/collect.go:35-43
Evidence: `query.ParseTributaries("")` returns `([]Tributary{}, nil)` and `query.CheckTributaries(nil)` returns `[]string{}`. When `.trackers/demo/tributaries.toml` exists with zero `[[tributary]]` entries and the caller runs `./zn tributary-describe --project demo`, `collectProject` returns `([], false, nil)` and `RunWithOptions` exits `0` with empty stdout (or `[]` under `--json`).
Critique: Behavioral rule R5 in `f0750.md:105` requires: `Malformed, empty (when targeted), or missing (when --project scoped) tributaries.toml fails closed naming the file`. Failing unconditionally on empty `tributaries.toml` would break unscoped all-project runs if an unrelated project has a placeholder empty file.
Consequences: Checking `len(defined) == 0` after `CheckTributaries` and returning an error naming `tribRel` when `explicit` is true (and `nil, true, nil` otherwise) enforces R5 on targeted runs without breaking multi-project scans.
Recommendation: In `z-nile/go/internal/cmd/tributarydesc/collect.go`, after `query.CheckTributaries(defined)`, if `len(defined) == 0`, return `fmt.Errorf("%s defines no tributaries", tribRel)` when `explicit` is true and `nil, true, nil` otherwise. Add a unit test in `z-nile/go/internal/cmd/tributarydesc/tributarydesc_test.go` verifying `--project demo` with an empty `tributaries.toml` exits `1` and names `tributaries.toml`.
Erred: zz-execute
Upstream: z-design

### F3 [medium] `zn done` triggers detached refresh against the ephemeral raft worktree instead of the pulled main checkout
Where: z-nile/go/internal/cmd/done/done.go:1471-1499, z-nile/go/internal/cmd/tributarydesc/refresh.go:116-123
Evidence: When `zn done <R-id>` runs from a raft worktree under `.worktree/<R-id>` (the standard execution path), `afterLanding` fast-forwards `mainRoot` via `deliveryutil.PullMain` (`done.go:1471-1482`) and then calls `tributarydesc.TriggerAsync(ctx, e, ...)` (`done.go:1499`) with `e.RepoRoot` still pointing at `.worktree/<R-id>`. `TriggerAsync` passes `--repo <e.RepoRoot>` to the detached refresh (`refresh.go:122`). When the caller or dispatcher removes `.worktree/<R-id>` right after `zn done` returns, the detached `tributary-describe` process fails reading the removed worktree path.
Critique: `TestF0750AC5` switches branches directly in the main repo (`repo == mainRoot`), so it does not catch the worktree-removal race. Changing `TriggerAsync` globally to always pass `mainRoot` would break `land.go` (whose `landed()` resets the capture worktree without pulling `mainRoot`) and `rebalance-tributaries --apply` (which writes only into the current worktree).
Consequences: Updating `afterLanding` in `done.go` to pass `refreshEnv` with `RepoRoot = mainRoot` when `!moved && mainRoot != ""` (after `PullMain` succeeds) targets the updated, persistent main checkout for `zn done` while preserving worktree reads for `land.go` and `rebalance.go`.
Recommendation: In `z-nile/go/internal/cmd/done/done.go` `afterLanding`, keep `refreshEnv := e`; when `!moved` and `PullMain` succeeds with empty `words`, set `refreshEnv.RepoRoot = mainRoot`, and pass `refreshEnv` to `tributarydesc.TriggerAsync`. Add a unit test verifying `done` refreshes against `mainRoot` when invoked from a linked worktree.
Erred: zz-execute
Upstream: z-design

### F4 [low] Dead no-op loop in `targetFromDoc`
Where: z-nile/go/internal/cmd/tributarydesc/refresh.go:157-162
Evidence: `targetFromDoc` executes `for _, mid := range frontmatter.IDList(fields["issues"]) { if mid == "" { continue }; _ = mid }`, parsing frontmatter IDs and discarding every value.
Critique: Dead code left over after raft-member resolution moved into `TargetsForItem` and `TargetsForRaft` (`code-simplify`).
Consequences: none
Recommendation: Remove lines 157-162 in `z-nile/go/internal/cmd/tributarydesc/refresh.go`.
Erred: zz-execute
Upstream: none

## Code and design checks
- **Correctness**: Ran `z-nile/check.sh --affected` (passed, 138.7s, all affected Go packages including `internal/tributarydesc`, `internal/cmd/tributarydesc`, `internal/cmd/land`, `internal/cmd/done`, `internal/cmd/rebalance`, `cmd/zn`, `internal/cmd/gostatus`, `internal/modtest`, `internal/znguards/repoguards`, `gofmt`, `go vet`, `skills --check`, `doctor --parity`) and `ZN_PROOF_CACHE=off ./zn check f0750` (AC1–AC6 pass). Found F1, F2, F3 in edge-case code inspection.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` shows `M .trackers/z-nile/issues/active/f0750/acceptance/tributary_describe_test.go` (audited above: `pass`, covered by build guess `G3`) and `A .trackers/z-nile/issues/active/f0750/acceptance/watch.txt` (generated by `./zn finish`). `check.sh` is untouched.
- **Weak tests**: Unit and acceptance tests cover cache hit/miss/invalidation, `--force`, claim-stamp stability, corrupt cache recovery, symlink refusal, failure preserving cache, `land`/`rebalance`/`done` hooks, and registration; gaps for unscoped `--tributary`, empty `tributaries.toml`, and linked-worktree `done` are captured in F1–F3.
- **Design adherence**: Matches `f0750.md` except F1, F2, F3; local build adjustments in `Verification log` (`WalkLayersAt` + `aliasFromLayers`, nil guard on `RefreshTributaries`, `G3` teardown wait) are documented and sound.
- **Design audit (no prior `design-review-NNN.md`)**: Scope matches `./zn capture f0750` with approved `G1`/`G2` guesses (`approval.md` signed by Phil Bergen); `explainer.html` matched the approved contract `849a322dda7f` prior to build guess `G3`; Producer/Consumer/Lifecycle Matrix is complete; `risk: normal` is appropriate (no `Level:` raise needed).
- **Architecture rules**: Pure core `internal/tributarydesc` has zero I/O or `internal/cmd` imports; stdlib-only Go; all exported identifiers documented; reuses `projects.Load`, `query.ParseTributaries`, `query.CheckTributaries`, `trackerfmt`, `guardutil`, `modelstep.Drive`, `fsx.ReplaceFile`; all tests call `t.Parallel()`.
- **Performance**: Cache hits are local `O(items)` with zero network/LLM calls; prompts capped at 48 KiB on UTF-8 boundaries; auto-refresh is detached non-blocking.
- **Repository safety**: `check.sh` and acceptance tests operate strictly in `t.TempDir()` / `.cache/f0750-*` fixtures with `@example.invalid` commits and `pickman_signal_jail`; `cachepaths.luau` entries are legitimate allowlist lines; no signal/kill calls outside `proc` (`sigguard` clean).
- **Bounded commands**: Foreground generation bounded by 120s context timeout; detached refresh runs via `zn run --time 180 -- ...`.
- **Overrides / Regressions**: `Overrides: none`; no promoted acceptance specs modified.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Ruling line / Avoid list / Taste / Lessons**: No `shipped:` ruling lines added; no `z-nile/README.md` Avoid entry violated; complies with `taste.md` (native Go, offline/fast cache hits, no scope creep); `./zn lessons` returned no matching lessons; `code-simplify` noted in F4.

## Judged criteria (final mode)
- none (f0750 declares no Judged criteria)

Verdict: changes
