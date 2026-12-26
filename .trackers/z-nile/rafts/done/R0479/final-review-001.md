# Review 001: R0479 (final mode)
Inputs: commit 998b565aa4d7bc5db5a0e898f3c089e2925cf672 (HEAD 82b44532d6), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0479/R0479.md`, `.trackers/z-nile/issues/active/f0725/f0725.md`, `.trackers/z-nile/issues/active/f0725/check.sh`, `.trackers/z-nile/issues/active/f0725/acceptance/{artifact_test.go,fixture_test.go}`, `.trackers/z-nile/issues/active/f0725/explainer.html`, `taste.md`, `z-nile/README.md`, `trace.md`

### F1 [low] `AppendSpendTSV` validates only the header line and does not reject malformed prior data rows
Where: `z-nile/go/internal/dream/artifact.go:196-209`
Evidence: `AppendSpendTSV` checks only `firstLine != DreamSpendHeader` before appending `FormatSpendRow(m)`. If an existing `z-nile/dream/spend.tsv` on `refs/heads/dream-log` has the valid 14-column header on line 1 but a truncated or corrupted data row on line 2 (for example 3 tab-separated columns), `AppendSpendTSV` succeeds and appends a valid row after the corrupt row instead of refusing.
Critique: While this matches `f0725.md`'s `AppendSpendTSV` bullet ("validates the first line equals `DreamSpendHeader`"), `ParseSpendTSV` already exists in the same file as the single strict reader for `z-nile/dream/spend.tsv`. Validating only the header allows a partially corrupted spend ledger to silently grow until a reader runs `ParseSpendTSV`.
Consequences: Calling `if _, err := ParseSpendTSV(existing); err != nil { return "", err }` in `AppendSpendTSV` (when `existing != ""`) costs O(rows) in memory on a small nightly TSV and requires no schema change or new flags; existing valid ledgers still append unchanged.
Recommendation: In `AppendSpendTSV`, validate non-empty `existing` through `ParseSpendTSV(existing)` before appending, and add a unit test case in `z-nile/go/internal/dream/artifact_test.go` confirming a valid header with a malformed body row is refused naming `z-nile/dream/spend.tsv`.
Erred: none
Upstream: none

### F2 [low] `dreamLogCheckedOutWorktree` treats `git worktree list --porcelain` failure as unchecked-out
Where: `z-nile/go/internal/cmd/dream/artifact.go:14-28`
Evidence: When `r.git("worktree", "list", "--porcelain")` returns `code != 0`, `dreamLogCheckedOutWorktree()` returns `""`, so `commitArtifact` proceeds to update `refs/heads/dream-log` instead of failing closed.
Critique: Per `zz-arch` rule 7 ("Guards fail closed"), a guard that prevents corrupting a checked-out worktree should return an error when it cannot inspect the worktree list rather than assuming no worktree has the branch checked out. In practice `git worktree list` only fails on a broken repo where subsequent git plumbing would also fail, so this is low severity.
Consequences: Changing the signature to `dreamLogCheckedOutWorktree() (string, error)` lets `commitArtifact` return an explicit error naming `refs/heads/dream-log` if `git worktree list` exits non-zero; no caller outside `commitArtifact` is affected.
Recommendation: Return `(string, error)` from `dreamLogCheckedOutWorktree` and propagate a non-zero exit code from `git worktree list --porcelain` as an error in `commitArtifact`.
Erred: none
Upstream: none

## Code mode checks
- **Correctness**: Verified `internal/dream/artifact.go` (`RedactTasteCandidates`, bounded LCS `DiffLines` with 2-row DP and 4096×4096 multiset fallback, `FormatSpendRow`, `AppendSpendTSV`, `ParseSpendTSV`), `internal/cmd/dream/artifact.go` (`commitArtifact`, CAS `git update-ref`, non-force best-effort `pushDreamLog`), and `internal/cmd/dream/dream.go` (`wallStart`, audit metric capture even on failure/timeout with `Pricing: nil`, redacted vs local report split). Ran `./zn check f0725` (cache hit, exit 0), ran the 7 Go acceptance tests directly without cache (`TestF0725AC1`–`AC7` all PASS in 78.7s), ran `go test -count=1 ./internal/dream ./internal/cmd/dream ./internal/modtest` (all PASS), ran `go run ./cmd/sigguard .` (exit 0), and ran `z-nile/check.sh --affected` (`stylua`, `selene`, `zn skills --check`, `zn doctor --parity`, `gofmt`, `go vet`, `internal/dream`, `internal/cmd/dream`, `internal/modtest`, `internal/znguards/repoguards`, and `cmd/zn` all PASS; `cmd/znlive` and `internal/livecmd` failed with `exit status 3` / daemon unavailable under this outer sandbox, unrelated to the diff).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' ... '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/f0725/acceptance/watch.txt`, which is the `./zn finish`-generated watch file (`zz-review/finish-watch-is-generated`) listing the 6 changed source files. No edits to `check.sh` or `acceptance/*.go`.
- **Weak tests**: Strong positive and negative coverage across `internal/dream/artifact_test.go`, `internal/cmd/dream/artifact_test.go`, and `acceptance/artifact_test.go` (orphan root, same-day rerun exact LCS diff, 14-column schema with no `energy`, model cost vs absent cost, canary transcript redaction vs verbatim rework, checked-out worktree refusal, malformed `spend.tsv`, push failure warning/exit 0, audit failure metric capture). No wall-clock or randomness flakiness.
- **Design adherence**: Matches `f0725.md` Design and all four 2026-12-21 owner decisions. Both deviations (`z-nile/tests/tooling/live-cli.watch.txt` and `z-nile/tests/lib/cachepaths.luau`) are explicitly recorded in `Verification log` with clear guard reasons.
- **Architecture rules**: Pure stdlib-only core in `internal/dream/artifact.go`, thin git-plumbing adapter in `internal/cmd/dream/artifact.go`, one reader (`ParseSpendTSV`), all exported identifiers documented in one line, `gofmt -l` empty, `go vet` clean.
- **Performance**: O(1) git plumbing calls per dream run; `DiffLines` trims shared prefix/suffix and bounds DP memory/time with a 4096×4096 multiset fallback.
- **Repository safety**: Checked against `zz-test` "Caught only by review". All unit and acceptance tests isolate into `t.TempDir()` / `.cache` TMPDIR, use `@example.invalid`, isolated `HOME`, fake `claude` stubs, and make no writes to the real repo. No signal/kill calls in diff (`sigguard` clean).
- **Everything in the first round**: Full diff and design audited.
- **Lessons**: Searched `./zn lessons dream` and `./zn lessons sequestration`; `zz-review/finish-watch-is-generated` applied to `acceptance/watch.txt`. No repeated lesson defects.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added in the diff.
- **Bounded commands**: No unbounded commands in the diff; `pushDreamLog` uses a 30s `context.WithTimeout`; E3 ran through `./zn run --time 60`.
- **Regressions and Overrides**: `Overrides:` names `z-nile/tests/acceptance/f0533/{report_test,evalcases_test,docs_test}.go`, narrowed by prerequisite chore `c0735` (in `depends_on` and landed in `done/`).
- **Mutants**: Skipped per `origin/main:z-nile/settings.toml` (`[gate] mutants = "suspended"`).
- **Comprehension goldfish / Evidence verification / Code simplification**: All requirements from `f0725.md` and `R0479` hold end to end; `Verification log` claims match observed runs; implementation is concise with no unnecessary abstraction.
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no violations.
- **Unreviewed design check (`f0725`, `risk: normal`, no `design-review-NNN.md`)**: Audited against Design mode checks 0–17. Scope matches `./zn capture f0725` with explicit 2026-12-21 owner `Scope decision` (Q1 drop `energy`) and `Decided with the user` lines (Q2–Q4); `explainer.html` passes `./zn explain f0725`; Producer/Consumer/Lifecycle Matrix is complete; E3 records the stub-fixture sanity check; `risk: normal` is appropriate (no `Level:` raise needed).
- **Trace**: Verified `trace.md` with `./zn trace R0479 --check --file ...` (`ok: R0479`).

## Judged criteria (final mode)
none

Verdict: approve
