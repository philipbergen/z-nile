# Review 002: c0545 (design mode)
Inputs: prep worktree `prep-remove-gate-queue` at 67a15c8712079d0df90775f65cefb5f3a6ddf4f8 plus its uncommitted draft (`c0545.md`, `check.sh`, `guesses.md`, `harvest.md`, `design-review-001.md`, `design-refute-001.md`, `acceptance/{removal,watchnet,concurrency,docs}.spec.luau`, `acceptance/narrow.py`); `.worktree/R0248` at f2ecd76dc for the post-c0441 layout; `./zn capture c0545` (capture 9820ea52e, no marker).

Round 2 checks only the answers to design-review-001. What I checked:
- F1 is fixed. `restack-guard.spec.luau` and `restackfix.luau` are in Touched modules, the Regression guard and step 6. The rewritten sub-case has its own point: the input is a check that exits 75. Its assertions are exit 1, the red message, nothing pushed for L1, and `--abort` keeping the worker's commit. They match restack's red path today: `restackplan.luau:209` prints `... check.sh failed on the restacked tip`, and the poison1 sub-case above it already exits 1 and keeps `mine`. c0441 does not touch `restackcmd.luau`, `restackfix.luau` or the spec, and E4's widened search is recorded.
- F2 is fixed. `docs.spec.luau` slices the d0426 paragraph by its bold opening and asserts that the slice exists. Its FORBIDDEN list covers every phrase round 1 named. Every REQUIRED phrase is present in the lesson's text that stays ("Run one gate at a time", "Never rerun a gate when nothing changed", `z-nile/lib/kzone.sh`, both levels). None of the forbidden phrases occurs in that kept text, and none occurs in the lesson's frontmatter. No other skill text outside `lessons/` still describes the queue. `zz-execute/SKILL.md:99` says "did not start", but about the watch net, not the gate.
- F3 is fixed. The pinned block in concurrency case 2 is byte-equal to `z-nile/check.sh:40-50` with gatequeue's comment line and its two lines replaced by the direct call. c0441 does not change that block. `watchnet.spec.luau` uses netfix's real API (`world`, `kick`, `logOf`, `settle`, `hold/exit-code`). The net pushes to `refs/heads/main` (`watchcmd.luau:926`), so the ls-remote comparison is not vacuous. It catches a "75 is a pass" mutant (`recordPass`, which pushes), and the `settle == "1"` check catches the early-return mutant (exit 0).
- F4 and F5 are fixed as stated. `tests/run.luau` sets no per-spec limit that would cut the 180 s bound short.
- `narrow.py`'s id-masked sha256 still equals the pin in `check.sh`. The three harvested lessons exist, and each is `when: design` or `both`. The prototype edits are reverted (`git status z-nile` is clean).
- I could not rerun the specs: my own `tests/run` of `docs.spec` and `watchnet.spec` waited 120 s on the machine-wide queue, held by an R0243 gate, and gave up with 75. That is the problem this chore removes. I judged both specs by reading them, against E1's recorded red and green runs.

### F1 [low] The check.sh pin makes the queue's comment line a failure, and the design does not say that the comment goes
Where: `c0545.md` Design, "The gate" bullet; `acceptance/concurrency.spec.luau` case 2 (the `block` table); `z-nile/check.sh:45`
Evidence: between `set +e` and the gatequeue lines, check.sh holds `# d0426: one gate at a time on the machine: wait for the others (--plan runs nothing and takes no lock)`. The design says only that "the two lines that source `gatequeue.sh` and call `gatequeue_run` become one direct call ... between the same `set +e` and `code=$?`". Suppose an executor keeps that comment, or rewrites it (for example, "one gate at a time is now advice"), as a careful edit might. The pinned block then does not match, and AC2 is red with no instruction. The executor cannot edit the sequestered spec, so the item goes back to prep.
Critique: this is a hole in the text the F3 fix touched. The pin is right. The design simply does not name every line the pin forbids.
Consequences: none beyond one sentence.
Recommendation: in "The gate" bullet, say that the d0426 comment line above the two gatequeue lines goes as well, and that nothing, comments included, stands between `set +e` and the bounded call (concurrency case 2 pins it).
Erred: z-design
Upstream: none

### F2 [low] docs.spec's second case says it uses line 109 with only the six tokens deleted, but its text is an abridged paraphrase
Where: `acceptance/docs.spec.luau`, case 2's comment and the `stale` string
Evidence: the comment says "SKILL.md line 109 at 67a15c871, with gatequeue.pl, ZN_GATE_QUEUE, ZN_GATE_WAIT, ./zn gate-queue, exits **75** and exit 75 deleted". The string drops whole clauses of the real line, among them "released however the run ends", "a run inside a gate (`ZN_MEASURED` set) never queues again", "it does not kill the other gate" and the bound sentence. So the comment claims a fidelity the case does not have. The case still proves the scan is not vacuous, so no AC is weakened. Once the spec is promoted, though, its comment misdescribes its input.
Critique: a reader trusts the comment and believes the scan was shown to catch every clause of the old line.
Consequences: none.
Recommendation: either build `stale` from the real text, with `git show 67a15c871:z-nile/skills/zz-test/SKILL.md` and its line 109 with the six tokens removed by `string.gsub` (read-only, so this is fine in a spec), or reword the comment to "an abridged copy of line 109 ...". Either one fixes it. The first is the stronger proof.
Erred: zz-test
Upstream: z-design

Verdict: approve
