# decisions

## D1 | design | 2026-12-30 | Target z-idea/SKILL.md and drop z-ticket alias edit
- Trigger: choice
- Choice: Edit z-nile/skills/z-idea/SKILL.md and z-nile/README.md; keep z-nile/skills/z-ticket/SKILL.md as an 8-line redirect alias
- Alternatives: Duplicate the rule inside z-ticket/SKILL.md or keep targeting z-ticket/SKILL.md
- Pros: Matches live skill after c0436, keeps single source of truth, honors Q2 Option A
- Cons: Supersedes old 2026-11-05 review rounds 1-5
- Ref: none

## D2 | design | 2026-12-30 | Replace byte-for-byte Luau spec with anchor-based Go acceptance tests
- Trigger: choice
- Choice: Use stdlib-only Go acceptance/intent_confirm_test.go with anchor/ordering invariants and run promoted Go checks in AC7
- Alternatives: Keep suspended Luau byte-for-byte docs.spec.luau and full-block shell pin
- Pros: Follows z-design step 4 Go-only rule and c0665 anti-overpinning; reduces conflict risk with c0260
- Cons: Does not catch a subtle contradictory sentence inserted elsewhere in the skill file
- Ref: none
