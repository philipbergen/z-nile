# Review 002: R0344 (final mode)
Inputs: `8d7ebe7d2910d3eb36c5c6f58c23c5e913f4c83e` (`R0344/1/f0690`, top layer finished at `78615868eb1ceacce20a43049df17633ce793187`); `git diff 3a7de5f81b894cfeea56afdb4ca1cdb6daa2cc32..HEAD` and `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0344/{R0344.md,check.sh,trace.md,final-review-001.md,final-refute-001.md,harvest.md,spend.md}`; `.trackers/z-nile/issues/active/f0690/f0690.md`; `z-nile/go/internal/cmd/approve/{plumbing.go,approve_test.go,place.go}` and `z-nile/go/internal/cmd/query/guesses.go`.

## Round 2 verification (checking round 1 answers)
- **F1 (`final-review-001.md` / `final-refute-001.md`) — accepted and closed**:
  - Verified the fix in `z-nile/go/internal/cmd/approve/plumbing.go:174-178`: `approveOriginLayer` now validates `files[query.GuessesFile]` via `query.ParseGuesses(rawGuesses)` when present, returning `stateutil.CLIFailf("%s: %s/%s: %s", id, f.dir, query.GuessesFile, err)` immediately before `query.BuildContract`, `query.HashContract`, and the idempotency check (`plumbing.go:210`). This matches `query.CollectContract` (`z-nile/go/internal/cmd/query/guesses.go:188-193`) exactly, fails closed on malformed or empty `guesses.md` even if an existing approval row matches the corrupt file, and leaves `origin/main` backlog approvals and `walk --queue` untouched.
  - Verified the new test in `z-nile/go/internal/cmd/approve/approve_test.go:920-984`: `TestOriginLayerMalformedGuessesRefused` runs `t.Parallel()` across the outer test and all 3 subtests (`malformed line refused`, `empty file refused`, `valid file accepted`), uses isolated `newSite(t)` temp fixtures with `@example.invalid` identity and cleared agent markers, asserts both non-zero exit with parse-error message and unchanged `origin.git` `refs/heads/R0001/1/c0001` tip on refusal, and verifies tip advancement on a valid `guesses.md`.
  - No other production files changed between round 1 (`3a7de5f81b894cfeea56afdb4ca1cdb6daa2cc32`) and round 2 (`8d7ebe7d2910d3eb36c5c6f58c23c5e913f4c83e`).

## Trace and code mode checks
- **Trace (`trace.md`)**: Updated to `Commit: 78615868eb1ceacce20a43049df17633ce793187` with accurate shifted line citations (`plumbing.go:174`, `plumbing.go:296`, `approve_test.go:920`); `./zn trace R0344 --check` → `ok: R0344` (exit 0).
- **Prior design review**: `f0690` (`risk: risky`) has a passing `design-review-002.md`; no `Level:` raise applies.
- **Correctness**: Ran `./zn sync --fetch` (synced to `207560013`), `go test -count=1 -v -run TestOriginLayerMalformedGuessesRefused ./internal/cmd/approve` (3/3 PASS), `go test -count=1 ./internal/modtest` (PASS), `gofmt -l internal/cmd/approve/plumbing.go internal/cmd/approve/approve_test.go` (clean), `go vet ./...` (clean), `go run ./cmd/sigguard .` (clean), `ZN_PROOF_CACHE=off ./zn check f0690` (6/6 criteria passed in 2m20s), `z-nile/check.sh --affected` (`GATE PASSED (affected)` in 394.5s, including full Go affected suite and 17/17 Luau fence/architecture/cache-paths/scanning-loops assertions), `./zn stack R0344` (`1 R0344/1/f0690 f0690 finished 8d7ebe7d2910`), and `./zn approve f0690 --check` (approved `5dd8e54c1f25...`).
- **Sequestration**: Unchanged from round 1 (`M .trackers/z-nile/issues/active/f0690/acceptance/distributed_test.go` — the 3 owner-waived test-only lines verified in round 1 — and `A .trackers/z-nile/issues/active/f0690/acceptance/watch.txt`; both `check.sh` files unmodified).
- **Weak tests / Design adherence / Architecture rules / Performance / Repository safety / Bounded commands / Regressions & Overrides / Comprehension goldfish / Evidence verification / Code simplification**: All clean on the round 2 delta; no regressions, repository-safety issues, ruling lines, or unnecessary indirection introduced.
- **Lessons / Mutants**: `./zn lessons approve guesses plumbing review` → `(none)`. `harvest.md` records `final-review-001 F1` accurately (`lessons_harvest = "suspended"` and `mutants = "suspended"` in `origin/main:z-nile/settings.toml`).

## Judged criteria (final mode)
none

Verdict: approve
