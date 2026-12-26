# decisions

## D1 | design | 2026-12-25 | Implement zn hooks in Go using existing fsx.ReplaceFile
- Trigger: choice
- Choice: Build internal/cmd/hooks (pure plan.go + thin hooks.go calling fsx.ReplaceFile with 0755) alongside the 77-line POSIX sh reference-transaction hook
- Alternatives: Keep pre-cutover Luau/Perl files (rejected by reach-check and c0524) or shell out to chmod/mv around replace-file (race window where hook is non-executable)
- Pros: Zero Perl/Luau helpers, atomic executable install via existing fsx.ReplaceFile, no fencerules.luau allow-list widening, no c0055/setup-run override
- Cons: Requires replacing the old pre-cutover Luau acceptance specs with Go *_test.go acceptance tests
- Ref: none

## D2 | design | 2026-12-25 | Run ./zn hooks inside setup.sh existing zn-executable guard
- Trigger: assumption
- Choice: Place say repository hook and ./zn hooks || install_rc=$? inside setup.sh's existing if [[ -x ./zn ]] block before say gate
- Alternatives: Call ./zn hooks unconditionally and override promoted c0055/setup-run.spec.luau to link a fake ./zn stub
- Pros: Matches existing zn install and zn doctor handling in setup.sh and keeps c0055/setup-run.spec.luau green unmodified (Overrides: none)
- Cons: If a host lacks ./zn completely, setup.sh skips hook install until the gate stage runs
- Ref: none
