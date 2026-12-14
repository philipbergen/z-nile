# Mutants (f0526)

| rule | spec :: case | mutant | result |
|---|---|---|---|
| progress and session need a session id | progress_test.go :: TestProgressValidationAndEviction | `(r.Op == "progress" \|\| r.Op == "session") && r.Session == ""` -> `false` | killed |
| status is one of the four | progress_test.go :: TestProgressValidationAndEviction | `return "status", "is working, waiting, blocked or done"` -> `` | killed |
| done-count is not negative | progress_test.go :: TestProgressValidationAndEviction | `return "done-count", "must not be negative"` -> `` | killed |
| total is not negative | progress_test.go :: TestProgressValidationAndEviction | `return "total", "must not be negative"` -> `` | killed |
| done-count does not exceed a positive total | progress_test.go :: TestProgressValidationAndEviction | `return "done-count", "must not exceed total"` -> `` | killed |
| skill, done, now and next are clean text | progress_test.go :: TestProgressValidationAndEviction | `{"skill", r.Skill}, {"done", r.Done}, {"now", r.Now},   {"next", r.Next}` -> `` | killed |
| at most MaxProgress sessions | progress_test.go :: TestProgressValidationAndEviction | `len(c.progress) >= MaxProgress` -> `len(c.progress) >= MaxProgress+1000` | killed |
| the oldest entry is evicted | progress_test.go :: TestProgressValidationAndEviction | `p.UpdatedAt < oldest.UpdatedAt \|\|` -> `p.UpdatedAt > oldest.UpdatedAt \|\|` | killed |
| a tie evicts the smallest session | progress_test.go :: TestProgressValidationAndEviction | `p.Session < oldest.Session` -> `p.Session > oldest.Session` | killed |
| progress appends no event | progress_test.go :: TestProgressValidationAndEviction | `return c.reply(Reply{}) }  // sessionOf` -> `c.emit(Event{Kind: "poke"})  return c.reply(Reply{}) }  // sessionOf` | killed |
| progress is pruned when its worker goes | progress_test.go :: TestProgressSnapshotAndGonePrune | `c.dropProgress(w.Session)` -> `c.dropProgress("")` | killed |
| progress stays while another worker has the session | progress_test.go :: TestProgressSnapshotAndGonePrune | `if w.Session == session {    return` -> `if w.Session == session+"x" {    return` | killed |
| progress is restored from the snapshot | progress_test.go :: TestProgressSnapshotAndGonePrune | `c.progress[p.Session] = &cp` -> `_ = cp` | killed |
| the snapshot is sorted by session | progress_test.go :: TestProgressSnapshotAndGonePrune | `s.Progress[i].Session < s.Progress[j].Session` -> `s.Progress[i].Session > s.Progress[j].Session` | killed |
| session returns the worker's claim | progress_test.go :: TestSessionJoin | `out["claim"] = &cl` -> `_ = cl` | killed |
| session returns the progress | progress_test.go :: TestSessionJoin | `out["progress"] = &cp` -> `_ = cp` | killed |
| register takes ANTIGRAVITY_CONVERSATION_ID | term_test.go :: TestRegisterAntigravitySessionEnv | `, "ANTIGRAVITY_CONVERSATION_ID"}` -> `}` | killed |
| progress and session take no worker or session from the environment | term_test.go :: TestRegisterAntigravitySessionEnv | `op != "progress" && op != "session" {` -> `true {` | killed |
| progress is a write op that may start the daemon | znlive-progress.spec.luau | `emit app progress"` -> `emit app"` | killed |
| session never starts a daemon | znlive-progress.spec.luau | `emit app progress"` -> `emit app progress session"` | killed |
| term --mode is title or statusline | term_test.go :: TestTermNoAutoStartAndFallback | `o.mode != "" && o.mode != "title" && o.mode != "statusline"` -> `false` | killed |
| session needs --session before a daemon is asked | term_test.go :: TestTermAsksARunningDaemon | `return need(r.Session != "", r.Op+" needs --session")` -> `return ""` | killed |
| term asks a running daemon for the session | term_test.go :: TestTermAsksARunningDaemon | `if in.ConversationID == "" \|\| os.Getenv("ZN_LIVE") == "off" {` -> `if true {` | killed |
| ZN_LIVE=off keeps term from the daemon | term_test.go :: TestTermAsksARunningDaemon | `\|\| os.Getenv("ZN_LIVE") == "off"` -> `` | killed |
| term waits no longer than its budget | term_test.go :: TestTermAsksARunningDaemon | `case <-time.After(termBudget):  }` -> `case <-time.After(time.Minute):  }` | killed |
| term reads conversationId and cwd as fallbacks | term_test.go :: TestTermNoAutoStartAndFallback | `in.CurrentDir = str(d, "cwd")` -> `` | killed |
| the folder label falls back to zn | term_test.go :: TestFormatTermModes | `folder := "zn"` -> `folder := ""` | killed |
| the state falls back to idle | term_test.go :: TestFormatTermModes | `fallback = "idle"` -> `fallback = ""` | killed |
| the claim's unit wins over the progress's | term_test.go :: TestFormatTermModes | `case claim != nil && claim.Unit != "":` -> `case false:` | killed |
| a blocked, waiting or done status wins | term_test.go :: TestFormatTermModes | `prog.Status == "blocked" \|\| ` -> `` | killed |
| an idle unfinished session is waiting | term_test.go :: TestFormatTermModes | `case in.AgentState == "idle" && unfinished:` -> `case in.AgentState == "never" && unfinished:` | killed |
| control characters become spaces | term_test.go :: TestFormatTermModes | `if unicode.IsControl(r) {` -> `if false && unicode.IsControl(r) {` | killed |
| the title is clipped to 72 runes | term_test.go :: TestFormatTermModes | `titleRunes      = 72` -> `titleRunes      = 73` | killed |
| the status line is clipped to 160 runes | term_test.go :: TestFormatTermModes | `statuslineRunes = 160` -> `statuslineRunes = 161` | killed |
| a done status line has no next step | term_test.go :: TestFormatTermModes | `next = "none"` -> `next = "—"` | killed |
| Now falls back to the claim's activity | term_test.go :: TestFormatTermModes | `firstOf(prog.Now, doing, "none")` -> `firstOf(prog.Now, "none", doing)` | killed |
| a title with no total ignores the progress | term_test.go :: TestFormatTermModes | `case prog != nil && prog.Total > 0:` -> `case prog != nil:` | killed |
| the hook does nothing with ZN_LIVE=off | skills-and-hooks.spec.luau | `[[ ${ZN_LIVE:-} != off && ` -> `[[ ` | killed |
| the hook does nothing under a spec fence | skills-and-hooks.spec.luau | `${PICKMAN_FENCE_SPECS:-}` -> `` | killed |
| the hook does nothing headless | agy-progress.spec.luau | `${ZN_DISPATCH:-}` -> `` | killed |
| the hook refuses a hostile conversation id | skills-and-hooks.spec.luau | ` && index($conv, "..") < 0` -> ` \|\| $conv ne ""` | killed |
| the hook accepts tool_input too | agy-progress.spec.luau | `: (ref($d->{tool_input}) eq "HASH" ? $d->{tool_input} : {});` -> `: {};` | killed |
| a failed step makes it blocked | agy-progress.spec.luau | `$blocked ? "blocked" : ` -> `` | killed |
| now is the failed step when blocked | agy-progress.spec.luau | `clean($blocked ? $failed : join(", ", @now))` -> `clean(join(", ", @now))` | killed |
| skipped steps count as done | agy-progress.spec.luau | `$state eq "done" \|\| $state eq "skipped"` -> `$state eq "done"` | killed |
| the unit is the first id in a title | agy-progress.spec.luau | `(?<![A-Za-z0-9])([fdcR][0-9]{4})` -> `([fdcR][0-9]{4})` | killed |
| titles are clipped to 480 bytes | agy-progress.spec.luau | `chop $s while length(encode_utf8($s)) > 480;` -> `` | killed |
| the hook finds a worktree's main checkout | agy-progress.spec.luau | `if [[ -f $dir/.git ]]; then` -> `if false; then` | killed |
| status command: an unknown mode is the status line | agy-progress.spec.luau | `[[ $mode == title ]] \|\| mode=statusline` -> `:` | killed |
| status command: ZN_LIVE=off prints the fallback | agy-progress.spec.luau | `${ZN_LIVE:-} != off && ` -> `` | killed |
| status command: a failing term falls back | agy-progress.spec.luau | `2>/dev/null) && [[ -n $line ]]; then` -> `2>/dev/null) \|\| true; then` | killed |
| status command: it finds a worktree's main checkout | agy-progress.spec.luau | `if [[ -n $dir && -f $dir/.git ]]; then` -> `if false; then` | killed |
| status command: delegates to znlive term | skills-and-hooks.spec.luau | `"$znlive" term --mode "$mode"` -> `false` | killed |
| session reports the worker that holds a claim | progress_test.go :: TestSessionJoin | `if _, holds := c.held[w.ID]; holds {` -> `if false {` | killed |
| the progress status beats the agent state | term_test.go :: TestFormatTermModes | `case prog.Status != "": status = prog.Status` -> `` | killed |
| idle waits only on unfinished progress | term_test.go :: TestFormatTermModes | `prog.DoneCount < prog.Total` -> `true` | killed |
| the title takes next before done | term_test.go :: TestFormatTermModes | `firstOf(prog.Now, prog.Next, prog.Done)` -> `firstOf(prog.Now, prog.Done, prog.Next)` | killed |
| the title falls back to done | term_test.go :: TestFormatTermModes | `firstOf(prog.Now, prog.Next, prog.Done)` -> `firstOf(prog.Now, prog.Next)` | killed |
| a pending approval waits over unfinished progress | term_test.go :: TestFormatTermModes | `case in.ToolConfirmationPending \|\| (` -> `case (` | killed |
| a pending approval waits without progress | term_test.go :: TestFormatTermModes | `if in.ToolConfirmationPending {` -> `if false {` | killed |
| term reads tool_confirmation_pending | term_test.go :: TestTermInputReadsThePendingApproval | `in.ToolConfirmationPending, _ = d["tool_confirmation_pending"].(bool)` -> `` | killed |
| a pending approval waits with no steps to count | term_test.go :: TestFormatTermModes | `case in.ToolConfirmationPending \|\| (in.AgentState == "idle" && unfinished):` -> `case (in.ToolConfirmationPending \|\| in.AgentState == "idle") && unfinished:` | killed |
