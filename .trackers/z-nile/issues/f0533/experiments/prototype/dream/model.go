package dream

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// AuditMaxTokens caps the model step's tokens below the activity's max_tokens.
const AuditMaxTokens = 1_000_000

// SeedLine is the pre-c0458 README line (89a1a4efe^:z-nile/README.md:267): z-work runs "a clean code review" per layer.
const SeedLine = "5. **z-work**: `./zn work` (or `./zn work R0010`) in a session a person opened takes the next prepared raft, or that one, and follows zz-execute one layer at a time. `start` opens a draft PR; experiments, tests, the change, a clean code review; `./zn done` promotes the specs, moves the items to `done/` and marks the PR ready; the PR merges when the gate and CI are green. `/z-code R0010` is z-work with that raft named. The session ends when the raft lands or is released."

// Seed replaces the README's first line beginning "5. **z-work**" with SeedLine, or appends it; it returns the text and line.
func Seed(readme string) (string, int) {
	lines := strings.Split(readme, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "5. **z-work**") {
			lines[i] = SeedLine
			return strings.Join(lines, "\n"), i + 1
		}
	}
	trail := strings.HasSuffix(readme, "\n")
	t := strings.TrimSuffix(readme, "\n")
	n := len(strings.Split(t, "\n")) + 1
	t += "\n" + SeedLine
	if trail {
		t += "\n"
	}
	return t, n
}

// AuditPrompt is the fixed prompt over the docs' repo paths.
func AuditPrompt(docs []string) string {
	return "The folder ./docs holds copies of this repository's instruction docs, each at ./docs/<repo path>:\n- " +
		strings.Join(docs, "\n- ") + "\n\n" +
		"Find every pair of lines, in different places of these docs, that cannot both be true now. One rule stated two ways is " +
		"not a pair; a planned feature marked *captured* or *designed* is not a contradiction of what exists.\n" +
		"Read only files under docs/, by relative paths. Run no shell command, use no ~, $ or glob, and change no file.\n\n" +
		"Answer NONE when there is no pair. Otherwise one block per pair:\n### C<n>\nA: <repo path>:<line>\nB: <repo path>:<line>\n" +
		"Why: <one sentence>\nthen one fenced diff block that makes the pair agree.\n"
}

// Loc is a place in a doc.
type Loc struct {
	Path string
	Line int
}

// Pair is one contradiction of the answer.
type Pair struct {
	A, B Loc
	Why  string
	Diff []string
}

var locRe = regexp.MustCompile(`^([AB]):\s*(\S+):([0-9]+)\s*$`)

// ParsePairs reads the answer's blocks; a block missing A, B or the diff, or naming a path not among lines (doc -> its line
// count) or a line past its end, is dropped and counted.
func ParsePairs(answer string, lines map[string]int) ([]Pair, int) {
	var out []Pair
	dropped := 0
	blocks := strings.Split("\n"+answer, "\n### C")
	for _, b := range blocks[1:] {
		var p Pair
		okA, okB, inDiff, hasDiff, bad := false, false, false, false, false
		for _, l := range strings.Split(b, "\n")[1:] {
			if inDiff {
				if strings.HasPrefix(l, "```") {
					inDiff = false
					continue
				}
				p.Diff = append(p.Diff, l)
				continue
			}
			if strings.HasPrefix(l, "```diff") {
				inDiff, hasDiff = true, true
				continue
			}
			if m := locRe.FindStringSubmatch(l); m != nil {
				n, _ := strconv.Atoi(m[3])
				if max, ok := lines[m[2]]; !ok || n < 1 || n > max {
					bad = true
				}
				if m[1] == "A" {
					p.A, okA = Loc{m[2], n}, true
				} else {
					p.B, okB = Loc{m[2], n}, true
				}
				continue
			}
			if w, ok := strings.CutPrefix(l, "Why:"); ok {
				p.Why = strings.TrimSpace(w)
			}
		}
		if !okA || !okB || !hasDiff || bad {
			dropped++
			continue
		}
		out = append(out, p)
	}
	return out, dropped
}

// SplitSeed removes the pair naming the seeded README line.
func SplitSeed(pairs []Pair, seedLine int) ([]Pair, bool) {
	var rest []Pair
	found := false
	seed := Loc{"z-nile/README.md", seedLine}
	for _, p := range pairs {
		if p.A == seed || p.B == seed {
			found = true
			continue
		}
		rest = append(rest, p)
	}
	return rest, found
}

var tokSplit = regexp.MustCompile("[\\s'\";|&<>()]+")

// Role is what one string value of a tool call's input is.
type Role int

const (
	// Ignore: text that names no place (a search pattern, a description, a filter).
	Ignore Role = iota
	// Path: a file or folder the tool opens.
	Path
	// RelGlob: a glob read from the tool's folder.
	RelGlob
	// Command: a shell command line, judged token by token (ScanTokens).
	Command
)

// ToolCall is one tool call: its tool's name and its input's string values by key.
type ToolCall struct {
	Name   string
	Inputs map[string]string
}

// ToolRoles gives, per runtime, the role of each string key of each tool the audit may use. A tool or key not listed
// discards the answer; a runtime with no table is scanned with ScanTokens over all its values.
var ToolRoles = map[string]map[string]map[string]Role{
	"claude-cli": {
		"Read":      {"file_path": Path},
		"Glob":      {"pattern": RelGlob, "path": Path},
		"Grep":      {"pattern": Ignore, "path": Path, "glob": Ignore, "type": Ignore, "output_mode": Ignore},
		"LS":        {"path": Path},
		"Bash":      {"command": Command, "description": Ignore},
		"TodoWrite": {},
	},
}

// unsafeWord: a value that names a place through the home folder, a variable, a command substitution or a walk up.
func unsafeWord(v string) bool {
	if strings.HasPrefix(v, "~") || strings.ContainsAny(v, "$`") {
		return true
	}
	for _, seg := range strings.Split(v, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// ScanCall keeps one tool call only when every string value of its input stays inside the run folder (runDirs: its
// spellings), judged by its role on the runtime's table.
func ScanCall(c ToolCall, runtime string, runDirs []string) bool {
	table, ok := ToolRoles[runtime]
	if !ok {
		keys := make([]string, 0, len(c.Inputs))
		for k := range c.Inputs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		vals := make([]string, len(keys))
		for i, k := range keys {
			vals[i] = c.Inputs[k]
		}
		return ScanTokens(strings.Join(vals, " "), runDirs)
	}
	roles, ok := table[c.Name]
	if !ok {
		return false
	}
	for k, v := range c.Inputs {
		role, ok := roles[k]
		if !ok {
			return false
		}
		switch role {
		case Path:
			if unsafeWord(v) {
				return false
			}
			if strings.HasPrefix(v, "/") {
				in := false
				for _, d := range runDirs {
					if v == d || strings.HasPrefix(v, d+"/") {
						in = true
					}
				}
				if !in {
					return false
				}
			}
		case RelGlob:
			if unsafeWord(v) || strings.HasPrefix(v, "/") {
				return false
			}
		case Command:
			if !ScanTokens(v, runDirs) {
				return false
			}
		}
	}
	return true
}

// ScanTokens keeps one command line (or a runtime's joined values) only when it stays inside the run folder.
func ScanTokens(input string, runDirs []string) bool {
	inside := false
	for _, t := range tokSplit.Split(input, -1) {
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "~") || strings.ContainsAny(t, "$`*?[") || strings.Contains(t, "..") || t == "cd" {
			return false
		}
		if strings.HasPrefix(t, "/") {
			ok := false
			for _, d := range runDirs {
				if t == d || strings.HasPrefix(t, d+"/") {
					ok = true
				}
			}
			if !ok {
				return false
			}
			inside = true
			continue
		}
		if strings.Contains(t, "/") {
			if !strings.HasPrefix(t, "docs/") && !strings.HasPrefix(t, "./docs/") {
				return false
			}
			inside = true
			continue
		}
		if t == "docs" {
			inside = true
		}
	}
	return inside
}
