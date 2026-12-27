# Trace: R0546

Commit: fac14025ccdf0f5476873479e454828ef4cef7e7

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0809:P1: Expand explicit directory arguments in z-nile/tests/run.luau to match zz-test and pickman-test docs | .trackers/z-nile/issues/active/c0809/c0809.md:40 | z-nile/tests/tooling/runner-dir-args.spec.luau:147 (expands a directory argument without a trailing slash; expands a directory argument with trailing slashes; runs an explicit spec file argument as before; does not fall back to the full suite for a directory with no spec files; fails on a missing non-directory path argument) | z-nile/tests/run.luau:243 |
| c0809:AC1: `tests/tooling/runner-dir-args.spec.luau` | .trackers/z-nile/issues/active/c0809/c0809.md:67 | .trackers/z-nile/issues/active/c0809/check.sh:13 | z-nile/tests/run.luau:243 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/run.luau | c0809:P1, c0809:AC1 |
