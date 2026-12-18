package wire_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/wire"
)

// f0619: a daemon with no merge train answers each train op "unavailable", so zn done lands directly.
func TestTrainOpsWithoutATrainAreUnavailable(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	for _, op := range []string{"train-enqueue", "train-report", "train-status", "train-cancel"} {
		res, err := h.call(live.Request{Op: op, Train: &live.TrainRequest{Raft: "R0001"}})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if res.Reply == nil || res.Reply["ok"] != false || res.Reply["refused"] != "unavailable" {
			t.Errorf("%s: want a refusal naming unavailable, got %v", op, res.Reply)
		}
	}
}

// f0619: train-enqueue streams the owner's lines and then its end line, which the client hands to the caller; the owner
// hanging up ends the handler's context.
func TestTrainEnqueueStreamsAndHangupEndsIt(t *testing.T) {
	t.Parallel()
	h := start(t, nil)
	gone := make(chan struct{})
	h.srv.TrainEnqueue = func(ctx context.Context, r live.Request, send func(any) error) error {
		if r.Train == nil || r.Train.Raft == "hang" {
			if err := send(map[string]any{"action": "queued", "position": 1}); err != nil {
				return err
			}
			<-ctx.Done() // the owner hung up
			close(gone)
			return nil
		}
		if err := send(map[string]any{"action": "verify", "spec": "abc", "gen": 1}); err != nil {
			return err
		}
		return send(map[string]any{"end": "landed", "spec": "abc"})
	}
	c, err := wire.Dial(h.sock, "")
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	res, err := wire.Call(c, h.req(live.Request{Op: "train-enqueue", Train: &live.TrainRequest{Raft: "R0001"}}), 5*time.Second, func(line []byte) error {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			return err
		}
		got = append(got, m)
		return nil
	})
	if err != nil || res.End != "landed" || len(got) != 2 || got[0]["action"] != "verify" || got[1]["end"] != "landed" {
		t.Fatalf("want the verify line, then the end line: %v %+v %v", err, res, got)
	}
	c, err = wire.Dial(h.sock, "")
	if err != nil {
		t.Fatal(err)
	}
	first := make(chan struct{})
	go func() { // owner: this test; ends once the client sees its first line and hangs up
		_, _ = wire.Call(c, h.req(live.Request{Op: "train-enqueue", Train: &live.TrainRequest{Raft: "hang"}}), 5*time.Second, func([]byte) error {
			close(first)
			return context.Canceled // the caller stops reading: Call closes the connection
		})
	}()
	select {
	case <-first:
	case <-time.After(5 * time.Second):
		t.Fatal("no first line")
	}
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler's context did not end when the owner hung up")
	}
}
