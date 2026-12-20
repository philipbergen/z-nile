# Harvest: c0702

- design-review-001 F1 (erred z-design): one-off: folded Tree code into existing audit.go so no new non-test Go file is added and reran ./zn affected across all touched paths (zz-rules/exhaustive-lists-name-new-things lives under zz-rules rather than z-design)
- design-review-001 F2 (erred zz-test, upstream z-design): zz-test/check-scripts-copy-trees-outside-the-repo
- design-review-001 F3 (erred zz-test, upstream z-design): one-off: specified exact fail-closed refusal strings and immediate error checks in stagegate.Audit and switched TestC0702AC3 to a warmup + timed allowlist plus same-commit check
- design-review-001 F4 (erred zz-test, upstream z-design): one-off: added explicit rafts, legacy-name, no-document, D dir removal, T symlink typechange, and empty-main cases and switched reference export to trackerstate.LegacyCounters()
- design-review-001 F5 (erred z-design): one-off: dry-ran tests/tooling/repo-fence.spec.luau in a throwaway clone and recorded E5 (zz-test/dry-run-promoted-specs-under-the-guard-scan lives under zz-test rather than z-design)
- design-review-001 F6 (erred z-design): one-off: specified trailing-slash normalization, eager deduplicated dirs, sequential scanItemsTree, lowercase-before-dedup OIDs, and strict -z truncation checks
- design-review-002 F1 (erred zz-review): one-off: replaced vacuous done-acceptance deletion test with clean-main sole-file deletion of c0010/c0010.md so stale dirs entries trigger a new no-document error (zz-test/no-vacuous-pass lives under zz-test rather than zz-review)
- design-review-002 F2 (erred z-design): one-off: added missing f0480/version.spec.luau line to Affected specs and updated Confirmed overrides to drop tree.go and name batch.go
