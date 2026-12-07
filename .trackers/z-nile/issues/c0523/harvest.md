# harvest

- design-review-001 F1 (erred z-design): one-off: dispatchWaveC returned early from main.go without calling refreshAfterExit0 on done exit 0 and omitted conditional embedded-lune withLuneFirst PATH setup for the 6 Lune-spawning Wave C commands; fixed in wave_c.go spec, R13, wave_c_test.go requirements, and cmd-dispatch.spec.luau
- design-review-001 F2 (erred z-design): one-off: liveemit.go dialed internal/wire directly and missed ZN_LIVE_BIN subprocess dispatch, livecmd check-fence default-dir refusal, write-op-only daemon auto-start, and process-scoped first-failure latching; fixed in G3, §1.5 liveemit.go, R5, and liveemit_test.go requirements
- design-review-001 F3 (erred zz-test, upstream z-design): zz-test/a-test-must-fail-with-the-feature-deleted
- design-review-001 F4 (erred zz-test, upstream z-design): one-off: four Wave C acceptance specs invoked goBin directly via process.exec instead of fixture.exec; replaced every repo-mutating goBin call with fixture.exec across all specs
- design-review-001 F5 (erred z-design): one-off: readycheck.go omitted the easy post-approval guesses-only drift allowance on query.CheckApproval and G2/§2.5 did not list c0522 stateutil consolidation (notably StopActiveRaft); clarified exact query.CheckApproval mapping and stateutil reuse
