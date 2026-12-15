# Trace: R0292

Commit: 308fc5e2dfbdbfe387b1220d430f7d66e1744559

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0604:P1: No zz-test lesson records the d0603 incident where TestDriveKillsGroup called real KillGroup(1) and a mutant disabling the pgid <= 1 guard executed kill(-1, SIGTERM) and terminated the owner's login session. | .trackers/z-nile/issues/active/c0604/c0604.md:30 | z-nile/tests/tooling/lesson-tests-never-fire-real-kills.spec.luau:30 (`records the d0603 incident and the injected-recorder and mutant-containment rules`) | none |
| c0604:S1: z-nile/skills/zz-test/lessons/tests-never-fire-real-kills.md exists with `cause: defect d0603` and `when: both`, teaching that tests prove destructive or machine-wide guards (`kill`, `pkill`, `launchctl`, `rm` outside the fixture) through an injected recording function rather than real syscalls and that mutant runs never execute uncontained code that signals outside their fixture. | .trackers/z-nile/issues/active/c0604/c0604.md:32 | z-nile/tests/tooling/lesson-tests-never-fire-real-kills.spec.luau:16 (`exists with cause: defect d0603, when: both, tags, and check ending in ?`) | none |
| c0604:AC1: tests/tooling/lesson-tests-never-fire-real-kills.spec.luau | .trackers/z-nile/issues/active/c0604/c0604.md:32 | .trackers/z-nile/issues/active/c0604/check.sh:12 | none |

## Source files

| file | claims |
|---|---|
