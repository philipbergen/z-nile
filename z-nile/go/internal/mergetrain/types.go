// Package mergetrain is znlive's speculative merge train: it orders the binding commits of finished rafts, replays each
// onto the slot ahead of it in the git object database (git merge-tree, git commit-tree), and tells each slot's owner (the
// `zn done` that queued it) its next step. It never pushes, fetches or writes a ref, the index, a working tree or the
// configuration: the owner verifies, pushes with its own credential and writes every record.
package mergetrain

import (
	"context"
	"errors"
	"time"
)

// SlotState is where a slot is: queued, verifying, green, landing, landed, failed or canceled.
type SlotState string

// The states of a slot; the last four are ends.
const (
	StateQueued    SlotState = "queued"
	StateVerifying SlotState = "verifying"
	StateGreen     SlotState = "green"
	StateLanding   SlotState = "landing"
	StateLanded    SlotState = "landed"
	StateFailed    SlotState = "failed"
	StateCanceled  SlotState = "canceled"
	StateTimeout   SlotState = "timeout"
)

// The actions of a Line.
const (
	ActionQueued  = "queued"
	ActionWaiting = "waiting"
	ActionVerify  = "verify"
	ActionPush    = "push"
	ActionRebuild = "rebuild"
)

// The results an owner reports.
const (
	ResultVerifiedOK   = "verified-ok"
	ResultVerifiedFail = "verified-fail"
	ResultLanded       = "landed"
	ResultPushRejected = "push-rejected"
	ResultRebuilt      = "rebuilt"
)

// Errors of the train's calls.
var (
	// ErrUsage is a request that cannot be served as it is.
	ErrUsage = errors.New("usage")
	// ErrRoot is a request for another repository's train.
	ErrRoot = errors.New("another repository")
	// ErrQueued is a raft that already holds a slot.
	ErrQueued = errors.New("already queued")
	// ErrFull is a queue at its bound.
	ErrFull = errors.New("full")
	// ErrStale is a report for an older generation or for a slot that has ended.
	ErrStale = errors.New("stale")
	// ErrNotLanded is a landing report origin's main does not show.
	ErrNotLanded = errors.New("not landed")
	// ErrLanding is a cancel of a slot that is landing.
	ErrLanding = errors.New("landing")
	// ErrClosed is a call on a train that has stopped.
	ErrClosed = errors.New("closed")
	// ErrUnavailable is an enqueue the train cannot serve: it has never read origin's main and cannot read it now.
	ErrUnavailable = errors.New("unavailable")
)

// EnqueueRequest is what an owner sends to join the train.
type EnqueueRequest struct{ Root, Raft, Bind, Tip, ForkBase string }

// Slot is one raft's place in the train (JSON as train-status prints it).
type Slot struct {
	ID       string    `json:"slot"`
	Raft     string    `json:"raft"`
	Bind     string    `json:"bind"`
	Tip      string    `json:"tip"`
	ForkBase string    `json:"fork_base"`
	State    SlotState `json:"state"`
	Gen      int64     `json:"gen"`
	Base     string    `json:"base,omitempty"`
	Spec     string    `json:"spec,omitempty"`
	Retries  int       `json:"retries,omitempty"`
	Error    string    `json:"error,omitempty"`
	LandMs   *int64    `json:"land_ms,omitempty"` // from the push line to the accepted landing, by Config.Now
	Enqueued time.Time `json:"enqueued_at"`
}

// Line is one line of an owner's stream: a step (Action) or the end (End).
type Line struct {
	Slot     string `json:"slot"`
	Gen      int64  `json:"gen,omitempty"`
	Action   string `json:"action,omitempty"` // queued, waiting, verify, push or rebuild
	Spec     string `json:"spec,omitempty"`
	Base     string `json:"base,omitempty"`
	HeldBy   string `json:"held_by,omitempty"`
	Position int    `json:"position,omitempty"`
	End      string `json:"end,omitempty"` // landed, failed, canceled or timeout
	Landed   string `json:"landed,omitempty"`
	Why      string `json:"why,omitempty"`
}

// Report is an owner's answer to a step.
type Report struct {
	Slot   string
	Gen    int64
	Result string // verified-ok, verified-fail, landed, push-rejected or rebuilt
	SHA    string // landed: the commit pushed; push-rejected: origin's main as fetched; rebuilt: the new bind
	Why    string
}

// Status is the train's snapshot.
type Status struct {
	OriginMain string `json:"origin_main"`
	Queue      []Slot `json:"queue"`
	History    []Slot `json:"history"`
}

// Ops is the train's reach into git and the clock. Every git call is a read or writes objects only.
type Ops interface {
	// Replay returns the commit that lands bind on base (replay.go).
	Replay(ctx context.Context, bind, base string) (ReplayResult, error)
	// RemoteMain is origin's main, read with git ls-remote.
	RemoteMain(ctx context.Context) (string, error)
	// HasCommit reports whether the object store holds the commit.
	HasCommit(ctx context.Context, sha string) bool
	// Contains reports whether ancestor is an ancestor of (or is) descendant.
	Contains(ctx context.Context, ancestor, descendant string) bool
	// Parents is a commit's parents, in order.
	Parents(ctx context.Context, sha string) ([]string, error)
	// Now is the clock.
	Now() time.Time
}

// Config configures a train; zero values take the defaults.
type Config struct {
	Root          string        // the repository the train serves (physical path)
	MaxQueue      int           // 16, clamped 1..64
	MaxVerifying  int           // 1: concurrent slots allowed in StateVerifying
	LandTimeout   time.Duration // 60 s: a push line's owner reports within it
	VerifyTimeout time.Duration // 30 m: a verify line's owner reports within it
	SlotLifetime  time.Duration // 2 h
	MaxRetries    int           // 5: rebuilds of the head slot when main keeps moving
	History       int           // 64
	Ops           Ops
	// TickEvery is how often the train looks at its time limits (default: a quarter of the shortest limit, 10 ms..1 s).
	TickEvery time.Duration
}

// The defaults of Config.
const (
	DefaultMaxQueue      = 16
	DefaultMaxVerifying  = 1
	DefaultLandTimeout   = 60 * time.Second
	DefaultVerifyTimeout = 30 * time.Minute
	DefaultSlotLifetime  = 2 * time.Hour
	DefaultMaxRetries    = 5
	DefaultHistory       = 64
)

// withDefaults fills the zero values of cfg.
func (cfg Config) withDefaults() Config {
	if cfg.MaxQueue <= 0 {
		cfg.MaxQueue = DefaultMaxQueue
	}
	cfg.MaxQueue = min(max(cfg.MaxQueue, 1), 64)
	if cfg.MaxVerifying <= 0 {
		cfg.MaxVerifying = DefaultMaxVerifying
	}
	if cfg.LandTimeout <= 0 {
		cfg.LandTimeout = DefaultLandTimeout
	}
	if cfg.VerifyTimeout <= 0 {
		cfg.VerifyTimeout = DefaultVerifyTimeout
	}
	if cfg.SlotLifetime <= 0 {
		cfg.SlotLifetime = DefaultSlotLifetime
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = DefaultMaxRetries
	}
	if cfg.History <= 0 {
		cfg.History = DefaultHistory
	}
	if cfg.TickEvery <= 0 {
		cfg.TickEvery = min(max(min(cfg.LandTimeout, cfg.VerifyTimeout, cfg.SlotLifetime)/4, 10*time.Millisecond), time.Second)
	}
	return cfg
}
