# Idea review 001

## Findings

- F1: The Problem says the controls fail "because the fixture's filter and hooks never run", but it never says why they don't run, so the cause is a claim a reader can't test. The Solution then assumes the cause is inherited git config (`GIT_CONFIG_GLOBAL` and similar), and the Non-goals fence rules out Init as the culprit on the same assumption. If the cause is in the fixture (for example, how it sets up or invokes git), the fence is wrong or the fix lands in the wrong place. "Whatever ... variables the session carries" is also open-ended: it names no concrete set of variables and no check that would show the fix holds for them.

## Verdict

revise
