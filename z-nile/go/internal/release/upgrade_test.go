package release

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanCompare(t *testing.T) {
	t.Parallel()
	dec, err := PlanCompare(200, []byte(`{"status":"behind"}`))
	if err != nil || dec.Action != ActionUpgrade || dec.Status != "behind" {
		t.Fatalf("behind: dec=%+v err=%v", dec, err)
	}
	for _, status := range []string{"identical", "ahead", "diverged"} {
		dec, err := PlanCompare(200, []byte(`{"status":"`+status+`"}`))
		if err != nil || dec.Action != ActionNoop || dec.Status != status || !strings.Contains(dec.Message, status) {
			t.Fatalf("%s: dec=%+v err=%v", status, dec, err)
		}
	}
	for _, tc := range []struct {
		code int
		body string
	}{
		{200, `{"status":"weird"}`},
		{200, `not-json`},
		{404, `{"message":"Not Found"}`},
		{500, `{"message":"Internal Server Error"}`},
	} {
		dec, err := PlanCompare(tc.code, []byte(tc.body))
		if err == nil || dec.Action != ActionError {
			t.Fatalf("code=%d body=%q: expected error, got dec=%+v err=%v", tc.code, tc.body, dec, err)
		}
	}
}

func TestUpgradePreconditionsBeforeNetwork(t *testing.T) {
	t.Parallel()
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	defer srv.Close()

	dir := t.TempDir()
	bin := filepath.Join(dir, "zn")
	if err := os.WriteFile(bin, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := Upgrade(context.Background(), UpgradeOptions{
		ExePath:         bin,
		InstalledCommit: strings.Repeat("a", 40),
		GOOS:            "linux",
		GOARCH:          "amd64",
		Repo:            DefaultRepo,
		APIBase:         srv.URL,
		CurrentUID:      501,
		StatUID:         func(string) (int, error) { return 501, nil },
		Client:          srv.Client(),
	})
	var ref *RefusalError
	if !errors.As(err, &ref) || !strings.Contains(err.Error(), "linux/amd64") {
		t.Fatalf("platform refusal: err=%v", err)
	}

	err = Upgrade(context.Background(), UpgradeOptions{
		ExePath:         bin,
		InstalledCommit: "",
		GOOS:            "darwin",
		GOARCH:          "arm64",
		Repo:            DefaultRepo,
		APIBase:         srv.URL,
		CurrentUID:      501,
		StatUID:         func(string) (int, error) { return 501, nil },
		Client:          srv.Client(),
	})
	if !errors.As(err, &ref) || !strings.Contains(err.Error(), "zn install") {
		t.Fatalf("empty commit refusal: err=%v", err)
	}
	if hits != 0 {
		t.Fatalf("expected 0 HTTP calls on precondition refusal, got %d", hits)
	}
}

func TestUpgradeRefusesForeignOwnerAndPrintsSudoCommand(t *testing.T) {
	t.Parallel()
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(500)
	}))
	defer srv.Close()

	dir := t.TempDir()
	bin := filepath.Join(dir, "zn")
	if err := os.WriteFile(bin, []byte("owned-by-root"), 0o755); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	err := Upgrade(context.Background(), UpgradeOptions{
		ExePath:         bin,
		InstalledCommit: strings.Repeat("a", 40),
		GOOS:            "darwin",
		GOARCH:          "arm64",
		Repo:            DefaultRepo,
		APIBase:         srv.URL,
		CurrentUID:      501,
		StatUID:         func(string) (int, error) { return 0, nil },
		Client:          srv.Client(),
		Stderr:          &stderr,
	})
	var ref *RefusalError
	if !errors.As(err, &ref) {
		t.Fatalf("expected RefusalError, got %v", err)
	}
	if !strings.Contains(err.Error(), "sudo zn upgrade") || !strings.Contains(err.Error(), bin) {
		t.Fatalf("error %q should name path %q and `sudo zn upgrade`", err.Error(), bin)
	}
	if hits != 0 {
		t.Fatalf("expected 0 HTTP calls on ownership refusal, got %d", hits)
	}
	got, _ := os.ReadFile(bin)
	if string(got) != "owned-by-root" {
		t.Fatalf("binary modified: %q", got)
	}
}

func TestUpgradeCompareAndAtomicReplace(t *testing.T) {
	t.Parallel()
	cOld := strings.Repeat("1", 40)
	cNew := strings.Repeat("2", 40)
	newBytes := []byte("new-zn-binary-contents")
	sum := sha256.Sum256(newBytes)
	sumsBody := "# commit " + cNew + "\n" + hex.EncodeToString(sum[:]) + "  zn-darwin-arm64\n"

	var calls []string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/repos/philipbergen/z-nile/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":         "zn-" + cNew[:12],
				"target_commitish": cNew,
				"assets": []map[string]string{
					{"name": "SHA256SUMS", "browser_download_url": srv.URL + "/assets/SHA256SUMS"},
					{"name": "zn-darwin-arm64", "browser_download_url": srv.URL + "/assets/zn-darwin-arm64"},
				},
			})
		case "/repos/philipbergen/z-nile/compare/" + cNew + "..." + cOld:
			_, _ = w.Write([]byte(`{"status":"behind"}`))
		case "/assets/SHA256SUMS":
			_, _ = w.Write([]byte(sumsBody))
		case "/assets/zn-darwin-arm64":
			_, _ = w.Write(newBytes)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	bin := filepath.Join(dir, "zn")
	if err := os.WriteFile(bin, []byte("old-zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	err := Upgrade(context.Background(), UpgradeOptions{
		ExePath:         bin,
		InstalledCommit: cOld,
		GOOS:            "darwin",
		GOARCH:          "arm64",
		Repo:            DefaultRepo,
		APIBase:         srv.URL,
		CurrentUID:      501,
		StatUID:         func(string) (int, error) { return 501, nil },
		Client:          srv.Client(),
		Stdout:          &stdout,
	})
	if err != nil {
		t.Fatalf("Upgrade failed: %v", err)
	}
	wantCalls := []string{
		"GET /repos/philipbergen/z-nile/releases/latest",
		"GET /repos/philipbergen/z-nile/compare/" + cNew + "..." + cOld,
		"GET /assets/SHA256SUMS",
		"GET /assets/zn-darwin-arm64",
	}
	if strings.Join(calls, ",") != strings.Join(wantCalls, ",") {
		t.Fatalf("calls = %v, want %v", calls, wantCalls)
	}
	got, _ := os.ReadFile(bin)
	if !bytes.Equal(got, newBytes) {
		t.Fatalf("installed bytes = %q, want %q", got, newBytes)
	}
	st, _ := os.Stat(bin)
	if st.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, want 0755", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("expected 1 file in bin dir, got %d", len(entries))
	}
}

func TestUpgradeTagRefResolutionAndNoop(t *testing.T) {
	t.Parallel()
	cOld := strings.Repeat("1", 40)
	cNew := strings.Repeat("3", 40)
	assetHits := 0

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/philipbergen/z-nile/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":         "zn-" + cNew[:12],
				"target_commitish": "main",
				"assets": []map[string]string{
					{"name": "SHA256SUMS", "browser_download_url": srv.URL + "/assets/SHA256SUMS"},
					{"name": "zn-darwin-arm64", "browser_download_url": srv.URL + "/assets/zn-darwin-arm64"},
				},
			})
		case "/repos/philipbergen/z-nile/git/ref/tags/zn-" + cNew[:12]:
			_, _ = w.Write([]byte(`{"object":{"type":"tag","sha":"tagobj123"}}`))
		case "/repos/philipbergen/z-nile/git/tags/tagobj123":
			_, _ = w.Write([]byte(`{"object":{"type":"commit","sha":"` + cNew + `"}}`))
		case "/repos/philipbergen/z-nile/compare/" + cNew + "..." + cOld:
			_, _ = w.Write([]byte(`{"status":"identical"}`))
		default:
			assetHits++
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	bin := filepath.Join(dir, "zn")
	if err := os.WriteFile(bin, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	err := Upgrade(context.Background(), UpgradeOptions{
		ExePath:         bin,
		InstalledCommit: cOld,
		GOOS:            "darwin",
		GOARCH:          "arm64",
		Repo:            DefaultRepo,
		APIBase:         srv.URL,
		CurrentUID:      501,
		StatUID:         func(string) (int, error) { return 501, nil },
		Client:          srv.Client(),
		Stdout:          &stdout,
	})
	if err != nil {
		t.Fatalf("Upgrade identical failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "identical") || assetHits != 0 {
		t.Fatalf("stdout=%q assetHits=%d", stdout.String(), assetHits)
	}
}

func TestUpgradeNoReleaseAndMismatch(t *testing.T) {
	t.Parallel()
	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	}))
	defer srv404.Close()

	dir := t.TempDir()
	bin := filepath.Join(dir, "zn")
	if err := os.WriteFile(bin, []byte("keep-me"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := Upgrade(context.Background(), UpgradeOptions{
		ExePath:         bin,
		InstalledCommit: strings.Repeat("a", 40),
		GOOS:            "darwin",
		GOARCH:          "arm64",
		Repo:            DefaultRepo,
		APIBase:         srv404.URL,
		CurrentUID:      501,
		StatUID:         func(string) (int, error) { return 501, nil },
		Client:          srv404.Client(),
	})
	var ref *RefusalError
	if !errors.As(err, &ref) || !strings.Contains(strings.ToLower(err.Error()), "no release") {
		t.Fatalf("expected no-release refusal, got %v", err)
	}

	cOld := strings.Repeat("1", 40)
	cNew := strings.Repeat("2", 40)
	var srvBad *httptest.Server
	srvBad = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/philipbergen/z-nile/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":         "zn-" + cNew[:12],
				"target_commitish": cNew,
				"assets": []map[string]string{
					{"name": "SHA256SUMS", "browser_download_url": srvBad.URL + "/assets/SHA256SUMS"},
					{"name": "zn-darwin-arm64", "browser_download_url": srvBad.URL + "/assets/zn-darwin-arm64"},
				},
			})
		case "/repos/philipbergen/z-nile/compare/" + cNew + "..." + cOld:
			_, _ = w.Write([]byte(`{"status":"behind"}`))
		case "/assets/SHA256SUMS":
			_, _ = w.Write([]byte("# commit " + cNew + "\n" + strings.Repeat("0", 64) + "  zn-darwin-arm64\n"))
		case "/assets/zn-darwin-arm64":
			_, _ = w.Write([]byte("tampered"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srvBad.Close()

	err = Upgrade(context.Background(), UpgradeOptions{
		ExePath:         bin,
		InstalledCommit: cOld,
		GOOS:            "darwin",
		GOARCH:          "arm64",
		Repo:            DefaultRepo,
		APIBase:         srvBad.URL,
		CurrentUID:      501,
		StatUID:         func(string) (int, error) { return 501, nil },
		Client:          srvBad.Client(),
	})
	if err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}
	got, _ := os.ReadFile(bin)
	if string(got) != "keep-me" {
		t.Fatalf("binary changed on mismatch: %q", got)
	}
}
