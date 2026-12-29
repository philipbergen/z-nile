// Package live is the live layer's core: one machine's workers, claims and event log, as pure
// functions of requests and events. It opens no socket and no file.
package live

import "time"

// Proto is the wire protocol version every request carries.
const Proto = 1

// Tags are the caller's own labels, carried unchanged on a claim and on its events.
type Tags struct {
	Raft      string `json:"raft,omitempty"`
	Project   string `json:"project,omitempty"`
	Tributary string `json:"tributary,omitempty"`
	Risk      string `json:"risk,omitempty"`
	Round     int    `json:"round,omitempty"`
	Model     string `json:"model,omitempty"`
}

// Event is one append-only record. Beats are not events. Times are epoch seconds with milliseconds.
type Event struct {
	Seq      int64    `json:"seq"`
	At       float64  `json:"at"`
	Kind     string   `json:"kind"`
	Host     string   `json:"host,omitempty"`
	Worker   string   `json:"worker,omitempty"`
	CLI      string   `json:"cli,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Activity string   `json:"activity,omitempty"`
	Action   string   `json:"action,omitempty"`
	Step     string   `json:"step,omitempty"`
	Needs    string   `json:"needs,omitempty"`
	Limits   []string `json:"limits,omitempty"`
	Tags
	Outcome      string   `json:"outcome,omitempty"`
	Tokens       int64    `json:"tokens,omitempty"`
	TokensIn     int64    `json:"tokens_in,omitempty"`
	TokensOut    int64    `json:"tokens_out,omitempty"`
	TokensCached int64    `json:"tokens_cached,omitempty"`
	ListUSD      *float64 `json:"list_usd,omitempty"`
	Seconds      int64    `json:"seconds,omitempty"` // AI seconds
	Wall         int64    `json:"wall,omitempty"`    // wall-clock seconds, when a caller measures them apart
	GateSeconds  float64  `json:"gate_seconds,omitempty"`
	LinesAdded   int      `json:"lines_added,omitempty"`
	LinesRemoved int      `json:"lines_removed,omitempty"`
	GateRuns     int      `json:"gate_runs,omitempty"`
	Landings     int      `json:"landings,omitempty"`
	ReviewRounds int      `json:"review_rounds,omitempty"`
	Findings     int      `json:"findings,omitempty"`
	Guesses      int      `json:"guesses,omitempty"`
	SendBacks    int      `json:"send_backs,omitempty"`
	SkillsSHA    string   `json:"skills_sha,omitempty"`
	WorkProfile  string   `json:"work_profile,omitempty"`
	ReworkKind   string   `json:"rework_kind,omitempty"`
	Alias        string   `json:"alias,omitempty"`
	Ref          string   `json:"ref,omitempty"`
	Reason       string   `json:"reason,omitempty"`
	// Worker fields of a registered event, so a replay restores the worker.
	PID     int      `json:"pid,omitempty"`
	Start   string   `json:"start,omitempty"`
	Session string   `json:"session,omitempty"`
	Mode    string   `json:"mode,omitempty"`
	Can     []string `json:"can,omitempty"`
	Account string   `json:"account,omitempty"` // the label the owner gave this terminal (f0420)
	// Declared marks a registered event's model as only declared (f0421): the mark is not part of the model.
	Declared bool `json:"declared,omitempty"`
}

// Worker is one running worker's record.
type Worker struct {
	ID        string   `json:"id"`
	CLI       string   `json:"cli"`
	Can       []string `json:"can,omitempty"`
	Host      string   `json:"host,omitempty"`
	PID       int      `json:"pid"`
	Start     string   `json:"start,omitempty"`
	Session   string   `json:"session,omitempty"`
	Mode      string   `json:"mode"`
	Account   string   `json:"account,omitempty"`  // a short label to tell one AI account from another; never a credential
	Model     string   `json:"model,omitempty"`    // the model the session named at registration (f0421); fixed for its life
	Declared  bool     `json:"declared,omitempty"` // the model is only declared: no session file the engine reads names it
	Started   float64  `json:"started"`
	Heard     float64  `json:"heard"`
	State     string   `json:"state"` // idle, working or lost
	Stop      bool     `json:"stop,omitempty"`
	Seen      int64    `json:"seen"`
	LostSince float64  `json:"lost_since,omitempty"` // epoch seconds of the `lost` event while the worker is lost
	Reg       int64    `json:"registered_seq"`       // the seq of the event that created this worker (this registration)

	heard time.Duration // monotonic time of the last sign of life; the epoch Heard is for records only
}

// Claim is one activity of one unit held by one worker.
type Claim struct {
	Unit     string   `json:"unit"`
	Activity string   `json:"activity"`
	Action   string   `json:"action,omitempty"`
	Step     string   `json:"step,omitempty"`
	Needs    string   `json:"needs,omitempty"`
	Limits   []string `json:"limits,omitempty"`
	Worker   string   `json:"worker"`
	Since    float64  `json:"since"`
	Tags
}

// Progress holds the latest live step summary for one CLI session.
type Progress struct {
	Session   string  `json:"session"`
	Skill     string  `json:"skill,omitempty"`
	Unit      string  `json:"unit,omitempty"`
	Status    string  `json:"status,omitempty"`
	Done      string  `json:"done,omitempty"`
	Now       string  `json:"now,omitempty"`
	Next      string  `json:"next,omitempty"`
	DoneCount int     `json:"done_count,omitempty"`
	Total     int     `json:"total,omitempty"`
	UpdatedAt float64 `json:"updated_at"`
}

// MaxProgress bounds the sessions whose progress is kept; a new one above it evicts the oldest.
const MaxProgress = 64

// Snapshot is the state at one seq, written at exit.
type Snapshot struct {
	Seq     int64     `json:"seq"`
	Workers []*Worker `json:"workers"`
	Claims  []*Claim  `json:"claims"`
	// Progress is each session's latest step summary, sorted by session.
	Progress []*Progress `json:"progress,omitempty"`
	// Paused reports whether global worker dispatch is paused.
	Paused bool `json:"paused,omitempty"`
	// PausedUnits lists individually paused unit ids in sorted order.
	PausedUnits []string `json:"paused_units,omitempty"`
}

// Request is the one request shape on the wire; fields an op does not use are ignored.
type Request struct {
	Op       string         `json:"op"`
	Dir      string         `json:"dir"`
	Proto    int            `json:"proto"`
	Worker   string         `json:"worker,omitempty"`
	CLI      string         `json:"cli,omitempty"`
	As       string         `json:"as,omitempty"`
	PID      int            `json:"pid,omitempty"`
	Session  string         `json:"session,omitempty"`
	Mode     string         `json:"mode,omitempty"`
	Account  string         `json:"account,omitempty"`
	Can      []string       `json:"can,omitempty"`
	Unit     string         `json:"unit,omitempty"`
	Activity string         `json:"activity,omitempty"`
	Action   string         `json:"action,omitempty"`
	Step     string         `json:"step,omitempty"`
	Needs    string         `json:"needs,omitempty"`
	Limit    map[string]int `json:"limit,omitempty"`
	Tags
	Outcome      string   `json:"outcome,omitempty"`
	Tokens       int64    `json:"tokens,omitempty"`
	TokensIn     int64    `json:"tokens_in,omitempty"`
	TokensOut    int64    `json:"tokens_out,omitempty"`
	TokensCached int64    `json:"tokens_cached,omitempty"`
	ListUSD      *float64 `json:"list_usd,omitempty"`
	Seconds      int64    `json:"seconds,omitempty"`
	Wall         int64    `json:"wall,omitempty"`
	GateSeconds  float64  `json:"gate_seconds,omitempty"`
	LinesAdded   int      `json:"lines_added,omitempty"`
	LinesRemoved int      `json:"lines_removed,omitempty"`
	GateRuns     int      `json:"gate_runs,omitempty"`
	Landings     int      `json:"landings,omitempty"`
	ReviewRounds int      `json:"review_rounds,omitempty"`
	Findings     int      `json:"findings,omitempty"`
	Guesses      int      `json:"guesses,omitempty"`
	SendBacks    int      `json:"send_backs,omitempty"`
	SkillsSHA    string   `json:"skills_sha,omitempty"`
	WorkProfile  string   `json:"work_profile,omitempty"`
	ReworkKind   string   `json:"rework_kind,omitempty"`
	Alias        string   `json:"alias,omitempty"`
	Ref          string   `json:"ref,omitempty"`
	Reason       string   `json:"reason,omitempty"`
	Kind         string   `json:"kind,omitempty"` // emit: the kind; events: the filter
	Since        *int64   `json:"since,omitempty"`
	Follow       bool     `json:"follow,omitempty"`
	Timeout      float64  `json:"timeout,omitempty"`
	Port         int      `json:"port,omitempty"`          // app: the TCP port to serve on, 0 for any free one
	Page         string   `json:"page,omitempty"`          // app: the absolute path of the app page
	Owner        bool     `json:"owner,omitempty"`         // app: mint and return an owner token fragment when invoked by a clean human terminal
	ExplicitPage bool     `json:"explicit_page,omitempty"` // app: true when --page was passed explicitly by the caller
	OwnerHome    string   `json:"owner_home,omitempty"`    // app --owner: verified owner caller's HOME
	OwnerPath    string   `json:"owner_path,omitempty"`    // app --owner: verified owner caller's sanitized PATH
	OwnerEnv     []string `json:"owner_env,omitempty"`     // app --owner: test fence env vars (applied only when named)
	// The fields of a progress op: the session's step summary.
	Skill     string `json:"skill,omitempty"`
	Status    string `json:"status,omitempty"`
	Done      string `json:"done,omitempty"`
	Now       string `json:"now,omitempty"`
	Next      string `json:"next,omitempty"`
	DoneCount int    `json:"done_count,omitempty"`
	Total     int    `json:"total,omitempty"`
	// Pool carries parameters for pool-exec and pool-drain ops.
	Pool *PoolRequest `json:"pool,omitempty"`
	// Index and bus-sync request parameters for hot trackerindex and operational state bus RPCs.
	State      string `json:"state,omitempty"`
	HeadCommit string `json:"head_commit,omitempty"`
	Channel    string `json:"channel,omitempty"`
	One        bool   `json:"one,omitempty"`
	Released   bool   `json:"released,omitempty"`
	GivenBack  bool   `json:"given_back,omitempty"`
	AbsPaths   bool   `json:"abs_paths,omitempty"`
	RepoRoot   string `json:"repo_root,omitempty"`
	// Train carries the parameters of the merge train's ops (train-enqueue, train-report, train-status, train-cancel).
	Train *TrainRequest `json:"train,omitempty"`
}

// TrainRequest carries the parameters of a merge train op over the wire.
type TrainRequest struct {
	Root     string `json:"root,omitempty"`
	Raft     string `json:"raft,omitempty"`
	Bind     string `json:"bind,omitempty"`
	Tip      string `json:"tip,omitempty"`
	ForkBase string `json:"fork_base,omitempty"`
	Slot     string `json:"slot,omitempty"`
	Gen      int64  `json:"gen,omitempty"`
	Result   string `json:"result,omitempty"`
	SHA      string `json:"sha,omitempty"`
	Why      string `json:"why,omitempty"`
}

// PoolRequest carries parameters for a pooled test execution or pool drain over the wire.
type PoolRequest struct {
	CheckoutRoot string   `json:"checkout_root,omitempty"`
	Home         string   `json:"home,omitempty"`
	Kind         string   `json:"kind,omitempty"`
	ToolPin      string   `json:"tool_pin,omitempty"`
	Cwd          string   `json:"cwd,omitempty"`
	Command      []string `json:"command,omitempty"`
	Env          []string `json:"env,omitempty"`
	Ceilings     []string `json:"ceilings,omitempty"`
	CPULimit     int      `json:"cpu_limit,omitempty"`
	// CallerCPU is the client's own soft RLIMIT_CPU in seconds, -1 when it has none, 0 (omitted) when not sent.
	CallerCPU   int64    `json:"caller_cpu,omitempty"`
	ScratchDir  string   `json:"scratch_dir,omitempty"`
	RealGitDirs []string `json:"real_git_dirs,omitempty"`
}

// Reply is one JSON object: always ok and seq; a refusal adds refused and why.
type Reply map[string]any

// OK reports whether the reply is a success.
func (r Reply) OK() bool { b, _ := r["ok"].(bool); return b }

// Refused returns the refusal word, or "" for a success.
func (r Reply) Refused() string { s, _ := r["refused"].(string); return s }

// Sink stores an event durably before its reply is sent.
type Sink interface{ Append(Event) error }

// Proc is what ps says about one process.
type Proc struct {
	Start  string // the start time as ps prints it
	Zombie bool   // ended but not yet reaped by its parent
}

// Prober looks at operating-system processes.
type Prober interface {
	// Alive is a signal-0 check; permission denied counts as alive.
	Alive(pid int) bool
	// Procs asks ps about the pids in one call; a pid ps does not know is absent. An error means ps itself failed.
	Procs(pids []int) (map[int]Proc, error)
}

// Config builds a Core.
type Config struct {
	Host      string
	Now       func() time.Time     // wall clock: the epoch times of records
	Mono      func() time.Duration // monotonic clock: every comparison of silence; default time.Since(start)
	TickEvery time.Duration        // the interval Tick is called at; 0 turns off the late-tick (sleep) check
	Sink      Sink
	Probe     Prober
	LostAfter time.Duration
}
