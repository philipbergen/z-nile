# Harvest: c0300

- design-review-001 F1: z-design/next-run-reads-a-killed-rewrite
- design-review-001 F2: zz-arch/change-keys-survive-clean-rebases
- design-review-001 F3: z-design/spec-design-correspondence
- design-review-001 F4: z-design/instructions-runnable-where-they-run
- design-review-001 F5: z-design/design-the-execution-window
- design-review-001 F6: z-design/restated-rules-move-together
- note prep's E6: a dispatched session's broker and git wrapper reach every fixture a spec builds (d0355): zz-test/specs-set-host-markers-explicitly
- design-review-002 F1 (erred z-design): one-off: round 2 caught KeepsSubjects relaxing the whole layer instead of excluding only stateutil.IsRecordPath when SettleRebaseStop ran
- design-review-002 F2 (erred z-design): one-off: round 2 caught AC2 testing only a single-file empty commit instead of also a partially emptied two-file commit whose count does not drop
- design-review-002 F3 (erred z-design): one-off: round 2 caught continueRun naming nonexistent st.Issue and relying on count-only Emptied under --empty=keep
