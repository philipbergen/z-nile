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

// CachePathsRules holds the parsed rules from z-nile/tests/lib/cachepaths.luau.
type CachePathsRules struct {
	Allowed        map[string]map[string]string
	ExternalDirs   map[string]string
	TopFiles       map[string]bool
	SharedByDesign map[string]bool
}

var (
	cacheDirPatRe   = regexp.MustCompile(`\.` + `cache/([A-Za-z0-9_-]+)`)
	goCacheDirPatRe = regexp.MustCompile(`"\.` + `cache",\s*"([A-Za-z0-9_-]+)"`)
)

// LoadCachePathsRules reads and parses z-nile/tests/lib/cachepaths.luau from repoRoot fail-closed.
func LoadCachePathsRules(repoRoot string) (CachePathsRules, error) {
	const rel = "z-nile/tests/lib/cachepaths.luau"
	raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		return CachePathsRules{}, fmt.Errorf("%s: %w", rel, err)
	}
	return ParseCachePathsRules(rel, string(raw))
}

// CachePathsRootsOf returns the covered folders for reg: scripts, z-nile, and every other project's <home>/scripts.
func CachePathsRootsOf(reg projects.Registry) []string {
	out := []string{"scripts", "z-nile"}
	for _, p := range reg.Projects {
		if p.Home != "." && p.Home != "z-nile" {
			out = append(out, p.Home+"/scripts")
		}
	}
	return out
}

// CachePathsCovers reports whether repo-relative path (with base filename name) is scanned by cache-paths.
func CachePathsCovers(path, name string) bool {
	if strings.HasSuffix(name, ".luau") || strings.HasSuffix(name, ".sh") {
		return true
	}
	return strings.HasSuffix(name, ".go") &&
		!strings.HasSuffix(name, "_test.go") &&
		strings.HasPrefix(path, "z-nile/go/") &&
		!strings.Contains(path, "/testdata/")
}

// SharedDirsFromRules derives the exempt .cache/<dir> set from allowed, externalDirs, and topFiles.
func SharedDirsFromRules(allowed map[string]map[string]string, externalDirs map[string]string, topFiles map[string]bool) map[string]bool {
	out := make(map[string]bool, len(externalDirs)+16)
	for dir := range externalDirs {
		out[dir] = true
	}
	dirDelim := map[byte]bool{'/': true, '"': true, '\'': true, '`': true, ' ': true, ')': true}
	for _, lines := range allowed {
		for line := range lines {
			for _, idx := range cacheDirPatRe.FindAllStringSubmatchIndex(line, -1) {
				dir := line[idx[2]:idx[3]]
				stop := idx[3]
				afterOK := stop == len(line) || dirDelim[line[stop]]
				tail := dir[len(dir)-1]
				if afterOK && tail != '-' && tail != '_' && !topFiles[dir] {
					out[dir] = true
				}
			}
			for _, idx := range goCacheDirPatRe.FindAllStringSubmatchIndex(line, -1) {
				dir := line[idx[2]:idx[3]]
				rest := strings.TrimLeft(line[idx[1]:], " \t")
				afterOK := len(rest) > 0 && (rest[0] == ',' || rest[0] == ')')
				tail := dir[len(dir)-1]
				if afterOK && tail != '-' && tail != '_' && !topFiles[dir] {
					out[dir] = true
				}
			}
		}
	}
	return out
}

func isCacheCommentLine(line string) bool {
	t := strings.TrimLeft(line, " \t")
	return strings.HasPrefix(t, "--") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//")
}

// ScanCachePaths checks every non-comment .cache mention in files against allowed, reporting unlisted and missing lines.
func ScanCachePaths(files map[string]string, allowed map[string]map[string]string) []string {
	var out []string
	seen := make(map[string]map[string]bool, len(files))
	for path, text := range files {
		lines := make(map[string]bool)
		seen[path] = lines
		listed := allowed[path]
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, ".cache") && !isCacheCommentLine(line) {
				trimmed := strings.TrimSpace(line)
				lines[trimmed] = true
				if listed == nil {
					out = append(out, fmt.Sprintf("%s: %s", path, trimmed))
				} else if _, ok := listed[trimmed]; !ok {
					out = append(out, fmt.Sprintf("%s: %s", path, trimmed))
				}
			}
		}
	}
	for path, lines := range allowed {
		seenPath := seen[path]
		for line := range lines {
			if seenPath == nil || !seenPath[line] {
				out = append(out, fmt.Sprintf("%s: listed but missing: %s", path, line))
			}
		}
	}
	sort.Strings(out)
	return out
}

// CheckCachePaths scans repoRoot using z-nile/tests/lib/cachepaths.luau and fails closed on parse or coverage errors.
func CheckCachePaths(repoRoot string) []string {
	rules, err := LoadCachePathsRules(repoRoot)
	if err != nil {
		return []string{fmt.Sprintf("cache-paths: failed to load rules: %v", err)}
	}
	reg, err := projects.Load(repoRoot)
	if err != nil {
		return []string{fmt.Sprintf("cache-paths: failed to load projects.toml: %v", err)}
	}
	roots := CachePathsRootsOf(reg)
	skip := map[string]bool{
		"z-nile/tests":                       true,
		"z-nile/go/internal/assets/embedded": true,
	}
	for _, p := range reg.Projects {
		skip[p.Root] = true
	}

	var problems []string
	files := make(map[string]string)
	for _, dir := range roots {
		walkCacheDir(repoRoot, dir, skip, files, &problems)
	}
	if raw, err := os.ReadFile(filepath.Join(repoRoot, "zn")); err == nil {
		files["zn"] = string(raw)
	} else if !os.IsNotExist(err) {
		problems = append(problems, fmt.Sprintf("cache-paths: read zn: %v", err))
	}

	problems = append(problems, ScanCachePaths(files, rules.Allowed)...)
	for path, lines := range rules.Allowed {
		covered := path == "zn"
		for _, dir := range roots {
			if strings.HasPrefix(path, dir+"/") {
				covered = true
				break
			}
		}
		if !covered {
			problems = append(problems, fmt.Sprintf("%s: ALLOWED path is outside covered roots", path))
		}
		for line, why := range lines {
			if strings.TrimSpace(why) == "" {
				problems = append(problems, fmt.Sprintf("%s: ALLOWED entry lacks reason: %s", path, line))
			}
			if !strings.Contains(line, ".cache") {
				problems = append(problems, fmt.Sprintf("%s: ALLOWED entry does not name .cache: %s", path, line))
			}
		}
	}
	sort.Strings(problems)
	return problems
}

func walkCacheDir(repoRoot, dir string, skip map[string]bool, out map[string]string, problems *[]string) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(dir))
	entries, err := os.ReadDir(abs)
	if err != nil {
		if !os.IsNotExist(err) {
			*problems = append(*problems, fmt.Sprintf("cache-paths: read dir %s: %v", dir, err))
		}
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		rel := dir + "/" + name
		if skip[rel] || name == ".cache" {
			continue
		}
		if entry.IsDir() {
			walkCacheDir(repoRoot, rel, skip, out, problems)
			continue
		}
		if CachePathsCovers(rel, name) {
			raw, err := os.ReadFile(filepath.Join(abs, name))
			if err != nil {
				*problems = append(*problems, fmt.Sprintf("cache-paths: read %s: %v", rel, err))
				continue
			}
			out[rel] = string(raw)
		}
	}
}
