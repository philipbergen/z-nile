# Idea review 001

## Findings

- F1: The Solution has no stated behavior for a worker that ends without a deliberate stop (crash, kill, `/clear`, context or time exhaustion). Those are the ordinary ways a session's record "vanishes", so a reader cannot tell whether "a worker that stops" covers them. If it does not, a `handoff.md` written only at a clean stop can leave the stated Problem unsolved. The idea should say which stops must produce the file, or fence abnormal ends out as a non-goal.

## Verdict

revise
