# Trace: R0373

Commit: 2d562c7adabf963c6602cc52a41ade3c2732b1b5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0665:P1: Sequestered `acceptance/` specs and promoted specs routinely over-pin incidental details (full prompt prose like `c0594` -> `c0633`, exact file counts like `c0557`, or internal helper filenames like `c0524` G22), and compile-only "expected red" runs miss unsatisfiable runtime assertions (`c0611` in `R0326`)—turning 2-minute test fixes into full stop -> `./zn rework` -> re-review -> re-approval cycles. |  |  |  |
| c0665:S1: Go only, no Luau: update `z-nile/skills/z-design/SKILL.md` and `z-nile/skills/zz-review/SKILL.md` (Design mode) to (1) ban incidental byte/structure pinning outside the ticket's owned contract (pin structural invariants and anchor phrases instead), (2) make over-pinning adjacent surface a `high` finding in Design mode, (3) require a throwaway-prototype green-run in `$TMPDIR` for `normal`/`risky` sequestered acceptance specs during prep, and (4) keep `acceptance/` minimal and black-box while putting helper/mutant/edge-case tests in editable `*_test.go` files; pinned by a Go unit test. |  |  |  |
| c0665:AC1: `z-nile/skills/z-design/SKILL.md` (`## 4. Write the executable acceptance`) states for new designs only (without retroactively rewriting existing approved rafts or already-promoted tests) that authors must pin structural invariants and anchor phrases within the owned contract instead of incidental details, notes over-pinning adjacent surface is a `high` finding in Design mode, caps sequestered `acceptance/` to black-box contract assertions with at most one test per checked `ACn` (helper, mutant, and edge-case tests in editable `*_test.go` files), and requires a stub-fixture sanity check for `normal`/`risky` tickets under `./zn run --time` using a minimal synthetic stub (not a throwaway implementation) to confirm assertions are reachable and satisfiable at runtime. |  |  |  |
| c0665:AC2: `z-nile/skills/zz-review/SKILL.md` (`## Design mode`) adds a review check flagging over-pinning adjacent surface outside the owned contract as `high` (pinning structural invariants and anchor phrases instead), verifying the stub-fixture sanity check record for `normal`/`risky` tickets (confirming assertions are reachable and satisfiable without a throwaway implementation), and verifying new designs keep `acceptance/` black-box with at most one test per checked `ACn` and helper/mutant/edge-case tests in editable `*_test.go` files. |  |  |  |
| c0665:AC3: `z-nile/go/internal/cmd/checkdesign/overpin_docs_test.go` exists (with `t.Parallel()` and `// affected:` directives for both skill paths), `z-nile/go/internal/goaffected/goaffected.go` maps both skill paths to `internal/cmd/checkdesign` in `WatchedScripts()`, `acceptance/` contains no `.luau` files, and `gofmt -l`, `go vet`, and `go test -count=1` pass for `./internal/cmd/checkdesign`, `./internal/goaffected`, and `./internal/modtest`. |  |  |  |
| c0665:AC4: none |  |  |  |
| c0665:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/checkdesign/overpin_docs_test.go |  |
| z-nile/go/internal/goaffected/goaffected.go |  |
