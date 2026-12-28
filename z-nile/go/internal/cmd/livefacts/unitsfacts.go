package livefacts

import (
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/query"
	"znile/internal/fsx"
	"znile/internal/trackerfmt"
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
	// OpenHumanMax is the most unresolved Open-to-the-human items carried per unit.
	OpenHumanMax = 10
)

// SizedPart is a clipped Design part with its full size in bytes.
type SizedPart = trackerfmt.SizedPart

// UnitPreview is the clipped idea and design of an open unit.
type UnitPreview = trackerfmt.UnitPreview

// Withdrawn is an id git remembers whose document is gone, with the day and the subject of the commit that removed it.
type Withdrawn = trackerfmt.Withdrawn

// UnitFact is one document of the tracker: an open unit also carries a preview, a withdrawn stub how it went.
type UnitFact struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"` // "ticket" or "raft"
	Title        string   `json:"title"`
	Project      string   `json:"project"`
	State        string   `json:"state"` // backlog, active, done, closed, retired or withdrawn
	Tributary    string   `json:"tributary"`
	Themes       []string `json:"themes"`
	Raft         string   `json:"raft"`
	Members      []string `json:"members"`
	DependsOn    []string `json:"depends_on"`
	Risk         string   `json:"risk,omitempty"`
	Since        *float64 `json:"since,omitempty"`
	DesignStage  string   `json:"design_stage,omitempty"`
	Idea         string   `json:"idea,omitempty"`
	IdeaStage    string   `json:"idea_stage,omitempty"`
	HasQuestions bool     `json:"has_questions,omitempty"`
	HasOpenHuman bool     `json:"has_open_human,omitempty"`
	OpenHuman    []string `json:"open_human,omitempty"`
	Assignees    []string `json:"assignees,omitempty"`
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

// ParseWithdrawn delegates to trackerfmt.ParseWithdrawn (single reader per format).
func ParseWithdrawn(log string, exists map[string]bool, compactionMap map[string]string) []Withdrawn {
	return trackerfmt.ParseWithdrawn(log, exists, compactionMap)
}

// CloseFence delegates to trackerfmt.CloseFence (single reader per format).
func CloseFence(text string) string {
	return trackerfmt.CloseFence(text)
}

// previewOf clips a document's idea and design via trackerfmt.PreviewOf.
func previewOf(body string, templates map[string]bool) *UnitPreview {
	p := trackerfmt.PreviewOf(trackerfmt.Sections(body, templates))
	return &p
}

func validDesignStage(s string) string {
	switch s {
	case "draft", "reviewed", "ready":
		return s
	default:
		return ""
	}
}

func clipOpenHuman(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	n := min(len(in), OpenHumanMax)
	out := make([]string, 0, n)
	for _, s := range in[:n] {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		out = append(out, ClipAt(s, UnitsTitleCap))
	}
	if len(out) == 0 {
		return nil
	}
	return out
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
		u.DesignStage = validDesignStage(i.DesignStage)
		if kind == "ticket" && i.State == "backlog" {
			u.Idea = i.Idea
			u.IdeaStage = i.IdeaStage
		}
		u.HasQuestions = i.Asks
		if oh := clipOpenHuman(i.OpenHuman); len(oh) > 0 {
			u.HasOpenHuman = true
			u.OpenHuman = oh
		}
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
		u.Assignees, _ = trackerfmt.SanitizeAssignees(i.Assignees)
		if i.State == "done" {
			u.Since = i.DoneAt
		} else {
			u.Since = i.Since
		}
		units = append(units, u)
	}
	for _, r := range in.Model.Rafts {
		u := unitOf(r.ItemFact, kindOf(true), in.Templates)
		u.Members = list(r.Issues)
		u.Risk = raftRisk(r.Issues, byID)
		if r.State == "active" {
			u.Since = r.ActiveAt
		} else if r.State == "done" {
			u.Since = r.DoneAt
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
		fields = append(fields, strings.Join(i.DependsOn, ","), i.DesignStage, i.Idea, i.IdeaStage, strconv.FormatBool(i.Asks), strings.Join(i.OpenHuman, ","))
		fields = append(fields, extra...)
		return strings.Join(append(fields, hash(i.Body)), "\x02")
	}
	parts := []string{"v1", deletionHead, hash(templatesText), hash(mapText)}
	for _, i := range m.Issues {
		parts = append(parts, item(i.ItemFact, []string{i.Raft}, i.Risk, strings.Join(i.Assignees, ","), optFloat(i.Since), optFloat(i.DoneAt)))
	}
	for _, r := range m.Rafts {
		parts = append(parts, item(r.ItemFact, []string{strings.Join(r.Issues, ",")}, optFloat(r.ActiveAt), optFloat(r.DoneAt)))
	}
	for _, d := range m.Dropped {
		parts = append(parts, strings.Join([]string{d.ID, d.Kind, d.State, d.Title, d.Project, d.Tributary}, "\x02"))
	}
	return hash(strings.Join(parts, "\x01"))
}
