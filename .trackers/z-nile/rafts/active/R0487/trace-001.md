# Trace: R0487

Commit: 0b0dcae013f3d94999ce236f04a1ce4589646214

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0300:P1: `./zn restack <R-id>` on a raft whose current layer is unfinished (several work commits on top of its `tracker: start` commit) rebases only the layer's last commit onto the new main and drops the others. |  |  |  |
| c0300:P2: A restack whose rebuilt layer fails its check can leave the layer branch and its remote pointing at that truncated commit (seen in R0093 on 2026-11-12, branch `R0093/1/c0256`). |  |  |  |
| c0300:P3: `./zn finish <issue>` on a layer that is only behind main refuses with "is not based on the layer below: ./zn restack <R-id>", so the documented way on leads straight into the truncating restack. |  |  |  |
| c0300:S1: After a successful restack of an unfinished layer, the layer holds one commit for each commit it held before, with the same subject and the same change, in the same order, on top of the new main. |  |  |  |
| c0300:S2: A restack that cannot do this for a layer refuses that layer without changing its branch or its remote, and says what to do instead. |  |  |  |
| c0300:S3: After a restack fails or is interrupted, neither the layer branch nor its remote points at a commit set missing a commit the layer held before. |  |  |  |
| c0300:S4: When `finish` refuses a layer that is only behind main, following the command it names moves the layer onto the new main with no hand rebase, and `finish` then succeeds. |  |  |  |
| c0300:AC1: a restack of an unfinished layer keeps one commit for each commit it held (its unpushed ones too), same subject, same change, same order, on the new main, and pushes that. |  |  |  |
| c0300:AC2: a layer whose commit would lose its change, or whose local and origin copies diverged, is refused with its branch and remote unchanged, and the refusal says what to do. |  |  |  |
| c0300:AC3: a restack whose check is red, or that is killed during its check, leaves neither the layer branch nor its remote on a commit set missing a commit, and the next restack finishes the layer with no hand repair. |  |  |  |
| c0300:AC4: finish on a layer only behind main names `./zn restack`, which moves the layer onto main with no hand rebase, and finish then succeeds. |  |  |  |
| c0300:AC5: the usage text, the restack package comment and zz-rules state the rule. |  |  |  |
| c0300:AC6: none |  |  |  |
| c0300:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/restack/layercommits.go |  |
| z-nile/go/internal/cmd/restack/layercommits_test.go |  |
| z-nile/go/internal/cmd/restack/plan.go |  |
| z-nile/go/internal/cmd/restack/restack.go |  |
| z-nile/go/internal/cmd/restack/restack_test.go |  |
