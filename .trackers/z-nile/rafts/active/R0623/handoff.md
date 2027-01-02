## 2026-12-31, f0808, step

### Decided and why
- Kept `z-nile/go/internal/scratch/scratch.go` untouched and put the new config parser/writer and volume planner in `config.go` and `volume.go`, preserving `c0610/docs-and-guards.spec.luau`'s no-`sudo` scan.
- Added a `scratch.ResolveDir` check in `z-nile/go/cmd/zn/live_launcher.go` for `pool-exec` so checkout `./zn live pool-exec` fails closed with exit 2 on malformed `config.toml` even before `<main>/.cache/bin/znlive` is rebuilt on `main`.
- Added read-only `PICKMAN_FENCE_` allowlist entries for `z-nile/lib/scratch.sh` and `z-nile/tests/lib/scratch.luau` in `z-nile/tests/lib/fencerules.luau` (required by `TestRepoFence` for f0808 R5) and `z-nile/go/internal/scratch/{config,volume}.go` to `z-nile/tests/tooling/live-cli.watch.txt`.
- In `z-nile/go/internal/setup/wizard.go`, EOF on stdin skips the optional macOS scratch prompt so existing non-interactive wizard tests do not mutate host config.

### Done and left
- Done: Full implementation of `f0808` (Go `internal/scratch`, `cmd/zn`, `internal/setup`, `internal/livecmd`; shell `lib/scratch.sh`, `lib/gobuild.sh`, `check.sh`; Luau `tests/lib/scratch.luau`, `tests/lib/fence.luau`; `skills/zz-test/SKILL.md`).
- Done: All 5/5 ACs of `f0808/check.sh` and the full `zn finish` static/Go test preflight passed; `R0623/1/f0808` is squashed at `7545f81ab2` (`f0808: Init scratch volume`).
- Left: Push `R0623/1/f0808` once GitHub push credentials are refreshed, run Phase 3 whole-raft `check.sh`, `zn trace R0623`, and Phase 4 final adversarial review (`zn dispatch zz-review R0623 --mode final`), then complete Phase 5.

### Key files
- `z-nile/go/internal/scratch/{config,config_test,volume,volume_test}.go`
- `z-nile/go/cmd/zn/{init,init_test,live_launcher,main}.go`
- `z-nile/go/internal/setup/wizard.go`, `z-nile/go/internal/livecmd/{pool,pool_test}.go`
- `z-nile/lib/{scratch,gobuild}.sh`, `z-nile/check.sh`
- `z-nile/tests/lib/{scratch,fence,fencerules}.luau`, `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/skills/zz-test/SKILL.md`

### Tried and failed
- `zn finish f0808` passed all 5/5 ACs and every static/Go test check, then failed on `git push` with `remote: Invalid username or token. Password authentication is not supported for Git operations. fatal: Authentication failed for 'https://github.com/philipbergen/z-nile.git/'`. Stopped immediately per credential stop condition.
