// Package projects parses z-nile/projects.toml and resolves project roots and home paths.
package projects

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"znile/internal/gitx"
)

// File is the repository-relative path of the project registry.
const File = "z-nile/projects.toml"

// Legacy is the single tracker root used before multi-project registries.
const Legacy = "tracker"

// RootTracker is the tracker root of the optional repository-root catch-all project.
const RootTracker = ".trackers/__root__"

// Project describes one registered project entry in z-nile/projects.toml.
type Project struct {
	Name string
	Root string
	Home string
}

// Registry holds the active projects and retired tracker roots parsed from z-nile/projects.toml.
type Registry struct {
	Projects []Project
	Retired  []string
}

var reservedNames = map[string]bool{
	"next":         true,
	"watch-passed": true,
}

// NameOK reports whether name is lowercase alphanumeric words joined by single hyphens.
func NameOK(name string) bool {
	if len(name) == 0 {
		return false
	}
	if name[0] < 'a' || name[0] > 'z' {
		return false
	}
	last := name[len(name)-1]
	if !((last >= 'a' && last <= 'z') || (last >= '0' && last <= '9')) {
		return false
	}
	prevHyphen := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9'):
			prevHyphen = false
		case c == '-':
			if prevHyphen {
				return false
			}
			prevHyphen = true
		default:
			return false
		}
	}
	return true
}

// ShapeOK reports whether root matches an allowed tracker root shape.
func ShapeOK(root string) bool {
	if root == Legacy || root == RootTracker {
		return true
	}
	if strings.HasPrefix(root, ".trackers/") {
		seg := strings.TrimPrefix(root, ".trackers/")
		if strings.Contains(seg, "/") {
			return false
		}
		return NameOK(seg) && !reservedNames[seg]
	}
	if strings.HasSuffix(root, "/.tracker") {
		seg := strings.TrimSuffix(root, "/.tracker")
		if strings.Contains(seg, "/") {
			return false
		}
		return NameOK(seg)
	}
	return false
}

// IsCatchAll reports whether p is the optional repository-root catch-all project.
func IsCatchAll(p Project) bool {
	return p.Root == RootTracker
}

// FolderOf returns the project folder name for .trackers/<name> or <name>/.tracker roots.
func FolderOf(root string) (string, bool) {
	if root == RootTracker || root == Legacy || !ShapeOK(root) {
		return "", false
	}
	if strings.HasPrefix(root, ".trackers/") {
		return strings.TrimPrefix(root, ".trackers/"), true
	}
	if strings.HasSuffix(root, "/.tracker") {
		return strings.TrimSuffix(root, "/.tracker"), true
	}
	return "", false
}

// RootOf returns the first root in roots that path lies under, along with the remainder after root/.
func RootOf(path string, roots []string) (root, rest string, ok bool) {
	for _, r := range roots {
		prefix := r + "/"
		if strings.HasPrefix(path, prefix) {
			return r, strings.TrimPrefix(path, prefix), true
		}
	}
	return "", "", false
}

type rawProject struct {
	fields map[string]string
}

type tomlParser struct {
	src  string
	pos  int
	line int
}

func (p *tomlParser) eof() bool {
	return p.pos >= len(p.src)
}

func (p *tomlParser) skipHoriz() {
	for !p.eof() && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *tomlParser) skipCommentToEOL() {
	for !p.eof() && p.src[p.pos] != '\n' {
		p.pos++
	}
}

func (p *tomlParser) skipBlankAndComments() {
	for !p.eof() {
		switch p.src[p.pos] {
		case ' ', '\t', '\r':
			p.pos++
		case '\n':
			p.pos++
			p.line++
		case '#':
			p.skipCommentToEOL()
		default:
			return
		}
	}
}

func (p *tomlParser) expectLineEnd() error {
	p.skipHoriz()
	if p.eof() {
		return nil
	}
	if p.src[p.pos] == '#' {
		p.skipCommentToEOL()
	}
	if p.eof() {
		return nil
	}
	if p.src[p.pos] == '\r' {
		p.pos++
		if !p.eof() && p.src[p.pos] == '\n' {
			p.pos++
			p.line++
			return nil
		}
		return fmt.Errorf("%s:%d: stray carriage return", File, p.line)
	}
	if p.src[p.pos] == '\n' {
		p.pos++
		p.line++
		return nil
	}
	return fmt.Errorf("%s:%d: unexpected trailing token", File, p.line)
}

func isBareKeyChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func (p *tomlParser) parseBareKey() (string, error) {
	start := p.pos
	for !p.eof() && isBareKeyChar(p.src[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		return "", fmt.Errorf("%s:%d: expected key", File, p.line)
	}
	return p.src[start:p.pos], nil
}

func (p *tomlParser) parseBasicString() (string, error) {
	p.pos++ // skip opening '"'
	var b strings.Builder
	for !p.eof() {
		c := p.src[p.pos]
		if c == '"' {
			p.pos++
			return b.String(), nil
		}
		if c == '\n' || c == '\r' {
			return "", fmt.Errorf("%s:%d: unterminated basic string", File, p.line)
		}
		if c < 0x20 && c != '\t' || c == 0x7f {
			return "", fmt.Errorf("%s:%d: unescaped control character in string", File, p.line)
		}
		if c != '\\' {
			b.WriteByte(c)
			p.pos++
			continue
		}
		p.pos++
		if p.eof() {
			return "", fmt.Errorf("%s:%d: unterminated escape sequence", File, p.line)
		}
		esc := p.src[p.pos]
		p.pos++
		switch esc {
		case 'b':
			b.WriteByte('\b')
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'f':
			b.WriteByte('\f')
		case 'r':
			b.WriteByte('\r')
		case '"':
			b.WriteByte('"')
		case '\\':
			b.WriteByte('\\')
		case 'u', 'U':
			n := 4
			if esc == 'U' {
				n = 8
			}
			if p.pos+n > len(p.src) {
				return "", fmt.Errorf("%s:%d: truncated unicode escape", File, p.line)
			}
			hexStr := p.src[p.pos : p.pos+n]
			p.pos += n
			val, err := strconv.ParseUint(hexStr, 16, 32)
			if err != nil {
				return "", fmt.Errorf("%s:%d: invalid unicode escape \\%c%s", File, p.line, esc, hexStr)
			}
			r := rune(val)
			if !utf8.ValidRune(r) {
				return "", fmt.Errorf("%s:%d: invalid unicode scalar \\%c%s", File, p.line, esc, hexStr)
			}
			b.WriteRune(r)
		default:
			return "", fmt.Errorf("%s:%d: invalid escape sequence \\%c", File, p.line, esc)
		}
	}
	return "", fmt.Errorf("%s:%d: unterminated basic string", File, p.line)
}

func (p *tomlParser) parseLiteralString() (string, error) {
	p.pos++ // skip opening '\''
	start := p.pos
	for !p.eof() {
		c := p.src[p.pos]
		if c == '\'' {
			s := p.src[start:p.pos]
			p.pos++
			return s, nil
		}
		if c == '\n' || c == '\r' {
			return "", fmt.Errorf("%s:%d: unterminated literal string", File, p.line)
		}
		if (c < 0x20 && c != '\t') || c == 0x7f {
			return "", fmt.Errorf("%s:%d: control character in literal string", File, p.line)
		}
		p.pos++
	}
	return "", fmt.Errorf("%s:%d: unterminated literal string", File, p.line)
}

func (p *tomlParser) parseString() (string, error) {
	if p.eof() {
		return "", fmt.Errorf("%s:%d: expected string", File, p.line)
	}
	switch p.src[p.pos] {
	case '"':
		return p.parseBasicString()
	case '\'':
		return p.parseLiteralString()
	default:
		return "", fmt.Errorf("%s:%d: expected string value", File, p.line)
	}
}

func (p *tomlParser) parseStringArray() ([]string, error) {
	if p.eof() || p.src[p.pos] != '[' {
		return nil, fmt.Errorf("%s:%d: expected array", File, p.line)
	}
	p.pos++ // skip '['
	var items []string
	for {
		p.skipBlankAndComments()
		if p.eof() {
			return nil, fmt.Errorf("%s:%d: unterminated array", File, p.line)
		}
		if p.src[p.pos] == ']' {
			p.pos++
			return items, nil
		}
		s, err := p.parseString()
		if err != nil {
			return nil, err
		}
		items = append(items, s)
		p.skipBlankAndComments()
		if p.eof() {
			return nil, fmt.Errorf("%s:%d: unterminated array", File, p.line)
		}
		if p.src[p.pos] == ',' {
			p.pos++
			continue
		}
		if p.src[p.pos] == ']' {
			p.pos++
			return items, nil
		}
		return nil, fmt.Errorf("%s:%d: expected ',' or ']' in array", File, p.line)
	}
}

// Parse parses z-nile/projects.toml text and validates every registry rule.
func Parse(text string) (Registry, error) {
	p := &tomlParser{src: text, line: 1}
	var rawProjects []rawProject
	var retiredRaw []string
	hasRetired := false
	inProject := false

	for {
		p.skipBlankAndComments()
		if p.eof() {
			break
		}
		if p.src[p.pos] == '[' {
			if p.pos+1 >= len(p.src) || p.src[p.pos+1] != '[' {
				return Registry{}, fmt.Errorf("%s:%d: single-bracket table headers are not allowed", File, p.line)
			}
			p.pos += 2
			p.skipHoriz()
			name, err := p.parseBareKey()
			if err != nil {
				return Registry{}, err
			}
			p.skipHoriz()
			if p.pos+1 >= len(p.src) || p.src[p.pos] != ']' || p.src[p.pos+1] != ']' {
				return Registry{}, fmt.Errorf("%s:%d: expected ']]' closing table header", File, p.line)
			}
			p.pos += 2
			if err := p.expectLineEnd(); err != nil {
				return Registry{}, err
			}
			if name != "project" {
				return Registry{}, fmt.Errorf("%s: unknown key %s", File, name)
			}
			inProject = true
			rawProjects = append(rawProjects, rawProject{fields: map[string]string{}})
			continue
		}

		key, err := p.parseBareKey()
		if err != nil {
			return Registry{}, err
		}
		p.skipHoriz()
		if p.eof() || p.src[p.pos] != '=' {
			return Registry{}, fmt.Errorf("%s:%d: expected '=' after key %s", File, p.line, key)
		}
		p.pos++
		p.skipHoriz()

		if !inProject {
			if key != "retired" {
				return Registry{}, fmt.Errorf("%s: unknown key %s", File, key)
			}
			if hasRetired {
				return Registry{}, fmt.Errorf("%s: duplicate key retired", File)
			}
			arr, err := p.parseStringArray()
			if err != nil {
				return Registry{}, fmt.Errorf("%s: retired must be a list of roots: %w", File, err)
			}
			if err := p.expectLineEnd(); err != nil {
				return Registry{}, err
			}
			retiredRaw = arr
			hasRetired = true
			continue
		}

		cur := &rawProjects[len(rawProjects)-1]
		idx := len(rawProjects)
		if key != "name" && key != "root" {
			return Registry{}, fmt.Errorf("%s: project %d has an unknown key %s", File, idx, key)
		}
		if _, dup := cur.fields[key]; dup {
			return Registry{}, fmt.Errorf("%s: project %d has duplicate key %s", File, idx, key)
		}
		val, err := p.parseString()
		if err != nil {
			return Registry{}, fmt.Errorf("%s: project %d key %s: %w", File, idx, key, err)
		}
		if err := p.expectLineEnd(); err != nil {
			return Registry{}, err
		}
		cur.fields[key] = val
	}

	if len(rawProjects) == 0 {
		return Registry{}, fmt.Errorf("%s: no [[project]] entries", File)
	}

	out := make([]Project, 0, len(rawProjects))
	names := make(map[string]bool, len(rawProjects))
	roots := make(map[string]bool, len(rawProjects)+len(retiredRaw))
	rootHomeRoot := ""

	for i, rp := range rawProjects {
		idx := i + 1
		name, okName := rp.fields["name"]
		root, okRoot := rp.fields["root"]
		if !okName || !NameOK(name) {
			return Registry{}, fmt.Errorf("%s: project %d needs a name of lowercase words joined by hyphens", File, idx)
		}
		if okRoot && root == ".trackers/"+name && reservedNames[name] {
			return Registry{}, fmt.Errorf("%s: project name %s is reserved under .trackers/", File, name)
		}
		rootAllowed := okRoot && (root == Legacy ||
			root == ".trackers/"+name ||
			root == name+"/.tracker" ||
			(root == RootTracker && name != "z-nile"))
		if !rootAllowed {
			if name == "z-nile" {
				return Registry{}, fmt.Errorf(`%s: %s's root must be ".trackers/%s", "%s/.tracker" or "%s"`, File, name, name, name, Legacy)
			}
			return Registry{}, fmt.Errorf(`%s: %s's root must be ".trackers/%s", "%s/.tracker", "%s" or "%s"`, File, name, name, name, RootTracker, Legacy)
		}
		home := name
		if root == Legacy || root == RootTracker {
			home = "."
		}
		if names[name] {
			return Registry{}, fmt.Errorf("%s: project %s is listed twice", File, name)
		}
		if home == "." && rootHomeRoot != "" {
			if root == Legacy && rootHomeRoot == Legacy {
				return Registry{}, fmt.Errorf("%s: root %s is listed twice", File, root)
			}
			return Registry{}, fmt.Errorf(`%s: at most one project may have home "."`, File)
		}
		if roots[root] {
			return Registry{}, fmt.Errorf("%s: root %s is listed twice", File, root)
		}
		if home == "." {
			rootHomeRoot = root
		}
		names[name] = true
		roots[root] = true
		out = append(out, Project{Name: name, Root: root, Home: home})
	}

	retired := make([]string, 0, len(retiredRaw))
	for _, r := range retiredRaw {
		if !ShapeOK(r) {
			return Registry{}, fmt.Errorf(`%s: retired root %s is not ".trackers/<name>", "<name>/.tracker" or "%s"`, File, r, Legacy)
		}
		if roots[r] {
			return Registry{}, fmt.Errorf("%s: %s is both a root and retired", File, r)
		}
		roots[r] = true
		retired = append(retired, r)
	}

	return Registry{Projects: out, Retired: retired}, nil
}

// RootProject returns the optional catch-all root project, if registered.
func (r Registry) RootProject() (Project, bool) {
	for _, p := range r.Projects {
		if p.Root == RootTracker {
			return p, true
		}
	}
	return Project{}, false
}

// Roots returns the active tracker roots in registry order.
func (r Registry) Roots() []string {
	out := make([]string, 0, len(r.Projects))
	for _, p := range r.Projects {
		out = append(out, p.Root)
	}
	return out
}

// AllRoots returns the active tracker roots followed by retired roots.
func (r Registry) AllRoots() []string {
	out := make([]string, 0, len(r.Projects)+len(r.Retired))
	for _, p := range r.Projects {
		out = append(out, p.Root)
	}
	out = append(out, r.Retired...)
	return out
}

// ProjectOf returns the active project whose root matches root.
func (r Registry) ProjectOf(root string) (Project, bool) {
	for _, p := range r.Projects {
		if p.Root == root {
			return p, true
		}
	}
	return Project{}, false
}

// HomeOf returns the home folder for the active project root containing path, or ".".
func (r Registry) HomeOf(path string) string {
	for _, p := range r.Projects {
		if strings.HasPrefix(path, p.Root+"/") {
			return p.Home
		}
	}
	return "."
}

// PromotedDir returns the promoted acceptance spec directory for item id in root.
func (r Registry) PromotedDir(root, id string) string {
	home := r.HomeOf(root + "/" + id)
	if home == "." {
		return "tests/acceptance/" + id
	}
	return home + "/tests/acceptance/" + id
}

// AcceptanceRoots returns the deduplicated promoted-spec directories in registry order.
func (r Registry) AcceptanceRoots() []string {
	out := make([]string, 0, len(r.Projects))
	seen := make(map[string]bool, len(r.Projects))
	for _, p := range r.Projects {
		dir := "tests/acceptance"
		if p.Home != "." {
			dir = p.Home + "/tests/acceptance"
		}
		if !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return out
}

// InDir returns the project owning repo-relative directory dir, falling back to RootProject.
func (r Registry) InDir(dir string) (Project, bool) {
	norm := strings.TrimRight(dir, "/")
	if norm == "." {
		norm = ""
	}
	for _, p := range r.Projects {
		if p.Root != Legacy && (norm == p.Root || strings.HasPrefix(norm, p.Root+"/")) {
			return p, true
		}
		if p.Home != "." && (norm == p.Home || strings.HasPrefix(norm, p.Home+"/")) {
			return p, true
		}
	}
	if norm == ".trackers" || strings.HasPrefix(norm, ".trackers/") {
		return Project{}, false
	}
	for _, ret := range r.Retired {
		if norm == ret || strings.HasPrefix(norm, ret+"/") {
			return Project{}, false
		}
	}
	return r.RootProject()
}

// Named returns the active project with the given name.
func (r Registry) Named(name string) (Project, bool) {
	for _, p := range r.Projects {
		if p.Name == name {
			return p, true
		}
	}
	return Project{}, false
}

// Load reads and parses z-nile/projects.toml from dir (defaulting to ".").
func Load(dir string) (Registry, error) {
	base := dir
	if base == "" {
		base = "."
	}
	path := filepath.Join(base, filepath.FromSlash(File))
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Registry{}, fmt.Errorf("no %s in %s: the tracker refuses to guess the project roots", File, base)
		}
		return Registry{}, fmt.Errorf("read %s: %w", path, err)
	}
	return Parse(string(data))
}

func gitCmdEnv(ctx context.Context, cwd string, env []string, args ...string) (*exec.Cmd, error) {
	lookupEnv := env
	if lookupEnv == nil {
		lookupEnv = os.Environ()
	}
	gitPath, err := gitx.LookGitInEnv(cwd, lookupEnv)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, gitPath, args...)
	if len(cmd.Args) > 0 {
		cmd.Args[0] = "git"
	}
	if env != nil {
		cmd.Env = env
	}
	cmd.Dir = cwd
	return cmd, nil
}

// AtEnv reads and parses z-nile/projects.toml at git revision rev inside cwd using env (when non-nil).
func AtEnv(ctx context.Context, cwd string, env []string, rev string) (Registry, error) {
	if rev == "" || strings.HasPrefix(rev, "-") {
		return Registry{}, fmt.Errorf("invalid git revision %q", rev)
	}
	// At a work tree's top, where ls-tree's path and rev:path name the same file, a file found through the shared
	// Reader is read with no process; anything else (no file, a bad revision) asks git, for its own words.
	if _, err := os.Lstat(filepath.Join(cwd, ".git")); err == nil && !strings.HasPrefix(rev, ":") {
		if objs, found, ok := gitx.ReadObjects(ctx, cwd, env, []string{rev + ":" + File}); ok && found[0] && objs[0].Type == "blob" {
			return Parse(string(objs[0].Data))
		}
	}
	lsCmd, err := gitCmdEnv(ctx, cwd, env, "ls-tree", "--name-only", rev, "--", File)
	if err != nil {
		return Registry{}, fmt.Errorf("cannot read %s: %w", rev, err)
	}
	var lsOut, lsErr bytes.Buffer
	lsCmd.Stdout = &lsOut
	lsCmd.Stderr = &lsErr
	if err := lsCmd.Run(); err != nil {
		return Registry{}, fmt.Errorf("cannot read %s: %s (%w)", rev, strings.TrimSpace(lsErr.String()), err)
	}
	if strings.TrimSpace(lsOut.String()) == "" {
		return Registry{}, fmt.Errorf("%s has no %s", rev, File)
	}
	showCmd, err := gitCmdEnv(ctx, cwd, env, "show", rev+":"+File)
	if err != nil {
		return Registry{}, fmt.Errorf("cannot read %s:%s: %w", rev, File, err)
	}
	var showOut, showErr bytes.Buffer
	showCmd.Stdout = &showOut
	showCmd.Stderr = &showErr
	if err := showCmd.Run(); err != nil {
		return Registry{}, fmt.Errorf("cannot read %s:%s: %s (%w)", rev, File, strings.TrimSpace(showErr.String()), err)
	}
	return Parse(showOut.String())
}

// At reads and parses z-nile/projects.toml at git revision rev inside cwd.
func At(ctx context.Context, cwd, rev string) (Registry, error) {
	return AtEnv(ctx, cwd, nil, rev)
}
