# Trace: R0465

Commit: 1f04b0be9482c1921fc36d068ed5a768e441a728

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0760:P1: go_test_cache writes 12-116 MB # test log files of /private/var/folders temp paths causing 30-50m computeTestInputsID lstat stalls | .trackers/z-nile/issues/active/d0760/d0760.md:49 | .trackers/z-nile/issues/active/d0760/check.sh:61 | z-nile/settings.toml:4 |
| d0760:AC1: `z-nile/settings.toml` omits `go_test_cache = "on"` so `zn settings --gate go_test_cache` reports `off` and `z-nile/check.sh`'s `go_test_flags()` emits `-count=1`. | .trackers/z-nile/issues/active/d0760/d0760.md:73 | .trackers/z-nile/issues/active/d0760/check.sh:61 | z-nile/settings.toml:4 |
| d0760:AC2: `-count=1` `go test` runs of a `t.TempDir()`-heavy fixture write zero `# test log` files into `GOCACHE` while preserving compiled cache entries across repeated runs. | .trackers/z-nile/issues/active/d0760/d0760.md:73 | .trackers/z-nile/issues/active/d0760/check.sh:62 | z-nile/settings.toml:4 |
| d0760:AC3: `zn gocache prune` validates flags and paths (exiting 2 on invalid subcommand/flag/negative `--min-bytes` and non-zero on relative/missing/symlinked `--dir`), works outside a git repo, skips symlinks, and prunes only regular `<64-hex>-d` `# test log` files meeting `--min-bytes`. | .trackers/z-nile/issues/active/d0760/d0760.md:76 | .trackers/z-nile/issues/active/d0760/check.sh:63 | z-nile/go/internal/gocache/gocache.go:104 |
| d0760:AC4: Touched Go packages (`./cmd/zn`, `./internal/gocache`, `./internal/cmd/gocache`, `./internal/modtest`) pass `gofmt -l`, `go vet`, `cmd/sigguard`, and `go test -count=1`. | .trackers/z-nile/issues/active/d0760/d0760.md:127 | .trackers/z-nile/issues/active/d0760/check.sh:64 | z-nile/go/cmd/zn/main.go:367 |
| d0760:AC5: none | .trackers/z-nile/issues/active/d0760/d0760.md:205 | .trackers/z-nile/issues/active/d0760/check.sh:61 | z-nile/settings.toml:4 |
| d0760:AC6: none | .trackers/z-nile/issues/active/d0760/d0760.md:208 | .trackers/z-nile/issues/active/d0760/check.sh:61 | z-nile/settings.toml:4 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | d0760:AC3, d0760:AC4 |
| z-nile/go/cmd/zn/commands_test.go | d0760:AC4 |
| z-nile/go/cmd/zn/front.go | d0760:AC3, d0760:AC4 |
| z-nile/go/cmd/zn/main.go | d0760:AC3, d0760:AC4 |
| z-nile/go/internal/cmd/gocache/gocache.go | d0760:AC3, d0760:AC4 |
| z-nile/go/internal/cmd/gocache/gocache_test.go | d0760:AC3, d0760:AC4 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | d0760:AC4 |
| z-nile/go/internal/gocache/gocache.go | d0760:P1, d0760:AC3, d0760:AC4 |
| z-nile/go/internal/gocache/gocache_test.go | d0760:AC3, d0760:AC4 |
| z-nile/settings.toml | d0760:P1, d0760:AC1, d0760:AC2 |
| z-nile/tests/lib/cachepaths.luau | d0760:AC3, d0760:AC4 |
