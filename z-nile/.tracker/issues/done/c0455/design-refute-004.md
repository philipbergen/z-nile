# Design refute 004

- F1: fixed: inside the pruned-row branch `plan` stops (not redeletes) a file that is back with a `from:` key and one item, with the owner's choices in the Design and G4; `prune-test.spec` has the case (stop, no redelete, apply refuses, the file stays) and Rules and mutants a row; consequences: a revived file with a `from:` key needs no stop (revival keeps the file).
