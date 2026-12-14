# harvest
- final-review-001 F1 (erred z-design): one-off: E3's candidate specs were picked by hand and missed f0480/payload-cmds, which pins the old cap through a built binary; a grep for the old text over every project's tests/ lists it
- final-review-001 F2 (erred z-design): one-off: the test plan drove one of five hook refusals that spell the same number; fixed with one constant and a spec over all five
- final-review-001 F3 (erred z-design, upstream z-idea): one-off: the capture and the design stated the host's background limit without observing it; observed at final review and it holds
- final-review-001 F4 (erred zz-execute): one-off: one mutant row stood for a rule with three claims
- final-review-002 F1 (erred zz-execute): one-off: recorded a recurrence as a one-off although the review had named the lesson it repeats; added the note that cites it
- note final-review-001 F1 repeats a lesson: the override set was picked by hand instead of from what reads the changed text (erred zz-test): zz-test/no-change-claims-check-behaviour-not-the-raft-diff
- note the affected gate twice came back with c0522/cmd-dispatch red when the dispatched session's inherited 1800 s CPU limit stopped the run; the spec passes alone (erred zz-test): one-off: the cap is the dispatch session's, not this diff's; a rerun with the other specs cached passes
