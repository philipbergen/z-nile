# Harvest: R0221

- final-review-001 F1 (erred z-design, upstream z-idea): one-off: prep verified unedited .models.toml instead of mutating .models.toml against affected and grep-matched readers (candidate noted for z-design)
- final-review-001 F2 (erred zz-arch, upstream z-design): one-off: TIMEOUT_PERL lacked signal/EOF-watchdog cleanup and direct timeout/guard spec coverage (fixed in modelpreflight.luau and modelpreflight.spec.luau)
- note final-review-001 F2 limit test fails fast without the limit (erred zz-test): zz-test/a-limit-test-fails-fast-without-the-limit
- final-review-001 F3 (erred zz-test, upstream z-design): one-off: lineup-invariants.spec.luau omitted root .luaurc in its isolated fixture repo (sequestered; defer to follow-up or re-prep)
- final-review-001 F4 (erred none): one-off: origin/main moved to fc3b159ac while review ran
- final-review-002 F1 (erred zz-execute, upstream zz-test): one-off: TIMEOUT_PERL emitted a Perl compile-time STDERR warning under use warnings masking real CLI failure lines and omitted origppid parent-SIGKILL detection (fixed in modelpreflight.luau and modelpreflight.spec.luau; candidate noted for zz-execute)
