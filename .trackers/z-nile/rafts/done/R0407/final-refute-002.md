# Final refute 002: R0407

- F1: refuted: owner explicitly authorized these fixture-only edits on 2026-12-22 (`"yes"`), recorded under `## Open to the human` in `f0339.md`; `ZN_REAL_GIT` is now also preserved in `docs_and_template_test.go:115` (d6321c6a1) so AC3 passes under `./zn dispatch` too; consequences: none.
- F2: refuted: owner explicitly authorized the 10 lockstep `z-nile/tests/acceptance/c0594/` golden/fixture updates to land with `R0407` on 2026-12-22 (`"yes"`), recorded under `## Open to the human` in `f0339.md`; consequences: `porttest` green.
- F3: fixed d6321c6a1: added `TestWarnPageNotOnMain` and `TestApproveExplainerGates` in `z-nile/go/internal/cmd/approve/approve_test.go` covering `WarnPageNotOnMain` (identical, modified, missing on main), missing-page refusal before opening/prompting on `approveMainPlumbing`, and `n`/EOF/`yes` answers; verified `go test ./internal/cmd/approve` passes; consequences: none.
