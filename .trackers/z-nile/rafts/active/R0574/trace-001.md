# Trace: R0574

Commit: ad94547fd645b4c616e22e558e3e77c42de6e807

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0828:P1: zn commit checks .cache/dispatch/<raft>/ instead of .cache/dispatch/<issue>/ when verifying issues/active/<issue>/review-NNN.md | .trackers/z-nile/issues/active/d0828/d0828.md:68-121 | .trackers/z-nile/issues/active/d0828/check.sh:61-63 | z-nile/go/internal/cmd/deliveryutil/session_model.go:41-59, z-nile/go/internal/cmd/commit/commit.go:97-130, z-nile/go/internal/cmd/model/modelguard.go:169-271, z-nile/go/internal/cmd/model/modelguard.go:415-422 |
| d0828:AC1: committing `issues/active/<issue>/review-NNN.md` matches `.cache/measure.tsv` by issue ID, refuses a raft-ID-only row, and cites `zz-review <issue> --mode code`. | .trackers/z-nile/issues/active/d0828/d0828.md:85-110 | .trackers/z-nile/issues/active/d0828/check.sh:61 | z-nile/go/internal/cmd/model/modelguard.go:169-186, z-nile/go/internal/cmd/model/modelguard.go:248-252, z-nile/go/internal/cmd/model/modelguard.go:415-422, z-nile/go/internal/cmd/commit/commit.go:97-130 |
| d0828:AC2: when `.cache/measure.tsv` has no matching row, committing `issues/active/<issue>/review-NNN.md` falls back to `<main>/.cache/dispatch/<issue>/state.json` plus `filed.log` and fails closed on wrong model, wrong phase (citing `"a code review's file"` and `"--phase code-review --model <model>"`), non-`ok` outcome, non-`code` `reviewMode`, non-`zz-review` `step`, mismatched `state.json` `id`, mismatched `filed.log` stem, multi-round `filed.log` earlier round, raft-level state, or symlinked `state.json`. | .trackers/z-nile/issues/active/d0828/d0828.md:88-110 | .trackers/z-nile/issues/active/d0828/check.sh:62 | z-nile/go/internal/cmd/model/modelguard.go:106-117, z-nile/go/internal/cmd/model/modelguard.go:169-175, z-nile/go/internal/cmd/model/modelguard.go:188-271 |
| d0828:AC3: `final-review-NNN.md` (raft-ID `measure.tsv` row only; refusal cites `--mode final`) and `design-review-NNN.md` (not routed through the code-review guard) keep their existing behavior unchanged. | .trackers/z-nile/issues/active/d0828/d0828.md:69-84, .trackers/z-nile/issues/active/d0828/d0828.md:104-110 | .trackers/z-nile/issues/active/d0828/check.sh:63 | z-nile/go/internal/cmd/deliveryutil/session_model.go:20-59, z-nile/go/internal/cmd/commit/commit.go:114-130, z-nile/go/internal/cmd/model/modelguard.go:169-175, z-nile/go/internal/cmd/model/modelguard.go:415-422 |
| d0828:AC4: hygiene (`no .luau in acceptance/`, `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, and `pickman_signal_jail -- go test -count=1` on `deliveryutil`, `commit`, and `model`). | .trackers/z-nile/issues/active/d0828/d0828.md:165-182 | .trackers/z-nile/issues/active/d0828/check.sh:64 | z-nile/go/internal/cmd/deliveryutil/session_model_test.go:8-149, z-nile/go/internal/cmd/commit/layer_review_test.go:114-324, z-nile/go/internal/cmd/model/modelguard_test.go:195-518 |
| d0828:AC5: none | .trackers/z-nile/issues/active/d0828/d0828.md:184-185 | .trackers/z-nile/issues/active/d0828/check.sh:64 | z-nile/go/internal/cmd/commit/commit.go:97-130 |
| d0828:AC6: none | .trackers/z-nile/issues/active/d0828/d0828.md:187-188 | .trackers/z-nile/issues/active/d0828/check.sh:64 | z-nile/go/internal/cmd/commit/commit.go:97-130 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/commit/commit.go | d0828:P1, d0828:AC1, d0828:AC2, d0828:AC3, d0828:AC4 |
| z-nile/go/internal/cmd/commit/layer_review_test.go | d0828:AC1, d0828:AC2, d0828:AC3, d0828:AC4 |
| z-nile/go/internal/cmd/deliveryutil/session_model.go | d0828:P1, d0828:AC1, d0828:AC2, d0828:AC3 |
| z-nile/go/internal/cmd/deliveryutil/session_model_test.go | d0828:AC1, d0828:AC3, d0828:AC4 |
| z-nile/go/internal/cmd/model/modelguard.go | d0828:P1, d0828:AC1, d0828:AC2, d0828:AC3 |
| z-nile/go/internal/cmd/model/modelguard_test.go | d0828:AC1, d0828:AC2, d0828:AC3, d0828:AC4 |
