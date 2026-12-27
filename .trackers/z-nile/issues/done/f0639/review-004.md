Commit: 9a27579f311c2e148f5ea16c8e0847cd9b7e7eef
Patch: f8a5351cd4b30ef95dcc95a9241fd7a9c968d2fc
# Review 004: f0639 (code mode)
Inputs: 9a27579f311c2e148f5ea16c8e0847cd9b7e7eef (finished layer commit rebased onto `origin/main` `fdd6f14a8531fbe43b14ca19f554709533cb457f`; range-diff against previously approved commits `c3e12aec6991db8657c2672d4dc18eadcdf2ff6a` and `f86370dd2cac24fe0d19ca81a7d78a3fa393e2f2`; `review-001.md`, `refute-001.md`, `review-002.md`, `review-003.md`, `final-review-002.md`, `f0639.md`, `guesses.md`, `harvest.md`, `R0491/handoff.md`)

Delta verification (delta-only against `review-003.md`'s approved commit `c3e12aec6991db8657c2672d4dc18eadcdf2ff6a` and `review-002.md`'s approved commit `f86370dd2cac24fe0d19ca81a7d78a3fa393e2f2` after rebasing onto `origin/main` `fdd6f14a85`):
- **`z-nile/go/internal/cmd/approve/apply.go`**: Verified `git range-diff c3e12aec69~1..c3e12aec69 9a27579f31~1..9a27579f31` — the conflict resolution cleanly preserves `f0420`'s `readyWaits(guardutil.ReadyRecordOf(a.ctx, a.env.RepoRoot, a.env.Environ, rid), rid)` inside `autoLandTouchedRafts()` (`apply.go:139`) with no regressions to `--apply` or `--digest`.
- **`z-nile/tests/tooling/live-cli.watch.txt`**: Cleanly keeps `origin/main`'s `f0420_test.go` alongside `f0639`'s `approvalrules/{classify,propose,rules}.go`, `approve/{digest,rules}.go`, and `trackerstate/rulesvet.go`; `./zn watch-check` and `./zn reach-check` pass.
- **`.trackers/z-nile/issues/active/f0639/explainer.html`**: Updated `<meta name="zn-contract">` to `a4d2668a3155a3b1eff869b5207e32b112a0d05c88882a15f328bcada3ad3f0c` for `f0704`'s 3-section approval contract hash; `./zn explain f0639` passes (`ok`). Note: `f0639/approval.md` still holds the pre-`f0704` hash (`9399cbd45c72...`), so human re-approval via `./zn approve f0639` will be required before landing (not a code defect).
- **`f0704` / `f0420` / `f0450` interaction check**: Verified `applyDigestApprove` (`z-nile/go/internal/cmd/approve/digest.go:220-265`) re-reads `doc`, parses `front`, extracts `query.TouchedModules(doc)`, and re-runs `approvalrules.Classify` + `NotabilityOf` before confirmation, while `trackerfmt.BuildContract` continues to include non-normal `risk:` (`contract.go:394-396`) and `wantHashes` pins the confirmed contract hash across `batch.go`. No functional drift in any other touched Go file.
- **Tracker bookkeeping**: Only `review-002.md`, `review-003.md`, `final-review-002.md`, `trace-001.md`, `trace-002.md`, `handoff.md`, `results.txt`, `spend.md`, and `spend.d/` updated relative to `c3e12aec69`.

Verified checks:
- `ZN_PROOF_CACHE=off ./zn check f0639`: 6/6 criteria PASS (`AC1`–`AC6`).
- `./zn explain f0639`: PASS (`ok`).
- `./zn watch-check` and `./zn reach-check`: PASS.
- `./zn lessons --check`: `SKIP harvest (--check): lessons harvest is suspended (origin/main:z-nile/settings.toml)`.
- `gofmt -l` and `go vet` across `./cmd/zn ./internal/approvalrules ./internal/trackerstate ./internal/boundcmd ./internal/cmd/approve ./internal/cmd/cli ./internal/cmd/dispatch ./internal/publish`: clean.
- `z-nile/check.sh --affected`: static stages (`skills`, `hooks`, `doctor --parity`, `gofmt`, `go vet`, `go build znlive/zn`) and all 110+ Go packages PASS (including `cmd/zn`, `cmd/znlive`, `internal/approvalrules`, `internal/boundcmd`, `internal/cmd/approve`, `internal/cmd/cli`, `internal/cmd/dispatch`, `internal/publish`, `internal/trackerstate`, `internal/modtest`) except a transient `exit status 3` in unrelated `znile/internal/livecmd` under full parallel gate load; isolated `go test -count=1 -v ./internal/livecmd` passed cleanly (`3.389s`).
- Sequestration (`./zn sync --fetch` then `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'`): only `A .trackers/z-nile/issues/active/f0639/acceptance/watch.txt` added by `./zn finish`; `check.sh` and `acceptance/digest_test.go` are unchanged against `origin/main` (`Overrides: none`; `[gate] mutants = "suspended"` on `origin/main:z-nile/settings.toml`).

No findings remain.

Verdict: approve
