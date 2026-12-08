# Idea review 001

## Findings

- F1: "Passes on f0550's design" can't be judged true or false yet. f0550 is `design: draft` with an empty Design section, and its Solution names neither `GamesPlaceId` nor `GamesHosted`. The idea should state the assumed shape itself (which attributes the portal reads, what `GamesHosted` holds, when an entry names its own place, which hash map is read), and say "passes on today's code and on that assumed shape".
- F2: The f0207 and f0396 bullets wait on two other tickets being done and promoted, while the other three specs can be narrowed now. As written, this one ticket can't finish until both are done. The smallest solution covers the three promoted specs and leaves f0207 and f0396 to a follow-up, or to those tickets or f0550. The Problem's count of five would then drop to three.

## Verdict

revise
