# Idea review 001

## Findings

- F1: The Solution's "each promoted portal spec asserts only the outcomes that both today's code and f0550's design guarantee" does more than the Problem needs. The Problem covers only the assertions that pin each game's own place and would turn red under f0550. Read literally, the sentence also requires weakening or removing any other assertion that f0550's design doesn't explicitly guarantee, including ones that would stay green. The smallest fix narrows only the assertions that f0550's design would break.

## Verdict

revise
