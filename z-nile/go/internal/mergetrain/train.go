package mergetrain

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

var raftRe = regexp.MustCompile(`^R\d{4}$`)

// opTimeout bounds one git call of the train.
const opTimeout = 30 * time.Second

// Train is the speculative merge train of one repository. One goroutine replays slots in queue order, one looks at the
// time limits; every change of state goes through mu.
type Train struct {
	cfg  Config
	root string // cfg.Root, resolved

	mu     sync.Mutex
	q      *queue
	closed bool

	kick   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New starts a train for cfg.Root; Close stops it.
func New(cfg Config) (*Train, error) {
	if cfg.Ops == nil || cfg.Root == "" {
		return nil, fmt.Errorf("%w: a train needs a root and its ops", ErrUsage)
	}
	cfg = cfg.withDefaults()
	root, err := filepath.EvalSymlinks(cfg.Root)
	if err != nil {
		return nil, fmt.Errorf("the train's root %s: %w", cfg.Root, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t := &Train{cfg: cfg, root: root, q: newQueue(cfg), kick: make(chan struct{}, 1), ctx: ctx, cancel: cancel}
	t.wg.Add(2)
	go t.builds() // owner: Train; ends when Close cancels ctx, and Close waits for it
	go t.timers() // owner: Train; ends when Close cancels ctx, and Close waits for it
	return t, nil
}

func (t *Train) poke() {
	select {
	case t.kick <- struct{}{}:
	default:
	}
}

func (t *Train) opCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(t.ctx, opTimeout)
}

// remote reads origin's main, whether the store holds it and whether it contains spec (T9's test; spec may be "").
func (t *Train) remote(spec string) remoteFact {
	ctx, cancel := t.opCtx()
	defer cancel()
	main, err := t.cfg.Ops.RemoteMain(ctx)
	if err != nil {
		return remoteFact{Err: err}
	}
	f := remoteFact{Main: main, Held: t.cfg.Ops.HasCommit(ctx, main)}
	if spec != "" {
		f.Contains = main == spec || (f.Held && t.cfg.Ops.Contains(ctx, spec, main))
	}
	return f
}

func isHex(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// sameRoot reports whether root, resolved, is the train's.
func (t *Train) sameRoot(root string) bool {
	if root == "" {
		return false
	}
	real, err := filepath.EvalSymlinks(root)
	return err == nil && real == t.root
}

// Enqueue joins the train (T1); the channel carries the owner's lines and closes after its End. ctx ending is the owner
// gone (T11).
func (t *Train) Enqueue(ctx context.Context, req EnqueueRequest) (<-chan Line, error) {
	if !t.sameRoot(req.Root) {
		return nil, fmt.Errorf("%w: this train serves %s, not %s", ErrRoot, t.root, req.Root)
	}
	if !raftRe.MatchString(req.Raft) {
		return nil, fmt.Errorf("%w: --raft %q is not a raft id (R0000)", ErrUsage, req.Raft)
	}
	for name, v := range map[string]string{"bind": req.Bind, "tip": req.Tip, "fork-base": req.ForkBase} {
		if !isHex(v) {
			return nil, fmt.Errorf("%w: --%s %q is not a commit id", ErrUsage, name, v)
		}
	}
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	octx, cancel := t.opCtx()
	parents, err := t.cfg.Ops.Parents(octx, req.Bind)
	cancel()
	if err != nil || len(parents) != 2 || parents[1] != req.Tip {
		return nil, fmt.Errorf("%w: %s is not a binding commit of the tip %s", ErrUsage, req.Bind, req.Tip)
	}
	remote := t.remote("")
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil, ErrClosed
	}
	s, err := t.q.enqueue(req, remote, t.cfg.Ops.Now())
	if err != nil {
		return nil, err
	}
	ended := make(chan struct{})
	s.onEnd = func() { close(ended) }
	t.wg.Add(1)
	go func() { // owner: Train; ends when the owner goes away or the slot ends, and Close waits for it
		defer t.wg.Done()
		select {
		case <-ctx.Done():
			t.mu.Lock()
			t.q.ownerGone(s.ID, t.cfg.Ops.Now())
			t.mu.Unlock()
			t.poke()
		case <-ended:
		case <-t.ctx.Done():
		}
	}()
	t.poke()
	return s.out, nil
}

// Report applies an owner's report to its slot (T5, T6, T9, T10).
func (t *Train) Report(r Report) error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return ErrClosed
	}
	spec := ""
	if s, ok := t.q.find(r.Slot); ok {
		spec = s.Spec
	} else if e, ok := t.q.findEnded(r.Slot); ok {
		spec = e.Spec
	}
	t.mu.Unlock()
	var remote remoteFact
	var parents []string
	switch r.Result {
	case ResultLanded, ResultPushRejected:
		remote = t.remote(spec)
	case ResultRebuilt:
		if !isHex(r.SHA) {
			return fmt.Errorf("%w: --sha %q is not a commit id", ErrUsage, r.SHA)
		}
		octx, cancel := t.opCtx()
		p, err := t.cfg.Ops.Parents(octx, r.SHA)
		cancel()
		if err != nil {
			return fmt.Errorf("%w: %s: %v", ErrUsage, r.SHA, err)
		}
		parents = p
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed { // Close ran while the lock was down for git (R0338 final-review-001 F5)
		return ErrClosed
	}
	err := t.q.report(r, remote, parents, t.cfg.Ops.Now())
	t.poke()
	return err
}

// Cancel ends raft's slot canceled (T12).
func (t *Train) Cancel(raft string) (Slot, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, err := t.q.cancel(raft, "canceled by train-cancel", t.cfg.Ops.Now())
	t.poke()
	return s, err
}

// Status is a copy of the train's state, raft's slots only when raft is not empty (T15).
func (t *Train) Status(raft string) Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.q.status(raft)
}

// Active is the number of slots in the queue.
func (t *Train) Active() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.q.slots)
}

// Close ends every slot that is not landing (T14) and returns once the train's goroutines have ended.
func (t *Train) Close() error {
	t.mu.Lock()
	if !t.closed {
		t.closed = true
		t.q.close()
	}
	t.mu.Unlock()
	t.cancel()
	t.wg.Wait()
	return nil
}

// builds replays slots in queue order until the train stops (T3).
func (t *Train) builds() {
	defer t.wg.Done()
	for {
		select {
		case <-t.ctx.Done():
			return
		case <-t.kick:
		}
		for t.ctx.Err() == nil {
			t.mu.Lock()
			b, ok := t.q.nextBuild()
			t.mu.Unlock()
			if !ok {
				break
			}
			ctx, cancel := t.opCtx()
			res, err := t.cfg.Ops.Replay(ctx, b.Bind, b.Base)
			cancel()
			if err != nil && t.ctx.Err() != nil {
				return
			}
			if err != nil && !errors.Is(err, ErrUsage) {
				err = fmt.Errorf("replaying %s on %s: %w", short(b.Bind), short(b.Base), err)
			}
			t.mu.Lock()
			t.q.built(b, res, err, t.cfg.Ops.Now())
			t.mu.Unlock()
		}
	}
}

// timers looks at the time limits every TickEvery (T11, T13).
func (t *Train) timers() {
	defer t.wg.Done()
	tk := time.NewTicker(t.cfg.TickEvery)
	defer tk.Stop()
	for {
		select {
		case <-t.ctx.Done():
			return
		case <-tk.C:
		}
		t.mu.Lock()
		now := t.cfg.Ops.Now()
		t.q.expire(now)
		id, due := t.q.landDue(now)
		spec := ""
		if due {
			if s, ok := t.q.find(id); ok {
				spec = s.Spec
			}
		}
		t.mu.Unlock()
		if due {
			remote := t.remote(spec)
			t.mu.Lock()
			t.q.landTimeout(id, remote, t.cfg.Ops.Now())
			t.mu.Unlock()
		}
		t.poke()
	}
}
