# Review 001: R0401 (final mode)
Inputs: commit ec08215795d43513099c484603239337dc5471a1, git diff origin/main...HEAD (21 Pickman test files + c0737 finish artifacts), .trackers/pickman/rafts/active/R0401/R0401.md, .trackers/pickman/issues/active/c0737/c0737.md, .trackers/pickman/issues/active/c0737/check.sh, .trackers/pickman/issues/active/c0737/acceptance/narrowed.spec.luau, .trackers/pickman/issues/active/c0737/experiments/narrowing.patch, taste.md

## Checks summary

### Code mode checks
- **Correctness**: pass. Independently ran `z-nile/check.sh --affected` (`GATE PASSED (affected)`: 1603 passed, 0 failed across 223 Pickman spec files; `stylua`, `selene`, `skills`, `doctor --parity`, `go vet`, `go test` green), `ZN_PROOF_CACHE=off ./zn check c0737` (`3/3 criteria passed`: AC1, AC2, AC3), and `./zn promote-check c0737` (`promote-check OK`, 12 passed, 0 failed). Every hunk across all 21 narrowed files was reviewed line by line: fail-closed XOR detection of `Lobby*` vs `Portal*` attributes/remotes (`structure.luau`, `c0200/adapters`, `c0202/{arrival,status}`, `f0065/{client,place,returns,run,sessions}`, `f0100/place`, `f0145/place`, `f0146/flow`, `f0568/server`), consistent all-lobby or all-portal wording in `f0065/results`, stub remotes in `d0124/adapters` and `f0568/hosted`, and all 5 chained digest pins (`c0380/narrowed`, `c0200/narrowed`, `c0649/narrowed`, `c0650/pinned`, `c0198/narrowed`).
- **Sequestration**: pass. `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths lists only `A .trackers/pickman/issues/active/c0737/acceptance/watch.txt` (written by `./zn finish`); `check.sh` and `acceptance/narrowed.spec.luau` are unchanged.
- **Weak tests**: pass. All 21 narrowed files keep every original behavioral assertion intact on both layouts, and `acceptance/narrowed.spec.luau` pins all 21 files whole by masked SHA-256.
- **Design adherence**: pass. `git diff origin/main...HEAD -- pickman/` matches `.trackers/pickman/issues/active/c0737/experiments/narrowing.patch` byte-for-byte.
- **Architecture rules**: pass. Zero `pickman/src/` files changed; `tests/meta/architecture.spec.luau` passed (12/12).
- **Performance**: pass. Test-only changes; no runtime code touched.
- **Repository safety**: pass. `check.sh` AC3 clones `HEAD` into a throwaway directory under `${TMPDIR:-/tmp}` with `trap 'rm -rf "$hold"' EXIT` and checks `rev-parse --show-toplevel` before modifying 5 files inside the clone only; `narrowed.spec.luau` is read-only; no repository guards or signal/kill paths touched; `tests/meta/fence.spec.luau` passed (10/10).
- **Everything in the first round**: pass. Full diff and unreviewed `normal` design inspected.
- **Lessons**: pass. Searched `./zn lessons`; no repeated lesson defects. `origin/main:z-nile/settings.toml` sets `lessons_harvest = "suspended"`.
- **Ruling line in the diff**: pass. None added.
- **Bounded commands**: pass. No unbounded processes added in the diff; design experiments E1–E4 ran via `./zn run --time`.
- **Regressions and Overrides**: pass. All 21 edited files are listed verbatim on `c0737.md`'s `Overrides:` line, and `grep -rlF` across `pickman/tests/acceptance/` confirms no unaddressed digest pin or promoted spec was broken.
- **Mutants**: pass (suspended). `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Comprehension goldfish**: pass. Single commit `ec08215795` applies `narrowing.patch` cleanly with no dropped requirements.
- **Evidence verification**: pass. All gate, acceptance, and promote-check results were independently executed and observed.
- **Code simplification**: pass. Minimal, uniform narrowing changes matching the `c0649`/`c0650`/`c0726` pattern.
- **Avoid list**: pass. No Avoid entries violated (`pickman/game-design.md` has no Avoid section).
- **Taste**: pass. Checked against `taste.md`; no rules violated.

### Unreviewed design check (`c0737`, `risk: normal`, no `design-review-NNN.md`)
- Audited against `zz-review` Design mode checks 0–16: behavioral rules R1–R3 named as sentences with `Mutants: mutants.md`; concrete experiments E1–E5 with recorded outputs; AC1–AC3 cover all captured Problem outcomes (with `c0737:S2` deferred to `f0187`'s own `z-design` pass as approved by the owner in `approval.md`, since `f0187` is still in `design: draft` and `c0737` cannot edit `f0187.md`); Producer/Consumer/Lifecycle matrix complete; over-pinning/stub-fixture check satisfied (`acceptance/narrowed.spec.luau` pins the 21 narrowed files whole per `zz-test`). Risk level `normal` is appropriate (test-only narrowing chore, no runtime/guard/gate changes); no `Level:` raise needed.

## Findings
None.

## Judged criteria (final mode)
None (`c0737` has no Judged criteria).

Verdict: approve
