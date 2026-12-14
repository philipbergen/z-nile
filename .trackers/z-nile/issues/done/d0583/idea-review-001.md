# Idea review 001

## Findings

- F1: The Solution sentence is false next to the Non-goal. "Fails a run only when the stub ssh has reached its /dev/tty passphrase prompt" and "a run that never reaches it passes" would let a run with a wrong message, a zero exit code, a leftover stub ssh or no stub ssh run at all pass, but the Non-goal keeps those checks. The claim should cover only the replacement of the 30-second failure: elapsed time alone no longer fails a run, reaching the prompt does, and the other checks still apply.
- F2: With the 30-second bound gone, the Solution does not say what happens to a run that hangs without reaching the /dev/tty prompt, for example in the askpass call or elsewhere in zn. "Passes however slow it is" cannot be true of a run that never ends, so the idea should say that such a run still fails at some outer bound, such as the `go test` timeout.

## Verdict

revise
