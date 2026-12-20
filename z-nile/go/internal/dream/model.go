package dream

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// AuditMaxTokens caps the contradiction model step's tokens below the activity's max_tokens.
const AuditMaxTokens = 1_000_000

// SeedLine is the pre-c0458 README line planted to test whether the audit catches a contradiction.
const SeedLine = "5. **z-work**: `./zn work` (or `./zn work R0010`) in a session a person opened takes the next prepared raft, or that one, and follows zz-execute one layer at a time. `start` opens a draft PR; experiments, tests, the change, a clean code review; `./zn done` promotes the specs, moves the items to `done/` and marks the PR ready; the PR merges when the gate and CI are green. `/z-code R0010` is z-work with that raft named. The session ends when the raft lands or is released."

// Seed replaces the README's first line beginning "5. **z-work**" with SeedLine, or appends it, returning the text and 1-based line.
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

// AuditPrompt builds the fixed prompt listing the docs' repo-relative paths.
func AuditPrompt(docs []string) string {
	return "The folder ./docs holds copies of this repository's instruction docs, each at ./docs/<repo path>:\n- " +
		strings.Join(docs, "\n- ") + "\n\n" +
		"Find every pair of lines, in different places of these docs, that cannot both be true now. One rule stated two ways is " +
		"not a pair; a planned feature marked *captured* or *designed* is not a contradiction of what exists.\n" +
		"Read only files under docs/, by relative paths. Run no shell command, use no ~, $ or glob, and change no file.\n\n" +
		"Answer NONE when there is no pair. Otherwise one block per pair:\n### C<n>\nA: <repo path>:<line>\nB: <repo path>:<line>\n" +
		"Why: <one sentence>\nthen one fenced diff block that makes the pair agree.\n"
}

// Loc is a doc path and 1-based line number.
type Loc struct {
	Path string
	Line int
}

// Pair is one contradiction parsed from the model answer.
type Pair struct {
	A, B Loc
	Why  string
	Diff []string
}

var locRe = regexp.MustCompile(`^([AB]):\s*(\S+):([0-9]+)\s*$`)

// ParsePairs parses contradiction blocks from answer, dropping blocks missing A, B, or diff, or out-of-range lines.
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

// SplitSeed removes the pair naming the seeded README line and reports whether it was found.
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

var tokSplit = regexp.MustCompile(`[\s'";|&<>()]+`)

// Role classifies one string value of a tool call's input.
type Role int

const (
	// Ignore marks text that names no path.
	Ignore Role = iota
	// Path marks a file or folder opened by the tool.
	Path
	// RelGlob marks a glob evaluated relative to the run folder.
	RelGlob
	// Command marks a shell command line scanned token by token.
	Command
)

// ToolCall is one tool call's name and string input values by key.
type ToolCall struct {
	Name   string
	Inputs map[string]string
}

// ToolRoles maps each runtime's allowed tools and input keys to their scanning role.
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

// ScanCall reports whether every string value of c stays inside runDirs according to runtime's role table.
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

// ScanTokens reports whether a shell command line stays inside runDirs.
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
