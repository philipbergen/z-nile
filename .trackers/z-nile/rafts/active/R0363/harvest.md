# Harvest: R0363

- final-review-001 F1 (erred zz-execute): one-off: `stagegate.Audit` replaced `c0702`'s empty-main check without running promoted `./zn check c0702`; fixed in `33a00f749` by adding `(*audit.GitTree).HasEntries()` and restoring the empty-main check
- final-review-001 F2 (erred zz-execute, upstream z-design): z-design/confirmations-bind-what-they-confirm
- final-review-001 F3 (erred zz-test): one-off: moving `parseLSTreeZ` from `stagegate` to `audit` dropped `TestParseLSTreeZStrictValidation` and `TestOpenTreeSymlinkAndSubdirAndCache` lacked real symlinks; fixed in `33a00f749`
