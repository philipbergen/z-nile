---
title: Wait for the human before shortening a required check
when: both
tags: [guards, check, approval]
check: Did a human say this required check may be shortened?
from: c0316 statement.md (2026-11-13, c0256 skipped mutants)
recurs: c0316 note the user's ruling of 2026-11-13 on c0256's skipped mutants (only the human shortens a check; the capture's first lesson)
---
An agent that asked the human does not go on with its own recommendation when the answer decides whether a required check runs.

Why: on 2026-11-12 the lead of c0256's prep skipped 30 of 63 dispatcher mutants on its own recommendation, with no answer, to save CPU. Only the human shortens a required check (`z-nile/README.md, Goals`).

How to apply: when a required check looks too expensive, stop and ask the human, and wait for their answer before skipping or shortening it.
