package stateutil

import (
	"context"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/live"
)

// Snapshot is the workers and the claims as the live daemon holds them, and the time they were taken.
type Snapshot struct {
	At      int64
	Workers []any
	Claims  []any
}

// LiveSnapshot asks the daemon for its workers and claims; nil when the live layer is off or does not answer. It never starts a
// daemon, and an answer that does not come silences no later event.
func LiveSnapshot(ctx context.Context, env guardutil.Env) *Snapshot {
	env = env.Normalized()
	list := func(op string) ([]any, bool) {
		code, reply := ask(ctx, env, op, nil, live.Request{Op: op}, false)
		if code != 0 || reply == nil {
			return nil, false
		}
		switch got := reply[op].(type) {
		case []any:
			return got, true
		case map[string]any: // an empty list that crossed from Luau
			return nil, len(got) == 0
		}
		return nil, false
	}
	workers, ok := list("workers")
	if !ok {
		return nil
	}
	claims, ok := list("claims")
	if !ok {
		return nil
	}
	return &Snapshot{At: time.Now().Unix(), Workers: workers, Claims: claims}
}
