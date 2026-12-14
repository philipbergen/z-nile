# Idea review 001

## Findings

- F1: "so every long dispatch that overlaps a repair is lost" is an unsupported universal. It would be false if any overlapping run survives (for example, one past the push check) or can be resumed with its work intact. The sentence should claim only what can be observed: an in-progress dispatched run that sees the repair push exits 5.

## Verdict

revise
