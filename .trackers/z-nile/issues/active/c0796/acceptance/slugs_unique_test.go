package c0796_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	itemStemRe = regexp.MustCompile(`^[cdfrR]\d+$`)
	slugLineRe = regexp.MustCompile(`(?m)^slug:\s*(.+?)\s*$`)
)

func TestNoDuplicateTrackerSlugs(t *testing.T) {
	repoRoot := findRepoRoot(t)
	roots, err := filepath.Glob(filepath.Join(repoRoot, ".trackers", "*"))
	if err != nil {
		t.Fatalf("glob .trackers/*: %v", err)
	}
	sort.Strings(roots)

	for _, kind := range []string{"issues", "rafts"} {
		seen := map[string][]string{}
		for _, root := range roots {
			base := filepath.Join(root, kind)
			info, err := os.Stat(base)
			if err != nil || !info.IsDir() {
				continue
			}
			err = filepath.WalkDir(base, func(path string, d os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
					return nil
				}
				stem := strings.TrimSuffix(d.Name(), ".md")
				if !itemStemRe.MatchString(stem) {
					return nil
				}
				if filepath.Base(filepath.Dir(path)) != stem {
					return nil
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				m := slugLineRe.FindSubmatch(data)
				if m == nil {
					return nil
				}
				slug := strings.TrimSpace(string(m[1]))
				if slug == "" {
					return nil
				}
				rel, err := filepath.Rel(repoRoot, path)
				if err != nil {
					rel = path
				}
				seen[slug] = append(seen[slug], filepath.ToSlash(rel))
				return nil
			})
			if err != nil {
				t.Fatalf("walk %s: %v", base, err)
			}
		}

		var dups []string
		for slug, paths := range seen {
			if len(paths) > 1 {
				sort.Strings(paths)
				dups = append(dups, slug+": "+strings.Join(paths, ", "))
			}
		}
		sort.Strings(dups)
		if len(dups) > 0 {
			t.Errorf("duplicate %s slugs found (%d):\n%s", kind, len(dups), strings.Join(dups, "\n"))
		}
	}
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_REPO_ROOT"); root != "" {
		return root
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".trackers")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root containing .trackers from %s", dir)
		}
		dir = parent
	}
}
