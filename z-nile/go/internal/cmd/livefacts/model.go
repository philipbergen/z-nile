package livefacts

// ItemFact is what the themes and units facts read of one issue or raft of the board's model.
type ItemFact struct {
	ID          string
	Title       string
	Body        string
	Project     string
	State       string   // "backlog", "active" or "done", from the directory
	Stage       string   // the effective status: new, preparing, prepared, active or done
	Tributary   string   // its own tributary; `unsorted` or `earlier-work` when it has no line
	Themes      []string // every tributary it belongs to
	DependsOn   []string
	Holders     []string // the live workers that hold it or a member now
	Claimed     bool     // a stored `preparing-...` stamp
	ClaimedAt   string   // the day the stamp was written, where git says
	Asks        bool     // it or a member holds questions.md
	DesignStage string   // frontmatter `design:` stage ("draft", "reviewed", or "ready")
	Idea        string   // frontmatter `idea:` key ("queued", "unchallenged", "challenged")
	IdeaStage   string   // classified backlog idea maturation stage
	OpenHuman   []string // unresolved `## Open to the human` finding identifiers
	InFlight    bool     // it is in active/
	Work        bool     // an open raft with members, or an open issue in no raft
}

// IssueFact is an issue of the model.
type IssueFact struct {
	ItemFact
	Raft      string   // "" when none
	Risk      string   // its `risk:` level ("normal" when absent, "" when invalid)
	Assignees []string // optional ticket assignees from frontmatter
	Since     *float64 // when its current status began (history's last open spell), UTC epoch seconds
	DoneAt    *float64 // when it entered done/, UTC epoch seconds
}

// RaftItemFact is a raft of the model.
type RaftItemFact struct {
	ItemFact
	Issues   []string // member issue ids
	ActiveAt *float64 // when it last arrived in active/, epoch seconds
	DoneAt   *float64 // when it entered done/, UTC epoch seconds
}

// Dropped is a document the board keeps out of its cards and counts but the units index lists: a closed ticket or a retired raft.
type Dropped struct {
	ID        string
	Kind      string // "issue" or "raft"
	State     string // "closed" or "retired"
	Title     string
	Project   string
	Tributary string // its own `tributary:` line, "" when none
}

// TrackerModel is the tracker as the board read it once, for the facts made from the same read.
type TrackerModel struct {
	Themes  []ThemeDef // the defined tributaries, per project in the registry's order, each project's in file order
	Issues  []IssueFact
	Rafts   []RaftItemFact
	Dropped []Dropped
	Live    bool // the live layer answered when the model was made
}
