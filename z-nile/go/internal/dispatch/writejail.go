package dispatch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ViolationsFile is the JSONL file name inside ZN_DISPATCH_DIR recording forbidden main-checkout writes.
const ViolationsFile = "violations.jsonl"

const (
	cacheDirName = ".cache"
	worktreeDir  = ".worktree"
)

var protectedGitLiterals = []string{
	".git/config",
	".git/config.lock",
	".git/HEAD",
	".git/HEAD.lock",
	".git/index",
	".git/index.lock",
	".git/refs/heads/main",
	".git/refs/heads/main.lock",
}

// WriteJailPaths specifies the directories a dispatched step's macOS write-jail profile confines or permits.
type WriteJailPaths struct {
	Main       string
	Worktree   string
	OwnGitDir  string
	StageDir   string
	HomeCaches []string
}

// Violation records one forbidden main-checkout write attempt attributed to a dispatched step.
type Violation struct {
	When   string `json:"when"`
	Source string `json:"source"`
	Action string `json:"action"`
	Path   string `json:"path"`
	Detail string `json:"detail"`
}

func sbplQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

func expandUnique(raw string, expand func(string) []string) []string {
	if raw == "" {
		return nil
	}
	var cands []string
	if expand != nil {
		cands = expand(raw)
	}
	if len(cands) == 0 {
		cands = []string{raw}
	}
	seen := make(map[string]bool, len(cands))
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		if c == "" {
			continue
		}
		clean := filepath.Clean(c)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}

func isStrictChild(parent, child string) bool {
	if parent == "" || child == "" {
		return false
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isSameOrChild(parent, child string) bool {
	if parent == "" || child == "" {
		return false
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func isStrictChildOfAny(parents []string, child string) bool {
	for _, p := range parents {
		if isStrictChild(p, child) {
			return true
		}
	}
	return false
}

// HomeCacheDir returns the project-home cache directory path inside main for home.
func HomeCacheDir(main, home string) string {
	if main == "" || home == "" || home == "." {
		return ""
	}
	return filepath.Join(main, filepath.FromSlash(home), cacheDirName)
}

// BuildWriteJailProfile returns a macOS SBPL profile denying writes under Main except allowed cache, git, stage, and own worktree paths.
func BuildWriteJailProfile(p WriteJailPaths, expand func(string) []string) string {
	mains := expandUnique(p.Main, expand)
	if len(mains) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("(version 1)\n(allow default)\n")

	wtParents := make([]string, 0, len(mains))
	gitWorktreesParents := make([]string, 0, len(mains))
	for _, m := range mains {
		if m == string(filepath.Separator) {
			continue
		}
		fmt.Fprintf(&b, "(deny file-write* (subpath %s))\n", sbplQuote(m))
		fmt.Fprintf(&b, "(allow file-write* (subpath %s))\n", sbplQuote(filepath.Join(m, cacheDirName)))
		fmt.Fprintf(&b, "(allow file-write* (subpath %s))\n", sbplQuote(filepath.Join(m, ".git")))
		for _, rel := range protectedGitLiterals {
			fmt.Fprintf(&b, "(deny file-write* (literal %s))\n", sbplQuote(filepath.Join(m, filepath.FromSlash(rel))))
		}
		fmt.Fprintf(&b, "(deny file-write* (subpath %s))\n", sbplQuote(filepath.Join(m, ".git", "worktrees")))
		fmt.Fprintf(&b, "(deny file-write* (subpath %s))\n", sbplQuote(filepath.Join(m, ".git", "hooks")))
		wtParents = append(wtParents, filepath.Join(m, worktreeDir))
		gitWorktreesParents = append(gitWorktreesParents, filepath.Join(m, ".git", "worktrees"))
	}

	seenAllow := make(map[string]bool)
	emitAllow := func(path string) {
		if path == "" || seenAllow[path] {
			return
		}
		seenAllow[path] = true
		fmt.Fprintf(&b, "(allow file-write* (subpath %s))\n", sbplQuote(path))
	}

	for _, hc := range p.HomeCaches {
		exps := expandUnique(hc, expand)
		if len(exps) == 0 {
			continue
		}
		allOK := true
		for _, e := range exps {
			if filepath.Base(e) != cacheDirName || !isStrictChildOfAny(mains, e) {
				allOK = false
				break
			}
		}
		if allOK {
			for _, e := range exps {
				emitAllow(e)
			}
		}
	}

	if exps := expandUnique(p.OwnGitDir, expand); len(exps) > 0 {
		allOK := true
		for _, e := range exps {
			if !isStrictChildOfAny(gitWorktreesParents, e) {
				allOK = false
				break
			}
		}
		if allOK {
			for _, e := range exps {
				emitAllow(e)
			}
		}
	}

	for _, s := range expandUnique(p.StageDir, expand) {
		emitAllow(s)
	}

	if exps := expandUnique(p.Worktree, expand); len(exps) > 0 {
		allOK := true
		for _, e := range exps {
			if !isStrictChildOfAny(wtParents, e) {
				allOK = false
				break
			}
		}
		if allOK {
			for _, e := range exps {
				emitAllow(e)
			}
		}
	}

	return b.String()
}

// ParseViolations decodes JSONL violation records, skipping blank lines and failing closed on malformed lines.
func ParseViolations(text string) ([]Violation, error) {
	var out []Violation
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, "{") {
			return nil, fmt.Errorf("line %d: expected JSON object", i+1)
		}
		var v Violation
		if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// FormatViolations formats violation records into a concise summary naming source, action, and path.
func FormatViolations(vs []Violation) string {
	parts := make([]string, 0, len(vs))
	for _, v := range vs {
		s := strings.TrimSpace(v.Source + " " + v.Action + " " + v.Path)
		if v.Detail != "" {
			s += " (" + v.Detail + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

// AppendViolation appends one JSONL violation record to dispatchDir/violations.jsonl (no-op when dispatchDir is empty).
func AppendViolation(dispatchDir string, v Violation) error {
	if dispatchDir == "" {
		return nil
	}
	if v.When == "" {
		v.When = time.Now().UTC().Format(time.RFC3339Nano)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dispatchDir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dispatchDir, ViolationsFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(raw, '\n'))
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// DispatchMainFromEnv returns the main checkout root derived from ZN_STAGE_ROOT or ZN_DISPATCH_HOME.
func DispatchMainFromEnv(lookup func(string) string) string {
	if lookup == nil {
		return ""
	}
	if root := lookup("ZN_STAGE_ROOT"); root != "" {
		return filepath.Clean(root)
	}
	if home := lookup("ZN_DISPATCH_HOME"); home != "" {
		clean := filepath.Clean(home)
		suffix := string(filepath.Separator) + cacheDirName + string(filepath.Separator) + "dispatch"
		if strings.HasSuffix(clean, suffix) {
			return filepath.Dir(filepath.Dir(clean))
		}
	}
	return ""
}

// WorktreeRootFor returns the <mainCanon>/.worktree/<name> root of the first candidate strictly inside mainCanon/.worktree/.
func WorktreeRootFor(mainCanon string, canon func(string) string, candidates ...string) string {
	if mainCanon == "" {
		return ""
	}
	wtPrefix := filepath.Join(mainCanon, worktreeDir) + string(filepath.Separator)
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		c := filepath.Clean(cand)
		if canon != nil {
			c = canon(c)
		}
		if rest, ok := strings.CutPrefix(c, wtPrefix); ok && rest != "" {
			seg, _, _ := strings.Cut(rest, string(filepath.Separator))
			if seg != "" && seg != "." && seg != ".." {
				return filepath.Join(mainCanon, worktreeDir, seg)
			}
		}
	}
	return ""
}

// IsForbiddenMainPath reports whether target lies inside main outside permitted cache, stage, own-worktree, and unprotected .git paths.
func IsForbiddenMainPath(main, worktree, stageDir string, homeCaches []string, target string) bool {
	if main == "" || target == "" {
		return false
	}
	m := filepath.Clean(main)
	t := filepath.Clean(target)
	if !isSameOrChild(m, t) {
		return false
	}
	gitDir := filepath.Join(m, ".git")
	if isSameOrChild(gitDir, t) {
		rel, err := filepath.Rel(gitDir, t)
		if err != nil {
			return true
		}
		slash := filepath.ToSlash(rel)
		switch slash {
		case "config", "config.lock", "HEAD", "HEAD.lock", "index", "index.lock",
			"refs/heads/main", "refs/heads/main.lock", "hooks", "worktrees":
			return true
		}
		if strings.HasPrefix(slash, "hooks/") || strings.HasPrefix(slash, "worktrees/") {
			return true
		}
		return false
	}
	if isSameOrChild(filepath.Join(m, cacheDirName), t) {
		return false
	}
	for _, hc := range homeCaches {
		if hc == "" {
			continue
		}
		hcClean := filepath.Clean(hc)
		if isStrictChild(m, hcClean) && filepath.Base(hcClean) == cacheDirName && isSameOrChild(hcClean, t) {
			return false
		}
	}
	if stageDir != "" && isSameOrChild(filepath.Clean(stageDir), t) {
		return false
	}
	if worktree != "" {
		wtClean := filepath.Clean(worktree)
		if isStrictChild(filepath.Join(m, worktreeDir), wtClean) && isSameOrChild(wtClean, t) {
			return false
		}
	}
	return true
}

// DispatchGitBuiltins lists the git built-in subcommands inspected by IsMutatingGitInvocation.
var DispatchGitBuiltins = map[string]bool{
	"checkout":       true,
	"restore":        true,
	"reset":          true,
	"clean":          true,
	"rm":             true,
	"mv":             true,
	"apply":          true,
	"switch":         true,
	"merge":          true,
	"rebase":         true,
	"cherry-pick":    true,
	"revert":         true,
	"commit":         true,
	"add":            true,
	"stage":          true,
	"am":             true,
	"update-index":   true,
	"read-tree":      true,
	"checkout-index": true,
	"pull":           true,
	"stash":          true,
	"remote":         true,
	"config":         true,
}

func firstNonFlag(args []string) string {
	for _, a := range args {
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

// IsMutatingGitInvocation reports whether command and rest mutate repository state or working-tree files.
func IsMutatingGitInvocation(command string, rest []string) bool {
	switch command {
	case "checkout", "restore", "reset", "clean", "rm", "mv", "apply", "switch",
		"merge", "rebase", "cherry-pick", "revert", "commit", "add", "stage",
		"am", "update-index", "read-tree", "checkout-index", "pull":
		return true
	case "stash":
		return len(rest) == 0 || (rest[0] != "list" && rest[0] != "show")
	case "remote":
		switch firstNonFlag(rest) {
		case "add", "remove", "rm", "rename", "set-url", "set-head", "set-branches", "prune":
			return true
		}
		return false
	case "config":
		return isMutatingGitConfig(rest)
	}
	return false
}

type cfgMode int

const (
	cfgModeImplicit cfgMode = iota
	cfgModeSubList
	cfgModeSubGet
	cfgModeList
	cfgModeGet
	cfgModeHelp
)

func isGitConfigMutatingSubcmd(s string) bool {
	switch s {
	case "set", "unset", "rename-section", "remove-section", "edit":
		return true
	}
	return false
}

func isMutatingGitConfig(rest []string) bool {
	if len(rest) == 0 {
		return true
	}
	mode := cfgModeImplicit
	i := 0
	switch rest[0] {
	case "set", "unset", "rename-section", "remove-section", "edit":
		return true
	case "list":
		mode = cfgModeSubList
		i = 1
	case "get":
		mode = cfgModeSubGet
		i = 1
	}

	positionals := 0
	firstPositional := ""
	endOfOpts := false
	for ; i < len(rest); i++ {
		a := rest[i]
		if endOfOpts {
			if positionals == 0 {
				firstPositional = a
			}
			positionals++
			continue
		}
		if a == "--" {
			endOfOpts = true
			continue
		}
		if strings.HasPrefix(a, "--comment=") {
			return true
		}
		switch a {
		case "--unset", "--unset-all", "--add", "--replace-all", "--append", "--comment",
			"--rename-section", "--remove-section", "-e", "--edit":
			return true
		case "--list", "-l":
			if mode != cfgModeImplicit {
				return true
			}
			mode = cfgModeList
		case "--get", "--get-all", "--get-regexp", "--get-urlmatch", "--get-color", "--get-colorbool":
			if mode != cfgModeImplicit {
				return true
			}
			mode = cfgModeGet
		case "-h", "--help":
			if mode != cfgModeImplicit {
				return true
			}
			mode = cfgModeHelp
		case "--local", "--global", "--system", "--worktree",
			"--bool", "--int", "--bool-or-int", "--path", "--expiry-date", "--no-type",
			"-z", "--null", "--name-only", "--show-names", "--no-show-names",
			"--show-origin", "--show-scope", "--includes", "--no-includes",
			"--all", "--regexp", "--fixed-value":
			// Non-mutating boolean flag.
		case "--file", "-f", "--blob", "--type", "--url":
			if i+1 >= len(rest) || rest[i+1] == "" {
				return true
			}
			i++
		case "--default", "--value":
			if i+1 >= len(rest) {
				return true
			}
			i++
		default:
			if strings.HasPrefix(a, "--file=") || strings.HasPrefix(a, "--blob=") ||
				strings.HasPrefix(a, "--type=") || strings.HasPrefix(a, "--url=") {
				_, val, _ := strings.Cut(a, "=")
				if val == "" {
					return true
				}
				continue
			}
			if strings.HasPrefix(a, "-f") && len(a) > 2 {
				continue
			}
			if strings.HasPrefix(a, "--default=") || strings.HasPrefix(a, "--value=") {
				continue
			}
			if strings.HasPrefix(a, "-") && a != "-" {
				return true
			}
			if positionals == 0 {
				firstPositional = a
			}
			positionals++
		}
	}

	switch mode {
	case cfgModeSubList, cfgModeList, cfgModeHelp:
		return positionals != 0
	case cfgModeSubGet:
		return positionals != 1
	case cfgModeGet:
		return positionals != 1 && positionals != 2
	default:
		return positionals != 1 || isGitConfigMutatingSubcmd(firstPositional)
	}
}
