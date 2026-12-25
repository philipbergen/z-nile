# Trace: R0484

Commit: 7d87c36b4ad828b6699ac00984976b21b54e43d4

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0295:P1: A raft whose Order & dependencies section names an issue that is not its member makes ./zn start refuse: since #296 (stacks), stack.order reads every [fdc]NNNN id in that section as a layer, so R0090's Order (which named c0264 and c0260 to say R0090 merges before their rafts) was refused with 'c0264 is in R0090's Order and is not a member' (2026-11-12, R0090/1/c0261, PR #303). z-raft tells the author to write cross-raft order in the Order section (lesson z-raft/cross-raft-order-written-in-both, 'For each X before Y, does Y's raft document say it'), so following the skill produces a raft that cannot start. What should happen: a raft can state an order against other rafts and their issues without those ids being read as its layers, and z-raft, its lessons and stack.order agree on where that order is written; z-raft's own checks (status prepared) refuse an Order that start would refuse, before the raft is readied. | .trackers/z-nile/issues/active/d0295/d0295.md:30 | .trackers/z-nile/issues/active/d0295/check.sh:104 | z-nile/go/internal/trackerfmt/contract.go:525 |
| d0295:AC1: carried `./zn status <R> prepared` refuses a raft whose Order names a non-member, repeats a member (including layer-branch spelling `R<id>/1/<issue>`), orders a dependent before its in-raft `depends_on`, or has an unnamed `depends_on` cycle among its members; publishes nothing and leaves `status: preparing-*`; accepts the same order with cross-raft IDs under `## Cross-raft waits` and raft IDs in the Order (`zn stack <R>` renders layers in Order). | .trackers/z-nile/issues/active/d0295/d0295.md:85 | .trackers/z-nile/issues/active/d0295/check.sh:104 | z-nile/go/internal/cmd/status/status.go:36 |
| d0295:AC2: `./zn ready` and `./zn work next` refuse a prepared backlog raft whose Order names a non-member, repeats a member (including layer-branch spelling), or lists a dependent before its in-raft `depends_on`, with advice naming `## Cross-raft waits` and `./zn stack <R-id>`, publishing nothing; `zn ready` accepts cross-raft IDs under `## Cross-raft waits`, renders `### Cross-raft waits` into `prompt.md` with no `{{` placeholder left, and still accepts a cyclic raft whose Order names no IDs (`c0067` contract). | .trackers/z-nile/issues/active/d0295/d0295.md:76 | .trackers/z-nile/issues/active/d0295/check.sh:106 | z-nile/go/internal/cmd/deliveryutil/readycheck.go:724 |
| d0295:AC3: `z-nile/skills/z-raft/SKILL.md` (§3 and §5), both order lessons (`cross-raft-order-written-in-both.md`, `order-names-members-once.md`), `z-nile/templates/raft/doc.md` (with no live `[fdcR]\d{4}` ID in Order or Cross-raft waits comments), and `z-nile/templates/prompt.md` agree on `## Cross-raft waits` and `trackerfmt.OrderSection`. | .trackers/z-nile/issues/active/d0295/d0295.md:94 | .trackers/z-nile/issues/active/d0295/check.sh:108 | z-nile/go/internal/cmd/ready/ready.go:1066 |
| d0295:AC4: every non-empty prepared backlog raft under `.trackers/` has an Order section accepted by `OrderProblem` (no non-member, no repeat, no dependent before in-raft `depends_on`). | .trackers/z-nile/issues/active/d0295/d0295.md:111 | .trackers/z-nile/issues/active/d0295/check.sh:110 | z-nile/go/internal/trackerfmt/contract.go:544 |
| d0295:AC5: `gofmt -l`, zero `.luau` files in `acceptance/`, `go vet`, and `go test -count=1` pass for `d0295` acceptance and all 10 touched Go packages. | .trackers/z-nile/issues/active/d0295/d0295.md:187 | .trackers/z-nile/issues/active/d0295/check.sh:112 | z-nile/go/internal/trackerfmt/order_test.go:11 |
| d0295:AC6: promoted specs `c0067/ready.spec.luau`, `c0115/prompt.spec.luau`, `c0116/docs.spec.luau`, `c0116/recombine.spec.luau`, `c0116/plan-cli.spec.luau`, `stack-land.spec.luau`, and `stack-fix.spec.luau` pass. | .trackers/z-nile/issues/active/d0295/d0295.md:178 | .trackers/z-nile/issues/active/d0295/check.sh:114 | z-nile/go/internal/trackerfmt/contract.go:577 |
| d0295:AC7: None. | .trackers/z-nile/issues/active/d0295/d0295.md:201 | .trackers/z-nile/issues/active/d0295/check.sh:119 | z-nile/go/internal/trackerfmt/contract.go:525 |
| d0295:AC8: None. | .trackers/z-nile/issues/active/d0295/d0295.md:204 | .trackers/z-nile/issues/active/d0295/check.sh:119 | z-nile/go/internal/trackerfmt/contract.go:525 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | d0295:P1, d0295:AC1, d0295:AC5 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | d0295:P1, d0295:AC2, d0295:AC5, d0295:AC6 |
| z-nile/go/internal/cmd/deliveryutil/readycheck_order_test.go | d0295:AC2, d0295:AC5 |
| z-nile/go/internal/cmd/query/guesses.go | d0295:P1, d0295:AC1, d0295:AC2, d0295:AC5 |
| z-nile/go/internal/cmd/ready/ready.go | d0295:P1, d0295:AC2, d0295:AC3, d0295:AC5, d0295:AC6 |
| z-nile/go/internal/cmd/stack/stack.go | d0295:P1, d0295:AC1, d0295:AC5, d0295:AC6 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | d0295:P1, d0295:AC1, d0295:AC5 |
| z-nile/go/internal/cmd/stagegate/stagegate_test.go | d0295:AC1, d0295:AC5 |
| z-nile/go/internal/cmd/stateutil/idea.go | d0295:P1, d0295:AC1, d0295:AC5 |
| z-nile/go/internal/cmd/status/status.go | d0295:P1, d0295:AC1, d0295:AC5, d0295:AC6 |
| z-nile/go/internal/cmd/work/workread.go | d0295:P1, d0295:AC2, d0295:AC5 |
| z-nile/go/internal/trackerfmt/contract.go | d0295:P1, d0295:AC1, d0295:AC2, d0295:AC4, d0295:AC5, d0295:AC6 |
| z-nile/go/internal/trackerfmt/order_test.go | d0295:AC1, d0295:AC2, d0295:AC5 |
| z-nile/go/internal/trackerindex/index.go | d0295:P1, d0295:AC2, d0295:AC5 |
