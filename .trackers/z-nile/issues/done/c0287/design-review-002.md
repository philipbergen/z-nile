# Review 002: c0287 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0287` (base `24eec3063`, `origin/main` `64c77c591`): `c0287.md`, `check.sh`, `acceptance/fakecli_dead_modes_test.go`, `experiments/affected.txt`, `design-review-001.md`, `design-refute-001.md`, `harvest.md`; capture `8577a496d` (`./zn capture c0287`, no marker) plus `Scope decision (user, 2026-12-21)`; `z-nile/tests/lib/fakecli.luau`, `z-nile/tests/lib/fencerules.luau`, `z-nile/tests/acceptance/c0279/pins.sh`, `z-nile/tests/acceptance/c0279/fakecli-modes.expected`, `taste.md`, `z-nile/README.md`.

Round 1 check (`design-review-001.md` / `design-refute-001.md`): all seven round-1 findings (F1–F7) targeted the pre-re-scope Luau-spec design (`acceptance/slow.sh`, `experiments/mutants.sh`, merge-base golden diffs, `within`/`free` helpers, and the deleted `c0117` specs). Following `Scope decision (user, 2026-12-21)`, the design was replaced with a 24-line deletion in `z-nile/tests/lib/fakecli.luau` and a Go acceptance test (`acceptance/fakecli_dead_modes_test.go`), so F1–F7 are closed/superseded without regression: `./zn promote-check c0287` (including `repo-fence`) passes, `./zn check c0287` fails cleanly on AC1 only (all 7 dead modes reported) and passes AC2 and AC3, `git grep` confirms zero callers of the 7 removed modes outside `fakecli.luau`, and all 7 line ranges in `c0287.md` match `z-nile/tests/lib/fakecli.luau` exactly (24 lines total).

### F1 [low] Stray author draft note left under `Affected specs` in `c0287.md`
Where: `.trackers/z-nile/issues/c0287/c0287.md:326`
Evidence: Line 326 reads `(Wait — fix the 2 typos and complete the last 17 lines of affected specs from \`experiments/affected.txt\` in a follow-up edit! I caught \`c0617\` and the truncated tail right away.)`. Diffing the fenced `Affected specs` block against `experiments/affected.txt` confirms the list is already complete (all 228 entries plus the new Go acceptance test), so the note is a leftover reminder from an earlier edit.
Critique: Leaves a confusing self-addressed TODO in the prepared design document that an executor or human reviewer will waste time checking. The tempting fix is to ignore it because the list above is already right.
Consequences: none
Recommendation: Delete line 326 of `c0287.md`.
Erred: z-design
Upstream: none

Verdict: approve
