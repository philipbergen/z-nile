# Review 001: R0412 (final mode)
Inputs: 3f63ea1e8a (stack top eb6b39fbcf), `.trackers/z-nile/rafts/active/R0412/R0412.md`, `.trackers/z-nile/issues/active/d0538/d0538.md`, `.trackers/z-nile/issues/active/d0538/check.sh`, `.trackers/z-nile/issues/active/d0538/acceptance/promote_cleanup_test.go`, `git diff origin/main...HEAD`

No findings.

## Checks reviewed

### Design audit (d0538, `risk: normal`, no prior `design-review-NNN.md`)
- **Scope fidelity**: Matches `./zn capture d0538` (`c34c077cee`); both interrupted `withPromotedCopies` cleanup and `./zn commit` refusal of leftover promoted copies are designed and checked.
- **Rules & mutants**: `d0538.md` declares `Mutants: mutants.md` and specifies behavioral rules R1–R7 as concrete sentences (`origin/main:z-nile/settings.toml` has `[gate] mutants = "suspended"`).
- **Unknowns & experiments**: E1 (bounded stub-fixture sanity check under `pickman_signal_jail`), E2 (red reproduction on `main`), and E3 (`sigguard` allowance for `cmd.Process.Signal`) are recorded.
- **Producer / Consumer / Lifecycle Matrix**: All four lines answered concretely and accurately.
- **Over-pinning & stub-fixture check**: `acceptance/promote_cleanup_test.go` has one black-box test per checked criterion (AC1–AC3) pinning structural outcomes, with edge-case unit tests in `promotecheck_test.go` and `commit_test.go`.
- **Risk level**: `risk: normal` is appropriate; no escalation needed.

### Code mode checks
- **Correctness**: Verified by reading `z-nile/go/internal/cmd/check/promotecheck.go`, `z-nile/go/internal/cmd/commit/commit.go`, and their tests, and by running `ZN_PROOF_CACHE=off ./zn check d0538` (`4/4 criteria passed`) and `z-nile/check.sh --affected` (`GATE PASSED (affected)` including `cmd/zn`, `internal/cmd/check`, `internal/cmd/commit`, `internal/cmd/sync`, `internal/modtest`, `internal/porttest`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths shows only `A .trackers/z-nile/issues/active/d0538/acceptance/watch.txt` (written by `./zn finish`). `check.sh` and `acceptance/promote_cleanup_test.go` are untouched.
- **Weak tests**: Acceptance and unit tests cover positive and negative cases, signal cancellation (`SIGINT`, `SIGHUP`, `SIGTERM`), mid-loop I/O error cleanup, pre-existing tracked directory and regular file preservation, rename/copy/quoted paths, wrong project home, `done` issue allowance, deletion allowance, and fail-closed `tracker.Find` errors. All unit tests call `t.Parallel()`.
- **Design adherence**: Implementation matches `d0538.md` with no unrecorded deviations.
- **Architecture rules**: Go standard library only, `gofmt -l` empty, `go vet ./...` clean, owned signal watcher goroutine with `stopSig`/`sigDone` exit, pure porcelain parsing helpers, fail-closed `tracker.Find`, and actionable refusal naming offending directories.
- **Performance**: Removes per-item `git ls-files` subprocess in `withPromotedCopies` cleanup; `rejectLeftoverPromotedCopies` scans already-fetched porcelain output with zero tracker lookups on clean commits and cached `tracker.Find` per distinct matched ID.
- **Repository safety**: All tests use `t.TempDir()`, `@example.invalid`, and isolated environments; `check.sh` runs under `pickman_signal_jail`; `sigguard` passes; no guard weakened and no writes outside `.cache`/temp fixtures.
- **Everything in the first round**: Full stack diff and trace (`./zn trace R0412 --check` -> `ok: R0412`) reviewed.
- **Lessons**: `./zn lessons promote-check commit signal` returned `(none)`; no repeated lessons (`lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`).
- **Ruling line in diff**: None added.
- **Bounded commands**: No unbounded commands introduced; E1 ran under `./zn run --time 60`.
- **Regressions and Overrides**: `Overrides: none`; no promoted specs modified.
- **Mutants**: Skipped per `origin/main:z-nile/settings.toml` (`[gate] mutants = "suspended"`).
- **Comprehension goldfish**: End-to-end ask (interrupted cleanup + commit guard) satisfied without dropping earlier invariants.
- **Evidence verification**: `Verification log` claims confirmed directly by uncached `./zn check d0538` (`4/4 criteria passed`) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`).
- **Code simplification**: Minimal, focused changes across the 4 touched files with no dead code or unnecessary indirection.
- **Avoid list**: Checked `z-nile/README.md` `## Avoid / Tried & rejected`; no conflicts.
- **Taste**: Checked `taste.md`; tooling stays in Go and offline/fast.

## Judged criteria (final mode)
none

Verdict: approve
