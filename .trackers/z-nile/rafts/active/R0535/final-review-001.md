# Review 001: R0535 (final mode)
Inputs: b86559d8bbfca10feab5c96cfda266da6b0e1a4b (layer commit 31fd49d1923151a0c41e22df23c7354a732e3a87); .trackers/z-nile/rafts/active/R0535/R0535.md, .trackers/z-nile/issues/active/d0799/d0799.md, .trackers/z-nile/issues/active/d0799/check.sh, .trackers/z-nile/issues/active/d0799/acceptance/spend_writers_test.go, .trackers/z-nile/issues/active/d0799/explainer.html, git diff origin/main...HEAD

### F1 [low] Unused dangling-member R0030 fixture left in two unit tests
Where: z-nile/go/internal/cmd/spendutil/spendutil_test.go:390 and z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go:588
Evidence: Both `TestSpendWritersRaftPrepAndErrors` and `TestReviewNoteForDelegatesToSpendutil` seed `.trackers/z-nile/rafts/R0030/R0030.md` (`issues: [c9999]`) in `repo` and never read it there; both tests then build a separate `badRepo` with malformed `c0030.md` frontmatter to trigger the `tr.Members` error.
Critique: Dead fixture setup left over from discovering that `tr.Members` ignores dangling member IDs adds minor clutter and can mislead readers about which fixture exercises the error path.
Consequences: none
Recommendation: Delete the unused `R0030` seed line from `repo` in both tests when next touching them (non-blocking).
Erred: none
Upstream: none

## Code checks (final mode)
- **Correctness**: pass. `spendutil.SpendWriters` (`z-nile/go/internal/cmd/spendutil/reviewrec.go:24`) now reads `tr.Members(item.ID)` when `item.Kind == store.KindRaft && (phase == "build" || phase == "prep")`; `deliveryutil.ReviewNoteFor` (`z-nile/go/internal/cmd/deliveryutil/recording.go:1166-1168`) delegates to `spendutil.ReviewRecNoteFor`; `model.authorsOf` (`z-nile/go/internal/cmd/model/model.go:202-211`) removes its duplicate `writerPhase` map and delegates to `spendutil.WriterPhase` and `spendutil.SpendWriters` with byte-identical stderr refusal wording. Independently verified `z-nile/check.sh --affected` (`GATE PASSED (affected)`) and `ZN_PROOF_CACHE=off ./zn check d0799` (`4/4 criteria passed`).
- **Sequestration**: pass. `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths lists only `A .trackers/z-nile/issues/active/d0799/acceptance/watch.txt`, which is the `./zn finish`-generated watch file permitted under `zz-review/finish-watch-is-generated` and matches the 6 changed Go files in commit `31fd49d192`. No `check.sh` or `acceptance/spend_writers_test.go` edits.
- **Weak tests**: pass (with F1 [low] dead fixture note). Acceptance tests exercise real `zn model raft-review` and `zn spend --phase design-review` subprocesses in isolated git fixtures plus AST verification of delegation; unit tests run `t.Parallel()` and cover happy paths, deduplication, empty rafts, missing rows, non-matching models, unknown activities, and `tr.Members` error propagation.
- **Design adherence**: pass. Implementation matches Rules R1–R5, all 6 touched modules, and all 4 checked ACs; `d0799.md` Verification log accurately records execution and `mutants.md` suspension.
- **Architecture rules**: pass (`zz-arch`). Standard-library-only Go, `gofmt` and `go vet` clean, `cmd/sigguard` and `internal/modtest` pass, pure/edge split preserved (`SpendWriters` as single edge reader, `Matched`/`ReviewRecNote` pure).
- **Performance**: pass. Zero extra calls for issues or raft `build`; raft `prep` performs local member `RowsForItem` reads (`fetch = false`), matching raft `build` and `autospend.go`.
- **Repository safety**: pass. No guard files modified; `check.sh` runs under `source "$FENCE"` and `pickman_signal_jail`; all tests use `t.TempDir()`, `@example.invalid` git identity, and `GIT_CONFIG_NOSYSTEM=1`.
- **Everything in the first round**: pass. Full diff, acceptance spec, `check.sh`, `d0799.md`, `explainer.html`, and `trace.md` (`./zn trace R0535 --check` -> `ok: R0535`) audited in round 1.
- **Lessons**: pass. Checked `./zn lessons`; applied `zz-review/finish-watch-is-generated`. `reworks: f0617` is recorded in `d0799.md`; `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Ruling line**: pass. None added in diff.
- **Bounded commands**: pass. No unbounded commands or background processes introduced; prep experiment E2 ran via `./zn run --time 60`.
- **Overrides**: pass. `Overrides: none` in `d0799.md`; no promoted acceptance specs edited or broken.
- **Mutants**: pass. `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Comprehension goldfish / Evidence verification / Code simplification**: pass (F1 [low] for unused `R0030` seed line in two unit tests; all claims independently verified).
- **Avoid list**: pass. Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no conflict.
- **Taste**: pass. Checked `taste.md`; Go tooling, offline fast execution, and zero purple in `explainer.html`.
- **Unreviewed design audit (`d0799`, `risk: normal`)**: pass. Capture (`a5e5d27942`) scope preserved verbatim with full defect checklist, P/C/L matrix, E1–E3 experiments (including stub-fixture check E2), and `./zn explain d0799` passing (`ok`). `risk: normal` is appropriate; no `Level:` raise needed.

## Judged criteria (final mode)
- None (d0799 has `### Judged: none`).

Verdict: approve
