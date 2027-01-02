# decisions

## D1 | design | 2027-01-02 | Clean-sweep rename with exact historical exclusions and zero shims
- Trigger: choice
- Choice: Rename every live PICKMAN_* environment variable, prefix, and split literal in z-nile/ and scripts/hooks/post-steps.sh to ZN_* with zero compatibility shims, preserving only frozen snapshots, historical lesson narratives, historical merge-base hunk scripts (c0441/narrow.py, c0720/pin_overrides.py), negative checks for removed vars, and two local Luau constants.
- Alternatives: Keep dual PICKMAN_*/ZN_* compatibility shims indefinitely; split into multi-raft waves (Go, shell/Luau, specs); rewrite historical narratives and hunk scripts too.
- Pros: Single atomic cutover avoids multi-round digest-pin churn (Q3 Option A), leaves zero legacy env surface for external zn users, and keeps historical records accurate (Q2 Option A).
- Cons: Large mechanical diff (~343 files) requiring careful guard updates, digest updates, and active-raft sequencing.
- Ref: G2, G5

## D2 | design | 2027-01-02 | Preserve ZN_TEST_POOL and ZN_TEST_GO outside ZN_TEST_* prefix rules
- Trigger: guess
- Choice: Exclude existing ZN_TEST_POOL and ZN_TEST_GO from both z-nile/lib/fence.sh's renamed ZN_TEST_* signal-jail refusal and z-nile/go/internal/livecmd/client.go's collectFenceEnv forwarding while keeping all other ZN_TEST_* (including ZN_TEST_POOL_WORKER and ZN_TEST_SCRATCH_BASE) and ZN_FENCE_* failing closed.
- Alternatives: Rename ZN_TEST_POOL and ZN_TEST_GO to another prefix; drop the ZN_TEST_* wildcard refusal in favor of a fixed allow/deny list.
- Pros: Zero collision with existing ZN_TEST_POOL=off/on and ZN_TEST_GO callers, keeps unknown ZN_TEST_* variables failing closed, and keeps scope strictly on PICKMAN_* variables.
- Cons: Adds an explicit two-variable carve-out in fence.sh and livecmd/client.go that must be pinned by tests.
- Ref: G2, G5

## D3 | design | 2027-01-02 | Sequence after active PICKMAN_* rafts and pre-declare their promoted tests
- Trigger: guess
- Choice: Depend on current active rafts R0622 (c0516) and R0621 (f0767) alongside the eight landed dependencies, and pre-declare their soon-to-be-promoted acceptance test paths on Touched modules and Overrides:.
- Alternatives: Land c0691 immediately and force R0621/R0622 to rebase and adapt their sequestered tests; exempt active rafts' promoted tests from AC1.
- Pros: Prevents breaking active rafts mid-flight and avoids AC1 vs Overrides deadlock when they land before c0691 executes.
- Cons: c0691 waits until R0621 and R0622 land before zn ready accepts it.
- Ref: G1, G3, G4

## D4 | design | 2027-01-02 | Migrate c0691 acceptance suite to stdlib Go and update Go znguards
- Trigger: choice
- Choice: Replace legacy Luau acceptance specs with stdlib Go acceptance/c0691_test.go (one TestC0691ACn_ per AC, run via pickman_signal_jail -- go test), update z-nile/go/internal/znguards alongside fencerules.luau (removing dead ALLOWED entries for check.sh and c0613), and update done/{f0630,c0782,d0856}/check.sh digests via c0782.
- Alternatives: Keep the old December 2026 Luau acceptance specs; omit znguards or done check.sh digest updates.
- Pros: Satisfies c0720 Go-acceptance and c0665 black-box rules, keeps Go and Luau guard suites consistent, eliminates fencerules ALLOWED pollution for c0691, and keeps c0812 and narrowed-godview-mock-pins green.
- Cons: Requires updating three done check.sh digest lines under c0782's strict ValidateDoneCheckDigest guard.
- Ref: G5

## D5 | design | 2027-01-02 | Sequence after R0630/R0629, document prepared backlog handling, and isolate C0691_ZN/.cache fixtures
- Trigger: guess
- Choice: Add active d0887 (R0630) and f0890 (R0629) to depends_on with pre-declared acceptance/gocache paths, distinguish draft vs prepared backlog items (f0892, f0889, f0874, f0876, c0260) in Existing work, and update c0691/check.sh + acceptance/c0691_test.go to build ./cmd/zn under .cache/ via C0691_ZN and root all test fixtures in <top>/z-nile/.cache/.
- Alternatives: Omit d0887/f0890 or block on all prepared backlog tickets; keep ambient ZN_GO_BIN/ZN_PREBUILT_ZN preference and t.TempDir() in system temp.
- Pros: Avoids active-raft AC1/Overrides deadlocks, ensures AC2 always tests the checkout's own compiled ./cmd/zn binary even when ambient ZN_PREBUILT_ZN is set, and keeps standalone go test fixtures strictly inside .cache/ behind the fence sentinel.
- Cons: Adds two active dependencies (R0630, R0629) and compiles ./cmd/zn once per AC2 run (~2s).
- Ref: G6
