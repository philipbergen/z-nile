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

## D3 | implementation | 2026-12-26 | Supersede D1/D2 with full six-edit c0117/c0522 inventory and F2 stateutil/render.go update
- Trigger: guess
- Choice: List all six pre-existing drift fixes in c0117/docs.spec.luau:161 and c0522/new-status-close.spec.luau:136,236,292,297,323 (f0530 Steelman fixture and four c0734 bare-zn expectations) and update stateutil/render.go plus cachepaths.luau:349 per final-review-001 F2
- Alternatives: Edit pushed G4 and append-only D2 in place (violates immutability); leave stateutil/render.go stale (leaves zn new banner omitting publish)
- Pros: Preserves guesses.md immutability and decisions.md append-only history while giving the owner an exact approval inventory and updating UsageText
- Cons: Adds G5/D3 entries and requires refreshing explainer.html contract hash
- Ref: G5

## D4 | implementation | 2026-12-27 | Apply Option A bare-zn alias notice per owner ruling on F1
- Trigger: choice
- Choice: Update land.go:108, c0372.md (rule 5 and lines 68, 130), wave_b3_test.go:25, land_test.go:615, the 6 golden-land__*.txt twins, and acceptance/nomenclature_test.go:428 (leaving line 371 AGENTS.md doc assertion unchanged) to emit and assert bare zn land / zn publish.
- Alternatives: Option B: add c0734/go_output_sweep_test.go to c0372 Overrides allowing ./zn in land.RunAlias
- Pros: Zero exceptions to c0734 bare-zn sweep and fulfills owner Option A ruling
- Cons: Adapts sequestered acceptance/nomenclature_test.go:428, requiring Acceptance audit in final-review-002 and re-approval of c0372
- Ref: G6
