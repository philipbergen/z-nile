package dream

import (
	"regexp"
	"strings"
)

// DeadRef is one reference a doc makes to something that is not there (A1, A2).
type DeadRef struct {
	Doc  string // repo-relative doc path
	Line int    // 1-based
	Span string // the code span as written
	Kind string // "path", "command" or "may" (a path the tooling's Go source names as a literal: it may not exist yet)
}

// Paths answers the audit's questions about the revision's tree.
type Paths struct {
	First   func(seg string) bool // the segment exists from the repo top or a registered home
	Exists  func(rel string) bool // the path exists from the repo top or a registered home
	Ignored func(rel string) bool // git ignores the path
	Literal func(seg string) bool // the segment is a whole quoted string literal of z-nile's Go source (not its tests)
	Known   map[string]bool       // zn's command names
}

var (
	spanRe    = regexp.MustCompile("`([^`\n]+)`")
	pathRe    = regexp.MustCompile(`^(?:[A-Za-z0-9_@.-]+/)+[A-Za-z0-9_@.-]*$`)
	znRe      = regexp.MustCompile(`^(?:\./)?zn ([a-z][a-z0-9-]*)\b`)
	plannedRe = regexp.MustCompile(`\*(captured|designed)\*|\| *(captured|designed) *\|`)
)

// DeadRefs lists the dead references of one doc (A1, A2): an inline code span outside a fenced block, on a line that is not
// marked planned, that names a path whose first segment exists but which (with or without .luau or .go) does not, is not
// under .cache and is not ignored, or that names a zn subcommand zn does not have. A placeholder path (a segment whose stem is
// one character, or one holding <, *, { or ..) is not a reference.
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
				continue // neither a file with an extension nor a folder: a package path, a name, a marker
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
