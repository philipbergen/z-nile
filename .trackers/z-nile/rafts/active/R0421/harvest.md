# Harvest: R0421

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `viaTrain` used `st.mergedOnto` instead of resolving `out.spec^1` after a clean merge-train replay; fixed with `resolveLandedBase` and regression test `TestResolveLandedBaseUsesReplayedFirstParent`
- final-review-001 F2 (erred zz-execute): one-off: `UpdateObsolescencePR` dropped `editErr` when `gh pr edit` failed with empty output; reused existing `ghErrText` helper
