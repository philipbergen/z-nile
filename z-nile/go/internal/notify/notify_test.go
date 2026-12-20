package notify_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/notify"
	"znile/internal/web"
)

func TestParseConfigStrict(t *testing.T) {
	t.Parallel()
	good := []struct {
		name string
		text string
		want string
	}{
		{"double quoted", "# comment\n\nwebhook_url = \"https://hooks.slack.com/services/T1/B1/X1\"\n", "https://hooks.slack.com/services/T1/B1/X1"},
		{"single quoted", "webhook_url = 'https://discord.com/api/webhooks/1/tok' # inline comment\n", "https://discord.com/api/webhooks/1/tok"},
		{"escapes", `webhook_url = "https://ntfy.sh/topic\\a\"b"` + "\n", `https://ntfy.sh/topic\a"b`},
	}
	for _, tc := range good {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := notify.ParseConfig(tc.text)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.WebhookURL != tc.want {
				t.Fatalf("got %q, want %q", cfg.WebhookURL, tc.want)
			}
		})
	}

	secret := "SECRET_TOKEN_XYZ"
	bad := []struct {
		name string
		text string
	}{
		{"empty", ""},
		{"table header", "[notify]\nwebhook_url = \"https://ntfy.sh/" + secret + "\"\n"},
		{"unknown key", "other = \"x\"\nwebhook_url = \"https://ntfy.sh/" + secret + "\"\n"},
		{"duplicate", "webhook_url = \"https://ntfy.sh/a\"\nwebhook_url = \"https://ntfy.sh/" + secret + "\"\n"},
		{"unquoted", "webhook_url = https://ntfy.sh/" + secret + "\n"},
		{"multiline", "webhook_url = \"\"\"https://ntfy.sh/" + secret + "\"\"\"\n"},
		{"unclosed quote", "webhook_url = \"https://ntfy.sh/" + secret + "\n"},
		{"trailing garbage", "webhook_url = \"https://ntfy.sh/" + secret + "\" extra\n"},
		{"bad escape", "webhook_url = \"https://ntfy.sh/" + secret + "\\q\"\n"},
		{"http scheme", "webhook_url = \"http://127.0.0.1:8080/" + secret + "\"\n"},
		{"no host", "webhook_url = \"https:///path/" + secret + "\"\n"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := notify.ParseConfig(tc.text)
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("error leaked secret URL token: %v", err)
			}
		})
	}
}

func TestFormatCardSlackDiscordNtfy(t *testing.T) {
	t.Parallel()
	item := web.WaitingItem{
		Key:   "f0481:abc",
		ID:    "f0481",
		Title: "A & <Title> > all",
		What:  "no approval & <check>",
	}

	// Slack
	ct, body, format, err := notify.FormatCard("https://Hooks.Slack.com/services/T/B/S", item)
	if err != nil || format != "slack" || ct != "application/json" {
		t.Fatalf("slack: ct=%q format=%q err=%v", ct, format, err)
	}
	var slack map[string]any
	if err := json.Unmarshal(body, &slack); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(slack["text"].(string), "f0481") || !strings.Contains(slack["text"].(string), "no approval") {
		t.Fatalf("slack text: %v", slack["text"])
	}
	blockText := slack["blocks"].([]any)[0].(map[string]any)["text"].(map[string]any)["text"].(string)
	if !strings.Contains(blockText, "*f0481*") || !strings.Contains(blockText, "&amp;") || !strings.Contains(blockText, "&lt;Title&gt;") || !strings.Contains(blockText, "&gt; all") {
		t.Fatalf("slack mrkdwn escaping: %q", blockText)
	}

	// Discord + UTF-8 rune clipping
	longItem := web.WaitingItem{
		Key:   "f0481:abc",
		ID:    "f0481",
		Title: strings.Repeat("é", 400),
		What:  strings.Repeat("🚀", 2500),
	}
	for _, host := range []string{"https://discord.com/api/webhooks/1/2", "https://discordapp.com/api/webhooks/1/2"} {
		ct, body, format, err := notify.FormatCard(host, longItem)
		if err != nil || format != "discord" || ct != "application/json" {
			t.Fatalf("discord %s: ct=%q format=%q err=%v", host, ct, format, err)
		}
		var disc map[string]any
		if err := json.Unmarshal(body, &disc); err != nil {
			t.Fatal(err)
		}
		content := disc["content"].(string)
		embeds := disc["embeds"].([]any)
		embed := embeds[0].(map[string]any)
		if len([]rune(content)) > 2000 || len([]rune(embed["title"].(string))) > 256 || len([]rune(embed["description"].(string))) > 4096 {
			t.Fatalf("discord exceeded limits: content=%d title=%d desc=%d", len([]rune(content)), len([]rune(embed["title"].(string))), len([]rune(embed["description"].(string))))
		}
		if !strings.Contains(content, "f0481") || !strings.Contains(embed["title"].(string), "f0481") {
			t.Fatalf("discord missing id: %v %v", content, embed["title"])
		}
	}

	// ntfy.sh (any other host)
	ct, body, format, err = notify.FormatCard("https://ntfy.sh/pickman-alerts", item)
	if err != nil || format != "ntfy" || ct != "text/plain; charset=utf-8" {
		t.Fatalf("ntfy: ct=%q format=%q err=%v", ct, format, err)
	}
	s := string(body)
	if !strings.Contains(s, "f0481") || !strings.Contains(s, item.Title) || !strings.Contains(s, item.What) {
		t.Fatalf("ntfy body: %q", s)
	}

	// Invalid URL does not leak secret
	if _, _, _, err := notify.FormatCard("http://ntfy.sh/SECRET_LEAK", item); err == nil || strings.Contains(err.Error(), "SECRET_LEAK") {
		t.Fatalf("expected non-https error without secret leak, got %v", err)
	}
}

func TestNotifierRetriesAndPersists(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	apPath := filepath.Join(dir, "approvals.json")
	thPath := filepath.Join(dir, "themes.json")
	os.WriteFile(apPath, []byte(`{"version":2,"at":10,"run":"20261129T010203Z-a1b2","scope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","rafts":[{"id":"R1","title":"R","tickets":[{"id":"c0001","title":"One","hash":"h1","why":"no approval"}]}]}]}`), 0o600)
	os.WriteFile(thPath, []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","counts":{},"workers":[],"units":[{"id":"R0002","title":"Q","phase":"owner"}]}]}`), 0o600)

	var logBuf bytes.Buffer
	var mode atomic.Int32 // 0: 500, 1: sleep >2s (timeout), 2: 200 OK
	var mu sync.Mutex
	var received []string

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		buf.ReadFrom(r.Body)
		switch mode.Load() {
		case 0:
			w.WriteHeader(http.StatusInternalServerError)
		case 1:
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
			}
			w.WriteHeader(http.StatusOK)
		default:
			mu.Lock()
			received = append(received, buf.String())
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	n := notify.New(dir, &logBuf, srv.Client())
	ctx := context.Background()

	// 1. Missing notify.toml logs once (and has no "http" substring)
	n.Sync(ctx)
	n.Sync(ctx)
	if strings.Count(logBuf.String(), "notify.toml") != 1 {
		t.Fatalf("expected 1 missing notify.toml log, got %q", logBuf.String())
	}
	if strings.Contains(logBuf.String(), "http") {
		t.Fatalf("missing notify.toml log must not contain 'http': %q", logBuf.String())
	}

	// 2. Non-https logs once without full URL
	logBuf.Reset()
	os.WriteFile(filepath.Join(dir, "notify.toml"), []byte("webhook_url = \"http://127.0.0.1:9999/SECRET\"\n"), 0o600)
	n.Sync(ctx)
	n.Sync(ctx)
	if strings.Count(logBuf.String(), "https://") != 1 || strings.Contains(logBuf.String(), "SECRET") {
		t.Fatalf("unexpected non-https log: %q", logBuf.String())
	}

	// 3. Symlink notify.toml is refused
	logBuf.Reset()
	target := filepath.Join(dir, "real.toml")
	os.WriteFile(target, []byte("webhook_url = \""+srv.URL+"/SECRET_HOOK\"\n"), 0o600)
	os.Remove(filepath.Join(dir, "notify.toml"))
	if err := os.Symlink(target, filepath.Join(dir, "notify.toml")); err != nil {
		t.Skip("no symlinks")
	}
	n.Sync(ctx)
	if !strings.Contains(logBuf.String(), "notify.toml") {
		t.Fatalf("expected symlink refusal log, got %q", logBuf.String())
	}

	// 4. Regular notify.toml with 500 error: logs without secret path, does not persist
	logBuf.Reset()
	os.Remove(filepath.Join(dir, "notify.toml"))
	os.WriteFile(filepath.Join(dir, "notify.toml"), []byte("webhook_url = \""+srv.URL+"/SECRET_HOOK?tok=99\"\n"), 0o600)
	mode.Store(0)
	n.Sync(ctx)
	if _, err := os.Stat(filepath.Join(dir, "notified.tsv")); !os.IsNotExist(err) {
		t.Fatalf("notified.tsv must not exist after 500 error")
	}
	if strings.Contains(logBuf.String(), "SECRET_HOOK") || strings.Contains(logBuf.String(), "tok=99") {
		t.Fatalf("log leaked webhook path/query: %q", logBuf.String())
	}

	// 5. Timeout (>2s) aborts around 2s, does not persist, does not leak secret
	logBuf.Reset()
	mode.Store(1)
	// Put only 1 item so timeout test takes ~2s instead of 4s
	os.WriteFile(thPath, []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","themes":[]}`), 0o600)
	start := time.Now()
	n.Sync(ctx)
	if d := time.Since(start); d < 1500*time.Millisecond || d > 4500*time.Millisecond {
		t.Fatalf("expected ~2s timeout, took %v", d)
	}
	if _, err := os.Stat(filepath.Join(dir, "notified.tsv")); !os.IsNotExist(err) {
		t.Fatalf("notified.tsv must not exist after timeout")
	}
	if strings.Contains(logBuf.String(), "SECRET_HOOK") || strings.Contains(logBuf.String(), "tok=99") {
		t.Fatalf("timeout log leaked webhook path/query: %q", logBuf.String())
	}

	// 6. 200 OK persists to notified.tsv and survives restart
	os.WriteFile(thPath, []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","counts":{},"workers":[],"units":[{"id":"R0002","title":"Q","phase":"owner"}]}]}`), 0o600)
	mode.Store(2)
	n.Sync(ctx)
	mu.Lock()
	count1 := len(received)
	mu.Unlock()
	if count1 != 2 {
		t.Fatalf("expected 2 posts, got %d", count1)
	}
	tsv, err := os.ReadFile(filepath.Join(dir, "notified.tsv"))
	if err != nil || !strings.Contains(string(tsv), "c0001:h1\t") || !strings.Contains(string(tsv), "R0002:question\t") {
		t.Fatalf("unexpected notified.tsv: %v %q", err, string(tsv))
	}

	// Restarted Notifier does not re-post
	n2 := notify.New(dir, &logBuf, srv.Client())
	n2.Sync(ctx)
	mu.Lock()
	count2 := len(received)
	mu.Unlock()
	if count2 != 2 {
		t.Fatalf("expected no duplicate posts after restart, got %d", count2)
	}

	// Contract hash change triggers new post
	os.WriteFile(apPath, []byte(`{"version":2,"at":11,"run":"20261129T010204Z-a1b2","scope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","rafts":[{"id":"R1","title":"R","tickets":[{"id":"c0001","title":"One","hash":"h2","why":"changed: design"}]}]}]}`), 0o600)
	n2.Sync(ctx)
	mu.Lock()
	count3 := len(received)
	mu.Unlock()
	if count3 != 3 {
		t.Fatalf("expected 3 posts after hash change, got %d", count3)
	}
}
