---
name: invaders-test
extends: pickman-test
description: How invaders's game is tested - from invaders's home, with pickman's spec tiers and helpers, and which of them invaders has. Read with zz-test (the gate, check.sh, the guards) before writing a invaders spec.
---

# Testing (invaders)

This is invaders's half of testing. The gate, the runner, `check.sh` files, sequestration, the affected-spec selector and the repository guards are z-nile's, in the zz-test skill, and bind here too. The spec tiers, the shape of a spec and the simulation harness are pickman's, in `pickman/skills/pickman-test/SKILL.md`: read it.

## Running invaders's specs
Specs run from invaders's home, `invaders/`: `cd invaders && lune run tests/run -- tests/unit/Foo`, or `invaders/check.sh` for invaders's whole gate. Every path in pickman-test is relative to the project's home, so for invaders it is relative to `invaders/`, where `invaders/.luaurc` points `@tests`, `@logic` and `@shared` at invaders's own folders and `@arcade` at the library's `src/shared` (`../arcade/src/shared`). The assertions (`@tests/lib/t`) and `renamed` are the shared ones, re-exported from `invaders/tests/lib/`.

## What invaders has
- `tests/meta/architecture.spec.luau` runs pickman's structural rules from this home (the pickman-arch rules, on `invaders/src`).
- `tests/meta/fence.spec.luau` proves the run is guarded and jailed to `invaders/.cache`, as pickman's does.
- `tests/meta/home.spec.luau` checks this home against the home rule (z-nile/README.md, A project's home), so a missing file or a wrong setting fails its gate.
- A tier folder (`tests/unit/<Feature>`, `contract`, `scenario`, `place`) appears with its first spec. The helpers `sim` and `fakeengine` are pickman's (`pickman/tests/lib/`): a invaders spec never requires another home's helper. One that needs a helper asks for its move into the shared harness (`z-nile/tests/lib/`), as c0185 did for `place` (`tests/lib/place.luau` re-exports it, and `tests/place/library.spec.luau` is this home's place tier).

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
