# decisions

## D1 | design | 2026-12-30 | Canonical reopen epoch commit shared by dispatch and rounds
- Trigger: choice
- Choice: Compute minRound from the reviews present at the newest reopen commit on origin/main (either the latest design-stage rework.md entry commit or the latest design: ready -> draft doc commit) via a single helper query.DesignMinRound
- Alternatives: Rework-only (rely solely on human-only zn rework backfills)|Raise [rounds] design.risky globally in .models.toml|Archive or delete design-review-001..003.md
- Pros: Unblocks f0438/f0564/f0565/f0567 immediately, fixes d0813 sliding-cap bug so reopened tickets still cap at 3 rounds per epoch, keeps c0161 strict, and keeps zn rounds and zn dispatch consistent
- Cons: Runs git log --first-parent on origin/main only for issues that already have design-review-NNN.md files and are not design: ready
- Ref: none

## D2 | design | 2026-12-30 | Escalate unchallenged idea prerequisite instead of bypassing IdeaDesignRefusal
- Trigger: choice
- Choice: Finish and verify the staged design artifacts, then stop via questions.md asking the owner to run zn idea d0855 on origin/main before retrying z-design
- Alternatives: Bypass IdeaDesignRefusal|Fabricate idea-review-001.md|Run nested zn idea inside dispatched z-design
- Pros: Preserves the idea-challenge gate, keeps origin/main clean, and leaves the verified design and acceptance tests ready in the stage
- Cons: Requires one quick human zn idea d0855 + retry step before d0855 can be marked preparing/prepared
- Ref: none
