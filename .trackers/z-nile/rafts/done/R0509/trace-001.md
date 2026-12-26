# Trace: R0509

Commit: a95c65c87e7d93446141912d9240858cc33aa901

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0786:P1: Narrow f0630 god.sidepane-talk mock assertion so f0432 can go live | .trackers/z-nile/issues/active/c0786/c0786.md:42 | .trackers/z-nile/issues/active/c0786/check.sh:54 (TestAC1_SidepaneTalkMockOrLive) | z-nile/tests/acceptance/f0630/godview.test.mjs:609 |
| c0786:AC1: godview.test.mjs AC8 accepts live non-empty god.sidepane-talk with no mock marker, rejects empty/unregistered/wrong-owner/stray-mock slots, and keeps the other five sidepane slots strict mocks | .trackers/z-nile/issues/active/c0786/c0786.md:42 | .trackers/z-nile/issues/active/c0786/check.sh:54 (TestAC1_SidepaneTalkMockOrLive) | z-nile/tests/acceptance/f0630/godview.test.mjs:609 |
| c0786:AC2: f0630/godview.test.mjs AC8 passes on unmodified z-nile/app | .trackers/z-nile/issues/active/c0786/c0786.md:69 | .trackers/z-nile/issues/active/c0786/check.sh:56 (run_ac8_on_app) | z-nile/tests/acceptance/f0630/godview.test.mjs:609 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0786:P1, c0786:AC1, c0786:AC2 |
