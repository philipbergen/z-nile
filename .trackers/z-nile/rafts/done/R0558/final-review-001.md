# Review 001: R0558 (final mode)
Inputs: commit 70ceab503a (build commit be6b11c357, base origin/main bf2cc6a0b1), git diff origin/main...HEAD, .trackers/z-nile/rafts/active/R0558/R0558.md, .trackers/z-nile/issues/active/d0814/{d0814.md,decisions.md,check.sh,explainer.html,acceptance/batch_explainer_test.go,idea-review-001.md,idea-refute-001.md,approval.md}, z-nile/go/internal/cmd/approve/{batch.go,batch_test.go,apply.go,digest.go,page.go,plumbing.go,approve.go}, taste.md, z-nile/README.md

### F1 [high] `commitOriginLayerBatch` TOCTOU re-check fails open on read/build errors and overwrites concurrent `approval.md`/`provenance.md` rows when `origin/<layer>` advances
Where: z-nile/go/internal/cmd/approve/batch.go:1726-1750
Evidence: In `commitOriginLayerBatch`, when `confirm` is true and `origin/<layerName>` advances from `initialBaseSHA` to `reSHA` while an explainer page is open (`batch.go:1728`), lines 1732-1739 guard `r.refFiles(reSHA, id)` and `query.BuildContract(...)` with `if ... ferr == nil` and `if ... perr == nil` without `else` branches. If `ferr != nil` (e.g., ticket files moved/deleted on `reSHA`) or `perr != nil` (e.g., `check.sh` removed or doc unbuildable), the error is swallowed and `wr` is appended to `kept` and committed onto `reSHA`. Additionally, line 1744 advances `baseSHA = reSHA` without refreshing `wr.approvalText` and `wr.provText` from `reSHA`; line 1827 then commits the `initialBaseSHA`-rendered files on top of `Parent: reSHA`, silently overwriting any `approval.md` or `provenance.md` rows added in `reSHA` (unlike `attempt > 1` at `batch.go:1803-1823`, which re-reads both files from `baseSHA`). Neither `batch_test.go` nor `acceptance/batch_explainer_test.go` tests `origin/<layer>` TOCTOU drift or non-contract layer advance.
Critique: Swallowing `ferr`/`perr` violates `zz-arch` rules 2 ("errors returned and never swallowed") and 7 ("Guards fail closed"), and committing unrefreshed `approvalText`/`provText` over a moved `reSHA` causes silent data loss on concurrent layer updates. The author will be tempted to add `else { errs[id] = ...; continue }` only to the two `if` checks.
Consequences: Only failing closed on `ferr`/`perr` still leaves the stale `approvalText`/`provText` overwrite bug whenever `origin/<layer>` advances with a non-contract commit while the explainer is open, and duplicating the refresh logic from `attempt > 1` (`batch.go:1778-1825`) creates two diverging copies of the same re-check and regeneration code.
Recommendation: Extract a shared refresh helper called by both the `if confirm` TOCTOU check (when `reSHA != initialBaseSHA`) and the `attempt > 1` retry path. Fail closed on `r.refFiles`, `query.BuildContract`, `ParseApproval`, `nextApproval`, `r.text`, and `RecordProvenance` errors, verify `reHash == initialHashes[id]` and `checkSequesteredUnchanged`, and regenerate `wr.approvalText` and `wr.provText` from `reSHA`. Add unit tests in `z-nile/go/internal/cmd/approve/batch_test.go` covering both `origin/<layer>` TOCTOU contract drift (refused) and non-contract layer advance (approved while preserving concurrent rows on `reSHA`).
Erred: zz-execute
Upstream: z-design

### F2 [medium] `origin/main` and `origin/<layer>` defer explainer validation to Phase 2, violating Behavioral Rule R1 and printing `accSummary` for invalid layer tickets
Where: z-nile/go/internal/cmd/approve/batch.go:421-452, z-nile/go/internal/cmd/approve/batch.go:1148-1151, z-nile/go/internal/cmd/approve/batch.go:1656-1660
Evidence: Behavioral rule R1 (`d0814.md:65`) states: "Direct multi-ID `zn approve <id1> <id2> ...` validates every candidate ticket's `explainer.html` before opening any browser or prompting `[y/N]`." `prepareWorktreeBatch` (`batch.go:708-724`) validates `explainer.html` in Phase 1 before any browser opens, but `prepareMainItem` (`batch.go:1148`) and `prepareOriginLayerBatch` (`batch.go:1656`) only read `html, hasPage` and defer `explainer.Check` to `confirmExplainerHTML` inside the Phase 2 loop (`batch.go:428`, `batch.go:448`). For `zn approve <valid-id> <invalid-main-or-layer-id>`, `<valid-id>` opens its browser and prompts `[y/N]` before `<invalid-id>`'s explainer is validated; and for an invalid `origin/<layer>` ticket, `batch.go:445-447` prints `entry.write.accSummary` before `confirmExplainerHTML` refuses it.
Critique: Deferring validation breaks R1 across `origin/main` and `origin/<layer>` destinations and prints misleading acceptance summaries for layer tickets whose explainer page is missing or invalid. The author will be tempted to call `explainer.Check` unconditionally inside `prepareMainItem` and `prepareOriginLayerBatch`.
Consequences: Unconditional validation in Phase 1 would break `batchPreconfirmed` (`digest --apply` and raft checkpoints, where tickets may have no `explainer.html`, pinned by `TestD0814AC4` Part C). Phase 1 validation must be gated on `confirm`, matching `prepareWorktreeBatch`.
Recommendation: Pass `confirm bool` into `prepareMainItem` and `prepareOriginLayerBatch`, and when `confirm` is true validate `explainer.MissingProblem` / `explainer.Check(html, page, hash, touched)` in Phase 1 (emitting problem warnings and recording `errs[id]`) before Phase 2 starts. Add a unit test in `z-nile/go/internal/cmd/approve/batch_test.go` verifying an invalid `origin/main` or `origin/<layer>` explainer fails in Phase 1 before Phase 2 prompts or prints `accSummary`.
Erred: zz-execute
Upstream: z-design

### F3 [medium] `d0814.md` corrects merged work (`f0709`) without setting `reworks: f0709` in frontmatter
Where: .trackers/z-nile/issues/active/d0814/d0814.md:8, .trackers/z-nile/issues/active/d0814/d0814.md:45-46
Evidence: `d0814.md:45` states "This reworks `f0709` (`R0364`, commit `39405d6955`)" and `d0814.md:46` traces the defect to `39405d6955` (`f0709: Batch approve parallel`), yet frontmatter line 8 leaves `reworks:` blank.
Critique: `zz-review` (Design mode item 10 / Final mode item 8) requires setting `reworks:` whenever an issue corrects merged work so `./zn metrics` tracks rework accurately.
Consequences: Setting `reworks: f0709` in YAML frontmatter does not affect `contractHeads`, so `approval.md`'s contract hash stays unchanged and no re-approval is needed.
Recommendation: Set `reworks: f0709` in `.trackers/z-nile/issues/active/d0814/d0814.md` frontmatter and confirm `./zn approve --check d0814` stays green.
Erred: z-design
Upstream: z-idea

### F4 [low] Unreachable `promPrefix` scan over `publish.Snapshot.Paths` in `mainContractHashFromSnap`
Where: z-nile/go/internal/cmd/approve/batch.go:1224-1248
Evidence: `mainContractHashFromSnap` scans `snap.Paths` for `strings.CutPrefix(p, promPrefix)` (`it.promotedDir`, i.e., `tests/acceptance/<id>/`). However, `publish.Commit` (`z-nile/go/internal/publish/publish.go:390-414`) populates `snap.Paths` and `onOrigin` exclusively from tracker roots (`.trackers/*/`) and `CounterFile`, never from `tests/acceptance/`.
Critique: The `promPrefix` branch is dead code against `publish.Snapshot`; if a reopened backlog issue ever had promoted specs, `rePromoted` would be empty here while `prepareMainItem` included them, causing a false-positive TOCTOU refusal.
Consequences: None for ordinary backlog issues (which have no promoted specs); simplifying or reading promoted specs from `r` at `snap.Base` when `it.promotedDir != ""` removes the dead branch and makes behavior explicit.
Recommendation: Either remove the unreachable `promPrefix` branch from `mainContractHashFromSnap` (with a one-line comment noting `publish.Snapshot` only lists tracker roots) or read promoted specs via `r` at `snap.Base` when `it.promotedDir != ""`.
Erred: zz-execute
Upstream: none

## Code and design checks summary
- **Correctness**: `./zn check d0814` passed (proof-cache hit `e1e9760fbc5c`); `go run ./cmd/sigguard .` and targeted batch tests (`TestDedupeIDs`, `TestFormatApproveMessage`, `TestBatchWorkerCount`, `TestHereBatchPartialFailureOffline`, `TestBatchExplainerSequentialAndPreconfirmed`) passed (`38.284s`). `z-nile/check.sh --affected` passed skills, hooks, doctor parity, `gofmt`, `go vet`, `znlive`/`zn` builds, `internal/modtest`, `internal/cmd/sync`, and `internal/porttest`, but `cmd/zn` and `internal/cmd/approve` hit the 5m `go test` timeout under host load (`git init ... signal: killed`). Defect found in `commitOriginLayerBatch` TOCTOU handling (F1).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` lists only `A .trackers/z-nile/issues/active/d0814/acceptance/watch.txt` (generated by `./zn finish`, permitted per `zz-review/lessons/finish-watch-is-generated.md`). Zero edits to `check.sh` or `acceptance/batch_explainer_test.go`.
- **Weak tests**: `batch_test.go` lacks `origin/<layer>` TOCTOU tests (covered by F1) and Phase 1 invalid-explainer ordering tests for `origin/main`/`origin/<layer>` (covered by F2).
- **Design adherence & unreviewed design (`risk: normal`, no `design-review-001.md`)**: Scope matches capture `144fdd443e` (single flow without `--one-by-one`, revised after `idea-review-001.md` F1); `explainer.html` passes `./zn explain d0814`; Producer/Consumer/Lifecycle Matrix present; deviation D4 (`doc != it.doc` in `mainContractHashFromSnap`) documented in `decisions.md` and `d0814.md`. Behavioral rule R1 violated on `origin/main` and `origin/<layer>` (F2); `reworks:` omitted (F3). No `Level:` raise needed.
- **Architecture rules**: Go stdlib-only, `gofmt` and `go vet` clean; `commitOriginLayerBatch` violates `zz-arch` rules 2 and 7 (F1).
- **Performance**: Preserves `fetch -q origin main == 1`, single commit/push per destination, bounded `batchWorkerCount`, and sequential `.cache/.tmp/explainer-<id>.html` cleanup.
- **Repository safety**: All fixtures use `t.TempDir()`, `@example.invalid`, and `pickman_signal_jail`; `sigguard` clean; no real-repo writes or guard weakening.
- **Lessons & harvest**: `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`; `reworks:` omission flagged (F3).
- **Ruling lines**: None added.
- **Bounded commands**: Design experiments E5/E6 ran under `./zn run`; `OpenBrowser` uses a 15s `context.WithTimeout`; no unbounded background commands in diff.
- **Regressions & Overrides**: `Overrides: none`; no promoted acceptance specs modified.
- **Mutants**: `mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no violations.
- **Trace**: `trace.md` filled and verified with `./zn trace R0558 --check` (`ok: R0558`).

## Judged criteria (final mode)
- None (no Judged criteria in `d0814.md`).

Verdict: changes
