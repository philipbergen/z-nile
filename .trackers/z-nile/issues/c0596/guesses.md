# guesses
- G1 (design, 2026-12-14): risk of c0596 Chose: easy Why: Changes only promoted acceptance specs of a done ticket; no app or engine code
- G2 (design, 2026-12-14): risk of c0596 (easy, G1) Chose: normal Why: the captured Solution asks for mutants, which the easy path does not carry, and the change rewrites eight cases in three spec files plus the gate fixture; raised, never lowered
- G3 (design, 2026-12-14): AC2 run-alone checks: over which blocks? Chose: f0578's named keys only (R3 restricted) Why: E4: on main the f0579 flow block fails the run-alone check; f0579 owns it and its own specs pass (E1)
