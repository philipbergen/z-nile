# Trace: R0514

Commit: a481f4bf33fbac130f42b06ddf44c619b521049f

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0750:P1: Maintain an automatically updated AI-generated didactic description for each tributary |  |  |  |
| f0750:AC1: tributary-describe generates, caches under .cache/tributary-descriptions/, prints descriptions, hits cache on unchanged state, invalidates on ticket change, and regenerates with --force |  |  |  |
| f0750:AC2: --project and --tributary scope generation and output, --json emits structured entries, --help exits 0, and malformed/missing tributaries.toml or bad flags fail closed |  |  |  |
| f0750:AC3: cache hash ignores volatile claim-stamp phrase churn, LLM failures preserve existing cache, corrupt cache recovers, and symlinked cache files fail closed |  |  |  |
| f0750:AC4: zn land and rebalance-tributaries --apply trigger non-blocking refresh quietly, skip unsorted and preview-only runs, and succeed cleanly on LLM failure |  |  |  |
| f0750:AC5: zn done triggers non-blocking refresh for landed raft tributaries quietly without delaying or failing the landing |  |  |  |
| f0750:AC6: nativeGoCommands registers tributary-describe sorted and duplicate-free, wave_d1/main/stateutil wire and document it, and go vet, sigguard, TestNativeGoCommands, and TestAfterTheCutoverEveryCommandIsGo pass |  |  |  |
| f0750:AC7: none |  |  |  |
| f0750:AC8: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_d1.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/land/land.go |  |
| z-nile/go/internal/cmd/land/staged.go |  |
| z-nile/go/internal/cmd/rebalance/rebalance.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
| z-nile/go/internal/cmd/tributarydesc/cache.go |  |
| z-nile/go/internal/cmd/tributarydesc/collect.go |  |
| z-nile/go/internal/cmd/tributarydesc/generate.go |  |
| z-nile/go/internal/cmd/tributarydesc/refresh.go |  |
| z-nile/go/internal/cmd/tributarydesc/tributarydesc.go |  |
| z-nile/go/internal/cmd/tributarydesc/tributarydesc_test.go |  |
| z-nile/go/internal/tributarydesc/tributarydesc.go |  |
| z-nile/go/internal/tributarydesc/tributarydesc_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
