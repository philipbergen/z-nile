# Trace: R0381

Commit: 784f2da8373e951f29b553dae7101f9c4975a634

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0716:P1: Nine promoted acceptance specs (`z-nile/tests/acceptance/f0464/docs.spec.luau`, `z-nile/tests/acceptance/c0116/docs.spec.luau`, `z-nile/tests/acceptance/c0116/plan-cli.spec.luau`, `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau`, `z-nile/tests/acceptance/c0546/cli-parity.spec.luau`, `z-nile/tests/acceptance/c0266/docs.spec.luau`, `z-nile/tests/acceptance/c0594/port_golden_test.go` including `golden-idea__draft-and-challenge.txt`, `z-nile/tests/acceptance/c0636/narrowed.spec.luau`, and `z-nile/tests/acceptance/c0638/narrowed.spec.luau`) currently pin pre-f0715 behavior that f0715 (concept-coupled raft packing, mixed chore layers inside feature/defect rafts, and capture-time raft cohort hints) deliberately changes, blocking f0715 from landing while keeping `main` green. |  |  |  |
| c0716:S1: Narrow only the conflicting assertions in `z-nile/tests/acceptance/f0464/docs.spec.luau`, `z-nile/tests/acceptance/c0116/docs.spec.luau`, `z-nile/tests/acceptance/c0116/plan-cli.spec.luau`, `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau`, `z-nile/tests/acceptance/c0546/cli-parity.spec.luau`, `z-nile/tests/acceptance/c0266/docs.spec.luau`, `z-nile/tests/acceptance/c0594/port_golden_test.go` (including `golden-idea__draft-and-challenge.txt`), `z-nile/tests/acceptance/c0636/narrowed.spec.luau`, and `z-nile/tests/acceptance/c0638/narrowed.spec.luau` so they pass on both current `main` and post-f0715 behavior while keeping all unrelated assertions and anchors intact (such as `c0116/claims`, `c0523/ready-stop-start`, `c0458/docs`, `c0476/agents-md`, `f0464/ready`, and non-conflicting anchors in `c0636`/`c0638`). |  |  |  |
| c0716:AC1: the six edited promoted files match merge-base plus exact c0716 hunks and kill comment-join and deleted-assertion mutants, the four unmodified files keep their anchors, c0594/port_golden_test.go matches its Go twin, and no undeclared promoted spec, skill, doc, or runtime Go file changed |  |  |  |
| c0716:AC2: the narrowed and preserved Luau acceptance specs plus c0049/spec-isolation.spec.luau pass with ZN_LUAU_SPECS=run |  |  |  |
| c0716:AC3: c0594/port_golden_test.go and its Go twin match byte-for-byte with golden-idea__draft-and-challenge.txt untouched, pass gofmt and go vet, and pass TestPortGolden/idea/draft-and-challenge |  |  |  |
| c0716:AC4: none |  |  |  |
| c0716:AC5: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/tests/acceptance/c0594/port_golden_test.go |  |
