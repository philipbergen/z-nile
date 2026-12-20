package livecmd

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"znile/internal/live"
	"znile/internal/mergetrain"
	"znile/internal/wire"
)

// f0619: each train error has its refusal word, and the client's exit follows the word: a daemon with no train for the
// repository or one stopping is unavailable (3, zn done lands directly), a bad request is usage (2), any other refusal 1.
func TestTrainRefusalsAndExits(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		err  error
		word string
		exit int
	}{
		{mergetrain.ErrRoot, "unavailable", ExitUnavailable},
		{mergetrain.ErrUnavailable, "unavailable", ExitUnavailable},
		{mergetrain.ErrClosed, "closed", ExitUnavailable},
		{mergetrain.ErrUsage, "usage", ExitUsage},
		{mergetrain.ErrQueued, "queued", ExitRefused},
		{mergetrain.ErrFull, "full", ExitRefused},
		{mergetrain.ErrStale, "stale", ExitRefused},
		{mergetrain.ErrNotLanded, "not-landed", ExitRefused},
		{mergetrain.ErrLanding, "landing", ExitRefused},
		{errors.New("something else"), "refused", ExitRefused},
	} {
		wrapped := fmt.Errorf("R0001: %w", c.err)
		if got := trainRefusal(wrapped); got != c.word {
			t.Errorf("%v: word %q, want %q", c.err, got, c.word)
		}
		res := wire.Result{Reply: live.Reply{"ok": false, "refused": c.word, "why": wrapped.Error()}}
		if got := trainEnd(res, nil, "/state", io.Discard, io.Discard); got != c.exit {
			t.Errorf("%s: exit %d, want %d", c.word, got, c.exit)
		}
	}
	if got := trainEnd(wire.Result{End: "landed"}, nil, "/state", io.Discard, io.Discard); got != ExitOK {
		t.Errorf("a stream that ended landed exits %d", got)
	}
	for _, end := range []string{"failed", "canceled", "timeout"} {
		if got := trainEnd(wire.Result{End: end}, nil, "/state", io.Discard, io.Discard); got != ExitRefused {
			t.Errorf("a stream that ended %s exits %d", end, got)
		}
	}
	if got := trainEnd(wire.Result{}, wire.ErrLost, "/state", io.Discard, io.Discard); got != ExitUnavailable {
		t.Errorf("a daemon that went away exits %d", got)
	}
}
