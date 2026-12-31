# Trace: R0603

Commit: a55f57982b1402f34c16aad850ff88de03ff92b5

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0817:P1: Allow ZN_SCRATCH_DIR TMPDIR in repo-fence.spec.luau when fence.luau honors an external scratch volume | .trackers/z-nile/issues/active/d0817/d0817.md:63 | .trackers/z-nile/issues/active/d0817/check.sh:55 | z-nile/tests/lib/fence.luau:1624 |
| d0817:AC1: `repo-fence.spec.luau` honors validated `PICKMAN_TEST_SCRATCH_BASE` (direct and pooled, including Lua pattern characters), rejects hardcoded `/Volumes/zn-scratch/tmp` when unset or mismatched, rejects `<here>/.cache/.tmp` when external scratch is set, rejects relative or non-`/tmp` bases, and accepts `<here>/.cache/.tmp` when unset. | .trackers/z-nile/issues/active/d0817/d0817.md:78 | .trackers/z-nile/issues/active/d0817/check.sh:55 | z-nile/tests/lib/fence.luau:1624 |
| d0817:AC2: `fence.luau` unsets `ZN_SCRATCH_DIR` and any caller-supplied `PICKMAN_TEST_SCRATCH_BASE`, exports `PICKMAN_TEST_SCRATCH_BASE` only when `ZN_SCRATCH_DIR` is non-empty, and guards the pooled `znlive` path on `testpool/types.go` referencing `PICKMAN_TEST_SCRATCH_BASE`. | .trackers/z-nile/issues/active/d0817/d0817.md:72 | .trackers/z-nile/issues/active/d0817/check.sh:56 | z-nile/tests/lib/fence.luau:155 |
| d0817:AC3: `testpool` (`SanitizeSpecEnv` and `Pool.Exec`) strips `ZN_SCRATCH_DIR` and any caller-supplied `PICKMAN_TEST_SCRATCH_BASE`, and emits `PICKMAN_TEST_SCRATCH_BASE=<physScratch>/tmp` only when `ScratchBase` / `req.ScratchDir` is non-empty. | .trackers/z-nile/issues/active/d0817/d0817.md:64 | .trackers/z-nile/issues/active/d0817/check.sh:57 | z-nile/go/internal/testpool/types.go:523 |
| d0817:AC4: `repo-fence.spec.luau`, `fence.luau`, and `internal/testpool` pass `stylua --check`, `selene --quiet`, `gofmt -l`, `go vet`, and `go test -count=1 ./internal/testpool` under `pickman_signal_jail`. | .trackers/z-nile/issues/active/d0817/d0817.md:145 | .trackers/z-nile/issues/active/d0817/check.sh:58 | z-nile/go/internal/testpool/pool_test.go:229 |
| d0817:AC5: OC1: From a host terminal outside an outer macOS sandbox, run `cd z-nile && scr=$(mktemp -d) && ZN_SCRATCH_DIR="$scr" ZN_TEST_POOL=off ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/repo-fence.spec.luau && rm -rf "$scr"` and confirm the jailed `on macOS this run can write nothing in the checkout outside .cache` case passes (and repeat with `ZN_TEST_POOL=on` once `znlive` is rebuilt). | .trackers/z-nile/issues/active/d0817/d0817.md:151 | z-nile/tests/tooling/repo-fence.spec.luau:186 :: on macOS this run can write nothing in the checkout outside .cache | z-nile/go/internal/testpool/pool.go:773 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/testpool/pool.go | d0817:P1, d0817:AC3, d0817:AC4, d0817:AC5 |
| z-nile/go/internal/testpool/pool_test.go | d0817:AC3, d0817:AC4 |
| z-nile/go/internal/testpool/types.go | d0817:P1, d0817:AC3, d0817:AC4 |
| z-nile/tests/lib/fence.luau | d0817:P1, d0817:AC1, d0817:AC2, d0817:AC4 |
