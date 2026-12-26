# decisions

## D1 | implementation | 2026-12-26 | Update command count 99 to 100 and sync cachepaths allowlist
- Trigger: choice
- Choice: Increment nativeGoCommands expected count from 99 to 100 in commands_test.go and gostatus_test.go, update staged_test.go to expect merged wording, and update only main.go's watch-kick entry in cachepaths.luau
- Alternatives: Leave stale 92->93 count from prep doc; also edit stateutil/render.go outside Touched modules
- Pros: Matches current origin/main (99 existing commands), keeps diff minimal, and keeps TestZnGuardsTwin/cache-paths green
- Cons: Touches two files (staged_test.go and cachepaths.luau) not originally listed in prep Touched modules
- Ref: none

## D2 | implementation | 2026-12-26 | Align two pre-existing stale pins exposed by unsuspending c0117 and c0522
- Trigger: guess
- Choice: Update c0117/docs.spec.luau:161 and c0522/new-status-close.spec.luau:323 to match origin/main wording without touching production files
- Alternatives: Revert zz-execute/SKILL.md and trackerfmt/rounds.go (breaks TestPortGolden); escalate and halt on pre-existing suspended spec drift
- Pros: Turns z-nile/check.sh --affected green with minimal diff inside already-overridden specs
- Cons: Expands the diff in two overridden specs by one line each and requires re-approval because guesses.md gained G4
- Ref: G4
