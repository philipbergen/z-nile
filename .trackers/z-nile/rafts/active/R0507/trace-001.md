# Trace: R0507

Commit: 3fe0fff0efcbe78bdba9dfa213c8af9f6df1f35b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0782:P1: Allow declared digest-only edits to done/<id>/check.sh in CheckAcceptanceAdaptations |  |  |  |
| c0782:AC1: `query.CheckRaftAcceptance` allows declared digest-only edits to `done/<id>/check.sh` for multiline `pinned`, `gotest`, and `same`-with-`// return 1` formats with bare or backticked `Overrides:`. |  |  |  |
| c0782:AC2: `query.CheckRaftAcceptance` refuses `done/<id>/check.sh` edits for prose-only mentions, non-chore targets, `feature`-to-`chore` self-promotion, undeclared hashed files, changed `Overrides:`, chores outside `bindIssues`, isolated `active/`/backlog/moved `check.sh`, and symlinks. |  |  |  |
| c0782:AC3: `query.CheckRaftAcceptance` refuses non-digest line edits, mismatched digest hex, valid digest updates whose hashed files did not change, and renamed digest variables, naming the broken rule. |  |  |  |
| c0782:AC4: `zn done --stage` succeeds for a declared digest-only `done/<id>/check.sh` override and refuses undeclared or mismatched overrides. |  |  |  |
| c0782:AC5: `internal/trackerfmt` stays pure, `acceptance/` has no Luau, and touched Go packages plus `modtest` pass `gofmt`, `go vet`, and `go test` under `pickman_signal_jail`. |  |  |  |
| c0782:AC6: none |  |  |  |
| c0782:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/query/acceptance.go |  |
| z-nile/go/internal/cmd/query/acceptance_test.go |  |
| z-nile/go/internal/trackerfmt/acceptance_audit.go |  |
| z-nile/go/internal/trackerfmt/done_check_digest.go |  |
| z-nile/go/internal/trackerfmt/done_check_digest_test.go |  |
| z-nile/go/internal/trackerfmt/overrides.go |  |
