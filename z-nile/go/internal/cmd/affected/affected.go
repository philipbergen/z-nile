// Package affected is `zn affected`: which specs, or which projects' static stages, a change reaches. It ports
// z-nile/affected.luau.
package affected

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/watchmap"
)

// options are the parsed command line; files are the changed paths named on it.
type options struct {
	base, only  string
	touches     []string
	static, own bool
	files       []string
}

func parse(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--base", "--touches", "--project":
			i++
			if i >= len(args) {
				return o, fmt.Errorf("%s requires a value", a)
			}
			switch a {
			case "--base":
				o.base = args[i]
			case "--project":
				o.only = args[i]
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
	e := env.Normalized()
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
		names, all := watchmap.StaticProjects(watchmap.BuildRules(reg), changed)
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

var raftBranch = regexp.MustCompile(`^(R\d{4})-`)

// currentSpecs is the acceptance specs of the ticket this layer branch is for (every member's on an old raft branch), when
// the change includes a source file. A ticket whose watch files exist gives them only when one names a changed path.
func currentSpecs(ctx context.Context, e guardutil.Env, reg projects.Registry, changed []string) []string {
	if len(watchmap.SourceOf(changed)) == 0 {
		return nil
	}
	out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || code != 0 {
		return nil
	}
	branch := strings.TrimSpace(out)
	tracker := store.NewTracker(e.RepoRoot, reg)
	specs := []string{}
	if layer, ok := guardutil.ParseLayer(branch); ok {
		item, err := tracker.Find(layer.Issue)
		if err != nil || item == nil {
			return nil
		}
		dirs := foldersOf(reg, *item)
		any, hit := false, false
		for _, dir := range dirs {
			saw, named := watches(e.RepoRoot, dir, changed)
			any, hit = any || saw, hit || named
		}
		if any && !hit {
			return nil
		}
		for _, dir := range dirs {
			specs = append(specs, specsIn(e.RepoRoot, dir)...)
		}
		return specs
	}
	m := raftBranch.FindStringSubmatch(branch)
	if m == nil {
		return nil
	}
	if raft, err := tracker.Find(m[1]); err != nil || raft == nil || raft.Kind != store.KindRaft {
		return nil
	}
	members, err := tracker.Members(m[1])
	if err != nil {
		return nil
	}
	for _, item := range members {
		for _, dir := range foldersOf(reg, item) {
			specs = append(specs, specsIn(e.RepoRoot, dir)...)
		}
	}
	return specs
}

func foldersOf(reg projects.Registry, item store.Item) []string {
	return []string{reg.PromotedDir(item.Root, item.ID), item.Dir + "/acceptance"}
}

func namesIn(root, dir string) []string {
	entries, err := os.ReadDir(filepath.Join(root, dir))
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if err != nil {
		return nil // no such folder holds no file
	}
	sort.Strings(names)
	return names
}

func specsIn(root, dir string) []string {
	out := []string{}
	for _, name := range namesIn(root, dir) {
		if strings.HasSuffix(name, ".spec.luau") {
			out = append(out, dir+"/"+name)
		}
	}
	return out
}

// watches reports whether dir holds a watch file, and whether one names a changed path.
func watches(root, dir string, changed []string) (any, hit bool) {
	for _, name := range namesIn(root, dir) {
		if !watchmap.IsWatch(name) {
			continue
		}
		any = true
		raw, err := os.ReadFile(filepath.Join(root, dir, name))
		if err != nil {
			continue
		}
		for _, f := range changed {
			hit = hit || strings.Contains("\n"+string(raw), "\n"+f+"\n")
		}
	}
	return any, hit
}
