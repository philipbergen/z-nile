# Idea review 001

## Findings

- F1: Solution bullet 2 ("verifies refusal both when that variable is unset and when it is set in the process environment") is underspecified and appears to conflict with Non-goal 1 ("does not alter ... the production behavior of live-root resolution"): under current production behavior, `ResolveInProcessLiveDir` only refuses `<dir>` when it matches `<ZN_LIVE_ROOT>/.cache/live`, not when `ZN_LIVE_ROOT` is set to an unrelated root (which is why the test currently fails). Either drop the extra "when it is set" clause so the fix is the smallest one that isolates the variable, or state explicitly that `ZN_LIVE_ROOT` is set to match the target state directory being refused.

## Verdict

revise
