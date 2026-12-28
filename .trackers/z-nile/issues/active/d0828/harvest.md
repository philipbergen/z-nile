# Harvest

- escape rework 1 (erred z-idea): one-off: rough capture identified the issue/raft dispatch dir mismatch without checking that `measure.tsv` is also keyed by issue ID
- escape rework 1 (erred z-design): one-off: `c0248` and `f0459` did not test committing an issue-level `review-NNN.md` from an interactive multi-model session
- escape rework 1 (erred zz-execute): one-off: `b05858cc9f` ported `modelguard.go` keeping raft-ID-only lookup while `dispatch.recordFinalReview` buffered issue-level rows under the issue ID
- design-review-001 F1 (erred z-design): one-off: checked any line of append-only `filed.log` and omitted `state.ID == issue` in the first draft; tightened to last filed line and `ID == issue`
- design-review-001 F2 (erred z-design): one-off: matched `AddedReview`'s `??`/`A `/`AM` first-match contract instead of `commit.go`'s `R`/`C` rename-in and single-review-per-commit semantics
- design-review-001 F3 (erred z-design): one-off: ran red-first `zn check` without tightening `wrong phase build`'s refusal anchors or recording a separate synthetic stub-fixture sanity check (`E4`)
- design-review-001 F4 (erred z-design): one-off: deferred creating `explainer.html` until after round 1 instead of generating it before round 1
- design-review-001 F5 (erred z-design, upstream z-idea): one-off: left `reworks:` blank on a defect that explicitly reworks merged `c0248`
- design-review-001 F6 (erred z-design): one-off: missed `O_NOFOLLOW|O_NONBLOCK` + byte cap and `cli.MainRoot`; see note below for `zz-arch/read-cache-as-untrusted-input`
- note design-review-001 F6 untrusted cache read (erred zz-arch): zz-arch/read-cache-as-untrusted-input
