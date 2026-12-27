Commit: a67362396adde9804b0318a9b220a52de6646c48
Patch: 24c5d1bbdd49788942f76cdfde8439a3679842f7
# Review 001: f0421 (code mode)
Inputs: a67362396adde9804b0318a9b220a52de6646c48 (.models.toml, z-nile/go/internal/cmd/guardutil/models.go, z-nile/go/internal/cmd/guardutil/modelpreflight.go, z-nile/go/internal/cmd/guardutil/catalog_test.go, .trackers/z-nile/issues/active/f0421/f0421.md, .trackers/z-nile/issues/active/f0421/check.sh, .trackers/z-nile/issues/active/f0421/decisions.md, .trackers/z-nile/issues/active/f0421/guesses.md, .trackers/z-nile/issues/active/f0421/acceptance/catalog_offers_test.go, .trackers/z-nile/issues/active/f0421/acceptance/root_seed_test.go)

No findings.

## Checks run
- **Correctness**: Verified `offeredForCLI`, `catalogLevel`, `levelOf`, `specFor` (alias and direct-model paths), all five call sites in `z-nile/go/internal/cmd/guardutil/models.go` (`mergeNew`, `entriesAt`, `resolveAt`, `ResolveActivityAlias`, `ResolveAlias`), and `ConfiguredEntries` in `z-nile/go/internal/cmd/guardutil/modelpreflight.go`. Ran `ZN_PROOF_CACHE=off ./zn check f0421` (`5/5 criteria passed`, including `gofmt -l`, `go vet ./...`, `cmd/sigguard`, `go test -count=1` on all touched/caller packages, `TestF0421AC1`–`AC4`, and all 5 promoted root lineup specs under `ZN_LUAU_SPECS=run`) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/f0421/acceptance/watch.txt` (written by `./zn finish`); `check.sh` and both sequestered `acceptance/*_test.go` files are untouched.
- **Weak tests**: Reviewed `z-nile/go/internal/cmd/guardutil/catalog_test.go` (parallel, deterministic, no wall-clock/randomness/outside reads; covers positive and negative cases for `offeredForCLI`, `catalogLevel` edge cases and `-fast` safety, direct-model ranking, `ConfiguredEntries`, explicit-list exclusivity, and closer-file `offers` narrowing/refusal).
- **Design adherence**: Matches `f0421.md` rules R1–R7 and Implementation steps. The one local deviation (`[clis.agy].offers` listing exact `gemini-4-neon-{low,medium,high}` IDs instead of prefix `gemini-4-neon-` so `c0500`'s `swapAllModels` rewrites them cleanly without editing promoted specs) does not shrink scope and is documented with its reason in both `decisions.md` (D5) and `f0421.md` Verification log.
- **Architecture, performance, repository safety, overrides, mutants, avoid, taste**: Pure stdlib Go in `z-nile/go/` with one offer predicate and one catalog derivation helper; zero new git/subprocess/network calls; zero guard or promoted-spec edits (`Overrides: none`, `./zn promote-check R0545` OK, `./zn watch-check` OK); mutants legitimately skipped under `origin/main:z-nile/settings.toml` (`[gate] mutants = "suspended"`); `./zn approve f0421 --check`, `./zn guesses f0421 --check`, and `./zn decision check f0421` all pass; aligns with `taste.md` and has no Avoid-list conflicts.

## Judged criteria (code mode)
None in `f0421.md`.

Verdict: approve
