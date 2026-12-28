# Trace: R0574

Commit: ad94547fd645b4c616e22e558e3e77c42de6e807

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0828:P1: zn commit checks .cache/dispatch/<raft>/ instead of .cache/dispatch/<issue>/ when verifying issues/active/<issue>/review-NNN.md |  |  |  |
| d0828:AC1: committing `issues/active/<issue>/review-NNN.md` matches `.cache/measure.tsv` by issue ID, refuses a raft-ID-only row, and cites `zz-review <issue> --mode code`. |  |  |  |
| d0828:AC2: when `.cache/measure.tsv` has no matching row, committing `issues/active/<issue>/review-NNN.md` falls back to `<main>/.cache/dispatch/<issue>/state.json` plus `filed.log` and fails closed on wrong model, wrong phase (citing `"a code review's file"` and `"--phase code-review --model <model>"`), non-`ok` outcome, non-`code` `reviewMode`, non-`zz-review` `step`, mismatched `state.json` `id`, mismatched `filed.log` stem, multi-round `filed.log` earlier round, raft-level state, or symlinked `state.json`. |  |  |  |
| d0828:AC3: `final-review-NNN.md` (raft-ID `measure.tsv` row only; refusal cites `--mode final`) and `design-review-NNN.md` (not routed through the code-review guard) keep their existing behavior unchanged. |  |  |  |
| d0828:AC4: hygiene (`no .luau in acceptance/`, `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, and `pickman_signal_jail -- go test -count=1` on `deliveryutil`, `commit`, and `model`). |  |  |  |
| d0828:AC5: none |  |  |  |
| d0828:AC6: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/commit/commit.go |  |
| z-nile/go/internal/cmd/commit/layer_review_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/session_model.go |  |
| z-nile/go/internal/cmd/deliveryutil/session_model_test.go |  |
| z-nile/go/internal/cmd/model/modelguard.go |  |
| z-nile/go/internal/cmd/model/modelguard_test.go |  |
