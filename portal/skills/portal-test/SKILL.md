---
name: portal-test
extends: pickman-test
description: How portal's start place is tested - from portal's home, with pickman's spec tiers and helpers, and which of them portal has. Read with zz-test (the gate, check.sh, the guards) before writing a portal spec.
---

# Testing (portal)

This is portal's half of testing. The gate, the runner, `check.sh` files, sequestration, the affected-spec selector and the repository guards are z-nile's, in the zz-test skill, and bind here too. The spec tiers, the shape of a spec and the simulation harness are pickman's, in `pickman/skills/pickman-test/SKILL.md`: read it.

## Running portal's specs
Specs run from portal's home, `portal/`: `cd portal && lune run tests/run -- tests/unit/Foo`, or `portal/check.sh` for portal's whole gate. Every path in pickman-test is relative to the project's home, so for portal it is relative to `portal/`, where `portal/.luaurc` points `@tests`, `@logic`, `@shared` and `@portal_scripts` at portal's own folders and `@arcade` at the library's `src/shared` (`../arcade/src/shared`). The assertions (`@tests/lib/t`) and `renamed` are the shared ones, re-exported from `portal/tests/lib/`.

## What portal has
- `tests/meta/architecture.spec.luau` runs pickman's structural rules from this home (the pickman-arch rules, on `portal/src`).
- `tests/meta/fence.spec.luau` proves the run is guarded and jailed to `portal/.cache`, as pickman's does.
- `tests/meta/home.spec.luau` checks this home against the home rule (z-nile/README.md, A project's home), so a missing file or a wrong setting fails its gate.
- `scripts/` is the experience's Beta publish (c0210): `experience.json` is its manifest (the two places, Portal and Games), `scripts/lib/experience` its reader and `scripts/lib/beta` the plan; `deploy-beta`, `runtime-test --place <name>` and `cicd` run from this home. Their promoted specs are this home's and pickman's (pickman's `.luaurc` points `@pickman_scripts` here). `tests/runtime/games/` holds the shared game place's runtime scripts (pickman-test, the runtime row).
- `tests/runtime/portal/` holds the portal start place's real-server runtime scripts (f0209), run from `portal/` with `lune run scripts/runtime-test -- --place Portal <version>` (and by `scripts/cicd` on merge). Each script returns `"PASS"`, is strict Luau, requires nothing, and reads `game` via `getfenv()`. A change that renames a module, remote, or `Players` property checked by `structure.luau` updates it in the same change; only the full gate and `cicd` run `f0209`'s built-place specs for such a change.
- A tier folder (`tests/unit/<Feature>`, `contract`, `scenario`, `place`) appears with its first spec. The helpers `sim` and `fakeengine` are pickman's (`pickman/tests/lib/`): a portal spec never requires another home's helper. One that needs a helper asks for its move into the shared harness (`z-nile/tests/lib/`), as c0185 did for `place` (`tests/lib/place.luau` re-exports it, and `tests/place/library.spec.luau` is this home's place tier).

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
