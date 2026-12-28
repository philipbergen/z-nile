// Package conflicts detects unmerged index paths and whole merge-conflict markers in working files.
package conflicts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/skills"
	"znile/internal/projects"
)

// Recovery is the plain-git resolution instruction included in every refusal.
const Recovery = "resolve with plain git (edit the file or git checkout --ours/--theirs, then git add and git commit); a conflict that reached main lands its fix by a pull request made with plain git and gh, since zn refuses until then"

// GitEnvVars lists inherited git location variables that mark a redirected checkout.
var GitEnvVars = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"}

// MarkerHit identifies one file containing a whole merge conflict and its 1-based opener line.
type MarkerHit struct {
	Path string
	Line int
}

// MarkerLine returns the 1-based line number of the first line starting with "<<<<<<< " followed later by ">>>>>>> ", or 0.
func MarkerLine(text string) int {
	opener := 0
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if opener == 0 {
			if strings.HasPrefix(line, "<<<<<<< ") {
				opener = i + 1
			}
			continue
		}
		if strings.HasPrefix(line, ">>>>>>> ") {
			return opener
		}
	}
	return 0
}

// OutsideRepo reports whether top lacks a .git entry and env contains none of GitEnvVars.
func OutsideRepo(top string, env []string) bool {
	if env == nil {
		env = os.Environ()
	}
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		for _, g := range GitEnvVars {
			if key == g {
				return false
			}
		}
	}
	if top == "" {
		top = "."
	}
	_, err := os.Lstat(filepath.Join(top, ".git"))
	return errors.Is(err, os.ErrNotExist)
}

// Folders returns deduplicated, sorted project roots and skills folders derived from projects.Load and skills.Folders.
func Folders(top string) ([]string, error) {
	reg, err := projects.Load(top)
	if err != nil {
		return nil, err
	}
	roots := reg.Roots()
	if len(roots) == 0 {
		return nil, fmt.Errorf("%s: no project roots", projects.File)
	}
	seen := make(map[string]bool, len(roots)+len(roots))
	out := make([]string, 0, len(roots)+len(roots))
	for _, r := range roots {
		if r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, f := range skills.Folders(reg) {
		if f.Path != "" && !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f.Path)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Unmerged returns sorted paths from `git diff --name-only --diff-filter=U` at top, failing closed on error.
func Unmerged(ctx context.Context, top string, env []string) ([]string, error) {
	stdout, stderr, code, err := cli.GitRun(ctx, top, env, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, fmt.Errorf("git diff --name-only --diff-filter=U: %w", err)
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = fmt.Sprintf("exit %d", code)
		}
		return nil, fmt.Errorf("git diff --name-only --diff-filter=U failed: %s", msg)
	}
	seen := make(map[string]bool)
	var out []string
	for _, line := range strings.Split(stdout, "\n") {
		p := strings.TrimSuffix(line, "\r")
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Marked scans folders in top with git grep and returns sorted MarkerHit entries for working files with whole conflicts.
func Marked(ctx context.Context, top string, env []string, folders []string) ([]MarkerHit, error) {
	if len(folders) == 0 {
		return nil, fmt.Errorf("conflict scan: empty folder list")
	}
	args := make([]string, 0, 9+len(folders))
	args = append(args, "grep", "--untracked", "--exclude-standard", "-l", "-I", "-e", "^<<<<<<< ", "--")
	args = append(args, folders...)
	stdout, stderr, code, err := cli.GitRun(ctx, top, env, args...)
	if code == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("git grep conflict markers: %w", err)
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = fmt.Sprintf("exit %d", code)
		}
		return nil, fmt.Errorf("git grep conflict markers failed: %s", msg)
	}
	base := top
	if base == "" {
		base = "."
	}
	seen := make(map[string]bool)
	var hits []MarkerHit
	for _, line := range strings.Split(stdout, "\n") {
		rel := strings.TrimSuffix(line, "\r")
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		data, rerr := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
		if rerr != nil {
			return nil, fmt.Errorf("read %s for conflict markers: %w", rel, rerr)
		}
		if ln := MarkerLine(string(data)); ln > 0 {
			hits = append(hits, MarkerHit{Path: rel, Line: ln})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Path != hits[j].Path {
			return hits[i].Path < hits[j].Path
		}
		return hits[i].Line < hits[j].Line
	})
	return hits, nil
}

// Refusal checks top for unmerged paths, unreadable registry, and whole conflict markers, returning "" when clean or outside a repo.
func Refusal(ctx context.Context, top string, env []string, tool string) string {
	if OutsideRepo(top, env) {
		return ""
	}
	unmerged, err := Unmerged(ctx, top, env)
	if err != nil {
		return fmt.Sprintf("%s refused: %v; %s", tool, err, Recovery)
	}
	if len(unmerged) > 0 {
		return fmt.Sprintf("%s refused: unmerged paths: %s; %s", tool, strings.Join(unmerged, ", "), Recovery)
	}
	folders, err := Folders(top)
	if err != nil {
		return fmt.Sprintf("%s refused: %v; %s", tool, err, Recovery)
	}
	hits, err := Marked(ctx, top, env, folders)
	if err != nil {
		return fmt.Sprintf("%s refused: %v; %s", tool, err, Recovery)
	}
	if len(hits) > 0 {
		parts := make([]string, len(hits))
		for i, h := range hits {
			parts[i] = fmt.Sprintf("%s:%d", h.Path, h.Line)
		}
		return fmt.Sprintf("%s refused: merge conflict markers in %s; %s", tool, strings.Join(parts, ", "), Recovery)
	}
	return ""
}
