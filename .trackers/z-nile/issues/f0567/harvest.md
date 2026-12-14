# Harvest

- design-review-001 F1 (erred zz-test, upstream z-design): one-off: fixture in webauthn_e2e_test.go used wrong TOML headers, expected exit 0 from zn explain before explainer.html existed, and omitted template/owner_env seeding
- design-review-001 F2 (erred z-design): z-design/run-the-other-rafts-specs
- design-review-001 F3 (erred zz-test, upstream z-design): one-off: synthetic click helper in app-passkey-approvals.test.mjs skipped checking rendered buttons before clicking, omitted the 403 case, and did not separate #/approvals list vs #/approvals/<id> walk routes
- design-review-001 F4 (erred z-design): one-off: WebAuthn design omitted FlagED extension map parsing, Chromium extra clientDataJSON fields, attestationObject CBOR contract, and single-winner /enrol/finish serialization
- design-review-001 F5 (erred zz-arch, upstream z-design): one-off: design omitted counterMu serialization and fail-closed corruption/pruning on signer-counters.json, FIFO overflow eviction at 64 challenges, and boundcmd valued flags for signer
- design-review-002 F1 (erred z-design, upstream zz-review): one-off: runScenario in app-passkey-approvals.test.mjs called LiveApp.install(box) from a separate vm scope instead of evaluating live.js inside box with timers, window listeners, route/hash hooks, and response .text()
- design-review-003 F1 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-003 F2 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
