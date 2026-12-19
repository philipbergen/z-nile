# guesses
- G1 (design, 2026-12-19): Exact Helium model ID Chose: gemini-helium-<effort> for agy, gemini-helium for agent (from f0661's recorded agy models output) Why: no ID is provable offline; validation accepts any gemini-* ID
- G2 (design, 2026-12-19): Sequencing with active f0661 which edits the same .models.toml and models.go Chose: land after f0661; no depends_on recorded, executor rebases onto it Why: f0661 is active, not done, so depends_on would block ready
- G3 (build, 2026-12-19): Final review settled at its maximum (1 round) with F1 high, F2 high, F3 medium answered Chose: Fixed all four findings (preset bindings parity, Overrides line, spec coverage, stale comments) Why: Each fix was verified by tests; the owner should read the fixes before approving
