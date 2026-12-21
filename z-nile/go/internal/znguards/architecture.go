package znguards

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var requireCallRe = regexp.MustCompile(`require\(\s*["']([^"']+)["']`)

// CheckArchitecture verifies that every .luau file under z-nile/ (excluding .tracker, .trackers, .cache) and scripts/
// starts with --!strict, and that every non-comment, non-string require(...) under z-nile/tests/ resolves.
func CheckArchitecture(repoRoot string) []string {
	var problems []string
	znRoot := filepath.Join(repoRoot, "z-nile")

	// 1. Every .luau file under z-nile/ and scripts/ must start with --!strict.
	var strictFiles []string
	walkLuauStrict(repoRoot, filepath.Join(repoRoot, "scripts"), &strictFiles)
	if entries, err := os.ReadDir(znRoot); err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if name == ".tracker" || name == ".trackers" || name == ".cache" {
				continue
			}
			full := filepath.Join(znRoot, name)
			if entry.IsDir() {
				walkLuauStrict(repoRoot, full, &strictFiles)
			} else if strings.HasSuffix(name, ".luau") {
				rel, _ := filepath.Rel(znRoot, full)
				strictFiles = append(strictFiles, filepath.ToSlash(rel))
			}
		}
	}
	sort.Strings(strictFiles)
	for _, rel := range strictFiles {
		abs := filepath.Join(znRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: read error: %v", rel, err))
			continue
		}
		if !strings.HasPrefix(string(raw), "--!strict") {
			problems = append(problems, fmt.Sprintf("%s: missing leading --!strict", rel))
		}
	}

	// 2. Every require(...) under z-nile/tests/ must resolve.
	var testFiles []string
	testsDir := filepath.Join(znRoot, "tests")
	if info, err := os.Stat(testsDir); err == nil && info.IsDir() {
		walkLuauStrict(repoRoot, testsDir, &testFiles)
	}
	sort.Strings(testFiles)
	aliasCache := make(map[string]map[string]string)
	rcErrSeen := make(map[string]string)
	for _, rel := range testFiles {
		abs := filepath.Join(znRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: read error: %v", rel, err))
			continue
		}
		stripped := stripLuauCommentsAndStrings(string(raw))
		for _, m := range requireCallRe.FindAllStringSubmatch(stripped, -1) {
			spec := m[1]
			ok, rerr := resolveLuauRequire(abs, spec, aliasCache, rcErrSeen)
			if rerr != "" {
				problems = append(problems, fmt.Sprintf("%s: %s", rel, rerr))
			} else if !ok {
				problems = append(problems, fmt.Sprintf("%s: require(%q) does not resolve", rel, spec))
			}
		}
	}
	sort.Strings(problems)
	return problems
}

func walkLuauStrict(repoRoot, dir string, out *[]string) {
	znRoot := filepath.Join(repoRoot, "z-nile")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		full := filepath.Join(dir, name)
		if entry.IsDir() {
			walkLuauStrict(repoRoot, full, out)
			continue
		}
		if strings.HasSuffix(name, ".luau") {
			rel, err := filepath.Rel(znRoot, full)
			if err != nil {
				rel = full
			}
			*out = append(*out, filepath.ToSlash(rel))
		}
	}
}

// stripLuauCommentsAndStrings removes Luau comments (line and block) while preserving string literals inside
// require("...") calls and blanking out non-require string contents? Actually match graph.luau's stripComments:
// comments are removed and strings are preserved (except require(...) inside comments is removed).
func stripLuauCommentsAndStrings(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	i := 0
	n := len(src)
	for i < n {
		c := src[i]
		// Comments
		if c == '-' && i+1 < n && src[i+1] == '-' {
			i += 2
			if i < n && src[i] == '[' {
				j := i + 1
				eqs := 0
				for j < n && src[j] == '=' {
					eqs++
					j++
				}
				if j < n && src[j] == '[' {
					closing := "]" + strings.Repeat("=", eqs) + "]"
					if idx := strings.Index(src[j+1:], closing); idx >= 0 {
						i = j + 1 + idx + len(closing)
						b.WriteByte(' ')
						continue
					}
					return b.String()
				}
			}
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		// Long bracket strings: blank content so quoted require("...") text is ignored.
		if c == '[' {
			j := i + 1
			eqs := 0
			for j < n && src[j] == '=' {
				eqs++
				j++
			}
			if j < n && src[j] == '[' {
				closing := "]" + strings.Repeat("=", eqs) + "]"
				if idx := strings.Index(src[j+1:], closing); idx >= 0 {
					i = j + 1 + idx + len(closing)
					b.WriteString(`""`)
					continue
				}
				return b.String()
			}
		}
		// Keep require("...") literals intact; blank other quoted strings so prose mentions of require(...) are ignored.
		if c == '"' || c == '\'' || c == '`' {
			quote := c
			// Check if immediately preceded by `require(` (with optional spaces).
			tail := strings.TrimRight(b.String(), " \t\n\r")
			keep := quote != '`' && strings.HasSuffix(tail, "require(")
			b.WriteByte(quote)
			i++
			for i < n {
				ch := src[i]
				if ch == '\\' && i+1 < n {
					if keep {
						b.WriteByte(ch)
						b.WriteByte(src[i+1])
					}
					i += 2
					continue
				}
				if ch == quote {
					b.WriteByte(quote)
					i++
					break
				}
				if keep {
					b.WriteByte(ch)
				}
				i++
			}
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func loadAliasesForDir(dir string, cache map[string]map[string]string, rcErrSeen map[string]string) (map[string]string, string) {
	// Walk from filesystem root down to dir, merging .luaurc aliases (nearer wins).
	abs, err := filepath.Abs(dir)
	if err != nil {
		return map[string]string{}, fmt.Sprintf("abs %s: %v", dir, err)
	}
	if cached, ok := cache[abs]; ok {
		return cached, rcErrSeen[abs]
	}
	var chain []string
	cur := abs
	for {
		chain = append(chain, cur)
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	aliases := make(map[string]string)
	for i := len(chain) - 1; i >= 0; i-- {
		rcDir := chain[i]
		rcPath := filepath.Join(rcDir, ".luaurc")
		raw, err := os.ReadFile(rcPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			msg := fmt.Sprintf("read %s: %v", rcPath, err)
			rcErrSeen[abs] = msg
			cache[abs] = aliases
			return aliases, msg
		}
		var cfg struct {
			Aliases map[string]string `json:"aliases"`
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			msg := fmt.Sprintf("parse %s: %v", rcPath, err)
			rcErrSeen[abs] = msg
			cache[abs] = aliases
			return aliases, msg
		}
		for k, v := range cfg.Aliases {
			target := v
			if strings.HasPrefix(target, "~") {
				if home, herr := os.UserHomeDir(); herr == nil {
					target = home + strings.TrimPrefix(target, "~")
				}
			} else if !filepath.IsAbs(target) {
				target = filepath.Join(rcDir, filepath.FromSlash(target))
			}
			aliases[strings.ToLower(k)] = filepath.Clean(target)
		}
	}
	cache[abs] = aliases
	return aliases, ""
}

func resolveLuauRequire(fileAbs, spec string, aliasCache map[string]map[string]string, rcErrSeen map[string]string) (bool, string) {
	if strings.HasPrefix(spec, "@lune/") {
		return true, ""
	}
	dir := filepath.Dir(fileAbs)
	isInit := filepath.Base(fileAbs) == "init.luau"

	var base string
	switch {
	case strings.HasPrefix(spec, "./"), strings.HasPrefix(spec, "../"):
		relBase := dir
		if isInit {
			relBase = filepath.Dir(dir)
		}
		base = filepath.Join(relBase, filepath.FromSlash(spec))
	case spec == "@self" || strings.HasPrefix(spec, "@self/"):
		// Match Luau and z-nile/tests/lib/graph.luau: @self on foo.luau resolves under foo/, on init.luau under dir/.
		selfDir := dir
		if !isInit {
			selfDir = strings.TrimSuffix(fileAbs, ".luau")
		}
		base = filepath.Join(selfDir, filepath.FromSlash(strings.TrimPrefix(spec, "@self")))
	case strings.HasPrefix(spec, "@"):
		aliases, rerr := loadAliasesForDir(dir, aliasCache, rcErrSeen)
		if rerr != "" {
			return false, rerr
		}
		rest := strings.TrimPrefix(spec, "@")
		alias, sub, hasSub := strings.Cut(rest, "/")
		target, ok := aliases[strings.ToLower(alias)]
		if !ok {
			return false, ""
		}
		// Ensure alias targets stay sensible for @lune typedefs (which may be absent in CI).
		if strings.ToLower(alias) == "lune" {
			return true, ""
		}
		if hasSub {
			base = filepath.Join(target, filepath.FromSlash(sub))
		} else {
			base = target
		}
	default:
		return false, ""
	}
	for _, cand := range []string{base + ".luau", filepath.Join(base, "init.luau")} {
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return true, ""
		}
	}
	return false, ""
}
