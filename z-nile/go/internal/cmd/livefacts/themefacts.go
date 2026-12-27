package livefacts

import (
	"slices"
	"strings"

	"znile/internal/cmd/query"
)

const (
	// ThemesVersion is the version of themes.json.
	ThemesVersion = 1
	// ThemesFile is the name of the themes facts in the live folder.
	ThemesFile = "themes.json"
	// TitleCap is the most bytes of a unit's title the themes facts carry.
	TitleCap = 200
)

// ThemeUnit is one unit (a raft, or an issue in no raft) as the themes facts count it.
type ThemeUnit struct {
	ID        string
	Title     string
	Project   string
	Themes    []string
	Standing  query.Standing
	Stage     string // idea, design, bundle, ready, code, approval or landed
	Since     *float64
	Holders   []string
	Claimed   bool // a stored `preparing-...` stamp on an open unit
	ClaimedAt string
	IDs       []string // the unit's own id and its members'
}

// ThemeCounts is how many units of a theme stand where.
type ThemeCounts struct {
	Done     int `json:"done"`
	Flight   int `json:"flight"`
	Approval int `json:"approval"`
	Owner    int `json:"owner"`
	Open     int `json:"open"`
}

// ComingUnit is a unit the overview names: in flight, waiting on the owner, or claimed with no live holder (counted as not started).
type ComingUnit struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Stage     string   `json:"stage"`
	Phase     string   `json:"phase"`
	Holder    string   `json:"holder"`
	Since     *float64 `json:"since,omitempty"`
	ClaimedAt string   `json:"claimedAt,omitempty"`
	IDs       []string `json:"ids"`
}

// ThemeFact is one row of the themes overview.
type ThemeFact struct {
	ID        string       `json:"id"`
	Project   string       `json:"project"`
	Title     string       `json:"title"`
	Purpose   string       `json:"purpose"`
	Deadline  string       `json:"deadline,omitempty"`
	POC       string       `json:"poc,omitempty"`
	Assignees []string     `json:"assignees,omitempty"`
	Counts    ThemeCounts  `json:"counts"`
	Workers   []string     `json:"workers"`
	Units     []ComingUnit `json:"units"`
}

// ThemeFacts is the content of themes.json.
type ThemeFacts struct {
	Version        int         `json:"version"`
	At             int64       `json:"at"`
	Live           bool        `json:"live"`
	ApprovalsAt    *int64      `json:"approvalsAt,omitempty"` // when the approval facts the waiting counts come from were made
	ApprovalsScope string      `json:"approvalsScope"`
	Commit         string      `json:"commit"` // the short commit the tracker was read at
	Themes         []ThemeFact `json:"themes"`
}

// ThemeInput is what BuildThemeFacts reads.
type ThemeInput struct {
	At      int64
	Themes  []ThemeDef
	Units   []ThemeUnit
	Waiting *Waiting // nil when no approval facts were read
	Live    bool
	Commit  string
}

func themeUnit(i ItemFact, waiting map[string]bool, stage string, claimed bool, ids []string) ThemeUnit {
	done := i.State == "done"
	holders := list(i.Holders)
	if done {
		holders = []string{}
	}
	u := ThemeUnit{
		ID:        i.ID,
		Title:     i.Title,
		Project:   i.Project,
		Themes:    i.Themes,
		Stage:     stage,
		Holders:   holders,
		Claimed:   claimed && !done,
		ClaimedAt: i.ClaimedAt,
		IDs:       ids,
	}
	u.Standing = query.ClassifyUnit(query.UnitFact{
		Done:     done,
		Active:   i.InFlight,
		Asks:     i.Asks,
		Holders:  len(holders),
		Approval: waiting[i.ID],
	})
	switch {
	case done:
		u.Stage = "landed"
	case waiting[i.ID]:
		u.Stage = "approval"
	}
	return u
}

// ThemeUnits returns the units of the model: every raft that is done or has members, then every issue in no raft. waiting is the set
// of units the approval queue lists. A raft in active/ is `code` (no record says when a review began), a prepared one `ready`.
func ThemeUnits(m TrackerModel, waiting map[string]bool) []ThemeUnit {
	claimedIssue := make(map[string]bool)
	for _, i := range m.Issues {
		claimedIssue[i.ID] = i.Claimed
	}
	units := []ThemeUnit{}
	for _, r := range m.Rafts {
		if r.State != "done" && !r.Work {
			continue
		}
		designing := slices.ContainsFunc(r.Issues, func(id string) bool { return claimedIssue[id] })
		stage := "ready"
		switch {
		case r.State == "active":
			stage = "code"
		case r.Claimed && !designing:
			stage = "bundle"
		case designing || r.Stage == "new" || r.Stage == "preparing":
			stage = "design"
		}
		u := themeUnit(r.ItemFact, waiting, stage, r.Claimed || designing, append([]string{r.ID}, r.Issues...))
		if u.Stage == "code" {
			u.Since = r.ActiveAt
		}
		units = append(units, u)
	}
	for _, i := range m.Issues {
		if i.Raft != "" || (i.State != "done" && !i.Work) {
			continue
		}
		stage := "idea"
		switch i.Stage {
		case "preparing":
			stage = "design"
		case "prepared":
			stage = "bundle"
		case "active":
			stage = "code"
		}
		units = append(units, themeUnit(i.ItemFact, waiting, stage, i.Claimed, []string{i.ID}))
	}
	return units
}

func (c *ThemeCounts) add(s query.Standing) {
	switch s {
	case query.StandingDone:
		c.Done++
	case query.StandingFlight:
		c.Flight++
	case query.StandingApproval:
		c.Approval++
	case query.StandingOwner:
		c.Owner++
	default:
		c.Open++
	}
}

// BuildThemeFacts returns one row per theme in in.Themes order, then `unsorted` for each project that has units naming none or an
// undefined theme. A theme nothing names stays (it is still a place to start work); `earlier-work` is no row.
func BuildThemeFacts(in ThemeInput) ThemeFacts {
	rows := make(map[themeKey]*ThemeFact)
	var order []themeKey
	row := func(project, name, purpose string) *ThemeFact {
		k := themeKey{project, name}
		if rows[k] == nil {
			rows[k] = &ThemeFact{ID: name, Project: project, Title: name, Purpose: purpose, Workers: []string{}, Units: []ComingUnit{}}
			order = append(order, k)
		}
		return rows[k]
	}
	for _, def := range in.Themes {
		r := row(def.Project, def.Name, def.Purpose)
		r.Deadline = def.Deadline
		r.POC = def.POC
		r.Assignees = slices.Clone(def.Assignees)
	}
	for _, u := range in.Units {
		seen := make(map[string]bool)
		for _, name := range u.Themes {
			if name == query.TributaryEarlier {
				continue
			}
			r := rows[themeKey{u.Project, name}]
			if r == nil {
				r = row(u.Project, query.TributaryUnsorted, query.UnsortedPurpose)
			}
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			r.Counts.add(u.Standing)
			claimedOnly := u.Standing == query.StandingOpen && u.Claimed
			if claimedOnly || u.Standing == query.StandingFlight || u.Standing == query.StandingOwner {
				c := ComingUnit{
					ID:     u.ID,
					Title:  ClipAt(u.Title, TitleCap),
					Stage:  u.Stage,
					Phase:  string(u.Standing),
					Holder: strings.Join(u.Holders, ", "),
					Since:  u.Since,
					IDs:    list(u.IDs),
				}
				if claimedOnly {
					c.Phase, c.ClaimedAt = "claimed", u.ClaimedAt
				}
				r.Units = append(r.Units, c)
			}
			for _, label := range u.Holders {
				if !slices.Contains(r.Workers, label) {
					r.Workers = append(r.Workers, label)
				}
			}
		}
	}
	out := ThemeFacts{Version: ThemesVersion, At: in.At, Live: in.Live, Commit: in.Commit, Themes: []ThemeFact{}}
	if in.Waiting != nil {
		at := in.Waiting.At
		out.ApprovalsAt, out.ApprovalsScope = &at, in.Waiting.Scope
	}
	for _, unsorted := range []bool{false, true} { // every project's defined themes first, then the unsorted rows
		for _, k := range order {
			if (k.name == query.TributaryUnsorted) == unsorted {
				slices.Sort(rows[k].Workers)
				out.Themes = append(out.Themes, *rows[k])
			}
		}
	}
	return out
}

// EncodeThemeFacts returns the JSON text of the facts, the file the daemon reads.
func EncodeThemeFacts(f ThemeFacts) ([]byte, error) {
	return encodeFacts(f)
}
