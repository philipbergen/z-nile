# Trace: R0274

Commit: a0eae44db50b14963fc60a1393d9d68d913def00

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0572:P1: Raise [dispatch] tool_seconds from 900 to 2400 and stall_seconds from 300 to 900 in .models.toml and models.luau defaults so long gates/reviews do not falsely stall | .trackers/z-nile/issues/active/c0572/c0572.md:27-28, .trackers/z-nile/issues/active/c0572/c0572.md:56-74 | .trackers/z-nile/issues/active/c0572/check.sh:12-14, .trackers/z-nile/issues/active/c0572/acceptance/dispatch-timeouts.spec.luau:60 :: root .models.toml sets [dispatch] stall_seconds = 900 and tool_seconds = 2400 while preserving auto_merge and all other tables | .models.toml:15-17, z-nile/engine/models.luau:128-130, z-nile/go/internal/cmd/guardutil/models.go:19-20 |
| c0572:AC1: root `.models.toml`, `z-nile/engine/models.luau`, and `z-nile/go/internal/cmd/guardutil/models.go` set dispatch `stall_seconds = 900` and `tool_seconds = 2400` (keeping `auto_merge = ["prep", "raft"]` and all other tables intact) with `guardutil` Go tests passing | .trackers/z-nile/issues/active/c0572/c0572.md:56-68, .trackers/z-nile/issues/active/c0572/c0572.md:122 | .trackers/z-nile/issues/active/c0572/check.sh:12, .trackers/z-nile/issues/active/c0572/acceptance/dispatch-timeouts.spec.luau:80 :: models.luau and guardutil/models.go default constants match 900 and 2400 and guardutil Go tests verify SettingsOf defaults and overrides; also runs the root .models.toml case in the same spec | .models.toml:15-17, z-nile/engine/models.luau:34, z-nile/engine/models.luau:128-130, z-nile/go/internal/cmd/guardutil/models.go:19-20, z-nile/go/internal/cmd/guardutil/guardutil_test.go:269-290 |
| c0572:AC2: overridden promoted specs (`z-nile/tests/acceptance/c0117/models.spec.luau`, `z-nile/tests/acceptance/c0474/pin-scope.spec.luau`) and `z-nile/tests/tooling/models-pin.spec.luau` preserve all unaffected assertions under whole-file `@tests/lib/pin` checks with zero undeclared promoted-spec edits | .trackers/z-nile/issues/active/c0572/c0572.md:69-74, .trackers/z-nile/issues/active/c0572/c0572.md:109-111, .trackers/z-nile/issues/active/c0572/c0572.md:123 | .trackers/z-nile/issues/active/c0572/check.sh:13 (runs overrides-pinned.spec.luau case "c0117/models.spec.luau, c0474/pin-scope.spec.luau, and models-pin.spec.luau preserve unaffected assertions under whole-file pin checks") | .models.toml:15-17, z-nile/engine/models.luau:128-130 |
| c0572:AC3: updated promoted specs (`c0117/models`, `c0474/pin-scope`), `models-pin`, and `c0500` root-model-swap specs (`promoted-specs`, `tooling-specs`, `isolated-pins`) all pass | .trackers/z-nile/issues/active/c0572/c0572.md:50, .trackers/z-nile/issues/active/c0572/c0572.md:108, .trackers/z-nile/issues/active/c0572/c0572.md:124 | .trackers/z-nile/issues/active/c0572/check.sh:14, z-nile/tests/tooling/models-pin.spec.luau:62 (also runs promoted specs c0117/models.spec.luau, c0474/pin-scope.spec.luau, and c0500/{promoted-specs,tooling-specs,isolated-pins}.spec.luau) | .models.toml:15-17, z-nile/engine/models.luau:128-130, z-nile/go/internal/cmd/guardutil/models.go:19-20, z-nile/go/internal/cmd/guardutil/guardutil_test.go:269-290 |
| c0572:AC4: none | .trackers/z-nile/issues/active/c0572/c0572.md:126-127 (vacuous - empty Judged criteria section; not a criterion, derived from "none") | .trackers/z-nile/issues/active/c0572/check.sh:16 (vacuous - empty Judged criteria section; not a criterion, derived from "none") | .models.toml:15 (vacuous - empty Judged criteria section; not a criterion, derived from "none") |
| c0572:AC5: none | .trackers/z-nile/issues/active/c0572/c0572.md:129-130 (vacuous - empty Observed criteria section; not a criterion, derived from "none") | .trackers/z-nile/issues/active/c0572/check.sh:16 (vacuous - empty Observed criteria section; not a criterion, derived from "none") | .models.toml:15 (vacuous - empty Observed criteria section; not a criterion, derived from "none") |

## Source files

| file | claims |
|---|---|
| .models.toml | c0572:P1, c0572:AC1, c0572:AC2, c0572:AC3 |
| z-nile/engine/models.luau | c0572:P1, c0572:AC1, c0572:AC2, c0572:AC3 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | c0572:P1, c0572:AC1, c0572:AC3 |
| z-nile/go/internal/cmd/guardutil/models.go | c0572:P1, c0572:AC1, c0572:AC3 |

Specs and watch files changed (counted as tests/watches by `trace`, not source files): `z-nile/tests/acceptance/c0117/models.spec.luau` (lines 104–105, declared on `c0572` `Overrides:`, serves `c0572:P1`, `c0572:AC2`, `c0572:AC3`), `z-nile/tests/acceptance/c0474/pin-scope.spec.luau` (lines 68–73, declared on `c0572` `Overrides:`, serves `c0572:P1`, `c0572:AC2`, `c0572:AC3`), and `z-nile/tests/tooling/models-pin.spec.luau` plus `z-nile/tests/tooling/models-pin.watch.txt` (lines 137–141, serves `c0572:P1`, `c0572:AC2`, `c0572:AC3`).
