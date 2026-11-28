# guesses
- G1 (design, 2026-11-28): risk of c0466 Chose: normal Why: folds automatic session spend measurement and static/guard preflight runs into existing ./zn lifecycle commands
- G2 (design, 2026-11-28): which ./zn command writes the prep row, since no ./zn command opens the prep PR Chose: ./zn status <id> prepared writes it, the last ./zn step before the PR Why: gh pr create is not a ./zn command; prepared is the nearest hook and ends the design span
