# decisions

## D1 | design | 2026-12-27 | Minimal root catalog and offers seed
- Trigger: choice
- Choice: Seed root .models.toml with 16 unique catalog entries and per-CLI offers derived strictly from the checked-in lineup, keeping every explicit CLI table intact
- Alternatives: Drop explicit CLI tables in favor of catalog-only resolution; or leave root .models.toml unseeded
- Pros: Zero routing drift on main, satisfies c0494/c0500/f0661/f0612/c0492 unchanged, unblocks f0802 and f0803
- Cons: Root CLI tables temporarily duplicate what [catalog] already lists
- Ref: none

## D2 | design | 2026-12-27 | Shared offeredForCLI matching rule
- Trigger: choice
- Choice: Share offeredForCLI (exact id match or base model match on effort-flag CLIs) between notOffered validation and catalogLevel derivation
- Alternatives: Match base model only (breaks exact effort-carrying offers); or match full id only (breaks seed-s1b grok-4.7 offer)
- Pros: One matcher for validation and derivation; supports both grok-4.7 and exact claude-opus-5-5-high offers
- Cons: Two-branch predicate instead of one
- Ref: none

## D3 | design | 2026-12-27 | Split --prefer and --consent out of f0421
- Trigger: assumption
- Choice: Deliver [catalog], offers, and strict preference order resolution in f0421; track session --prefer in f0802 and --consent substitutes in f0803
- Alternatives: Bundle all three gaps into one large risky ticket
- Pros: Smaller, verifiable Go diff matching owner 2026-12-26 Bucket A #1 Q2/Q4 rulings
- Cons: Three sequential tickets instead of one
- Ref: none

## D4 | design | 2026-12-27 | Reconcile G1-G22 and retain modelOfCLI guards
- Trigger: guess
- Choice: Supersede/split November guesses G1-G22 under 2026-12-26 Bucket A #1 rulings and reverse G5 by retaining modelOfCLI/ofCLI regex guards alongside offers
- Alternatives: Remove modelOfCLI regex guards now; or leave G1-G22 unreconciled
- Pros: Preserves append-only guesses.md, surfaces the exact G5 reversal at approval, and keeps f0421's diff minimal and fail-closed
- Cons: Keeps regex family checks alongside offers until a later cleanup chore
- Ref: G23

## D5 | implementation | 2026-12-27 | Exact gemini-4-neon IDs in [clis.agy].offers
- Trigger: choice
- Choice: List gemini-4-neon-low, gemini-4-neon-medium, and gemini-4-neon-high explicitly in [clis.agy].offers instead of the gemini-4-neon- prefix
- Alternatives: Broaden offers to gemini-; or edit promoted c0500 swapAllModels specs
- Pros: Satisfies c0500 swapAllModels invariance without touching promoted specs, stays strictly inside f0421 Touched modules, and matches today's lineup even more tightly
- Cons: Adding a new gemini-4-neon-* effort later requires naming it in [clis.agy].offers
- Ref: none
