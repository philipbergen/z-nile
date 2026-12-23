# Review 001: R0400 (final mode)
Inputs: commit `7cacff9535` (finished layer `bad8738c00`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0400/R0400.md`, `.trackers/z-nile/rafts/active/R0400/check.sh`, `.trackers/z-nile/issues/active/d0498/d0498.md`, `.trackers/z-nile/issues/active/d0498/check.sh`, `.trackers/z-nile/issues/active/d0498/acceptance/ac1_salvage_layer_one_test.go`, `z-nile/go/internal/cmd/salvage/salvage.go`, `z-nile/go/internal/cmd/salvage/layer_one_base_test.go`, `taste.md`, `z-nile/README.md`, `./zn capture d0498`, `trace.md`.

## Findings
None.

## Code checks
- **Correctness**: Pass. `buildTargets` (`z-nile/go/internal/cmd/salvage/salvage.go:631-645`) resolves `firstTip` from `ordered[0]`'s layer-1 branch via `guardutil.LayerTip` (preferring `origin/`, falling back to local, yielding `""` when missing or `ordered` is empty) and passes it to `guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, toRaft.ID, firstTip, "")`. `runSalvage`'s `onto, prBase := guardutil.RaftBase(...)` at line 147 remains intact for unfinished layer 1 and is overwritten by `skip-finished` for finished layer 1; layers `pos >= 2` keep their `existing[pos]` `below` update. Verified `z-nile/check.sh --affected` (`GATE PASSED (affected)`), `./zn check d0498` (including uncached `ZN_PROOF_CACHE=off ./zn check d0498` AC1 PASS), `./zn check R0400` (`3/3 criteria passed`), and uncached `gofmt`, `go vet ./internal/cmd/salvage`, `go run ./cmd/sigguard .`, `go test -count=1 ./internal/cmd/salvage`, and `go test -count=1 ./internal/modtest` (all PASS).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/d0498/acceptance/watch.txt` written by `./zn finish`. No `check.sh` or acceptance test file was modified.
- **Weak tests**: Pass. `ac1_salvage_layer_one_test.go` (`TestD0498AC1_SalvageLayerOneBehindMain`) exercises the real built `zn` binary end-to-end across a multi-layer stop, raft, finished layer 1 behind `origin/main`, layer-2 salvage onto layer 1's tip, and idempotent rerun. `layer_one_base_test.go` adds 6 parallel unit tests covering local-only behind `main`, diverged local/remote fail-closed, stale `<R>/base`, missing layer 1, empty `tracker: start` behind `main`, and layer-2 `below` preservation.
- **Design adherence**: Pass. The change in `z-nile/go/internal/cmd/salvage/salvage.go:631-645` matches `d0498.md`'s Design verbatim, and all 6 planned unit tests are present in `layer_one_base_test.go`.
- **Architecture rules**: Pass (`zz-arch`). Standard-library-only Go in `z-nile/go/`, `gofmt` clean, `go vet` clean, `sigguard` clean, `internal/modtest` clean (all 6 new tests call `t.Parallel()`), pure `PlanSalvage` vs git-adapter `buildTargets` boundary preserved, reuses the single source of truth `guardutil.LayerOneBase`.
- **Performance**: Pass. Constant O(1) cost per `salvage` invocation (one `guardutil.LayerTip` + `guardutil.LayerOneBase` call).
- **Repository safety**: Pass. `ac1_salvage_layer_one_test.go` uses `t.TempDir()`, `@example.invalid` identities, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, `PICKMAN_FENCE_SPECS=1`, `PICKMAN_PUBLISH=1`, `ZN_LIVE=off`, `ZN_TEST_POOL=off`, and a stubbed `gh`; `layer_one_base_test.go` uses `deliverytest.New`; `check.sh` uses `$PWD/.cache/d0498-ac1.XXXXXX` and `pickman_signal_jail --`. No guards weakened and no signal/kill calls added.
- **Everything in the first round**: Pass. Full `git diff origin/main...HEAD`, design doc, `check.sh`, acceptance test, and unit tests inspected in round 1.
- **Lessons**: Pass. Searched `./zn lessons salvage LayerOneBase` and `./zn lessons final-review trace`. No lesson defect repeated; `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Ruling line**: Pass. No `shipped:` or `Ruled (user, ...)` lines added.
- **Bounded commands**: Pass. `check.sh` bounds `go test` with `-timeout 180s` inside `pickman_signal_jail --`; E2 ran via `./zn run --time 60 --`; no unbounded background processes.
- **Regressions and Overrides**: Pass. `Overrides: none`; no promoted acceptance specs under `z-nile/tests/acceptance/` are modified.
- **Mutants**: Pass. `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`; `mutants.md` is not required.
- **Comprehension goldfish**: Pass. End-to-end check against `./zn capture d0498` confirms the captured defect (with symbols updated for the c0523/c0524 Go migration) is completely fixed without weakening any invariant.
- **Evidence verification**: Pass. `d0498.md` Verification log matches observed test names, `check.sh` results, and `origin/main:z-nile/settings.toml`; `trace.md` verified with `./zn trace R0400 --check --file ...` (`ok: R0400`).
- **Code simplification (`code-simplify`)**: Pass. Minimal 10-line change directly calling `guardutil.LayerTip` and `guardutil.LayerOneBase` with zero unnecessary abstraction or dead code.
- **Avoid list**: Pass. Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no entry applies.
- **Taste**: Pass. Checked `taste.md`; no rule contradicted.

## Design check (`d0498`, no prior `design-review-NNN.md`)
- Scope fidelity against `./zn capture d0498`: faithful (Go migration symbol mapping `salvagecmd.luau`/`layergit.raftBase`/`layerOneBase` -> `salvage.go`/`guardutil.RaftBase`/`guardutil.LayerOneBase`).
- Producer / Consumer / Lifecycle Matrix: all four mandatory lines present and accurate.
- Over-pinning & stub-fixture check (c0665): E2 stub-fixture sanity check run and recorded (`PASS`), `acceptance/ac1_salvage_layer_one_test.go` contains one black-box test for AC1, and unit/edge-case tests live in editable `layer_one_base_test.go`.
- Risk level: `risk: normal` is appropriate for this localized 10-line fix reusing `guardutil.LayerOneBase`; no `Level:` raise warranted.

## Judged criteria (final mode)
- None (`d0498.md` `### Judged` is `none`).

Verdict: approve
