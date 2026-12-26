package watchmap

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/fsx"
	"znile/internal/projects"
)

// BadWatch is a watch file that does not parse.
type BadWatch struct{ File, Why string }

// Error is the line the commands print.
func (e BadWatch) Error() string { return fmt.Sprintf("watch: %s: %s", e.File, e.Why) }

// KeepResolved reports whether a watch list keeps a path its spec requires or names: a source, or a test helper.
func KeepResolved(root, p, spec string) bool {
	if p == spec || IsWatch(p) || !isFile(root, p) {
		return false
	}
	return IsSource(p) || strings.HasPrefix(p, "tests/lib/") || strings.Contains(p, "/tests/lib/") ||
		p == "tests/run.luau" || strings.HasSuffix(p, "/tests/run.luau")
}

// ResolvedRequires is the files a spec's text requires that its watch list may keep.
func ResolvedRequires(repoRoot, spec, text string) []string {
	r := newResolver(repoRoot)
	out := []string{}
	for _, req := range RequirePaths(text) {
		if p := r.resolve(spec, req); p != "" && KeepResolved(repoRoot, p, spec) {
			out = append(out, p)
		}
	}
	return Unique(out)
}

// layer is one capture: the checkout, its registry and the sources the layer changed.
type layer struct {
	root    string
	env     []string
	reg     *projects.Registry
	sources []string
	out     io.Writer
}

func (l *layer) read(rel string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(l.root, filepath.FromSlash(rel)))
	return string(raw), err == nil
}

// stage writes and stages a list. An empty one is never written: a spec with nothing to watch fails the gate.
func (l *layer) stage(ctx context.Context, file string, paths []string) (bool, error) {
	if len(paths) == 0 {
		return false, nil
	}
	abs := filepath.Join(l.root, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return false, err
	}
	if err := fsx.ReplaceFile(abs, []byte(Render(paths)), 0o644); err != nil {
		return false, err
	}
	return true, gitAdd(ctx, l.root, l.env, file)
}

func gitAdd(ctx context.Context, root string, env []string, file string) error {
	if _, stderr, code, err := runGit(ctx, root, env, "add", "--", file); err != nil || code != 0 {
		return fmt.Errorf("git add -- %s failed (%d):\n%s", file, code, stderr)
	}
	return nil
}

// folder writes the one watch file of a ticket's acceptance folder: the layer's sources, else what its specs require.
func (l *layer) folder(ctx context.Context, id, dir string) error {
	if !isDir(l.root, dir) {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(l.root, filepath.FromSlash(dir)))
	if err != nil {
		return err
	}
	specs := []string{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), specSuffix) {
			specs = append(specs, dir+"/"+e.Name())
		}
	}
	sort.Strings(specs)
	suite := dir + "/stand" + specSuffix // the folder's own path is enough when the ticket has no spec yet
	if len(specs) > 0 {
		suite = specs[0]
	}
	paths := ForSuite(suite, l.sources, l.reg)
	if len(paths) == 0 && len(specs) > 0 {
		req := []string{}
		for _, spec := range specs {
			if text, ok := l.read(spec); ok {
				req = append(req, ResolvedRequires(l.root, spec, text)...)
			}
		}
		paths = ForSuite(suite, req, l.reg)
	}
	file := dir + "/watch.txt"
	staged, err := l.stage(ctx, file, paths)
	if err != nil {
		return err
	}
	if staged {
		fmt.Fprintf(l.out, "watch: %s %s (%d)\n", id, file, len(paths))
	} else {
		fmt.Fprintf(l.out, "watch: %s lists no source files and its specs require none (%s)\n", id, file)
	}
	return nil
}

// spec writes the watch file of one spec outside the acceptance folders: what it watched, and the layer's sources of its
// suite. engine is set when the layer touches several command modules (FilterMultiCmdSources).
func (l *layer) spec(ctx context.Context, spec string, engine map[string]bool, totalCmds int) error {
	file := FileFor(spec)
	existing := []string{}
	if text, ok := l.read(file); ok {
		parsed, why := Parse(text)
		if why != "" {
			return BadWatch{file, why}
		}
		existing = parsed
	}
	text, ok := l.read(spec)
	sources := l.sources
	if engine != nil {
		allowed := map[string]bool{}
		if ok {
			for _, p := range append(ResolvedRequires(l.root, spec, text), EngineRefs(text, engine)...) {
				allowed[p] = strings.HasPrefix(p, cmdPrefix)
			}
		}
		sources = FilterMultiCmdSources(file, existing, sources, allowed, totalCmds)
	}
	paths := ForSuite(spec, append(existing, ForSuite(spec, sources, l.reg)...), l.reg)
	if len(paths) == 0 && ok {
		paths = ForSuite(spec, ResolvedRequires(l.root, spec, text), l.reg)
	}
	staged, err := l.stage(ctx, file, paths)
	if err != nil {
		return err
	}
	if staged {
		fmt.Fprintf(l.out, "watch: %s %s (%d)\n", spec, file, len(paths))
	} else {
		fmt.Fprintf(l.out, "watch: %s lists no source files and requires none (%s)\n", spec, file)
	}
	return nil
}

// Capture writes and stages one layer's watch files from allPaths, the paths of its diff: the ticket's acceptance folder,
// and each spec under tests/ the layer adds or edits. A path that is no longer a file is not captured.
func Capture(ctx context.Context, repoRoot string, env []string, memberID, destDir string, allPaths []string, stdout io.Writer) error {
	l := &layer{root: repoRoot, env: env, out: stdout}
	if reg, err := projects.Load(repoRoot); err == nil {
		l.reg = &reg
	}
	changed, specs := []string{}, []string{}
	cmds := 0
	for _, p := range allPaths {
		if !isFile(repoRoot, p) {
			continue
		}
		changed = append(changed, p)
		under := "/" + p
		if strings.HasSuffix(p, specSuffix) && strings.Contains(under, "/tests/") && !strings.Contains(under, "/tests/acceptance/") {
			specs = append(specs, p)
		}
	}
	l.sources = SourceOf(changed)
	for _, s := range l.sources {
		if strings.HasPrefix(s, cmdPrefix) {
			cmds++
		}
	}
	if err := l.folder(ctx, memberID, destDir); err != nil {
		return err
	}
	var engine map[string]bool
	total := 0
	if cmds > 1 {
		engine = map[string]bool{}
		for _, f := range ListLuau(repoRoot, enginePath) {
			engine[f] = true
			if strings.HasPrefix(f, cmdPrefix) {
				total++
			}
		}
	}
	for _, spec := range Unique(specs) {
		if err := l.spec(ctx, spec, engine, total); err != nil {
			return err
		}
	}
	return nil
}

// CaptureFolder writes and stages watch.txt for one acceptance folder from allPaths (falling back to the folder's
// specs' resolved requires) without rewriting or staging any watch files outside destDir.
func CaptureFolder(ctx context.Context, repoRoot string, env []string, id, destDir string, allPaths []string, stdout io.Writer) error {
	l := &layer{root: repoRoot, env: env, out: stdout}
	if reg, err := projects.Load(repoRoot); err == nil {
		l.reg = &reg
	}
	changed := make([]string, 0, len(allPaths))
	for _, p := range allPaths {
		if isFile(repoRoot, p) {
			changed = append(changed, p)
		}
	}
	l.sources = SourceOf(changed)
	return l.folder(ctx, id, destDir)
}

// Upkeep rewrites and stages the tracked watch files that name a path the index renames or deletes, so the rewrite lands
// in the same commit. A watch file that does not parse is reported and left.
func Upkeep(ctx context.Context, repoRoot string, env []string, stdout, stderr io.Writer) error {
	git := func(args ...string) (string, error) {
		out, errText, code, err := runGit(ctx, repoRoot, env, args...)
		if err != nil || code != 0 {
			return "", fmt.Errorf("git %s failed (%d):\n%s%s", strings.Join(args, " "), code, errText, out)
		}
		return out, nil
	}
	status, err := git("diff", "--cached", "--find-renames", "--name-status", "HEAD")
	if err != nil {
		return err
	}
	renames, deletes := map[string]string{}, map[string]bool{}
	for _, line := range strings.Split(status, "\n") {
		switch f := strings.Split(line, "\t"); {
		case len(f) == 2 && f[0] == "D":
			deletes[f[1]] = true
		case len(f) == 3 && strings.HasPrefix(f[0], "R"):
			renames[f[1]] = f[2]
		}
	}
	if len(renames)+len(deletes) == 0 {
		return nil
	}
	listed, err := git("ls-files", "-z")
	if err != nil {
		return err
	}
	for _, p := range strings.Split(listed, "\x00") {
		if _, renamed := renames[p]; renamed || deletes[p] || !IsWatch(p) || !isFile(repoRoot, p) {
			continue
		}
		abs := filepath.Join(repoRoot, filepath.FromSlash(p))
		raw, err := os.ReadFile(abs)
		if err != nil {
			return err
		}
		paths, why := Parse(string(raw))
		if why != "" {
			fmt.Fprintln(stderr, BadWatch{p, why})
			continue
		}
		next := Rewrite(paths, renames, deletes)
		if strings.Join(next, "\n") == strings.Join(paths, "\n") {
			continue
		}
		if err := fsx.ReplaceFile(abs, []byte(Render(next)), 0o644); err != nil {
			return err
		}
		if err := gitAdd(ctx, repoRoot, env, p); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "watch: rewrote %s\n", p)
	}
	return nil
}
