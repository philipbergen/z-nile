# Trace: R0599

Commit: 25e61f706373a2d67aaa797e6040eb4bc9e57b35

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0847:P1: zn app --owner resolves canonical app page from CWD instead of rejecting standalone PATH zn binary | .trackers/z-nile/issues/active/d0847/d0847.md:41 | .trackers/z-nile/issues/active/d0847/check.sh:56 | z-nile/go/internal/where/where.go:298, z-nile/go/internal/livecmd/client.go:291, z-nile/go/internal/livecmd/appd.go:173 |
| d0847:AC1: `where.IsDefaultDir` resolves `<repo>/.cache/live` past a `.cache/.git` fence sentinel (including through symlinks) while returning `false` for worktree `.cache/live`, custom dirs, fenced roots, and outer-repo subdirs, and `where.MainCheckout` still returns `where.ErrNoRepo`. | .trackers/z-nile/issues/active/d0847/d0847.md:68 | .trackers/z-nile/issues/active/d0847/check.sh:55 | z-nile/go/internal/where/where.go:298 |
| d0847:AC2: `znlive serve` started from `/` with `ZN_LIVE_ROOT` stripped recognizes `<repo>/.cache/live` past `.cache/.git` so `zn app --owner` (`livecmd.RunApp([]string{"--owner"}, ...)`) from `<repo>` succeeds with exit 0 and returns a valid `#t=<64-hex>` owner token URL. | .trackers/z-nile/issues/active/d0847/d0847.md:68 | .trackers/z-nile/issues/active/d0847/check.sh:56 | z-nile/go/internal/where/where.go:298 |
| d0847:AC3: `zn app --owner` checks the caller CWD's canonical checkout before starting a daemon (refusing non-canonical `--page` with exit 2 and no `#t=`), and a daemon with empty `canonicalRepo` refuses `Owner: true` with exit 2 naming `no canonical repo` and `zn live shutdown`. | .trackers/z-nile/issues/active/d0847/d0847.md:78 | .trackers/z-nile/issues/active/d0847/check.sh:57 | z-nile/go/internal/livecmd/client.go:113, z-nile/go/internal/livecmd/client.go:291, z-nile/go/internal/livecmd/appd.go:173 |
| d0847:AC4: Go hygiene (`gofmt`, `go vet`, `cmd/sigguard`), `./internal/where`, `./internal/livecmd`, `./internal/modtest`, `d0762` `TestD0762AC1_`, and `f0482` `TestAC1_SharedAgentEnvTTYQuestionsAndGoHygiene` stay green. | .trackers/z-nile/issues/active/d0847/d0847.md:93 | .trackers/z-nile/issues/active/d0847/check.sh:58 | z-nile/go/internal/where/where_test.go:265, z-nile/go/internal/livecmd/owner_test.go:258 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/livecmd/appd.go | d0847:P1, d0847:AC3 |
| z-nile/go/internal/livecmd/client.go | d0847:P1, d0847:AC3 |
| z-nile/go/internal/livecmd/owner_test.go | d0847:AC3, d0847:AC4 |
| z-nile/go/internal/where/where.go | d0847:P1, d0847:AC1, d0847:AC2 |
| z-nile/go/internal/where/where_test.go | d0847:AC1, d0847:AC4 |
