# Trace: R0309

Commit: d3229c1dce027972806105e715fca865d584da2f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0635:P1: Narrow the four legacy quota cases in z-nile/tests/acceptance/c0117/dispatch-cli.spec.luau that assert no fallback CLI starts while fallbacks are configured, so f0612 can enable automatic cross-CLI quota fallback while keeping main green. | .trackers/z-nile/issues/active/c0635/c0635.md:55-60 | .trackers/z-nile/issues/active/c0635/check.sh:12, .trackers/z-nile/issues/active/c0635/check.sh:14 (runs `narrowed.spec.luau` case `c0117/dispatch-cli.spec.luau narrows its four quota blocks with PATH isolation and primary-attempt history indexing while preserving unaffected assertions` and narrowed `c0117/dispatch-cli.spec.luau`) | none |
| c0635:AC1: `c0117/dispatch-cli.spec.luau` and `c0282/dispatch.spec.luau` match the whole-file narrowed pins with zero undeclared promoted-spec or runtime edits. | .trackers/z-nile/issues/active/c0635/c0635.md:52, .trackers/z-nile/issues/active/c0635/c0635.md:54-62 | .trackers/z-nile/issues/active/c0635/check.sh:12 (runs `narrowed.spec.luau` cases `c0117/dispatch-cli.spec.luau narrows its four quota blocks with PATH isolation and primary-attempt history indexing while preserving unaffected assertions`, `c0282/dispatch.spec.luau exhausts grok on quota during r1 before switching to script for r2 while preserving provenance assertions`, and `no undeclared promoted acceptance spec is changed and runtime engine sources stay untouched`) | none |
| c0635:AC2: The narrowed `c0117/dispatch-cli.spec.luau` and `c0282/dispatch.spec.luau` pass on today's dispatcher. | .trackers/z-nile/issues/active/c0635/c0635.md:35, .trackers/z-nile/issues/active/c0635/c0635.md:48-51 | .trackers/z-nile/issues/active/c0635/check.sh:14 (runs all 24 cases of `z-nile/tests/acceptance/c0117/dispatch-cli.spec.luau` and all 4 cases of `z-nile/tests/acceptance/c0282/dispatch.spec.luau`) | none |
| c0635:AC3: none | .trackers/z-nile/issues/active/c0635/c0635.md:112 (not a criterion; vacuous `none` under `### Judged` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0635/check.sh:17 (vacuous: no Judged criterion exists to test) | none |
| c0635:AC4: none | .trackers/z-nile/issues/active/c0635/c0635.md:115 (not a criterion; vacuous `none` under `### Observed` from which `./zn trace` derives a row) | .trackers/z-nile/issues/active/c0635/check.sh:17 (vacuous: no Observed criterion exists to test) | none |

## Source files

| file | claims |
|---|---|

Promoted specs narrowed by this stack (counted as tests rather than source files by `./zn trace`):
- `z-nile/tests/acceptance/c0117/dispatch-cli.spec.luau` (lines 91-108, 328-343, 494-500, 577-587, 648-658): `c0635:P1`, `c0635:AC1`, `c0635:AC2`
- `z-nile/tests/acceptance/c0282/dispatch.spec.luau` (lines 123-128): `c0635:AC1`, `c0635:AC2`
