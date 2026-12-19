# Review 002: R0316 (final mode)
Inputs: b61f038af105ff3042e412734ec88427f83314eb (`git diff origin/main...HEAD`; layer 1 `d0646` at `ef169f8ccc`, layer 2 `c0631` at `76b15786e2`, trace refresh at `b61f038af1`; base `origin/main` is `3f00ff831`), `R0316.md`, `final-review-001.md`, `final-refute-001.md`, `harvest.md`, `trace.md`, `d0646.md`, `d0646/check.sh`, `d0646/guesses.md`, `d0646/approval.md`, `c0631.md`, `c0631/acceptance/overrides-pinned.spec.luau`.

Run here:
- `./zn sync --fetch`: `synced to 3f00ff831`.
- `./zn trace R0316 --check`: `ok: R0316` (exit 0).
- `bash z-nile/check.sh --affected`: `GATE PASSED (affected)` (80.4s; stylua, selene, skills, doctor --parity, app page node, gofmt, go vet, all Go package tests, go build znlive/zn, Luau specs PASS/SKIP).
- `./zn check d0646`: `4/4 criteria passed` (exit 0).
- `./zn check c0631`: `proof-cache: hit item-check c0631 (8cf0723b3f2b)` (exit 0).
- `./zn promote-check R0316`: `promote-check OK` (`7 passed, 0 failed`).
- `./zn approve c0631 --check`: exit 1 — `c0631's contract changed since approval: overrides-pinned.spec.luau. Run ./zn approve c0631 again.`
- `./zn approve d0646 --check`: exit 1 — `d0646's contract changed since approval: guesses. Run ./zn approve d0646 again.`
- `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'`: lists `M .trackers/z-nile/issues/active/c0631/acceptance/overrides-pinned.spec.luau` (F1).

Round 1 disposition:
- Round 1 F1: mostly fixed — the Linux Go and watch-file edits moved to emergent defect `d0646` (layer 1, `ef169f8ccc`), `R0316.md` lists `d0646` then `c0631`, and `./zn trace R0316 --check` passes. However, `c0631`'s layer commit `76b15786e2` still edits `z-nile/go/internal/testpool/treemode_linux_test.go` (+1 line), re-introducing a `z-nile/go/` touch on `c0631` (F2 below).
- Round 1 F2: fixed — `treemode_linux.go` keeps the `O_PATH|O_NOFOLLOW|O_CLOEXEC` descriptor open, chmods `/proc/self/fd/<fd>`, reopens with `O_DIRECTORY|O_NOFOLLOW`, verifies `(Dev, Ino)` match, narrows build tags to `linux && !go1.25 && (amd64 || arm64)` and its complement in `treemode_go124.go`, and adds `TestPinnedChmodIgnoresASwappedSymlink`.
- Round 1 F3: fixed — `remappedBase` in `z-nile/go/internal/cmd/remap/remap.go:221-224` now returns `(commit string, err error)` with a matching doc comment.

### F1 [high] Sequestered acceptance spec `c0631/acceptance/overrides-pinned.spec.luau` was edited during execution, breaking sequestration and invalidating `c0631`'s approval
Where: `.trackers/z-nile/issues/active/c0631/acceptance/overrides-pinned.spec.luau:105`, `z-nile/tests/acceptance/f0578/gate-checks.test.mjs:257-291`, `.trackers/z-nile/issues/done/f0578/check.sh:23`
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/acceptance/**'` reports `M .trackers/z-nile/issues/active/c0631/acceptance/overrides-pinned.spec.luau`. In commit `76b15786e2`, line 105 changed `f0578/gate-checks.test.mjs`'s `newDigest` from `258ddf8b47d308e720693788ef3e84f013cfd672ea807f64619f56fd74382621` to `63fcfa3d829a8751bf9ee6ad58bfc86d1bd6f4de3f3efe506884521bcc4ad8e6` after editing `gate-checks.test.mjs:257-291` (`cleanRepo` fixture updated for `c0524`'s removal of `z-nile/affected.luau`) and updating `G=` in `.trackers/z-nile/issues/done/f0578/check.sh:23`. `./zn approve c0631 --check` now fails: `c0631's contract changed since approval: overrides-pinned.spec.luau. Run ./zn approve c0631 again.`
Critique: `zz-review` Code check #2 (**Sequestration**) treats any non-`R100` change to an active item's `acceptance/**` as **high**, and `zz-execute` forbids editing sequestered specs during execution. The tempting fix is to revert `overrides-pinned.spec.luau:105` alone (which immediately fails AC1) or to also revert the `cleanRepo` hunk in `gate-checks.test.mjs` (which fails AC3 on post-`c0524` `origin/main` because `z-nile/affected.luau` no longer exists on `origin/main`).
Consequences: Because `origin/main` removed `z-nile/affected.luau` (`c0524`) while `f0578/gate-checks.test.mjs` still copied it, `c0631` cannot simultaneously keep its approved sequestered `overrides-pinned.spec.luau` untouched and pass AC3 against current `origin/main` without either a separate fix on `main` (followed by refreshing `c0631` in prep) or explicit human approval of the updated sequestered pin.
Recommendation: escalate to the user: choose between (1) landing a separate defect on `main` that updates `f0578/gate-checks.test.mjs` AC13's `cleanRepo` fixture (and `f0578/check.sh` `G=`) for `c0524`, then stopping/re-preparing `c0631` with refreshed `baseDigest`/`newDigest` so execution never touches a sequestered spec, or (2) explicitly approving the updated `overrides-pinned.spec.luau` digest in place via `./zn approve c0631` as a human-approved exception to sequestration and recording the post-`c0524` pin update in `c0631.md`'s Verification log.
Erred: zz-execute
Upstream: none

### F2 [medium] `c0631` layer commit `76b15786e2` still modifies `z-nile/go/internal/testpool/treemode_linux_test.go`, violating `c0631.md:36` and Round 1 F1's fix
Where: `z-nile/go/internal/testpool/treemode_linux_test.go:13` (commit `76b15786e2`), `.trackers/z-nile/issues/active/c0631/c0631.md:36`, `.trackers/z-nile/rafts/active/R0316/final-refute-001.md:3`
Evidence: `git diff ef169f8ccc..76b15786e2 -- z-nile/go` is not empty: commit `76b15786e2` (`c0631`) adds `// serial: mutates package-level beforePinnedChmod hook` at `z-nile/go/internal/testpool/treemode_linux_test.go:13`. `c0631.md:36` states "`c0631` edits zero files under ... `z-nile/go/`", and `final-refute-001.md:3` states that `c0631`'s diff against `d0646` does not touch `z-nile/go/`.
Critique: Leaving a `d0646` test-annotation line on `c0631`'s layer commit violates the layer separation that Round 1 F1 enforced and contradicts `c0631`'s own `Chore checklist` and `final-refute-001.md`.
Consequences: Folding that 1-line comment into `d0646`'s layer (`R0316/1/d0646`) and restacking `c0631` (`R0316/2/c0631`) restores an empty `git diff R0316/1/d0646..R0316/2/c0631 -- z-nile/go`; `trace.md`'s `Commit:` header will need to be refreshed to the new top commit (the line citation `treemode_linux_test.go:13` already matches).
Recommendation: Move the `// serial: mutates package-level beforePinnedChmod hook` line from `c0631` (`R0316/2/c0631`) down into `d0646` (`R0316/1/d0646`), restack `c0631` so `git diff R0316/1/d0646..R0316/2/c0631 -- z-nile/go` is empty, and refresh `trace.md`'s `Commit:` line.
Erred: zz-execute
Upstream: none

## Code checks (round 2 — answers and post-round-1 changes)
- Correctness: `treemode_linux.go`, `treemode_go124.go`, `treemode_linux_test.go`, `remap.go`, and the four newly added Linux Go test fixes (`znlive_test.go`, `approve_test.go`, `run_test.go`, `modelstep_test.go`) are functionally sound and pass `bash z-nile/check.sh --affected`, `./zn check d0646`, and `./zn check c0631`.
- Sequestration: F1 (`M .trackers/z-nile/issues/active/c0631/acceptance/overrides-pinned.spec.luau` in `76b15786e2`). `d0646/check.sh` is newly added with emergent defect `d0646` (`A`).
- Weak tests: `TestPinnedChmodIgnoresASwappedSymlink` exercises the exact symlink-swap race via `beforePinnedChmod` and verifies both `outside` (`0755`) and `tree.real` (`0700`).
- Design adherence: F2 (`treemode_linux_test.go:13` leaked onto `c0631` layer commit `76b15786e2`).
- Architecture rules: `tests/meta/architecture.spec.luau` passes; `treemode_linux.go` restores `testpool`'s symlink-containment invariant on Linux Go 1.24.
- Performance: `pathWithoutClaude(t)` and the 8-attempt `ETXTBSY` retries are test-only with negligible overhead.
- Judged criteria: none (`d0646` and `c0631` have no Judged criteria).
- Repository safety: `tests/tooling/repo-fence.spec.luau` and `tests/acceptance/d0603/signal-jail.spec.luau` pass; `treemode_linux.go` closes the symlink-swap TOCTOU window; no guard weakened.
- Lessons: `lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`; `harvest.md` records `final-review-001` F1–F3 accurately.
- Ruling line: none added.
- Bounded commands: no unbounded process added; `d0646` E1 ran under `./zn run --time 30`.
- Regressions and Overrides: `d0646` has `Overrides: none` and modifies no promoted acceptance spec.
- Mutants: `mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- Comprehension goldfish: F1 (`overrides-pinned.spec.luau` edited during execution) and F2 (`z-nile/go/` edited in `c0631` commit `76b15786e2`) both broke prior commitments during the post-`c0524` rebase.
- Evidence verification: `./zn trace R0316 --check`, `bash z-nile/check.sh --affected`, `./zn check d0646`, `./zn check c0631`, and `./zn promote-check R0316` all reproduced here.
- Code simplification: nothing to flag.
- Unreviewed design (`d0646`, `risk: normal`, emergent, no `design-review-NNN.md`): judged against Design mode checks 0–12 — Problem, Non-goals, Solution, Design, E1 experiment, `Overrides: none`, and AC1–AC4 are coherent and well-scoped; build-time guesses G1–G3 in `d0646/guesses.md` have recorded evidence in `d0646.md`'s Verification log and do not shrink scope (awaiting `./zn approve d0646` before landing). No `Level:` raise warranted.

## Judged criteria (final mode)
None: neither d0646 nor c0631 has a Judged criterion.

Verdict: changes
