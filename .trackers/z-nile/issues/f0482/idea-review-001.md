# Idea review 001

## Findings

- F1: The Solution reverses a recorded decision of f0437, which is unfinished, and no non-goal fences it. f0437 says "Approving is the person's own act. The daemon stays GET-only" and "Nothing in this slice adds a button, a form, a request method other than GET" (`z-nile/.tracker/issues/f0437/f0437.md:66`, `:186`). It pins that with `TestNoRouteOrMethodCanApprove` and `TestNoGoSourceRecordsAnApproval`. The non-goals fence only the command line, so the idea must say it replaces that decision or leave approving out.
- F2: Two Solution bullets deliver what other open tickets own, with no fence or dependency naming them. "What changed since it was last approved" is f0437 step 6 ("a changed ticket shows its changes", plus `./zn approve --diff`). "The ticket then sits at that stage with the note attached" is f0465's `./zn rework`, which does not exist yet, and f0482 depends only on f0481. Until f0465 lands, the send-back bullet cannot be true.
- F3: "Only when a person started it from their own terminal" cannot be found true or false. `zn app` "starts the daemon if none runs", so the owner's command can attach to a daemon an agent's `./zn` started first. The idea does not say what the owner gets then, or how they make the app act. It also does not say which wins when a person's shell has agent variables set, or when an agent runs the command under a terminal of its own.
- F4: The secret bullets leave no stated way for the secret to reach the page, so "approve with one click" cannot be judged. It is in no storage, cookie or history, so every reload or new tab loses it. A link that carries it is a URL the browser opens, which the history bullet rules out. Pasting it from the terminal is the hand copying the Problem complains of. f0437 already names a per-launch token (`f0437.md:58`), and the idea does not say whether this is that token or a second one.
- F5: The keyboard bullet answers no Problem sentence and cannot be tested. "Everything" has no list. "1–4 switches views" names four views where f0437 has seven. A, R, N and T are not tied to actions, and the four actions the Solution names (approve, answer, send back, new idea) have no obvious T.
- F6: The mockup preview answers no Problem sentence. The Problem is that the owner cannot act, and the served app shows no ticket mockup today, so this is a new reading feature with its own security rule. f0423 gives opening the mockup to the approval walkthrough.
- F7: Two sentences have no measure. "Meets contrast requirements" names no requirement, and "can't be guessed" names no size or source of randomness.

## Verdict

revise
