# Refute 001: R0217 (answers final-review-001)

- F1: refuted: no change to the spec is possible or useful. The reviewer's own critique confirms the `R0010: trace` arm cannot be shown red or green until d0331 lands; a fixture that fakes d0331 output would test the fake, not the engine. The 12-character bound is the same for both literals (`R0010 layer ` and `R0010: trace` are each 12 characters), so no typo-prone length mismatch exists. The design note records this risk, and d0331's own gate runs this spec with the new wording.
