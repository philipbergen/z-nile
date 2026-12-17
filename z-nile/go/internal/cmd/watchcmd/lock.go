package watchcmd

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	"znile/internal/watchmap"
)

// How a round of the net ends.
type roundEnd int

const (
	roundDone    roundEnd = iota
	roundAgain            // a rerun was asked for and this net runs it
	roundHandoff          // a rerun was asked for and does not fit: the request stays for the next net
)

// guardWait is how long a net waits for the guard before it takes it from a net that died in it.
var guardWait = 10 * time.Second

// netLock is the one net of a repository: a file in the main checkout that names its holder's pid and start time. Taking it, giving it
// back and asking its holder for a rerun all happen under a short guard, a folder that only one process can make, so two nets that start
// together never both take it, and a request made just as the holder ends is found by it or by the next net.
type netLock struct{ dir, mine string }

func (l *netLock) lock() string  { return filepath.Join(l.dir, "lock") }
func (l *netLock) rerun() string { return filepath.Join(l.dir, "rerun") }

// guarded runs section under the guard. A net that died inside it left the folder, which is taken over after guardWait.
func (l *netLock) guarded(ctx context.Context, section func() error) (err error) {
	guard := filepath.Join(l.dir, "guard")
	deadline := time.Now().Add(guardWait)
	for tookOver := false; ; {
		err := os.Mkdir(guard, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || tookOver && time.Now().After(deadline) {
			return stateutil.CLIFail("watch-net: cannot take the lock's guard " + guard)
		}
		if !tookOver && time.Now().After(deadline) {
			_ = os.Remove(guard) // the next Mkdir says whether it is free
			tookOver = true
			deadline = time.Now().Add(time.Second)
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	defer func() { err = errors.Join(err, os.Remove(guard)) }()
	return section()
}

// takeLock takes the net lock of dir. While another net holds it, that net is asked for a rerun and holder is its pid.
func takeLock(ctx context.Context, dir string) (l *netLock, holder int, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, 0, err
	}
	start, ok := watchmap.StartOf(os.Getpid())
	if !ok {
		start = "unknown"
	}
	l = &netLock{dir: dir, mine: watchmap.LockText(os.Getpid(), start)}
	err = l.guarded(ctx, func() error {
		raw, err := os.ReadFile(l.lock())
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if held, ok := watchmap.ParseLock(string(raw)); ok {
			if started, _ := watchmap.StartOf(held.PID); watchmap.LockHeld(string(raw), started) {
				holder = held.PID
				return os.WriteFile(l.rerun(), []byte("rerun\n"), 0o644)
			}
		}
		if err := fsx.ReplaceFile(l.lock(), []byte(l.mine), 0o644); err != nil {
			return err
		}
		return removeIfThere(l.rerun()) // what a net that is gone never ran, this one's newest main covers
	})
	return l, holder, err
}

func removeIfThere(file string) error {
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// giveBack removes the lock when it is still this net's.
func (l *netLock) giveBack() error {
	raw, err := os.ReadFile(l.lock())
	if errors.Is(err, fs.ErrNotExist) || err == nil && string(raw) != l.mine {
		return nil
	}
	if err != nil {
		return err
	}
	return removeIfThere(l.lock())
}

// finishRound says what comes after round: rounds are the seconds each took and left what remains of the net's time. The lock is kept
// only for another round.
func (l *netLock) finishRound(ctx context.Context, round int, rounds []int, left int) (end roundEnd, err error) {
	err = l.guarded(ctx, func() error {
		requested := guardutil.IsFile(l.rerun())
		if watchmap.Again(requested, round, maxRounds, rounds, left) {
			end = roundAgain
			return removeIfThere(l.rerun())
		}
		if requested {
			end = roundHandoff
		}
		return l.giveBack()
	})
	return end, err
}
