# Trace: R0372

Commit: 638c2a8ab0e534f6b2bdb1781df5dbdc1271a994

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0664:P1: Models routinely do symptom-local patch reasoning instead of checking all producers of shared state, all consumers, runtime existence assumptions for deleted/moved paths, and concurrent worktrees—causing repeated defect chains (`c0117` -> `d0518` -> `d0591` missing `watch-net`'s other commit shapes, and `c0524` -> `d0651` deleting `z-nile/engine/` while Go wrapper detection still depended on it). | .trackers/z-nile/issues/active/c0664/c0664.md:29 | .trackers/z-nile/issues/active/c0664/check.sh:39 | z-nile/go/internal/goaffected/goaffected.go:74 |
| c0664:S1: Go only, no Luau: add a mandatory 5-line Producer / Consumer / Lifecycle Matrix (all writers/producers, all readers/consumers, runtime path-existence assumptions for deletions/moves, and concurrent worktree/ticket blast radius) to `z-nile/skills/z-design/checklists/{feature,defect,chore}.md`, `z-nile/skills/z-idea/SKILL.md`, and `z-nile/skills/zz-review/SKILL.md` (Design mode), pinned by a Go unit test. | .trackers/z-nile/issues/active/c0664/c0664.md:32 | .trackers/z-nile/issues/active/c0664/check.sh:39 | z-nile/go/internal/goaffected/goaffected.go:74 |
| c0664:AC1: `z-nile/skills/z-design/checklists/{feature,defect,chore}.md` and `z-nile/skills/zz-review/SKILL.md` (`## Design mode`) each contain `**Producer / Consumer / Lifecycle Matrix**` and all four mandatory line labels (`**Writers / producers**:`, `**Readers / consumers**:`, `**Runtime path-existence assumptions**:`, `**Concurrent worktree / ticket blast radius**:`), while `z-nile/skills/z-idea/SKILL.md` does not contain `**Producer / Consumer / Lifecycle Matrix**`. | .trackers/z-nile/issues/active/c0664/c0664.md:40 | .trackers/z-nile/issues/active/c0664/check.sh:39 | z-nile/go/internal/goaffected/goaffected.go:74 |
| c0664:AC2: `z-nile/go/internal/cmd/skills/matrix_test.go` exists and `go test -count=1 -v -run TestProducerConsumerMatrix ./internal/cmd/skills` passes both `TestProducerConsumerMatrixInSkills` and `TestProducerConsumerMatrixChecks` (covering missing header, each missing label, and matrix placed outside `## Design mode`). | .trackers/z-nile/issues/active/c0664/c0664.md:43 | .trackers/z-nile/issues/active/c0664/check.sh:41 | z-nile/go/internal/goaffected/goaffected.go:74 |
| c0664:AC3: `z-nile/go/internal/goaffected/goaffected.go` lists `"internal/cmd/skills"` on the `"z-nile/skills"` row of `WatchedScripts()`, `acceptance/` holds no `.luau` file, `gofmt -l internal/cmd/skills internal/goaffected` is empty, and `go vet` and `go test -count=1` pass for `./internal/cmd/skills`, `./internal/goaffected`, and `./internal/modtest`. | .trackers/z-nile/issues/active/c0664/c0664.md:44 | .trackers/z-nile/issues/active/c0664/check.sh:43 | z-nile/go/internal/goaffected/goaffected.go:74 |
| c0664:AC4: none | .trackers/z-nile/issues/active/c0664/c0664.md:132 | .trackers/z-nile/issues/active/c0664/check.sh:39 | z-nile/go/internal/goaffected/goaffected.go:74 |
| c0664:AC5: none | .trackers/z-nile/issues/active/c0664/c0664.md:135 | .trackers/z-nile/issues/active/c0664/check.sh:39 | z-nile/go/internal/goaffected/goaffected.go:74 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/goaffected/goaffected.go | c0664:P1, c0664:S1, c0664:AC1, c0664:AC2, c0664:AC3, c0664:AC4, c0664:AC5 |
