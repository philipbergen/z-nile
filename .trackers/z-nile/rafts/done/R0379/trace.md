# Trace: R0379

Commit: 4ac0b0b12cabfdf23dc6f06b2f16dd8787875224

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0599:P1: Narrow z-nile/tests/acceptance/c0560/{docs,hook,poll-fixture}.spec.luau and z-nile/tests/acceptance/c0585/{docs,monitor}.spec.luau so they stay green before and after f0598 replaces the inline bash approval-monitor poll loop in AGENTS.md and z-nile/skills/zz-rules/SKILL.md with ./zn approve --wait. | .trackers/z-nile/issues/active/c0599/c0599.md:46 | .trackers/z-nile/issues/active/c0599/check.sh:20 | none |
| c0599:AC1: `z-nile/tests/acceptance/c0560/{docs,hook,poll-fixture}.spec.luau` accept both inline bash and `./zn approve --wait` while preserving all unretired boundary, placement, hook, and fixture assertions under whole-file `@tests/lib/pin` pins. | .trackers/z-nile/issues/active/c0599/c0599.md:48 | .trackers/z-nile/issues/active/c0599/check.sh:20 | none |
| c0599:AC2: `z-nile/tests/acceptance/c0585/{docs,monitor}.spec.luau` accept both inline bash and `./zn approve --wait` while preserving `AGENTS.md` `Processes:`, `zz-test` `Bounded commands`, and deadline/arm/exit-code/non-self-approval checks under whole-file `@tests/lib/pin` pins. | .trackers/z-nile/issues/active/c0599/c0599.md:59 | .trackers/z-nile/issues/active/c0599/check.sh:22 | none |
| c0599:AC3: Only the five declared `c0560`/`c0585` promoted specs change; `AGENTS.md`, `z-nile/skills/zz-rules/SKILL.md`, `z-nile/skills/zz-test/SKILL.md`, `z-nile/go/`, and all other promoted acceptance specs stay untouched. | .trackers/z-nile/issues/active/c0599/c0599.md:21 | .trackers/z-nile/issues/active/c0599/check.sh:24 | none |
| c0599:AC4: All five narrowed specs and `z-nile/tests/acceptance/c0524/overrides-guard.spec.luau` pass live under `ZN_LUAU_SPECS=run lune run tests/run`. | .trackers/z-nile/issues/active/c0599/c0599.md:125 | .trackers/z-nile/issues/active/c0599/check.sh:26 | none |
| c0599:AC5: none | .trackers/z-nile/issues/active/c0599/c0599.md:149 | .trackers/z-nile/issues/active/c0599/check.sh:20 | none |
| c0599:AC6: none | .trackers/z-nile/issues/active/c0599/c0599.md:152 | .trackers/z-nile/issues/active/c0599/check.sh:20 | none |

## Source files

| file | claims |
|---|---|
