---
title: A run's config reaches every helper, not the module's defaults
when: both
tags: [config, defaults, call-site, specs]
check: Does any function reached from an entry point that takes a config still read the module's default table, and is there a spec whose config differs from the defaults in every field that is read?
---
When a module takes a config at its entry point, every helper that entry point reaches reads that config. None of them reads the module-level default table.

**Why:** R0144, final-review-001 F2 (2026-11-30): `Classic.new(seed, config)` took a config, but `waveDepth`, `reloadTicks`, `startWave`, the revive, `alienFire` and TwoPlayer's wave pause read `Classic.CONFIG`. With `firstDepth = 96` wave 1 started at 96 and restarted at 120 after a revive; a 5-tick reload still fired at tick 48. Every spec passed, because every spec's config was a copy of the defaults, so the two sources could not be told apart.

**How to apply:** when you add or use a config parameter, grep the module and its callers for the default table's name and pass the run's config to each helper instead. Write one spec whose config changes every field that is read, and see it fail before the fix. It is the build-side half of `zz-test/pin-call-site-arguments`.
