// Package watchtrace is `zn watch-trace`: it runs the specs of the watch files that name z-nile/engine/main.luau, reads
// which commands each spec started, and rewrites those watch files to the sources the commands need (c0441). It ports
// z-nile/watch-trace.luau.
package watchtrace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/watchmap"
)

const (
	mainPath = "z-nile/engine/main.luau"
	traceRel = ".cache/spec-trace-out.tsv" // from z-nile/
)

// usageError is a bad command line: exit 2.
type usageError struct{ error }

// Run is `zn watch-trace [--dry-run] [--watch <watch-file>]...`. No watch file changes unless every spec ran green and has
// its trace row and every rewrite could be planned.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	err := rewrite(ctx, e, args)
	if err == nil {
		return 0
	}
	fmt.Fprintf(e.Stderr, "watch-trace: %v\n", err)
	var usage usageError
	if errors.As(err, &usage) {
		return 2
	}
	return 1
}

func parse(args []string) (dryRun bool, watches []string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
		case "--dry-run":
			dryRun = true
		case "--watch":
			i++
			if i >= len(args) {
				return false, nil, usageError{errors.New("missing value for --watch")}
			}
			watches = append(watches, args[i])
		default:
			return false, nil, usageError{fmt.Errorf("unknown argument: %s", args[i])}
		}
	}
	return dryRun, watches, nil
}

// target is one watch file to rewrite: its paths now and the specs it covers.
type target struct {
	path    string
	current []string
	specs   []string
}

func rewrite(ctx context.Context, env guardutil.Env, args []string) error {
	dryRun, named, err := parse(args)
	if err != nil {
		return err
	}
	targets, err := targetsOf(env.RepoRoot, named)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		fmt.Fprintln(env.Stdout, "watch-trace: 0 watch files to rewrite")
		return nil
	}
	var specs []string
	for _, t := range targets {
		specs = append(specs, t.specs...)
	}
	specs = watchmap.Unique(specs)
	slices.Sort(specs)
	traced, err := traceSpecs(ctx, env, specs)
	if err != nil {
		return err
	}
	changed, err := plan(env.RepoRoot, targets, traced)
	if err != nil {
		return err
	}
	verb := "would change"
	if !dryRun {
		verb = "updated"
		for _, path := range slices.Sorted(maps.Keys(changed)) {
			if err := fsx.ReplaceFile(filepath.Join(env.RepoRoot, path), []byte(changed[path]), 0o644); err != nil {
				return err
			}
		}
	}
	fmt.Fprintf(env.Stdout, "watch-trace: %d watch files processed, %d %s (%d specs traced)\n", len(targets), len(changed), verb, len(specs))
	return nil
}

// targetsOf is the named watch files, or every one under z-nile/tests that names main.luau.
func targetsOf(root string, named []string) ([]target, error) {
	paths := slices.Sorted(slices.Values(named))
	for _, w := range paths {
		if !guardutil.IsFile(filepath.Join(root, w)) {
			return nil, fmt.Errorf("watch file does not exist: %s", w)
		}
	}
	all := len(named) == 0
	if all {
		err := filepath.WalkDir(filepath.Join(root, "z-nile", "tests"), func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if rel = filepath.ToSlash(rel); err == nil && watchmap.IsWatch(rel) {
				paths = append(paths, rel)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	var out []target
	for _, w := range paths {
		raw, err := os.ReadFile(filepath.Join(root, w))
		if err != nil {
			return nil, err
		}
		current, problem := watchmap.Parse(string(raw))
		if problem != "" {
			return nil, fmt.Errorf("%s: %s", w, problem)
		}
		if all && !slices.Contains(current, mainPath) {
			continue
		}
		t := target{path: w, current: current, specs: coveredSpecs(root, w)}
		if len(t.specs) == 0 {
			return nil, fmt.Errorf("%s covers no spec files", w)
		}
		for _, spec := range t.specs {
			if !strings.HasPrefix(spec, "z-nile/") {
				return nil, fmt.Errorf("expected spec under z-nile/: %s", spec)
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// coveredSpecs is the specs a watch file speaks for: its own, or every spec beside a folder's watch.txt.
func coveredSpecs(root, watchPath string) []string {
	out := []string{}
	if dir, ok := strings.CutSuffix(watchPath, "/watch.txt"); ok {
		entries, _ := os.ReadDir(filepath.Join(root, dir)) // an unreadable folder covers nothing, which the caller refuses
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".spec.luau") {
				out = append(out, dir+"/"+entry.Name())
			}
		}
	} else if stem, ok := strings.CutSuffix(watchPath, ".watch.txt"); ok && guardutil.IsFile(filepath.Join(root, stem+".spec.luau")) {
		out = append(out, stem+".spec.luau")
	}
	slices.Sort(out)
	return out
}

// traceSpecs runs specs with the runner's trace on and is the commands each one started.
func traceSpecs(ctx context.Context, env guardutil.Env, specs []string) (map[string][]string, error) {
	home := filepath.Join(env.RepoRoot, "z-nile")
	file := filepath.Join(home, traceRel)
	defer func() { _ = os.Remove(file) }() // absent when the run wrote none
	args := []string{"run", "tests/run", "--", "--trace-out", traceRel}
	for _, spec := range specs {
		args = append(args, strings.TrimPrefix(spec, "z-nile/"))
	}
	cmd, err := stateutil.CommandInEnv(ctx, home, env.Environ, "lune", args...)
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = env.Stdout, env.Stderr
	if err := cmd.Run(); err != nil {
		if cmd.ProcessState == nil || cmd.ProcessState.Success() {
			return nil, err
		}
		return nil, fmt.Errorf("tests/run failed with exit code %d; no watch files modified", cmd.ProcessState.ExitCode())
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("trace output file missing: z-nile/%s", traceRel)
	}
	traced, err := watchmap.ParseTrace(string(raw))
	if err != nil {
		return nil, fmt.Errorf("z-nile/%s: %v", traceRel, err)
	}
	for _, spec := range specs {
		if _, ok := traced[spec]; !ok {
			return nil, fmt.Errorf("missing trace record for spec: %s", spec)
		}
	}
	return traced, nil
}

var commandFileRe = regexp.MustCompile(`^z-nile/engine/cmd/([0-9A-Za-z-]+)\.luau$`)

// plan is the new text of each watch file that changes. Since c0524 the tree has no z-nile/engine or z-nile/lib Luau: the
// graph is the Luau that remains (z-nile/tests/lib), and with no engine the rewrite writes no engine lines.
func plan(root string, targets []target, traced map[string][]string) (map[string]string, error) {
	graph, err := watchmap.BuildGraph(root, []string{"z-nile/engine", "z-nile/lib", "z-nile/tests/lib"})
	if err != nil {
		return nil, err
	}
	engine := watchmap.ListLuau(root, "z-nile/engine")
	engineSet, closures := map[string]bool{}, map[string][]string{}
	for _, file := range engine {
		engineSet[file] = true
		if m := commandFileRe.FindStringSubmatch(file); m != nil {
			if closure, ok := watchmap.CommandClosure(graph, m[1]); ok {
				closures[m[1]] = closure
			}
		}
	}
	core := watchmap.CoreClosure(graph)
	var registry *projects.Registry
	if reg, err := projects.Load(root); err == nil { // without a registry the shared pins are z-nile's own, as in the original
		registry = &reg
	}
	out := map[string]string{}
	for _, t := range targets {
		var commands, quoted []string
		for _, spec := range t.specs {
			commands = append(commands, traced[spec]...)
			raw, err := os.ReadFile(filepath.Join(root, spec))
			if err != nil {
				return nil, err
			}
			text := string(raw)
			quoted = append(quoted, watchmap.EngineRefs(text, engineSet)...)
			for _, lit := range watchmap.PathLiterals(text) {
				if lit != spec && guardutil.IsFile(filepath.Join(root, lit)) {
					quoted = append(quoted, lit)
				}
			}
		}
		commands = watchmap.Unique(commands)
		slices.Sort(commands)
		paths, err := watchmap.RewriteTraced(watchmap.TracedWatch{
			WatchPath: t.path, SpecPath: t.specs[0], CurrentPaths: t.current, TracedCommands: commands, CoreClosure: core,
			EngineClosures: closures, AllEngineFiles: engine, Quoted: quoted, Registry: registry,
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %v", t.path, err)
		}
		before, err := os.ReadFile(filepath.Join(root, t.path))
		if err != nil {
			return nil, err
		}
		if after := watchmap.Render(paths); after != string(before) {
			out[t.path] = after
		}
	}
	return out, nil
}
