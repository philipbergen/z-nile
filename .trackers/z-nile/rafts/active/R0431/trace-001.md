# Trace: R0431

Commit: f936e49ded1cc4362462b09110a5dc07b9fc641f

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0487:P1: stack.rebaseUpstream treats any unfinished layer tip whose subject starts with '<issue>: ' as the squashed finish commit and drops earlier commits on the layer during ./zn restack |  |  |  |
| d0487:AC1: unfinished layer without tracker: start whose tip starts with <issue>: preserves earlier commits during restack |  |  |  |
| d0487:AC2: unfinished layer with tracker: start and multiple <issue>: commits preserves all commits during restack |  |  |  |
| d0487:AC3: finished layer stacked on a moved lower layer (with post-finish commit) rebases only its own finish and post-finish commits |  |  |  |
| d0487:AC4: gofmt, go vet, and Go tests pass for deliveryutil, restack, and d0487 acceptance |  |  |  |
| d0487:AC5: none |  |  |  |
| d0487:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go |  |
| z-nile/go/internal/cmd/restack/restack.go |  |
| z-nile/go/internal/cmd/restack/restack_test.go |  |
