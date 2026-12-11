// Package skills implements the native Go handler for `./zn skills [--check]` and shared skill-folder helpers.
package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/fsx"
	"znile/internal/projects"
)

// Skill layout path constants matching z-nile/engine/skills.luau.
const (
	LinksDir       = ".claude/skills"
	AgentsDir      = ".agents"
	AgentsManifest = ".agents/skills.json"
	ZNileProject   = "z-nile"
)

// MovedSkills maps c0436 alias skill names to their canonical stage skill names.
var MovedSkills = map[string]string{
	"z-ticket": "z-idea",
	"z-run":    "z-code",
}

// RenamedSkills maps c0115 legacy skill folder names to the skill names they were renamed to.
var RenamedSkills = map[string]string{
	"make" + "-issue":   "z-ticket",
	"ticket" + "-prep":  "z-design",
	"ready" + "-raft":   "z-ready",
	"launch" + "-raft":  "z-run",
	"execute" + "-raft": "zz-execute",
	"stop" + "-raft":    "z-stop",
	"review":            "zz-review",
	"tracker":           "zz-rules",
	"metrics":           "zz-stats",
	"testing":           "zz-test",
	"architecture":      "zz-arch",
}

// Folder describes one project's skills folder path.
type Folder struct {
	Project string
	Path    string
}

// Entry describes one skill directory discovered under a skills folder.
type Entry struct {
	Name    string
	Text    string
	HasText bool
}

// Found groups the discovered skill entries for one Folder.
type Found struct {
	Folder  Folder
	Entries []Entry
}

// Skill describes one validated skill directory.
type Skill struct {
	Name    string
	Project string
	Dir     string
	Extends string
}

// LinkEntry represents an existing entry under .claude/skills (either a symlink target or a non-link).
type LinkEntry struct {
	IsLink bool
	Target string
}

var (
	plainBadStart = map[byte]bool{
		'`': true, '@': true, '[': true, '{': true, '*': true, '&': true, '!': true,
		'|': true, '>': true, '%': true, '#': true, ',': true, ']': true, '}': true,
	}
	skillFrontKeyRe = regexp.MustCompile(`^([A-Za-z0-9_-]+):[ \t]*(.*?)[ \t]*$`)
	blockScalarRe   = regexp.MustCompile(`^[|>][+-]?$`)
	trackedLineRe   = regexp.MustCompile(`^(\d+) [0-9a-fA-F]+ \d+\t(.+)$`)
)

// Folders returns every project's skills folder in registry order, with z-nile/skills first.
func Folders(reg projects.Registry) []Folder {
	out := []Folder{{Project: ZNileProject, Path: ZNileProject + "/skills"}}
	for _, p := range reg.Projects {
		if p.Name == ZNileProject {
			continue
		}
		path := "skills"
		if p.Home != "." {
			folder, ok := projects.FolderOf(p.Root)
			if !ok || folder == "" {
				folder = p.Name
			}
			path = folder + "/skills"
		}
		out = append(out, Folder{Project: p.Name, Path: path})
	}
	return out
}

// MovedID rewrites a moved skill prefix in `<skill>/<slug>` to its canonical skill name.
func MovedID(id string) string {
	slash := strings.IndexByte(id, '/')
	if slash <= 0 || slash == len(id)-1 {
		return id
	}
	old := id[:slash]
	slug := id[slash+1:]
	if next, ok := MovedSkills[old]; ok {
		return next + "/" + slug
	}
	return id
}

func trimSpaces(s string) string {
	return strings.Trim(s, " \t")
}

func parseYAMLScalar(key, rawVal string) (string, string) {
	if rawVal == "" {
		return "", ""
	}
	first := rawVal[0]
	if first == '\'' {
		if len(rawVal) < 2 || rawVal[len(rawVal)-1] != '\'' {
			return "", fmt.Sprintf("unclosed single-quoted YAML value for %s", key)
		}
		inner := rawVal[1 : len(rawVal)-1]
		stripped := strings.ReplaceAll(inner, "''", "")
		if strings.ContainsRune(stripped, '\'') {
			return "", fmt.Sprintf("unescaped single quote in YAML value for %s", key)
		}
		return strings.ReplaceAll(inner, "''", "'"), ""
	}
	if first == '"' {
		if len(rawVal) < 2 || rawVal[len(rawVal)-1] != '"' {
			return "", fmt.Sprintf("unclosed double-quoted YAML value for %s", key)
		}
		inner := rawVal[1 : len(rawVal)-1]
		trailing := 0
		for i := len(inner) - 1; i >= 0 && inner[i] == '\\'; i-- {
			trailing++
		}
		if trailing%2 == 1 {
			return "", fmt.Sprintf("unclosed double-quoted YAML value for %s", key)
		}
		escaped := false
		for i := 0; i < len(inner); i++ {
			ch := inner[i]
			if ch == '\\' {
				escaped = !escaped
			} else if ch == '"' {
				if !escaped {
					return "", fmt.Sprintf("unescaped double quote in YAML value for %s", key)
				}
				escaped = false
			} else {
				escaped = false
			}
		}
		var b strings.Builder
		for i := 0; i < len(inner); i++ {
			if inner[i] == '\\' && i+1 < len(inner) && (inner[i+1] == '"' || inner[i+1] == '\\') {
				b.WriteByte(inner[i+1])
				i++
			} else {
				b.WriteByte(inner[i])
			}
		}
		return b.String(), ""
	}
	if plainBadStart[first] {
		return "", fmt.Sprintf("unquoted YAML value for %s starts with reserved indicator '%c' (quote the value)", key, first)
	}
	if (first == '-' || first == '?' || first == ':') && (len(rawVal) == 1 || rawVal[1] == ' ' || rawVal[1] == '\t') {
		return "", fmt.Sprintf("unquoted YAML value for %s starts with indicator '%c' (quote the value)", key, first)
	}
	return rawVal, ""
}

func extractSkillFrontmatter(text string) (string, bool) {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", false
	}
	rest := norm[len("---\n"):]
	// Match Luau's `^---\n(.-)\n---\n` or `^---\n(.-)\n---$`.
	search := rest
	offset := 0
	for {
		idx := strings.Index(search, "\n---")
		if idx < 0 {
			return "", false
		}
		after := idx + len("\n---")
		if after == len(search) || search[after] == '\n' {
			return rest[:offset+idx], true
		}
		offset += idx + 1
		search = rest[offset:]
	}
}

func parseFrontmatter(text string) (map[string]string, string) {
	front, ok := extractSkillFrontmatter(text)
	if !ok {
		return nil, "missing or unclosed YAML frontmatter"
	}
	values := make(map[string]string)
	seen := make(map[string]bool)
	allowIndented := false
	for _, line := range strings.Split(front, "\n") {
		stripped := trimSpaces(line)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') {
			if !allowIndented {
				return nil, fmt.Sprintf("unexpected indented YAML frontmatter line: %s", stripped)
			}
			continue
		}
		m := skillFrontKeyRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Sprintf("invalid YAML frontmatter line: %s", stripped)
		}
		key, rawVal := m[1], m[2]
		if seen[key] {
			return nil, fmt.Sprintf("duplicate YAML frontmatter key %s", key)
		}
		seen[key] = true
		if rawVal == "" || blockScalarRe.MatchString(rawVal) {
			allowIndented = true
		} else {
			allowIndented = false
			parsed, errMsg := parseYAMLScalar(key, rawVal)
			if errMsg != "" {
				return nil, errMsg
			}
			values[key] = parsed
		}
	}
	return values, ""
}

// Plan validates every discovered skill entry and returns the valid skills sorted by name alongside any problems.
func Plan(found []Found) ([]Skill, []string) {
	out := make([]Skill, 0)
	problems := make([]string, 0)
	where := make(map[string]string)
	for _, f := range found {
		for _, e := range f.Entries {
			dir := f.Folder.Path + "/" + e.Name
			if !e.HasText {
				problems = append(problems, dir+": no SKILL.md")
				continue
			}
			fields, fmErr := parseFrontmatter(e.Text)
			if fmErr != "" {
				problems = append(problems, dir+"/SKILL.md: "+fmErr)
				continue
			}
			front := fields["name"]
			if front != e.Name {
				got := front
				if got == "" {
					got = "missing"
				}
				problems = append(problems, fmt.Sprintf("%s/SKILL.md: its name: is %s, not its folder's name %s", dir, got, e.Name))
				continue
			}
			zn := strings.HasPrefix(e.Name, "z-") || strings.HasPrefix(e.Name, "zz-")
			if f.Folder.Project == ZNileProject && !zn {
				problems = append(problems, fmt.Sprintf("%s: a z-nile skill is named z-… (the pipeline) or zz-… (inside a step)", dir))
				continue
			} else if f.Folder.Project != ZNileProject && zn {
				problems = append(problems, fmt.Sprintf("%s: the z- and zz- prefixes are z-nile's; a %s skill is named %s-…", dir, f.Folder.Project, f.Folder.Project))
				continue
			} else if f.Folder.Project != ZNileProject && !strings.HasPrefix(e.Name, f.Folder.Project+"-") {
				problems = append(problems, fmt.Sprintf("%s: a %s skill is named %s-…", dir, f.Folder.Project, f.Folder.Project))
				continue
			}
			if prev, exists := where[e.Name]; exists {
				problems = append(problems, fmt.Sprintf("skill %s is in two folders: %s and %s", e.Name, prev, dir))
				continue
			}
			where[e.Name] = dir
			out = append(out, Skill{
				Name:    e.Name,
				Project: f.Folder.Project,
				Dir:     dir,
				Extends: fields["extends"],
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	extOf := make(map[string]string)
	for _, sk := range out {
		if sk.Extends != "" {
			extOf[sk.Name] = sk.Extends
		}
	}
	kept := make([]Skill, 0, len(out))
	for _, sk := range out {
		base := sk.Extends
		why := ""
		if base != "" {
			if sk.Project == ZNileProject {
				why = "a z-nile skill extends nothing"
			} else if base == sk.Name || where[base] == "" {
				why = fmt.Sprintf("extends %s, which is no other skill", base)
			} else if extOf[base] != "" {
				why = fmt.Sprintf("extends %s, which itself extends %s: one level only", base, extOf[base])
			}
		}
		if why != "" {
			problems = append(problems, sk.Dir+"/SKILL.md: "+why)
		} else {
			kept = append(kept, sk)
		}
	}
	return kept, problems
}

// Target returns the relative symlink target under .claude/skills for skill s.
func Target(s Skill) string {
	return "../../" + s.Dir
}

// Diff compares the planned skills list against the existing entries in .claude/skills.
func Diff(list []Skill, present map[string]LinkEntry) []string {
	problems := make([]string, 0)
	want := make(map[string]string, len(list))
	namesSet := make(map[string]bool)
	for _, s := range list {
		want[s.Name] = Target(s)
		namesSet[s.Name] = true
	}
	for name := range present {
		namesSet[name] = true
	}
	names := guardutil.SortedKeys(namesSet)
	for _, name := range names {
		path := LinksDir + "/" + name
		have, hasEntry := present[name]
		target, hasTarget := want[name]
		if hasEntry && !have.IsLink {
			if hasTarget {
				problems = append(problems, fmt.Sprintf("%s: not a link (it must be a link to %s)", path, target))
			} else {
				problems = append(problems, fmt.Sprintf("%s: not a link, and no skill folder has that name (move what it holds, then remove it)", path))
			}
		} else if !hasTarget {
			problems = append(problems, fmt.Sprintf("%s: no skill folder of that name (remove it)", path))
		} else if !hasEntry {
			problems = append(problems, fmt.Sprintf("%s: missing (a link to %s)", path, target))
		} else if have.Target != target {
			problems = append(problems, fmt.Sprintf("%s: links to %s, not %s", path, have.Target, target))
		}
	}
	return problems
}

// ReadlinkPath returns (target, true) when path is a symlink, or ("", false) otherwise.
func ReadlinkPath(path string) (string, bool) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", false
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", false
	}
	return target, true
}

// AgentsManifestText formats the canonical .agents/skills.json JSON manifest for folders.
func AgentsManifestText(folders []Folder) string {
	if len(folders) == 0 {
		return "{\n  \"entries\": []\n}\n"
	}
	lines := make([]string, 0, len(folders)+4)
	lines = append(lines, "{", "  \"entries\": [")
	for i, folder := range folders {
		comma := ""
		if i < len(folders)-1 {
			comma = ","
		}
		enc, _ := json.Marshal(folder.Path)
		lines = append(lines, fmt.Sprintf("    { \"path\": %s }%s", string(enc), comma))
	}
	lines = append(lines, "  ]", "}")
	return strings.Join(lines, "\n") + "\n"
}

// DiffAgentsManifest validates actual .agents/skills.json text against the expected folders.
func DiffAgentsManifest(folders []Folder, actual string, exists bool) []string {
	if !exists {
		return []string{AgentsManifest + ": missing"}
	}
	var decoded any
	if err := json.Unmarshal([]byte(actual), &decoded); err != nil {
		return []string{AgentsManifest + ": invalid JSON"}
	}
	tbl, ok := decoded.(map[string]any)
	if !ok {
		return []string{AgentsManifest + ": invalid JSON"}
	}
	problems := make([]string, 0)
	extraKeys := make([]string, 0)
	for k := range tbl {
		if k != "entries" {
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		problems = append(problems, fmt.Sprintf("%s: unexpected key %s", AgentsManifest, k))
	}
	entriesRaw, hasEntries := tbl["entries"]
	entries, okArr := entriesRaw.([]any)
	if !hasEntries || !okArr {
		problems = append(problems, AgentsManifest+": missing or invalid entries array")
		return problems
	}
	seen := make(map[string]bool)
	gotPaths := make([]string, 0, len(entries))
	hadEntryError := false
	for i, raw := range entries {
		entry, okObj := raw.(map[string]any)
		var p string
		if okObj {
			p, _ = entry["path"].(string)
		}
		if !okObj || p == "" {
			problems = append(problems, fmt.Sprintf("%s: entries[%d] must be an object with a string path", AgentsManifest, i+1))
			hadEntryError = true
			continue
		}
		if seen[p] {
			problems = append(problems, fmt.Sprintf("%s: duplicate entry %s", AgentsManifest, p))
			hadEntryError = true
		} else {
			seen[p] = true
			gotPaths = append(gotPaths, p)
		}
	}
	wantSet := make(map[string]bool, len(folders))
	wantPaths := make([]string, 0, len(folders))
	for _, f := range folders {
		wantSet[f.Path] = true
		wantPaths = append(wantPaths, f.Path)
	}
	hadSetMismatch := false
	for _, p := range wantPaths {
		if !seen[p] {
			problems = append(problems, fmt.Sprintf("%s: missing entry %s", AgentsManifest, p))
			hadSetMismatch = true
		}
	}
	for _, p := range gotPaths {
		if !wantSet[p] {
			problems = append(problems, fmt.Sprintf("%s: unexpected entry %s", AgentsManifest, p))
			hadSetMismatch = true
		}
	}
	if !hadEntryError && !hadSetMismatch && len(gotPaths) == len(wantPaths) {
		for i := range wantPaths {
			if gotPaths[i] != wantPaths[i] {
				problems = append(problems, fmt.Sprintf("%s: entries out of order (expected %s)", AgentsManifest, strings.Join(wantPaths, ", ")))
				break
			}
		}
	}
	return problems
}

// LinkedParents reports any symlinked .claude, .claude/skills, .agents, or .agents/skills.json paths under root.
func LinkedParents(root string) []string {
	rels := []string{".claude", LinksDir, AgentsDir, AgentsManifest}
	out := make([]string, 0)
	for _, rel := range rels {
		target, ok := ReadlinkPath(filepath.Join(root, filepath.FromSlash(rel)))
		if ok {
			if rel == AgentsManifest {
				out = append(out, fmt.Sprintf("%s: a link (to %s), not a file of this repository; make it a real file", rel, target))
			} else {
				out = append(out, fmt.Sprintf("%s: a link (to %s), not a folder of this repository; make it a real folder", rel, target))
			}
		}
	}
	return out
}

// Load reads every skills folder declared by root's registry and the existing entries in .claude/skills.
func Load(root string) ([]Found, map[string]LinkEntry, error) {
	reg, err := projects.Load(root)
	if err != nil {
		return nil, nil, fmt.Errorf("skills: %s", err.Error())
	}
	found := make([]Found, 0)
	for _, folder := range Folders(reg) {
		base := filepath.Join(root, filepath.FromSlash(folder.Path))
		entries := make([]Entry, 0)
		if guardutil.IsDir(base) {
			dirEntries, rerr := os.ReadDir(base)
			if rerr == nil {
				names := make([]string, 0, len(dirEntries))
				for _, e := range dirEntries {
					names = append(names, e.Name())
				}
				sort.Strings(names)
				for _, name := range names {
					if strings.HasPrefix(name, ".") {
						continue
					}
					sub := filepath.Join(base, name)
					if !guardutil.IsDir(sub) {
						continue
					}
					file := filepath.Join(sub, "SKILL.md")
					if guardutil.IsFile(file) {
						raw, ferr := os.ReadFile(file)
						if ferr == nil {
							entries = append(entries, Entry{Name: name, Text: string(raw), HasText: true})
							continue
						}
					}
					entries = append(entries, Entry{Name: name, HasText: false})
				}
			}
		}
		found = append(found, Found{Folder: folder, Entries: entries})
	}
	present := make(map[string]LinkEntry)
	linksAbs := filepath.Join(root, filepath.FromSlash(LinksDir))
	if guardutil.IsDir(linksAbs) {
		if dirEntries, err := os.ReadDir(linksAbs); err == nil {
			for _, e := range dirEntries {
				name := e.Name()
				target, isLink := ReadlinkPath(filepath.Join(linksAbs, name))
				present[name] = LinkEntry{IsLink: isLink, Target: target}
			}
		}
	}
	return found, present, nil
}

// ReadAgentsManifest reads .agents/skills.json under root, refusing if it is a directory.
func ReadAgentsManifest(root string) (text string, exists bool, errMsg string) {
	p := filepath.Join(root, filepath.FromSlash(AgentsManifest))
	if guardutil.IsDir(p) {
		return "", false, AgentsManifest + ": is a directory, not a file"
	}
	if guardutil.IsFile(p) {
		raw, err := os.ReadFile(p)
		if err != nil {
			return "", false, err.Error()
		}
		return string(raw), true, ""
	}
	return "", false, ""
}

// TrackedNonLinks checks git's index for invalid modes under .claude/skills or .agents/skills.json.
func TrackedNonLinks(ctx context.Context, root string, env []string) []string {
	stdout, _, code, err := cli.GitRun(ctx, root, env, "ls-files", "-s", "--", ".claude", LinksDir, AgentsDir, AgentsManifest)
	out := make([]string, 0)
	if err != nil || code != 0 {
		return out
	}
	for _, line := range strings.Split(stdout, "\n") {
		if line == "" {
			continue
		}
		m := trackedLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		mode, p := m[1], m[2]
		if p == ".claude" || p == LinksDir || p == AgentsDir {
			out = append(out, fmt.Sprintf("%s: tracked itself (mode %s); it must be a real folder", p, mode))
		} else if p == AgentsManifest {
			if mode == "120000" {
				out = append(out, fmt.Sprintf("%s: tracked as a link (mode %s), not a regular file", p, mode))
			} else if mode != "100644" && mode != "100755" {
				out = append(out, fmt.Sprintf("%s: tracked with mode %s, not a regular file", p, mode))
			}
		} else if strings.HasPrefix(p, LinksDir+"/") {
			rest := strings.TrimPrefix(p, LinksDir+"/")
			if mode != "120000" {
				out = append(out, fmt.Sprintf("%s: tracked as a file (mode %s), not a link", p, mode))
			} else if strings.Contains(rest, "/") {
				out = append(out, fmt.Sprintf("%s: a link inside a skill's entry; only one link per skill, at %s/<name>", p, LinksDir))
			}
		}
	}
	return out
}

// CheckRoot validates all skill folders, .claude/skills symlinks, .agents/skills.json, and git index modes under root.
func CheckRoot(ctx context.Context, root string, env []string) (int, []string, []string, error) {
	found, present, err := Load(root)
	if err != nil {
		return 0, nil, nil, err
	}
	list, planProblems := Plan(found)
	folders := make([]Folder, 0, len(found))
	for _, f := range found {
		folders = append(folders, f.Folder)
	}
	parents := LinkedParents(root)
	parityProblems := append([]string(nil), parents...)
	if len(parents) == 0 {
		parityProblems = append(parityProblems, Diff(list, present)...)
		actual, exists, readErr := ReadAgentsManifest(root)
		if readErr != "" {
			parityProblems = append(parityProblems, readErr)
		} else {
			parityProblems = append(parityProblems, DiffAgentsManifest(folders, actual, exists)...)
		}
	}
	parityProblems = append(parityProblems, TrackedNonLinks(ctx, root, env)...)
	return len(list), planProblems, parityProblems, nil
}

// Apply updates .claude/skills symlinks in root to match list without executing external shell tools.
func Apply(root string, list []Skill, present map[string]LinkEntry) ([]string, []string, error) {
	linksAbs := filepath.Join(root, filepath.FromSlash(LinksDir))
	refused := LinkedParents(root)
	if len(refused) > 0 {
		return nil, refused, nil
	}
	for name, have := range present {
		if !have.IsLink {
			refused = append(refused, fmt.Sprintf("%s/%s: not a link; move what it holds into the skill's real folder and remove it", LinksDir, name))
		}
	}
	if len(refused) > 0 {
		sort.Strings(refused)
		return nil, refused, nil
	}
	want := make(map[string]string, len(list))
	for _, s := range list {
		want[s.Name] = Target(s)
	}
	done := make([]string, 0)
	for _, name := range guardutil.SortedKeys(present) {
		have := present[name]
		if target, ok := want[name]; !ok || target != have.Target {
			if err := os.Remove(filepath.Join(linksAbs, name)); err != nil && !os.IsNotExist(err) {
				return nil, nil, fmt.Errorf("could not remove %s/%s: %w", LinksDir, name, err)
			}
			done = append(done, fmt.Sprintf("removed %s/%s", LinksDir, name))
		}
	}
	if err := os.MkdirAll(linksAbs, 0o755); err != nil {
		return nil, nil, err
	}
	for _, s := range list {
		have, exists := present[s.Name]
		if !exists || !have.IsLink || have.Target != want[s.Name] {
			if err := os.Symlink(want[s.Name], filepath.Join(linksAbs, s.Name)); err != nil {
				return nil, nil, fmt.Errorf("could not link %s/%s: %w", LinksDir, s.Name, err)
			}
			done = append(done, fmt.Sprintf("linked %s/%s -> %s", LinksDir, s.Name, want[s.Name]))
		}
	}
	sort.Strings(done)
	return done, nil, nil
}

// ApplyAgents writes .agents/skills.json under root atomically when its content differs from the canonical manifest.
func ApplyAgents(root string, folders []Folder) ([]string, []string, error) {
	refused := LinkedParents(root)
	if len(refused) > 0 {
		return nil, refused, nil
	}
	p := filepath.Join(root, filepath.FromSlash(AgentsManifest))
	if guardutil.IsDir(p) {
		return nil, []string{AgentsManifest + ": is a directory, not a file"}, nil
	}
	want := AgentsManifestText(folders)
	if guardutil.IsFile(p) {
		if raw, err := os.ReadFile(p); err == nil && string(raw) == want {
			return nil, nil, nil
		}
	}
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(AgentsDir)), 0o755); err != nil {
		return nil, nil, err
	}
	if err := fsx.ReplaceFile(p, []byte(want), 0o644); err != nil {
		return nil, nil, err
	}
	return []string{"wrote " + AgentsManifest}, nil, nil
}

// Run executes `./zn skills [--check]` and returns its exit code.
func Run(ctx context.Context, pos []string, flagOpts map[string][]string, opts query.Options) int {
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	fail := func(msg string) int {
		fmt.Fprintln(stderr, msg)
		return 1
	}
	for _, k := range guardutil.SortedKeys(flagOpts) {
		if k != "--check" {
			return fail(fmt.Sprintf("usage: ./zn skills [--check] (unknown option %s)", k))
		}
	}
	if len(pos) > 0 {
		return fail("usage: ./zn skills [--check]")
	}
	if len(flagOpts["--check"]) > 0 {
		count, planProblems, parityProblems, err := CheckRoot(ctx, dir, opts.Env)
		if err != nil {
			fmt.Fprintf(stderr, "skills: %s\n", err.Error())
			return 1
		}
		if len(planProblems) > 0 {
			return fail(strings.Join(planProblems, "\n"))
		}
		if len(parityProblems) > 0 {
			return fail(strings.Join(parityProblems, "\n") + "\nrun ./zn skills in a worktree to fix the links")
		}
		fmt.Fprintf(stdout, "skills: %d skills, one link each, .agents/skills.json ok\n", count)
		return 0
	}
	found, present, err := Load(dir)
	if err != nil {
		fmt.Fprintf(stderr, "skills: %s\n", err.Error())
		return 1
	}
	list, problems := Plan(found)
	if len(problems) > 0 {
		return fail(strings.Join(problems, "\n"))
	}
	if err := cli.RefuseInMainCheckout(ctx, dir, opts.Env, "skills", "", ""); err != nil {
		return fail(err.Error())
	}
	if parents := LinkedParents(dir); len(parents) > 0 {
		return fail(strings.Join(parents, "\n"))
	}
	if _, _, manifestErr := ReadAgentsManifest(dir); manifestErr != "" {
		return fail(manifestErr)
	}
	done, refused, err := Apply(dir, list, present)
	if err != nil {
		fmt.Fprintf(stderr, "skills: %s\n", err.Error())
		return 1
	}
	if len(refused) > 0 {
		return fail(strings.Join(refused, "\n"))
	}
	folders := make([]Folder, 0, len(found))
	for _, f := range found {
		folders = append(folders, f.Folder)
	}
	agentsDone, agentsRefused, err := ApplyAgents(dir, folders)
	if err != nil {
		fmt.Fprintf(stderr, "skills: %s\n", err.Error())
		return 1
	}
	if len(agentsRefused) > 0 {
		return fail(strings.Join(agentsRefused, "\n"))
	}
	for _, line := range done {
		fmt.Fprintln(stdout, line)
	}
	for _, line := range agentsDone {
		fmt.Fprintln(stdout, line)
	}
	fmt.Fprintf(stdout, "skills: %d skills linked\n", len(list))
	return 0
}
