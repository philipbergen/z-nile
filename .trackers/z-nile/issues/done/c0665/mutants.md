# Mutants for c0665

Run under `./zn run --time 120 -- bash -c 'source z-nile/lib/fence.sh && pickman_signal_jail --require -- ...'`, reverting each edit with `git restore <file>` after verifying the assertion failure.

| rule | spec :: case | mutant | result |
| --- | --- | --- | --- |
| R1 | `internal/cmd/checkdesign/overpin_docs_test.go` :: `TestOverpinDocs` | Replace `pin structural invariants and anchor phrases` with `pin exact wording` in `z-nile/skills/z-design/SKILL.md` (exit 1: `missing anchor phrase "structural invariants"`, `missing anchor phrase "anchor phrases"`) | killed |
| R2 | `internal/cmd/checkdesign/overpin_docs_test.go` :: `TestOverpinDocs` | Replace `Over-pinning adjacent surface is a **high** finding` with `Over-pinning other surface is a note` in `z-nile/skills/z-design/SKILL.md` (exit 1: `missing anchor phrase "adjacent surface"`) | killed |
| R3 | `internal/cmd/checkdesign/overpin_docs_test.go` :: `TestOverpinDocs` | Replace `Stub-fixture sanity check` with `Optional sanity check` in `z-nile/skills/z-design/SKILL.md` (exit 1: `missing anchor phrase "stub-fixture"`) | killed |
| R4 | `internal/cmd/checkdesign/overpin_docs_test.go` :: `TestOverpinDocs` | Replace `at most one test per checked` with `multiple tests per` in `z-nile/skills/z-design/SKILL.md` (exit 1: `missing anchor phrase "one test per checked"`) | killed |
| R5 | `internal/cmd/checkdesign/overpin_docs_test.go` :: `TestOverpinDocs` | Replace `Over-pinning & stub-fixture check` with `Style & optional check` in `z-nile/skills/zz-review/SKILL.md` (exit 1: `missing anchor phrase "over-pinning"`) | killed |
| R6 | `acceptance/overpin_test.go` :: `TestAC3_GoUnitTestAndAffectedWiring` | Delete `{"z-nile/skills/z-design/SKILL.md", []string{"internal/cmd/checkdesign"}},` from `WatchedScripts()` in `z-nile/go/internal/goaffected/goaffected.go` (exit 1: `WatchedScripts is missing row mapping z-nile/skills/z-design/SKILL.md -> internal/cmd/checkdesign`) | killed |
