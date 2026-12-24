# Review 001: R0462 (final mode)
Inputs: commit 97c86ec3ad (code layer d1d07b4b9e), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0462/R0462.md`, `.trackers/z-nile/issues/active/c0763/c0763.md`, `.trackers/z-nile/issues/active/c0763/check.sh`, `.trackers/z-nile/issues/active/c0763/acceptance/c0547_specs_test.go`, `.trackers/z-nile/issues/active/c0763/explainer.html`, `z-nile/tests/acceptance/c0547/parity-cmds.spec.luau`, `z-nile/tests/acceptance/c0547/cmd-dispatch.spec.luau`, `taste.md`, `z-nile/README.md`, `z-nile/settings.toml`.

## Checks summary
- **Trace**: `./zn trace R0462 --check --file ...` verified against `d1d07b4b9e9495356fb358f6de3560269f414cac`.
- **Unreviewed design (`c0763`, `risk: normal`)**: audited against Design mode checks (0–17). Scope matches capture `3fa4c2a1b1089465186ca4d6ce96daa0dc7ede56`; `### Rule summary`, `Mutants: mutants.md`, `Unknowns & experiments` (E1–E4, with E1–E3 run through `./zn run --time 60` and E3 covering the stub-fixture check), Producer/Consumer/Lifecycle Matrix, `Overrides:` (both promoted specs named), and `explainer.html` (`./zn explain c0763` -> `ok`) are all complete. No `Level:` raise warranted.
- **Correctness**: `z-nile/check.sh --affected` (`GATE PASSED (affected)`), `./zn check c0763` (proof-cache hit `93a8a71ee1c9`), `stylua --check` (0 errors), `selene --quiet` (0 errors, 0 warnings), and uncached `ZN_PROOF_CACHE=off` execution of `TestC0763AC1_ParityCmdsFixture` (`PASS`) and `TestC0763AC2_CmdDispatchFixture` (`PASS`, executing `TestC0547DispatchAcceptance` under an ancestor `.trackers/` directory). AC3 (`ZN_LUAU_SPECS=run lune run tests/run`) passed on the unjailed host (verified via proof-cache and `results.txt`; nested `sandbox-exec` is refused inside this sandbox as documented in E4).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered `check.sh` and `acceptance/**` paths returned no changes.
- **Weak tests**: `c0547_specs_test.go` checks real structural invariants and compiles/executes `TestC0547DispatchAcceptance` under an ancestor `.trackers/` directory; AC3 runs both Luau specs end-to-end.
- **Design adherence**: code matches Design with one documented deviation: `GIT_CEILING_DIRECTORIES` was omitted from `cmd-dispatch.spec.luau` because `TestRepoFence` (`z-nile/go/internal/znguards/fencerules.go:21`) bans that token in specs. `ZN_LAUNCHER_TOP` alone isolates `bareRepo` and satisfies AC2 and `TestRepoFence`, and the deviation is recorded in `c0763.md` Verification log and `handoff.md`.
- **Architecture rules / Performance / Code simplification**: test-fixture-only diff (+5/-5 lines across two promoted Luau specs); no production code touched, no runtime or performance impact, minimal and clean.
- **Repository safety / Bounded commands / Overrides**: no real-repo writes, no guard weakening, no unbounded commands, and both changed promoted specs are listed on `c0763.md`'s `Overrides:` line (`./zn affected` and `grep -rlF` verified no other promoted spec is broken).
- **Lessons / Ruling lines / Mutants / Comprehension goldfish / Evidence verification / Avoid list / Taste**: `./zn lessons` searched with no repeated defects; no ruling lines added; `[gate] mutants = "suspended"` in `z-nile/settings.toml`; all claimed checks match observed outputs; no `## Avoid / Tried & rejected` entry in `z-nile/README.md` or rule in `taste.md` violated.

## Findings
None.

## Judged criteria (final mode)
None declared in `c0763.md`.

Verdict: approve
