// Package restack implements the native Go `./zn restack` command and its pure planning/state rules.
// Every commit of a layer is kept, with its subject and change, or the layer is refused unchanged.
package restack

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Facts describes the local and remote tip relationship for one layer branch.
type Facts struct {
	HasRemote   bool
	HasLocal    bool
	HasOrigin   bool
	LocalExtra  bool
	OriginExtra bool
	Foreign     bool
	OntoInTip   bool
}

// Plan holds the decided tip source ("local" or "origin") and action ("none", "foreign", "skip", "publish", "rebase").
type Plan struct {
	Source string
	Action string
}

// OrigBranch records a layer branch's local tip before the restack started ("" if absent).
type OrigBranch struct {
	Name string
	SHA  string
}

// State represents the on-disk `<git-dir>/zn-restack.state` marker.
type State struct {
	Raft     string
	Back     string
	Start    string
	Orig     []OrigBranch
	Judged   map[string]string
	Left     map[string]string
	Pushed   map[string]string
	Pushing  map[string]string
	Red      string
	RedSHA   string
	Conflict string
	Own      int
	Files    []string
}

// Stray describes a layer moved by a restack that was later reset back to its pre-run tip.
type Stray struct {
	Layer   string
	LeftSHA string
	Left    string
	Now     string
	Log     string
	Here    bool
}

// Move describes a branch movement performed by `--abort`.
type Move struct {
	Name string
	From string
	To   string
}

// Source picks "local" whenever the local branch holds a commit origin lacks (or origin has none), else "origin".
func Source(f Facts) string {
	if f.HasLocal && (!f.HasOrigin || f.LocalExtra) {
		return "local"
	}
	return "origin"
}

// Decide chooses the restack action for one layer from its git facts.
func Decide(f Facts) Plan {
	if !f.HasLocal && !f.HasOrigin {
		return Plan{Source: "origin", Action: "none"}
	}
	src := Source(f)
	if src == "local" && f.HasOrigin && f.OriginExtra && f.Foreign {
		return Plan{Source: src, Action: "foreign"}
	}
	if f.OntoInTip {
		if src == "local" && f.HasRemote && (!f.HasOrigin || f.LocalExtra) {
			return Plan{Source: src, Action: "publish"}
		}
		return Plan{Source: src, Action: "skip"}
	}
	return Plan{Source: src, Action: "rebase"}
}

// Trusted reports whether a diverged origin tip matches the SHA this clone recorded in refs/zn/pushed.
func Trusted(originSHA, pushed string) bool {
	return pushed != "" && pushed == originSHA
}

// Emptied reports whether a rebase or conflict resolution dropped an own commit.
func Emptied(expected, now int) bool {
	return expected > 0 && now < expected
}

// MovedSince reports whether a branch is at neither its pre-run tip nor where the run left it.
func MovedSince(current, orig, left string) bool {
	return current != orig && current != left
}

// AbortRefuses reports whether `--abort` must refuse to move a branch because someone else moved it.
func AbortRefuses(current, orig, left, pushed string) bool {
	return MovedSince(current, orig, left) && (pushed == "" || current != pushed)
}

// Strayed reports whether a moved layer was put back at its pre-run tip.
func Strayed(now, orig, left string) bool {
	return now != "" && left != "" && left != orig && now == orig
}

// StrayedMessage formats the `--continue` refusal when one or more layers strayed back to their pre-run tips.
func StrayedMessage(raft string, strays []Stray) string {
	lines := []string{
		fmt.Sprintf("restack of %s cannot continue: a layer this restack moved is back at its tip from before the run (what an older zn, an abort by hand or a branch moved back by hand leaves). Going on would rebuild it from that old tip and replace what the restack left. Nothing was changed.", raft),
	}
	for _, s := range strays {
		lines = append(lines, s.Layer+":")
		lines = append(lines, "  the restack left it at: "+s.Left)
		lines = append(lines, "  it is now at:           "+s.Now)
		lines = append(lines, "  on it now and not on what the restack left (git log --oneline <left>..<now>):")
		logLines := []string{"(none)"}
		if s.Log != "" {
			logLines = Lines(s.Log)
		}
		for _, l := range logLines {
			lines = append(lines, "    "+l)
		}
		move := fmt.Sprintf("git branch -f %s %s", s.Layer, s.LeftSHA)
		if s.Here {
			move = fmt.Sprintf("git switch --detach && git branch -f %s %s && git switch %s", s.Layer, s.LeftSHA, s.Layer)
		}
		lines = append(lines, "  to put it back on the tip the restack left: "+move)
	}
	lines = append(lines, fmt.Sprintf("To go on, keeping what you resolved: run the command above for each layer, then zn restack %s --continue.", raft))
	lines = append(lines, fmt.Sprintf("Or drop this restack: zn restack %s --abort, then zn restack %s. The abort discards a resolution you have not continued yet (the rebase in progress and what is staged), puts each layer it pushed on the tip it pushed, and leaves the others where it found them.", raft, raft))
	return strings.Join(lines, "\n")
}

// RefusedPushMessage formats the stop message when pushing a layer is rejected by origin.
func RefusedPushMessage(raft, layer string, published []string, why string) string {
	below := "No layer was pushed."
	if len(published) > 0 {
		below = fmt.Sprintf("Already pushed, and left as pushed: %s.", strings.Join(published, ", "))
	}
	return fmt.Sprintf("the push of %s was refused: origin's branch changed since this restack started, or the push failed. %s and the layers above it were not pushed. %s --continue does not fetch, so it cannot build on what origin holds now. To go on: zn restack %s --abort (it keeps the layers already pushed and puts the others back), then zn restack %s, which fetches and builds on origin's tip.\n%s", layer, layer, below, raft, raft, why)
}

// Published returns the layer names pushed by this restack run in walk order.
func Published(state *State) []string {
	out := make([]string, 0)
	for _, o := range state.Orig {
		if _, ok := state.Pushed[o.Name]; ok {
			out = append(out, o.Name)
		}
	}
	return out
}

// RestoreTo returns the target SHA for `--abort` (pushed tip if pushed, else orig; "" means delete).
func RestoreTo(state *State, name, orig string) string {
	if sha, ok := state.Pushed[name]; ok && sha != "" {
		return sha
	}
	return orig
}

// PushReason extracts only git's `! [...]` rejection lines so remote URLs are never printed.
func PushReason(stderr string) string {
	out := make([]string, 0)
	for _, line := range strings.Split(stderr, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "! [") {
			out = append(out, trimmed)
		}
	}
	return strings.Join(out, "\n")
}

// RedMessage formats the stop message when a restacked layer's check.sh fails.
func RedMessage(raft, layer, issue string, published []string) string {
	below := "No layer was pushed."
	if len(published) > 0 {
		below = fmt.Sprintf("Already pushed, and left as pushed: %s.", strings.Join(published, ", "))
	}
	return fmt.Sprintf("restack stopped at %s: %s check.sh failed on the restacked tip. %s and the layers above it are not pushed. %s The restacked tip stays on the branch %s, not pushed: fix the layer on that tip, zn finish %s, then run zn restack %s (it trusts that tip as your own work). zn restack %s --abort puts the layers not yet pushed back as before the run.", layer, issue, layer, below, layer, issue, raft, raft)
}

// AbortMessage formats the summary printed by `--abort`.
func AbortMessage(raft string, published []string, moves []Move) string {
	names := strings.Join(published, ", ")
	head := fmt.Sprintf("restack of %s aborted: every layer branch and the worktree are back as before the run; nothing had been pushed", raft)
	if len(published) > 0 {
		head = fmt.Sprintf("restack of %s aborted: every layer that was not yet pushed and the worktree are back as before the run; %s stay as pushed (an abort never moves origin back). A plain zn restack %s goes on from them.", raft, names, raft)
	}
	lines := []string{head}
	if len(moves) > 0 {
		lines = append(lines, "moved (the tip it was on -> the tip it is on now):")
		for _, m := range moves {
			from := m.From
			if from == "" {
				from = "(no branch)"
			}
			to := m.To
			if to == "" {
				to = "(deleted)"
			}
			lines = append(lines, fmt.Sprintf("  %s: %s -> %s", m.Name, from, to))
		}
	}
	return strings.Join(lines, "\n")
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func undash(s string) string {
	if s == "-" {
		return ""
	}
	return s
}

func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// RenderState serializes a restack marker in canonical line order.
func RenderState(state *State) string {
	lines := []string{
		"raft " + state.Raft,
		"back " + dash(state.Back),
		"start " + dash(state.Start),
	}
	for _, o := range state.Orig {
		lines = append(lines, fmt.Sprintf("orig %s %s", o.Name, dash(o.SHA)))
	}
	for _, name := range sortedMapKeys(state.Left) {
		lines = append(lines, fmt.Sprintf("left %s %s", name, state.Left[name]))
	}
	for _, name := range sortedMapKeys(state.Pushing) {
		lines = append(lines, fmt.Sprintf("pushing %s %s", name, state.Pushing[name]))
	}
	if state.Red != "" {
		lines = append(lines, fmt.Sprintf("red %s %s", state.Red, state.RedSHA))
	}
	for _, name := range sortedMapKeys(state.Pushed) {
		lines = append(lines, fmt.Sprintf("pushed %s %s", name, state.Pushed[name]))
	}
	for _, name := range sortedMapKeys(state.Judged) {
		lines = append(lines, fmt.Sprintf("judged %s %s", name, dash(state.Judged[name])))
	}
	if state.Conflict != "" {
		lines = append(lines, fmt.Sprintf("conflict %s %d", state.Conflict, state.Own))
		for _, f := range state.Files {
			lines = append(lines, "file "+f)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// ParseState parses a rendered restack marker, returning nil if text is not a valid marker.
func ParseState(text string) *State {
	st := &State{
		Orig:    make([]OrigBranch, 0),
		Judged:  make(map[string]string),
		Left:    make(map[string]string),
		Pushed:  make(map[string]string),
		Pushing: make(map[string]string),
		Files:   make([]string, 0),
	}
	seenBack := false
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		sp := strings.IndexByte(line, ' ')
		if sp <= 0 || sp == len(line)-1 {
			continue
		}
		key := line[:sp]
		rest := line[sp+1:]
		isAlpha := true
		for i := 0; i < len(key); i++ {
			c := key[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
				isAlpha = false
				break
			}
		}
		if !isAlpha {
			continue
		}
		if key == "file" {
			st.Files = append(st.Files, rest)
			continue
		}
		words := strings.Fields(rest)
		switch key {
		case "raft":
			if len(words) >= 1 {
				st.Raft = words[0]
			}
		case "back":
			seenBack = true
			if len(words) >= 1 {
				st.Back = undash(words[0])
			}
		case "start":
			if len(words) >= 1 {
				st.Start = undash(words[0])
			}
		case "orig":
			if len(words) == 2 {
				st.Orig = append(st.Orig, OrigBranch{Name: words[0], SHA: undash(words[1])})
			}
		case "judged":
			if len(words) == 2 {
				st.Judged[words[0]] = undash(words[1])
			}
		case "left":
			if len(words) == 2 {
				st.Left[words[0]] = words[1]
			}
		case "pushed":
			if len(words) == 2 {
				st.Pushed[words[0]] = words[1]
			}
		case "pushing":
			if len(words) == 2 {
				st.Pushing[words[0]] = words[1]
			}
		case "red":
			if len(words) == 2 {
				st.Red = words[0]
				st.RedSHA = words[1]
			}
		case "conflict":
			if len(words) >= 1 {
				st.Conflict = words[0]
			}
			if len(words) >= 2 {
				if n, err := strconv.Atoi(words[1]); err == nil {
					st.Own = n
				}
			}
		}
	}
	if st.Raft == "" || !seenBack {
		return nil
	}
	return st
}

// Lines splits text into non-empty lines.
func Lines(text string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Markers extracts `file:line` locations from `git diff --check` leftover conflict marker lines.
func Markers(checkOutput string) []string {
	out := make([]string, 0)
	const needle = ": leftover conflict marker"
	for _, line := range strings.Split(checkOutput, "\n") {
		if idx := strings.Index(line, needle); idx >= 0 {
			out = append(out, line[:idx])
		}
	}
	return out
}

// ConflictMessage formats the stderr message when restack stops on a content conflict.
func ConflictMessage(raft, layer string, files, published []string) string {
	lines := []string{
		fmt.Sprintf("restack stopped at %s: conflict in %d file(s) of %s, the rebase is left in progress:", layer, len(files), raft),
	}
	for _, f := range files {
		lines = append(lines, "  "+f)
	}
	lines = append(lines, fmt.Sprintf("resolve them, git add them, then run zn restack %s --continue", raft))
	lines = append(lines, fmt.Sprintf("(or zn restack %s --abort: it puts the layers not yet pushed and the worktree back as before the run, and leaves the pushed ones)", raft))
	if len(published) > 0 {
		lines = append(lines, fmt.Sprintf("already pushed: %s (each passed its check.sh); this layer and the ones above are not", strings.Join(published, ", ")))
	}
	return strings.Join(lines, "\n")
}

// InProgressMessage formats the refusal when a restack rebase is already stopped in the worktree.
func InProgressMessage(raft, layer string) string {
	return fmt.Sprintf("a restack of %s is in progress, stopped at %s: zn restack %s --continue after resolving, or zn restack %s --abort", raft, layer, raft, raft)
}

// UnresolvedMessage formats the refusal when `--continue` finds unmerged files or conflict markers.
func UnresolvedMessage(raft string, unmerged, marked []string) string {
	lines := []string{fmt.Sprintf("restack of %s cannot continue: the conflict is not resolved", raft)}
	for _, f := range unmerged {
		lines = append(lines, fmt.Sprintf("  unmerged: %s (resolve it, then git add it)", f))
	}
	for _, m := range marked {
		lines = append(lines, fmt.Sprintf("  conflict marker: %s", m))
	}
	return strings.Join(lines, "\n")
}
