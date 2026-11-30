# Idea review 001

## Findings

- F1: The non-goal "It does not change f0430" is not a fence. f0430 (backlog, idea challenged) already claims starting a ticket from a GitHub issue, recording its origin, the started, pull request opened and done comments, never posting one twice and never blocking on a failed post. This Solution delivers all of that for GitHub and adds a "choice needed" comment, which f0430's first non-goal forbids. The fence must say which ticket owns the GitHub issue behaviour, or that this idea replaces f0430.
- F2: The Problem's last clause is false as written. People watching a source see its changes; the one who does not hear that it changed after approval is the approver. The Solution agrees, since it puts the notice beside the approval, so Problem and Solution name different audiences.
- F3: "One comment per milestone … on each source" cannot be found true or false for a local Markdown or Obsidian note, because a file has no comments. The only way to post there is to edit the person's note, and the second non-goal fences only schema, fields, columns and statuses, not the source's own text.
- F4: "Each source that carries its chosen label or sits in its chosen folder" does not say whether the label or folder narrows the imported sources or also selects sources never imported. A milestone belongs to a ticket, and an un-imported source has none. If the label causes an import, that is a watcher no Problem sentence asks for; if it only narrows, the origin record already identifies the sources and the label or folder is not part of the smallest solution.
- F5: "Gets one comment per milestone" is false whenever a post fails, because the idea never says whether a failed post is retried, when, or how the person learns it is still owed. "No pipeline step waits on a network failure" only says the step goes on.
- F6: The drift sentence cannot be tested. It does not say which approval (idea, design or landing), what "the approved contract" is, or when the source is read again; a change nobody has fetched shows no notice. It also does not say whether that re-reading happens in a project that has not turned bridges on, which the first non-goal would forbid if the notice is a bridge.
- F7: "A link, key or path of any of those kinds creates an idea" does not say whose sign-in reads a private Linear ticket, Notion page or Google Doc, or what happens when there is none. f0430 fences this for GitHub (the person's gh sign-in, no stored token); nothing here fences stored tokens or bot accounts for the other four kinds.
- F8: "Has to be retyped by hand" is not true: `./zn idea <id> --text` takes pasted text today. What is missing is narrower: reading the source from its link, key or path, and recording where it came from.
- F9: "Clean" in "a clean Markdown copy" has no test: the idea does not say what the copy keeps or drops.

## Verdict

revise
