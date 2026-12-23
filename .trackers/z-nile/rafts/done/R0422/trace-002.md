# Trace: R0422

Commit: ea3310fc0dfab24f6380c279c32cad815affe589

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0746:P1: The loop at `z-nile/tests/acceptance/f0630/godview.test.mjs:489-497` requires `[data-mock-of="god.outbox-approve"]` with `data-owner="f0482"`, which fails once `f0482` registers a live implementation in `[data-slot="god.outbox-approve"]`. | .trackers/z-nile/issues/active/c0746/c0746.md:21 | .trackers/z-nile/issues/active/c0746/check.sh:12 | z-nile/tests/acceptance/f0630/godview.test.mjs:495 |
| c0746:S1: In `z-nile/tests/acceptance/f0630/godview.test.mjs:489-497`, allow `god.outbox-approve` to pass either when `[data-mock-of="god.outbox-approve"]` has `data-owner="f0482"` or when `[data-slot="god.outbox-approve"]` is present and non-empty. | .trackers/z-nile/issues/active/c0746/c0746.md:27 | .trackers/z-nile/issues/active/c0746/check.sh:12 | z-nile/tests/acceptance/f0630/godview.test.mjs:495 |
| c0746:AC1: `node --test tests/acceptance/f0630/godview.test.mjs` passes with `god.outbox-approve` accepting either its `f0482` mock or a non-empty `[data-slot="god.outbox-approve"]` element. | .trackers/z-nile/issues/active/c0746/c0746.md:65 | .trackers/z-nile/issues/active/c0746/check.sh:12 | z-nile/tests/acceptance/f0630/godview.test.mjs:495 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/f0630/godview.test.mjs | c0746:P1, c0746:S1, c0746:AC1 |
