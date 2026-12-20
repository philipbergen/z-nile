package livecmd

import (
	"context"
	"errors"

	"znile/internal/live"
	"znile/internal/mergetrain"
)

// trainRefusal is the refusal word of a train error: the client maps "unavailable" and "closed" to exit 3, "usage" to 2
// and every other word to 1.
func trainRefusal(err error) string {
	switch {
	case errors.Is(err, mergetrain.ErrRoot), errors.Is(err, mergetrain.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, mergetrain.ErrClosed):
		return "closed"
	case errors.Is(err, mergetrain.ErrUsage):
		return "usage"
	case errors.Is(err, mergetrain.ErrQueued):
		return "queued"
	case errors.Is(err, mergetrain.ErrFull):
		return "full"
	case errors.Is(err, mergetrain.ErrStale):
		return "stale"
	case errors.Is(err, mergetrain.ErrNotLanded):
		return "not-landed"
	case errors.Is(err, mergetrain.ErrLanding):
		return "landing"
	}
	return "refused"
}

func trainReq(r live.Request) live.TrainRequest {
	if r.Train == nil {
		return live.TrainRequest{}
	}
	return *r.Train
}

// trainOps are the wire.Server's four train ops over one train.
type trainOps struct {
	t    *mergetrain.Train
	core *live.Core
}

func (o trainOps) refuse(err error) live.Reply {
	return live.Reply{"ok": false, "refused": trainRefusal(err), "why": err.Error(), "seq": o.core.Seq()}
}

// enqueue joins the train and streams the owner's lines until its slot ends.
func (o trainOps) enqueue(ctx context.Context, r live.Request, send func(any) error) error {
	tr := trainReq(r)
	lines, err := o.t.Enqueue(ctx, mergetrain.EnqueueRequest{Root: tr.Root, Raft: tr.Raft, Bind: tr.Bind, Tip: tr.Tip, ForkBase: tr.ForkBase})
	if err != nil {
		return send(o.refuse(err))
	}
	for l := range lines {
		if err := send(l); err != nil {
			// the owner is gone: ctx ends with the connection, and the train sees it; drain what is left
			for range lines {
			}
			return err
		}
	}
	return nil
}

func (o trainOps) report(r live.Request) live.Reply {
	tr := trainReq(r)
	if err := o.t.Report(mergetrain.Report{Slot: tr.Slot, Gen: tr.Gen, Result: tr.Result, SHA: tr.SHA, Why: tr.Why}); err != nil {
		return o.refuse(err)
	}
	return live.Reply{"ok": true, "seq": o.core.Seq()}
}

func (o trainOps) status(r live.Request) live.Reply {
	st := o.t.Status(trainReq(r).Raft)
	return live.Reply{"ok": true, "seq": o.core.Seq(), "origin_main": st.OriginMain, "queue": st.Queue, "history": st.History}
}

func (o trainOps) cancel(r live.Request) live.Reply {
	s, err := o.t.Cancel(trainReq(r).Raft)
	if err != nil {
		return o.refuse(err)
	}
	return live.Reply{"ok": true, "seq": o.core.Seq(), "slot": s}
}
