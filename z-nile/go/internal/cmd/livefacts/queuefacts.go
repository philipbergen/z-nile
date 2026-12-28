package livefacts

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
)

// QueueFile is the filename of the queue facts snapshot inside <liveDir>.
const QueueFile = "queue.json"

// QueueFactsVersion is the schema version of queue.json.
const QueueFactsVersion = 1

// QueueNextPick is one ranked next action from iterative work.Decide simulation.
type QueueNextPick struct {
	Rank     int    `json:"rank"`
	Unit     string `json:"unit"`
	Ticket   string `json:"ticket,omitempty"`
	Activity string `json:"activity"`
	Why      string `json:"why"`
}

// QueueSkip is one open raft or backlog issue skipped by the planner.
type QueueSkip struct {
	Unit     string `json:"unit"`
	Category string `json:"category"`
	Why      string `json:"why"`
}

// QueueClaimRecord is one live, active, or preparing claim surfaced in queue.json.
type QueueClaimRecord struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	State      string `json:"state"`
	Releasable bool   `json:"releasable"`
	Worker     string `json:"worker"`
	AgeSec     int64  `json:"age_sec"`
	Why        string `json:"why"`
}

// QueueFacts is the structured queue and claim snapshot written to <liveDir>/queue.json.
type QueueFacts struct {
	Version   int                `json:"version"`
	At        int64              `json:"at"`
	Commit    string             `json:"commit"`
	NextPicks []QueueNextPick    `json:"next_picks"`
	Skipped   []QueueSkip        `json:"skipped"`
	Claims    []QueueClaimRecord `json:"claims"`
}

// DefaultQueueCollector is wired by cmd/zn to internal/cmd/work.CollectQueueFacts so livefacts stays cycle-free.
var DefaultQueueCollector func(ctx context.Context, env guardutil.Env, mainRoot, commit string) (QueueFacts, error)

// EncodeQueueFacts encodes f as canonical single-line JSON with non-nil slices.
func EncodeQueueFacts(f QueueFacts) ([]byte, error) {
	if f.Version == 0 {
		f.Version = QueueFactsVersion
	}
	f.NextPicks = list(f.NextPicks)
	f.Skipped = list(f.Skipped)
	f.Claims = list(f.Claims)
	return encodeFacts(f)
}

func queueDigestBytes(f QueueFacts) ([]byte, error) {
	cp := f
	cp.At = 0
	return EncodeQueueFacts(cp)
}

// WriteQueue atomically replaces dir/queue.json when its canonical content (excluding At) changed.
func WriteQueue(dir string, f QueueFacts) (bool, error) {
	content, err := EncodeQueueFacts(f)
	if err != nil {
		return false, err
	}
	target := filepath.Join(dir, QueueFile)
	if priorRaw, err := readPrior(target); err == nil {
		var prior QueueFacts
		if json.Unmarshal(priorRaw, &prior) == nil {
			prevDig, e1 := queueDigestBytes(prior)
			nextDig, e2 := queueDigestBytes(f)
			if e1 == nil && e2 == nil && bytes.Equal(prevDig, nextDig) {
				return false, nil
			}
		}
	}
	if err := writeFacts(dir, QueueFile, content); err != nil {
		return false, err
	}
	return true, nil
}

// RefreshQueue collects and writes <liveDir>/queue.json when live facts are enabled and pokes listeners on change.
func RefreshQueue(ctx context.Context, env guardutil.Env, mainRoot, commit string) error {
	dir := LiveDir(mainRoot, env.Environ)
	if dir == "" || DefaultQueueCollector == nil {
		return nil
	}
	facts, err := DefaultQueueCollector(ctx, env, mainRoot, commit)
	if err != nil {
		return err
	}
	wrote, err := WriteQueue(dir, facts)
	if err != nil {
		return err
	}
	if wrote {
		stateutil.LiveFactsPoke(ctx, env, "queue")
	}
	return nil
}
