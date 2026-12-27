# Trace: R0539

Commit: b3e4680dfc7bf67cdf6c66daafc73aa1a68719a0

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0807:P1: Three promoted lineup invariance specs (`z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau`, `z-nile/tests/acceptance/c0500/promoted-specs.spec.luau`, and `z-nile/tests/acceptance/c0500/tooling-specs.spec.luau`) use a `swapAgyBlock(raw, block)` helper that splices synthetic pre-catalog model IDs into `[clis.agy]` while leaving any `[catalog]` section and `offers = [...]` lines intact, causing `guardutil.Config` to reject them once `f0421` adds `[catalog]` and per-CLI `offers`. | `.trackers/z-nile/issues/active/c0807/c0807.md:37` | `.trackers/z-nile/issues/active/c0807/check.sh:34` | none |
| c0807:S1: Update `swapAgyBlock` in all three specs to strip any `[catalog]` section and `offers = ...` lines before splicing the synthetic `agy` block, declare `Overrides` for those three promoted specs, and add a red-before-fix Go acceptance test verifying all three pass against both a fixture `.models.toml` with a minimal `[catalog]`/`offers` and the real `.models.toml` while leaving `f0661/narrowed.spec.luau` unmodified. | `.trackers/z-nile/issues/active/c0807/c0807.md:37`, `.trackers/z-nile/issues/active/c0807/c0807.md:194` | `.trackers/z-nile/issues/active/c0807/check.sh:34`, `.trackers/z-nile/issues/active/c0807/check.sh:36` | none |
| c0807:AC1: `swapAgyBlock` in all three specs (`c0494/lineup-invariants.spec.luau`, `c0500/promoted-specs.spec.luau`, `c0500/tooling-specs.spec.luau`) strips any `[catalog]`/`[catalog.*]` section and any single- or multi-line `[clis.<cli>].offers` entry (including line-1 `[catalog]` and quoted bracket markers) so swapped outputs pass `guardutil.Parse`/`guardutil.Config` (and `c0494`'s four checks on `swapped` + `grok-4.6`), while `sameFamily` and `missingUltra` fail for their real invariant reasons rather than catalog or offers errors. | `.trackers/z-nile/issues/active/c0807/c0807.md:37`, `.trackers/z-nile/issues/active/c0807/c0807.md:136` | `.trackers/z-nile/issues/active/c0807/check.sh:34` | none |
| c0807:AC2: `swapAgyBlock` leaves output byte-for-byte identical to the original splice on today's `.models.toml`, preserves missing-`[clis.agy]` and missing-`[activities.*]` assertions, does not strip misplaced `offers` inside `[clis.<cli>.review]`, and leaves `z-nile/tests/acceptance/f0661/narrowed.spec.luau` substrings intact. | `.trackers/z-nile/issues/active/c0807/c0807.md:138` | `.trackers/z-nile/issues/active/c0807/check.sh:36` | none |
| c0807:AC3: `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau`, `z-nile/tests/acceptance/c0500/promoted-specs.spec.luau`, and unmodified `z-nile/tests/acceptance/f0661/narrowed.spec.luau` pass under `env ZN_LUAU_SPECS=run lune run tests/run`. | `.trackers/z-nile/issues/active/c0807/c0807.md:203` | `.trackers/z-nile/issues/active/c0807/check.sh:38` | none |
| c0807:AC4: None. | `.trackers/z-nile/issues/active/c0807/c0807.md:217` | `.trackers/z-nile/issues/active/c0807/check.sh:38` | none |
| c0807:AC5: None. | `.trackers/z-nile/issues/active/c0807/c0807.md:220` | `.trackers/z-nile/issues/active/c0807/check.sh:38` | none |

## Source files

| file | claims |
|---|---|
