// Package reap implements the macOS leaked-process reaper matching z-nile/engine/reap.luau and cmd/reap.luau.
package reap

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// NetArgv0 is the argv[0] sentinel carried by watch-net kick shells.
const NetArgv0 = "zn-watch-net-kick"

// NetDetach is the Perl one-liner used by watch-net kick to detach into a new process group.
const NetDetach = "setpgrp(0, 0); exec @ARGV or die"

// NetSeconds is the watch-net bounded time limit in seconds.
const NetSeconds = 3600

// NetScript is the exact bash script run by watch-net kick, used to shelter young watch-net shells.
const NetScript = `unset ZN_BOUNDED_DEADLINE; ulimit -St "$(ulimit -Ht)" 2>/dev/null; cd "$1" || exit 1; ( ./zn run --time 3600 -- ./zn watch-net --ready "$3" --start "$5" --limit "$6" > "$2" 2>&1; echo $? > "$4.tmp"; mv "$4.tmp" "$4" ) > /dev/null 2>&1 & echo $!`

// NetMaxAge is the maximum age in seconds during which a watch-net shell is sheltered from the orphan rule.
const NetMaxAge = NetSeconds + 600

// SessionCLIs names the interactive AI CLI programs whose ending sessions may reap their own tool shells.
var SessionCLIs = map[string]bool{
	"claude": true,
	"agy":    true,
}

// Targets names core tooling executables eligible for the marked-deadline rule (zn is the Go engine that replaced
// the Lune and Perl one, c0524).
var Targets = map[string]bool{
	"zn":            true,
	"lune":          true,
	"git":           true,
	"sh":            true,
	"bash":          true,
	"perl":          true,
	"zn-sync-board": true,
}

// Interpreters names runtime interpreters eligible for the marked-deadline rule.
var Interpreters = map[string]bool{
	"node":    true,
	"python":  true,
	"python3": true,
	"ruby":    true,
	"deno":    true,
	"bun":     true,
	"luau":    true,
	"rojo":    true,
}

// Orphanable names programs eligible for the ownerless-orphan rule.
var Orphanable = map[string]bool{
	"lune":          true,
	"git":           true,
	"sh":            true,
	"bash":          true,
	"perl":          true,
	"node":          true,
	"python":        true,
	"python3":       true,
	"ruby":          true,
	"deno":          true,
	"bun":           true,
	"luau":          true,
	"rojo":          true,
	"sleep":         true,
	"tail":          true,
	"gh":            true,
	"grep":          true,
	"ugrep":         true,
	"bfs":           true,
	"watch":         true,
	"yes":           true,
	"caffeinate":    true,
	"zn-sync-board": true,
}

// Chain names intermediate process names allowed between an ownerless orphan and launchd (pid 1).
var Chain = map[string]bool{
	"ugrep":         true,
	"bfs":           true,
	"sleep":         true,
	"tail":          true,
	"gh":            true,
	"grep":          true,
	"watch":         true,
	"yes":           true,
	"caffeinate":    true,
	"node":          true,
	"python":        true,
	"python3":       true,
	"lune":          true,
	"git":           true,
	"sh":            true,
	"bash":          true,
	"zsh":           true,
	"perl":          true,
	"env":           true,
	"sandbox-exec":  true,
	"zn-sync-board": true,
}

// Proc represents one parsed process entry from BSD ps plus optional cwd and marker metadata.
type Proc struct {
	PID          int
	PPID         int
	UID          int
	Age          int
	CPU          int
	Start        string
	Command      string
	Cwd          string
	Deadline     string
	Conversation string
}

// Options configures the pure Decide and WantCwd process selection rules.
type Options struct {
	UID             int
	Now             int64
	MinAge          int
	Grace           int
	Roots           []string
	Scratch         []string
	Self            []int
	Under           int
	HasUnder        bool
	Conversation    string
	SessionAnywhere bool
}

// Target represents a leaked root process, the reason it was selected, and its descendant tree.
type Target struct {
	Proc Proc
	Why  string
	Tree []Proc
}

// Scope describes the filesystem roots, scratch prefixes, and session-anywhere policy for reaping.
type Scope struct {
	Roots           []string
	Scratch         []string
	SessionAnywhere bool
}

// CheckArgs holds CLI option values validated by CheckOptions.
type CheckArgs struct {
	Roots         []string
	Under         int
	HasUnder      bool
	UnderIsClaude bool
	MinAge        int
	Home          string
}

var (
	psLineRe       = regexp.MustCompile(`^\s*(\d+)\s+(\d+)\s+(-?\d+)\s+(\S+)\s+(\S+)\s+([A-Za-z]{3} [A-Za-z]{3} +\d+ [\d:]+ \d+)\s+(.*)$`)
	daysRe         = regexp.MustCompile(`^(\d+)-(.+)$`)
	wsRe           = regexp.MustCompile(`\s+`)
	pidRestRe      = regexp.MustCompile(`^\s*(\d+)\s+(.*)$`)
	deadlineRe     = regexp.MustCompile(`[ \t]ZN_BOUNDED_DEADLINE=(\d+)`)
	convEnvRe      = regexp.MustCompile(`[ \t]ANTIGRAVITY_CONVERSATION_ID=([A-Za-z0-9_.-]+)`)
	agyShellRe     = regexp.MustCompile(`^\s*\S+\s+-c(\s+|$)`)
	netRestRe      = regexp.MustCompile(`^\s*\S+ (.*)$`)
	scratchDotRe   = regexp.MustCompile(`^[A-Za-z0-9]+/?`)
	tenDigitsRe    = regexp.MustCompile(`^\d{10}$`)
	runningLineRe  = regexp.MustCompile(`^\s*(\d+)\s+(\S+)\s+(.*?)\s*$`)
	validConvIDRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	firstWordRe    = regexp.MustCompile(`^\s*(\S+)`)
	nonEmptyDigits = regexp.MustCompile(`^\d+$`)
)

// Seconds converts a BSD ps elapsed or CPU time string ([[dd-]hh:]mm:ss[.cc]) into whole seconds.
func Seconds(text string) (int, bool) {
	days := 0
	rest := text
	if m := daysRe.FindStringSubmatch(text); m != nil {
		d, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, false
		}
		days = d
		rest = m[2]
	}
	parts := strings.Split(rest, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	total := 0.0
	for _, p := range parts {
		if p == "" {
			return 0, false
		}
		n, err := strconv.ParseFloat(p, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
			return 0, false
		}
		total = total*60 + n
	}
	return int(math.Floor(total + float64(days)*86400)), true
}

// Parse parses `ps -axww -o pid=,ppid=,uid=,etime=,time=,lstart=,command=` output and reports unreadable non-empty lines.
func Parse(text string) ([]Proc, []string) {
	var procs []Proc
	var problems []string
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		m := psLineRe.FindStringSubmatch(line)
		if m != nil {
			pid, err1 := strconv.Atoi(m[1])
			ppid, err2 := strconv.Atoi(m[2])
			uid, err3 := strconv.Atoi(m[3])
			age, ok1 := Seconds(m[4])
			used, ok2 := Seconds(m[5])
			if err1 == nil && err2 == nil && err3 == nil && ok1 && ok2 {
				procs = append(procs, Proc{
					PID:     pid,
					PPID:    ppid,
					UID:     uid,
					Age:     age,
					CPU:     used,
					Start:   m[6],
					Command: m[7],
				})
				continue
			}
		}
		trunc := line
		if len(trunc) > 80 {
			trunc = trunc[:80]
		}
		problems = append(problems, "unreadable ps line: "+trunc)
	}
	return procs, problems
}

func firstWord(command string) string {
	m := firstWordRe.FindStringSubmatch(command)
	if m == nil {
		return ""
	}
	return m[1]
}

// IsFrameworkPython reports whether command starts with a macOS Python.framework executable path.
func IsFrameworkPython(command string) bool {
	first := firstWord(command)
	return strings.Contains(first, "/Python.framework/") && strings.HasSuffix(first, "/Python.app/Contents/MacOS/Python")
}

// Name returns the executable basename of command, stripping a leading login dash and mapping framework Python to python3.
func Name(command string) string {
	first := firstWord(command)
	if IsFrameworkPython(command) {
		return "python3"
	}
	trimmed := strings.TrimPrefix(first, "-")
	if idx := strings.LastIndexByte(trimmed, '/'); idx >= 0 {
		return trimmed[idx+1:]
	}
	return trimmed
}

// Shown collapses whitespace in command and truncates it to 100 bytes followed by "...".
func Shown(command string) string {
	c := wsRe.ReplaceAllString(command, " ")
	if len(c) > 100 {
		return c[:100] + "..."
	}
	return c
}

// Markers extracts ZN_BOUNDED_DEADLINE values strictly after each process's exact Command prefix in `ps -E` output.
func Markers(text string, procs []Proc) map[int]string {
	byPid := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPid[p.PID] = p
	}
	out := make(map[int]string)
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		m := pidRestRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		proc, ok := byPid[pid]
		if !ok || !strings.HasPrefix(m[2], proc.Command) {
			continue
		}
		tail := m[2][len(proc.Command):]
		if dm := deadlineRe.FindStringSubmatch(tail); dm != nil {
			out[pid] = dm[1]
		}
	}
	return out
}

// Conversations extracts ANTIGRAVITY_CONVERSATION_ID values strictly after each process's exact Command prefix in `ps -E` output.
func Conversations(text string, procs []Proc) map[int]string {
	byPid := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPid[p.PID] = p
	}
	out := make(map[int]string)
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		m := pidRestRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		proc, ok := byPid[pid]
		if !ok || !strings.HasPrefix(m[2], proc.Command) {
			continue
		}
		tail := m[2][len(proc.Command):]
		if cm := convEnvRe.FindStringSubmatch(tail); cm != nil {
			out[pid] = cm[1]
		}
	}
	return out
}

// SessionRoot returns the nearest ancestor PID in self whose process Name is in SessionCLIs.
func SessionRoot(procs []Proc, self []int) (int, bool) {
	byPid := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPid[p.PID] = p
	}
	for _, pid := range self {
		if p, ok := byPid[pid]; ok && SessionCLIs[Name(p.Command)] {
			return pid, true
		}
	}
	return 0, false
}

// IsGoTestBinary reports whether command invokes a temporary `go-build*/*.test` binary outside macOS `.app/Contents/`.
func IsGoTestBinary(command string) bool {
	exe := strings.TrimPrefix(firstWord(command), "-")
	if exe == "" || strings.Contains(exe, ".app/Contents/") {
		return false
	}
	segs := strings.Split(exe, "/")
	if len(segs) < 2 {
		return false
	}
	base := segs[len(segs)-1]
	if len(base) <= 5 || base == "..test" || !strings.HasSuffix(base, ".test") {
		return false
	}
	for _, seg := range segs[:len(segs)-1] {
		if strings.HasPrefix(seg, "go-build") {
			return true
		}
	}
	return false
}

// GoTestCommandInScope reports whether a `go-build*/*.test` command's executable path or `--dir` argument lies inside roots or scratch.
func GoTestCommandInScope(command string, roots, scratch []string) bool {
	if !IsGoTestBinary(command) {
		return false
	}
	tokens := strings.Fields(command)
	if len(tokens) == 0 {
		return false
	}
	exe := strings.TrimPrefix(tokens[0], "-")
	if inScope(exe, roots, scratch) {
		return true
	}
	for i := 1; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "--dir" && i+1 < len(tokens) {
			if inScope(tokens[i+1], roots, scratch) {
				return true
			}
		} else if arg, ok := strings.CutPrefix(tok, "--dir="); ok {
			if inScope(arg, roots, scratch) {
				return true
			}
		}
	}
	return false
}

// IsToolShell reports whether command is a Claude Code shell-snapshot tool shell.
func IsToolShell(command string) bool {
	return strings.Contains(command, "/shell-snapshots/")
}

// IsAgyToolShell reports whether command is a zsh, bash, or sh invoked with -c as its second token.
func IsAgyToolShell(command string) bool {
	nm := Name(command)
	if nm != "zsh" && nm != "bash" && nm != "sh" {
		return false
	}
	return agyShellRe.MatchString(command)
}

// IsNet reports whether p is a young detached watch-net kick bash shell.
func IsNet(p Proc) bool {
	if Name(p.Command) != "bash" || p.Age > NetMaxAge {
		return false
	}
	m := netRestRe.FindStringSubmatch(p.Command)
	if m == nil {
		return false
	}
	prefix := "-c " + NetScript + " " + NetArgv0 + " /"
	return strings.HasPrefix(m[1], prefix)
}

// Detached `./zn sync` board-refresh shelter constants (c0609).
const (
	BoardArgv0   = "zn-sync-board"
	BoardSeconds = 300
	BoardMaxAge  = BoardSeconds + 60
)

// IsBoardRefresh reports whether p is a young detached `zn-sync-board` process spawned by `zn sync`.
func IsBoardRefresh(p Proc) bool {
	return Name(p.Command) == BoardArgv0 &&
		p.Age <= BoardMaxAge &&
		(strings.Contains(p.Command, "bounded.pl") || strings.Contains(p.Command, "run --time")) &&
		strings.Contains(p.Command, "--board-only")
}

func under(path, root string) bool {
	r := strings.TrimRight(root, "/")
	return path == r || strings.HasPrefix(path, r+"/")
}

func underScratch(path, prefix string) bool {
	if strings.HasSuffix(prefix, ".") {
		if !strings.HasPrefix(path, prefix) {
			return false
		}
		return scratchDotRe.MatchString(path[len(prefix):])
	}
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	rest := path[len(prefix):]
	return rest == "" || strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "--")
}

func inScope(cwd string, roots, scratch []string) bool {
	if cwd == "" {
		return false
	}
	for _, root := range roots {
		if root != "" && under(cwd, root) {
			return true
		}
	}
	for _, prefix := range scratch {
		if prefix != "" && underScratch(cwd, prefix) {
			return true
		}
	}
	return false
}

func legitGit(p Proc) bool {
	return Name(p.Command) == "git" && (strings.Contains(p.Command, "maintenance") || strings.Contains(p.Command, "fsmonitor"))
}

func underLegitGit(p Proc, byPid map[int]Proc) bool {
	at := p
	for i := 0; i < 64; i++ {
		if legitGit(at) {
			return true
		}
		if at.PPID <= 1 {
			return false
		}
		next, ok := byPid[at.PPID]
		if !ok {
			return false
		}
		at = next
	}
	return false
}

func underNet(p Proc, byPid map[int]Proc) bool {
	at := p
	for i := 0; i < 64; i++ {
		if IsNet(at) || IsBoardRefresh(at) {
			return true
		}
		if at.PPID <= 1 {
			return false
		}
		next, ok := byPid[at.PPID]
		if !ok {
			return false
		}
		at = next
	}
	return false
}

func ownerless(p Proc, byPid map[int]Proc) bool {
	at := p.PPID
	for seen := 1; at != 1; seen++ {
		parent, ok := byPid[at]
		if !ok || seen > 64 || !(Chain[Name(parent.Command)] || IsGoTestBinary(parent.Command)) {
			return false
		}
		at = parent.PPID
	}
	return true
}

func ownSubtree(p Proc, procs []Proc) []Proc {
	var out []Proc
	inTree := map[int]bool{p.PID: true}
	for range procs {
		grew := false
		for _, q := range procs {
			if !inTree[q.PID] && inTree[q.PPID] && q.PID > 1 && !SessionCLIs[Name(q.Command)] {
				inTree[q.PID] = true
				out = append(out, q)
				grew = true
			}
		}
		if !grew {
			break
		}
	}
	return out
}

func treeOf(p Proc, procs []Proc) []Proc {
	var out []Proc
	inTree := map[int]bool{p.PID: true}
	for range procs {
		grew := false
		for _, q := range procs {
			if !inTree[q.PID] && inTree[q.PPID] && q.PID > 1 {
				inTree[q.PID] = true
				out = append(out, q)
				grew = true
			}
		}
		if !grew {
			break
		}
	}
	return out
}

// WantCwd returns the PIDs whose working directories Decide needs from lsof.
func WantCwd(procs []Proc, opts Options) []int {
	selfSet := make(map[int]bool, len(opts.Self))
	for _, pid := range opts.Self {
		selfSet[pid] = true
	}
	var want []int
	for _, p := range procs {
		if p.UID == opts.UID && !selfSet[p.PID] {
			if p.Deadline != "" ||
				Orphanable[Name(p.Command)] ||
				IsGoTestBinary(p.Command) ||
				IsToolShell(p.Command) ||
				(opts.HasUnder && p.PPID == opts.Under) ||
				(opts.Conversation != "" && p.Conversation == opts.Conversation) {
				want = append(want, p.PID)
			}
		}
	}
	return want
}

// Decide applies the marked-deadline, session-end, and ownerless-orphan leak rules and deduplicates nested targets.
func Decide(procs []Proc, opts Options) []Target {
	byPid := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPid[p.PID] = p
	}
	selfSet := make(map[int]bool, len(opts.Self))
	for _, pid := range opts.Self {
		selfSet[pid] = true
	}
	underIsAgy := false
	if opts.HasUnder {
		if up, ok := byPid[opts.Under]; ok && Name(up.Command) == "agy" {
			underIsAgy = true
		}
	}

	var targets []Target
	for _, p := range procs {
		if p.PID <= 1 || p.UID != opts.UID || selfSet[p.PID] || underLegitGit(p, byPid) || IsNet(p) || IsBoardRefresh(p) {
			continue
		}
		sheltered := underNet(p, byPid)
		scoped := inScope(p.Cwd, opts.Roots, opts.Scratch) || GoTestCommandInScope(p.Command, opts.Roots, opts.Scratch)
		sessionShell := false
		if opts.HasUnder && p.PPID == opts.Under {
			if underIsAgy {
				if opts.Conversation != "" {
					if !SessionCLIs[Name(p.Command)] {
						hasTarget, hasOther, anyScoped := false, false, scoped
						inspect := func(q Proc) {
							if q.Conversation == opts.Conversation {
								hasTarget = true
								if inScope(q.Cwd, opts.Roots, opts.Scratch) {
									anyScoped = true
								}
							} else if q.Conversation != "" {
								hasOther = true
							}
						}
						inspect(p)
						for _, q := range ownSubtree(p, procs) {
							inspect(q)
						}
						sessionShell = hasTarget && !hasOther && anyScoped
					}
				} else {
					sessionShell = IsAgyToolShell(p.Command) && scoped
				}
			} else {
				sessionShell = IsToolShell(p.Command) && (scoped || opts.SessionAnywhere)
			}
		}
		if !scoped && !sessionShell {
			continue
		}
		name := Name(p.Command)
		why := ""
		var stamp int64
		hasStamp := false
		if tenDigitsRe.MatchString(p.Deadline) {
			if n, err := strconv.ParseInt(p.Deadline, 10, 64); err == nil {
				stamp = n
				hasStamp = true
			}
		}
		if scoped &&
			hasStamp &&
			stamp+int64(opts.Grace) < opts.Now &&
			(Targets[name] || Interpreters[name] || IsGoTestBinary(p.Command)) &&
			(!strings.Contains(p.Command, ".app/Contents/") || IsFrameworkPython(p.Command)) {
			why = fmt.Sprintf("past its ./zn run deadline by %ds", opts.Now-stamp)
		} else if sessionShell {
			why = "started by the session that is ending"
		} else if scoped &&
			(Orphanable[name] || IsGoTestBinary(p.Command) || IsToolShell(p.Command)) &&
			p.Age >= opts.MinAge &&
			!sheltered &&
			ownerless(p, byPid) {
			why = "orphaned (its parent is gone)"
		}
		if why != "" {
			targets = append(targets, Target{Proc: p, Why: why, Tree: treeOf(p, procs)})
		}
	}

	var kept []Target
	for i, tgt := range targets {
		nested := false
		for j, other := range targets {
			if i == j {
				continue
			}
			for _, d := range other.Tree {
				if d.PID == tgt.Proc.PID {
					nested = true
					break
				}
			}
			if nested {
				break
			}
		}
		if !nested {
			kept = append(kept, tgt)
		}
	}
	return kept
}

// BuildScope computes the reaping filesystem scope from explicit --root values or the default repository and scratch paths.
func BuildScope(mainDir, uid, temp string, roots []string) Scope {
	if len(roots) > 0 {
		out := make([]string, len(roots))
		copy(out, roots)
		return Scope{Roots: out, Scratch: nil, SessionAnywhere: false}
	}
	slug := strings.NewReplacer("/", "-", ".", "-").Replace(mainDir)
	scratch := []string{"/private/tmp/claude-" + uid + "/" + slug}
	if temp != "" {
		scratch = append(scratch,
			temp+"/claude-"+uid+"/"+slug,
			temp+"/pickman-run.",
			temp+"/pickman-guard.",
		)
	}
	return Scope{Roots: []string{mainDir}, Scratch: scratch, SessionAnywhere: true}
}

// CheckOptions validates --root, --under, and --min-age combinations, returning an empty string when valid.
func CheckOptions(a CheckArgs) string {
	homeTrim := strings.TrimRight(a.Home, "/")
	for _, root := range a.Roots {
		trimmed := strings.TrimRight(root, "/")
		if !strings.HasPrefix(root, "/") || trimmed == "" || trimmed == homeTrim {
			return fmt.Sprintf("--root %s must be an absolute folder that is neither / nor the home folder", root)
		}
		if strings.Contains("/"+root+"/", "/../") {
			return fmt.Sprintf("--root %s must not contain ..", root)
		}
	}
	explicit := len(a.Roots) > 0
	if a.HasUnder {
		if a.Under <= 1 {
			return fmt.Sprintf("--under %d is no session's process", a.Under)
		}
		if !a.UnderIsClaude && !explicit {
			return fmt.Sprintf("--under %d is not a claude process: name a --root to use it on other processes", a.Under)
		}
	}
	if a.MinAge < 60 && !explicit {
		return fmt.Sprintf("--min-age %d is under 60 seconds: name a --root to use it", a.MinAge)
	}
	return ""
}

func humanDuration(seconds int) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%dh%02dm", seconds/3600, (seconds%3600)/60)
	}
	return fmt.Sprintf("%dm%02ds", seconds/60, seconds%60)
}

// FormatLine formats one human-readable report line for a reaped or inspected Target.
func FormatLine(t Target, verb string) string {
	more := ""
	if len(t.Tree) > 0 {
		more = fmt.Sprintf(" +%d child(ren)", len(t.Tree))
	}
	cwd := t.Proc.Cwd
	if cwd == "" {
		cwd = "?"
	}
	return fmt.Sprintf(
		"reap: %s pid %d%s, age %s, cpu %s, %s, cwd %s: %s",
		verb, t.Proc.PID, more, humanDuration(t.Proc.Age), humanDuration(t.Proc.CPU), t.Why, cwd, Shown(t.Proc.Command),
	)
}

// ParseLsofCwd parses `lsof -a -d cwd -Fpn` output into a PID-to-working-directory map.
func ParseLsofCwd(text string) map[int]string {
	out := make(map[int]string)
	current := 0
	hasCurrent := false
	for _, line := range strings.Split(text, "\n") {
		if len(line) < 2 {
			continue
		}
		tag := line[0]
		rest := line[1:]
		if tag == 'p' {
			if pid, err := strconv.Atoi(rest); err == nil {
				current = pid
				hasCurrent = true
			} else {
				hasCurrent = false
			}
		} else if tag == 'n' && hasCurrent {
			out[current] = rest
		}
	}
	return out
}

// ParseRunning parses `ps -o pid=,stat=,lstart=` output and returns non-zombie PIDs still matching snapshot.
func ParseRunning(text string, snapshot map[int]string) map[int]bool {
	out := make(map[int]bool)
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		m := runningLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		stat := m[2]
		started := m[3]
		if !strings.HasPrefix(stat, "Z") && snapshot[pid] == started {
			out[pid] = true
		}
	}
	return out
}

// ValidateConversation reports whether id is a safe non-empty Antigravity conversation identifier.
func ValidateConversation(id string) bool {
	return id != "" && validConvIDRe.MatchString(id) && !strings.Contains(id, "..")
}
