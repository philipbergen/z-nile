// Package board builds the tracker board: one self-contained page made from one read of the tracker, and, in the main checkout, the
// facts the app shows from that same read.
package board

import (
	"znile/internal/budget"
	"znile/internal/cmd/query"
	"znile/internal/kzone"
)

// Groups are the ids of a view by what can be done with them.
type Groups struct {
	Ready []string `json:"ready"`
	Not   []string `json:"not"`
	Done  []string `json:"done"`
}

// Views are the groups of the rafts and of the issues.
type Views struct {
	Rafts  Groups `json:"rafts"`
	Issues Groups `json:"issues"`
}

// Dispatch is the dispatcher's run state for an id, and whether the run waits for answers in questions.md.
type Dispatch struct {
	Step      string `json:"step"`
	Outcome   string `json:"outcome"`
	Model     string `json:"model"`
	Questions bool   `json:"questions"`
}

// Rounds are the review rounds of a raft: its own, its members' and those of the rafts retired into it.
type Rounds struct {
	Design int `json:"design"`
	Code   int `json:"code"`
}

// Spend is what an issue has spent, from its spend.md.
type Spend struct {
	Minutes float64  `json:"minutes"`
	Tokens  int64    `json:"tokens"`
	Added   int      `json:"added"`
	Removed int      `json:"removed"`
	Models  []string `json:"models"`
}

// Raft is a raft as the board shows it.
type Raft struct {
	ID              string      `json:"id"`
	Kind            string      `json:"kind"` // "raft"
	Type            string      `json:"type"`
	Label           string      `json:"label"` // its members' one type, "mix", or its own type
	Title           string      `json:"title"`
	State           string      `json:"state"` // backlog, active or done, from the directory
	Design          string      `json:"design"`
	Status          string      `json:"status"` // done, active, ready, reviewed or draft
	Stage           string      `json:"stage"`  // the effective status
	Blocked         string      `json:"blocked,omitempty"`
	BlockedQuestion string      `json:"blockedQuestion,omitempty"`
	Single          bool        `json:"single"`
	Pseudo          bool        `json:"pseudo"`
	Issues          []string    `json:"issues"`
	DependsOn       []string    `json:"dependsOn"`
	Dependents      []string    `json:"dependents"`
	BlockedBy       []string    `json:"blockedBy"` // unfinished dependencies: rafts and issues in no raft
	TopLevel        bool        `json:"topLevel"`
	WaitsOn         []string    `json:"waitsOn"`
	Band            *int        `json:"band"` // steps from workable; nil for a done raft
	Unblocks        int         `json:"unblocks"`
	Command         string      `json:"command,omitempty"`
	Body            string      `json:"body"`
	Project         string      `json:"project"`
	Tributary       string      `json:"tributary"`
	InFlight        bool        `json:"inFlight"`
	Themes          []string    `json:"themes"`
	Questions       bool        `json:"questions"` // its folder holds questions.md
	Claimed         bool        `json:"claimed"`   // a stored `preparing-...` stamp
	Asks            bool        `json:"asks"`      // it or a member holds questions.md
	Holders         []string    `json:"holders"`
	ClaimedAt       string      `json:"claimedAt,omitempty"`
	ActiveAt        *float64    `json:"activeAt"`
	Work            bool        `json:"work"`     // an open raft that has members
	Launched        bool        `json:"launched"` // a branch of it exists, local or on origin
	Branch          string      `json:"branch,omitempty"`
	Worktree        string      `json:"worktree,omitempty"`
	DoneAt          *float64    `json:"doneAt"`
	DoneFrom        string      `json:"doneFrom,omitempty"` // "history" or "spend"
	Rounds          Rounds      `json:"rounds"`
	Dispatch        *Dispatch   `json:"dispatch"`
	Provenance      []ProvEntry `json:"provenance,omitempty"`
}

// Issue is an issue as the board shows it. A member takes its raft's tributary; OwnLine keeps its own.
type Issue struct {
	ID              string      `json:"id"`
	Kind            string      `json:"kind"` // "issue"
	Type            string      `json:"type"`
	Label           string      `json:"label"`
	Title           string      `json:"title"`
	State           string      `json:"state"`
	Design          string      `json:"design"`
	Idea            string      `json:"-"`
	Status          string      `json:"status"`
	Stage           string      `json:"stage"`
	Blocked         string      `json:"blocked,omitempty"`
	BlockedQuestion string      `json:"blockedQuestion,omitempty"`
	Raft            string      `json:"raft,omitempty"` // left out when it names none, or one that does not exist
	DependsOn       []string    `json:"dependsOn"`
	Dependents      []string    `json:"dependents"` // the rafts that depend on an issue in no raft
	WaitsOn         []string    `json:"waitsOn"`
	Band            *int        `json:"band"`
	Unblocks        int         `json:"unblocks"`
	Tributary       string      `json:"tributary"`
	InFlight        bool        `json:"inFlight"`
	Themes          []string    `json:"themes"`
	Questions       bool        `json:"questions"`
	Claimed         bool        `json:"claimed"`
	Asks            bool        `json:"asks"`
	Holders         []string    `json:"holders"`
	ClaimedAt       string      `json:"claimedAt,omitempty"`
	OwnLine         string      `json:"ownLine"`
	Work            bool        `json:"work"` // an open issue in no raft
	Emergent        bool        `json:"emergent"`
	Waiting         bool        `json:"waiting,omitempty"`
	Found           string      `json:"found,omitempty"`
	Command         string      `json:"command,omitempty"`
	Body            string      `json:"body"`
	Project         string      `json:"project"`
	Column          string      `json:"column"`
	DoneAt          *float64    `json:"doneAt"`
	DoneFrom        string      `json:"doneFrom,omitempty"`
	Risk            string      `json:"risk,omitempty"`
	Assignees       []string    `json:"assignees,omitempty"`
	Since           *float64    `json:"since,omitempty"`
	Age             *float64    `json:"age"`
	Spend           Spend       `json:"spend"`
	Dispatch        *Dispatch   `json:"dispatch"`
	Provenance      []ProvEntry `json:"provenance,omitempty"`
}

// Project is a registered project.
type Project struct {
	Name string `json:"name"`
	Root string `json:"root"`
}

// FlowBand is the open units a number of steps from workable, the most-unblocking first.
type FlowBand struct {
	N   int      `json:"n"`
	IDs []string `json:"ids"`
}

// Flow is the open units by band, plus per-tributary ranked bands and eligible ID lists.
type Flow struct {
	Bands             []FlowBand                       `json:"bands"`
	TributaryBands    map[string]map[string][]FlowBand `json:"tributaryBands,omitempty"`
	TributaryEligible map[string]map[string][]string   `json:"tributaryEligible,omitempty"`
}

// ChartCaptions are the captions of a project's charts by range.
type ChartCaptions struct {
	Rounds map[string]string `json:"rounds"`
	Tokens map[string]string `json:"tokens"`
}

// ProjectCharts are a project's charts as SVG by range.
type ProjectCharts struct {
	Rounds   map[string]string `json:"rounds"`
	Tokens   map[string]string `json:"tokens"`
	Captions ChartCaptions     `json:"captions"`
}

// ClosedItem is an item that left the flow without landing (a closed issue or a retired raft).
type ClosedItem struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"` // "issue" or "raft"
	Title     string `json:"title"`
	Project   string `json:"project"`
	Tributary string `json:"tributary,omitempty"`
	Stage     string `json:"stage"`  // always "closed"
	Reason    string `json:"reason"` // "closed" (won't do) or "retired" (folded raft)
}

// Model is everything the page shows; it is embedded in the page whole.
type Model struct {
	Rafts       []Raft                             `json:"rafts"`
	Issues      []Issue                            `json:"issues"`
	Closed      []ClosedItem                       `json:"closed,omitempty"`
	Views       Views                              `json:"views"`
	Tributaries map[string][]query.TributaryRow    `json:"tributaries"`
	Budgets     map[string]budget.Status           `json:"budgets,omitempty"`
	Flow        Flow                               `json:"flow"`
	Home        map[string]string                  `json:"home"`
	InitialView string                             `json:"initialView"`
	Stats       Stats                              `json:"stats"`
	Projects    []Project                          `json:"projects"`
	Columns     map[string]map[string][]ColumnBand `json:"columns"`
	Charts      map[string]ProjectCharts           `json:"charts"`
	AsOf        *float64                           `json:"asOf"`
	Live        *Live                              `json:"live"`
	History     bool                               `json:"history"` // false without git history: done times come from spend rows alone
	Windows     []int                              `json:"windows"`
	Window      int                                `json:"window"`
	Ranges      []ChartRange                       `json:"ranges"`
	Range       string                             `json:"range"`
	Problems    []string                           `json:"problems"` // what the board could not read or settle
	NoPass      string                             `json:"noPass,omitempty"`
	Published   bool                               `json:"published,omitempty"`
	Kzone       *kzone.Status                      `json:"kzone,omitempty"`
}
