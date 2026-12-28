# decisions

## D1 | design | 2026-12-28 | Sequence after active UI feature rafts
- Trigger: choice
- Choice: Set depends_on: [f0432, f0446] so c0842 lands after both active rafts finish modifying god.sidepane-talk and god.stats (f0563 already landed in done/f0563/)
- Alternatives: Rename immediately without depends_on|Wait on all backlog new-god-view-rework tickets
- Pros: Avoids breaking 2 active worktrees and cleans their final landed code in one pass
- Cons: Delays c0842 until R0508 and R0553 land
- Ref: G1

## D2 | design | 2026-12-28 | Single legacy router alias in index.html
- Trigger: choice
- Choice: Place the sole god literal inside index.html parseRoute() returning canonical #/plan, reused by live.js via origParse()
- Alternatives: Duplicate #/god check in both index.html and live.js|Keep god.* surface IDs and rename only visible strings
- Pros: Satisfies Solution literally with a single occurrence and zero scope cut
- Cons: Requires renaming surface IDs, R.god, and promoted acceptance specs in this chore
- Ref: G2

## D3 | design | 2026-12-28 | Keep test filenames and gv-* CSS prefixes unchanged
- Trigger: assumption
- Choice: Update contents of promoted test files rather than renaming files like godview.test.mjs, and leave gv-* / GV identifiers unchanged
- Alternatives: Rename all test files and watch.txt entries|Rename gv-* CSS classes to gp-*
- Pros: Minimizes churn across watch.txt and hundreds of CSS rules while removing all god wording
- Cons: Historical test filenames still contain godview
- Ref: G3
