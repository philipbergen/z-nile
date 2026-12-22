# Idea review 001

## Findings

- F1: The Opus 5.6 pin is bound to a record that doesn't exist yet, but the idea never says what happens meanwhile. Problem 2 is true only because no record exists. Solution 2 has two parts: the owner records a posture, and the pins move after that. Nothing states what the posture must be for the move to go ahead. If the record says "no ZDR" or "30-day retention not acceptable", it's unclear whether pins stay on Opus 5.5 or the capture is blocked. The problem sentence also says "released" without a source, so a reader can't check it. Separately, Solution 7 is a policy decision bundled with the recording work in Solution 6, and the non-goals only half fence it. A refusal-failover choice of "neither" is allowed, so it shouldn't block Solution 6 or Solution 8. The idea should say that Solutions 6 and 8 ship regardless of what the owner picks. It should also state a condition for the Opus move, such as "moves only if the posture is acceptable; otherwise the pins stay and the outcome is recorded". Approval mode: no escalation. The idea touches model pins and failover policy, but it records outcomes only, and the owner already gates the two policy choices.

## Verdict

revise
