# decisions

## D1 | design | 2026-12-27 | Stateless session preference via --prefer and ZN_PREFER
- Trigger: choice
- Choice: Accept --prefer <model-or-family> on zn work and zn work next, propagating within the session through ZN_PREFER (mirroring --cli / ZN_CLI) with zero files written to disk
- Alternatives: Persist session preferences in a .cache file or znlive worker RPC; edit .models.toml temporarily
- Pros: Zero new state files or daemon RPCs, cannot leak across sessions, honors Non-goal against persistent preference configs, works identically offline and in tests
- Cons: Callers invoking zn work next directly must pass --prefer or export ZN_PREFER
- Ref: none

## D2 | design | 2026-12-27 | Exact-effort vs family matching semantics
- Trigger: choice
- Choice: When prefer specifies an effort suffix or -fast, require exact case-insensitive model ID match; otherwise match exact ID first then family (honoring explicit catalog Family overrides) using existing IdentityOf and IsModelID
- Alternatives: Always promote same-family entries even when an effort suffix is given; add a separate short-name alias matcher
- Pros: Reuses guardutil's single IdentityOf/IsModelID reader, avoids silently routing --prefer gemini-4-neon-high to low, keeps PreferOrder and MatchesPrefer unified
- Cons: Users must type the full family name (e.g. gemini-4-neon) rather than a nickname
- Ref: none

## D3 | design | 2026-12-27 | Keep z-work skill docs unchanged and sync porttest golden
- Trigger: choice
- Choice: Leave z-nile/skills/z-work/SKILL.md and z-nile/go/internal/cmd/work/z-work.md unchanged to respect the non-Go Non-goal, while updating z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt line 33 to match work/cmd.go usage
- Alternatives: Edit z-work/SKILL.md and z-work.md in this ticket; leave usage string stale without --prefer
- Pros: Strictly honors the Non-goal against non-Go edits, keeps TestDefaultWorkSkill and TestPortGolden green, matches f0727 precedent for updating the golden
- Cons: Skill prose documents --prefer in a follow-up doc chore if desired
- Ref: none
