// Package trackerindex maintains a hot, tree-SHA-invalidated in-memory index of tracker items, dependencies, approvals, claims, and heartbeats.
package trackerindex

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"znile/internal/decisions"
	"znile/internal/explainer"
	"znile/internal/live"
	"znile/internal/projects"
	"znile/internal/stageproof"
	"znile/internal/statebus"
	"znile/internal/trackerfmt"
)

// IndexState classifies the freshness of a Snapshot returned by SnapshotFast.
type IndexState string

const (
	IndexFresh  IndexState = "fresh"
	IndexStale  IndexState = "stale"
	IndexAbsent IndexState = "absent"
)

// IndexKey identifies the exact repository, bus, worktree, and live state a Snapshot was built from.
type IndexKey struct {
	MainCommitSHA    string
	MainTreeSHA      string
	TrackerTreeSHA   string
	StatusRefSHA     string
	ClaimsRefSHA     string
	HeartbeatsRefSHA string
	SpendRefSHA      string
	RefsSig          string
	WorktreesSig     string
	LiveSeq          int64
	RemoteBucket     int64
}

// TributaryDef describes one defined tributary from a project's tributaries.toml.
type TributaryDef struct {
	Name      string   `json:"name"`
	Purpose   string   `json:"purpose"`
	Deadline  string   `json:"deadline,omitempty"`
	POC       string   `json:"poc,omitempty"`
	Assignees []string `json:"assignees,omitempty"`
	Dropped   int      `json:"-"`
}

// SectionPart holds one markdown section heading, body text, and full byte size.
type SectionPart struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
	Size    int    `json:"size,omitempty"`
}

// FencedPart records a contract section truncated by a heading inside a fenced code block.
type FencedPart struct {
	Heading string `json:"heading"`
	Lines   int    `json:"lines"`
}

// GuessFact holds one parsed guess entry from guesses.md.
type GuessFact struct {
	ID    string `json:"id"`
	Step  string `json:"step"`
	When  string `json:"when"`
	Open  string `json:"open"`
	Chose string `json:"chose"`
	Why   string `json:"why"`
}

// ReviewFact holds one review file stem and its parsed verdict.
type ReviewFact struct {
	Name    string `json:"name"`
	Verdict string `json:"verdict"`
}

// CostFact holds optional spend totals for a ticket.
type CostFact struct {
	Tokens  float64 `json:"tokens,omitempty"`
	Minutes float64 `json:"minutes,omitempty"`
}

// LinksFact holds optional PR and branch links for a ticket.
type LinksFact struct {
	PR     string `json:"pr,omitempty"`
	Branch string `json:"branch,omitempty"`
}

// IndexedClaim represents one active claim merged from live.Core or refs/zn/state/*.
type IndexedClaim struct {
	Unit      string  `json:"unit"`
	Activity  string  `json:"activity"`
	Action    string  `json:"action,omitempty"`
	Step      string  `json:"step,omitempty"`
	Worker    string  `json:"worker"`
	Host      string  `json:"host,omitempty"`
	Source    string  `json:"source"`
	Since     float64 `json:"since"`
	Raft      string  `json:"raft,omitempty"`
	Project   string  `json:"project,omitempty"`
	Tributary string  `json:"tributary,omitempty"`
	Risk      string  `json:"risk,omitempty"`
	Model     string  `json:"model,omitempty"`
}

// IndexedWorker represents one worker heartbeat merged from live.Core or refs/zn/state/heartbeats.
type IndexedWorker struct {
	ID        string        `json:"id"`
	CLI       string        `json:"cli"`
	Model     string        `json:"model,omitempty"`
	Account   string        `json:"account,omitempty"`
	Mode      string        `json:"mode,omitempty"`
	State     string        `json:"state"`
	Host      string        `json:"host,omitempty"`
	Started   float64       `json:"started"`
	Heard     float64       `json:"heard"`
	LostSince float64       `json:"lost_since,omitempty"`
	Can       []string      `json:"can"`
	Holds     *IndexedClaim `json:"holds,omitempty"`
}

// IndexedItem stores all parsed metadata, effective overlay state, and preview/approval facts for one issue or raft.
type IndexedItem struct {
	ID                  string
	Kind                string // "issue" or "raft"
	Where               string // "backlog", "active", "done", or "retired"
	Dir                 string
	Doc                 string
	Root                string
	Project             string
	Type                string
	Title               string
	Slug                string
	Raft                string
	Design              string
	Risk                string
	Assignees           []string
	WorkedBy            []string
	DecisionsText       string
	Decisions           *decisions.Document
	DecisionsErrs       []string
	ApprovalMode        string
	UnitMode            string
	ProvenanceText      string
	HasPostCodeApproval bool
	Built               bool
	Tributary           string
	Cohort              string
	Touched             []string
	Created             string
	WontDo              string
	Idea                string
	IdeaStage           string
	Captured            bool
	DocHash             string
	DocBlobSHA          string
	MainStatus          string
	MainStatusRaw       string
	EffectiveStatus     string
	StatusStamp         string
	CloseReason         string
	ApprovalHash        string
	DesignReworkHash    string
	ApprovalContractErr string
	ApprovalWhy         string
	ApprovalState       string // "none", "holds", "changed", "bad"
	ApprovalChanged     []string
	LastApprovalWhen    string
	ReworkStage         string
	ReworkEntries       []trackerfmt.ReworkEntry
	IdeaRefusal         string
	HasExecCheck        bool
	Issues              []string
	DependsOn           []string
	Themes              []string
	Grouped             map[string]string
	Solo                bool
	Single              bool
	Light               bool
	Emergent            bool
	Closed              bool
	DocExists           bool
	LegacyDoc           string
	HasCheckSh          bool
	HasGuesses          bool
	HasApproval         bool
	ApprovalValid       bool
	HasRework           bool
	ReworkOpen          bool
	ReworkSince         *int
	HasOpenHuman        bool
	OpenHuman           []string
	HasQuestions        bool
	HasQuestionsFile    bool
	QuestionsText       string
	HasTrace            bool
	HasWaits            bool
	HasIdeaReview       bool
	IdeaApproved        bool
	Size                int
	GuessesCount        int
	OrderSection        string
	Since               *float64
	Claim               *IndexedClaim

	Problem          string
	Solution         string
	ProblemSize      int
	SolutionSize     int
	DesignParts      []SectionPart
	ExtraParts       []SectionPart
	Preview          trackerfmt.UnitPreview
	Fenced           []FencedPart
	Clipped          bool
	Guesses          []GuessFact
	Reviews          []ReviewFact
	Comments         int
	Cost             *CostFact
	CommittedSpend   []trackerfmt.SpendRow
	BusSpend         []trackerfmt.SpendRow
	Fixes            []string
	ReviewRounds     int
	FindingsTotal    int
	FindingsRound1   int
	GuessesTotal     int
	GuessesUnchanged int
	SendBacks        int
	Links            LinksFact
	DocText          string
	CheckShText      string
	GuessesText      string
	ApprovalText     string
	ReworkText       string
	IdeaReviewText   string
	AcceptanceSpecs  map[string]string
	DisplaySpecs     map[string]string
	ReviewFiles      map[string]string
	Explainer        *explainer.View
	HasExplainer     bool
	ExplainerBlobSHA string
	ExplainerHTML    string
}

// WithdrawnStub describes one removed or renumbered item stub for /api/units parity.
type WithdrawnStub struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Project   string `json:"project"`
	Tributary string `json:"tributary"`
	When      string `json:"when"`
	Subject   string `json:"subject"`
	Fate      string `json:"fate"`
	To        string `json:"to,omitempty"`
}

// WorktreeWaiting holds one unmerged waiting-approval ticket discovered in .worktree/{prep-*,R*}.
type WorktreeWaiting struct {
	ID            string
	Title         string
	Project       string
	Root          string
	Raft          string
	RaftTitle     string
	Single        bool
	Tributary     string
	Themes        []string
	Hash          string
	Why           string
	Place         string
	Branch        string
	Problem       string
	Solution      string
	Design        []SectionPart
	Extra         []SectionPart
	Comments      int
	Fenced        []FencedPart
	Guesses       []GuessFact
	Reviews       []ReviewFact
	Cost          *CostFact
	Links         LinksFact
	Explainer     *explainer.View
	ExplainerHTML string
	Staged        *stageproof.StagedStatus
}

// ItemProblem describes one audit item-code problem reported by list.
type ItemProblem struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

// ReadyHolder records the latest ready commit metadata for an active raft.
type ReadyHolder struct {
	Who        string   `json:"who"`
	When       string   `json:"when"`
	Lands      bool     `json:"lands,omitempty"`
	On         string   `json:"on,omitempty"`
	Ons        []string `json:"ons,omitempty"`
	Optimistic bool     `json:"optimistic,omitempty"`
	Host       string   `json:"host,omitempty"`
}

type cachedStats struct {
	body []byte
	etag string
}

// Snapshot is an immutable point-in-time read-only view of all indexed tracker state.
type Snapshot struct {
	Key                IndexKey
	BuiltAt            float64
	Projects           []projects.Project
	Tributaries        map[string][]TributaryDef
	Items              map[string]*IndexedItem
	ItemIDs            []string
	AllDirs            []IndexedItem
	Withdrawn          []WithdrawnStub
	WithdrawnCut       int
	WorktreeApprovals  []WorktreeWaiting
	Deps               map[string][]string
	ReverseDeps        map[string][]string
	Members            map[string][]string
	Claims             []IndexedClaim
	Workers            []IndexedWorker
	Problems           []ItemProblem
	SharedNumbers      map[string][]string
	ReadyHolders       map[string]ReadyHolder
	DoneAt             map[string]float64
	Templates          map[string]bool
	PreCodeApprovalOff bool

	unitsOnce                sync.Once
	unitsEncoded             EncodedPayload
	themesOnce               sync.Once
	themesEncoded            EncodedPayload
	approvalsOnce            sync.Once
	approvalsEncoded         EncodedPayload
	approvalsDispatchMu      sync.RWMutex
	approvalsDispatchSig     string
	approvalsDispatchEncoded EncodedPayload
	itemCacheMu              sync.RWMutex
	itemCache                map[string]EncodedPayload
	explainerCacheMu         sync.RWMutex
	explainerCache           map[string]EncodedPayload
	statsOnce                sync.Once
	statsBody                []byte
	statsETag                string
	statsCached              atomic.Pointer[cachedStats]
	overlaysApplied          bool

	listCacheMu   sync.RWMutex
	listCache     map[string]ListResult
	statusCacheMu sync.RWMutex
	statusAll     *StatusResult
	workCacheMu   sync.RWMutex
	workCache     map[string]WorkSummary
}

// Stats reports cache hit, miss, tree-skip, and rebuild metrics for an Index.
type Stats struct {
	Hits                int64  `json:"hits"`
	Misses              int64  `json:"misses"`
	TreeSkips           int64  `json:"tree_skips"`
	IncrementalRebuilds int64  `json:"incremental_rebuilds"`
	FullRebuilds        int64  `json:"full_rebuilds"`
	StaleServes         int64  `json:"stale_serves"`
	AbsentServes        int64  `json:"absent_serves"`
	BackgroundRebuilds  int64  `json:"background_rebuilds"`
	RebuildErrors       int64  `json:"rebuild_errors"`
	ViewEncodes         int64  `json:"view_encodes"`
	GzipEncodes         int64  `json:"gzip_encodes"`
	MainCommitSHA       string `json:"main_commit"`
	TrackerTreeSHA      string `json:"tracker_tree"`
	ItemCount           int    `json:"item_count"`
}

// LoaderHooks allows tests to observe git subprocess and rebuild invocations deterministically.
type LoaderHooks struct {
	OnGitExec      func(args []string)
	OnRebuildStart func(ctx context.Context)
}

// Config configures a hot in-memory tracker Index.
type Config struct {
	RepoRoot        string
	GitCommonDir    string
	Env             []string
	LiveCore        *live.Core
	Bus             *statebus.Bus
	LostAfter       time.Duration
	LostRemoveAfter time.Duration
	RebuildTimeout  time.Duration
	Clock           func() time.Time
	Loader          LoaderHooks
	// AsyncWithdrawn moves withdrawn-stub git log scans onto an owned background goroutine outside idx.mu.
	AsyncWithdrawn bool
}

// ListQuery specifies optional filter parameters for QueryList.
type ListQuery struct {
	ProjectRoot string `json:"project_root,omitempty"`
	State       string `json:"state,omitempty"`
	Tributary   string `json:"tributary,omitempty"`
	AbsPaths    bool   `json:"abs_paths,omitempty"`
	RepoRoot    string `json:"repo_root,omitempty"`
}

// ListResult holds the formatted output lines, audit problems, and shared-number warnings for QueryList.
type ListResult struct {
	Lines         []string      `json:"lines"`
	Problems      []ItemProblem `json:"problems"`
	Warnings      []string      `json:"warnings"`
	MainCommitSHA string        `json:"main_commit"`
	TrackerTree   string        `json:"tracker_tree"`
}

// StatusResult holds the single status or full status listing returned by QueryStatus.
type StatusResult struct {
	Status        string   `json:"status,omitempty"`
	Lines         []string `json:"lines,omitempty"`
	MainCommitSHA string   `json:"main_commit"`
	StatusRefSHA  string   `json:"status_ref"`
}

// WorkQuery specifies optional filter parameters for QueryWorkSummary.
type WorkQuery struct {
	Project   string `json:"project,omitempty"`
	Tributary string `json:"tributary,omitempty"`
	Unit      string `json:"unit,omitempty"`
}

// WorkItemSummary captures the indexed facts for one non-done issue in QueryWorkSummary.
type WorkItemSummary struct {
	ID              string   `json:"id"`
	Title           string   `json:"-"`
	Slug            string   `json:"slug,omitempty"`
	Where           string   `json:"where,omitempty"`
	Root            string   `json:"root,omitempty"`
	Project         string   `json:"project,omitempty"`
	Dir             string   `json:"dir,omitempty"`
	Doc             string   `json:"doc,omitempty"`
	Kind            string   `json:"-"`
	Type            string   `json:"type,omitempty"`
	Raft            string   `json:"raft,omitempty"`
	GroupedBy       string   `json:"grouped_by,omitempty"`
	Design          string   `json:"design,omitempty"`
	Risk            string   `json:"risk,omitempty"`
	Tributary       string   `json:"tributary,omitempty"`
	Cohort          string   `json:"cohort,omitempty"`
	Touched         []string `json:"touched,omitempty"`
	Status          string   `json:"status,omitempty"`
	Stamp           string   `json:"stamp,omitempty"`
	Closed          bool     `json:"closed,omitempty"`
	DependsOn       []string `json:"depends_on,omitempty"`
	DepsMet         bool     `json:"deps_met,omitempty"`
	HasCheckSh      bool     `json:"has_check_sh,omitempty"`
	HasGuesses      bool     `json:"-"`
	GuessesCount    int      `json:"-"`
	HasApproval     bool     `json:"-"`
	ApprovalValid   bool     `json:"approval_valid,omitempty"`
	ApprovalState   string   `json:"approval_state,omitempty"`
	HasRework       bool     `json:"has_rework,omitempty"`
	ReworkOpen      bool     `json:"rework_open,omitempty"`
	HasOpenHuman    bool     `json:"has_open_human,omitempty"`
	HasQuestions    bool     `json:"has_questions,omitempty"`
	HasIdeaReview   bool     `json:"-"`
	IdeaApproved    bool     `json:"idea_approved,omitempty"`
	Idea            string   `json:"idea,omitempty"`
	DraftBlock      string   `json:"draft_block,omitempty"`
	Size            int      `json:"size,omitempty"`
	Added           bool     `json:"added,omitempty"`
	Solo            bool     `json:"solo,omitempty"`
	DocBlobSHA      string   `json:"-"`
	EffectiveStatus string   `json:"-"`
}

// WorkRaftSummary captures the indexed facts for one non-done raft in QueryWorkSummary.
type WorkRaftSummary struct {
	ID              string   `json:"id"`
	Slug            string   `json:"slug,omitempty"`
	Title           string   `json:"title,omitempty"`
	Where           string   `json:"where,omitempty"`
	Root            string   `json:"root,omitempty"`
	Project         string   `json:"project,omitempty"`
	Dir             string   `json:"dir,omitempty"`
	Doc             string   `json:"doc,omitempty"`
	Type            string   `json:"type,omitempty"`
	Tributary       string   `json:"tributary,omitempty"`
	Design          string   `json:"design,omitempty"`
	Level           string   `json:"level,omitempty"`
	RoundsProblem   string   `json:"rounds_problem,omitempty"`
	OrderErr        string   `json:"order_err,omitempty"`
	Status          string   `json:"status,omitempty"`
	Stamp           string   `json:"stamp,omitempty"`
	Single          bool     `json:"single,omitempty"`
	Light           bool     `json:"light,omitempty"`
	Issues          []string `json:"issues,omitempty"`
	DependsOn       []string `json:"depends_on,omitempty"`
	DepsMet         bool     `json:"deps_met,omitempty"`
	DesignReady     bool     `json:"design_ready,omitempty"`
	HasQuestions    bool     `json:"has_questions,omitempty"`
	HasTrace        bool     `json:"has_trace,omitempty"`
	EffectiveStatus string   `json:"effective_status,omitempty"`
}

// WorkSummary is the indexed summary returned by QueryWorkSummary and the index-work RPC.
type WorkSummary struct {
	MainCommitSHA      string                 `json:"main_commit"`
	TrackerTreeSHA     string                 `json:"tracker_tree"`
	PreCodeApprovalOff bool                   `json:"pre_code_approval_off"`
	DoneDeps           []string               `json:"done_deps,omitempty"`
	TakenRaftSlugs     []string               `json:"taken_raft_slugs,omitempty"`
	Items              []WorkItemSummary      `json:"items"`
	Rafts              []WorkRaftSummary      `json:"rafts"`
	Claims             []IndexedClaim         `json:"claims"`
	ReadyHolders       map[string]ReadyHolder `json:"ready_holders"`

	ItemsRaw        json.RawMessage `json:"-"`
	RaftsRaw        json.RawMessage `json:"-"`
	ClaimsRaw       json.RawMessage `json:"-"`
	ReadyHoldersRaw json.RawMessage `json:"-"`
}

// ClaimView is a read-only projection of a remote operational claim for web /api/state merging.
type ClaimView struct {
	Unit     string  `json:"unit"`
	Activity string  `json:"activity"`
	Action   string  `json:"action,omitempty"`
	Step     string  `json:"step,omitempty"`
	Worker   string  `json:"worker"`
	Since    float64 `json:"since"`
}

// WorkerView is a read-only projection of a remote operational worker for web /api/state merging.
type WorkerView struct {
	ID        string     `json:"id"`
	CLI       string     `json:"cli"`
	State     string     `json:"state"`
	Mode      string     `json:"mode"`
	Account   string     `json:"account,omitempty"`
	Started   float64    `json:"started"`
	Heard     float64    `json:"heard"`
	LostSince float64    `json:"lost_since,omitempty"`
	Can       []string   `json:"can"`
	Holds     *ClaimView `json:"holds,omitempty"`
}

type layerBuiltKey struct {
	prevSHA string
	brSHA   string
}

const maxLayerBuiltCache = 4096

type fastKeyCall struct {
	done chan struct{}
	key  IndexKey
}

// Index is a thread-safe hot in-memory tracker index manager invalidated by pure-Go ref checks and tree SHAs.
type Index struct {
	cfg    Config
	gitDir string // resolved once in New; immutable thereafter

	mu                 sync.RWMutex
	snap               *Snapshot
	snapPtr            atomic.Pointer[Snapshot]
	invalidated        atomic.Bool
	rebuildInFlight    atomic.Bool
	hits               atomic.Int64
	misses             atomic.Int64
	treeSkips          atomic.Int64
	incrementalRebuild atomic.Int64
	fullRebuild        atomic.Int64
	staleServes        atomic.Int64
	absentServes       atomic.Int64
	backgroundRebuilds atomic.Int64
	rebuildErrors      atomic.Int64
	viewEncodes        atomic.Int64
	gzipEncodes        atomic.Int64
	compactionMap      map[string]string

	// Single-flight fastKey probe coalescing (independent of idx.mu and idx.rebuildMu; never held during I/O).
	fastKeyMu       sync.Mutex
	fastKeySnap     *Snapshot
	fastKeyInFlight *fastKeyCall

	// Single-flight background SWR rebuild coordination (independent of idx.mu; never held while acquiring idx.mu).
	rebuildMu          sync.Mutex
	rebuildRunning     bool
	rebuildPending     bool
	rebuildClosed      bool
	rebuildCtx         context.Context
	rebuildCancel      context.CancelFunc
	rebuildWg          sync.WaitGroup
	onPostRebuildProbe func() // test-only hook invoked after post-pass currentFastKey probe, before rebuildMu re-lock

	// Cached parsed bus records keyed by their composite local|remote ref SHA.
	busStatusSHA string
	busStatus    map[string]statebus.StatusRecord
	busClaimsSHA string
	busClaims    map[string]statebus.HostClaims
	busHbsSHA    string
	busHbs       map[string]statebus.HostHeartbeats
	busSpendSHA  string
	busSpend     map[string]map[string]string

	// Cached worktree approvals keyed by WorktreesSig + MainCommitSHA + RefsSig.
	wtSig     string
	wtMainSHA string
	wtRefsSig string
	wtWaiting []WorktreeWaiting

	// Cached ready holders, done timestamps, templates, and layer branches.
	holdersSHA             string
	holders                map[string]ReadyHolder
	doneAtSHA              string
	doneAt                 map[string]float64
	templatesSHA           string
	templates              map[string]bool
	layerRefsSig           string
	layerActiveSig         string
	layerBranches          map[string]string
	layerBranchRefs        map[string]LayerBranchRef // keyed by short branch name Rxxxx/<pos>/<id>
	layerBranchByRaftIssue map[[2]string]string
	layerBuilt             map[string]bool
	layerBuiltCache        map[layerBuiltKey]bool

	// Strict lock order: idx.mu -> withdrawnMu (never reversed).
	withdrawnMu        sync.Mutex
	withdrawnRaw       []trackerfmt.Withdrawn
	withdrawnSHA       string
	withdrawnTarget    string
	withdrawnFailedSHA string
	withdrawnRunning   bool
	withdrawnClosed    bool
	withdrawnCtx       context.Context
	withdrawnCancel    context.CancelFunc
	withdrawnWg        sync.WaitGroup

	// Cached commit->root tree SHA LRU (bounded to 256).
	commitTree map[string]string
}

// DefaultLostAfter is the default worker silence threshold before remote workers transition to "lost".
const DefaultLostAfter = 900 * time.Second

// DefaultLostRemoveAfter is the default grace period after "lost" before remote workers and claims are evicted.
const DefaultLostRemoveAfter = 1800 * time.Second
