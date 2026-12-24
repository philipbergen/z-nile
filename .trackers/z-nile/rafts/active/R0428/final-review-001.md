# Review 001: R0428 (final mode)
Inputs: commit `cec7718c80663004a679bec5bfd1d8382c180fcb` (HEAD `cdc6a41531`, `git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0428/R0428.md`, `.trackers/z-nile/issues/active/c0314/c0314.md`, `.trackers/z-nile/issues/active/c0314/check.sh`, `.trackers/z-nile/issues/active/c0314/acceptance/openlist_test.go`, `taste.md`, `z-nile/settings.toml`, and `trace.md`.

### F1 [high] Missing explainer page blocks `./zn explain c0314` and `./zn approve c0314`
Where: `.trackers/z-nile/issues/active/c0314/explainer.html` (absent)
Evidence: Running `./zn explain c0314` fails with:
`- .trackers/z-nile/issues/active/c0314/explainer.html: has no explainer page; copy z-nile/templates/explainer.html there and explain contract f3ec3ab0bf99f505af6ecff5401dd470393687a112d9f344a75ea1f8105e33d0`
Running `./zn approve --check c0314` fails with exit 1:
`c0314 has no approval; approving first needs the issue's explainer page (./zn explain c0314).`
Critique: `c0314` is `risk: normal` with no `design-review-NNN.md`, so final mode applies Design mode's checks including item 13 (explainer page). Although `c0314` was originally prepared before `f0339` landed at `a8f2dbb628` and later re-prepped at `0ddf6b1526` to update `openlist_test.go` for `f0339`, `c0314`'s own `explainer.html` was not added. Because `c0314` has no `approval.md`, the owner cannot run `./zn approve c0314` to land `R0428` without it. A tempted author might skip adding the page or try to approve around it, leaving the raft blocked at `awaiting-approval`.
Consequences: Adding `.trackers/z-nile/issues/active/c0314/explainer.html` does not modify any sequestered file (`check.sh` or `acceptance/**`) and does not change `c0314`'s contract hash (`f3ec3ab0bf99f505af6ecff5401dd470393687a112d9f344a75ea1f8105e33d0`, since `query.BuildContract` does not hash `explainer.html`). However, committing a file under `.trackers/z-nile/issues/active/c0314/` after `trace.md` may make `trace.md` stale unless `c0314` is re-finished and `trace.md`'s `Commit:` is repointed (check `./zn trace R0428 --check` after committing). The page must also follow `taste.md` (philip-bergen.com palette, zero purple).
Recommendation: Create `.trackers/z-nile/issues/active/c0314/explainer.html` from `z-nile/templates/explainer.html` explaining contract `f3ec3ab0bf99f505af6ecff5401dd470393687a112d9f344a75ea1f8105e33d0` in plain words with distinct Before/After inline SVG diagrams, every touched module from `c0314.md` listed, and pros/cons for the key choices (no purple); verify `./zn explain c0314` exits 0, and re-finish `c0314` / repoint `trace.md` if `./zn trace R0428 --check` reports staleness.
Erred: z-design
Upstream: none

## Code mode checks
- **Correctness**: Pass. `trackerfmt.matchRefuteLine` (`z-nile/go/internal/trackerfmt/rounds.go:194`) accepts optional `[ \t]*\[[A-Za-z]+\]` before `:` while `ParseFindings` / `Unresponded` continue to read severity exclusively from review headings. `deliveryutil.IsDesignRoundFile` and `deliveryutil.DesignOpenFiles` (`z-nile/go/internal/cmd/deliveryutil/readycheck.go:613-620`) reuse `rcOpenProblem`. `approve/place.go:353` fetches design round files in `revTree.folderOf`. `approve.approvable` (`z-nile/go/internal/cmd/approve/approve.go:479`) requires `openGap` at compile time, fails closed when `nil`, runs `openGap` before `stateutil.OpenWaiting(doc)`, and all 5 call sites (`approve.go:448`, `plumbing.go:280`, `plumbing.go:394`, `batch.go:816`, `batch.go:1243`) are wired; `batch.go:521` routes through `readyToApproveWith`. Verified independently: `gofmt -l .`, `go vet ./...`, `go run ./cmd/sigguard .`, all 9 touched Go packages (`trackerfmt`, `query`, `stateutil`, `deliveryutil`, `approve`, `status`, `stagegate`, `completion`, `modtest`), `./zn check c0314` (proof-cache hit `b7114f495fb6`), and `go test -count=1 -v ../../.trackers/z-nile/issues/active/c0314/acceptance/openlist_test.go` (9/9 subtests PASS in 8.89s).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/c0314/acceptance/watch.txt`, which `./zn finish` generates automatically (`z-nile/go/internal/cmd/finish/finish.go:241`). Neither `check.sh` nor `acceptance/openlist_test.go` was modified.
- **Weak tests**: Pass. `openlist_test.go` exercises the compiled `zn` binary end-to-end across all 4 approval paths (with both refusals and positive controls) and 5 AC2 subtests (positive, downgrade tag, unruled refutation, missing consequences, malformed/prefix collision). Unit tests in `rounds_test.go`, `approve_test.go`, and `completion_test.go` cover nil/error/ordering/fallback and parser edge cases with no wall-clock or randomness dependence.
- **Design adherence**: Pass. Implementation matches all 6 behavioural rules in `c0314.md` with no unrecorded deviations.
- **Architecture rules**: Pass (`zz-arch`). Pure logic in `trackerfmt`, `deliveryutil`, and `approvable`; filesystem and git reads remain at the edge; no new dependency edges; fails closed on nil `openGap` and errors.
- **Performance**: Pass. O(refute length) regex match (unchanged complexity), constant per-issue reads on disk, zero extra git processes on plumbing/batch paths.
- **Repository safety**: Pass. `openlist_test.go` isolates fixtures in `t.TempDir()` with `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `@example.invalid`, stripped `ZN_*`/`GIT_*` env vars, and bare local origins; `check.sh` sources `z-nile/lib/fence.sh` and uses `pickman_signal_jail`; `sigguard` passes.
- **Lessons**: Pass. Searched `./zn lessons`; no lesson defect repeated. `lessons_harvest = "suspended"` in `z-nile/settings.toml`.
- **A ruling line in the diff**: Pass. None added.
- **Bounded commands**: Pass. No unbounded commands in the diff; E1 ran under `./zn run --time 120 --`; `check.sh` bounds `go test` with `-timeout 300s`.
- **Regressions and Overrides**: Pass. `Overrides: none`, and no promoted spec was modified or broken.
- **Mutants**: Pass (skipped per `origin/main:z-nile/settings.toml` `[gate] mutants = "suspended"`).
- **Comprehension goldfish**: Pass. Full capture Problem and Solution are satisfied.
- **Evidence verification**: Pass. Verification log commands match independently observed runs; `./zn trace R0428 --check` passes (`ok: R0428`). Note that AC4 and AC5 in `trace.md` are vacuous rows derived from `### Judged: None.` and `### Observed: None.` and are explicitly marked vacuous.
- **Code simplification**: Pass. Minimal 6-file production diff with zero speculative abstractions.
- **Avoid list**: Pass. No binding `## Avoid / Tried & rejected` entry violated.
- **Taste**: Pass. Aligns with `taste.md` (Go tooling, fast offline commands, check.sh + green gate).

## Design mode checks (c0314, no `design-review-NNN.md`)
- Scope fidelity against `./zn capture c0314`, Behavioural rules + `Mutants: mutants.md`, Unknowns & experiments (E1/E2), Producer/Consumer/Lifecycle Matrix, Regression guard (`Overrides: none`), Architecture, and Over-pinning checks all pass.
- Design mode item 13 (Explainer page) fails: see **F1 [high]** above. `c0314`'s risk level (`normal`) is appropriate; no `Level:` raise is needed.

## Judged criteria (final mode)
- None (`c0314` has no Judged criteria; AC4 and AC5 in `trace.md` are vacuous rows derived from `### Judged: None.` and `### Observed: None.`).

Verdict: changes
