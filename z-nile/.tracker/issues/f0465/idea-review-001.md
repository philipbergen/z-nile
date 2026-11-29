# Idea review 001

## Findings

- F1: Solution bullets 4 and 5 are already owned by f0423, which is still open (`idea: challenged`, `design: draft`). Its last Solution bullet, Design section 6, AC10–AC12, AC16 and build steps 3–5 define `./zn rework <issue-id> --stage …` and have `--apply` run it. The idea never names f0423 or says it gives those steps up, so two unfinished tickets would own one command.
- F2: Problem bullet 1 is false for `./zn dispatch`, and so is the word "still" in Solution bullet 3. Under the dispatcher, `ready` already refuses any raft member without an approval that holds, at every risk level (`z-nile/engine/main.luau:7104` passes `dispatched` as `requireApproval`, checked at `readycheck.luau:244`). The dispatch part of the gate therefore changes nothing for normal and risky tickets, and letting easy tickets through dispatch with no approval would loosen today's rule, not keep it.
- F3: Solution bullet 1 cannot be found true or false for `./zn work next` once coding has started. The contract hash includes `guesses.md` (`contract.luau:179`), so a guess recorded during the build means the approval no longer covers the "current" contract. The sentence does not say whether `work next` then refuses the ticket mid-build or lets it run to `./zn done` as today.
- F4: Solution bullet 6 cannot be tested as a change. c0267 is already closed with `wont_do: Superseded by f0465` and f0417 with `Superseded by c0458`, so the sentence holds for them before any work, and it does not say where "recorded" is. The same ruling also stands in two places the list omits: f0423's Non-goal ("The worker does not wait for approval before it designs, rafts or builds") and f0399's built rule (`readycheck.luau:242`), which is what lets `ready` through today, not the three tickets Problem bullet 1 blames.
- F5: The non-goals do not fence what "moves a ticket back to the stage named" leaves out. f0423's version of the same command also restacks or rebuilds every layer built on top and writes one lesson per changed guess, and a change ruling already must carry `--lesson` and `--ask` (`approverun.luau:234`). A reader cannot tell whether this idea delivers those or not.
- F6: Solution bullet 2 is true today, so it is not part of the smallest solution. `./zn approve [<R-id>]` already walks every waiting ticket of a raft or project in one session and `--apply <run>` records each ruling. Once bullet 1 makes these tickets wait, bullet 2 needs no work.

## Verdict

revise
