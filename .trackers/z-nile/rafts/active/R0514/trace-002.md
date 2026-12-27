# Trace: R0514

Commit: 36d5f6f8c4713c9eb2c7508f8fcbe8ac650eb3c0

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0750:P1: Maintain an automatically updated AI-generated didactic description for each tributary | .trackers/z-nile/issues/active/f0750/f0750.md:37 | .trackers/z-nile/issues/active/f0750/check.sh:67 | z-nile/go/internal/cmd/tributarydesc/tributarydesc.go:127 |
| f0750:AC1: tributary-describe generates, caches under .cache/tributary-descriptions/, prints descriptions, hits cache on unchanged state, invalidates on ticket change, and regenerates with --force | .trackers/z-nile/issues/active/f0750/f0750.md:66 | .trackers/z-nile/issues/active/f0750/check.sh:67 | z-nile/go/internal/cmd/tributarydesc/tributarydesc.go:226 |
| f0750:AC2: --project and --tributary scope generation and output, --json emits structured entries, --help exits 0, and malformed/missing tributaries.toml or bad flags fail closed | .trackers/z-nile/issues/active/f0750/f0750.md:51 | .trackers/z-nile/issues/active/f0750/check.sh:68 | z-nile/go/internal/cmd/tributarydesc/collect.go:23 |
| f0750:AC3: cache hash ignores volatile claim-stamp phrase churn, LLM failures preserve existing cache, corrupt cache recovers, and symlinked cache files fail closed | .trackers/z-nile/issues/active/f0750/f0750.md:100 | .trackers/z-nile/issues/active/f0750/check.sh:69 | z-nile/go/internal/tributarydesc/tributarydesc.go:187 |
| f0750:AC4: zn land and rebalance-tributaries --apply trigger non-blocking refresh quietly, skip unsorted and preview-only runs, and succeed cleanly on LLM failure | .trackers/z-nile/issues/active/f0750/f0750.md:92 | .trackers/z-nile/issues/active/f0750/check.sh:70 | z-nile/go/internal/cmd/tributarydesc/refresh.go:103 |
| f0750:AC5: zn done triggers non-blocking refresh for landed raft tributaries quietly without delaying or failing the landing | .trackers/z-nile/issues/active/f0750/f0750.md:95 | .trackers/z-nile/issues/active/f0750/check.sh:71 | z-nile/go/internal/cmd/done/done.go:1502 |
| f0750:AC6: nativeGoCommands registers tributary-describe sorted and duplicate-free, wave_d1/main/stateutil wire and document it, and go vet, sigguard, TestNativeGoCommands, and TestAfterTheCutoverEveryCommandIsGo pass | .trackers/z-nile/issues/active/f0750/f0750.md:52 | .trackers/z-nile/issues/active/f0750/check.sh:72 | z-nile/go/cmd/zn/commands.go:90 |
| f0750:AC7: none | .trackers/z-nile/issues/active/f0750/f0750.md:216 | .trackers/z-nile/issues/active/f0750/check.sh:67 | z-nile/go/internal/cmd/tributarydesc/tributarydesc.go:127 |
| f0750:AC8: none | .trackers/z-nile/issues/active/f0750/f0750.md:219 | .trackers/z-nile/issues/active/f0750/check.sh:67 | z-nile/go/internal/cmd/tributarydesc/tributarydesc.go:127 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0750:AC6 |
| z-nile/go/cmd/zn/commands_test.go | f0750:AC6 |
| z-nile/go/cmd/zn/main.go | f0750:AC6 |
| z-nile/go/cmd/zn/wave_d1.go | f0750:AC6 |
| z-nile/go/internal/cmd/done/done.go | f0750:AC5 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0750:AC6 |
| z-nile/go/internal/cmd/land/land.go | f0750:AC4 |
| z-nile/go/internal/cmd/land/staged.go | f0750:AC4 |
| z-nile/go/internal/cmd/rebalance/rebalance.go | f0750:AC4 |
| z-nile/go/internal/cmd/stateutil/render.go | f0750:AC6 |
| z-nile/go/internal/cmd/tributarydesc/cache.go | f0750:AC1, f0750:AC3 |
| z-nile/go/internal/cmd/tributarydesc/collect.go | f0750:AC1, f0750:AC2 |
| z-nile/go/internal/cmd/tributarydesc/generate.go | f0750:AC1, f0750:AC3 |
| z-nile/go/internal/cmd/tributarydesc/refresh.go | f0750:AC4, f0750:AC5 |
| z-nile/go/internal/cmd/tributarydesc/tributarydesc.go | f0750:P1, f0750:AC1, f0750:AC2, f0750:AC3 |
| z-nile/go/internal/cmd/tributarydesc/tributarydesc_test.go | f0750:AC1, f0750:AC2, f0750:AC3, f0750:AC4, f0750:AC5 |
| z-nile/go/internal/tributarydesc/tributarydesc.go | f0750:P1, f0750:AC1, f0750:AC2, f0750:AC3, f0750:AC4 |
| z-nile/go/internal/tributarydesc/tributarydesc_test.go | f0750:AC1, f0750:AC2, f0750:AC3, f0750:AC4 |
| z-nile/tests/lib/cachepaths.luau | f0750:AC1, f0750:AC6 |
