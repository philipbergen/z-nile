---
title: Every example input in a design goes through the reader the design specifies
when: design
tags: [examples, parsers, consistency]
check: Has each example file, line or argument in the Design been fed to the parser or rule the Design names, and does it get the result the text around it claims?
---
An example written to explain a format can contradict the format's own rules, and then the rule is wrong, or the example is, or a whole class of real inputs the example stood for can't be expressed.

**Why:** c0165 design review 001 F5. The `inputs.tsv` example named a path under `pickman/.tracker/`, which the design's own parser refused. That exposed a class of graph misses (specs that read tracker files as text, 138 spec files mention them) that could never be declared or learned.

**How to apply:** for each example, run it (or reason it line by line) through the specified reader, and make it an acceptance case: the parser accepts the example, and refuses each near-miss the rules name.

**Note (f0629 design review 003 F1):** an expected number in an acceptance case is an example too: the AC6 probe expected `ProposerBudget(100000, 105, 264, 3000000)` to be 3000000 where the design's own `min` gave 99631, while the experiment that traced the budgets had the right number. Trace every pure expectation in the specs through the rule, not only the ones in the experiment, and say in the experiment that the spec's cases were traced.
