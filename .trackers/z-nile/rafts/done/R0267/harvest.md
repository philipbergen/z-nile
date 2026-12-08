# Harvest: R0267

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `doctor.go` used `ReplaceAllString` instead of `ReplaceAllLiteralString` on `$CLAUDE_PROJECT_DIR`, and fixtures seeded unquoted settings instead of `.claude/settings.json`'s real quoted command form
- final-review-001 F2 (erred zz-execute): one-off: local Wave A3 dispatch in `main.go` omitted `appendRokitBin`, and `appendRokitBin` skipped env slices lacking a `PATH=` entry
- final-review-001 F3 (erred zz-execute): one-off: `model.go` duplicated `levelOf` instead of reusing `query/rounds.go`'s `ItemRiskLevel`, drifting on invalid-risk diagnostics and raft `issues:` missing-member floor
- final-review-001 F4 (erred zz-execute): one-off: `audit.go` passed absolute `root + "/" + recRel` instead of `"./" + recRel` into `ProvenanceProblems`
- final-review-001 F5 (erred zz-execute): zz-execute/go-exec-resolves-from-child-env-path
- final-review-001 F6 (erred zz-execute): one-off: duplicate TOML parser in `query/tributaries.go`, duplicate `Order` in `stack.go`, and unreachable dead lines in `checkdesign.go`
