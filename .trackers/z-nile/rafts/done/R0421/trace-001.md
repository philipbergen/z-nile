# Trace: R0421

Commit: dc93ef9960ce28f2920dfc586acf724209573ea5

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0731:P1: During design and execution, detect and flag backlog tickets made obsolete or superseded by the ticket being designed or landed | .trackers/z-nile/issues/active/f0731/f0731.md:33 | .trackers/z-nile/issues/active/f0731/check.sh:78 | z-nile/go/internal/cmd/done/done.go:1244 |
| f0731:AC1: `obsolescence.Scan` flags open backlog candidates for `explicit-supersede`, `target-deleted` (exact deleted file, renamed old path, fully removed directory, exact unfenced body file path), `duplicate-title` (normalized length >= 8), and `targets-covered` (single added non-trivial target or 2+ covered non-trivial targets), with priority deduplication, ascending ID sort, and exclusions for landed members, non-backlog/`closed*` tickets, `depends_on`, and `.trackers/`. | .trackers/z-nile/issues/active/f0731/f0731.md:174 | .trackers/z-nile/issues/active/f0731/check.sh:72 | z-nile/go/internal/obsolescence/obsolescence.go:211 |
| f0731:AC2: `ParseDiffTree` excludes `.trackers/` and parses `A`/`M`/`D`/`R*`, `FormatStdout` and `FormatPRSection` return `""` on 0 candidates and escape table cells, and `MergePRSection` replaces/appends `## Obsolescence sweep` idempotently. | .trackers/z-nile/issues/active/f0731/f0731.md:175 | .trackers/z-nile/issues/active/f0731/check.sh:74 | z-nile/go/internal/obsolescence/obsolescence.go:84 |
| f0731:AC3: `deliveryutil.RunObsolescenceSweep` reads only backlog issue folders across all registered roots without modifying any file, resolves both repo-root and project-home `### Touched modules` conventions, and `deliveryutil.UpdateObsolescencePR` skips `gh` on empty section, queries `--state all`, preserves existing body via `gh pr view`, edits via `gh pr edit --body-file -`, and warns to stderr without error on `gh` failure. | .trackers/z-nile/issues/active/f0731/f0731.md:176 | .trackers/z-nile/issues/active/f0731/check.sh:76 | z-nile/go/internal/cmd/deliveryutil/obsolescence.go:19 |
| f0731:AC4: `./zn done` runs the obsolescence sweep post-push (direct and train paths), prints candidates to stdout without modifying unrelated backlog tickets, and updates the landed top-layer PR description strictly post-push when candidates are found. | .trackers/z-nile/issues/active/f0731/f0731.md:177 | .trackers/z-nile/issues/active/f0731/check.sh:78 | z-nile/go/internal/cmd/done/done.go:1244 |
| f0731:AC5: `internal/obsolescence` imports only the Go standard library (no `znile/` or `os/exec`), `acceptance/` contains no `.luau` files, and touched packages plus `internal/modtest` pass `gofmt -l`, `go vet`, and `pickman_signal_jail -- go test`. | .trackers/z-nile/issues/active/f0731/f0731.md:178 | .trackers/z-nile/issues/active/f0731/check.sh:80 | z-nile/go/internal/obsolescence/obsolescence.go:1 |
| f0731:AC6: none | .trackers/z-nile/issues/active/f0731/f0731.md:181 | .trackers/z-nile/issues/active/f0731/check.sh:80 | z-nile/go/internal/obsolescence/obsolescence.go:1 |
| f0731:AC7: none | .trackers/z-nile/issues/active/f0731/f0731.md:184 | .trackers/z-nile/issues/active/f0731/check.sh:80 | z-nile/go/internal/obsolescence/obsolescence.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/deliveryutil/obsolescence.go | f0731:P1, f0731:AC3, f0731:AC5 |
| z-nile/go/internal/cmd/done/done.go | f0731:P1, f0731:AC4, f0731:AC5 |
| z-nile/go/internal/cmd/done/obsolescence_base_test.go | f0731:AC4, f0731:AC5 |
| z-nile/go/internal/obsolescence/obsolescence.go | f0731:P1, f0731:AC1, f0731:AC2, f0731:AC5 |
| z-nile/go/internal/obsolescence/obsolescence_test.go | f0731:AC1, f0731:AC2, f0731:AC5 |
