# Design refute 003

- F1: fixed: `prune.audit` fails an added or edited lesson file only when its id is retired in the ledger; the legacy clause stays in the deleted loop only; the audit case now expects an edit of a legacy lesson to pass; Design, AC12 and the Rules and mutants row corrected; consequences: a legacy lesson's `from:`/body change passes, harmless since the staging rule is met by its line.
- F2: fixed: `plan` no longer stops on a retired id that has a file: with a second citing item it is revived (the file stays when it is already back, else it is restored), with one item it is redeleted (file goes, row stays); step 4 and Existing work say so; `prune-test.spec` gains the present-file case with both outcomes and `lessons.check` clean, and two Rules and mutants rows; consequences: a retired `graduated:` row with a file stays a stop.
- F3: fixed: R0151 and R0157 are named in Existing work, in G3's owner choice and in the two notes (a `grouped:` record taken before this prep merges must be retaken); consequences: none, no schedule changes.
- F4: fixed: the header of `prune-audit.luau` says AC12 and the new rule, and the comma is in; consequences: none.
