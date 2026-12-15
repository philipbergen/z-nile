package gostatus

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/projects"
)

// Load reads the repository at root and analyzes it. An empty baseRef tries origin/main, then HEAD, then no base; a named
// one that cannot be read is an error.
func Load(ctx context.Context, root, baseRef string) (AnalysisResult, error) {
	return LoadEnv(ctx, os.Environ(), root, baseRef)
}

// LoadEnv is Load with the environment its git runs in.
func LoadEnv(ctx context.Context, environ []string, root, baseRef string) (AnalysisResult, error) {
	reg, err := projects.Load(root)
	if err != nil {
		return AnalysisResult{}, err
	}
	in := AnalysisInput{
		Registry:     reg,
		Files:        map[string]string{},
		TrackerMeta:  map[string]TrackerMeta{},
		HasBoundedPl: guardutil.IsFile(filepath.Join(root, "z-nile/lib/bounded.pl")),
	}
	base := aliases(root, ".", nil)
	in.AliasesByHome = map[string]map[string]string{".": base}
	dirs := []string{"z-nile", "scripts"}
	for _, p := range reg.Projects {
		switch p.Home {
		case ".":
			dirs = append(dirs, "tests")
		case "z-nile":
			in.AliasesByHome[p.Home] = aliases(root, p.Home, base)
		default:
			in.AliasesByHome[p.Home] = aliases(root, p.Home, base)
			dirs = append(dirs, p.Home+"/tests", p.Home+"/scripts")
		}
		dirs = append(dirs, p.Root)
	}
	for _, dir := range dirs {
		if err := readLuau(root, dir, in.Files); err != nil {
			return AnalysisResult{}, err
		}
	}
	if text, err := os.ReadFile(filepath.Join(root, goCommands)); err == nil {
		in.Files[goCommands] = string(text)
	} else if !os.IsNotExist(err) {
		return AnalysisResult{}, err
	}
	for _, p := range reg.Projects {
		for _, kind := range []string{"issues", "rafts"} {
			if err := readMetas(root, p.Root+"/"+kind, in.TrackerMeta); err != nil {
				return AnalysisResult{}, err
			}
		}
	}
	if in.BaseEngineFiles, err = baseFiles(ctx, environ, root, baseRef, reg); err != nil {
		return AnalysisResult{}, err
	}
	return Analyze(in), nil
}

// aliases is the alias map of dir's .luaurc over the one above it. A file that does not parse adds none, as in Lune.
func aliases(root, dir string, above map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range above {
		out[k] = v
	}
	text, err := os.ReadFile(filepath.Join(root, dir, ".luaurc"))
	if err != nil {
		return out
	}
	var cfg struct {
		Aliases map[string]any `json:"aliases"`
	}
	if json.Unmarshal(text, &cfg) != nil {
		return out
	}
	for name, v := range cfg.Aliases {
		if to, ok := v.(string); ok && !strings.HasPrefix(to, "~") {
			out[strings.ToLower(name)] = normalize(dir + "/" + to)
		}
	}
	return out
}

// readLuau reads every .luau file under dir, caches, git's folder and worktrees apart.
func readLuau(root, dir string, out map[string]string) error {
	full := filepath.Join(root, dir)
	if !guardutil.IsDir(full) {
		return nil
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if name == ".cache" || name == ".git" || name == ".worktree" {
			continue
		}
		child := dir + "/" + name
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 && guardutil.IsDir(filepath.Join(root, child)) {
			if err := readLuau(root, child, out); err != nil {
				return err
			}
		} else if isLuau(name) {
			text, err := os.ReadFile(filepath.Join(root, child))
			if err != nil {
				return err
			}
			out[child] = string(text)
		}
	}
	return nil
}

var itemID = regexp.MustCompile(`^[fdcR]\d{4}$`)

// readMetas reads the plan of every item under dir, its active and done folders included.
func readMetas(root, dir string, out map[string]TrackerMeta) error {
	full := filepath.Join(root, dir)
	if !guardutil.IsDir(full) {
		return nil
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name, sub := e.Name(), dir+"/"+e.Name()
		doc := filepath.Join(root, sub, name+".md")
		switch {
		case !guardutil.IsDir(filepath.Join(root, sub)):
		case name == "active" || name == "done":
			if err := readMetas(root, sub, out); err != nil {
				return err
			}
		case itemID.MatchString(name) && guardutil.IsFile(doc):
			text, err := os.ReadFile(doc)
			if err != nil {
				return err
			}
			out[sub] = ParseTrackerDocMeta(string(text))
		}
	}
	return nil
}

// baseFiles is the engine Luau the base commit had.
func baseFiles(ctx context.Context, environ []string, root, ref string, reg projects.Registry) (map[string]bool, error) {
	out := map[string]bool{}
	named := ref != ""
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		if named {
			return nil, fmt.Errorf("cannot read base %s: %s is not a git checkout", ref, root)
		}
		return out, nil
	}
	if !named {
		i := slices.IndexFunc([]string{"origin/main", "HEAD"}, func(r string) bool {
			_, _, code, err := cli.GitRun(ctx, root, environ, "rev-parse", "--verify", "--quiet", r)
			return err == nil && code == 0
		})
		if i < 0 {
			return out, nil
		}
		ref = []string{"origin/main", "HEAD"}[i]
	}
	args := append([]string{"ls-tree", "-r", "--name-only", ref, "--"}, engineDirs...)
	for _, p := range reg.Projects {
		if p.Home != "." && p.Home != "z-nile" {
			args = append(args, p.Home+"/scripts")
		}
	}
	listed, stderr, code, err := cli.GitRun(ctx, root, environ, args...)
	if err != nil || code != 0 {
		if !named {
			return out, nil
		}
		if err == nil {
			err = fmt.Errorf("%s", strings.TrimSpace(stderr))
		}
		return nil, fmt.Errorf("cannot read base %s: %w", ref, err)
	}
	for _, line := range strings.Split(listed, "\n") {
		if isLuau(line) {
			out[line] = true
		}
	}
	return out, nil
}
