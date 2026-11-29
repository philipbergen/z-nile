# Refute 001

- F1: fixed: the skip rule reads the dispatcher's trail (`autospend.dispatchFiled`) and, under `ZN_DISPATCH=1`, the author's own stages are not written (`autospend.writes`; guess G3); consequences: sum equals the session; rows and spec cases added.
- F2: fixed: marks carry per-file totals, the row is the delta (`autospend.delta`); new file from 0, shrunk file unmeasured; consequences: mark format has a totals field, covered by the delta and two-row-sum cases.
- F3: fixed: each `model design-review` closes the open span (round 1 as `prep` piece, later as `design-refute-NNN`), pieces fold into one `prep` row at `status prepared`; consequences: calling twice writes nothing; mutant rows added.
- F4: fixed: raft triggers named (`raft-review`, `design-answer --for <R-id>`, `status <R-id> prepared`), shared over members with the measure on the lowest id (`autospend.shareRaft`); consequences: refold member lists follow `cmd.spend`'s existing share.
- F5: fixed: Overrides now name `d0415/dispatch.spec.luau:190,192`, `c0117/docs.spec.luau:91,94` and `c0116`; the search is recorded; consequences: none, c0466 is a chore narrowing its own overrides.
- F6: fixed: added wiring spec (AC6) pinning each call site, pure specs for every new rule, and rows with mutants; the CLI fixtures are listed for the executor, red first. The prototype is not built: rows other than wiring stay `reasoned`; consequences: none.
- F7: fixed: the prep row counts `prepStats` paths against the merge base, working tree and untracked (`autospend.prepCount`); consequences: later edits uncounted, stated.
- F8: fixed: marks are their own `mark` line kind that `fold` keeps and `stageOf` ignores; consequences: buffer.luau is a touched module with the age rule stated.
- F9: fixed: negative needles added for z-raft, zz-rules and z-design step 6, and the finish case is named AC4; consequences: none.
- F10: fixed: the affected run leaves out the green guard specs, a refusal or wait is printed under `static`, the `doneGate` call corrected, `zn-help` is `./zn --help`; consequences: preflight.leftOver, label and skip added with cases.
- F11: fixed: the main checkout prints `spend: not recorded (main checkout: ...)`; consequences: pinned by the wiring spec and a fixture case.
