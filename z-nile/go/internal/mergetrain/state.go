package mergetrain

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// lineBuffer bounds the lines a slot holds for its owner; an owner that leaves this many unread has stopped reading.
const lineBuffer = 1024

// slot is a queued slot and what only the queue knows of it.
type slot struct {
	Slot
	out          chan Line // the owner's lines; closed after its end
	waitRebuild  bool      // a rebuild line is out for this generation
	building     bool      // the build goroutine is replaying it
	verifyAt     time.Time // when its verify line was sent
	pushAt       time.Time // when its push line was sent
	landTimedOut bool      // ended by T11's timeout; a later landed report is tested again
	lastWaitGen  int64     // generation of the last waiting line sent
	lastWaitHeld string    // held_by string of the last waiting line sent
	onEnd        func()    // called once when the slot leaves the queue
}

// remoteFact is what the adapter read of origin's main before an event: the commit, whether the store holds it, and
// whether it contains the slot's spec (T9's test).
type remoteFact struct {
	Main     string
	Held     bool
	Contains bool // Main is the spec, or a held commit of which the spec is an ancestor
	Err      error
}

// queue is the train's state: the slots in order, the ended ones, and origin's main as the train last read it. It does no
// I/O: every fact of git or the clock comes in with the event, and its effects are the lines it puts on the slots'
// channels. The Train serializes every call.
type queue struct {
	cfg        Config
	originMain string
	originHeld bool
	slots      []*slot
	history    []*slot
	nextID     int64
}

func newQueue(cfg Config) *queue { return &queue{cfg: cfg} }

// send puts a line on s's channel; an owner that has stopped reading fails its slot.
func (q *queue) send(s *slot, l Line) {
	l.Slot = s.ID
	select {
	case s.out <- l:
	default:
		// the channel is full: the owner no longer reads; leave room for the end line
		if l.End == "" {
			q.end(s, StateFailed, "its owner stopped reading its lines")
		}
	}
}

// index is s's position in the queue, -1 when it has ended.
func (q *queue) index(s *slot) int {
	for i, x := range q.slots {
		if x == s {
			return i
		}
	}
	return -1
}

func (q *queue) find(id string) (*slot, bool) {
	for _, s := range q.slots {
		if s.ID == id {
			return s, true
		}
	}
	return nil, false
}

func (q *queue) findEnded(id string) (*slot, bool) {
	for i := len(q.history) - 1; i >= 0; i-- {
		if q.history[i].ID == id {
			return q.history[i], true
		}
	}
	return nil, false
}

// landing reports whether a slot has its push line out.
func (q *queue) landing() bool {
	return len(q.slots) > 0 && q.slots[0].State == StateLanding
}

// enqueue adds a slot (T1); remote is origin's main as read for this enqueue (T2).
func (q *queue) enqueue(req EnqueueRequest, remote remoteFact, now time.Time) (*slot, error) {
	for _, s := range q.slots {
		if s.Raft == req.Raft {
			return nil, fmt.Errorf("%w: %s is already queued as %s (%s)", ErrQueued, req.Raft, s.ID, s.State)
		}
	}
	if len(q.slots) >= q.cfg.MaxQueue {
		return nil, fmt.Errorf("%w: the train is full (%d slots)", ErrFull, len(q.slots))
	}
	if q.originMain == "" && (remote.Err != nil || remote.Main == "") {
		why := "origin's main reads empty"
		if remote.Err != nil {
			why = remote.Err.Error()
		}
		return nil, fmt.Errorf("%w: the train cannot read origin's main (%s): land directly", ErrUnavailable, why)
	}
	if remote.Err == nil {
		q.observe(remote.Main, remote.Held)
	}
	q.nextID++
	s := &slot{Slot: Slot{ID: fmt.Sprintf("s%d", q.nextID), Raft: req.Raft, Bind: req.Bind, Tip: req.Tip,
		ForkBase: req.ForkBase, State: StateQueued, Gen: 1, Enqueued: now}, out: make(chan Line, lineBuffer)}
	q.slots = append(q.slots, s)
	q.send(s, Line{Action: ActionQueued, Position: len(q.slots)})
	q.settle(now)
	return s, nil
}

// observe takes a read of origin's main: one that differs from what the train holds while no slot is landing is main
// moved by someone else (T10), and every slot is rebuilt on it.
func (q *queue) observe(main string, held bool) {
	if main == "" {
		return
	}
	if q.originMain == "" {
		q.originMain, q.originHeld = main, held
		return
	}
	if main == q.originMain {
		q.originHeld = q.originHeld || held
		return
	}
	if q.landing() {
		return // the landing slot's own push, until its report says so
	}
	q.originMain, q.originHeld = main, held
	q.requeueFrom(0)
}

// requeueFrom sends every slot from i on back to queued with a new generation (T7): it is replayed on the slot ahead.
func (q *queue) requeueFrom(i int) {
	for _, s := range q.slots[min(i, len(q.slots)):] {
		if s.State == StateLanding {
			continue
		}
		s.Gen++
		s.Base, s.Spec = "", ""
		s.State = StateQueued
		s.waitRebuild = false
		s.lastWaitGen, s.lastWaitHeld = 0, ""
	}
}

// end ends s with state and why, sends its end line, closes its stream and keeps it in the history. The slots behind an
// ended slot that has not landed are rebuilt on the slot ahead of it (T7).
func (q *queue) end(s *slot, state SlotState, why string) {
	i := q.index(s)
	if i < 0 {
		return
	}
	q.slots = append(q.slots[:i], q.slots[i+1:]...)
	s.State, s.Error = state, why
	l := Line{Slot: s.ID, Gen: s.Gen, End: string(state), Why: why}
	if state == StateLanded {
		l.Landed = s.Spec
	}
	select {
	case s.out <- l:
	default:
	}
	close(s.out)
	if s.onEnd != nil {
		s.onEnd()
	}
	q.history = append(q.history, s)
	if over := len(q.history) - q.cfg.History; over > 0 {
		q.history = append([]*slot(nil), q.history[over:]...)
	}
	if state != StateLanded {
		q.requeueFrom(i)
	}
}

// settle gives every slot its base and slot 0 its push line when it is green on the main the train holds (T2, T8).
func (q *queue) settle(now time.Time) {
	for i, s := range q.slots {
		if s.Base != "" || s.waitRebuild || s.State == StateLanding {
			continue
		}
		if i == 0 {
			if q.originMain == "" {
				continue
			}
			if !q.originHeld {
				// a main no owner has fetched: slot 0's owner fetches it and builds its bind on it (T2)
				s.Base, s.waitRebuild = q.originMain, true
				q.send(s, Line{Gen: s.Gen, Action: ActionRebuild, Base: q.originMain,
					Why: "origin's main moved to " + short(q.originMain) + ", which this repository does not hold yet"})
				continue
			}
			s.Base = q.originMain
			continue
		}
		if ahead := q.slots[i-1]; ahead.Spec != "" {
			s.Base = ahead.Spec
		}
	}
	maxV := q.cfg.MaxVerifying
	if maxV <= 0 {
		maxV = DefaultMaxVerifying
	}
	verifying := 0
	for _, s := range q.slots {
		if s.State == StateVerifying {
			verifying++
		}
	}
	for _, s := range q.slots {
		if s.State != StateQueued || s.Spec == "" || s.waitRebuild || s.building {
			continue
		}
		if verifying < maxV {
			s.State, s.verifyAt = StateVerifying, now
			s.lastWaitGen, s.lastWaitHeld = 0, ""
			verifying++
			q.send(s, Line{Gen: s.Gen, Action: ActionVerify, Spec: s.Spec, Base: s.Base})
		}
	}
	var heldBy string
	if verifying >= maxV {
		seen := make(map[string]bool, verifying)
		names := make([]string, 0, verifying)
		for _, s := range q.slots {
			if s.State == StateVerifying && !seen[s.Raft] {
				seen[s.Raft] = true
				names = append(names, s.Raft)
			}
		}
		sort.Strings(names)
		heldBy = strings.Join(names, ", ")
	}
	if heldBy != "" {
		for _, s := range q.slots {
			if s.State != StateQueued || s.Spec == "" || s.waitRebuild || s.building {
				continue
			}
			if s.lastWaitGen != s.Gen || s.lastWaitHeld != heldBy {
				s.lastWaitGen, s.lastWaitHeld = s.Gen, heldBy
				q.send(s, Line{Gen: s.Gen, Action: ActionWaiting, Spec: s.Spec, Base: s.Base, HeldBy: heldBy})
			}
		}
	}
	if len(q.slots) > 0 {
		s := q.slots[0]
		if s.State == StateGreen && s.Base == q.originMain && q.originHeld {
			s.State, s.pushAt = StateLanding, now
			q.send(s, Line{Gen: s.Gen, Action: ActionPush, Spec: s.Spec, Base: s.Base})
		}
	}
}

// build is the next slot to replay: its id, generation, bind and base.
type build struct {
	ID         string
	Gen        int64
	Bind, Base string
}

// nextBuild marks and returns the first slot that has a base and no spec for its generation (T3).
func (q *queue) nextBuild() (build, bool) {
	for _, s := range q.slots {
		if s.Base != "" && s.Spec == "" && !s.waitRebuild && !s.building && s.State == StateQueued {
			s.building = true
			return build{ID: s.ID, Gen: s.Gen, Bind: s.Bind, Base: s.Base}, true
		}
	}
	return build{}, false
}

// built takes a replay's result (T3, T4, T5); a result for an older generation or base changes nothing but the mark.
func (q *queue) built(b build, res ReplayResult, err error, now time.Time) {
	s, ok := q.find(b.ID)
	if !ok {
		return
	}
	if s.Gen == b.Gen && s.Base == b.Base && s.Bind == b.Bind {
		s.building = false
		i := q.index(s)
		switch {
		case err != nil:
			q.end(s, StateFailed, err.Error())
		case len(res.Conflicts) > 0:
			paths := strings.Join(res.Conflicts, ", ")
			if i == 0 {
				q.end(s, StateFailed, fmt.Sprintf("%s does not merge onto main: %s", s.Raft, paths))
			} else {
				ahead := q.slots[i-1].Raft
				q.end(s, StateFailed, fmt.Sprintf("%s conflicts with %s, queued ahead of it, on %s: zn done %s again once %s has landed or left the train", s.Raft, ahead, paths, s.Raft, ahead))
			}
		case res.Rebuild != "":
			s.waitRebuild = true
			q.send(s, Line{Gen: s.Gen, Action: ActionRebuild, Base: s.Base, Why: s.Raft + ": " + res.Rebuild})
		default:
			s.Spec = res.Spec
		}
	} else {
		s.building = false
	}
	q.settle(now)
}

// report applies an owner's report (T5, T6, T9, T10). remote is origin's main as read for it (landed, push-rejected);
// parents is the rebuilt bind's parents (rebuilt).
func (q *queue) report(r Report, remote remoteFact, parents []string, now time.Time) error {
	s, ok := q.find(r.Slot)
	if !ok {
		if e, okE := q.findEnded(r.Slot); okE && r.Result == ResultLanded {
			return q.lateLanding(e, r, remote, now)
		}
		return fmt.Errorf("%w: %s has ended or is unknown", ErrStale, r.Slot)
	}
	if r.Gen != s.Gen {
		return fmt.Errorf("%w: %s is at generation %d, the report is for %d", ErrStale, s.ID, s.Gen, r.Gen)
	}
	defer q.settle(now)
	switch r.Result {
	case ResultVerifiedOK, ResultVerifiedFail:
		if s.State != StateVerifying {
			return fmt.Errorf("%w: %s is %s, not verifying", ErrStale, s.ID, s.State)
		}
		if r.Result == ResultVerifiedOK {
			s.State = StateGreen
			return nil
		}
		why := "the affected gate fails on " + s.Spec
		if r.Why != "" {
			why += ": " + r.Why
		}
		q.end(s, StateFailed, why)
		return nil
	case ResultRebuilt:
		if !s.waitRebuild {
			return fmt.Errorf("%w: %s was not asked to rebuild", ErrStale, s.ID)
		}
		if len(parents) != 2 || parents[1] != s.Tip {
			return fmt.Errorf("%w: %s is not a binding commit of %s's tip %s", ErrUsage, r.SHA, s.Raft, s.Tip)
		}
		s.Bind, s.Spec, s.waitRebuild, s.State = r.SHA, "", false, StateQueued
		if parents[0] == q.originMain {
			q.originHeld = true // the owner fetched it to build on it, into the store the train reads
		}
		return nil
	case ResultLanded, ResultPushRejected:
		if s.State != StateLanding {
			return fmt.Errorf("%w: %s is %s, not landing", ErrStale, s.ID, s.State)
		}
		if r.Result == ResultLanded && r.SHA != s.Spec {
			return fmt.Errorf("%w: %s's push line named %s, not %s", ErrNotLanded, s.ID, s.Spec, r.SHA)
		}
		if remote.Err != nil {
			return fmt.Errorf("%w: origin's main cannot be read (%v); report again", ErrNotLanded, remote.Err)
		}
		if remote.Contains {
			q.landed(s, remote, now)
			return nil
		}
		if r.Result == ResultLanded {
			if !remote.Held {
				return fmt.Errorf("%w: origin's main %s is not held here; fetch and report again", ErrNotLanded, remote.Main)
			}
			return fmt.Errorf("%w: origin's main %s does not hold %s; fetch and report again", ErrNotLanded, remote.Main, s.Spec)
		}
		if remote.Main != s.Base {
			// main moved under the push: rebuild everything on it, and count the retry against the head slot
			s.Retries++
			if s.Retries > q.cfg.MaxRetries {
				q.originMain, q.originHeld = remote.Main, remote.Held
				q.end(s, StateFailed, "main kept moving")
				return nil
			}
			s.State = StateQueued // so requeueFrom rebuilds it too
			q.originMain, q.originHeld = remote.Main, remote.Held
			q.requeueFrom(0)
			return nil
		}
		why := "the push was rejected"
		if r.Why != "" {
			why += ": " + r.Why
		}
		q.end(s, StateFailed, why)
		return nil
	}
	return fmt.Errorf("%w: unknown result %q", ErrUsage, r.Result)
}

// landed records s's landing on remote (T9).
func (q *queue) landed(s *slot, remote remoteFact, now time.Time) {
	ms := now.Sub(s.pushAt).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	s.LandMs = &ms
	q.originMain, q.originHeld = remote.Main, remote.Held || remote.Main == s.Spec
	q.end(s, StateLanded, "")
	if q.originMain != s.Spec {
		q.requeueFrom(0)
	}
}

// lateLanding tests a landing report for a slot T11's timeout ended: a slow push that did land is accepted.
func (q *queue) lateLanding(e *slot, r Report, remote remoteFact, now time.Time) error {
	if e.State == StateLanded && r.SHA == e.Spec {
		return nil
	}
	if !e.landTimedOut || r.SHA != e.Spec {
		return fmt.Errorf("%w: %s has ended %s", ErrStale, e.ID, e.State)
	}
	if remote.Err != nil || !remote.Contains {
		return fmt.Errorf("%w: origin's main %s does not hold %s; fetch and report again", ErrNotLanded, remote.Main, e.Spec)
	}
	ms := now.Sub(e.pushAt).Milliseconds()
	e.LandMs, e.State, e.Error = &ms, StateLanded, ""
	if remote.Main != q.originMain {
		q.originMain, q.originHeld = remote.Main, remote.Held
		q.requeueFrom(0)
	} else {
		q.originHeld = q.originHeld || remote.Held
	}
	q.settle(now)
	return nil
}

// cancel ends raft's slot canceled (T12); a landing slot is refused.
func (q *queue) cancel(raft, why string, now time.Time) (Slot, error) {
	for _, s := range q.slots {
		if s.Raft == raft {
			if s.State == StateLanding {
				return s.Slot, fmt.Errorf("%w: %s is landing (its push line is out): it cannot be canceled", ErrLanding, raft)
			}
			q.end(s, StateCanceled, why)
			q.settle(now)
			return s.Slot, nil
		}
	}
	return Slot{}, fmt.Errorf("%w: %s holds no slot", ErrUsage, raft)
}

// ownerGone cancels a slot whose owner went away before its push line (T11).
func (q *queue) ownerGone(id string, now time.Time) {
	s, ok := q.find(id)
	if !ok || s.State == StateLanding {
		return
	}
	q.end(s, StateCanceled, "its owner went away")
	q.settle(now)
}

// landDue is the landing slot whose report is late (T11), if any.
func (q *queue) landDue(now time.Time) (string, bool) {
	if len(q.slots) > 0 {
		s := q.slots[0]
		if s.State == StateLanding && now.Sub(s.pushAt) >= q.cfg.LandTimeout {
			return s.ID, true
		}
	}
	return "", false
}

// landTimeout applies T11 to a landing slot whose owner did not report within LandTimeout.
func (q *queue) landTimeout(id string, remote remoteFact, now time.Time) {
	s, ok := q.find(id)
	if !ok || s.State != StateLanding || now.Sub(s.pushAt) < q.cfg.LandTimeout {
		return
	}
	defer q.settle(now)
	switch {
	case remote.Err != nil:
		s.pushAt = now // origin cannot be read: look again after another LandTimeout
	case remote.Contains:
		q.landed(s, remote, now)
	case remote.Held:
		s.landTimedOut = true
		q.end(s, StateFailed, "its owner never pushed")
	default:
		s.landTimedOut = true
		q.end(s, StateTimeout, "origin's main moved to "+short(remote.Main)+"; zn done "+s.Raft+" settles it")
		q.originMain, q.originHeld = remote.Main, false
		q.requeueFrom(0)
	}
}

// expire applies T13's limits.
func (q *queue) expire(now time.Time) {
	for _, s := range append([]*slot(nil), q.slots...) {
		switch {
		case s.State == StateLanding:
		case now.Sub(s.Enqueued) >= q.cfg.SlotLifetime:
			q.end(s, StateTimeout, fmt.Sprintf("the slot is older than %s", q.cfg.SlotLifetime))
		case s.State == StateVerifying && now.Sub(s.verifyAt) >= q.cfg.VerifyTimeout:
			q.end(s, StateFailed, fmt.Sprintf("its owner did not report its verification within %s", q.cfg.VerifyTimeout))
		}
	}
	q.settle(now)
}

// close ends every slot that is not landing (T14); a landing slot's stream is closed with no end line.
func (q *queue) close() {
	for _, s := range append([]*slot(nil), q.slots...) {
		if s.State == StateLanding {
			q.slots = q.slots[1:]
			close(s.out)
			if s.onEnd != nil {
				s.onEnd()
			}
			continue
		}
		q.end(s, StateCanceled, "znlive stopped")
	}
}

// status is a copy of the state, the slots of raft only when it is not empty (T15).
func (q *queue) status(raft string) Status {
	st := Status{OriginMain: q.originMain, Queue: []Slot{}, History: []Slot{}}
	for _, s := range q.slots {
		if raft == "" || s.Raft == raft {
			st.Queue = append(st.Queue, copySlot(s.Slot))
		}
	}
	for _, s := range q.history {
		if raft == "" || s.Raft == raft {
			st.History = append(st.History, copySlot(s.Slot))
		}
	}
	return st
}

func copySlot(s Slot) Slot {
	if s.LandMs != nil {
		v := *s.LandMs
		s.LandMs = &v
	}
	return s
}
