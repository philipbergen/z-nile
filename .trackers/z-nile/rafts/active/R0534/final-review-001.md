# Review 001: R0534 (final mode)
Inputs: commit d7f6c7cfdcdd1d1a508198d564bbc99b929ff230 (layer commit 61436ba22413e64485d9f8cef6d926b2ecd83933), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0534/R0534.md`, `.trackers/z-nile/issues/active/c0801/c0801.md`, `decisions.md`, `check.sh`, `acceptance/preference_order_test.go`, `explainer.html`, `taste.md`, `z-nile/README.md`, `./zn capture c0801`, `./zn trace R0534 --check --file ...` (`ok: R0534`), `./zn check c0801` (pass), `z-nile/check.sh --affected` (pass), `go -C z-nile/go test -count=1 ./internal/cmd/guardutil ./internal/cmd/dispatch ./internal/cmd/idea ./internal/cmd/model ./internal/cmd/work ./internal/cmd/approve ./internal/cmd/query ./internal/setup && go -C z-nile/go vet ./... && go -C z-nile/go run ./cmd/sigguard .` (all 8 packages + vet + sigguard pass).

## Findings
No findings.

## Checks reviewed
- **Correctness**: `guardutil.PickIndex` returns `0`; `pickEntry` selects entry `0` for writers and bare aliases, scans `1 .. len(all)-1` for reviews to pick the first non-author entry, and falls back to entry `0` (`SameAsAuthor: true`) when every entry matches an author. All 8 Go packages, `go vet ./...`, `cmd/sigguard`, `./zn check c0801`, and `z-nile/check.sh --affected` pass.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on `check.sh` and `acceptance/**` lists only `A .trackers/z-nile/issues/active/c0801/acceptance/watch.txt`, which `./zn finish` generates (`zz-review/finish-watch-is-generated`). No sequestered spec or `check.sh` was altered.
- **Weak tests**: Unit and promoted tests assert concrete models, `Entry`/`Entries`, `SameAsAuthor`, session mismatch refusal, and non-author scanning across multiple turns, with no wall-clock or random dependencies.
- **Design adherence & Design review (c0801, risk: normal, no design-review-NNN.md)**: Code matches `c0801.md` (`R1`–`R5`, `AC1`–`AC5`), `decisions.md` (`D1`–`D3`), and capture `eaf808db24`. The one minor deviation (removing unused `ORDINAL` in `f0612/model-defaults.spec.luau` and its matching pin in `f0661/narrowed.spec.luau` for selene `unused_variable`) is recorded in `Verification log`. Design satisfies all `zz-review` design checks: behavioral rules (`R1`–`R5`), bounded experiments (`E1`–`E3`, including stub-fixture sanity check), Producer/Consumer/Lifecycle Matrix, `explainer.html` (`./zn explain c0801` ok, 2 inline SVGs, no purple), and scope fidelity. Risk level `normal` is appropriate (no `Level:` raise needed).
- **Architecture rules**: Pure Go in `z-nile/go/internal/cmd/guardutil`; no new modules or dependency edges (`zz-arch`).
- **Performance**: `PickIndex` is constant-time `return 0`; no new allocations or subprocesses.
- **Repository safety**: No guard files touched (`fence.luau`, `fence.sh`, `git-hooks/`, `repo-hooks/`, `ac.sh`, `sigguard`, `proc`); `check.sh` runs under `pickman_signal_jail` in `.cache/`.
- **Lessons & ruling lines**: Checked `./zn lessons`; `lessons_harvest = "suspended"` in `z-nile/settings.toml`; no `shipped:` or `Ruled (user, ...)` line added in diff.
- **Bounded commands**: No unbounded processes added.
- **Regressions & Overrides**: All 7 modified promoted specs (`f0661/rotation_test.go`, `f0661/work_test.go`, `f0661/cli.spec.luau`, `f0661/narrowed.spec.luau`, `f0505/ac2_fallback_lists_test.go`, `c0500/lineup.luau`, `f0612/model-defaults.spec.luau`) are named on `Overrides:` in `c0801.md` and marked with `c0801 override` comments.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`; `mutants.md` is legitimately skipped.
- **Comprehension goldfish, Evidence verification & Code simplification**: All requirements and non-rotation `f0661` features remain intact; `trace.md` passes `./zn trace R0534 --check`; implementation is minimal (1-line logic change).
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no violations.

## Judged criteria (final mode)
- none

Verdict: approve
