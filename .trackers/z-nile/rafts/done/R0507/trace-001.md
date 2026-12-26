# Trace: R0507

Commit: 3fe0fff0efcbe78bdba9dfa213c8af9f6df1f35b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0782:P1: Allow declared digest-only edits to done/<id>/check.sh in CheckAcceptanceAdaptations | .trackers/z-nile/issues/active/c0782/c0782.md:33 | .trackers/z-nile/issues/active/c0782/check.sh:68 (AC1-AC4 via TestC0782AC1-AC4) | z-nile/go/internal/trackerfmt/acceptance_audit.go:287, z-nile/go/internal/trackerfmt/done_check_digest.go:580, z-nile/go/internal/cmd/query/acceptance.go:466 |
| c0782:AC1: `query.CheckRaftAcceptance` allows declared digest-only edits to `done/<id>/check.sh` for multiline `pinned`, `gotest`, and `same`-with-`// return 1` formats with bare or backticked `Overrides:`. | .trackers/z-nile/issues/active/c0782/c0782.md:37 | .trackers/z-nile/issues/active/c0782/check.sh:68 (runs TestC0782AC1 in acceptance/done_check_digest_test.go) | z-nile/go/internal/trackerfmt/overrides.go:185, z-nile/go/internal/trackerfmt/done_check_digest.go:430, z-nile/go/internal/trackerfmt/acceptance_audit.go:287, z-nile/go/internal/cmd/query/acceptance.go:466 |
| c0782:AC2: `query.CheckRaftAcceptance` refuses `done/<id>/check.sh` edits for prose-only mentions, non-chore targets, `feature`-to-`chore` self-promotion, undeclared hashed files, changed `Overrides:`, chores outside `bindIssues`, isolated `active/`/backlog/moved `check.sh`, and symlinks. | .trackers/z-nile/issues/active/c0782/c0782.md:66 | .trackers/z-nile/issues/active/c0782/check.sh:70 (runs TestC0782AC2 in acceptance/done_check_digest_test.go) | z-nile/go/internal/trackerfmt/acceptance_audit.go:288, z-nile/go/internal/cmd/query/acceptance.go:179, z-nile/go/internal/cmd/query/acceptance.go:316 |
| c0782:AC3: `query.CheckRaftAcceptance` refuses non-digest line edits, mismatched digest hex, valid digest updates whose hashed files did not change, and renamed digest variables, naming the broken rule. | .trackers/z-nile/issues/active/c0782/c0782.md:42 | .trackers/z-nile/issues/active/c0782/check.sh:72 (runs TestC0782AC3 in acceptance/done_check_digest_test.go) | z-nile/go/internal/trackerfmt/done_check_digest.go:63, z-nile/go/internal/trackerfmt/done_check_digest.go:580 |
| c0782:AC4: `zn done --stage` succeeds for a declared digest-only `done/<id>/check.sh` override and refuses undeclared or mismatched overrides. | .trackers/z-nile/issues/active/c0782/c0782.md:86 | .trackers/z-nile/issues/active/c0782/check.sh:74 (runs TestC0782AC4 in acceptance/done_cmd_digest_test.go) | z-nile/go/internal/cmd/query/acceptance.go:385, z-nile/go/internal/trackerfmt/acceptance_audit.go:287 |
| c0782:AC5: `internal/trackerfmt` stays pure, `acceptance/` has no Luau, and touched Go packages plus `modtest` pass `gofmt`, `go vet`, and `go test` under `pickman_signal_jail`. | .trackers/z-nile/issues/active/c0782/c0782.md:34 | .trackers/z-nile/issues/active/c0782/check.sh:76 (runs tidy) | z-nile/go/internal/trackerfmt/done_check_digest.go:1, z-nile/go/internal/trackerfmt/done_check_digest_test.go:1, z-nile/go/internal/cmd/query/acceptance_test.go:412 |
| c0782:AC6: none | .trackers/z-nile/issues/active/c0782/c0782.md:184 (not a criterion; placeholder "none" under Judged that the tool derives a claim from) | .trackers/z-nile/issues/active/c0782/check.sh:76 (not a criterion; no Judged check exists) | z-nile/go/internal/trackerfmt/done_check_digest.go:1 (not a criterion) |
| c0782:AC7: none | .trackers/z-nile/issues/active/c0782/c0782.md:187 (not a criterion; placeholder "none" under Observed that the tool derives a claim from) | .trackers/z-nile/issues/active/c0782/check.sh:76 (not a criterion; no Observed check exists) | z-nile/go/internal/trackerfmt/done_check_digest.go:1 (not a criterion) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/query/acceptance.go | c0782:P1, c0782:AC1, c0782:AC2, c0782:AC4 |
| z-nile/go/internal/cmd/query/acceptance_test.go | c0782:AC2, c0782:AC5 |
| z-nile/go/internal/trackerfmt/acceptance_audit.go | c0782:P1, c0782:AC1, c0782:AC2, c0782:AC4 |
| z-nile/go/internal/trackerfmt/done_check_digest.go | c0782:P1, c0782:AC1, c0782:AC3, c0782:AC5 |
| z-nile/go/internal/trackerfmt/done_check_digest_test.go | c0782:AC1, c0782:AC2, c0782:AC3, c0782:AC5 |
| z-nile/go/internal/trackerfmt/overrides.go | c0782:P1, c0782:AC1, c0782:AC2 |
