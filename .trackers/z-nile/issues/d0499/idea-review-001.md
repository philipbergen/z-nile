# Idea review 001

## Findings

- F1: The Problem and Solution do not name the spec-isolation acceptance check, the three acceptance specs, or the shared-cache directory name, so a reader cannot verify which check and files the claims refer to.
- F2: The Solution ("no longer spell the shared-cache directory name as a single literal string") prescribes splitting or obfuscating a string to evade a literal-string check rather than addressing the cause—if the fake home does not need that directory name, using another name is simpler, and if it does, splitting the literal is a brittle workaround for a false positive in the check.

## Verdict

revise
