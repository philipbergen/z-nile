package publish_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/publish"
)

func serveOneBrokerReq(bdir string, resp publish.BrokerResult) (<-chan publish.BrokerRequest, <-chan struct{}) {
	got := make(chan publish.BrokerRequest, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			entries, _ := os.ReadDir(bdir)
			for _, e := range entries {
				if !strings.HasSuffix(e.Name(), ".req") {
					continue
				}
				reqPath := filepath.Join(bdir, e.Name())
				raw, err := os.ReadFile(reqPath)
				if err != nil {
					continue
				}
				var req publish.BrokerRequest
				_ = json.Unmarshal(raw, &req)
				_ = os.Remove(reqPath)
				got <- req
				stem := strings.TrimSuffix(reqPath, ".req")
				rb, _ := json.Marshal(resp)
				_ = os.WriteFile(stem+".rtmp", rb, 0o600)
				_ = os.Rename(stem+".rtmp", stem+".res")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return got, done
}

func TestBrokerPushRefFailClosed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	validSHA := strings.Repeat("a", 40)

	for _, tc := range []struct {
		name string
		ref  string
		sha  string
		want string
	}{
		{name: "main branch", ref: "refs/heads/main", sha: validSHA, want: "refused"},
		{name: "unknown state ref", ref: "refs/zn/state/invalid", sha: validSHA, want: "refused"},
		{name: "empty sha", ref: "refs/zn/state/spend", sha: "", want: "invalid commit sha"},
		{name: "short sha", ref: "refs/zn/state/spend", sha: "deadbeef", want: "invalid commit sha"},
		{name: "non-hex sha", ref: "refs/zn/state/spend", sha: strings.Repeat("z", 40), want: "invalid commit sha"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			brokerDir := filepath.Join(t.TempDir(), "broker")
			if err := os.MkdirAll(brokerDir, 0o700); err != nil {
				t.Fatal(err)
			}
			err := publish.BrokerPushRef(ctx, brokerDir, "tok", tc.ref, tc.sha)
			if err == nil {
				t.Fatalf("BrokerPushRef(%q, %q) = nil, want error containing %q", tc.ref, tc.sha, tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("BrokerPushRef(%q, %q) err = %q, want substring %q", tc.ref, tc.sha, err.Error(), tc.want)
			}
		})
	}

	t.Run("unreachable broker dir", func(t *testing.T) {
		t.Parallel()
		brokerDir := filepath.Join(t.TempDir(), "broker")
		if err := os.MkdirAll(brokerDir, 0o700); err != nil {
			t.Fatal(err)
		}
		shortCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		defer cancel()
		err := publish.BrokerPushRef(shortCtx, brokerDir, "tok", "refs/zn/state/spend", validSHA)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("BrokerPushRef unreachable err = %v, want context.DeadlineExceeded", err)
		}
		entries, rerr := os.ReadDir(brokerDir)
		if rerr != nil {
			t.Fatal(rerr)
		}
		hasReq := false
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".req") {
				hasReq = true
				break
			}
		}
		if !hasReq {
			t.Fatalf("expected BrokerPushRef to write a .req file in %s before timing out", brokerDir)
		}
	})

	t.Run("allowed ref accepted", func(t *testing.T) {
		t.Parallel()
		brokerDir := filepath.Join(t.TempDir(), "broker")
		if err := os.MkdirAll(brokerDir, 0o700); err != nil {
			t.Fatal(err)
		}
		gotCh, done := serveOneBrokerReq(brokerDir, publish.BrokerResult{OK: true, Message: "pushed"})
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		err := publish.BrokerPushRef(callCtx, brokerDir, "secret-tok", "refs/zn/state/spend", validSHA)
		<-done
		if err != nil {
			t.Fatalf("BrokerPushRef allowed ref err = %v, want nil", err)
		}
		select {
		case req := <-gotCh:
			if req.Token != "secret-tok" || req.Ref != "refs/zn/state/spend" || req.SHA != validSHA {
				t.Fatalf("BrokerRequest = %+v, want token=secret-tok ref=refs/zn/state/spend sha=%s", req, validSHA)
			}
		default:
			t.Fatal("fake broker received no request")
		}
	})

	t.Run("broker denial", func(t *testing.T) {
		t.Parallel()
		brokerDir := filepath.Join(t.TempDir(), "broker")
		if err := os.MkdirAll(brokerDir, 0o700); err != nil {
			t.Fatal(err)
		}
		_, done := serveOneBrokerReq(brokerDir, publish.BrokerResult{OK: false, Message: "denied"})
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		err := publish.BrokerPushRef(callCtx, brokerDir, "secret-tok", "refs/zn/state/spend", validSHA)
		<-done
		if err == nil || !strings.Contains(err.Error(), "denied") {
			t.Fatalf("BrokerPushRef denied err = %v, want error containing %q", err, "denied")
		}
	})
}
