# Trace: R0409

Commit: 409a275366bae0413c5b4fdae6dda191588545ac

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0409:P1: c0246/paths AC5 plants DEFAULT.PROJECT.JSON and expects Rojo to load it as default.project.json, which holds only on a case-insensitive filesystem (macOS); on Linux Rojo never finds it, so the case fails though the home rule is right |  |  |  |
| c0409:AC1: `c0246/paths.spec.luau` probes `fs.isFile` for `src/four/Sub/default.project.json` (expecting 1 on case-insensitive disks, 0 and no `src/four/Sub/` line on case-sensitive disks), keeps the other four nested-project assertions unconditional, and carries `-- c0409 override:`. |  |  |  |
| c0409:AC2: `c0246/paths.spec.luau` passes on this host. |  |  |  |
| c0409:AC3: acceptance folder is Go-only and `gofmt`-clean, and `repo-fence.spec.luau` passes. |  |  |  |
| c0409:AC4: None. |  |  |  |
| c0409:AC5: OC1: Run `ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0246/paths.spec.luau` once from `z-nile/` on a real case-sensitive Linux filesystem and confirm AC5 passes with `caseInsensitive == false` (0 lines for `src/four/Sub/`). |  |  |  |

## Source files

| file | claims |
|---|---|
