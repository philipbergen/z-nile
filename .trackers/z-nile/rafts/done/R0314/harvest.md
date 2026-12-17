# Harvest: R0314
- final-review-001 F1 (erred z-design): one-off: a two-leg parity spec was narrowed as if both legs change storage together; deferred to f0617, which already overrides the spec
- final-review-001 F2 (erred z-design): one-off: the design's Skipped checks line overstated which narrowed specs the affected gate runs; corrected in the Verification log
- final-review-001 F3 (erred zz-test, upstream z-design): one-off: the promoted branch of a sequestered pin spec compares a digest with itself; recorded in the Verification log, a later narrowing spec should drop the self-check
