# Idea review 001

## Findings

- F1: The Problem's cause is doubtful, so it doesn't show that a 36-hour limit fixes it. A 30-minute wait does not outlast a 1-hour prompt-cache TTL, while a wait of anything up to 36 hours can. If the cost comes from repeated timeout wakeups under a shorter TTL, the Problem should say that. The Solution also needs to hold under the host CLI's own limit: Claude Code's Bash tool stops a background command after at most 7200 seconds by default, so raising the `./zn run` cap to 129600 would not by itself let the monitor wait 36 hours there.

## Verdict

revise
