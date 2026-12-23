# Review 001: R0439 (final mode)
Inputs: commit 10ed5f4acf3140b81b5c6d4457164eef375ac3db (HEAD 717e184744), git diff origin/main...HEAD, .trackers/z-nile/rafts/active/R0439/R0439.md, .trackers/z-nile/rafts/active/R0439/check.sh, .trackers/z-nile/issues/active/f0601/f0601.md, .trackers/z-nile/issues/active/f0601/check.sh, .trackers/z-nile/issues/active/f0601/acceptance/pdi_test.go, .trackers/z-nile/issues/active/f0601/guesses.md, taste.md

### F1 [high] `pdi check` fails on every newly created uncommitted PDI and hides nested untracked files
Where: z-nile/go/internal/cmd/pdi/pdi.go:468-471, z-nile/go/internal/cmd/pdi/pdi.go:479-493, z-nile/go/internal/pdi/pdi.go:505-511
Evidence: `runCheck` runs `git status --porcelain` without `-uall` (`--untracked-files=all`). When following `z-nile/skills/z-pdi/SKILL.md` steps 1–5 (`pdi new` -> `pdi report` -> `pdi check`, before `git add`), git collapses untracked directories to a trailing-slash line (`?? .trackers/z-nile/pdis/` when `pdis/` is new, or `?? .trackers/z-nile/pdis/P0001/` when `pdis/` already exists). `parsePorcelainPaths` passes that trailing-slash path to `pdi.ValidateDiff`, which splits on `/` and rejects the trailing empty segment (`seg == ""`) as `contains invalid path component` (and `.trackers/z-nile/pdis/` is also outside `.trackers/z-nile/pdis/P0001/`). Without `-uall`, an untracked protected config file (e.g. `.trackers/z-nile/pdis/P0001/.models.toml`) or sibling file inside an untracked directory is also not expanded and checked individually. `TestAC4_CheckWriteIsolationAndSchema` missed this because it ran `git add` and `git commit` before invoking `pdi check`.
Critique: This breaks the documented `z-pdi` workflow whenever `pdi check` runs on an uncommitted PDI and leaves untracked files inside new directories uninspected. The author will be tempted to only strip trailing slashes in `parsePorcelainPaths` or `ValidateDiff`, which would still fail on `?? .trackers/z-nile/pdis/` and still fail to inspect individual files inside untracked directories.
Consequences: Passing `-uall` (and `-c core.quotepath=false` or `-z` NUL-delimited parsing) enumerates every untracked file individually without trailing slashes or C-escaped quotes. If a repo has an untracked directory with many files outside the PDI folder, every offending file is reported; `ValidateDiff` deduplicates and sorts them cleanly.
Recommendation: In `z-nile/go/internal/cmd/pdi/pdi.go` (`runCheck`), invoke `git -c core.quotepath=false status --porcelain -uall` (or `status --porcelain -z -uall` with NUL-delimited parsing) so every untracked file is enumerated individually. Add integration tests in `z-nile/go/internal/cmd/pdi/pdi_test.go` proving: (1) `pdi new` -> `pdi report` -> `pdi check` before `git add` passes when `<root>/pdis/` does not yet exist on `origin/main`, and (2) an untracked protected config file (`.trackers/z-nile/pdis/P0001/.models.toml`) or an untracked file inside a new directory outside `P0001/` is rejected naming the exact file path.
Erred: zz-execute
Upstream: z-design

### F2 [medium] `pdi check` fails open on committed changes when `origin/main` is absent and `--base` is omitted
Where: z-nile/go/internal/cmd/pdi/pdi.go:453-467
Evidence: When `--base` is omitted, `runCheck` checks `guardutil.SHAOf(..., "refs/remotes/origin/main")`; when that ref does not exist, `baseRef` stays `""`, the entire `git diff --name-only --no-renames <base>...HEAD` check is skipped, and `pdi check P0001` exits 0 (`pdi check P0001: ok`) even when committed changes on `HEAD` edited files outside `<root>/pdis/P0001/`.
Critique: Violates `zz-arch` rule 7 ("Guards fail closed"). In a local-only, shallow, or detached repo lacking `origin/main`, a write-isolation guard must refuse rather than silently skip branch-diff verification. The author will be tempted to fall back to `HEAD~1`, which misses earlier commits on a multi-commit branch.
Consequences: Failing closed requires callers without `origin/main` to supply `--base <ref>`. Both `acceptance/pdi_test.go` and `internal/cmd/pdi/pdi_test.go` seed `origin/main`, so existing tests remain green.
Recommendation: When `--base` is empty and `refs/remotes/origin/main` does not resolve, return a `stateutil.CLIFail` error naming the missing `origin/main` ref and instructing the caller to pass `--base <ref>`. Add a test in `z-nile/go/internal/cmd/pdi/pdi_test.go` verifying `pdi check` fails closed when `origin/main` is absent and `--base` is omitted.
Erred: zz-arch
Upstream: z-design

### F3 [medium] `locateEntry` and `runList` do not verify frontmatter `id` and `project` match the folder path
Where: z-nile/go/internal/cmd/pdi/pdi.go:165-190, z-nile/go/internal/cmd/pdi/pdi.go:274-309
Evidence: `locateEntry` and `runList` parse `<root>/pdis/<id>/<id>.md` with `pdi.ParseDoc` but never check that `parsed.ID == id` or `parsed.Project == projectNameForRoot(reg, root)`. If `.trackers/z-nile/pdis/P0001/P0001.md` contains `id: P0099` and `project: pickman`, `pdi check P0001` exits 0 (`pdi check P0001: ok`), `pdi list` prints `P0001` under `z-nile`, and `pdi promote P0001` creates the issue under `z-nile` while preserving `id: P0099` and `project: pickman` in frontmatter.
Critique: AC4 requires `pdi check` to reject invalid frontmatter schema and `zz-arch` rule 6 requires parsers to refuse ambiguity. Checking this only inside `runCheck` would leave `list`, `show`, `report`, `promote`, and `close` operating on contradictory metadata.
Consequences: Enforcing the match in a shared helper called by both `locateEntry` and `runList` rejects path/frontmatter mismatches uniformly across all subcommands with a message naming the document path and mismatched field.
Recommendation: Verify `parsed.ID == id` and `parsed.Project == projectNameForRoot(reg, root)` in both `locateEntry` and `runList` (via a shared helper), returning a `stateutil.CLIFailf` naming the file, field, expected value, and actual value. Add tests in `z-nile/go/internal/cmd/pdi/pdi_test.go` verifying `pdi check` and `pdi list` reject mismatched frontmatter `id` and `project`.
Erred: zz-execute
Upstream: z-design

### F4 [medium] Missing `explainer.html` for `f0601` (`./zn explain f0601` fails)
Where: .trackers/z-nile/issues/active/f0601/explainer.html
Evidence: `f0601` has `risk: normal` and no passing `design-review-NNN.md`, so final review applies Design mode checks (including check 13, explainer page). Running `./zn explain f0601` exits 1 with `- .trackers/z-nile/issues/active/f0601/explainer.html: has no explainer page; copy z-nile/templates/explainer.html there and explain contract eaf2e420ea2be4b2279adbca0460922bcacd4d194105e07e3fcf17e1d0003ec3`. Because `f0601` has `guesses.md` (`G1`), `./zn approve f0601` also requires a valid `explainer.html`.
Critique: Without `explainer.html`, Design mode check 13 is unmet and human approval (`./zn approve f0601`) will be blocked. The author will be tempted to skip adding it since `f0601` is already active.
Consequences: Adding `.trackers/z-nile/issues/active/f0601/explainer.html` on the layer branch with the contract hash from `./zn explain f0601` unblocks `./zn approve f0601` and satisfies check 13 without requiring a risk-level raise or redesign.
Recommendation: Copy `z-nile/templates/explainer.html` to `.trackers/z-nile/issues/active/f0601/explainer.html`, fill all `zn-fill` sections accurately (plain-English summary, distinct Before/After inline SVG diagrams, every touched module, and pros/cons), set `meta name="zn-contract"` to the hash printed by `./zn explain f0601`, and verify `./zn explain f0601` exits 0.
Erred: z-design
Upstream: none

## Checks summary (final mode)
- **Correctness**: `ZN_PROOF_CACHE=off ./zn check f0601` passed (`6/6 criteria passed`), uncached `go test -count=1 ./internal/pdi ./internal/cmd/pdi ./cmd/zn ./internal/cmd/gostatus ./internal/modtest` passed, and `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`). Code audit found F1 (`pdi check` on uncommitted PDIs), F2 (fail-open when `origin/main` missing), and F3 (frontmatter `id`/`project` mismatch).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` shows only `A .trackers/z-nile/issues/active/f0601/acceptance/watch.txt` (generated by `./zn finish`); `check.sh` and `acceptance/pdi_test.go` are unchanged. Pass.
- **Weak tests**: `TestAC4_CheckWriteIsolationAndSchema` commits before running `pdi check` (covered by F1); `internal/cmd/pdi/pdi_test.go` lacks tests for uncommitted `pdi check`, missing `origin/main` fail-closed, and frontmatter `id`/`project` mismatch (covered by F1–F3).
- **Design adherence**: Matches `f0601.md` Design; deviations (`commands_test.go` / `gostatus_test.go` count 93->94, `wave_ported_test.go` `wantBeat`, `live-cli.watch.txt`, suspended mutants) are documented in `## Verification log`.
- **Architecture rules**: `internal/pdi` is pure Go stdlib-only (`fmt`, `path`, `regexp`, `slices`, `sort`, `strconv`, `strings`), all exported identifiers have one-line doc comments, `gofmt` and `go vet` are clean, and all tests call `t.Parallel()`. Rule 7 (guards fail closed) and rule 6 (refuse ambiguity) flagged in F2 and F3.
- **Performance**: O(roots + PDIs) local reads, offline-only, no per-tick allocations or network calls. Pass.
- **Repository safety**: All tests use `t.TempDir()`, `@example.invalid`, `PICKMAN_PUBLISH=0`, `ZN_LIVE=off`, and `pickman_signal_jail`; no writes to the real repository, no signal/kill calls, no guard weakening. Pass.
- **Lessons**: `./zn lessons pdi` returned `(none)`. Pass.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added in the diff. Pass.
- **Bounded commands**: No unbounded probes or background jobs introduced. Pass.
- **Overrides**: `Overrides: none`; no promoted acceptance specs were modified. Pass.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`, so `mutants.md` is skipped. Pass.
- **Avoid list & Taste**: Checked `z-nile/README.md` Avoid list and `taste.md` (pure Go tooling, offline/fast, no UI); no violations. Pass.
- **Design mode audit (unreviewed `risk: normal` ticket)**: Scope matches `./zn capture f0601`, Producer/Consumer/Lifecycle Matrix is complete, no risk-level raise (`Level: risky`) is warranted; missing `explainer.html` flagged in F4.

## Judged criteria (final mode)
none

Verdict: changes
