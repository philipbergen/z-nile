# decisions

## D1 | idea | 2026-12-27 | Machine-local scratch config over committed settings.toml
- Trigger: choice
- Choice: Read machine-local config fallback (e.g. XDG_CONFIG_HOME/zn/config.toml) with ZN_SCRATCH_DIR env override
- Alternatives: Commit scratch path in z-nile/settings.toml; rely solely on shell rc exports
- Pros: Works across running sessions immediately without restarts; safe for Linux CI and other machines
- Cons: Requires shell, Luau, and Go readers to agree on one fallback path and precedence
- Ref: none

## D2 | idea | 2026-12-27 | APFS quota-capped volume over RAM disk as default
- Trigger: choice
- Choice: Default to an auto-mounting APFS volume (/Volumes/zn-scratch, 20g quota)
- Alternatives: APFS-formatted RAM disk recreated on login; sparseimage
- Pros: Survives reboots with persistent .fseventsd/no_log, native clonefile CoW, shares container space without pinning RAM
- Cons: Writes still hit SSD (mostly cached by Unified Buffer Cache); RAM disk can remain an optional benchmark/follow-up
- Ref: none

## D3 | design | 2026-12-31 | Explicit empty ZN_SCRATCH_DIR and jail isolation bypass config fallback
- Trigger: choice
- Choice: Treat ZN_SCRATCH_DIR='' as explicit per-invocation disable and skip config.toml when PICKMAN_TEST_JAIL or PICKMAN_FENCE_SPECS=1 is set
- Alternatives: Always fall back to config.toml when ZN_SCRATCH_DIR is empty; read host config inside jailed specs
- Pros: Preserves ZN_SCRATCH_DIR= one-shot disable and keeps jailed specs isolated from host ~/.config/zn/config.toml
- Cons: Tests exercising config.toml must unset ZN_SCRATCH_DIR rather than setting it to empty
- Ref: none

## D4 | design | 2026-12-31 | Place printed sudo/diskutil planner in internal/scratch/volume.go
- Trigger: choice
- Choice: Keep scratch.go untouched and add config.go and volume.go in internal/scratch
- Alternatives: Add volume setup directly to scratch.go; create a separate package
- Pros: Preserves c0610/docs-and-guards.spec.luau no-sudo scan on scratch.go while keeping all scratch logic in one package
- Cons: Splits scratch helpers across three files in internal/scratch
- Ref: none
