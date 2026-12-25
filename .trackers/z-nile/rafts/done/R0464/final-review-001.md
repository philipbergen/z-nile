# Review 001: R0464 (final mode)
Inputs: commit 8ee00a034ece728ec8f7cf9e62b5dabf76102ba4 (`git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0464/R0464.md`, `.trackers/z-nile/rafts/active/R0464/check.sh`, `.trackers/z-nile/issues/active/c0736/c0736.md`, `.trackers/z-nile/issues/active/c0736/check.sh`, `.trackers/z-nile/issues/active/c0736/acceptance/c0736_test.go`, `.trackers/z-nile/issues/active/c0736/explainer.html`, `./zn capture c0736`, `z-nile/tests/acceptance/f0465/rework-guards.spec.luau`, `z-nile/tests/acceptance/c0522/guess-and-rework.spec.luau`, `z-nile/tests/acceptance/c0522/parity-cmds.spec.luau`, `taste.md`, `z-nile/README.md`, `z-nile/settings.toml`, and `trace.md`.

No findings.

## Final & Code mode checks
- **Trace**: filled `trace.md` from `./zn trace R0464` (commit `96805ce650f0a5c44ba9804e634014d8c4e20a23`) and verified mechanically with `./zn trace R0464 --check --file ...` (`ok: R0464`). No source files were changed in the stack (`## Source files` empty).
- **Correctness**: reviewed all 5 hunks across the 3 promoted specs (`f0465/rework-guards.spec.luau:325-333`, `c0522/guess-and-rework.spec.luau:292-295,508-525`, `c0522/parity-cmds.spec.luau:122-125,440-450`). Each `rework --lessons` assertion accepts either today's unbuilt stub or `f0423`'s non-terminal refusal (`worktree` from `cli.RefuseInMainCheckout`, `main checkout`, `usage: rework`, or `issue-id`) while rejecting `without a terminal`. The two `c0522` drifts (`[--stage]` in `LUAU_GUESS[3]` and `## Steelman` + `Simpler: Fixture design.` in `issueDoc`) match current `guessUsage` and `checkdesign.RefusalAt`. Verified directly: `ZN_PROOF_CACHE=off ./zn check c0736` passed (`2/2 criteria passed`, AC1 PASS, AC2 PASS), `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`), `./zn promote-check R0464` passed (`promote-check OK`), and `stylua --check` / `selene` reported 0 errors and 0 warnings on all 3 specs.
- **Sequestration**: `git fetch origin main && git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned empty (zero sequestered edits on this branch).
- **Weak tests**: `acceptance/c0736_test.go` (`TestC0736AC1_NarrowedStubs`) verifies exact `old -> new` hunks against `merge-base` while sequestered, verifies zero undeclared changes/untracked files under `z-nile/tests/acceptance`, `z-nile/go`, `z-nile/skills`, `z-nile/lib`, and `zn`, and retains post-promotion negative (`!contains(old)`) and positive (`mustContain`) assertions. The three Luau specs preserve all negative assertions (`without a terminal` false, exit 1 / `ok == false`, empty stdout).
- **Design adherence**: diff matches `c0736.md` Design and Behavioural rules 1–6 verbatim; zero undeclared deviations.
- **Architecture rules**: zero production Go/Luau/skill/launcher edits; `acceptance/c0736_test.go` is stdlib-only Go.
- **Performance**: zero runtime impact; negligible test overhead.
- **Repository safety**: `acceptance/c0736_test.go` is strictly read-only over `ZN_ROOT` and runs under `pickman_signal_jail -- go test`; the 3 Luau specs run only inside their `.cache/` throwaway fixtures; no guard or fence files were modified.
- **Everything in the first round**: whole diff (`origin/main...HEAD`) and all 3 edited specs plus `c0736_test.go` audited in full.
- **Lessons**: searched `./zn lessons override rework promoted` (`z-design/guards-name-slow-tier-specs` — not violated); no `harvest.md` added (`z-nile/settings.toml` sets `lessons_harvest = "suspended"`).
- **Ruling line**: no `shipped:` or `Ruled (user, ...), shipped: no:` lines added in the diff.
- **Bounded commands**: no unbounded commands or background jobs introduced.
- **Regressions & Overrides**: `Overrides:` in `c0736.md` names all 3 modified promoted specs verbatim (`f0465/rework-guards.spec.luau`, `c0522/guess-and-rework.spec.luau`, `c0522/parity-cmds.spec.luau`). Checked other acceptance specs referencing these basenames (`c0575/fixtures_test.go`, `c0637/narrowed.spec.luau`, `c0524/overrides-guard.spec.luau`); none are broken by these hunks.
- **Mutants**: exempt (`z-nile/settings.toml` sets `[gate] mutants = "suspended"`, and the layer changed only `*.spec.luau` and `.trackers/` bookkeeping).
- **Comprehension goldfish / Evidence verification / Code simplification**: no earlier requirements weakened; all verification claims in `c0736.md` and `trace.md` match observed command output and `file:line` references; minimal 5-hunk local edits with no unnecessary indirection.
- **Avoid list**: checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no conflict.
- **Taste**: checked `taste.md`; compliant (Go stdlib acceptance test; `explainer.html` uses the site colour scheme with zero purple).

## Unreviewed design check (`c0736`, `risk: normal`)
`c0736` has no `design-review-NNN.md` (optional below `risky`). Audited against Design mode checks:
- **Scope fidelity**: compared against `./zn capture c0736`; the two `c0522` drift repairs are explicitly authorized by `Scope decision (user, 2026-12-24)` in `## Problem`, and every outcome has a Checked AC.
- **Completeness, Matrix, Over-pinning & Explainer**: `Mutants: mutants.md` and Behavioural rules 1–6 are present; E1–E3 record read and scratch-clone prototype checks; all four Producer / Consumer / Lifecycle Matrix lines are concrete and accurate; `acceptance/c0736_test.go` pins exact hunks only while sequestered (matching AC1's exact-hunk override scope) and structural anchors post-promotion; `explainer.html` has distinct Before/After SVGs, lists every touched module, and passes `./zn explain c0736` (`ok`).
- **Level**: `normal` is appropriate for this 3-file spec override chore; no level raise warranted.

## Judged criteria (final mode)
none

Verdict: approve
