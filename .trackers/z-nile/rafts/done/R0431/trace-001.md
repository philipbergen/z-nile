# Trace: R0431

Commit: f936e49ded1cc4362462b09110a5dc07b9fc641f

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0487:P1: stack.rebaseUpstream treats any unfinished layer tip whose subject starts with '<issue>: ' as the squashed finish commit and drops earlier commits on the layer during ./zn restack | .trackers/z-nile/issues/active/d0487/d0487.md:34 | .trackers/z-nile/issues/active/d0487/check.sh:60 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:549 |
| d0487:AC1: unfinished layer without tracker: start whose tip starts with <issue>: preserves earlier commits during restack | .trackers/z-nile/issues/active/d0487/d0487.md:52 | .trackers/z-nile/issues/active/d0487/check.sh:60 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:549 |
| d0487:AC2: unfinished layer with tracker: start and multiple <issue>: commits preserves all commits during restack | .trackers/z-nile/issues/active/d0487/d0487.md:52 | .trackers/z-nile/issues/active/d0487/check.sh:61 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:549 |
| d0487:AC3: finished layer stacked on a moved lower layer (with post-finish commit) rebases only its own finish and post-finish commits | .trackers/z-nile/issues/active/d0487/d0487.md:66 | .trackers/z-nile/issues/active/d0487/check.sh:62 | z-nile/go/internal/cmd/restack/restack.go:307 |
| d0487:AC4: gofmt, go vet, and Go tests pass for deliveryutil, restack, and d0487 acceptance | .trackers/z-nile/issues/active/d0487/d0487.md:148 | .trackers/z-nile/issues/active/d0487/check.sh:63 | z-nile/go/internal/cmd/restack/restack.go:272 |
| d0487:AC5: none | .trackers/z-nile/issues/active/d0487/d0487.md:151 | .trackers/z-nile/issues/active/d0487/check.sh:63 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:549 |
| d0487:AC6: none | .trackers/z-nile/issues/active/d0487/d0487.md:154 | .trackers/z-nile/issues/active/d0487/check.sh:63 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:549 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | d0487:P1, d0487:AC1, d0487:AC2, d0487:AC4 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | d0487:P1, d0487:AC1, d0487:AC2, d0487:AC4 |
| z-nile/go/internal/cmd/restack/restack.go | d0487:P1, d0487:AC1, d0487:AC3, d0487:AC4 |
| z-nile/go/internal/cmd/restack/restack_test.go | d0487:P1, d0487:AC3, d0487:AC4 |
