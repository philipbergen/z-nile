# Harvest: R0614

## z-design
- final-review-001 F1 (erred z-design): one-off: `explainer.html` was written before `d0881.md`'s contract text stabilized and was not re-checked with `zn explain d0881` before the prep commit.

## zz-test
- final-review-001 F2 (erred zz-test, upstream z-design): one-off: `acceptance/trackerindex_locks_test.go` copied `test@example.com` from existing `staged_test.go` instead of `@example.invalid`.
