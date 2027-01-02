package watchmap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/projects"
)

// FileReader reads the checkout at root, with paths relative to it.
func FileReader(root string) Reader {
	at := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	return Reader{
		IsDir:  func(p string) bool { return isDir(root, p) },
		IsFile: func(p string) bool { return isFile(root, p) },
		ReadDir: func(p string) ([]string, error) {
			entries, err := os.ReadDir(at(p))
			names := []string{}
			for _, e := range entries {
				names = append(names, e.Name())
			}
			return names, err
		},
		ReadFile: func(p string) (string, error) {
			raw, err := os.ReadFile(at(p))
			return string(raw), err
		},
	}
}

// BuildContext reads every home's watch files. Any problem fails the whole read: the context is nil and the problems
// are named.
func BuildContext(root string, reg projects.Registry) (*Context, []string) {
	mounts, err := Mounts(FileReader(root), reg)
	if err != nil {
		return nil, []string{err.Error()}
	}
	rules := BuildRules(reg, mounts)
	watches := map[string][]string{}
	problems := []string{}
	for _, h := range rules.Homes {
		if h.Prefix == "" && h.Name != rules.RootHome {
			continue
		}
		found, why := Collect(FileReader(root), h.Prefix)
		specs := make([]string, 0, len(found))
		for spec := range found {
			specs = append(specs, spec)
		}
		sort.Strings(specs)
		for _, spec := range specs {
			paths := found[spec]
			watches[spec] = paths
			for _, bad := range Crossings(spec, paths, &reg) {
				problems = append(problems, fmt.Sprintf("%s (%s): %s belongs to another suite", FileFor(spec), spec, bad))
			}
		}
		problems = append(problems, why...)
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return &Context{Rules: rules, Watches: watches}, nil
}

// ChangedFiles is the files that differ from the merge base with base (default origin/main, else main): committed,
// staged, unstaged and untracked ones, a moved file at both its paths. A git call that fails adds nothing.
func ChangedFiles(ctx context.Context, cwd string, env []string, base string) []string {
	git := func(args ...string) string {
		out, _, code, err := runGit(ctx, cwd, env, args...)
		if err != nil || code != 0 {
			return ""
		}
		return out
	}
	if base == "" {
		base = "main"
		if git("rev-parse", "--verify", "-q", "origin/main") != "" {
			base = "origin/main"
		}
	}
	seen := map[string]bool{}
	out := []string{}
	add := func(text string) {
		for _, line := range strings.Split(text, "\n") {
			if line != "" && !seen[line] {
				seen[line] = true
				out = append(out, line)
			}
		}
	}
	if from := strings.TrimSpace(git("merge-base", "HEAD", base)); from != "" {
		add(git("diff", "--name-only", "--no-renames", from))
	}
	add(git("diff", "--name-only", "--no-renames", "HEAD"))
	add(git("ls-files", "--others", "--exclude-standard"))
	return out
}
