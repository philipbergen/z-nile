# decisions

## D1 | design | 2026-12-27 | Keep --pool-max alongside new --max-workers
- Trigger: choice
- Choice: Add --max-workers to znlive serve while keeping --pool-max unchanged and refusing both together
- Alternatives: Rename --pool-max to --max-workers; drop --max-workers and reuse --pool-max only; add --max-workers alongside --pool-max
- Pros: Satisfies captured Solution verbatim; keeps promoted f0616 acceptance specs green with zero Overrides; refuses ambiguous dual flags
- Cons: Two flag names configure the same limit on znlive serve
- Ref: none

## D2 | design | 2026-12-27 | DefaultMaxWorkers as function plus pure ResolveMaxWorkers
- Trigger: choice
- Choice: Replace const DefaultMaxWorkers=8 with func DefaultMaxWorkers() int and pure func ResolveMaxWorkers(raw string) (int, error)
- Alternatives: Mutable package-level var DefaultMaxWorkers = runtime.NumCPU(); keep parsing inline in serve.go and pool.go
- Pros: Immutable exported API; single pure parser shared by testpool.New and livecmd/serve.go matching zz-arch rule 4
- Cons: Slightly more code than a single package-level var
- Ref: none

## D3 | design | 2026-12-27 | Honor ZN_POOL_MAX_WORKERS in testpool.New, serve, and DaemonEnv
- Trigger: choice
- Choice: Read ZN_POOL_MAX_WORKERS in both testpool.New (when MaxWorkers<=0) and livecmd/serve.go (when no flag is set), allowlist it in where.DaemonEnv, and strip it in testpool.SanitizeSpecEnv
- Alternatives: Read env var only in livecmd/serve.go; do not add to where.DaemonEnv
- Pros: Direct Go callers, znlive serve, and autostarted daemons all honor ZN_POOL_MAX_WORKERS consistently; sandboxed specs cannot see host tuning
- Cons: Adds one env var to DaemonEnv allowlist and strippedSpecVars
- Ref: none

## D4 | design | 2026-12-27 | Scope --max-workers to znlive serve on any state dir
- Trigger: choice
- Choice: Bind --max-workers only when op==serve and allow it on both default and named --dir daemons while keeping --pool-max named-dir only
- Alternatives: Add --max-workers to optsState.bind for all ops; restrict --max-workers to named --dir only
- Pros: Prevents unrelated ops from silently accepting --max-workers; lets operators tune the default daemon via CLI; preserves f0616 named-dir guard on --pool-max
- Cons: Slightly asymmetric restriction between --max-workers and --pool-max
- Ref: none
