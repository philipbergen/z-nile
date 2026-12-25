// Package lessonareas parses and merges z-nile/lesson-areas.md for path-based lesson selection.
package lessonareas

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// File is the repository-relative path of the committed lesson area table.
const File = "z-nile/lesson-areas.md"

// Table holds the parsed contents of z-nile/lesson-areas.md.
type Table struct {
	Core      []string
	Areas     map[string][]string
	Exercised map[string][]string
	Skills    map[string][]string
	Problems  []string
}

var (
	segmentRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	kebabRe   = regexp.MustCompile(`^[a-z0-9]+-?[a-z0-9-]*$`)
)

func isKebab(s string) bool {
	return kebabRe.MatchString(s) && !strings.HasSuffix(s, "-") && !strings.Contains(s, "--")
}

// ValidPath reports whether p is a clean repository-relative path prefix.
func ValidPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") {
		return false
	}
	parts := strings.Split(p, "/")
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." || !segmentRe.MatchString(seg) {
			return false
		}
	}
	return true
}

// Overlap reports whether a and b are equal or one is a whole-component parent of the other.
func Overlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// IsItemPath reports whether p points into an issues/ or rafts/ folder inside .trackers/ or .tracker/.
func IsItemPath(p string) bool {
	hasRoot := strings.HasPrefix(p, ".trackers/") ||
		strings.Contains(p, "/.trackers/") ||
		strings.HasPrefix(p, ".tracker/") ||
		strings.Contains(p, "/.tracker/")
	return hasRoot && (strings.Contains(p, "/issues/") || strings.Contains(p, "/rafts/"))
}

// Parse parses z-nile/lesson-areas.md into a Table without performing I/O.
func Parse(text string) Table {
	t := Table{
		Areas:     make(map[string][]string),
		Exercised: make(map[string][]string),
		Skills:    make(map[string][]string),
	}
	hasCore := false
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			t.Problems = append(t.Problems, fmt.Sprintf("area table line %d: expected key: values", i+1))
			continue
		}
		lhs := strings.TrimSpace(line[:colon])
		rhs := strings.TrimSpace(line[colon+1:])
		vals := make([]string, 0)
		for _, chunk := range strings.Split(rhs, ",") {
			v := strings.TrimSpace(chunk)
			if v != "" {
				vals = append(vals, v)
			}
		}
		switch {
		case lhs == "core":
			if hasCore {
				t.Problems = append(t.Problems, "area table: core is repeated")
				continue
			}
			hasCore = true
			if len(vals) == 0 {
				t.Problems = append(t.Problems, "area table: core needs at least one tag")
				continue
			}
			for _, v := range vals {
				if !isKebab(v) {
					t.Problems = append(t.Problems, fmt.Sprintf("area table: tag %s is not lowercase kebab", v))
					continue
				}
				if !slices.Contains(t.Core, v) {
					t.Core = append(t.Core, v)
				}
			}
		case lhs == "mode":
			t.Problems = append(t.Problems, "area table: mode is reserved")
		case strings.HasPrefix(lhs, "mode "):
			mode := strings.TrimSpace(strings.TrimPrefix(lhs, "mode "))
			if mode != "design" && mode != "raft" && mode != "final" {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: unknown mode %s", mode))
				continue
			}
			if _, exists := t.Exercised[mode]; exists {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: mode %s is repeated", mode))
				continue
			}
			if len(vals) == 0 {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: mode %s needs at least one skill", mode))
				continue
			}
			list := make([]string, 0, len(vals))
			for _, v := range vals {
				if !isKebab(v) {
					t.Problems = append(t.Problems, fmt.Sprintf("area table: skill %s is not lowercase kebab", v))
					continue
				}
				if !slices.Contains(list, v) {
					list = append(list, v)
				}
			}
			t.Exercised[mode] = list
		case strings.HasPrefix(lhs, "skill "):
			sk := strings.TrimSpace(strings.TrimPrefix(lhs, "skill "))
			if !isKebab(sk) {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: skill %s is not lowercase kebab", sk))
				continue
			}
			if _, exists := t.Skills[sk]; exists {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: skill %s is repeated", sk))
				continue
			}
			if len(vals) == 0 {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: skill %s needs at least one path", sk))
				continue
			}
			list := make([]string, 0, len(vals))
			for _, v := range vals {
				if !ValidPath(v) {
					t.Problems = append(t.Problems, fmt.Sprintf("area table: path %s is not a repository path", v))
					continue
				}
				if !slices.Contains(list, v) {
					list = append(list, v)
				}
			}
			t.Skills[sk] = list
		default:
			if !isKebab(lhs) {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: tag %s is not lowercase kebab", lhs))
				continue
			}
			if _, exists := t.Areas[lhs]; exists {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: %s is repeated", lhs))
				continue
			}
			if len(vals) == 0 {
				t.Problems = append(t.Problems, fmt.Sprintf("area table: %s needs at least one path", lhs))
				continue
			}
			list := make([]string, 0, len(vals))
			for _, v := range vals {
				if v != "@skill" && v != "@item" && !ValidPath(v) {
					t.Problems = append(t.Problems, fmt.Sprintf("area table: path %s is not a repository path", v))
					continue
				}
				if !slices.Contains(list, v) {
					list = append(list, v)
				}
			}
			t.Areas[lhs] = list
		}
	}
	return t
}

func appendUnique(dst, src []string) []string {
	out := append([]string(nil), dst...)
	for _, s := range src {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// Union merges base (origin/main) and overlay (working tree) so a branch can add entries without dropping base entries.
func Union(base, overlay *Table) Table {
	out := Table{
		Areas:     make(map[string][]string),
		Exercised: make(map[string][]string),
		Skills:    make(map[string][]string),
	}
	for _, src := range []*Table{base, overlay} {
		if src == nil {
			continue
		}
		out.Core = appendUnique(out.Core, src.Core)
		for k, v := range src.Areas {
			out.Areas[k] = appendUnique(out.Areas[k], v)
		}
		for k, v := range src.Exercised {
			out.Exercised[k] = appendUnique(out.Exercised[k], v)
		}
		for k, v := range src.Skills {
			out.Skills[k] = appendUnique(out.Skills[k], v)
		}
		out.Problems = appendUnique(out.Problems, src.Problems)
	}
	return out
}
