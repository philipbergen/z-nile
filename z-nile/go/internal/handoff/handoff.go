// Package handoff is the dead-end handoff note (f0627): the one reader of a raft's handoff.md, the four parts a note
// that stands in for it shows, and the two sentences that tell a worker to write it and to read it. Pure: it reads and
// writes no file and starts nothing.
package handoff

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// FileName is the note's name in the raft's folder.
const FileName = "handoff.md"

// MaxLines is the most lines one entry (its heading to its last non-blank line) or a note's four parts may take.
const MaxLines = 60

// Parts are the four parts of an entry, in their order.
var Parts = [4]string{"Decided and why", "Done and left", "Key files", "Tried and failed"}

// Kinds are the deliberate stops an entry is written at: ./zn stop, a switch to another CLI on quota, a dispatched step's end.
var Kinds = [3]string{"stop", "quota", "step"}

// ReadFirst is the sentence every place that starts a worker on a raft carries (zz-execute, z-work, the raft prompt, the dispatch prompt).
const ReadFirst = "Read the raft folder's `handoff.md` first when it has one (`./zn stop` names it): earlier workers wrote there what they decided and why, what is done and left, the key files, and what they tried that failed. Do not retry an approach listed under Tried and failed without first saying in a comment on the raft's pull request what differs this time."

// WriteAtStop is the sentence that tells a worker what to write at a deliberate stop.
const WriteAtStop = "When you stop on purpose with your layer unfinished (before `./zn stop`, before you hand the raft to another CLI because this one's quota is near or spent, or before you end a dispatched step), append to `handoff.md` in the raft's folder one dated entry, `## YYYY-MM-DD, <the layer's issue>, <stop|quota|step>`, with the four parts `### Decided and why`, `### Done and left`, `### Key files` and `### Tried and failed` (`none` when a part has nothing), at most 60 lines, never editing an earlier entry, and commit it on the layer with `./zn commit`."

// NoteMarkers are the strings that name a note standing in for handoff.md: c0250's escalation.md and c0277's discard.
var NoteMarkers = [3]string{"escalation.md", "-discarded-", ".cache/discarded"}

// Entry is one dated entry of handoff.md.
type Entry struct {
	Line  int       // the 1-based line of its heading
	Date  string    // YYYY-MM-DD, "" when the heading is not one
	Issue string    // the layer's issue
	Kind  string    // stop, quota or step
	Parts [4]string // each part's text, trimmed, in Parts order
	Lines int       // its heading to its last non-blank line
}

var entryHeading = regexp.MustCompile(`^## (\d{4}-\d{2}-\d{2}), ([a-z]\d{4}), (stop|quota|step)$`)

const headingForm = "## YYYY-MM-DD, <issue>, <stop|quota|step>"

func lines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func isFence(line string) bool { return strings.HasPrefix(line, "```") }

// Parse reads handoff.md: its entries in file order, and every problem that breaks the format, each a sentence.
func Parse(text string) ([]Entry, []string) {
	var entries []Entry
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	ls := lines(text)
	fenced, fenceAt := false, 0
	var cur *Entry
	part := -1         // the index of the part being read, -1 before the first
	var body []string  // the current part's lines
	lastText := 0      // the current entry's last non-blank line
	seenTitle := false // the one "# " title line allowed before the first entry
	closePart := func() {
		if cur != nil && part >= 0 {
			cur.Parts[part] = strings.TrimSpace(strings.Join(body, "\n"))
			if cur.Parts[part] == "" {
				add("entry at line %d: \"### %s\" is empty: write none when it has nothing", cur.Line, Parts[part])
			}
		}
		body = nil
	}
	closeEntry := func() {
		if cur == nil {
			return
		}
		closePart()
		for i := part + 1; i < len(Parts); i++ {
			add("entry at line %d lacks \"### %s\"", cur.Line, Parts[i])
		}
		cur.Lines = lastText - cur.Line + 1
		if cur.Lines > MaxLines {
			add("entry at line %d has %d lines; the cap is %d (f0627): keep what the next worker needs", cur.Line, cur.Lines, MaxLines)
		}
		entries = append(entries, *cur)
		cur, part = nil, -1
	}
	for i, line := range ls {
		n := i + 1
		if isFence(line) {
			fenced = !fenced
			if fenced {
				fenceAt = n
			}
		}
		if !fenced && !isFence(line) && strings.HasPrefix(line, "## ") {
			closeEntry()
			e := Entry{Line: n}
			if m := entryHeading.FindStringSubmatch(line); m != nil {
				if _, err := time.Parse("2006-01-02", m[1]); err == nil {
					e.Date, e.Issue, e.Kind = m[1], m[2], m[3]
				}
			}
			if e.Date == "" {
				add("line %d: %q is not an entry heading (%s)", n, line, headingForm)
			} else if len(entries) > 0 && entries[len(entries)-1].Date > e.Date {
				add("line %d: the entry dated %s comes after one dated %s: entries are appended, oldest first", n, e.Date, entries[len(entries)-1].Date)
			}
			cur, lastText = &e, n
			continue
		}
		if cur == nil {
			if strings.TrimSpace(line) == "" {
				continue
			}
			if !seenTitle && !fenced && strings.HasPrefix(line, "# ") {
				seenTitle = true
				continue
			}
			add("line %d: %q comes before the first entry (%s)", n, line, headingForm)
			continue
		}
		if strings.TrimSpace(line) != "" {
			lastText = n
		}
		if !fenced && !isFence(line) && strings.HasPrefix(line, "### ") {
			name := strings.TrimSpace(strings.TrimPrefix(line, "### "))
			want := part + 1
			if want >= len(Parts) || name != Parts[want] {
				expected := "no further part"
				if want < len(Parts) {
					expected = fmt.Sprintf("\"### %s\"", Parts[want])
				}
				add("line %d: %q where %s comes (the parts are %s, in that order)", n, line, expected, strings.Join(Parts[:], ", "))
				body = append(body, line)
				continue
			}
			closePart()
			part = want
			continue
		}
		if part < 0 {
			if strings.TrimSpace(line) != "" {
				add("line %d: text before \"### %s\"", n, Parts[0])
			}
			continue
		}
		body = append(body, line)
	}
	closeEntry()
	if fenced {
		add("line %d: a fenced block is never closed", fenceAt)
	}
	if len(entries) == 0 && len(problems) == 0 {
		add("%s holds no entry (%s)", FileName, headingForm)
	}
	return entries, problems
}

// Latest is the last entry of handoff.md, false when it has none.
func Latest(text string) (Entry, bool) {
	entries, _ := Parse(text)
	if len(entries) == 0 {
		return Entry{}, false
	}
	return entries[len(entries)-1], true
}

// Heading is the entry's heading line without its "## ".
func (e Entry) Heading() string { return fmt.Sprintf("%s, %s, %s", e.Date, e.Issue, e.Kind) }

// Render writes the four parts under headings of level hashes (2 to 6), each part's text or none, for a note that stands in for handoff.md.
func Render(level int, parts [4]string) string {
	level = max(2, min(6, level))
	var b strings.Builder
	for i, name := range Parts {
		text := strings.TrimSpace(parts[i])
		if text == "" {
			text = "none"
		}
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s %s\n%s\n", strings.Repeat("#", level), name, text)
	}
	return b.String()
}

// NoteProblems says what keeps a note that stands in for handoff.md (a blocked raft's escalation.md, c0250; a takeover's
// recovery note, c0277) from showing the four parts: a part missing, given twice or out of order, or the parts over MaxLines.
func NoteProblems(note string) []string {
	var problems []string
	ls := lines(note)
	at := map[string][]int{}
	levels := map[int]int{}
	fenced := false
	for i, line := range ls {
		if isFence(line) {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		for _, level := range []int{2, 3} {
			prefix := strings.Repeat("#", level) + " "
			if strings.HasPrefix(line, prefix) && !strings.HasPrefix(line, prefix+"#") {
				name := strings.TrimSpace(strings.TrimPrefix(line, prefix))
				for _, p := range Parts {
					if name == p {
						at[p] = append(at[p], i)
						levels[i] = level
					}
				}
			}
		}
	}
	prev, first, last := -1, -1, -1
	for _, p := range Parts {
		switch len(at[p]) {
		case 0:
			problems = append(problems, fmt.Sprintf("the note lacks %q (f0627: a note that stands in for %s shows its four parts)", p, FileName))
			continue
		case 1:
		default:
			problems = append(problems, fmt.Sprintf("%q is given %d times", p, len(at[p])))
		}
		i := at[p][0]
		if i < prev {
			problems = append(problems, fmt.Sprintf("%q comes before the part it follows: the parts are %s, in that order", p, strings.Join(Parts[:], ", ")))
		}
		prev = i
		if first < 0 || i < first {
			first = i
		}
		if i > last {
			last = i
		}
	}
	if first < 0 || len(problems) > 0 {
		return problems
	}
	// the last part runs to the next heading of its level or above, or to the note's end
	end := len(ls) - 1
	lvl := levels[last]
	fenced = false
	for j := last + 1; j < len(ls); j++ {
		if isFence(ls[j]) {
			fenced = !fenced
			continue
		}
		if !fenced && strings.HasPrefix(ls[j], "#") {
			h := len(ls[j]) - len(strings.TrimLeft(ls[j], "#"))
			if h <= lvl && strings.HasPrefix(ls[j][h:], " ") {
				end = j - 1
				break
			}
		}
	}
	for end > last && strings.TrimSpace(ls[end]) == "" {
		end--
	}
	if n := end - first + 1; n > MaxLines {
		problems = append(problems, fmt.Sprintf("the four parts run to %d lines; the cap is %d (f0627)", n, MaxLines))
	}
	return problems
}

const importPath = "znile/internal/handoff"

// WriterProblems is the rule that binds c0250 and c0277 whenever they land: in files (a Go source's slash path to its
// text; tests and this package are skipped), every package with a string that names a note standing in for handoff.md
// (NoteMarkers) must refer to handoff.Render, handoff.NoteProblems or handoff.Parts in one of its files. One sentence
// per package that does not, sorted by its folder.
func WriterProblems(files map[string]string) []string {
	type pkg struct {
		named string // the first file and marker found
		uses  bool
	}
	pkgs := map[string]*pkg{}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var problems []string
	for _, p := range paths {
		dir := path.Dir(p)
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || dir == "internal/handoff" || strings.HasSuffix(dir, "/internal/handoff") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, files[p], parser.SkipObjectResolution)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: does not parse: %v", p, err))
			continue
		}
		local := ""
		for _, imp := range f.Imports {
			if v, _ := strconv.Unquote(imp.Path.Value); v == importPath {
				local = "handoff"
				if imp.Name != nil {
					local = imp.Name.Name
				}
			}
		}
		k := pkgs[dir]
		if k == nil {
			k = &pkg{}
			pkgs[dir] = k
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind == token.STRING && k.named == "" {
					s, _ := strconv.Unquote(x.Value)
					for _, m := range NoteMarkers {
						if strings.Contains(s, m) {
							k.named = fmt.Sprintf("%s names %q", path.Base(p), m)
						}
					}
				}
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && local != "" && id.Name == local {
					switch x.Sel.Name {
					case "Render", "NoteProblems", "Parts":
						k.uses = true
					}
				}
			}
			return true
		})
	}
	dirs := make([]string, 0, len(pkgs))
	for d := range pkgs {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		if k := pkgs[d]; k.named != "" && !k.uses {
			problems = append(problems, fmt.Sprintf("%s: %s, but no file of the package uses handoff.Render, handoff.NoteProblems or handoff.Parts (f0627: a blocked raft's escalation.md and a takeover's recovery note show the handoff's four parts instead of a second file)", d, k.named))
		}
	}
	return problems
}
