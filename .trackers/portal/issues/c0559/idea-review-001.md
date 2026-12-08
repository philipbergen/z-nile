# Idea review 001

## Findings

- F1: The third Solution bullet allows a play's reserved server to match "the title's own id or the shared place's id" without saying which applies when. A spec could then pass on the shared place with a per-title server, or on today's code with the shared id, which is the routing error these specs should catch. The accepted id needs to depend on a condition a reader can check, such as whether the entry names its own place.

## Verdict

revise
