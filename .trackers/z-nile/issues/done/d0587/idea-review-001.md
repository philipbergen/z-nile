# Idea review 001

## Findings

- F1: The second Solution bullet requires refusal both "before its prep merges" and "by ready", but the problem only needs bad paths kept off main, which the pre-merge check does on its own. The idea gives no way for a bad path to reach ready once that check exists (for example, designs already on main, or merges that skip the prep check), so the ready refusal is either unjustified extra scope or rests on a problem that isn't stated.

## Verdict

revise
