# Trace: R0439

Commit: 87d2d40c599752c8baf5792bd52ee76b9fd3109c

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0601:P1: Raw hunches, questions and concerns are dug up by hand or lost, because no stage records them with the evidence needed to decide whether they become an issue. | .trackers/z-nile/issues/active/f0601/f0601.md:127 | .trackers/z-nile/issues/active/f0601/check.sh:32 | z-nile/go/internal/cmd/pdi/pdi.go:230 |
| f0601:S1: A new `z-pdi` stage (`./zn pdi` and `/z-pdi`) records each hunch as its own PDI folder in the project's tracker, lands that folder by pull request, has an agent add a report of read-only evidence (measurements, code inspection, logs, broad internet/web research, prior art), and then either promotes the PDI into a z-idea issue that links the report or closes it as not pursued, outside the backlog. | .trackers/z-nile/issues/active/f0601/f0601.md:42 | .trackers/z-nile/issues/active/f0601/check.sh:31 | z-nile/go/internal/cmd/pdi/pdi.go:54 |
| f0601:AC1: `pdi` is registered sorted in `nativeGoCommands`, `--help` lists subcommands (`new`, `list`, `show`, `report`, `check`, `promote`, `close`), and `z-nile/skills/z-pdi/SKILL.md` passes `./zn skills --check` (with canonical `## Lessons` pointer and no `## Headless` heading). | .trackers/z-nile/issues/active/f0601/f0601.md:46 | .trackers/z-nile/issues/active/f0601/check.sh:31 | z-nile/go/cmd/zn/commands.go:47 |
| f0601:AC2: `pdi new` allocates unique `PNNNN` IDs across all registered project roots without touching `.trackers/next`, refuses invalid slugs, unknown projects, and mutating calls in the main checkout (when `origin` exists), while `list` and `show` stay read-only and work in the main checkout. | .trackers/z-nile/issues/active/f0601/f0601.md:169 | .trackers/z-nile/issues/active/f0601/check.sh:32 | z-nile/go/internal/cmd/pdi/pdi.go:230 |
| f0601:AC3: `pdi report` scaffolds (`--template`, refusing overwrite) and validates (`--file` or in-place) required evidence sections (`## Scope`, `## Findings`, `### Measurements`, `### Code inspection`, `### Logs`, `### Web research & prior art`, `## Recommendation`), transitions `open` to `reported`, and refuses incomplete reports or terminal states. | .trackers/z-nile/issues/active/f0601/f0601.md:172 | .trackers/z-nile/issues/active/f0601/check.sh:33 | z-nile/go/internal/cmd/pdi/pdi.go:373 |
| f0601:AC4: `pdi check` enforces write isolation to `<root>/pdis/<P-id>/` against `--base` (default `origin/main`) and working tree status, naming any offending file outside the PDI folder, and rejects invalid frontmatter or report schema. | .trackers/z-nile/issues/active/f0601/f0601.md:173 | .trackers/z-nile/issues/active/f0601/check.sh:34 | z-nile/go/internal/cmd/pdi/pdi.go:448 |
| f0601:AC5: `pdi promote` requires `status: reported` with a valid `report.md`, creates a `z-idea` issue linking `<P-id>` and `<root>/pdis/<P-id>/report.md`, updates only `<root>/pdis/<P-id>/<P-id>.md` to `status: promoted` with `promoted_issue: <id>`, and refuses `open`, `promoted`, or `closed` states. | .trackers/z-nile/issues/active/f0601/f0601.md:174 | .trackers/z-nile/issues/active/f0601/check.sh:35 | z-nile/go/internal/cmd/pdi/pdi.go:524 |
| f0601:AC6: `pdi close` requires a non-empty single-line reason, transitions to `closed` outside the backlog (ignored by `./zn list` and `./zn audit`), refuses terminal states, and `internal/pdi` stays pure Go (no `os`, `os/exec`, `io/fs`, `net`, `syscall` imports) with clean `gofmt` and `go vet`. | .trackers/z-nile/issues/active/f0601/f0601.md:175 | .trackers/z-nile/issues/active/f0601/check.sh:36 | z-nile/go/internal/cmd/pdi/pdi.go:635 |
| f0601:AC7: none | .trackers/z-nile/issues/active/f0601/f0601.md:257 | .trackers/z-nile/issues/active/f0601/check.sh:31 | z-nile/go/internal/cmd/pdi/pdi.go:54 |
| f0601:AC8: none | .trackers/z-nile/issues/active/f0601/f0601.md:260 | .trackers/z-nile/issues/active/f0601/check.sh:31 | z-nile/go/internal/cmd/pdi/pdi.go:54 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0601:AC1 |
| z-nile/go/cmd/zn/commands_test.go | f0601:AC1 |
| z-nile/go/cmd/zn/main.go | f0601:AC1 |
| z-nile/go/cmd/zn/wave_d1.go | f0601:AC1, f0601:S1 |
| z-nile/go/cmd/zn/wave_ported_test.go | f0601:AC1 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0601:AC1 |
| z-nile/go/internal/cmd/pdi/pdi.go | f0601:P1, f0601:S1, f0601:AC1, f0601:AC2, f0601:AC3, f0601:AC4, f0601:AC5, f0601:AC6 |
| z-nile/go/internal/cmd/pdi/pdi_test.go | f0601:AC2, f0601:AC3, f0601:AC4, f0601:AC5 |
| z-nile/go/internal/pdi/pdi.go | f0601:P1, f0601:S1, f0601:AC2, f0601:AC3, f0601:AC4, f0601:AC5, f0601:AC6 |
| z-nile/go/internal/pdi/pdi_test.go | f0601:AC2, f0601:AC3, f0601:AC4, f0601:AC5, f0601:AC6 |
