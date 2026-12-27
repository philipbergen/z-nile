# decisions

## D1 | design | 2026-12-27 | Numbered exchange markdown files with SHA-256 seal
- Trigger: choice
- Choice: Store each message as NNN-<kind>.md in .cache/dispatch/<id>/exchange/ with SHA-256 digests in state.json sealed
- Alternatives: Single append-only exchange.jsonl without seal; unsealed markdown files
- Pros: Matches c0260 capture-record contract and detects casual tampering or symlinks
- Cons: More small files (capped at 999) and requires --forget-exchange recovery if damaged
- Ref: none

## D2 | design | 2026-12-27 | Black-box Go acceptance tests in package c0256_test
- Trigger: choice
- Choice: Write one black-box TestACn function per Checked AC running compiled zn inside throwaway git fixtures
- Alternatives: Copy z-nile/go per AC to import unexported symbols; keep legacy Luau acceptance specs
- Pros: Complies with c0720 Go-only and c0665 black-box rules; works pre- and post-promotion with zero helper coupling
- Cons: Compiles zn once per AC run (~1-2s with shared build cache)
- Ref: none

## D3 | design | 2026-12-27 | Pass caller directory via guardutil.Env.CallerDir
- Trigger: choice
- Choice: Add CallerDir string to guardutil.Env populated in cmd/zn/wave_d1.go waveEnv
- Alternatives: Export a new ZN_HERE env var from zn; join relative --answer-file to ZN_TOP/ZN_CWD
- Pros: Resolves relative --answer-file both inside and outside the checkout without leaking new env vars to fence.sh or child CLIs
- Cons: Requires adding one struct field to guardutil.Env
- Ref: none

## D4 | implementation | 2026-12-27 | Seed step-mode state.json in TestAC3 fLink fixture
- Trigger: guess
- Choice: Seed mode=step step=z-design state.json (no sealed) in fLink subtest
- Alternatives: Change dispatch retry default when state.json is absent to step mode instead of chain mode
- Pros: Preserves symlink refusal and exchange-forgotten-* invariants while matching sibling TestAC1/AC2/AC3 subtests without altering production retry default
- Cons: Modifies one fixture line under acceptance/dispatch_exchange_test.go (requires final reviewer Acceptance audit)
- Ref: G1
