# Trace: R0585

Commit: a2dbda298b2f8d8493762ca8dbc8279a16e7fdf1

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0830:P1: Use bare zn instead of ./zn in CLI-printed commands when zn is on PATH | .trackers/z-nile/issues/active/c0830/c0830.md:27 | .trackers/z-nile/issues/active/c0830/acceptance/cli_bare_zn.spec.luau:39 | z-nile/go/internal/boundcmd/boundcmd.go:19 |
| c0830:AC1: `acceptance/cli_bare_zn.spec.luau` | .trackers/z-nile/issues/active/c0830/c0830.md:58 | .trackers/z-nile/issues/active/c0830/acceptance/cli_bare_zn.spec.luau:39 | z-nile/go/internal/boundcmd/boundcmd.go:19 |
| c0830:AC2: none | .trackers/z-nile/issues/active/c0830/c0830.md:61 | .trackers/z-nile/issues/active/c0830/acceptance/cli_bare_zn.spec.luau:39 | z-nile/go/internal/boundcmd/boundcmd.go:19 |
| c0830:AC3: none | .trackers/z-nile/issues/active/c0830/c0830.md:64 | .trackers/z-nile/issues/active/c0830/acceptance/cli_bare_zn.spec.luau:39 | z-nile/go/internal/boundcmd/boundcmd.go:19 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/boundcmd/boundcmd.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/approve/owner.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/approve/walk.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/deliveryutil/readycheck_order_test.go | c0830:AC1 |
| z-nile/go/internal/cmd/done/done.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/guardutil/modelconsent.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/hooks/hooks.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/hooks/hooks_test.go | c0830:AC1 |
| z-nile/go/internal/cmd/hooks/plan.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/rebalance/rebalance.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/restack/restack.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/stagegate/stagegate_test.go | c0830:AC1 |
| z-nile/go/internal/cmd/trace/trace.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/tributarydesc/tributarydesc.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/cmd/work/added_work_test.go | c0830:AC1 |
| z-nile/go/internal/cmd/work/work.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/livecmd/engine.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/stageproof/status.go | c0830:P1, c0830:AC1 |
| z-nile/go/internal/trackerfmt/designrecord.go | c0830:P1, c0830:AC1 |
