package livefacts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"znile/internal/cmd/query"
	"znile/internal/explainer"
	"znile/internal/questions"
	"znile/internal/stageproof"
)

const (
	// FactsVersion is the version of approvals.json this package writes.
	FactsVersion = 2
	// OldestFactsVersion is the oldest version that still names the units that wait.
	OldestFactsVersion = 1
	// FactsFile is the name of the approval facts in the live folder.
	FactsFile = "approvals.json"
)

// ThemeDef is one defined tributary of a project (named by its registry project name in both approval facts and themes facts).
type ThemeDef struct {
	Project   string
	Name      string
	Purpose   string
	Deadline  string
	POC       string
	Assignees []string
}

// GuessFact is a recorded guess as the facts carry it.
type GuessFact struct {
	ID    string `json:"id"`
	Step  string `json:"step"`
	When  string `json:"when"`
	Open  string `json:"open"`
	Chose string `json:"chose"`
	Why   string `json:"why"`
}

// ReviewFact is one review file and its verdict.
type ReviewFact struct {
	Name    string `json:"name"`
	Verdict string `json:"verdict"`
}

// ApprovalEntry is one ticket as the approval queue read it, in queue order.
type ApprovalEntry struct {
	Project   string // the registry name of the ticket's project (root fallback when unlisted): a theme is a project's own
	Hash      string // the contract hash of the queue row ("-" when the design has none)
	ID        string
	Title     string
	Unit      string // the raft, or the ticket itself
	UnitTitle string
	Tributary string   // "" when the unit names none
	Lines     []string // the raft's own tributary line and the ticket's, as written; nil: Tributary alone
	State     string   // only "waits" is shown
	Why       string
	Place     string
	Sections  ExtractedSections
	Guesses   []GuessFact
	Reviews   []ReviewFact
	Tokens    *int64
	Minutes   *float64
	PR        string
	Branch    string
	Explainer *explainer.View
	Staged    *stageproof.StagedStatus
}

// IdeaFact is a ticket's Problem and Solution.
type IdeaFact struct {
	Problem  string `json:"problem"`
	Solution string `json:"solution"`
}

// CostFact is what a ticket has spent; a part nobody recorded is left out.
type CostFact struct {
	Tokens  *int64   `json:"tokens,omitempty"`
	Minutes *float64 `json:"minutes,omitempty"`
}

// LinksFact names a ticket's pull request and branch.
type LinksFact struct {
	PR     string `json:"pr,omitempty"`
	Branch string `json:"branch,omitempty"`
}

// TicketFact is one waiting ticket with everything its approval covers.
type TicketFact struct {
	ID        string          `json:"id"`
	Title     string          `json:"title"`
	Hash      string          `json:"hash"`
	Why       string          `json:"why"`
	Place     string          `json:"place"`
	Idea      IdeaFact        `json:"idea"`
	Design    []DesignPart    `json:"design"`
	Extra     []DesignPart    `json:"extra"` // Acceptance criteria and Test plan, when the document has them
	Comments  int             `json:"comments"`
	Fenced    []FencedHeading `json:"fenced"`
	Guesses   []GuessFact     `json:"guesses"`
	Reviews   []ReviewFact    `json:"reviews"`
	Cost      *CostFact       `json:"cost,omitempty"`
	Links     LinksFact       `json:"links"`
	Explainer *explainer.View `json:"explainer,omitempty"`
}

// RaftFact is one waiting unit: a raft with its waiting tickets, or a ticket of its own (Single).
type RaftFact struct {
	ID      string                   `json:"id"`
	Title   string                   `json:"title"`
	Single  bool                     `json:"single"`
	Themes  []string                 `json:"themes"` // every theme the raft belongs to
	Staged  *stageproof.StagedStatus `json:"staged,omitempty"`
	Tickets []TicketFact             `json:"tickets"`
}

// ApprovalTheme is one theme with the units that wait in it.
type ApprovalTheme struct {
	ID      string     `json:"id"`
	Project string     `json:"project"`
	Title   string     `json:"title"`
	Purpose string     `json:"purpose"`
	Rafts   []RaftFact `json:"rafts"`
}

// QuestionEntry is one discovered dispatch or open-tracker questions.md entry inside approvals.json v2.
type QuestionEntry struct {
	ID        string              `json:"id"`
	Title     string              `json:"title"`
	Project   string              `json:"project"`
	Tributary string              `json:"tributary"`
	Source    string              `json:"source"`
	Path      string              `json:"path"`
	SHA256    string              `json:"sha256"`
	Raw       string              `json:"raw"`
	Sections  []questions.Section `json:"sections"`
	Answered  bool                `json:"answered"`
}

// ApprovalFacts is the content of approvals.json: themes, then rafts, then tickets, the owner's one linear pass.
type ApprovalFacts struct {
	Version   int             `json:"version"`
	At        int64           `json:"at"`
	Run       string          `json:"run"`
	Scope     string          `json:"scope"`
	Themes    []ApprovalTheme `json:"themes"`
	Questions []QuestionEntry `json:"questions"`
	Projects  []string        `json:"projects"`
}

// ApprovalInput is what BuildApprovals reads: the theme definitions in file order and the queue's entries in queue order.
type ApprovalInput struct {
	At        int64
	Run       string
	Scope     string
	Themes    []ThemeDef
	Entries   []ApprovalEntry
	Questions []QuestionEntry
	Projects  []string
}

type themeKey struct{ project, name string }

func ticketOf(e ApprovalEntry) TicketFact {
	t := TicketFact{
		ID:       e.ID,
		Title:    e.Title,
		Hash:     e.Hash,
		Why:      e.Why,
		Place:    e.Place,
		Idea:     IdeaFact{Problem: hardClip(e.Sections.Problem), Solution: hardClip(e.Sections.Solution)},
		Design:   []DesignPart{},
		Extra:    []DesignPart{},
		Comments: e.Sections.Comments,
		Fenced:   list(e.Sections.Fenced),
		Guesses:  []GuessFact{},
		Reviews:  list(e.Reviews),
		Links:    LinksFact{PR: e.PR, Branch: e.Branch},
	}
	for _, p := range e.Sections.Design {
		t.Design = append(t.Design, DesignPart{Heading: p.Heading, Text: hardClip(p.Text)})
	}
	if e.Sections.Acceptance != "" {
		t.Extra = append(t.Extra, DesignPart{Heading: "Acceptance criteria", Text: hardClip(e.Sections.Acceptance)})
	}
	if e.Sections.TestPlan != "" {
		t.Extra = append(t.Extra, DesignPart{Heading: "Test plan", Text: hardClip(e.Sections.TestPlan)})
	}
	for _, g := range e.Guesses {
		g.Open, g.Chose, g.Why = hardClip(g.Open), hardClip(g.Chose), hardClip(g.Why)
		t.Guesses = append(t.Guesses, g)
	}
	if e.Tokens != nil || e.Minutes != nil {
		t.Cost = &CostFact{Tokens: e.Tokens, Minutes: e.Minutes}
	}
	t.Explainer = e.Explainer
	return t
}

// BuildApprovals groups the waiting entries into themes in the order of in.Themes, then `unsorted` for a unit that names none or an
// undefined one; a theme with nothing waiting is left out. Inside a theme the units and their tickets keep the entries' order.
func BuildApprovals(in ApprovalInput) ApprovalFacts {
	known := make(map[themeKey]ThemeDef, len(in.Themes))
	var order []themeKey
	for _, def := range in.Themes {
		k := themeKey{def.Project, def.Name}
		known[k] = def
		order = append(order, k)
	}
	themes := make(map[themeKey]*ApprovalTheme)
	var projects []string
	for _, e := range in.Entries {
		if e.State != "waits" {
			continue
		}
		if !slices.Contains(projects, e.Project) {
			projects = append(projects, e.Project)
		}
		k := themeKey{e.Project, e.Tributary}
		def, ok := known[k]
		if !ok {
			k.name = query.TributaryUnsorted
			if def, ok = known[k]; !ok {
				def = ThemeDef{Project: e.Project, Name: query.TributaryUnsorted, Purpose: query.UnsortedPurpose}
			}
		}
		theme := themes[k]
		if theme == nil {
			theme = &ApprovalTheme{ID: def.Name, Project: e.Project, Title: def.Name, Purpose: def.Purpose, Rafts: []RaftFact{}}
			themes[k] = theme
		}
		at := slices.IndexFunc(theme.Rafts, func(r RaftFact) bool { return r.ID == e.Unit })
		if at < 0 {
			at = len(theme.Rafts)
			theme.Rafts = append(theme.Rafts, RaftFact{ID: e.Unit, Title: e.UnitTitle, Single: e.Unit == e.ID, Themes: []string{}, Tickets: []TicketFact{}})
		}
		raft := &theme.Rafts[at]
		lines := e.Lines
		if lines == nil {
			lines = []string{e.Tributary}
		}
		for _, name := range lines {
			if name == "" || name == query.TributaryUnsorted || name == query.TributaryEarlier {
				continue
			}
			if _, ok := known[themeKey{e.Project, name}]; !ok {
				name = query.TributaryUnsorted
			}
			if !slices.Contains(raft.Themes, name) {
				raft.Themes = append(raft.Themes, name)
			}
		}
		raft.Tickets = append(raft.Tickets, ticketOf(e))
		if raft.Staged == nil && e.Staged != nil {
			raft.Staged = e.Staged
		}
	}
	for _, p := range projects {
		order = append(order, themeKey{p, query.TributaryUnsorted})
	}
	qs := in.Questions
	if qs == nil {
		qs = []QuestionEntry{}
	}
	projs := in.Projects
	if projs == nil {
		projs = []string{}
	}
	out := ApprovalFacts{Version: FactsVersion, At: in.At, Run: in.Run, Scope: in.Scope, Themes: []ApprovalTheme{}, Questions: qs, Projects: projs}
	for _, k := range order {
		theme := themes[k]
		if theme == nil {
			continue
		}
		for i := range theme.Rafts {
			if len(theme.Rafts[i].Themes) == 0 {
				theme.Rafts[i].Themes = []string{query.TributaryUnsorted}
			}
		}
		out.Themes = append(out.Themes, *theme)
		delete(themes, k) // a theme is listed once
	}
	return out
}

// EncodeApprovals returns the JSON text of the facts, the file the daemon reads.
func EncodeApprovals(f ApprovalFacts) ([]byte, error) {
	return encodeFacts(f)
}

// Waiting is what the approval facts list as waiting: the units, when the facts were made and for which scope.
type Waiting struct {
	Units map[string]bool
	At    int64
	Scope string
}

type rawTheme struct {
	Project *string         `json:"project"`
	Rafts   json.RawMessage `json:"rafts"`
}

type rawRaft struct {
	ID      string                   `json:"id"`
	Staged  *stageproof.StagedStatus `json:"staged"`
	Tickets json.RawMessage          `json:"tickets"`
}

func rawFacts(raw []byte) (version float64, at float64, scope string, themes []rawTheme, err error) {
	var doc struct {
		Version float64         `json:"version"`
		At      json.RawMessage `json:"at"`
		Scope   json.RawMessage `json:"scope"`
		Themes  json.RawMessage `json:"themes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return 0, 0, "", nil, err
	}
	if len(doc.Themes) == 0 || string(doc.Themes) == "null" {
		return 0, 0, "", nil, errors.New("the approval facts have no themes list")
	}
	themes, err = UnmarshalArrayOrEmptyObject[rawTheme](doc.Themes)
	if err != nil {
		return 0, 0, "", nil, err
	}
	// a time or a scope of another type reads as unknown, as the engine reads it
	if json.Unmarshal(doc.At, &at) != nil {
		at = 0
	}
	if json.Unmarshal(doc.Scope, &scope) != nil {
		scope = ""
	}
	return doc.Version, at, scope, themes, nil
}

// WaitingFromJSON reads the units an approvals.json lists as waiting. It is the one reader of that format outside the daemon.
func WaitingFromJSON(raw []byte) (Waiting, error) {
	version, at, scope, themes, err := rawFacts(raw)
	if err != nil {
		return Waiting{}, err
	}
	if version != FactsVersion && version != OldestFactsVersion {
		return Waiting{}, fmt.Errorf("the approval facts are version %v", version)
	}
	out := Waiting{Units: make(map[string]bool), At: int64(at), Scope: scope}
	for _, th := range themes {
		if len(th.Rafts) == 0 {
			continue
		}
		rafts, err := UnmarshalArrayOrEmptyObject[rawRaft](th.Rafts)
		if err != nil {
			return Waiting{}, err
		}
		for _, r := range rafts {
			if r.ID != "" {
				out.Units[r.ID] = true
			}
		}
	}
	return out, nil
}

func digestJSON(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// ApprovalPair identifies one waiting ticket entry (id, contract hash, project, explainer and staged digests) in approvals.json for skip-write comparison.
type ApprovalPair struct {
	ID              string
	Hash            string
	Project         string
	ExplainerDigest string
	StagedDigest    string
}

func pairsOf(themes []rawTheme) ([]ApprovalPair, bool) {
	pairs := []ApprovalPair{}
	for _, th := range themes {
		rafts, err := UnmarshalArrayOrEmptyObject[rawRaft](th.Rafts)
		if err != nil || len(th.Rafts) == 0 {
			return nil, false
		}
		project := ""
		if th.Project != nil {
			project = *th.Project
		}
		for _, r := range rafts {
			stagedDig := digestJSON(r.Staged)
			tickets, err := UnmarshalArrayOrEmptyObject[struct {
				ID        *string         `json:"id"`
				Hash      *string         `json:"hash"`
				Explainer *explainer.View `json:"explainer"`
			}](r.Tickets)
			if err != nil || len(r.Tickets) == 0 {
				return nil, false
			}
			for _, t := range tickets {
				if t.ID == nil || t.Hash == nil || th.Project == nil {
					return nil, false
				}
				pairs = append(pairs, ApprovalPair{
					ID:              *t.ID,
					Hash:            *t.Hash,
					Project:         project,
					ExplainerDigest: digestJSON(t.Explainer),
					StagedDigest:    stagedDig,
				})
			}
		}
	}
	return pairs, true
}

// PriorApprovalPairs returns the (ticket, contract hash, project) tuples of the unscoped facts at path, in their order; ok is false when there
// is no such file of its own (a link, too large, another version, a scoped run, or another shape), so that it is written again.
func PriorApprovalPairs(path string) (pairs []ApprovalPair, ok bool) {
	raw, err := readPrior(path)
	if err != nil {
		return nil, false
	}
	version, _, scope, themes, err := rawFacts(raw)
	if err != nil || version != FactsVersion || scope != "" {
		return nil, false
	}
	return pairsOf(themes)
}

// QuestionKey identifies one discovered questions.md entry for skip-write comparison.
type QuestionKey struct {
	ID       string
	Source   string
	Path     string
	SHA256   string
	Answered bool
}

// PriorApprovalState returns the waiting tickets and question keys of the unscoped facts at path.
func PriorApprovalState(path string) (pairs []ApprovalPair, qkeys []QuestionKey, ok bool) {
	raw, err := readPrior(path)
	if err != nil {
		return nil, nil, false
	}
	version, _, scope, themes, err := rawFacts(raw)
	if err != nil || version != FactsVersion || scope != "" {
		return nil, nil, false
	}
	pairs, ok = pairsOf(themes)
	if !ok {
		return nil, nil, false
	}
	var doc struct {
		Questions json.RawMessage `json:"questions"`
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Questions) == 0 || string(doc.Questions) == "null" {
		return pairs, []QuestionKey{}, true
	}
	var qs []QuestionEntry
	if err := json.Unmarshal(doc.Questions, &qs); err != nil {
		return nil, nil, false
	}
	qkeys = make([]QuestionKey, 0, len(qs))
	for _, q := range qs {
		qkeys = append(qkeys, QuestionKey{ID: q.ID, Source: q.Source, Path: q.Path, SHA256: q.SHA256, Answered: q.Answered})
	}
	return pairs, qkeys, true
}

// QuestionKeys returns the QuestionKey slice of f in order.
func QuestionKeys(f ApprovalFacts) []QuestionKey {
	out := make([]QuestionKey, 0, len(f.Questions))
	for _, q := range f.Questions {
		out = append(out, QuestionKey{ID: q.ID, Source: q.Source, Path: q.Path, SHA256: q.SHA256, Answered: q.Answered})
	}
	return out
}

// ApprovalPairs returns the (ticket, contract hash, project, explainer/staged digests) tuples of f in their order.
func ApprovalPairs(f ApprovalFacts) []ApprovalPair {
	pairs := []ApprovalPair{}
	for _, th := range f.Themes {
		for _, r := range th.Rafts {
			sd := digestJSON(r.Staged)
			for _, t := range r.Tickets {
				pairs = append(pairs, ApprovalPair{
					ID:              t.ID,
					Hash:            t.Hash,
					Project:         th.Project,
					ExplainerDigest: digestJSON(t.Explainer),
					StagedDigest:    sd,
				})
			}
		}
	}
	return pairs
}
