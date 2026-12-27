// Package tributarydesc implements the `./zn tributary-describe` CLI command and non-blocking refresh trigger.
package tributarydesc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/modelstep"
	"znile/internal/projects"
	td "znile/internal/tributarydesc"
)

// Usage is the command-line usage banner for tributary-describe.
const Usage = "usage: ./zn tributary-describe [--project <name>] [--tributary <name>] [--refresh] [--force] [--quiet] [--cli <name>] [--json]"

// Options lets tests replace the model runner; nil uses modelstep.Drive.
type Options struct {
	DriveFn func(context.Context, modelstep.DriveRequest) modelstep.Driven
	Now     func() time.Time
}

type flags struct {
	project   string
	tributary string
	cliName   string
	refresh   bool
	force     bool
	quiet     bool
	jsonOut   bool
	help      bool
	detach    bool
	repo      string
}

func parseArgs(args []string) (flags, error) {
	var f flags
	seen := make(map[string]bool)
	takeVal := func(name string, i *int) (string, error) {
		if seen[name] {
			return "", fmt.Errorf("duplicate %s flag\n%s", name, Usage)
		}
		if *i+1 >= len(args) || args[*i+1] == "" || strings.HasPrefix(args[*i+1], "-") {
			return "", fmt.Errorf("%s requires a value\n%s", name, Usage)
		}
		seen[name] = true
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			f.help = true
			return f, nil
		case "--refresh":
			f.refresh = true
		case "--force":
			f.force = true
		case "--quiet":
			f.quiet = true
		case "--json":
			f.jsonOut = true
		case "--detach":
			f.detach = true
		case "--project":
			v, err := takeVal("--project", &i)
			if err != nil {
				return f, err
			}
			f.project = v
		case "--tributary":
			v, err := takeVal("--tributary", &i)
			if err != nil {
				return f, err
			}
			f.tributary = v
		case "--cli":
			v, err := takeVal("--cli", &i)
			if err != nil {
				return f, err
			}
			f.cliName = v
		case "--repo":
			v, err := takeVal("--repo", &i)
			if err != nil {
				return f, err
			}
			f.repo = v
		default:
			if strings.HasPrefix(args[i], "-") {
				return f, fmt.Errorf("unknown flag %s\n%s", args[i], Usage)
			}
			return f, fmt.Errorf("unexpected argument %s\n%s", args[i], Usage)
		}
	}
	if f.detach && (f.project == "" || f.tributary == "") {
		return f, fmt.Errorf("--detach requires --project and --tributary\n%s", Usage)
	}
	return f, nil
}

type jsonEntry struct {
	SchemaVersion int       `json:"schema_version"`
	Project       string    `json:"project"`
	Tributary     string    `json:"tributary"`
	Purpose       string    `json:"purpose"`
	InputHash     string    `json:"input_hash"`
	GeneratedAt   string    `json:"generated_at"`
	Model         string    `json:"model"`
	Cached        bool      `json:"cached"`
	Counts        td.Counts `json:"counts"`
	Description   string    `json:"description"`
}

// Run executes `zn tributary-describe` with default options.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	return RunWithOptions(ctx, env, args, Options{})
}

// RunWithOptions executes `zn tributary-describe` using opts for test injection.
func RunWithOptions(ctx context.Context, env guardutil.Env, args []string, opts Options) int {
	e := env.Normalized()
	f, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
		return 1
	}
	if f.help {
		fmt.Fprintln(e.Stdout, Usage)
		return 0
	}
	if f.detach {
		repoDir := f.repo
		if repoDir == "" {
			repoDir = e.RepoRoot
		}
		if err := RunDetach(f.project, f.tributary, repoDir, e.Environ); err != nil {
			fmt.Fprintf(e.Stderr, "tributary-describe: detach: %v\n", err)
			return 1
		}
		return 0
	}
	if f.repo != "" {
		e.RepoRoot = f.repo
	}

	reg, err := projects.Load(e.RepoRoot)
	if err != nil {
		fmt.Fprintf(e.Stderr, "tributary-describe: %v\n", err)
		return 1
	}
	flagOpts := map[string][]string{}
	if f.project != "" {
		flagOpts["--project"] = []string{f.project}
	}
	onlyRoot, scoped, err := cli.ListedRoot(e.RepoRoot, e.Environ, flagOpts, reg)
	if err != nil {
		fmt.Fprintf(e.Stderr, "tributary-describe: %v\n%s\n", err, Usage)
		return 1
	}

	if f.tributary != "" {
		if err := td.ValidateName(f.tributary); err != nil {
			fmt.Fprintf(e.Stderr, "tributary-describe: --tributary: %v\n", err)
			return 1
		}
	}

	selectedProjects := reg.Projects
	if scoped {
		selectedProjects = nil
		for _, p := range reg.Projects {
			if p.Root == onlyRoot {
				selectedProjects = append(selectedProjects, p)
				break
			}
		}
	}

	mainRoot, err := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
	if err != nil || mainRoot == "" {
		mainRoot = e.RepoRoot
	}
	cacheBase := filepath.Join(mainRoot, filepath.FromSlash(td.CacheDirRel))

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	var inputs []td.TributaryInput
	for _, p := range selectedProjects {
		if err := td.ValidateName(p.Name); err != nil {
			fmt.Fprintf(e.Stderr, "tributary-describe: project %q: %v\n", p.Name, err)
			return 1
		}
		list, skip, err := collectProject(e.RepoRoot, p, f.project != "", scoped, f.tributary)
		if err != nil {
			fmt.Fprintf(e.Stderr, "tributary-describe: %v\n", err)
			return 1
		}
		if skip {
			continue
		}
		inputs = append(inputs, list...)
	}

	if f.tributary != "" && len(inputs) == 0 {
		fmt.Fprintf(e.Stderr, "tributary-describe: tributary %q is not defined in tributaries.toml\n", f.tributary)
		return 1
	}

	type result struct {
		entry  td.CacheEntry
		cached bool
	}
	results := make([]result, 0, len(inputs))

	for _, in := range inputs {
		inputHash, err := td.InputHash(in)
		if err != nil {
			fmt.Fprintf(e.Stderr, "tributary-describe: %s/%s: %v\n", in.Project, in.Name, err)
			return 1
		}
		cachedEntry, err := readCache(cacheBase, in.Project, in.Name)
		if err != nil {
			if errors.Is(err, errSymlink) {
				fmt.Fprintf(e.Stderr, "tributary-describe: %s/%s: %v\n", in.Project, in.Name, err)
				return 1
			}
			// Corrupt JSON cache entry recovers on valid generation.
			cachedEntry = nil
		}
		if !td.ShouldRegenerate(cachedEntry, inputHash, f.force) {
			results = append(results, result{entry: *cachedEntry, cached: true})
			continue
		}

		unlock, locked, lerr := acquireLock(cacheBase, in.Project, in.Name, nowFn())
		if lerr != nil {
			fmt.Fprintf(e.Stderr, "tributary-describe: %s/%s: %v\n", in.Project, in.Name, lerr)
			return 1
		}
		if !locked {
			// Another worker is already generating this tributary; use existing cache if present.
			if cachedEntry != nil {
				results = append(results, result{entry: *cachedEntry, cached: true})
				continue
			}
			if f.quiet {
				continue
			}
			fmt.Fprintf(e.Stderr, "tributary-describe: %s/%s: generation already in progress\n", in.Project, in.Name)
			return 1
		}

		// Re-check cache after acquiring lock in case another process just populated it.
		if !f.force {
			if fresh, rerr := readCache(cacheBase, in.Project, in.Name); rerr == nil && !td.ShouldRegenerate(fresh, inputHash, false) {
				unlock()
				results = append(results, result{entry: *fresh, cached: true})
				continue
			}
		}

		desc, modelName, gerr := generateDescription(ctx, e, cacheBase, in, f.cliName, opts.DriveFn)
		if gerr != nil {
			unlock()
			fmt.Fprintf(e.Stderr, "tributary-describe: %s/%s: %v\n", in.Project, in.Name, gerr)
			return 1
		}
		entry := td.CacheEntry{
			SchemaVersion: td.SchemaVersion,
			Project:       in.Project,
			Tributary:     in.Name,
			Purpose:       in.Purpose,
			InputHash:     inputHash,
			GeneratedAt:   nowFn().UTC().Format(time.RFC3339),
			Model:         modelName,
			Counts:        in.Counts,
			Description:   desc,
		}
		if err := writeCache(cacheBase, entry); err != nil {
			unlock()
			fmt.Fprintf(e.Stderr, "tributary-describe: %s/%s: %v\n", in.Project, in.Name, err)
			return 1
		}
		unlock()
		results = append(results, result{entry: entry, cached: false})
	}

	if f.quiet {
		return 0
	}
	if f.jsonOut {
		out := make([]jsonEntry, 0, len(results))
		for _, r := range results {
			out = append(out, jsonEntry{
				SchemaVersion: r.entry.SchemaVersion,
				Project:       r.entry.Project,
				Tributary:     r.entry.Tributary,
				Purpose:       r.entry.Purpose,
				InputHash:     r.entry.InputHash,
				GeneratedAt:   r.entry.GeneratedAt,
				Model:         r.entry.Model,
				Cached:        r.cached,
				Counts:        r.entry.Counts,
				Description:   r.entry.Description,
			})
		}
		enc, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			fmt.Fprintf(e.Stderr, "tributary-describe: %v\n", err)
			return 1
		}
		fmt.Fprintln(e.Stdout, string(enc))
		return 0
	}
	for i, r := range results {
		if i > 0 {
			fmt.Fprintln(e.Stdout)
		}
		fmt.Fprint(e.Stdout, td.FormatText(r.entry, r.cached))
	}
	return 0
}
