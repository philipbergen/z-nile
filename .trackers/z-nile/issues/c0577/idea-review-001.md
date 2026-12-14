# Idea review 001

## Findings

- F1: "A typical affected gate finishes in about 2 minutes" can't be judged true or false, because "typical" names no change set, machine, load or cache state, and "about" sets no limit.
- F2: "A rerun with no relevant change finishes in seconds" is also untestable, because neither "relevant" nor "in seconds" is defined (for example, a tracker-only commit finishing under a stated time).
- F3: Per-spec input tracking is not shown to be the smallest fix. The stated problem is that tracker commits invalidate every cached result, so excluding unrelated tracker files from the cache key may solve it without working out each spec's inputs.
- F4: The Solution states "Specs over 30 seconds run after landing" and "Every spec over 30 seconds is in the slow tier" as separate outcomes, but they appear to be one change. It also doesn't say whether "matches measured times" is a one-time correction or stays true as timings drift, which is how the Problem says the list became stale.

## Verdict

revise
