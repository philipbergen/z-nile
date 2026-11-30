# guesses
- G1 (build, 2026-11-30): What TwoPlayer.phaseOf answers for a player number that is not in the match (the design names no answer; it crashed, final-review-001 F4) Chose: It answers "out", the same as a player whose run has ended Why: revive and retire already answer false for an unknown player, so a crash was inconsistent; "out" adds no new phase value and changes no signature
