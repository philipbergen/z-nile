# Idea review 001

## Findings

- F1: Solution 1 adds quota fallback for "idea capture", which is absent from Problem 1 ("Dispatched model steps"), making the solution broader than the stated problem.
- F2: Solution 3 is not cleanly falsifiable and is ambiguous on scope: "high first-pass completion rates" gives no concrete threshold or target model/tier, and "based on 31-day empirical ... data" does not distinguish a minimal static default-config change from a dynamic rolling-window router.
- F3: The sole non-goal restates a baseline invariant (blocking arbitrary unvetted pushes to main) rather than fencing plausible scope creep, and leaves both quota fallback (e.g., cross-model downgrades or non-quota failures) and model routing (e.g., automated re-tuning or non-normal step tiers) completely unfenced.

## Verdict

revise
