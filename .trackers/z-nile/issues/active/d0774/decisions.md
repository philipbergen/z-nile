# decisions

## D1 | design | 2026-12-25 | Rename acceptance_test.go helpers and keep risk: normal
- Trigger: choice
- Choice: Rename package-scoped runGit and writeFile in z-nile/go/internal/cmd/query/acceptance_test.go to accRunGit and accWriteFile, leave newAccFixture and all other query test files untouched, and keep risk: normal with a Go acceptance test.
- Alternatives: Edit promoted c0546/cli-and-basic-cmds.spec.luau to suffix its helpers; extract a shared test-helper package; or mark risk: easy with a .spec.luau short note.
- Pros: Matches c0570 non-goals (never editing promoted specs), follows query_test.go/c0546 file-prefix convention with zero new packages or exports, and complies with c0720 Go acceptance test policy.
- Cons: Touches 99 call-site lines in one test file and uses one final review round instead of the easy short-note path.
- Ref: none
