# Trace: R0246

Commit: 0d39e7363cc82041833a65cd3a1d1a4ca865865c

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0525:P1: Two promoted acceptance specs (`z-nile/tests/acceptance/f0399/land.spec.luau` and `z-nile/tests/acceptance/f0465/rework-code.spec.luau`) assert pre-f0512 staging and approval-landing behavior and will fail after f0512 (optimistic staging before approval and automatic done-on-approve) lands. | .trackers/z-nile/issues/active/c0525/c0525.md:30 | .trackers/z-nile/issues/active/c0525/check.sh:13; .trackers/z-nile/issues/active/c0525/check.sh:14 | none |
| c0525:S1: Narrow `z-nile/tests/acceptance/f0399/land.spec.luau` (recording `c0010`'s late build guess before approving `c0025`, allowing `work next R0010` before staging to return `wait` or `stage`, and allowing the final `c0010` re-approval to either land `R0010` directly or leave it for `done R0010`) and `z-nile/tests/acceptance/f0465/rework-code.spec.luau` (allowing `work next R0010` before staging to return `wait` or `stage`, and allowing the final `c0020` re-approval to either land `R0010` directly or clear the wait to `done`) so both pass on current `main` and after f0512 lands. | .trackers/z-nile/issues/active/c0525/c0525.md:31 | .trackers/z-nile/issues/active/c0525/check.sh:13; .trackers/z-nile/issues/active/c0525/check.sh:14 | none |
| c0525:AC1: `tests/acceptance/f0399/land.spec.luau` passes on current `main` with the narrowed assertions | .trackers/z-nile/issues/active/c0525/c0525.md:31 | .trackers/z-nile/issues/active/c0525/check.sh:13 | none |
| c0525:AC2: `tests/acceptance/f0465/rework-code.spec.luau` passes on current `main` with the narrowed assertions | .trackers/z-nile/issues/active/c0525/c0525.md:31 | .trackers/z-nile/issues/active/c0525/check.sh:14 | none |

## Source files

| file | claims |
|---|---|
