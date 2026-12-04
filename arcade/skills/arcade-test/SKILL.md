---
name: arcade-test
extends: pickman-test
description: How arcade's library is tested - from arcade's home, with pickman's spec tiers and helpers, and which of them arcade has. Read with zz-test (the gate, check.sh, the guards) before writing a arcade spec.
---

# Testing (arcade)

This is arcade's half of testing. The gate, the runner, `check.sh` files, sequestration, the affected-spec selector and the repository guards are z-nile's, in the zz-test skill, and bind here too. The spec tiers, the shape of a spec and the simulation harness are pickman's, in `pickman/skills/pickman-test/SKILL.md`: read it.

## Running arcade's specs
Specs run from arcade's home, `arcade/`: `cd arcade && lune run tests/run -- tests/unit/Foo`, or `arcade/check.sh` for arcade's whole gate. Every path in pickman-test is relative to the project's home, so for arcade it is relative to `arcade/`, where `arcade/.luaurc` points `@tests`, `@logic` and `@shared` at arcade's own folders and `@arcade` at the library's `src/shared` (`../arcade/src/shared`). The assertions (`@tests/lib/t`) and `renamed` are the shared ones, re-exported from `arcade/tests/lib/`.

## What arcade has
- `tests/meta/architecture.spec.luau` runs pickman's structural rules from this home (the pickman-arch rules, on `arcade/src`).
- `tests/meta/fence.spec.luau` proves the run is guarded and jailed to `arcade/.cache`, as pickman's does.
- `tests/meta/home.spec.luau` checks this home against the home rule (z-nile/README.md, A project's home), so a missing file or a wrong setting fails its gate.
- A tier folder (`tests/unit/<Feature>`, `contract`, `scenario`, `place`) appears with its first spec. The helpers `sim` and `fakeengine` are pickman's (`pickman/tests/lib/`): a arcade spec never requires another home's helper. One that needs a helper asks for its move into the shared harness (`z-nile/tests/lib/`), as c0185 did for `place` (`tests/lib/place.luau` re-exports it, and `tests/place/library.spec.luau` is this home's place tier).

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
