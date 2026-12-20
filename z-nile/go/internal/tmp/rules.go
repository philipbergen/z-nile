// Package tmp manages temporary trees under <checkout or home>/.cache/.tmp.
package tmp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// Rel is the repository- or home-relative temporary root.
	Rel = ".cache/.tmp"
	// OwnedDeadAge is how long an owned tree with a dead/reused owner PID must sit idle before sweep.
	OwnedDeadAge = time.Hour
	// UnownedAge is how long an unowned tree must sit idle before sweep.
	UnownedAge = 24 * time.Hour
	// DefaultJailTimeout is the default timeout for `zn tmp jail`.
	DefaultJailTimeout = 60 * time.Second
	// MaxJailTimeout is the maximum allowed timeout for `zn tmp jail`.
	MaxJailTimeout = 3600 * time.Second

	// SentinelContent matches fence.sh's .git sentinel so git stops inside non-repo temp trees.
	SentinelContent = "gitdir: /nonexistent/pickman-fence\n"
	// IsolatedAliasTarget is the missing path neutralized ancestor aliases point to.
	IsolatedAliasTarget = "./.isolated-no-such-folder"
	// OwnerFileName is the primary owner record written inside a tree.
	OwnerFileName = ".pickman-owner"
	// AltOwnerFileName is the alternative owner record filename (space-separated).
	AltOwnerFileName = ".zn-owner"
)

// Ancestor holds the path and raw text of an ancestor configuration file.
type Ancestor struct {
	Path string
	Text string
}

// Entry describes one direct child of a .cache/.tmp folder for IsStale.
type Entry struct {
	Name       string
	Link       bool
	Newest     time.Time
	Owner      string
	OwnerAlive bool
}

// Inherited holds caller environment values passed through into BuildJailPlan.
type Inherited struct {
	Ceilings string
	RealGit  string
	Common   string
}

// JailPlan describes the sandbox-exec invocation for a jailed clone run.
type JailPlan struct {
	Argv []string
	Cwd  string
	Env  []string
}

// Leftover describes one old tree discovered in the system temp folder.
type Leftover struct {
	Name      string
	Path      string
	Size      int64
	IdleHours float64
	IsRepo    bool
	InUse     string
	Removed   bool
}

var (
	plainNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	kindRe      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	leftoverRe  = regexp.MustCompile(`^(tmp|pickman-run|par|tracker-remap-base|check-build|globalTypes|pickman-guard)\.`)
	rokitKeyRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// IsPlainName reports whether name is a safe direct-child entry name (no leading dot, no separators).
func IsPlainName(name string) bool {
	return plainNameRe.MatchString(name)
}

// IsValidKind reports whether kind is a safe prefix for `tmp new <kind>`.
func IsValidKind(kind string) bool {
	return kindRe.MatchString(kind) && !strings.Contains(kind, "..")
}

// IsLeftoverName reports whether name matches one of the legacy system temp tree patterns.
func IsLeftoverName(name string) bool {
	return leftoverRe.MatchString(name)
}

// ParseOwner parses "<pid>\t<start>" (.pickman-owner) or "<pid> <start>" (.zn-owner).
func ParseOwner(text string) (pid int, start string, ok bool) {
	line := strings.TrimRight(text, "\r\n")
	if line == "" {
		return 0, "", false
	}
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	var pidStr string
	if tab := strings.IndexByte(line, '\t'); tab >= 0 {
		pidStr = line[:tab]
		start = strings.TrimSpace(line[tab+1:])
	} else if sp := strings.IndexByte(line, ' '); sp >= 0 {
		pidStr = line[:sp]
		start = strings.TrimSpace(line[sp+1:])
	} else {
		return 0, "", false
	}
	if pidStr == "" {
		return 0, "", false
	}
	for i := 0; i < len(pidStr); i++ {
		if pidStr[i] < '0' || pidStr[i] > '9' {
			return 0, "", false
		}
	}
	n, err := strconv.Atoi(pidStr)
	if err != nil || n <= 0 {
		return 0, "", false
	}
	return n, start, true
}

// IsStale decides whether a direct child entry may be swept.
func IsStale(e Entry, now time.Time, occupied bool) bool {
	if e.Link || !IsPlainName(e.Name) || occupied {
		return false
	}
	age := now.Sub(e.Newest)
	if e.Owner != "" {
		if e.OwnerAlive {
			return false
		}
		return age >= OwnedDeadAge
	}
	return age >= UnownedAge
}

// Neutralizer builds the strict JSON .luaurc that resets languageMode and points every ancestor alias
// (lowercased) to IsolatedAliasTarget. Refuses invalid JSON or any ancestor key other than languageMode/aliases.
func Neutralizer(ancestors []Ancestor) (string, error) {
	aliases := map[string]string{}
	for _, anc := range ancestors {
		dec := json.NewDecoder(bytes.NewReader([]byte(anc.Text)))
		dec.DisallowUnknownFields()
		var raw map[string]json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return "", fmt.Errorf("%s is not strict JSON: %w", anc.Path, err)
		}
		if raw == nil {
			return "", fmt.Errorf("%s is not a JSON object", anc.Path)
		}
		// Ensure no trailing tokens.
		var extra any
		if err := dec.Decode(&extra); err == nil {
			return "", fmt.Errorf("%s has trailing JSON data", anc.Path)
		}
		for key, val := range raw {
			switch key {
			case "languageMode":
				// Always reset to "nonstrict".
			case "aliases":
				var m map[string]string
				if err := json.Unmarshal(val, &m); err != nil {
					return "", fmt.Errorf("%s: invalid \"aliases\": %w", anc.Path, err)
				}
				for name := range m {
					aliases[strings.ToLower(name)] = IsolatedAliasTarget
				}
			default:
				return "", fmt.Errorf("%s sets %q, which isolation cannot reset", anc.Path, key)
			}
		}
	}

	type neutralDoc struct {
		LanguageMode string            `json:"languageMode"`
		Aliases      map[string]string `json:"aliases"`
	}
	doc := neutralDoc{
		LanguageMode: "nonstrict",
		Aliases:      aliases,
	}
	// MarshalIndent sorts map keys deterministically and emits `": "`.
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// RokitTools extracts tool names declared under [tools] in a rokit.toml file.
func RokitTools(text string) ([]string, error) {
	inTools := false
	seen := map[string]bool{}
	var tools []string
	lines := strings.Split(text, "\n")
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				return nil, fmt.Errorf("rokit.toml line %d: malformed header %q", i+1, line)
			}
			sec := strings.TrimSpace(line[1 : len(line)-1])
			inTools = sec == "tools"
			continue
		}
		if !inTools {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("rokit.toml line %d: cannot read %q", i+1, line)
		}
		key := strings.TrimSpace(line[:eq])
		key = strings.Trim(key, `"`)
		if !rokitKeyRe.MatchString(key) {
			return nil, fmt.Errorf("rokit.toml line %d: invalid tool key %q", i+1, key)
		}
		if !seen[key] {
			seen[key] = true
			tools = append(tools, key)
		}
	}
	sort.Strings(tools)
	return tools, nil
}

// RokitLeaks returns sorted tool names declared in ancestor rokit.toml files that own rokit.toml files lack.
func RokitLeaks(ancestors, own []Ancestor) ([]string, error) {
	ownSet := map[string]bool{}
	for _, o := range own {
		tools, err := RokitTools(o.Text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", o.Path, err)
		}
		for _, tool := range tools {
			ownSet[tool] = true
		}
	}
	leakSet := map[string]bool{}
	for _, a := range ancestors {
		tools, err := RokitTools(a.Text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.Path, err)
		}
		for _, tool := range tools {
			if !ownSet[tool] {
				leakSet[tool] = true
			}
		}
	}
	var leaks []string
	for tool := range leakSet {
		leaks = append(leaks, tool)
	}
	sort.Strings(leaks)
	return leaks, nil
}

// escapeSandboxRegex escapes regex metacharacters for sandbox-exec #"..." patterns.
func escapeSandboxRegex(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '.', '[', ']', '*', '^', '$', '(', ')', '+', '?', '{', '}', '|', '\\':
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// JailProfile emits the macOS sandbox-exec profile for `./zn tmp jail`:
// the spec jail's rule set applied to the clone's prepared .cache folders and its .jail-tmp TMPDIR.
func JailProfile(tree string, caches []string) string {
	jailTmp := filepath.Join(tree, ".jail-tmp")
	var b strings.Builder
	b.WriteString("(version 1)")
	b.WriteString("(allow default)")
	b.WriteString("(deny network-outbound (remote ip))")
	b.WriteString(`(allow network-outbound (remote ip "localhost:*"))`)
	b.WriteString(`(deny file-write* (subpath "/"))`)
	b.WriteString(`(allow file-write* (subpath "/dev"))`)

	seen := map[string]bool{}
	addUnique := func(list *[]string, p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			*list = append(*list, p)
		}
	}

	var tmpDirs []string
	addUnique(&tmpDirs, jailTmp)
	if r, err := filepath.EvalSymlinks(jailTmp); err == nil {
		addUnique(&tmpDirs, r)
	}
	for _, d := range tmpDirs {
		fmt.Fprintf(&b, `(allow file-write* (subpath "%s"))`, d)
	}

	var cacheDirs []string
	for _, c := range caches {
		addUnique(&cacheDirs, c)
		if r, err := filepath.EvalSymlinks(c); err == nil {
			addUnique(&cacheDirs, r)
		}
	}
	for _, c := range cacheDirs {
		fmt.Fprintf(&b, `(allow file-write* (subpath "%s"))`, c)
	}
	for _, c := range cacheDirs {
		fmt.Fprintf(&b, `(deny file-write* (literal "%s"))`, c)
		fmt.Fprintf(&b, `(deny file-write-create (require-all (vnode-type SYMLINK) (regex #"^%s/[^/]+$")))`, escapeSandboxRegex(c))
	}
	b.WriteString("(deny signal (with no-log))")
	b.WriteString("(allow signal (target same-sandbox))")
	return b.String()
}

// SplitDirectChild checks whether tree is a direct child of a .../.cache/.tmp folder.
// Returns (tmpRoot, name, ok).
func SplitDirectChild(tree string) (string, string, bool) {
	if tree == "" {
		return "", "", false
	}
	clean := filepath.Clean(tree)
	parent := filepath.Dir(clean)
	name := filepath.Base(clean)
	if !IsPlainName(name) {
		return "", "", false
	}
	if filepath.Base(parent) != ".tmp" || filepath.Base(filepath.Dir(parent)) != ".cache" {
		return "", "", false
	}
	return parent, name, true
}

// dedupStrings returns unique non-empty strings preserving order.
func dedupStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// errorsIsNoSuch checks for a definitive missing process error.
func errorsIsNoSuch(err error, target error) bool {
	return errors.Is(err, target)
}
