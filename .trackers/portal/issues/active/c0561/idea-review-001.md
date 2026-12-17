# Idea review 001

## Findings

- F1: Both Solution sentences require the specs to pass "on the code as it stands after f0207, f0396 and f0550's design". A design is not code, so a reader cannot find this true or false unless it names f0550's implementation, and the ticket would then have to wait for that implementation.
- F2: The Solution adds a hash-map MemoryStore stand-in to f0396's spec, but the Problem gives only two causes of failure: the stub attributes and the two exact ids. Either the Problem is missing a third cause or the stand-in is more than the smallest solution.
- F3: The non-goal calls the three specs "already promoted by c0559", but the c0559 ticket in this worktree is still `new`, with an empty design. The fence should say the specs c0559 owns (f0208, f0205 and f0550), without claiming they are already promoted.

## Verdict

revise
