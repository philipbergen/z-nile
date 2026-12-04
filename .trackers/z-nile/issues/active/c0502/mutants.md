# c0502 Mutants

| rule | spec :: case | mutant | result |
| --- | --- | --- | --- |
| Rule 1: the four narrowed specs equal their merge base with origin/main plus exactly the 10 reviewed c0502 hunks byte for byte | check.sh AC1 :: acceptance/narrow.py | append `-- mutant` to `z-nile/tests/acceptance/f0399/docs.spec.luau` via `--override` | killed |
| Rule 2: `acceptance/narrow.py` is bound by its ID-masked SHA-256 pinned in `check.sh` while surviving `./zn compact` | check.sh AC1/AC2 :: shasum pin | append `# mutant` to a copy of `acceptance/narrow.py` and run the `shasum -a 256` pin check | killed |
| Rule 3: against the merge base with origin/main, no promoted spec is deleted and no engine, Go, skill (outside lessons/), README, AGENTS.md, or unrelated promoted spec is modified | check.sh AC2 :: acceptance/narrow.py --scope | append `<!-- mutant -->` to `z-nile/README.md` and run `acceptance/narrow.py --scope` | killed |
| Rule 4: all four narrowed promoted specs, `c0049/spec-isolation`, and `meta/architecture` pass on the current codebase with every unnarrowed assertion and `it(...)` title intact | tests/acceptance/f0399/docs.spec.luau :: z-ready, zz-execute and zz-review say where approval is asked and that guesses are read | flip `.toBe(true)` to `.toBe(false)` on line 79 (`under ./zn dispatch, ready still asks`) in `docs.spec.luau` | killed |
