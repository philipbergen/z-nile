# Trace: R0623

Commit: 944bef33528f5258ecd22b92520f3f95eebca3c3

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0808:P1: macOS users lack a repeatable `zn init` workflow to set up, verify, and persistently configure a quota-capped APFS `no_log` scratch volume without committing machine-specific paths to the repository or restarting running sessions and `zn dispatch` workers. | .trackers/z-nile/issues/active/f0808/f0808.md:38 | .trackers/z-nile/issues/active/f0808/check.sh:52 | z-nile/go/internal/scratch/volume.go:187, z-nile/go/internal/scratch/config.go:260 |
| f0808:S1: Add macOS APFS scratch-volume setup and verification to `zn init` (including a standalone `zn init --scratch` flag) that checks `/Volumes/zn-scratch` (default `20g` quota on the boot APFS container) for `.fseventsd/no_log`, `.metadata_never_index`, user-writable `tmp/` and `go-build/` subdirectories, and size/free-space health, printing exact `diskutil`/`sudo` and remount/`fseventsd` commands for privileged steps while automatically writing only unprivileged state. | .trackers/z-nile/issues/active/f0808/f0808.md:68 | .trackers/z-nile/issues/active/f0808/check.sh:52 | z-nile/go/internal/scratch/volume.go:187, z-nile/go/cmd/zn/init.go:75, z-nile/go/internal/setup/wizard.go:196 |
| f0808:S2: Add a machine-local config fallback (e.g. `$XDG_CONFIG_HOME/zn/config.toml`, never the committed `z-nile/settings.toml`) with precedence `ZN_SCRATCH_DIR` > machine-local config > unset (`$TMPDIR`), read on every invocation by `z-nile/check.sh`, `z-nile/lib/gobuild.sh`, `z-nile/tests/lib/fence.luau`, and `zn`. | .trackers/z-nile/issues/active/f0808/f0808.md:40 | .trackers/z-nile/issues/active/f0808/check.sh:53 | z-nile/go/internal/scratch/config.go:260, z-nile/lib/scratch.sh:10, z-nile/tests/lib/scratch.luau:196 |
| f0808:AC1: `zn init --scratch` verifies a macOS APFS scratch volume (`/Volumes/zn-scratch` default, `--scratch-dir`/`--scratch-quota` overrides), writes only unprivileged state (`tmp/`, `go-build/`, `.metadata_never_index`, `$XDG_CONFIG_HOME/zn/config.toml`) without modifying `z-nile/settings.toml` or tracker/model files, prints exact `diskutil`/`sudo` and remount/`fseventsd` commands when privileged steps are missing (exiting 1 without executing them), rejects invalid flags/symlinks with exit 2, and exits 0 when ready or on non-macOS hosts. | .trackers/z-nile/issues/active/f0808/f0808.md:107 | .trackers/z-nile/issues/active/f0808/check.sh:52 | z-nile/go/internal/scratch/volume.go:187, z-nile/go/cmd/zn/init.go:253 |
| f0808:AC2: Machine-local config (`$XDG_CONFIG_HOME/zn/config.toml`, fallback `$HOME/.config/zn/config.toml`) enforces strict `[scratch]`/`dir` TOML parsing (refusing unknown sections/keys, duplicate `dir`, malformed syntax, and symlinks with exit 2) and exact precedence (`ZN_SCRATCH_DIR` non-empty > `ZN_SCRATCH_DIR=""` disable > `PICKMAN_TEST_JAIL`/`PICKMAN_FENCE_SPECS` skip > `config.toml` > unset `$TMPDIR`) consistently across Go, shell, and Luau readers. | .trackers/z-nile/issues/active/f0808/f0808.md:40 | .trackers/z-nile/issues/active/f0808/check.sh:53 | z-nile/go/internal/scratch/config.go:56, z-nile/lib/scratch.sh:10, z-nile/tests/lib/scratch.luau:96 |
| f0808:AC3: `z-nile/check.sh` (including `--plan` and outer/inner wrappers) and `z-nile/lib/gobuild.sh` read `$XDG_CONFIG_HOME/zn/config.toml` on every invocation when `ZN_SCRATCH_DIR` is unset, routing `GOCACHE`, `GOTMPDIR`, and `TMPDIR` to the configured scratch directory, failing closed with exit 2 on malformed/symlinked config or invalid paths, and leaving unset/Linux/CI behavior unchanged when no config exists. | .trackers/z-nile/issues/active/f0808/f0808.md:201 | .trackers/z-nile/issues/active/f0808/check.sh:54 | z-nile/check.sh:83, z-nile/lib/gobuild.sh:17 |
| f0808:AC4: `z-nile/tests/lib/fence.luau` and `zn live pool-exec` read `$XDG_CONFIG_HOME/zn/config.toml` on every invocation when `ZN_SCRATCH_DIR` is unset, propagating the resolved scratch directory while keeping `ZN_SCRATCH_DIR` unset inside jailed specs and ignoring host config under `PICKMAN_TEST_JAIL` or `PICKMAN_FENCE_SPECS=1`. | .trackers/z-nile/issues/active/f0808/f0808.md:198 | .trackers/z-nile/issues/active/f0808/check.sh:55 | z-nile/tests/lib/fence.luau:1306, z-nile/go/internal/livecmd/pool.go:345, z-nile/go/cmd/zn/live_launcher.go:63 |
| f0808:AC5: Modified Go packages (`./internal/scratch`, `./internal/setup`, `./internal/livecmd`, `./cmd/zn`) and Luau helpers (`z-nile/tests/lib/scratch.luau`, `z-nile/tests/lib/fence.luau`) pass `gofmt`, `go vet`, `sigguard`, `go test`, `stylua --check`, and `selene --quiet` under `pickman_signal_jail`, with zero `.luau` files in `acceptance/`. | .trackers/z-nile/issues/active/f0808/f0808.md:260 | .trackers/z-nile/issues/active/f0808/check.sh:56 | z-nile/go/internal/scratch/config_test.go:19, z-nile/go/internal/scratch/volume_test.go:12 |
| f0808:AC6: none | .trackers/z-nile/issues/active/f0808/f0808.md:277 | .trackers/z-nile/issues/active/f0808/check.sh:56 | z-nile/go/internal/scratch/config.go:1 |
| f0808:AC7: none | .trackers/z-nile/issues/active/f0808/f0808.md:280 | .trackers/z-nile/issues/active/f0808/check.sh:56 | z-nile/go/internal/scratch/volume.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | f0808:P1, f0808:S2, f0808:AC3 |
| z-nile/go/cmd/zn/init.go | f0808:P1, f0808:S1, f0808:AC1 |
| z-nile/go/cmd/zn/init_test.go | f0808:AC1, f0808:AC5 |
| z-nile/go/cmd/zn/live_launcher.go | f0808:S2, f0808:AC4 |
| z-nile/go/cmd/zn/main.go | f0808:S1, f0808:AC1 |
| z-nile/go/internal/goaffected/goaffected.go | f0808:AC4, f0808:AC5 |
| z-nile/go/internal/livecmd/pool.go | f0808:S2, f0808:AC4 |
| z-nile/go/internal/livecmd/pool_test.go | f0808:AC4, f0808:AC5 |
| z-nile/go/internal/scratch/config.go | f0808:P1, f0808:S2, f0808:AC2 |
| z-nile/go/internal/scratch/config_test.go | f0808:AC2, f0808:AC5 |
| z-nile/go/internal/scratch/fence_config_test.go | f0808:AC4, f0808:AC5 |
| z-nile/go/internal/scratch/volume.go | f0808:P1, f0808:S1, f0808:AC1 |
| z-nile/go/internal/scratch/volume_test.go | f0808:AC1, f0808:AC5 |
| z-nile/go/internal/setup/setup_test.go | f0808:AC1, f0808:AC5 |
| z-nile/go/internal/setup/wizard.go | f0808:P1, f0808:S1, f0808:AC1 |
| z-nile/lib/gobuild.sh | f0808:S2, f0808:AC3 |
| z-nile/lib/scratch.sh | f0808:S2, f0808:AC2, f0808:AC3 |
| z-nile/tests/lib/fence.luau | f0808:S2, f0808:AC4, f0808:AC5 |
| z-nile/tests/lib/fencerules.luau | f0808:AC2, f0808:AC4 |
| z-nile/tests/lib/scratch.luau | f0808:S2, f0808:AC2, f0808:AC4, f0808:AC5 |
