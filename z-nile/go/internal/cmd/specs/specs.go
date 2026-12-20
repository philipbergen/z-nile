// Package specs is `zn specs`: the spec orchestrator between `./zn finish` and the spec runner. The gate itself starts
// `tests/run` directly. `specs run` runs the specs a finish selected and writes their passing case names to --out, a file
// in git; `specs scope` prints the one project the change set is confined to, or ALL (c0239). It ports z-nile/specs.luau.
package specs

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/trace"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/slowtier"
	"znile/internal/watchmap"
)

// CaseResult is one case of a spec file.
type CaseResult struct {
	Name string
	OK   bool
}

// Record is what the runner wrote about one spec file.
type Record struct {
	File    string
	Loaded  bool
	Cases   []CaseResult
	Detail  string
	Seconds float64
}

// ValidRecord checks a record from a results file field by field: the file lies in a .cache folder every spec may write,
// so its content is untrusted. It is false for anything that is not exactly a record for file.
func ValidRecord(raw map[string]any, file string) (*Record, bool) {
	loaded, isBool := raw["loaded"].(bool)
	cases, isList := raw["cases"].([]any)
	if empty, isObject := raw["cases"].(map[string]any); isObject && len(empty) == 0 {
		// Lune encodes an empty table as {}: a suspended spec's record (tests/lib/suspend.luau) has no cases (c0524)
		cases, isList = nil, true
	}
	if raw["file"] != file || !isBool || !isList {
		return nil, false
	}
	rec := &Record{File: file, Loaded: loaded}
	for _, c := range cases {
		m, _ := c.(map[string]any)
		name, hasName := m["name"].(string)
		ok, hasOK := m["ok"].(bool)
		if !hasName || !hasOK {
			return nil, false
		}
		rec.Cases = append(rec.Cases, CaseResult{Name: name, OK: ok})
	}
	rec.Detail, _ = raw["detail"].(string)
	if s, ok := raw["seconds"].(float64); ok && !math.IsNaN(s) {
		rec.Seconds = s
	}
	return rec, true
}

// Run is `zn specs run|scope`. It exits 2 on a bad command line, 1 on a red spec and 75 when the runner could not start
// because another suite holds its lock.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	for len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	var err error
	code := 0
	switch {
	case len(args) > 0 && args[0] == "run":
		code, err = run(ctx, e, args[1:])
	case len(args) > 0 && args[0] == "scope":
		fmt.Fprintln(e.Stdout, scope(ctx, e))
	default:
		code, err = 2, fmt.Errorf("usage: specs run|scope (see the file's header)")
	}
	if err != nil {
		fmt.Fprintf(e.Stderr, "specs: %v\n", err)
	}
	return code
}

// scope is the project the whole change set (the branch against its base, uncommitted and untracked files) is confined
// to. Any unreadable fact is ALL.
func scope(ctx context.Context, env guardutil.Env) string {
	reg, err := projects.Load(env.RepoRoot)
	if err != nil {
		return "ALL"
	}
	wm, problems := watchmap.BuildContext(env.RepoRoot, reg)
	if wm == nil || len(problems) > 0 {
		return "ALL"
	}
	return watchmap.Scope(*wm, watchmap.ChangedFiles(ctx, env.RepoRoot, env.Environ, ""))
}

// options are `specs run`'s parsed command line; files are relative to the project's home.
type options struct {
	project, out string
	all, slow    bool
	files        []string
}

func parse(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--":
			o.files = args[i+1:]
			i = len(args)
		case "--project", "--out":
			i++
			if i >= len(args) {
				return o, fmt.Errorf("%s requires a value", a)
			}
			if a == "--out" {
				o.out = args[i]
			} else {
				o.project = args[i]
			}
		case "--all":
			o.all = true
		case "--slow":
			o.slow = true
		default:
			return o, fmt.Errorf("unknown argument %s", a)
		}
	}
	if o.project == "" {
		return o, fmt.Errorf("run needs --project <name>")
	}
	return o, nil
}

func run(ctx context.Context, env guardutil.Env, args []string) (int, error) {
	o, err := parse(args)
	if err != nil {
		return 2, err
	}
	reg, err := projects.Load(env.RepoRoot)
	if err != nil {
		return 2, fmt.Errorf("cannot read the project registry: %v", err)
	}
	p, ok := reg.Named(o.project)
	if !ok {
		return 2, fmt.Errorf("no project %s in %s", o.project, projects.File)
	}
	home, prefix := filepath.Join(env.RepoRoot, p.Home), p.Home+"/"
	if p.Home == "." {
		prefix = ""
	}
	files := slices.Clone(o.files)
	if o.all || len(files) == 0 {
		files = collect(home)
	} else {
		for i, f := range files {
			files[i] = normalizeSpecArg(env.RepoRoot, home, f)
		}
	}
	slowSet := map[string]bool{}
	if o.project == "z-nile" {
		if slowSet, err = slowtier.Load(env.RepoRoot); err != nil {
			return 1, err
		}
	}
	files = slices.DeleteFunc(files, func(f string) bool { return slowSet[f] != o.slow })
	sort.Strings(files)
	if len(files) == 0 {
		return 0, record(env, o.out, prefix, files, nil)
	}
	var savedOutDir map[string][]byte
	outDir := ""
	if o.out != "" {
		outAbs := o.out
		if !filepath.IsAbs(outAbs) {
			outAbs = filepath.Join(env.RepoRoot, env.RelCwd, outAbs)
		}
		outDir = filepath.Dir(filepath.Clean(outAbs))
		cacheDir := filepath.Join(filepath.Clean(home), ".cache")
		if strings.HasPrefix(outDir, cacheDir+string(filepath.Separator)) {
			if st, serr := os.Lstat(outDir); serr == nil && st.Mode()&os.ModeSymlink != 0 {
				return 1, fmt.Errorf("specs: refusing symlinked --out directory %s", outDir)
			}
			savedOutDir = snapshotRegularFiles(outDir)
		}
	}
	records, code, err := runSpecs(ctx, env, home, files)
	if err != nil || code != 0 {
		return code, err
	}
	if len(savedOutDir) > 0 && outDir != "" {
		if rerr := restoreMissingFiles(outDir, savedOutDir); rerr != nil {
			return 1, rerr
		}
	}
	return 0, record(env, o.out, prefix, files, records)
}

func snapshotRegularFiles(dir string) map[string][]byte {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if data, rerr := os.ReadFile(filepath.Join(dir, entry.Name())); rerr == nil {
			out[entry.Name()] = data
		}
	}
	return out
}

func restoreMissingFiles(dir string, saved map[string][]byte) error {
	if st, err := os.Lstat(dir); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("specs: refusing symlinked --out directory %s", dir)
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("specs: recreate %s: %w", dir, err)
	}
	for name, data := range saved {
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			if err := fsx.ReplaceFile(p, data, 0o644); err != nil {
				return fmt.Errorf("specs: restore %s: %w", p, err)
			}
		}
	}
	return nil
}

// collect is every spec file under home's tests, relative to home.
func collect(home string) []string {
	out := []string{}
	_ = filepath.WalkDir(filepath.Join(home, "tests"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".spec.luau") {
			if rel, err := filepath.Rel(home, p); err == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
		return nil // an unreadable folder holds nothing to collect, as in the original
	})
	return out
}

// runSpecs starts the spec runner on files and reads what it recorded for each. code is 0 only when the runner passed and
// left a sound record for every file.
func runSpecs(ctx context.Context, env guardutil.Env, home string, files []string) (map[string]*Record, int, error) {
	results := filepath.Join(home, ".cache", fmt.Sprintf("spec-results-%d.json", os.Getpid()))
	if err := os.MkdirAll(filepath.Dir(results), 0o755); err != nil {
		return nil, 1, err
	}
	_ = os.Remove(results) // an earlier process of this pid may have left one; absent is the normal case
	defer func() { _ = os.Remove(results) }()
	runner := "z-nile/tests/run"
	if guardutil.IsFile(filepath.Join(home, "tests", "run.luau")) {
		runner = "tests/run"
	}
	environ := stateutil.WithEnvOverride(env.Environ, "PICKMAN_RESULTS", results)
	cmd, err := stateutil.CommandInEnv(ctx, home, environ, "lune", append([]string{"run", runner, "--"}, files...)...)
	if err != nil {
		return nil, 1, err
	}
	cmd.Stdout, cmd.Stderr, cmd.Env = env.Stdout, env.Stderr, environ
	code := 0
	if err := cmd.Run(); err != nil {
		if cmd.ProcessState == nil || cmd.ProcessState.Success() {
			return nil, 1, err // it never started, or its output could not be passed on
		}
		code = cmd.ProcessState.ExitCode()
	}
	recorded, ok := readResults(results)
	if !ok {
		fmt.Fprintln(env.Stdout, "results file missing")
		return nil, 1, nil
	}
	out := map[string]*Record{}
	for _, f := range files {
		for _, raw := range recorded {
			if raw["file"] == f {
				out[f], _ = ValidRecord(raw, f)
			}
		}
		if out[f] == nil {
			fmt.Fprintf(env.Stdout, "FAIL %s: no result for it\n", f)
			code = 1
		}
	}
	if code != 0 {
		return nil, 1, nil
	}
	return out, 0, nil
}

// readResults is the results file's records, unchecked; false when there is no such document.
func readResults(file string) ([]map[string]any, bool) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	var doc struct {
		Files []any `json:"files"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Files == nil {
		return nil, false
	}
	var out []map[string]any
	for _, f := range doc.Files {
		if m, ok := f.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, true
}

// record merges the green cases of files into out, which keeps what it says about other specs.
func record(env guardutil.Env, out, prefix string, files []string, records map[string]*Record) error {
	if out == "" {
		return nil
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(env.RepoRoot, env.RelCwd, out)
	}
	var recorded []trace.RecordedSpec
	seen := map[string]bool{}
	for _, f := range files {
		spec := trace.RecordedSpec{Spec: normalizeRel(prefix + f)}
		if rec := records[f]; rec != nil {
			for _, c := range rec.Cases {
				if c.OK {
					spec.Cases = append(spec.Cases, c.Name)
				}
			}
		}
		seen[spec.Spec] = true
		recorded = append(recorded, spec)
	}
	if text, err := os.ReadFile(out); err == nil {
		prev, _ := trace.ParseResults(string(text)) // an unreadable file is replaced whole, as in the original
		for spec, cases := range prev {
			if !seen[spec] {
				recorded = append(recorded, trace.RecordedSpec{Spec: spec, Cases: slices.Sorted(maps.Keys(cases))})
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return fsx.ReplaceFile(out, []byte(trace.RenderResults(recorded)), 0o644)
}

// normalizeSpecArg turns an absolute spec path inside repoRoot into the home-relative slash path tests/run.luau reports.
func normalizeSpecArg(repoRoot, home, f string) string {
	if !filepath.IsAbs(f) {
		return f
	}
	cleanF := filepath.Clean(f)
	cleanRoot := filepath.Clean(repoRoot)
	cleanHome := filepath.Clean(home)
	if phys, err := filepath.EvalSymlinks(cleanF); err == nil {
		cleanF = phys
	}
	if phys, err := filepath.EvalSymlinks(cleanRoot); err == nil {
		cleanRoot = phys
	}
	if phys, err := filepath.EvalSymlinks(cleanHome); err == nil {
		cleanHome = phys
	}
	if cleanF == cleanRoot || strings.HasPrefix(cleanF, cleanRoot+string(filepath.Separator)) {
		if rel, err := filepath.Rel(cleanHome, cleanF); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return f
}

// normalizeRel applies the "." and ".." segments of a relative path; a ".." that climbs above the start is kept.
func normalizeRel(path string) string {
	var out []string
	for _, seg := range strings.Split(path, "/") {
		switch {
		case seg == "" || seg == ".":
		case seg == ".." && len(out) > 0 && out[len(out)-1] != "..":
			out = out[:len(out)-1]
		default:
			out = append(out, seg)
		}
	}
	return strings.Join(out, "/")
}
