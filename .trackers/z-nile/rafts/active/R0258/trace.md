# Trace: R0258

Commit: c985b11834e2ea3570c47dc6764cc03832750f41

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0539:P1: The promoted spec `z-nile/tests/acceptance/c0488/done-cas-skip.spec.luau` asserts three times, in its AC4 case, that the done gate runs `--affected --base {forkBase}`, which defect d0535 will stop doing. | .trackers/z-nile/issues/active/c0539/c0539.md:20 (Problem), .trackers/z-nile/issues/active/c0539/c0539.md:31 (Short note Problem) | .trackers/z-nile/issues/active/c0539/check.sh:8 (AC1 runs the spec case "AC4: blast-radius advances (same project, arcade downstream, shared pin) re-gate with --base forkBase and catch break") | none |
| c0539:S1: The three AC4 assertions accept the done gate command whether or not it carries `--base <forkBase>`, requiring only that it starts with `--affected`, so the spec passes on main today and after d0535 lands. | .trackers/z-nile/issues/active/c0539/c0539.md:26 (Solution), .trackers/z-nile/issues/active/c0539/c0539.md:32 (Short note Change) | .trackers/z-nile/issues/active/c0539/check.sh:8 (AC1 runs the spec case "AC4: blast-radius advances (same project, arcade downstream, shared pin) re-gate with --base forkBase and catch break") | none |
| c0539:AC1: z-nile/tests/acceptance/c0488/done-cas-skip.spec.luau | .trackers/z-nile/issues/active/c0539/c0539.md:46 (Acceptance criteria), .trackers/z-nile/issues/active/c0539/c0539.md:43 (Test plan) | .trackers/z-nile/issues/active/c0539/check.sh:8 (AC1 runs the spec case "AC4: blast-radius advances (same project, arcade downstream, shared pin) re-gate with --base forkBase and catch break") | none |

## Source files

| file | claims |
|---|---|
