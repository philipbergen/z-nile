# Answers to review 001: R0250

- F1: fixed b0518103b: added the title, status and claim-holder cases to `TestFormatTermModes` and `TestSessionJoin`, the rows to `mutants.md` (each mutant observed to fail on an assertion) and the claim-holder deviation to the Verification log; consequences: table rows only, no behaviour changed; the Go suites pass.
- F2: fixed b0518103b: `rig.env` in `znlive_test.go` clears `ANTIGRAVITY_CONVERSATION_ID`; consequences: none, no daemon test reads a session from the host; `cmd/znlive` passes.
- F3: fixed b0518103b: the f0526 entries of `repo-fence.spec.luau` now sit above the guard-hooks comment; consequences: none, only the order of two table assignments and a comment changed.
- F4: fixed b0518103b: removed `TermInput.Model` and its read, and recorded the deviation; consequences: no output changes; `go vet` and the Go suites pass, so nothing else read the field.
- F5: fixed b0518103b: `term` reads `tool_confirmation_pending` (the installed agy's changelog names it) and shows "waiting" while it is true, leaving "blocked" and "done"; consequences: a payload without the boolean reads as before; cases cover pending with progress, without it, blocked, done and a non-boolean value. What agy sends at a real prompt is still to be seen at OC1.
