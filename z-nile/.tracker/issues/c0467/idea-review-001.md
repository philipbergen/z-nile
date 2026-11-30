# Idea review 001

## Findings

- F1: The Problem cannot be found true or false, because it names no passage that still explains a step by hand once the six tickets land, and those tickets already edit the same skills. c0466's Solution removes the typed `./zn spend` steps from z-idea, z-design, z-raft and zz-execute Phase 6, and f0464 rewrites the rafting sentences in z-design, z-ready, z-work, z-raft, zz-rules and the README. For spend and rafting the claim reads false by those tickets' own text.
- F2: The Problem says c0457 moves a mechanical step into `./zn`, and it does not. c0457 moves the Lessons and Headless text into zz-rules and states that `./zn skills --check` does not change.
- F3: "Keeps only its judgment rules" has no test a reader can apply to a sentence of a skill, so the Solution cannot be checked and cannot be shown to be the smallest. It gives no rule for telling a judgment rule from a mechanical step, and no list of steps or commands that stand in for them.
- F4: The skill list leaves out z-raft and zz-rules, although the Problem names rafting and spend bookkeeping. Those two skills hold most of that text (zz-rules mentions spend on 22 lines), and c0466 and f0464 both edit them. The idea neither includes them nor fences them out.
- F5: "Worked out with c0293 and c0316" states nothing checkable. Neither ticket is in `depends_on`, c0293 changes `AGENTS.md` (which this idea does not touch), and c0316 rewrites the README's opening. The sentence gives no order and does not say which ticket owns the overlapping README text.
- F6: The pin-digest sentence is false as written. An `Overrides:` line is declared by the ticket for specs already promoted (z-design step 3), not by "a spec this promotes". No doc-pinning spec has "its pin digest": `pin.digest` is a helper in `z-nile/tests/lib/pin.luau`, and the only digest list is in `c0172/narrowed.spec.luau`. This is the same defect as c0457's idea-review-002 F2. The sentence also names none of the 37 promoted spec files under `z-nile/tests/acceptance/` that read these skills or the README.
- F7: The second non-goal is not a fence. It restates the Solution ("keeps only its judgment rules") and rests on the same undefined term, so any removed sentence can be called mechanical. It also covers only architecture, safety and review rules, which leaves the judgment rules of z-idea, z-ready and z-approve unprotected.

## Verdict

revise
