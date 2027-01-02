// Package affected is `zn affected`: which specs, or which projects' static stages, a change reaches. It ports
// z-nile/affected.luau.
package affected

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
	"znile/internal/goaffected"
	"znile/internal/projects"
	"znile/internal/watchmap"
)

// options are the parsed command line; files are the changed paths named on it.
type options struct {
	base, only, suite string
	touches           []string
	static, own       bool
	files             []string
}

func hasGoFlag(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return false
		}
		switch a {
		case "--base", "--touches", "--project", "--suite", "--go-dir", "--go-prefix", "--repo-root":
			i++
		case "--go", "-go":
			return true
		}
	}
	return false
}

func runGo(ctx context.Context, e guardutil.Env, args []string) int {
	fs := flag.NewFlagSet("goaffected", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Bool("go", false, "select Go packages affected by changed paths")
	base := fs.String("base", "", "the ref the change is measured against")
	root := fs.String("repo-root", e.RepoRoot, "the repository's top folder")
	goDir := fs.String("go-dir", "", "the module's folder (default <repo-root>/<go-prefix>)")
	prefix := fs.String("go-prefix", "z-nile/go", "the module's repository-relative folder")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(e.Stderr, "goaffected: %v\nusage: goaffected [--base <ref>] [--repo-root <dir>] [--go-dir <dir>] [--go-prefix <rel>] [--] [changed ...]\n", err)
		return 2
	}
	if *goDir == "" {
		*goDir = filepath.Join(*root, filepath.FromSlash(*prefix))
	}
	environ := e.Environ
	if environ == nil {
		environ = os.Environ()
	}
	changed := fs.Args()
	if len(changed) == 0 {
		changed = watchmap.ChangedFiles(ctx, *root, environ, *base)
	}
	g, err := goaffected.LoadGraph(ctx, *goDir, environ)
	if err != nil {
		fmt.Fprintf(e.Stderr, "goaffected: %v\n", err)
		return 1
	}
	r := goaffected.Select(g, *prefix, changed)
	if r.All {
		fmt.Fprintln(e.Stdout, "./...")
		return 0
	}
	for _, p := range r.Packages {
		fmt.Fprintln(e.Stdout, p)
	}
	return 0
}

func parse(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--base", "--touches", "--project", "--suite":
			i++
			if i >= len(args) {
				return o, fmt.Errorf("%s requires a value", a)
			}
			switch a {
			case "--base":
				o.base = args[i]
			case "--project":
				o.only = args[i]
			case "--suite":
				switch args[i] {
				case "harness", "game", "all", "changed":
					o.suite = args[i]
				default:
					return o, fmt.Errorf("unknown --suite %q (want harness, game, all, or changed)", args[i])
				}
			default:
				o.touches = append(o.touches, args[i])
			}
		case "--static":
			o.static = true
		case "--own-acceptance":
			o.own = true
		case "--", "--graph-only": // the require graph is no longer read; older callers still pass the flag
		default:
			o.files = append(o.files, a)
		}
	}
	return o, nil
}

// Run prints what a change reaches: 0, or 2 when the command line, the registry or a watch file is not sound.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	if hasGoFlag(args) {
		return runGo(ctx, e, args)
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(e.Stderr, "affected: "+format+"\n", a...)
		return 2
	}
	o, err := parse(args)
	if err != nil {
		return fail("%v", err)
	}
	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		return fail("%v", err)
	}
	if o.suite != "" {
		regNames := make([]string, 0, len(reg.Projects))
		for _, p := range reg.Projects {
			regNames = append(regNames, p.Name)
		}
		if o.suite != "changed" {
			selected, err := watchmap.SuiteProjects(regNames, o.suite)
			if err != nil {
				return fail("%v", err)
			}
			for _, name := range selected {
				fmt.Fprintln(e.Stdout, name)
			}
			return 0
		}
		changed := o.files
		if len(changed) == 0 {
			changed = watchmap.ChangedFiles(ctx, e.RepoRoot, e.Environ, o.base)
		}
		suites := watchmap.ChangedSuites(watchmap.BuildRules(reg, nil), changed)
		want := map[watchmap.Suite]bool{}
		for _, s := range suites {
			want[s] = true
		}
		for _, name := range regNames {
			if want[watchmap.SuiteOf(name)] {
				fmt.Fprintln(e.Stdout, name)
			}
		}
		return 0
	}
	prefix := ""
	if o.only != "" {
		p, ok := reg.Named(o.only)
		if !ok {
			return fail("no project %s in %s", o.only, projects.File)
		}
		if p.Home != "." {
			prefix = p.Home + "/"
		}
	}
	changed := o.files
	if len(changed) == 0 {
		changed = watchmap.ChangedFiles(ctx, e.RepoRoot, e.Environ, o.base)
	}
	if len(o.touches) > 0 {
		answer := "no"
		for _, raw := range o.touches {
			clean := strings.TrimRight(raw, "/")
			if clean == "" {
				continue
			}
			prefix := clean + "/"
			for _, f := range changed {
				if f == clean || strings.HasPrefix(f, prefix) {
					answer = "yes"
					break
				}
			}
			if answer == "yes" {
				break
			}
		}
		fmt.Fprintln(e.Stdout, answer)
		return 0
	}
	if o.static {
		mounts, err := watchmap.Mounts(watchmap.FileReader(e.RepoRoot), reg)
		if err != nil {
			return fail("%v", err)
		}
		names, all := watchmap.StaticProjects(watchmap.BuildRules(reg, mounts), changed)
		if all {
			names = []string{"ALL"}
		}
		for _, name := range names {
			fmt.Fprintln(e.Stdout, name)
		}
		return 0
	}
	facts, problems := watchmap.BuildContext(e.RepoRoot, reg)
	if facts == nil {
		return fail("%s", strings.Join(problems, "\n"))
	}
	facts.Current = currentSpecs(ctx, e, reg, changed)
	if o.own {
		facts.Own = facts.Current
	}
	for _, spec := range watchmap.Affected(*facts, changed, o.only) {
		if guardutil.IsFile(filepath.Join(e.RepoRoot, prefix+spec)) { // a deleted spec is a changed path with nothing to run
			fmt.Fprintln(e.Stdout, spec)
		}
	}
	return 0
}

// currentSpecs is the acceptance specs of the ticket this layer branch is for (every member's on an old raft branch), when
// the change includes a source file: watchmap.CurrentSpecs, the one reader the proof receipts' keys read too.
func currentSpecs(ctx context.Context, e guardutil.Env, reg projects.Registry, changed []string) []string {
	return watchmap.CurrentSpecs(ctx, e.RepoRoot, e.Environ, reg, changed)
}
