// Package stats provides the pure, stdlib-only stats explorer facts model, query engine, and saved-view store.
package stats

// FactsVersion is the schema version of stats.json.
const FactsVersion = 1

// ViewsVersion is the schema version of stats-views.json.
const ViewsVersion = 1

// MaxSavedViews is the maximum number of named saved views stored in stats-views.json.
const MaxSavedViews = 64

// ReworkKind classifies a step as first-pass or one of three rework kinds.
const (
	ReworkFirstPass     = "first-pass"
	ReworkReviewFinding = "review-finding"
	ReworkSendBack      = "send-back"
	ReworkDefect        = "defect"
)

// RaftRefusal is the canonical refusal message for raft measures or slices.
const RaftRefusal = "rafts are neither a measure nor a slice (2026-11-21 ruling)"

// ListPriceLabel is the canonical label shown with every dollar metric.
const ListPriceLabel = "list price"

// Measures lists every supported measure name in canonical order.
var Measures = []string{
	"list_usd",
	"tokens_in",
	"tokens_out",
	"tokens_cached",
	"tokens_total",
	"ai_seconds",
	"wall_seconds",
	"gate_seconds",
	"lines_added",
	"lines_removed",
	"lines_changed",
	"tickets_feature",
	"tickets_chore",
	"tickets_defect",
	"review_rounds",
	"findings",
	"guesses",
	"send_backs",
	"gate_runs",
	"landings",
	"cache_hit_pct",
	"rework_pct",
	"cost_per_landed_line",
	"first_round_finding_share",
	"unchanged_guess_share",
	"idea_to_landed_seconds",
	"stage_seconds",
	"owner_wait_seconds",
	"worker_wait_seconds",
}

// Slices lists every supported slice dimension (rafts are excluded by the 2026-11-21 ruling).
var Slices = []string{
	"time",
	"ticket_type",
	"risk",
	"tributary",
	"project",
	"stage",
	"model",
	"alias",
	"cli",
	"worker",
	"pass_kind",
	"skills_sha",
	"work_profile",
}

// TimeBuckets lists every supported granularity when slicing by time.
var TimeBuckets = []string{"hour", "day", "week", "month", "year"}

// DivideByModes lists every supported denominator mode.
var DivideByModes = []string{
	"none",
	"hour",
	"day",
	"week",
	"month",
	"year",
	"ticket_feature",
	"ticket_chore",
	"ticket_defect",
	"ticket_all",
	"landed_line",
}

// Ranges lists every supported built-in range including God View Done Timeline presets.
var Ranges = []string{
	"24h", "7d", "30d", "90d", "1y", "all",
	"week", "month", "quarter", "half", "year",
	"6mo", "12mo", "ytd", "2year", "3year",
	"custom",
}

// StepRow records one non-raft step forward and its additive telemetry.
type StepRow struct {
	When               string   `json:"when"`
	Epoch              float64  `json:"epoch"`
	TicketID           string   `json:"ticket_id"`
	TicketType         string   `json:"ticket_type"`
	Risk               string   `json:"risk"`
	Tributary          string   `json:"tributary"`
	Project            string   `json:"project"`
	Stage              string   `json:"stage"`
	Model              string   `json:"model"`
	Alias              string   `json:"alias"`
	CLI                string   `json:"cli"`
	Worker             string   `json:"worker"`
	ReworkKind         string   `json:"rework_kind"`
	SkillsSHA          string   `json:"skills_sha"`
	WorkProfile        string   `json:"work_profile"`
	Landed             bool     `json:"landed"`
	ListUSD            *float64 `json:"list_usd,omitempty"`
	TokensIn           int64    `json:"tokens_in"`
	TokensOut          int64    `json:"tokens_out"`
	TokensCached       int64    `json:"tokens_cached"`
	TokensTotal        int64    `json:"tokens_total"`
	AISeconds          float64  `json:"ai_seconds"`
	WallSeconds        float64  `json:"wall_seconds"`
	GateSeconds        float64  `json:"gate_seconds"`
	LinesAdded         int      `json:"lines_added"`
	LinesRemoved       int      `json:"lines_removed"`
	LinesChanged       int      `json:"lines_changed"`
	ReviewRounds       int      `json:"review_rounds"`
	Findings           int      `json:"findings"`
	FirstRoundFindings int      `json:"first_round_findings"`
	Guesses            int      `json:"guesses"`
	UnchangedGuesses   int      `json:"unchanged_guesses"`
	SendBacks          int      `json:"send_backs"`
	GateRuns           int      `json:"gate_runs"`
	Landings           int      `json:"landings"`
	CausalTargets      []string `json:"causal_targets,omitempty"`
}

// TicketLifecycle records lifecycle durations, wait times, and quality counts for one non-raft ticket.
type TicketLifecycle struct {
	TicketID            string             `json:"ticket_id"`
	TicketType          string             `json:"ticket_type"`
	Risk                string             `json:"risk"`
	Tributary           string             `json:"tributary"`
	Project             string             `json:"project"`
	State               string             `json:"state,omitempty"`
	Landed              bool               `json:"landed"`
	Fixes               []string           `json:"fixes,omitempty"`
	IdeaToLandedSeconds *float64           `json:"idea_to_landed_seconds,omitempty"`
	StageSeconds        map[string]float64 `json:"stage_seconds,omitempty"`
	OwnerWaitSeconds    float64            `json:"owner_wait_seconds"`
	WorkerWaitSeconds   float64            `json:"worker_wait_seconds"`
	ReviewRounds        int                `json:"review_rounds"`
	FindingsTotal       int                `json:"findings_total"`
	FindingsRound1      int                `json:"findings_round1"`
	GuessesTotal        int                `json:"guesses_total"`
	GuessesUnchanged    int                `json:"guesses_unchanged"`
	SendBacks           int                `json:"send_backs"`
}

// StatsFacts is the versioned snapshot stored in <liveDir>/stats.json.
type StatsFacts struct {
	Version int               `json:"version"`
	At      float64           `json:"at"`
	Commit  string            `json:"commit"`
	Steps   []StepRow         `json:"steps"`
	Tickets []TicketLifecycle `json:"tickets"`
}

// Query specifies a stats explorer measure, denominator, slice, range, and optional scope filter.
type Query struct {
	Measure    string   `json:"measure"`
	DivideBy   string   `json:"divide_by"`
	Slice      string   `json:"slice"`
	TimeBucket string   `json:"time_bucket"`
	Range      string   `json:"range"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	TicketIDs  []string `json:"ticket_ids,omitempty"`
	Project    string   `json:"project,omitempty"`
	Tributary  string   `json:"tributary,omitempty"`
	State      string   `json:"state,omitempty"`
}

// ReworkBreakdown separates rework into its three kinds plus their sum.
type ReworkBreakdown struct {
	ReviewFinding float64 `json:"review_finding"`
	SendBack      float64 `json:"send_back"`
	Defect        float64 `json:"defect"`
	Total         float64 `json:"total"`
}

// SliceRow holds the aggregated measure, rework breakdown, and token/ticket counts for one slice key.
type SliceRow struct {
	Key            string          `json:"key"`
	Value          *float64        `json:"value"`
	RawTotal       float64         `json:"raw_total"`
	FirstPass      float64         `json:"first_pass"`
	Rework         ReworkBreakdown `json:"rework"`
	ReworkPct      *float64        `json:"rework_pct"`
	CacheHitPct    *float64        `json:"cache_hit_pct"`
	ListUSDCount   int             `json:"list_usd_count"`
	ListUSDMissing int             `json:"list_usd_missing"`
	TicketsFeature int             `json:"tickets_feature"`
	TicketsChore   int             `json:"tickets_chore"`
	TicketsDefect  int             `json:"tickets_defect"`
}

// QueryResult holds the full result of running QueryFacts over a StatsFacts snapshot.
type QueryResult struct {
	Measure                string             `json:"measure"`
	DivideBy               string             `json:"divide_by"`
	Slice                  string             `json:"slice"`
	TimeBucket             string             `json:"time_bucket"`
	Range                  string             `json:"range"`
	Unit                   string             `json:"unit"`
	ListPriceLabel         string             `json:"list_price_label,omitempty"`
	Total                  *float64           `json:"total"`
	FirstPass              float64            `json:"first_pass"`
	Rework                 ReworkBreakdown    `json:"rework"`
	ReworkPct              *float64           `json:"rework_pct"`
	CacheHitPct            *float64           `json:"cache_hit_pct"`
	CostPerLandedLine      *float64           `json:"cost_per_landed_line"`
	IdeaToLandedMeanSec    *float64           `json:"idea_to_landed_mean_seconds"`
	StageSeconds           map[string]float64 `json:"stage_seconds"`
	OwnerWaitSeconds       float64            `json:"owner_wait_seconds"`
	WorkerWaitSeconds      float64            `json:"worker_wait_seconds"`
	FirstRoundFindingShare *float64           `json:"first_round_finding_share"`
	UnchangedGuessShare    *float64           `json:"unchanged_guess_share"`
	ListUSDCount           int                `json:"list_usd_count"`
	ListUSDMissing         int                `json:"list_usd_missing"`
	Rows                   []SliceRow         `json:"rows"`
}

// SavedView is a named stats explorer query stored in <liveDir>/stats-views.json.
type SavedView struct {
	Name       string `json:"name"`
	Measure    string `json:"measure"`
	DivideBy   string `json:"divide_by"`
	Slice      string `json:"slice"`
	TimeBucket string `json:"time_bucket"`
	Range      string `json:"range"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
}

// SavedViewsDoc is the versioned JSON document stored in <liveDir>/stats-views.json.
type SavedViewsDoc struct {
	Version int         `json:"version"`
	Views   []SavedView `json:"views"`
}
