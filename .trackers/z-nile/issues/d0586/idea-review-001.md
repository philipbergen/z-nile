# Idea review 001

## Findings

- F1: "The Go busy command still moves the same mark it moves today" is false, because busy moves no mark. `skillsMoveMark` (`busy.go:19`) is only the path whose presence the c0115 freeze checks, so the sentence should say busy keys that freeze on the same path as today.
- F2: "Its two rules no looser for any file" doesn't say which rules, and the absence spec has three: no old skill names, no path through a `.claude/skills` link, and no old lesson ids. A reader can't tell which one is allowed to loosen.

## Verdict

revise
