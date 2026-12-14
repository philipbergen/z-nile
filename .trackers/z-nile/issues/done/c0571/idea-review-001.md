# Idea review 001

## Findings

- F1: The Solution's "nothing else in those files changes" fence conflicts with the Problem's scope: some stale paths sit in assertions or fixture strings (for example a spec that checks the doc's old location), where updating the path changes what a spec asserts. That contradicts the non-goal "any change to what a spec asserts". The idea doesn't say which rule wins, so a reader can't tell whether those cases are in or out.

## Verdict

revise
