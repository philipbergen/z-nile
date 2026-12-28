package livecmd

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/notify"
)

func TestRunNotifierOffRequestPathAndFiltered(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "approvals.json"), []byte(`{"version":2,"at":10,"run":"20261129T010203Z-a1b2","scope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","rafts":[{"id":"R1","title":"R","tickets":[{"id":"c0001","title":"One","hash":"h1","why":"no approval"}]}]}]}`), 0o600)
	os.WriteFile(filepath.Join(dir, "themes.json"), []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","counts":{},"workers":[],"units":[{"id":"R0002","title":"Q","phase":"owner"}]}]}`), 0o600)

	started := make(chan struct{}, 4)
	release := make(chan struct{})
	var mu sync.Mutex
	var posts int
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		mu.Lock()
		posts++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	os.WriteFile(filepath.Join(dir, "notify.toml"), []byte("webhook_url = \""+srv.URL+"/hook\"\n"), 0o600)

	core := live.New(live.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	var logBuf bytes.Buffer
	n := notify.New(dir, &logBuf, srv.Client())
	done := make(chan struct{})
	since := core.Seq()
	go func() {
		defer close(done)
		runNotifier(ctx, core, n, since)
	}()

	// Non-matching poke and non-poke events do not trigger notifier
	core.Do(live.Request{Op: "emit", Proto: live.Proto, Reason: "review-filed"})
	core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "units"})
	select {
	case <-started:
		t.Fatal("notifier ran for non-approvals/themes event")
	case <-time.After(80 * time.Millisecond):
	}

	// Approvals poke does not block Do while webhook handler holds the request
	t0 := time.Now()
	rep := core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "approvals"})
	if !rep.OK() {
		t.Fatalf("poke failed: %v", rep)
	}
	if d := time.Since(t0); d > 100*time.Millisecond {
		t.Fatalf("poke blocked on notifier: %v", d)
	}
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("notifier did not post on approvals poke")
	}
	close(release)

	// Wait until both items are written to notified.tsv
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(filepath.Join(dir, "notified.tsv")); err == nil && bytes.Contains(b, []byte("R0002:question")) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	gotPosts := posts
	mu.Unlock()
	if gotPosts != 2 {
		t.Fatalf("expected 2 posts, got %d", gotPosts)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("runNotifier did not stop on context cancel")
	}
}
