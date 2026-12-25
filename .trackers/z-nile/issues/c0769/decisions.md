# decisions

## D1 | design | 2026-12-25 | Scope kalloc stderr sanitizer to work/ golden cases
- Trigger: choice
- Choice: Strip optional data.kalloc.1024 stderr lines for all work/ golden cases (work/nothing-ready and work/takes-a-ready-raft) while leaving all non-work cases untouched
- Alternatives: Option A: work/nothing-ready only; Option B: all work/ cases (chosen); Option C: all 74+ golden cases
- Pros: Covers every golden case that invokes zn work next (both work/nothing-ready and work/takes-a-ready-raft) without weakening any non-work golden comparison
- Cons: Slightly wider than the single golden file named in Problem, though bounded strictly to the two work/ cases
- Ref: none

## D2 | design | 2026-12-25 | Strict fail-closed regex inside stderr blocks only
- Trigger: choice
- Choice: Match exact format data.kalloc.1024: <count> (warn <warn>, refuse <refuse>) only inside --- stderr blocks and return an error on any malformed data.kalloc.1024: stderr line
- Alternatives: Option A: loose strings.HasPrefix drop anywhere in record; Option B: loose prefix drop in stderr only; Option C: strict regex in stderr with fail-closed error (chosen)
- Pros: Cannot hide stdout leaks, unrelated stderr warnings, or error suffixes attached to a kalloc line
- Cons: If d0426 changes the exact wording of the kalloc line, this helper will fail loudly and need a one-line regex update
- Ref: none
