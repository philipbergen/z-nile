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
