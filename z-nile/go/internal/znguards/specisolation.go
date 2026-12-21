package znguards

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"znile/internal/projects"
)

var specCacheDirRe = regexp.MustCompile(`\.` + `cache/([A-Za-z0-9_-]+)`)

// DefaultSharedCacheDirs is the baseline exempt set used when SharedDirs is called directly without loaded rules.
var DefaultSharedCacheDirs = map[string]bool{
	"sim":          true,
	"tests-run":    true,
	"zn":           true,
	"bin":          true,
	"dispatch":     true,
	"watch-net":    true,
	"live":         true,
	"app" + "rove": true,
	"plumbing":     true,
	"evals":        true,
	"work":         true,
	"nohooks":      true,
	"gh-none":      true,
}

// SharedDirs reports sorted "<dir> used by <fileA>, <fileB>" lines for non-exempt .cache/<dir> used by 2+ files.
func SharedDirs(texts map[string]string) []string {
	return SharedDirsWithExempt(texts, DefaultSharedCacheDirs)
}

// SharedDirsWithExempt reports sorted "<dir> used by <fileA>, <fileB>" lines using exempt as the ignored dir set.
func SharedDirsWithExempt(texts map[string]string, exempt map[string]bool) []string {
	users := make(map[string]map[string]bool)
	for path, text := range texts {
		for _, m := range specCacheDirRe.FindAllStringSubmatch(text, -1) {
			dir := m[1]
			if exempt != nil && exempt[dir] {
				continue
			}
			if users[dir] == nil {
				users[dir] = make(map[string]bool)
			}
			users[dir][path] = true
		}
	}
	var out []string
	for dir, files := range users {
		if len(files) < 2 {
			continue
		}
		list := make([]string, 0, len(files))
		for f := range files {
			list = append(list, f)
		}
		sort.Strings(list)
		out = append(out, fmt.Sprintf("%s used by %s", dir, strings.Join(list, ", ")))
	}
	sort.Strings(out)
	return out
}

// CheckSpecIsolation scans all registered project homes' tests/ trees (purely registry-driven, never hardcoding
// any game name) and returns sorted collision lines for shared .cache/<dir> fixture directories.
func CheckSpecIsolation(repoRoot string) []string {
	reg, err := projects.Load(repoRoot)
	if err != nil {
		return []string{fmt.Sprintf("spec-isolation: failed to load projects.toml: %v", err)}
	}
	exempt := DefaultSharedCacheDirs
	cpPath := filepath.Join(repoRoot, "z-nile", "tests", "lib", "cachepaths.luau")
	if isFile(cpPath) {
		rules, err := LoadCachePathsRules(repoRoot)
		if err != nil {
			return []string{fmt.Sprintf("spec-isolation: failed to load cachepaths.luau: %v", err)}
		}
		exempt = rules.SharedByDesign
	}
	var readProblems []string
	texts := make(map[string]string)
	seenDirs := make(map[string]bool)
	for _, p := range reg.Projects {
		dir := filepath.Join(repoRoot, "tests")
		if p.Home != "." && p.Home != "" {
			dir = filepath.Join(repoRoot, filepath.FromSlash(p.Home), "tests")
		}
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		collectSpecs(repoRoot, dir, texts, &readProblems)
	}
	problems := SharedDirsWithExempt(texts, exempt)
	problems = append(readProblems, problems...)
	return problems
}

func collectSpecs(repoRoot, dir string, out map[string]string, problems *[]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			*problems = append(*problems, fmt.Sprintf("spec-isolation: read dir %s: %v", dir, err))
		}
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		full := filepath.Join(dir, name)
		if entry.IsDir() {
			collectSpecs(repoRoot, full, out, problems)
			continue
		}
		if strings.HasSuffix(name, ".spec.luau") {
			raw, err := os.ReadFile(full)
			if err != nil {
				*problems = append(*problems, fmt.Sprintf("spec-isolation: read %s: %v", full, err))
				continue
			}
			rel, err := filepath.Rel(repoRoot, full)
			if err != nil {
				rel = full
			}
			out[filepath.ToSlash(rel)] = string(raw)
		}
	}
}
