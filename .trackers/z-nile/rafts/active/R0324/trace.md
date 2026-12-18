# Trace: R0324

Commit: d0e9a070b66d9307f000c0b8fe24fdee7ce1e461

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0637:P1: Narrow surviving promoted acceptance specs (z-nile/tests/acceptance/c0522/cmd-dispatch.spec.luau, z-nile/tests/acceptance/c0522/parity-cmds.spec.luau, z-nile/tests/acceptance/c0552/parity-cmds.spec.luau, z-nile/tests/acceptance/c0467/slim-skills.spec.luau, z-nile/tests/acceptance/c0117/docs.spec.luau) so status-stamp, unblocked-provenance, spend.d, and skill-doc phrasing assertions accept either legacy origin/main + spend.d storage or f0617 refs/zn/state/* storage while keeping behavioral contracts pinned (sequence after c0524 where c0522/cmd-dispatch.spec.luau overlaps). | .trackers/z-nile/issues/active/c0637/c0637.md:31-43, .trackers/z-nile/issues/active/c0637/c0637.md:54-67 | .trackers/z-nile/issues/active/c0637/check.sh:12 (runs `narrowed.spec.luau`'s five per-spec whole-file pin cases `c0522/cmd-dispatch.spec.luau accepts the host preparing stamp on bare main or refs/zn/state/status while preserving the host isolation assertions` through `c0117/docs.spec.luau accepts the zn-dispatch worktree row or refs/zn/state/spend for dispatcher spend while preserving the other doc pins` plus `no undeclared promoted acceptance spec is changed and runtime engine, Go or skill sources stay untouched`), .trackers/z-nile/issues/active/c0637/check.sh:14 (runs all five narrowed specs) | none |
| c0637:AC1: The five remaining status/spend specs match their whole-file narrowed pins with zero undeclared promoted-spec or runtime edits. | .trackers/z-nile/issues/active/c0637/c0637.md:31-37, .trackers/z-nile/issues/active/c0637/c0637.md:59-67 | .trackers/z-nile/issues/active/c0637/check.sh:12 (runs `narrowed.spec.luau`'s five per-spec whole-file `pin.digest`/`pin.joined`/`pin.without` cases and `no undeclared promoted acceptance spec is changed and runtime engine, Go or skill sources stay untouched`) | none |
| c0637:AC2: The five narrowed status/spend specs pass on today's tooling. | .trackers/z-nile/issues/active/c0637/c0637.md:27, .trackers/z-nile/issues/active/c0637/c0637.md:36, .trackers/z-nile/issues/active/c0637/c0637.md:51 | .trackers/z-nile/issues/active/c0637/check.sh:14 (runs every case of `z-nile/tests/acceptance/{c0522/cmd-dispatch,c0522/parity-cmds,c0552/parity-cmds,c0467/slim-skills,c0117/docs}.spec.luau`) | none |
| c0637:AC3: none | .trackers/z-nile/issues/active/c0637/c0637.md:126 (not a criterion; the vacuous `none` under `### Judged` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0637/check.sh:22 (vacuous: no Judged criterion exists to test) | none |
| c0637:AC4: none | .trackers/z-nile/issues/active/c0637/c0637.md:129 (not a criterion; the vacuous `none` under `### Observed` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0637/check.sh:22 (vacuous: no Observed criterion exists to test) | none |

## Source files

| file | claims |
|---|---|

Promoted specs narrowed by this stack (counted as tests rather than source files by `./zn trace`):
- `z-nile/tests/acceptance/c0522/cmd-dispatch.spec.luau` (lines 228-239): `c0637:P1`, `c0637:AC1`, `c0637:AC2`
- `z-nile/tests/acceptance/c0522/parity-cmds.spec.luau` (lines 282-292): `c0637:P1`, `c0637:AC1`, `c0637:AC2`
- `z-nile/tests/acceptance/c0552/parity-cmds.spec.luau` (lines 235-250): `c0637:P1`, `c0637:AC1`, `c0637:AC2`
- `z-nile/tests/acceptance/c0467/slim-skills.spec.luau` (lines 83-90): `c0637:P1`, `c0637:AC1`, `c0637:AC2`
- `z-nile/tests/acceptance/c0117/docs.spec.luau` (lines 234-239): `c0637:P1`, `c0637:AC1`, `c0637:AC2`
