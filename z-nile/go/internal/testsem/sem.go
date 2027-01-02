package testsem

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"znile/internal/proc"
)

// OSProbe queries the live operating system for a PID's kernel start identifier.
type OSProbe struct{}

// StartID delegates to proc.StartID.
func (OSProbe) StartID(pid int) (string, error) {
	return proc.StartID(pid)
}

// Lease represents one acquired heavy test slot and releases it when done.
type Lease struct {
	mu       sync.Mutex
	slotPath string
	metaLock string
	holder   Holder
	released bool
}

// Holder returns the holder metadata recorded for this lease.
func (l *Lease) Holder() Holder {
	if l == nil {
		return Holder{}
	}
	return l.holder
}

// Release removes the slot file if it still belongs to this lease's (PID, StartID), and is idempotent.
func (l *Lease) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return nil
	}
	l.released = true
	if l.slotPath == "" {
		return nil
	}
	if _, err := os.Lstat(filepath.Dir(l.slotPath)); os.IsNotExist(err) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	lk, err := proc.AcquireLock(ctx, l.metaLock, proc.LockOptions{
		Wait:         5 * time.Second,
		PollInterval: 10 * time.Millisecond,
	})
	if err != nil {
		return err
	}
	defer func() { _ = lk.Release() }()
	raw, err := os.ReadFile(l.slotPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	cur, err := ParseHolder(raw)
	if err != nil {
		return nil
	}
	if cur.PID == l.holder.PID && cur.StartID == l.holder.StartID {
		if rerr := os.Remove(l.slotPath); rerr != nil && !os.IsNotExist(rerr) {
			return rerr
		}
	}
	return nil
}

func ensurePrivateDir(dir string, create bool) error {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) && create {
		if mkErr := os.MkdirAll(dir, 0o700); mkErr != nil {
			return fmt.Errorf("create heavy test slot directory %s: %w", dir, mkErr)
		}
		info, err = os.Lstat(dir)
	}
	if err != nil {
		return fmt.Errorf("heavy test slot directory %s: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s is a symlink; refusing", ErrBadDir, dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory; refusing", ErrBadDir, dir)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("%w: %s: cannot read ownership", ErrBadDir, dir)
	}
	if st.Uid != uint32(os.Getuid()) {
		return fmt.Errorf("%w: %s belongs to uid %d, not current uid %d; refusing", ErrBadDir, dir, st.Uid, os.Getuid())
	}
	return nil
}

func writeSlotAtomic(dir, slotPath string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".slot-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, slotPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func normalizeConfig(cfg Config) (limit int, poll, grace time.Duration, probe Probe, nowFn func() time.Time) {
	limit = cfg.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	poll = cfg.PollInterval
	if poll <= 0 {
		poll = DefaultPollInterval
	}
	grace = cfg.UnownedGrace
	if grace <= 0 {
		grace = UnownedGrace
	}
	probe = cfg.Probe
	if probe == nil {
		probe = OSProbe{}
	}
	nowFn = cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return limit, poll, grace, probe, nowFn
}

// Acquire claims one heavy test slot under cfg.Dir, blocking until a slot opens or ctx ends.
func Acquire(ctx context.Context, cfg Config, label string, onWait func(line string)) (*Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg.Dir == "" {
		return &Lease{holder: Holder{Label: label}, released: true}, nil
	}
	limit, poll, grace, probe, nowFn := normalizeConfig(cfg)
	if err := ensurePrivateDir(cfg.Dir, true); err != nil {
		return nil, err
	}
	pid := cfg.PID
	if pid <= 0 {
		pid = os.Getpid()
	}
	startID := cfg.StartID
	if startID == "" {
		startID, _ = probe.StartID(pid)
	}
	metaPath := filepath.Join(cfg.Dir, "meta.lock")
	lastWait := ""

	tryOnce := func() (*Lease, []Holder, error) {
		lk, err := proc.AcquireLock(ctx, metaPath, proc.LockOptions{
			Wait:         10 * time.Second,
			PollInterval: 10 * time.Millisecond,
		})
		if err != nil {
			return nil, nil, err
		}
		defer func() { _ = lk.Release() }()

		freeSlot := -1
		occupied := make([]Holder, 0, limit)
		now := nowFn()
		for i := 0; i < limit; i++ {
			slotPath := filepath.Join(cfg.Dir, fmt.Sprintf("slot-%d.json", i))
			info, err := os.Lstat(slotPath)
			if os.IsNotExist(err) {
				if freeSlot < 0 {
					freeSlot = i
				}
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, nil, fmt.Errorf("%w: %s is a symlink; refusing", ErrBadDir, slotPath)
			}
			raw, rerr := os.ReadFile(slotPath)
			if rerr != nil {
				if os.IsNotExist(rerr) {
					if freeSlot < 0 {
						freeSlot = i
					}
					continue
				}
				return nil, nil, rerr
			}
			h, perr := ParseHolder(raw)
			if perr == nil && h.PID > 0 {
				if IsHolderAlive(h, probe) {
					occupied = append(occupied, h)
					continue
				}
				if freeSlot < 0 {
					freeSlot = i
				}
				continue
			}
			// Empty or malformed slot file: treat as starting until UnownedGrace elapses.
			if now.Sub(info.ModTime()) < grace {
				occupied = append(occupied, Holder{Slot: i, Label: "starting"})
				continue
			}
			if freeSlot < 0 {
				freeSlot = i
			}
		}

		if freeSlot >= 0 {
			h := Holder{
				Slot:       freeSlot,
				Label:      label,
				PID:        pid,
				StartID:    startID,
				AcquiredAt: now.UTC().Format(time.RFC3339),
			}
			data, merr := MarshalHolder(h)
			if merr != nil {
				return nil, nil, merr
			}
			slotPath := filepath.Join(cfg.Dir, fmt.Sprintf("slot-%d.json", freeSlot))
			if werr := writeSlotAtomic(cfg.Dir, slotPath, data); werr != nil {
				return nil, nil, werr
			}
			return &Lease{
				slotPath: slotPath,
				metaLock: metaPath,
				holder:   h,
			}, nil, nil
		}
		return nil, occupied, nil
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		lease, occupied, err := tryOnce()
		if err != nil {
			return nil, err
		}
		if lease != nil {
			return lease, nil
		}
		line := FormatWaiting(occupied)
		if onWait != nil && line != lastWait {
			onWait(line)
			lastWait = line
		}
		timer := time.NewTimer(poll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

// Active returns the currently live slot holders in cfg.Dir.
func Active(cfg Config) ([]Holder, error) {
	if cfg.Dir == "" {
		return nil, nil
	}
	if _, err := os.Lstat(cfg.Dir); os.IsNotExist(err) {
		return nil, nil
	}
	if err := ensurePrivateDir(cfg.Dir, false); err != nil {
		return nil, err
	}
	limit, _, _, probe, _ := normalizeConfig(cfg)
	out := make([]Holder, 0, limit)
	for i := 0; i < limit; i++ {
		slotPath := filepath.Join(cfg.Dir, fmt.Sprintf("slot-%d.json", i))
		raw, err := os.ReadFile(slotPath)
		if err != nil {
			continue
		}
		h, perr := ParseHolder(raw)
		if perr != nil || h.PID <= 0 {
			continue
		}
		if IsHolderAlive(h, probe) {
			out = append(out, h)
		}
	}
	return out, nil
}
