package watchcmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/watchmap"
)

var docPathRe = regexp.MustCompile(`[A-Za-z0-9._\-/]+\.md`)

// Where the sources of a spec's watch list came from.
const (
	fromHistory = "history"
	fromLater   = "later"
	fromRequire = "require"
	fromLiteral = "literal"
	fromNothing = "empty"
)

type bootstrap struct {
	repo
	reg *projects.Registry
}

// RunBootstrap is `./zn watch-bootstrap`: it writes one watch file for every spec there is, from the commit that added it, what it
// requires and the paths it names. A spec nothing can be found for is bound to one source of its project, and named.
func RunBootstrap(ctx context.Context, env guardutil.Env, _ []string) int {
	e := env.Normalized()
	b := &bootstrap{repo: repo{dir: e.RepoRoot, env: e.Environ}}
	if reg, err := projects.Load(e.RepoRoot); err == nil {
		b.reg = &reg
	}
	if err := b.run(ctx, e); err != nil {
		return stateutil.WriteErr(e.Stderr, "watch-bootstrap", err)
	}
	return 0
}

func (b *bootstrap) isFile(rel string) bool {
	return guardutil.IsFile(filepath.Join(b.dir, filepath.FromSlash(rel)))
}

func (b *bootstrap) run(ctx context.Context, env guardutil.Env) error {
	listed, err := b.must(ctx, "ls-files", "--", ":(glob)**/*.spec.luau")
	if err != nil {
		return err
	}
	var specs, files []string
	for _, spec := range linesOf(listed) {
		if strings.HasPrefix(spec, "tests/") || strings.Contains(spec, "/tests/") {
			specs = append(specs, spec)
		}
	}
	sort.Strings(specs)
	groups := make(map[string][]string) // watch file -> its specs
	sources := make(map[string][]string)
	count := make(map[string]int)
	for _, spec := range specs {
		file := watchmap.FileFor(spec)
		if groups[file] == nil {
			files = append(files, file)
		}
		groups[file] = append(groups[file], spec)
		found, from, err := b.sourcesOf(ctx, spec)
		if err != nil {
			return err
		}
		sources[spec] = found
		count[from]++
	}

	written, bound, stillEmpty := 0, 0, 0
	for _, file := range files {
		var all []string
		for _, spec := range groups[file] {
			all = append(all, sources[spec]...)
		}
		paths := watchmap.Unique(all)
		if len(paths) == 0 {
			fallback, err := b.fallback(ctx, groups[file][0])
			if err != nil {
				return err
			}
			for _, spec := range groups[file] {
				if fallback == "" {
					fmt.Fprintf(env.Stdout, "watch-bootstrap: %s still has an empty list\n", spec)
				} else {
					fmt.Fprintf(env.Stdout, "watch-bootstrap: %s -> %s (no history, no require, no path literal)\n", spec, fallback)
				}
			}
			if fallback == "" {
				stillEmpty += len(groups[file])
				continue
			}
			bound += len(groups[file])
			paths = []string{fallback}
		}
		abs := filepath.Join(b.dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return err
		}
		if err := fsx.ReplaceFile(abs, []byte(watchmap.Render(paths)), 0o644); err != nil {
			return err
		}
		written++
	}
	for _, line := range []struct {
		what string
		n    int
	}{
		{"specs", len(specs)}, {"watch files", written}, {"empty before a sibling or a fallback", count[fromNothing]},
		{"filled from later commits", count[fromLater]}, {"filled from requires", count[fromRequire]},
		{"filled from path literals", count[fromLiteral]}, {"bound with no source of their own", bound}, {"still empty", stillEmpty},
	} {
		fmt.Fprintf(env.Stdout, "watch-bootstrap: %s %d\n", line.what, line.n)
	}
	if stillEmpty > 0 {
		return stateutil.CLIFail("watch-bootstrap: a spec with an empty list would never be selected")
	}
	return nil
}

// present gives the sources of spec's suite among paths that are still files.
func (b *bootstrap) present(spec string, paths []string) []string {
	var out []string
	for _, p := range watchmap.SourceOf(paths) {
		if b.isFile(p) {
			out = append(out, p)
		}
	}
	return watchmap.ForSuite(spec, out, b.reg)
}

// sourcesOf gives what a spec watches, and where its first source came from.
func (b *bootstrap) sourcesOf(ctx context.Context, spec string) (found []string, from string, err error) {
	from = fromHistory
	if added, _, ok := b.try(ctx, "log", "--diff-filter=A", "--pretty=%H", "-1", "--", spec); ok && added != "" {
		args := []string{"diff-tree", "--root", "--no-commit-id", "--name-only", "-r", added}
		if parent, _, ok := b.try(ctx, "rev-parse", "--verify", "--quiet", added+"^1"); ok {
			args = []string{"diff", "--name-only", parent, added}
		}
		changed, err := b.must(ctx, args...)
		if err != nil {
			return nil, "", err
		}
		found = b.present(spec, linesOf(changed))
	}
	if len(found) == 0 {
		from = fromLater
		later, err := b.must(ctx, "log", "-n", "15", "--name-only", "--pretty=format:", "--", spec)
		if err != nil {
			return nil, "", err
		}
		found = b.present(spec, linesOf(later))
	}
	raw, rerr := os.ReadFile(filepath.Join(b.dir, filepath.FromSlash(spec)))
	if rerr == nil {
		text := string(raw)
		if required := watchmap.ForSuite(spec, watchmap.ResolvedRequires(b.dir, spec, text), b.reg); len(required) > 0 {
			if len(found) == 0 {
				from = fromRequire
			}
			found = watchmap.Unique(append(found, required...))
		}
		if len(found) == 0 {
			if lits := watchmap.ForSuite(spec, b.literals(spec, text), b.reg); len(lits) > 0 {
				from = fromLiteral
				found = lits
			}
		}
		var pins []string
		for _, pin := range watchmap.SharedPins() {
			if mentions(text, pin) && b.isFile(pin) {
				pins = append(pins, pin)
			}
		}
		found = watchmap.Unique(append(found, watchmap.ForSuite(spec, pins, b.reg)...))
	}
	if len(found) == 0 {
		from = fromNothing
	}
	return found, from, nil
}

// literals gives the files a spec's text spells: sources, and documents outside the skills, the lessons and the trackers.
func (b *bootstrap) literals(spec, text string) []string {
	var out []string
	for _, p := range watchmap.PathLiterals(text) {
		if watchmap.KeepResolved(b.dir, p, spec) {
			out = append(out, p)
		}
	}
	for _, p := range docPathRe.FindAllString(text, -1) {
		outside := true
		for _, dir := range []string{"skills/", "lessons/", ".tracker/", ".trackers/"} {
			outside = outside && !strings.HasPrefix(p, dir) && !strings.Contains(p, "/"+dir)
		}
		if outside && p != spec && b.isFile(p) {
			out = append(out, p)
		}
	}
	return watchmap.Unique(out)
}

// mentions reports whether text names the path pin, not as a part of a longer one.
func mentions(text, pin string) bool {
	edge := func(i int) bool {
		if i < 0 || i >= len(text) {
			return true
		}
		c := text[i]
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._-/", c) >= 0)
	}
	for from := 0; ; {
		i := strings.Index(text[from:], pin)
		if i < 0 {
			return false
		}
		at := from + i
		if edge(at-1) && edge(at+len(pin)) {
			return true
		}
		from = at + 1
	}
}

// fallback is the first source of the spec's own project that its suite may watch, "" when there is none: a Luau source, else
// (c0524: z-nile's own home holds no Luau after the cutover) a Go source of the home's go/ module, its tests left out.
func (b *bootstrap) fallback(ctx context.Context, spec string) (string, error) {
	prefix := ""
	if !strings.HasPrefix(spec, "tests/") {
		prefix = strings.SplitN(spec, "/", 2)[0] + "/"
	}
	tiers := []struct {
		paths []string
		keep  func(string) bool
	}{
		{[]string{prefix + "src", prefix + "*.luau", prefix + "lib", prefix + "engine"}, func(p string) bool { return strings.HasSuffix(p, ".luau") }},
		{[]string{prefix + "go"}, func(p string) bool { return strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") }},
	}
	for _, tier := range tiers {
		listed, err := b.must(ctx, append([]string{"ls-files", "--"}, tier.paths...)...)
		if err != nil {
			return "", err
		}
		var candidates []string
		for _, p := range linesOf(listed) {
			if watchmap.IsSource(p) && tier.keep(p) && b.isFile(p) {
				candidates = append(candidates, p)
			}
		}
		if fit := watchmap.ForSuite(spec, candidates, b.reg); len(fit) > 0 {
			return fit[0], nil
		}
	}
	return "", nil
}
