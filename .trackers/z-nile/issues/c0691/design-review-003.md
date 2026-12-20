# Review 003: c0691 (design mode)
Inputs: HEAD 5fd097dfcd80948a47fd63f4fc8fc6e9e865b47d (stage base 0f5a64321e5a0604de8fe2f85addbb6605d3ef8e); capture c57b3178fbf9c1b2f1a46c44f16bc175b7d1819c; `design-review-002.md`; `design-refute-002.md`; staged files `.cache/plumbing/c0691/.trackers/z-nile/issues/c0691/{c0691.md,check.sh,guesses.md,harvest.md,acceptance/runtime-behavior.spec.luau}`

Round-2 answers verified with zero remaining defects:
- **F1 (accepted)**: `acceptance/runtime-behavior.spec.luau` Case 4 now keeps the unstubbed `runJail` for `"env ZN_TEST_POOL=off ZN_TEST_GO=1 lune run tests/run -- tests/x.spec.luau"` and all 6 bare/`env`-prefixed refused cases, and adds `runJailUnjailed` (`uEnv.ZN_TEST_POOL = "off"`, stubbing `_pickman_signal_jail_outer_confined() { return 1; }` and `_pickman_signal_jail_sandbox_exec() { return 0; }` after `source "$1"`) for bare `"ZN_TEST_POOL=off ZN_TEST_GO=1 lune run tests/run -- tests/x.spec.luau"` so it exercises `fence.sh:666`. Re-verified directly inside `lune run tests/run` on macOS against a renamed `fence.sh` prototype (`2 passed, 0 failed, 1 spec files`), re-verified `fencerules.NAMES` (renamed `PICKMAN_` -> `ZN_`) hits only `ZN_TEST_FENCE` and `ZN_FENCE_` (matching `c0691.md`'s `ALLOWED` entry) with `@example.invalid` commit identities only, and verified `E6` records the bounded command and passing result.
- **F2 (accepted)**: `resolveZnBin(): string` in `acceptance/runtime-behavior.spec.luau:23-34` checks non-empty `ZN_GO_BIN`, then non-empty `ZN_PREBUILT_ZN`, then `{TOP}/.cache/bin/zn` (asserting `fs.isFile`) and is used in both Case 2 (`:156`) and Case 3 (`:189`). Verified inside `lune run tests/run` with a custom `ZN_GO_BIN` (`1 passed, 0 failed, 1 spec files`), plus `stylua --check`, `selene` (0 errors/warnings/parse errors), `luau-lsp analyze` (0 errors), `./zn check-design c0691` (exit 0), and `harvest.md` attribution matching `design-review-002.md`.

No findings.

Verdict: approve
