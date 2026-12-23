# Trace: R0407

Commit: 8b489fab49296610210c6483b8e05e995922ca82

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0339:P1: A person approving a ticket in z-nile is asked to answer y or n without first being shown a plain-words explanation, with before and after diagrams, of the idea and its design. | .trackers/z-nile/issues/active/f0339/f0339.md:21 | .trackers/z-nile/issues/active/f0339/check.sh:12 | z-nile/go/internal/cmd/approve/approve.go:572 |
| f0339:S1: z-nile records one self-contained HTML page per ticket that explains the idea and design in simple words, with a diagram of the system before, a high-level list of what changes where (which files get which functions and types), a diagram of the system after, and the pros and cons behind each choice, and the approve command opens that page rendered in the system's default app for `.html` files (the default browser, via `open` on macOS) and then waits for a y/n answer at the prompt. | .trackers/z-nile/issues/active/f0339/f0339.md:33 | .trackers/z-nile/issues/active/f0339/check.sh:12 | z-nile/go/internal/explainer/explainer.go:292, z-nile/go/internal/cmd/approve/page.go:18, z-nile/go/internal/cmd/approve/approve.go:572 |
| f0339:AC1: `z-nile/go` passes `gofmt -l`, `go vet ./...`, stdlib-only `go.mod`, exported doc-comment AST checks, zero `.luau`/`perl`/`os.Chdir` in new files, pure `internal/explainer` imports, exhaustive hooks across `explainer`, `explain`, `approve`, `guardutil`, `trace`, and `cmd/zn`, and Go unit suites across `internal/explainer`, `internal/cmd/{explain,approve,guardutil,trace}`, and `cmd/zn`. | .trackers/z-nile/issues/active/f0339/f0339.md:263 | .trackers/z-nile/issues/active/f0339/check.sh:10 | z-nile/go/internal/explainer/explainer.go:1, z-nile/go/internal/cmd/explain/explain.go:1, z-nile/go/internal/cmd/approve/page.go:1, z-nile/go/internal/cmd/guardutil/layergit.go:54, z-nile/go/internal/cmd/trace/trace.go:120 |
| f0339:AC2: End-to-end native Go `./zn explain` validates every shape, diagram, Touched-module, choice, `zn-fill`, and self-contained/no-script/no-fetch rule (with `xmlns` exempt and case-insensitive matching) and refuses missing pages, raft IDs, unknown flags, and bad arity; `./zn approve` refuses missing, uncommitted, stale, incomplete, or fetching pages before opening or asking, opens valid pages via `open`/`xdg-open` before prompting `Approve <id>, contract <12 hex>? [y/N]` on `/dev/tty` (warning only if the opener fails), records nothing on `n`/`ye`/EOF or TOCTOU contract changes, records on `y` even when the test process sets agent/dispatch markers, and warns in `count()` only before direct `origin/main` publish or unpushed local branches when `explainer.html` differs from or is absent on `origin/main` (silent on `prep-<slug>` and identical `origin/main` pages). | .trackers/z-nile/issues/active/f0339/f0339.md:264 | .trackers/z-nile/issues/active/f0339/check.sh:12 | z-nile/go/internal/cmd/explain/explain.go:47, z-nile/go/internal/cmd/approve/approve.go:572, z-nile/go/internal/cmd/approve/plumbing.go:298, z-nile/go/internal/cmd/approve/plumbing.go:428, z-nile/go/internal/cmd/approve/page.go:18, z-nile/go/cmd/zn/front.go:27 |
| f0339:AC3: `z-nile/templates/explainer.html` exists and has only `zn-contract` and `class="zn-fill"` problems against a real contract; `./zn --help` lists `explain` beside `approve`; `z-design`, `zz-rules`, `zz-review`, `zz-execute`, `z-ready`, `z-nile/README.md`, and the Go no-approval refusal document the explainer page while preserving existing pinned sentences; `acceptance/` contains zero `.luau`/`.spec.luau` files; and `TestLiveSpecsWatchEveryGoSource` (`./cmd/znlive`) passes with every new non-test Go file watched. | .trackers/z-nile/issues/active/f0339/f0339.md:265 | .trackers/z-nile/issues/active/f0339/check.sh:14 | z-nile/templates/explainer.html:1, z-nile/go/cmd/zn/main.go:100, z-nile/go/cmd/zn/commands.go:23, z-nile/go/cmd/zn/wave_b3.go:28, z-nile/go/internal/cmd/approve/approve.go:349 |
| f0339:AC4: `f0339`'s own explainer page passes `./zn explain f0339`. | .trackers/z-nile/issues/active/f0339/f0339.md:266 | .trackers/z-nile/issues/active/f0339/check.sh:19 | z-nile/go/internal/cmd/explain/explain.go:47 |
| f0339:AC5: JC1: `f0339`'s own `explainer.html` and `z-nile/templates/explainer.html` explain in plain words. Rubric: pass when a reader who knows git but not z-nile can say, from the page alone, what changes for the approver, which files change, and one trade-off; sentences are mostly short (~20 words or fewer) with each z-nile term (contract, worktree, `approval.md`) explained where it first appears; the before and after SVG diagrams differ in the part this issue adds. Fail on unexplained jargon, a diagram contradicting the Design, or a choice with no real con. Ruled by the final reviewer. | .trackers/z-nile/issues/active/f0339/f0339.md:269 | .trackers/z-nile/issues/active/f0339/check.sh:19 | z-nile/templates/explainer.html:1 |
| f0339:AC6: OC1: On macOS, in a prep worktree with a design-ready issue and valid `explainer.html`, run `./zn approve <id>`: the page opens rendered in the default browser (diagrams drawn, not raw markup), the terminal prompts `Approve <id>, contract <12 hex>? [y/N] `, and typing `n` leaves `git status` clean. | .trackers/z-nile/issues/active/f0339/f0339.md:272 | .trackers/z-nile/issues/active/f0339/check.sh:12 | z-nile/go/internal/cmd/approve/page.go:18 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0339:AC1, f0339:AC3 |
| z-nile/go/cmd/zn/commands_test.go | f0339:AC1, f0339:AC3 |
| z-nile/go/cmd/zn/front.go | f0339:AC2 |
| z-nile/go/cmd/zn/main.go | f0339:AC1, f0339:AC3 |
| z-nile/go/cmd/zn/wave_b3.go | f0339:AC2, f0339:AC3 |
| z-nile/go/internal/cmd/approve/approve.go | f0339:P1, f0339:S1, f0339:AC1, f0339:AC2, f0339:AC3 |
| z-nile/go/internal/cmd/approve/approve_test.go | f0339:AC1, f0339:AC2 |
| z-nile/go/internal/cmd/approve/batch_test.go | f0339:AC1, f0339:AC2 |
| z-nile/go/internal/cmd/approve/page.go | f0339:S1, f0339:AC1, f0339:AC2, f0339:AC6 |
| z-nile/go/internal/cmd/approve/plumbing.go | f0339:AC2 |
| z-nile/go/internal/cmd/approve/walk.go | f0339:AC1, f0339:AC2 |
| z-nile/go/internal/cmd/explain/explain.go | f0339:AC1, f0339:AC2 |
| z-nile/go/internal/cmd/explain/explain_test.go | f0339:AC1, f0339:AC2 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0339:AC1 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | f0339:AC1 |
| z-nile/go/internal/cmd/guardutil/layergit.go | f0339:AC1 |
| z-nile/go/internal/cmd/trace/trace.go | f0339:AC1 |
| z-nile/go/internal/cmd/trace/trace_test.go | f0339:AC1 |
| z-nile/go/internal/explainer/explainer.go | f0339:S1, f0339:AC1, f0339:AC2 |
| z-nile/go/internal/explainer/explainer_test.go | f0339:AC1, f0339:AC2 |
| z-nile/go/internal/porttest/port_cases_test.go | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__check.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-ready.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__flushes-a-run-row.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__rafting-gate.txt | f0339:AC3 |
| z-nile/go/internal/porttest/testdata/port/golden-work__takes-a-ready-raft.txt | f0339:AC3 |
| z-nile/templates/explainer.html | f0339:AC3, f0339:AC5 |
| z-nile/tests/acceptance/c0594/golden-approve__apply.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__check.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__publish.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-approve__records.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-ready.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__flushes-a-run-row.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__other-review-modes.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-dispatch__rafting-gate.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/golden-work__takes-a-ready-raft.txt | f0339:AC3 |
| z-nile/tests/acceptance/c0594/port_cases_test.go | f0339:AC3 |
