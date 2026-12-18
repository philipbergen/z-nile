# Idea review 001

## Findings

- F1: Problem sentence 1 is false. c0458 already removed per-layer review: every raft gets exactly one final review, and a layer gets none (`z-nile/skills/zz-execute/SKILL.md` Phase 4).
- F2: Problem sentence 2 is false. That final review already judges `git diff origin/main...HEAD` of the whole finished stack, with every ticket's document and `check.sh` (`z-nile/skills/zz-review/SKILL.md`, Final mode).
- F3: Problem sentence 3 is false. A layer is finished without waiting on any implementation review, because the only review runs after the last layer is finished.
- F4: Solution sentence 1 describes what already happens, so it changes nothing. With F1 to F3, the only part of it left to build is routing findings to layers.
- F5: Solution sentence 2 answers no Problem sentence, since none says a finding can't be traced to its PR. "The single PR where it belongs" also fails for a finding that spans layers, concerns an interaction between them or reports something missing from the whole raft.
- F6: Problem sentence 4 may be literally true, but "review quality can fall unnoticed" comes with no observed case or measure, so a reader can't test that harm.
- F7: Solution sentences 3 and 4 are not needed to solve problems 1 to 3. They add a new gate and a forced split, which works against the title's aim of deeper stacks. They also reintroduce a size cap of the kind you have already rejected (the 1,500-line raft cap).
- F8: "A stated limit" is never stated: there is no number or unit, and no word on whether size, depth or both trigger it. Sentences 3 and 4 therefore can't be judged true or false for any given raft.
- F9: The non-goals don't fence off the biggest risks. Nothing rules out reintroducing per-layer review, changing review rounds or models, or changing how rafts are grouped. The last two bullets also overlap: both protect the per-PR checks.

## Verdict

revise
