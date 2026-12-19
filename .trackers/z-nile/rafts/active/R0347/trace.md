# Trace: R0347

Commit: 6e3fc43e208e602e93653b40718f00c22145906e

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0694:P1: watch-net files at most one open gate chore (watch-map-miss) instead of a separate unsorted defect per failing spec | .trackers/z-nile/issues/active/d0694/d0694.md:50 | .trackers/z-nile/issues/active/d0694/acceptance/watch-map-miss.spec.luau:81 (multi-spec miss extends every watch file and files one gate chore summarizing all misses) | z-nile/go/internal/cmd/watchcmd/net.go:504 |
| d0694:AC1: Multi-spec and single-spec misses extend every failing spec's watch file and file exactly one `type: chore` (`cNNNN`, `slug: watch-map-miss`, `tributary: gate`) summarizing the commit SHA and all missed specs/sources, with `check.sh` running `"$ZN_ROOT/zn" watch-check`. | .trackers/z-nile/issues/active/d0694/d0694.md:50 | .trackers/z-nile/issues/active/d0694/acceptance/watch-map-miss.spec.luau:81 (multi-spec miss extends every watch file and files one gate chore summarizing all misses) | z-nile/go/internal/cmd/watchcmd/defect.go:50 |
| d0694:AC2: `watch-map-miss` deduplicates strictly against an open `type: chore` with `slug: watch-map-miss` (outside `done/`/`retired/`, not closed), logs `watch-net: chore watch-map-miss is already open` without setting `covered = true` or filing `suite-red`, handles mixed runs cleanly, and is not suppressed by done/retired/closed/defect/quoted docs or legacy `watch-miss-*` defects. | .trackers/z-nile/issues/active/d0694/d0694.md:81 | .trackers/z-nile/issues/active/d0694/acceptance/watch-map-miss-dedupe.spec.luau:105 (logs instead of filing a second chore or suite-red when watch-map-miss is already open) | z-nile/go/internal/cmd/watchcmd/defect.go:179 |
| d0694:AC3: Pruning-only and slow-tier failures keep filing `type: defect` (`dNNNN`) with `suite-red` / `slow-tier-red` and no `watch-map-miss` chore. | .trackers/z-nile/issues/active/d0694/d0694.md:139 | .trackers/z-nile/issues/active/d0694/acceptance/watch-map-miss-regression.spec.luau:51 (pruning-only run files suite-red defect and no watch-map-miss chore) | z-nile/go/internal/cmd/watchcmd/net.go:500 |
| d0694:AC4: `go -C go test -count=1 ./internal/cmd/watchcmd` passes with updated `watchcmd_test.go` covering multi-spec misses and open-chore dedupe. | .trackers/z-nile/issues/active/d0694/d0694.md:149 | .trackers/z-nile/issues/active/d0694/check.sh:13 | z-nile/go/internal/cmd/watchcmd/watchcmd_test.go:181 |
| d0694:AC5: `env ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/watch-map.spec.luau` passes with the two legacy `watch-miss-*` cases updated to `watch-map-miss`. | .trackers/z-nile/issues/active/d0694/d0694.md:150 | .trackers/z-nile/issues/active/d0694/check.sh:14 | z-nile/go/internal/cmd/watchcmd/net.go:504 |
| d0694:AC6: none | .trackers/z-nile/issues/active/d0694/d0694.md:163 | .trackers/z-nile/issues/active/d0694/check.sh:10 | z-nile/go/internal/cmd/watchcmd/net.go:504 |
| d0694:AC7: none | .trackers/z-nile/issues/active/d0694/d0694.md:166 | .trackers/z-nile/issues/active/d0694/check.sh:10 | z-nile/go/internal/cmd/watchcmd/net.go:504 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/watchcmd/defect.go | d0694:P1, d0694:AC1, d0694:AC2, d0694:AC3 |
| z-nile/go/internal/cmd/watchcmd/net.go | d0694:P1, d0694:AC1, d0694:AC2, d0694:AC3, d0694:AC5 |
| z-nile/go/internal/cmd/watchcmd/watchcmd_test.go | d0694:AC4 |
