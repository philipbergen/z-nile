# Trace: R0560

Commit: a9fcc72cdc998fae25ae928cdb9dfbaffa8d36b9

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0816:P1: Scale znlive testpool DefaultMaxWorkers from runtime.NumCPU() and remove hardcoded MaxWorkersLimit=16 cap (plus ZN_POOL_MAX_WORKERS override) | .trackers/z-nile/issues/active/c0816/c0816.md:39 | .trackers/z-nile/issues/active/c0816/check.sh:55 | z-nile/go/internal/testpool/types.go:309, z-nile/go/internal/testpool/pool.go:185, z-nile/go/internal/livecmd/opts.go:32, z-nile/go/internal/livecmd/livecmd.go:147, z-nile/go/internal/livecmd/serve.go:56, z-nile/go/internal/where/where.go:267 |
| c0816:AC1: testpool derives default MaxWorkers from runtime.NumCPU(), removes MaxWorkersLimit clamping, honors ZN_POOL_MAX_WORKERS when unset in Config, and rejects invalid ZN_POOL_MAX_WORKERS | .trackers/z-nile/issues/active/c0816/c0816.md:40 | .trackers/z-nile/issues/active/c0816/check.sh:55 | z-nile/go/internal/testpool/types.go:44, z-nile/go/internal/testpool/types.go:309, z-nile/go/internal/testpool/types.go:317, z-nile/go/internal/testpool/pool.go:185 |
| c0816:AC2: znlive serve defaults max_workers to runtime.NumCPU(), honors --max-workers and ZN_POOL_MAX_WORKERS (flag wins), rejects invalid or conflicting flags with exit 2, rejects --max-workers on non-serve commands, and keeps --pool-max working | .trackers/z-nile/issues/active/c0816/c0816.md:51 | .trackers/z-nile/issues/active/c0816/check.sh:57 | z-nile/go/internal/livecmd/opts.go:32, z-nile/go/internal/livecmd/livecmd.go:147, z-nile/go/internal/livecmd/serve.go:56, z-nile/go/internal/livecmd/serve.go:91, z-nile/go/internal/livecmd/serve.go:197 |
| c0816:AC3: where.DaemonEnv forwards ZN_POOL_MAX_WORKERS, testpool.SanitizeSpecEnv strips it, and no MaxWorkersLimit remains in testpool source | .trackers/z-nile/issues/active/c0816/c0816.md:66 | .trackers/z-nile/issues/active/c0816/check.sh:59 | z-nile/go/internal/where/where.go:267, z-nile/go/internal/testpool/types.go:347, z-nile/go/internal/testpool/pool.go:185 |
| c0816:AC4: existing testpool, livecmd, and where Go test suites pass with go vet and gofmt clean | .trackers/z-nile/issues/active/c0816/c0816.md:147 | .trackers/z-nile/issues/active/c0816/check.sh:61 | z-nile/go/internal/testpool/types.go:309, z-nile/go/internal/testpool/pool.go:185, z-nile/go/internal/livecmd/opts.go:32, z-nile/go/internal/livecmd/livecmd.go:147, z-nile/go/internal/livecmd/serve.go:56, z-nile/go/internal/where/where.go:267 |
| c0816:AC5: none | .trackers/z-nile/issues/active/c0816/c0816.md:162 | .trackers/z-nile/issues/active/c0816/check.sh:61 | z-nile/go/internal/testpool/types.go:309 |
| c0816:AC6: none | .trackers/z-nile/issues/active/c0816/c0816.md:165 | .trackers/z-nile/issues/active/c0816/check.sh:61 | z-nile/go/internal/testpool/types.go:309 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/livecmd/livecmd.go | c0816:P1, c0816:AC2, c0816:AC4 |
| z-nile/go/internal/livecmd/opts.go | c0816:P1, c0816:AC2, c0816:AC4 |
| z-nile/go/internal/livecmd/pool_test.go | c0816:AC2, c0816:AC4 |
| z-nile/go/internal/livecmd/serve.go | c0816:P1, c0816:AC2, c0816:AC4 |
| z-nile/go/internal/testpool/pool.go | c0816:P1, c0816:AC1, c0816:AC3, c0816:AC4 |
| z-nile/go/internal/testpool/pool_test.go | c0816:AC1, c0816:AC3, c0816:AC4 |
| z-nile/go/internal/testpool/types.go | c0816:P1, c0816:AC1, c0816:AC3, c0816:AC4 |
| z-nile/go/internal/where/where.go | c0816:P1, c0816:AC3, c0816:AC4 |
| z-nile/go/internal/where/where_test.go | c0816:AC3, c0816:AC4 |
