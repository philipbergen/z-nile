# Trace: R0260

Commit: 517a50651adf603882e6640c65c676cf7ba2c2b9

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0536:P1: The case "gates live /api/setup and refuses `zn app --owner` without a clean human TTY" in `z-nile/tests/acceptance/f0483/setup-web.spec.luau` fails inside an agent session, because `cleanHumanEnv` sets the agent markers to nil and a nil key does not remove a variable the child inherits. | .trackers/z-nile/issues/active/c0536/c0536.md:30 | .trackers/z-nile/issues/active/c0536/check.sh:4 | none |
| c0536:S1: Make `cleanHumanEnv` remove each agent marker from the child's inherited environment (the shared helper is the one fix point), then audit every spec under `z-nile/tests/` and each project's `tests/` that builds a human environment by calling `cleanHumanEnv` or by setting a marker key to nil, and fix each one whose child still inherits a marker, leaving the agent-case specs unchanged. | .trackers/z-nile/issues/active/c0536/c0536.md:31 | .trackers/z-nile/issues/active/c0536/check.sh:4 | none |
| c0536:AC1: `tests/acceptance/f0483/setup-web.spec.luau` passes inside an agent session | .trackers/z-nile/issues/active/c0536/c0536.md:33 | .trackers/z-nile/issues/active/c0536/check.sh:4 | none |

## Source files

| file | claims |
|---|---|
