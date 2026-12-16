package livefacts

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/query"
	"znile/internal/fsx"
)

const (
	// UnitsVersion is the version of units.json.
	UnitsVersion = 1
	// UnitsFile is the name of the units index in the live folder.
	UnitsFile = "units.json"
	// ProblemCap is the most bytes of a preview's Problem.
	ProblemCap = 500
	// SolutionCap is the most bytes of a preview's Solution.
	SolutionCap = 500
	// DesignCap is the most bytes of a preview's Design parts in all.
	DesignCap = 1500
	// UnitsTitleCap is the most bytes of a title.
	UnitsTitleCap = 200
	// SubjectCap is the most bytes of a commit subject.
	SubjectCap = 300
	// WithdrawnMax is the most withdrawn stubs carried; the file says how many more there were.
	WithdrawnMax = 5000
)

// SizedPart is a clipped Design part with its full size in bytes.
type SizedPart struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
	Size    int    `json:"size"`
}

// UnitPreview is the clipped idea and design of an open unit.
type UnitPreview struct {
	Problem      string      `json:"problem"`
	Solution     string      `json:"solution"`
	Design       []SizedPart `json:"design"`
	ProblemSize  int         `json:"problem_size"`
	SolutionSize int         `json:"solution_size"`
	Clipped      bool        `json:"clipped"`
}

// Withdrawn is an id git remembers whose document is gone, with the day and the subject of the commit that removed it. Fate is
// "withdrawn" (the subject says so), "renumbered" (the compaction map names it; To) or "removed".
type Withdrawn struct {
	ID      string `json:"-"`
	When    string `json:"when"`
	Subject string `json:"subject"`
	Fate    string `json:"fate"`
	To      string `json:"to,omitempty"`
}

// UnitFact is one document of the tracker: an open unit also carries a preview, a withdrawn stub how it went.
type UnitFact struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"` // "ticket" or "raft"
	Title     string   `json:"title"`
	Project   string   `json:"project"`
	State     string   `json:"state"` // backlog, active, done, closed, retired or withdrawn
	Tributary string   `json:"tributary"`
	Themes    []string `json:"themes"`
	Raft      string   `json:"raft"`
	Members   []string `json:"members"`
	DependsOn []string `json:"depends_on"`
	Risk      string   `json:"risk,omitempty"`
	Since     *float64 `json:"since,omitempty"`
	*UnitPreview
	*Withdrawn
}

// UnitsFacts is the content of units.json. Sig signs what the file says, Pre what it was made from.
type UnitsFacts struct {
	Version      int        `json:"version"`
	At           int64      `json:"at"`
	Commit       string     `json:"commit"`
	Sig          string     `json:"sig"`
	WithdrawnCut int        `json:"withdrawn_cut"`
	Units        []UnitFact `json:"units"`
	Pre          string     `json:"pre"`
}

// UnitsInput is what BuildUnits reads.
type UnitsInput struct {
	At        int64
	Commit    string
	Pre       string
	Model     TrackerModel
	Templates map[string]bool // TemplateComments of the issue and raft templates
	Withdrawn []Withdrawn
}

var (
	deletedDocRe = regexp.MustCompile(`/([cfdR][0-9]{4})/([cfdR][0-9]{4})\.md$`)
	withdrawRe   = regexp.MustCompile(`(?i)withdraw`)
)

// existing returns the ids of every document the model holds, closed and retired included: a withdrawn stub is never one of these.
func (m TrackerModel) existing() map[string]bool {
	out := make(map[string]bool)
	for _, i := range m.Issues {
		out[i.ID] = true
	}
	for _, r := range m.Rafts {
		out[r.ID] = true
	}
	for _, d := range m.Dropped {
		out[d.ID] = true
	}
	return out
}

// inTracker reports whether a path of the deletion log is in a tracker folder: a test fixture's path mints no stub.
func inTracker(path string) bool {
	return strings.Contains(path, "/.tracker/") || strings.Contains(path, "/.trackers/") ||
		strings.HasPrefix(path, ".trackers/") || strings.HasPrefix(path, "tracker/")
}

// ParseWithdrawn returns the ids a deletion log names that exist no more, sorted by id. The log is `git log --diff-filter=D
// --no-renames --name-only`, newest first, with the format `@@<tab><day><tab><subject>`; a document is the file `<id>/<id>.md`.
// compactionMap maps an old id to the one that replaced it.
func ParseWithdrawn(log string, exists map[string]bool, compactionMap map[string]string) []Withdrawn {
	seen := make(map[string]bool)
	out := []Withdrawn{}
	var when, subject string
	have := false
	for _, line := range strings.Split(log, "\n") {
		if head, ok := strings.CutPrefix(line, "@@\t"); ok {
			if when, subject, have = strings.Cut(head, "\t"); have {
				when, subject = when[:min(len(when), 32)], ClipAt(subject, SubjectCap)
			}
			continue
		}
		m := deletedDocRe.FindStringSubmatch(line)
		if !have || m == nil || m[1] != m[2] || !inTracker(line) || seen[m[1]] {
			continue
		}
		id := m[1]
		seen[id] = true
		if exists[id] {
			continue // a move is a delete and an add
		}
		w := Withdrawn{ID: id, When: when, Subject: subject, Fate: "removed", To: compactionMap[id]}
		if w.To != "" {
			w.Fate = "renumbered"
		} else if withdrawRe.MatchString(subject) {
			w.Fate = "withdrawn"
		}
		out = append(out, w)
	}
	slices.SortFunc(out, func(a, b Withdrawn) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// CloseFence closes the fenced block a clip cut open and says the code goes on, so that a page never calls the document's own text
// unclosed.
func CloseFence(text string) string {
	var ch byte
	length := 0
	for _, line := range strings.Split(text, "\n") {
		lead := leadingSpaces(line)
		rest := line[lead:]
		if lead > 3 || rest == "" || (rest[0] != '`' && rest[0] != '~') {
			continue
		}
		tail := strings.TrimLeft(rest, rest[:1])
		run := len(rest) - len(tail)
		if run < 3 {
			continue
		}
		if length == 0 {
			ch, length = rest[0], run
		} else if rest[0] == ch && run >= length && blank(tail) {
			length = 0
		}
	}
	if length == 0 {
		return text
	}
	return text + "\n" + strings.Repeat(string(ch), length) + "\n\n(the code continues in the ticket file)"
}

func clipText(text string, capBytes int) (string, bool) {
	if len(text) <= capBytes {
		return text, false
	}
	return CloseFence(ClipAt(text, capBytes)), true
}

// previewOf clips a document's idea and design: Problem and Solution at their caps, the Design parts on one budget; a part past it
// keeps its heading and its size.
func previewOf(body string, templates map[string]bool) *UnitPreview {
	s := Sections(body, templates)
	p := &UnitPreview{ProblemSize: len(s.Problem), SolutionSize: len(s.Solution), Design: []SizedPart{}}
	var cutProblem, cutSolution bool
	p.Problem, cutProblem = clipText(s.Problem, ProblemCap)
	p.Solution, cutSolution = clipText(s.Solution, SolutionCap)
	p.Clipped = cutProblem || cutSolution
	left := DesignCap
	for _, part := range s.Design {
		sized := SizedPart{Heading: part.Heading, Size: len(part.Text)}
		if left > 0 {
			var cut bool
			sized.Text, cut = clipText(part.Text, left)
			p.Clipped = p.Clipped || cut
			left -= len(part.Text)
		} else {
			p.Clipped = p.Clipped || part.Text != ""
		}
		p.Design = append(p.Design, sized)
	}
	return p
}

func unitOf(i ItemFact, kind string, templates map[string]bool) UnitFact {
	u := UnitFact{
		ID:        i.ID,
		Kind:      kind,
		Title:     ClipAt(i.Title, UnitsTitleCap),
		Project:   i.Project,
		State:     i.State,
		Tributary: i.Tributary,
		Themes:    list(i.Themes),
		Members:   []string{},
		DependsOn: list(i.DependsOn),
	}
	if i.State == "backlog" || i.State == "active" {
		u.UnitPreview = previewOf(i.Body, templates)
	}
	return u
}

// kindOf names a document kind as the units index does.
func kindOf(raft bool) string {
	if raft {
		return "raft"
	}
	return "ticket"
}

// raftRisk returns a raft's level by rounds.forMembers: a member absent from the model counts as unreadable (at least normal),
// while a present member with unknown risk leaves the raft's risk unknown ("").
func raftRisk(members []string, byID map[string]IssueFact) string {
	risks := make([]string, 0, len(members))
	missing := 0
	for _, m := range members {
		issue, ok := byID[m]
		if !ok {
			missing++
			continue
		}
		if issue.Risk == "" {
			return ""
		}
		risks = append(risks, issue.Risk)
	}
	level, err := query.LevelForMembers(risks, missing)
	if err != nil {
		return ""
	}
	return level
}

// BuildUnits returns every unit of the model, then the withdrawn stubs (at most WithdrawnMax), sorted by id, and signs them.
func BuildUnits(in UnitsInput) (UnitsFacts, error) {
	units := []UnitFact{}
	byID := make(map[string]IssueFact, len(in.Model.Issues))
	for _, i := range in.Model.Issues {
		byID[i.ID] = i
		u := unitOf(i.ItemFact, kindOf(false), in.Templates)
		u.Raft = i.Raft
		u.Risk = i.Risk
		u.Since = i.Since
		units = append(units, u)
	}
	for _, r := range in.Model.Rafts {
		u := unitOf(r.ItemFact, kindOf(true), in.Templates)
		u.Members = list(r.Issues)
		u.Risk = raftRisk(r.Issues, byID)
		if r.State == "active" {
			u.Since = r.ActiveAt
		}
		units = append(units, u)
	}
	for _, d := range in.Model.Dropped {
		own := d.Tributary
		if own == "" {
			own = query.TributaryUnsorted
		}
		units = append(units, unitOf(ItemFact{
			ID:        d.ID,
			Title:     d.Title,
			Project:   d.Project,
			State:     d.State,
			Tributary: own,
			Themes:    query.TributaryThemesOf(own, nil),
		}, kindOf(d.Kind == "raft"), in.Templates))
	}
	kept := min(len(in.Withdrawn), WithdrawnMax)
	for _, w := range in.Withdrawn[:kept] {
		u := unitOf(ItemFact{ID: w.ID, State: "withdrawn"}, kindOf(strings.HasPrefix(w.ID, "R")), in.Templates)
		u.Withdrawn = &w
		units = append(units, u)
	}
	slices.SortFunc(units, func(a, b UnitFact) int { return strings.Compare(a.ID, b.ID) })
	facts := UnitsFacts{Version: UnitsVersion, WithdrawnCut: len(in.Withdrawn) - kept, Units: units}
	// the signature covers everything the file says but its time, its commit and what it was made from, so a refresh that changes
	// nothing writes nothing and a new field cannot be forgotten
	content, err := encodeFacts(facts)
	if err != nil {
		return UnitsFacts{}, err
	}
	facts.Sig = fsx.SHA256Bytes(content)
	facts.At, facts.Commit, facts.Pre = in.At, in.Commit, in.Pre
	return facts, nil
}

// EncodeUnits returns the JSON text of the index, the file the daemon reads.
func EncodeUnits(f UnitsFacts) ([]byte, error) {
	return encodeFacts(f)
}

func optFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// InputsSig is the cheap signature of everything the index is made from: what the model holds of each unit (a hash of its body, not
// the preview), the newest commit that deleted a document, the templates and the compaction map. Equal means nothing needs building.
func InputsSig(m TrackerModel, deletionHead, templatesText, mapText string) string {
	hash := func(s string) string { return fsx.SHA256Bytes([]byte(s)) }
	item := func(i ItemFact, between []string, extra ...string) string {
		fields := append([]string{i.ID, i.State, i.Title, i.Project, i.Tributary, strings.Join(i.Themes, ",")}, between...)
		fields = append(fields, strings.Join(i.DependsOn, ","))
		fields = append(fields, extra...)
		return strings.Join(append(fields, hash(i.Body)), "\x02")
	}
	parts := []string{"v1", deletionHead, hash(templatesText), hash(mapText)}
	for _, i := range m.Issues {
		parts = append(parts, item(i.ItemFact, []string{i.Raft}, i.Risk, optFloat(i.Since)))
	}
	for _, r := range m.Rafts {
		parts = append(parts, item(r.ItemFact, []string{strings.Join(r.Issues, ",")}, optFloat(r.ActiveAt)))
	}
	for _, d := range m.Dropped {
		parts = append(parts, strings.Join([]string{d.ID, d.Kind, d.State, d.Title, d.Project, d.Tributary}, "\x02"))
	}
	return hash(strings.Join(parts, "\x01"))
}
