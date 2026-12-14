package livecmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"znile/internal/live"
	"znile/internal/where"
	"znile/internal/wire"
)

// termBudget is the longest term waits for a running daemon: a status line is drawn often and never blocks the CLI.
const termBudget = 300 * time.Millisecond

// The widest a title and a status line are, in runes.
const (
	titleRunes      = 72
	statuslineRunes = 160
)

// TermInput is what the CLI's title or statusLine payload says about its session.
type TermInput struct {
	ConversationID string
	AgentState     string
	CurrentDir     string
	// ToolConfirmationPending: the CLI holds a tool call until the person approves it, whatever its agent state says.
	ToolConfirmationPending bool
}

// SessionState is what the live layer holds for one session; each part is nil when it has none.
type SessionState struct {
	Worker   *live.Worker   `json:"worker"`
	Claim    *live.Claim    `json:"claim"`
	Progress *live.Progress `json:"progress"`
}

// FormatTerm renders one line: the window title (mode "title") or the status line (any other mode). It is pure.
func FormatTerm(mode string, in TermInput, state *SessionState) string {
	folder := "zn"
	if in.CurrentDir != "" {
		folder = filepath.Base(in.CurrentDir)
	}
	fallback := in.AgentState
	if fallback == "" {
		fallback = "idle"
	}
	var claim *live.Claim
	var prog *live.Progress
	if state != nil {
		claim, prog = state.Claim, state.Progress
	}
	unit := ""
	switch {
	case claim != nil && claim.Unit != "":
		unit = claim.Unit
	case prog != nil && prog.Unit != "":
		unit = prog.Unit
	case prog != nil:
		unit = prog.Skill
	}
	status := fallback
	if in.ToolConfirmationPending {
		status = "waiting"
	}
	if prog != nil {
		unfinished := prog.Total > 0 && prog.DoneCount < prog.Total
		switch {
		case prog.Status == "blocked" || prog.Status == "waiting" || prog.Status == "done":
			status = prog.Status
		case in.ToolConfirmationPending || (in.AgentState == "idle" && unfinished):
			status = "waiting"
		case prog.Status != "":
			status = prog.Status
		}
	}
	line, limit := "", statuslineRunes
	if mode == "title" {
		line, limit = titleLine(folder, unit, status, claim, prog), titleRunes
	} else {
		line = barLine(folder, unit, status, claim, prog)
	}
	return clip(oneLine(line), limit)
}

// titleLine is the window title: progress with a total first, then the claim, then the folder.
func titleLine(folder, unit, status string, claim *live.Claim, prog *live.Progress) string {
	switch {
	case prog != nil && prog.Total > 0:
		head := fmt.Sprintf("%d/%d", prog.DoneCount, prog.Total)
		if unit != "" {
			head = unit + " " + head
		}
		line := "[" + head + "]"
		if what := firstOf(prog.Now, prog.Next, prog.Done); what != "" {
			line += " " + what
		}
		return line + " — " + status
	case claim != nil:
		line := "[" + claim.Unit + "] " + claim.Activity
		if claim.Step != "" {
			line += " " + claim.Step
		}
		return line + " — " + status
	}
	return folder + " — " + status
}

// barLine is the status line: the progress, else the claim, else the folder.
func barLine(folder, unit, status string, claim *live.Claim, prog *live.Progress) string {
	label := firstOf(unit, folder)
	switch {
	case prog != nil:
		line := label + " | " + status
		if prog.Total > 0 {
			line += fmt.Sprintf(" (%d/%d)", prog.DoneCount, prog.Total)
		}
		next := prog.Next
		if next == "" {
			next = "—"
			if status == "done" {
				next = "none"
			}
		}
		doing := ""
		if claim != nil {
			doing = claim.Activity
		}
		return line + " | Done: " + firstOf(prog.Done, "none") + " | Now: " + firstOf(prog.Now, doing, "none") +
			" | Next: " + next
	case claim != nil:
		line := label + " | " + status + " | Now: " + claim.Activity
		if claim.Step != "" {
			line += " (" + claim.Step + ")"
		}
		return line
	}
	return folder + " | " + status
}

// firstOf is the first value that is not empty.
func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// oneLine replaces every control character with a space.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// clip cuts s to limit runes, ending in "..." when it was longer.
func clip(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-3]) + "..."
}

// termInput reads a payload leniently: what is missing or of another shape is left empty.
func termInput(raw []byte) TermInput {
	var d map[string]any
	if json.Unmarshal(raw, &d) != nil {
		return TermInput{}
	}
	str := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			if s, ok := m[k].(string); ok && s != "" {
				return s
			}
		}
		return ""
	}
	in := TermInput{ConversationID: str(d, "conversation_id", "conversationId"), AgentState: str(d, "agent_state")}
	in.ToolConfirmationPending, _ = d["tool_confirmation_pending"].(bool)
	if w, ok := d["workspace"].(map[string]any); ok {
		in.CurrentDir = str(w, "current_dir")
	}
	if in.CurrentDir == "" {
		in.CurrentDir = str(d, "cwd")
	}
	return in
}

// sessionState asks an already running daemon about the session, never starting one; nil when it cannot tell.
func sessionState(o *optsState, in TermInput) *SessionState {
	if in.ConversationID == "" || os.Getenv("ZN_LIVE") == "off" {
		return nil
	}
	cwd := in.CurrentDir
	if cwd == "" {
		var err error
		if cwd, err = os.Getwd(); err != nil {
			return nil
		}
	}
	dir, _, err := resolveDirFrom(o, cwd)
	if err != nil {
		return nil
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	conn, err := wire.Dial(where.ClientSocket(real), filepath.Join(real, "lock"))
	if err != nil {
		return nil
	}
	r := live.Request{Op: "session", Dir: real, Proto: live.Proto, Session: in.ConversationID}
	res, err := wire.Call(conn, r, termBudget, nil)
	if err != nil || res.Reply == nil || !res.Reply.OK() || len(res.Lines) == 0 {
		return nil
	}
	var state SessionState
	if json.Unmarshal(res.Lines[0], &state) != nil {
		return nil
	}
	return &state
}

// runTerm reads the CLI's payload and prints one line. It exits 0 whatever it finds: a CLI must never show an error or
// a blank bar.
func runTerm(o *optsState, opts Options) int {
	if o.mode != "" && o.mode != "title" && o.mode != "statusline" {
		fmt.Fprintf(opts.err(), "znlive term: --mode is title or statusline, got %q\n", o.mode)
		return ExitUsage
	}
	raw, _ := io.ReadAll(io.LimitReader(opts.in(), 1<<20))
	in := termInput(raw)
	found := make(chan *SessionState, 1)
	go func() { // owner: runTerm; ends within wire.Dial's and Call's own limits, and never blocks on the channel
		found <- sessionState(o, in)
	}()
	var state *SessionState
	select {
	case state = <-found:
	case <-time.After(termBudget):
	}
	fmt.Fprintln(opts.out(), FormatTerm(o.mode, in, state))
	return ExitOK
}
