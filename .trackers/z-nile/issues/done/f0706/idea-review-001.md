# Idea review 001

## Findings

- F1: The Problem sentence "z-nile records no post-landing outcomes" is false. A defect's `fixes:` frontmatter already records that done work needed a later fix, `shipped: no` records an owner ruling that a defect did not ship, and `./zn metrics` computes a rework rate from these (`z-nile/skills/zz-stats/SKILL.md`). The sentence needs to name what is actually missing, such as reverts, failed post-merge checks, or a link from a fix to review findings and approval path.
- F2: "Every merged change carries a recorded post-landing outcome" cannot be judged true or false. It does not say what counts as a change (PR, ticket or raft, and whether tracker-only merges count). It does not say what value a change with no trouble gets, or after how long. Without that, "nothing recorded" cannot be told apart from "nothing went wrong".
- F3: The Solution is not shown to be the smallest one. Requiring a record on every merged change, rather than only on the changes where something went wrong (extending what `fixes:` already does), adds bookkeeping that the Problem does not show is needed.
- F4: The captured text asks to use the outcomes to tune the reviewer and recommend risk-boundary changes. The Solution stops at "can be scored", so nothing in it produces a score, a tuning step or a recommendation, although the non-goal assumes recommendations exist. This narrows the captured scope, which only Philip can do.
- F5: The non-goal is a weak fence. "By itself" leaves open whether this work may change a boundary or approval rule alongside something else, or once Philip approves it. It also does not say whether changing the reviewer's own instructions ("tuning") is inside or outside the work.

## Verdict

revise
