# Harvest: R0234

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: init-models.spec.luau omitted agy transcript env required by f0459; fixed on branch per owner ruling (lesson prove-specs-pass-on-a-prototype folded into SKILL.md by c0456)
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: design and acceptance specs needed alignment on setup defaults and flags (lesson spec-design-correspondence folded into SKILL.md by c0456)
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: daemonSetupBackend omitted lookup/runner and ApplyContext re-scanned CLIs; fixed with shared GHLookup and ApplyContext state refresh reusing cur.CLIs
- final-review-001 F4 (erred z-design): one-off: PlanApply/ApplyContext lacked transition refusals when .trackers held an incompatible clone and left stale z-nile/settings.toml on switch to external mode
- final-review-001 F5 (erred zz-arch, upstream zz-execute): one-off: openURL ran inside client()'s 2s os.Exit timer and without an exec.CommandContext deadline
- final-review-001 F6 (erred zz-execute): one-off: POST /api/setup accepted missing Sec-Fetch-Site and trailing JSON tokens, and zn init --models under ZN_DISPATCH returned exit 4 instead of 2
- final-review-001 F7 (erred zz-arch, upstream z-design): one-off: duplicated config parser across setup helpers; consolidated into one reader (lesson one-reader-per-format folded into SKILL.md by c0456)
- final-review-001 F8 (erred zz-test, upstream zz-execute): zz-test/no-vacuous-pass
- final-review-002 F1 (erred zz-execute, upstream z-design): one-off: init-models.spec.luau fixture fix escalated for dated owner ruling and re-approval (lesson prove-specs-pass-on-a-prototype folded into SKILL.md by c0456)
- final-review-002 F2 (erred zz-execute): one-off: .su-bind-cli handler in z-nile/app/live.js parsed raw model without bindDisplayModel, dropping -<effort> suffix when switching away from claude/grok
