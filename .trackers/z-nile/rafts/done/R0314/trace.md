# Trace: R0314

Commit: 8cf1591d619d9bdeaf635902dacab368dd79b4d2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0636:P1: Narrow promoted acceptance specs (c0053/commands-claim, c0053/commands-prep, c0116/claims, c0116/docs, c0116/issue-design, c0116/plan-cli, c0116/recombine, c0522/new-status-close, c0552/record-spend) so status-stamp, claim, unblocked, and spend assertions accept either legacy origin/main + spend.d storage or f0617 refs/zn/state/* storage while keeping behavioral contracts pinned. | .trackers/z-nile/issues/active/c0636/c0636.md:44-50, .trackers/z-nile/issues/active/c0636/c0636.md:52-61 | .trackers/z-nile/issues/active/c0636/check.sh:12 (runs `narrowed.spec.luau` cases `c0053/commands-claim.spec.luau accepts origin/main or refs/zn/state/status stamps and refusal wording while preserving unaffected assertions` through `c0552/record-spend.spec.luau reads prep and raft spend rows from spend.d or refs/zn/state/spend while preserving refusal and row-format assertions`), .trackers/z-nile/issues/active/c0636/check.sh:14 (runs the nine narrowed specs) | none |
| c0636:AC1: All nine promoted status/claim/spend specs match their whole-file narrowed pins with zero undeclared promoted-spec or runtime edits. | .trackers/z-nile/issues/active/c0636/c0636.md:31-33, .trackers/z-nile/issues/active/c0636/c0636.md:52-61 | .trackers/z-nile/issues/active/c0636/check.sh:12 (runs `narrowed.spec.luau`'s nine per-spec whole-file pin cases and `no undeclared promoted acceptance spec is changed and runtime engine or skill sources stay untouched`) | none |
| c0636:AC2: The nine narrowed promoted status/claim/spend specs pass on today's tooling. | .trackers/z-nile/issues/active/c0636/c0636.md:26-27, .trackers/z-nile/issues/active/c0636/c0636.md:42 | .trackers/z-nile/issues/active/c0636/check.sh:14 (runs every case of the nine narrowed specs under `z-nile/tests/acceptance/{c0053,c0116,c0522,c0552}/`) | none |
| c0636:AC3: none | .trackers/z-nile/issues/active/c0636/c0636.md:133 (not a criterion; the vacuous `none` under `### Judged` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0636/check.sh:26 (vacuous: no Judged criterion exists to test) | none |
| c0636:AC4: none | .trackers/z-nile/issues/active/c0636/c0636.md:136 (not a criterion; the vacuous `none` under `### Observed` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0636/check.sh:26 (vacuous: no Observed criterion exists to test) | none |

## Source files

| file | claims |
|---|---|

Promoted specs narrowed by this stack (counted as tests rather than source files by `./zn trace`):
- `z-nile/tests/acceptance/c0053/commands-claim.spec.luau` (lines 25-43, 78-99, 131, 148-170): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0053/commands-prep.spec.luau` (lines 25-70, 101-119, 134-136, 251-259): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0116/claims.spec.luau` (lines 45-98, 109, 118, 358-370, 391-403, 421-424, 687-703): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0116/docs.spec.luau` (lines 41-47): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0116/issue-design.spec.luau` (lines 25-72, 121-130, 150-151, 163-166): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0116/plan-cli.spec.luau` (lines 41-54, 131-136): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0116/recombine.spec.luau` (lines 45-98, 109, 118, 231-249, 339-351): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0522/new-status-close.spec.luau` (lines 303-323): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
- `z-nile/tests/acceptance/c0552/record-spend.spec.luau` (lines 22-52, 303-306, 336-339): `c0636:P1`, `c0636:AC1`, `c0636:AC2`
