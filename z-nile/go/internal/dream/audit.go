package dream

import (
	"regexp"
	"strings"
)

// DeadRef is one reference a doc makes to something that is not there.
type DeadRef struct {
	Doc  string
	Line int
	Span string
	Kind string // "path", "command", or "may"
}

// Paths answers the audit's questions about the revision's tree.
type Paths struct {
	First   func(seg string) bool
	Exists  func(rel string) bool
	Ignored func(rel string) bool
	Literal func(seg string) bool
	Known   map[string]bool
}

var (
	spanRe    = regexp.MustCompile("`([^`\n]+)`")
	pathRe    = regexp.MustCompile(`^(?:[A-Za-z0-9_@.-]+/)+[A-Za-z0-9_@.-]*$`)
	znRe      = regexp.MustCompile(`^(?:\./)?zn ([a-z][a-z0-9-]*)\b`)
	plannedRe = regexp.MustCompile(`\*(captured|designed)\*|\| *(captured|designed) *\|`)
)

// DeadRefs lists the dead path and unknown zn subcommand references in one doc.
func DeadRefs(doc, text string, p Paths) []DeadRef {
	var out []DeadRef
	fence := false
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
			continue
		}
		if fence || plannedRe.MatchString(line) {
			continue
		}
		for _, m := range spanRe.FindAllStringSubmatch(line, -1) {
			t := strings.TrimSpace(m[1])
			if z := znRe.FindStringSubmatch(t); z != nil {
				if !p.Known[z[1]] {
					out = append(out, DeadRef{Doc: doc, Line: i + 1, Span: t, Kind: "command"})
				}
				continue
			}
			if strings.HasPrefix(t, "/") || strings.HasPrefix(t, "./") || strings.Contains(t, "..") || !pathRe.MatchString(t) {
				continue
			}
			segs := strings.Split(strings.TrimSuffix(t, "/"), "/")
			last := segs[len(segs)-1]
			if !strings.HasSuffix(t, "/") && !strings.Contains(strings.TrimPrefix(last, "."), ".") {
				continue
			}
			if !p.First(segs[0]) || placeholder(segs) {
				continue
			}
			rel := strings.TrimSuffix(t, "/")
			if p.Exists(rel) || p.Exists(rel+".luau") || p.Exists(rel+".go") || p.Ignored(rel) {
				continue
			}
			kind := "path"
			if p.Literal != nil && p.Literal(last) {
				kind = "may"
			}
			out = append(out, DeadRef{Doc: doc, Line: i + 1, Span: t, Kind: kind})
		}
	}
	return out
}

func placeholder(segs []string) bool {
	for _, s := range segs {
		if s == ".cache" {
			return true
		}
		stem, _, _ := strings.Cut(s, ".")
		if len(stem) == 1 && s != "." {
			return true
		}
	}
	return false
}
