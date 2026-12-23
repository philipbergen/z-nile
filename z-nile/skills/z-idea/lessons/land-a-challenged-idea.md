---
title: Land a challenged idea
when: both
tags: [capture, process]
check: Does this capture change an issue's `idea:` line or add its `idea-review-001.md` and `idea-refute-001.md`, which `./zn land` refuses as "not a capture change", and if so, is it going by pull request instead?
---
`./zn idea <id>` sets `idea: challenged` and writes `idea-review-001.md` (and `idea-refute-001.md` when it has findings). z-idea step 6 says to land the capture with `./zn land`. But land's capture rule lets a capture change only an issue document's title, `depends_on` and sections. So it refuses the frontmatter change and the new files: "not a capture change: … changes idea: (a capture edits only the title, depends_on and the sections)". The issue's stub is already on main (`./zn new` publishes it).

**Why:** d0298's prep filed c0304 (2026-11-12). `./zn new` published the stub (fa7a70dc), and `./zn idea c0304` approved it with no findings. `./zn land` then refused the challenged idea, which had to go by pull request (#317). No challenged idea had landed on main before.

**How to apply:** After `./zn idea`, push the capture branch and open a pull request for the idea's files, saying why (land refuses them). Until the tool and z-idea agree, the issue's prep cannot claim it before that pull request merges: `./zn status <id> preparing` needs `idea: challenged` on origin/main.

**Note (c0306's prep, 2026-11-13):** `./zn land` also refuses a spend-only change after the idea's pull request merges ("a capture's spend record belongs to an issue document this land changes"). Record `./zn spend <id> --phase capture` and carry that commit into the prep worktree (`git cherry-pick`) right after `./zn status <id> preparing`, so it lands with the prep's pull request. A pull request that only merges after a cancelled `deploy` check (another `beta-deploy` queued) needs `gh run rerun <run>`, not a new commit.

**Note (c0650's prep, 2026-12-17):** f0568's prep filed its override chores c0649 and c0650 with `./zn new` alone (`idea: unchallenged`), and the dispatcher then started `z-design` on c0650. The claim refused it, `./zn idea c0650` ran inside the step, and `./zn land` refused the result, so the idea went by pull request (#1414) and the headless step stopped on `questions.md`: nothing in a dispatched step can merge it. A prep that files a chore for the dispatcher to design runs `./zn idea <chore>` and lands the idea's pull request before it hands the chore on.

**Note (c0324, 2026-12-22):** Superseded by `f0618` (`d1bd6f50f8`) and `refs/zn/state/spend`. For a completing capture whose stub on `origin/main` is `idea: unchallenged` and `design: draft`, `./zn land` (in a capture worktree) and `./zn land --capture <id>` (from the main checkout) now accept `idea: challenged`, `risk: easy|normal|risky`, `idea-(review|refute)-NNN.md` within `[rounds] idea`, and append-only `guesses.md`, and record capture spend on `refs/zn/state/spend` with zero `spend.d/` files on `main`. Spend-only changes with no `<id>.md` in the diff remain refused. This lesson file stays in place so existing `harvest.md` citations remain valid.
