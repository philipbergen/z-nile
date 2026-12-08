# harvest
- design-review-001 F1 (erred z-design, upstream z-idea): z-idea/split-designs-name-each-owner
- design-review-001 F2 (erred z-design): one-off: Wave B in-process host execution initially called c0520 publish/gitx/projects without threading sanitized Env and RemoteWords; fixed by adding backwards-compatible Env/RemoteWords extensions and black-box hostile process-env tests
- design-review-001 F3 (erred z-design): one-off: Wave B design referenced unexported c0547 guardutil/model/checkdesign helpers and duplicated audit provenance/rework readers; fixed by adding those packages to Touched modules with exact exported signatures and unifying canonical pure readers in guardutil
- design-review-001 F4 (erred z-design): one-off: Wave B design omitted TodayLocal/TodayUTC distinction, boardrefresh LivePoke wrapper, StopActiveRaft LiveReleaseUnit, and cliFail vs engineErr stderr rule; fixed in stateutil and command package specs
- design-review-001 F5 (erred zz-test, upstream z-design): zz-test/source-pins-name-what-the-design-names
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: Wave B cmd-dispatch.spec.luau used frozen hostWithEngine ZN_CACHE, placeholder-only fence.sh/templates, empty HOME hiding rokit Lune under ZN_MEASURED=1, jailed /bin/ps tests, and unreset SIGHUP; fixed across cmd-dispatch.spec.luau and check.sh and verified with live E5 execution probes
- design-review-003 F1 (erred zz-test, upstream zz-review): zz-test/jail-reach-proved-by-a-real-run
