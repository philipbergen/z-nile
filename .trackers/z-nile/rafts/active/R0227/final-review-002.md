# Review 002: R0227 (final mode)
Inputs: f5c4ac0d5a118469bab9601ed73b29b99db7f26e (`R0227/1/f0486`, top-layer finish commit `34f2dd9d5cebcdd577c5bd0796e4c862c217cf8a`, stack merge base `b86b45f47`, `origin/main` fetched at `c104b5077`); `git diff origin/main...HEAD` (26 files) and `git diff 00c4994ab418e860dfc9863588ed3367081712ce..HEAD`; `.trackers/z-nile/rafts/active/R0227/{R0227.md,check.sh,trace.md,final-review-001.md,final-refute-001.md,harvest.md}`; `.trackers/z-nile/issues/active/f0486/{f0486.md,check.sh,guesses.md,approval.md,idea-review-001.md,idea-refute-001.md,results.txt,acceptance/*}`; `./zn capture f0486` (`8d38ed2e9adf836ae493538f5994262a148109a5`); `./zn guesses R0227`; `zz-review`, `zz-rules`, `zz-arch`, and `zz-test` skills.

No new or remaining findings. Both Round 1 findings (`F1`, `F2`) are verified fixed and closed.

## Round 1 answer verification (`final-review-001.md` / `final-refute-001.md`)
- **F1 [high] — Accepted (`fixed 34f2dd9d5`)**:
  - `zn:32,38` captures `zn_caller_cwd="$(pwd -P)"` before `exec go -C "$top/z-nile/go" run -buildvcs=false ./cmd/zn "$@"` and exports `ZN_TOP="$top" ZN_CALLER_CWD="$zn_caller_cwd"` (overwriting any inherited environment values).
  - `z-nile/go/cmd/zn/release.go:124-154` checks `_, hasPayload = d.embedded()`: standalone embedded `zn` binaries (`hasPayload == true`) derive both `topDir` and `callerCwd` solely from `cwd` (`d.cwd()` / `os.Getwd()`), ignoring inherited `ZN_TOP` and `ZN_CALLER_CWD` so running `zn release` outside a pickman checkout refuses (`exit 4`) even if `ZN_TOP` leaked into the environment; `./zn release` (`hasPayload == false`) resolves `topDir` from `ZN_TOP` and relative `opts.OutDir` against `ZN_CALLER_CWD`.
  - `z-nile/go/internal/release/publish.go:166-175` resolves non-empty `opts.OutDir` with `filepath.Abs` before `os.MkdirAll` and `filepath.Join(stageDir, assetName)`, ensuring both `znbuild.sh --out` and `verRun(ctx, binOut)` always receive an absolute path even for direct `release.Publish` callers passing `"rel-out"` or `"."`.
  - Covered by `TestPublishResolvesRelativeOutDir` (`publish_test.go:234-303`), `TestReleaseStandaloneIgnoresInheritedZNTop` (`release_test.go:105-131`), and `TestReleaseWrapperScript` (`release_test.go:133-296`, exercising `./zn release --help`, `./zn release R0010` routing to the engine, and `../zn release --dry-run --out-dir rel-out` from a subdirectory producing a non-empty `sub/rel-out/zn-darwin-arm64` + `SHA256SUMS` with nothing written under `z-nile/go/rel-out`).
- **F2 [medium] — Accepted (`fixed 34f2dd9d5`)**:
  - `z-nile/go/cmd/zn/release.go:58-72,81-116` validates `--tag`, `--repo`, and `--out-dir` in both `--flag <val>` and `--flag=<val>` forms via `setFlag`, refusing duplicate flags, empty/whitespace values, and values whose trimmed form starts with `"-"` (`exit 2` usage error before any git, build, or GitHub API call), while allowing `./-dir` for dash-prefixed relative directories.
  - Covered by 15 bad-flag cases plus the `./-dir` positive routing check in `TestReleaseCommandRoutingAndFlags` (`release_test.go:64-93`).
- **Harvest (`harvest.md`)**:
  - Both Round 1 findings are harvested in `.trackers/z-nile/rafts/active/R0227/harvest.md` with exact step attributions (`(erred zz-execute, upstream z-design)` and `(erred zz-arch)`). `./zn lessons --check`, `--uncovered R0227 f0486`, and `--unattributed R0227 f0486` all pass.

## Trace verification and substance (`trace.md`)
- `.trackers/z-nile/rafts/active/R0227/trace.md` is updated to top-layer finish commit `34f2dd9d5cebcdd577c5bd0796e4c862c217cf8a` across all 8 derived claims (`f0486:P1`, `f0486:AC1`–`f0486:AC7`) and all 12 changed source/Go-test files.
- `./zn trace R0227 --check`: `ok: R0227` (exit 0).
- Every cited design range, `check.sh` / spec case, and source line range matches `34f2dd9d5` in substance. `f0486:AC7` (`OC1`) is an Observed post-merge step on macOS arm64; its `design`, `test`, and `code` cells explicitly state in words that the cited lines are proxies for an Observed step not yet run live by a person (`zz-review/trace-cells-say-when-vacuous`). Rows `AC1`, `AC3`, `AC4`, and `AC6` cite their own `f0486/check.sh` `check "ACn: ..."` lines and name the spec cases in prose because those `it(` strings sit on the following line and contain commas (`zz-review/trace-cells-cite-their-own-proof`).

## Code mode checks (`git diff origin/main...HEAD`)
1. **Correctness**: Pass.
   - `z-nile/check.sh --affected`: `GATE PASSED (affected)` (`stylua --check`, `selene` 0 errors/0 warnings, `luau-lsp analyze` across all 6 game homes and Lune test dirs, `rojo build` for all places, `./zn skills --check`, `./zn doctor --parity`, `gofmt -l z-nile/go` empty, `go vet ./...` clean, `go test` across all 15 Go packages in `z-nile/go`, `znlive` build, and `1108 passed, 0 failed` across 146 affected spec files).
   - `./zn check f0486`: `6/6 criteria passed` (`AC1`–`AC6`, including `go-suite.spec.luau` running the new `TestPublishResolvesRelativeOutDir`, `TestReleaseStandaloneIgnoresInheritedZNTop`, `TestReleaseWrapperScript`, and `TestReleaseCommandRoutingAndFlags` cases).
   - `./zn promote-check R0227`: `promote-check OK` (`copied 6 acceptance specs`, `luau-lsp analyze` clean, `tests/meta` `2 passed, 0 failed`).
   - Checked changes on `origin/main` up to `c104b5077` (`c0457`, `c0463`, `c0493`, `f0464`): zero overlapping edits on `zn` or `z-nile/go/`, non-overlapping edits on `z-nile/skills/zz-rules/SKILL.md`, and all 6 `f0486` acceptance specs own unique `.cache/f0486-*` directories compatible with `c0493`'s `spec-isolation` gate and `c0463`'s `check.sh` static lint.
2. **Sequestration**: Pass.
   - `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/f0486/acceptance/watch.txt` (generated by `./zn finish f0486`, `zz-review/finish-watch-is-generated`). Zero `check.sh` or `*.spec.luau` files under `acceptance/` were modified, and `./zn approve f0486 --check` confirms approval `b41db206a4ffc54eda97f38853796fa989bfe37f4fb52735b2a91bfd1eab2e89` holds.
3. **Weak tests**: Pass.
   - The 6 acceptance specs in `f0486/acceptance/` plus the Go unit/integration tests in `z-nile/go/internal/release/*_test.go` and `z-nile/go/cmd/zn/*_test.go` cover both positive and negative paths across real compiled binaries, the root `./zn` bash wrapper, relative `--out-dir` (`"rel-out"`, `"."`, `"./-dir"`), leaked `ZN_TOP` isolation, malformed/duplicate/empty CLI flags, loopback HTTP compare/download flows, SHA-256 mismatch deletion, non-`behind` compare statuses, 404/500 API responses, and foreign UID refusal, with no wall-clock or unseeded-randomness assertions.
4. **Design adherence**: Pass.
   - Code matches `f0486.md` and `R0227.md`; all implementation deviations remain clearly recorded with reasons in `f0486.md:348-356`.
5. **Architecture rules**: Pass.
   - Complies with `zz-arch` rules 1–9: `--!strict` first line on all Luau files; Go uses standard library only with `CGO_ENABLED=0`, passes `gofmt -l` and `go vet ./...`, documents every exported identifier in one line, bounds every subprocess and HTTP call with explicit contexts/timeouts, starts no unowned goroutines, keeps `SHA256SUMS` on a single parser/formatter (`sums.go`), refuses ambiguous/repeated/empty flags (`setFlag`), and fails closed.
6. **Performance**: Pass.
   - `zn upgrade` and `zn release` route before `wantsFrontDoor` and `payload.ExtractNotify`; `zn upgrade` performs 2 small JSON requests (`releases/latest`, `compare`) and streams binary downloads directly through `io.MultiWriter(f, sha256.New())` only when `behind`.
7. **Judged criteria**: Pass (`none`; `f0486` defines no Judged criteria).
8. **Repository safety**: Pass.
   - No guard (`z-nile/tests/lib/fence.luau`, `z-nile/lib/fence.sh`, `z-nile/lib/git-hooks/`, `z-nile/lib/ac.sh`, `z-nile/tests/tooling/repo-fence.spec.luau`) is modified or weakened. `TestReleaseWrapperScript` and `TestPublishResolvesRelativeOutDir` run strictly inside `t.TempDir()`, strip `ZN_*`/`PICKMAN_*`/`GIT_*` from child environments, commit as `f0486-test@example.invalid`, and touch nothing in the real checkout. Verified against every item in `zz-test`'s "Caught only by review" list.
9. **Everything in the first round**: Pass (Round 2 verified Round 1's answers and diff since `00c4994ab`, plus compatibility with `origin/main` at `c104b5077`).
10. **Lessons**: Pass.
    - Checked `zz-review`, `zz-arch`, `zz-test`, and `z-design` lessons (`./zn lessons --check`: `426 lessons, 4747 harvest entries, ok`).
11a. **ruling line**: Pass.
     - No `shipped:` key or `Ruled (user, …), shipped: no: "…"` line is added in the diff; `Decided with the user (2026-11-29)` in `f0486.md:23` was committed on `origin/main` before execution.
11. **Bounded commands**: Pass.
    - Every subprocess and HTTP request in the diff carries an explicit `context.WithTimeout` (`2m`, `5m`, `15s`) or `http.Client{Timeout: 60 * time.Second}`, including `TestReleaseWrapperScript`'s `2 * time.Minute` `exec.CommandContext`.
12. **Overrides**: Pass.
    - `f0486.md:300` declares `Overrides: none`, and `git diff --name-only origin/main...HEAD -- '*/tests/acceptance/**' 'tests/acceptance/**'` is empty.
13. **Mutants**: Pass.
    - `f0486.md` carries its pre-`mutants.md` `### Rules and mutants` table (`f0486.md:315-323`); the surviving `./zn` wrapper, relative `--out-dir`, `ZN_TOP`, and flag-parsing mutants identified in Round 1 are now killed by `TestReleaseWrapperScript`, `TestPublishResolvesRelativeOutDir`, `TestReleaseStandaloneIgnoresInheritedZNTop`, and `TestReleaseCommandRoutingAndFlags`.

## Designs nobody reviewed (`f0486`, `risk: normal`, no prior `design-review-NNN.md`)
- Judged `f0486.md` against Design mode checks `0`–`12` in Round 1 and re-verified against the finished stack: captured scope (`8d38ed2e9`), user decision (`2026-11-29`), and approved `G1` (`./zn guesses R0227`: `f0486: 1 guesses, approved`) all hold, and `risk: normal` remains appropriate with no `Level:` raise needed.

## Judged criteria (final mode)
- none (`f0486` defines no Judged criteria)

Verdict: approve
