package d0848accept

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type unitsEnvelope struct {
	State string `json:"state"`
	Facts struct {
		Version      int `json:"version"`
		WithdrawnCut int `json:"withdrawn_cut"`
		Units        []struct {
			ID    string `json:"id"`
			State string `json:"state"`
			Fate  string `json:"fate"`
			To    string `json:"to"`
		} `json:"units"`
	} `json:"facts"`
}

type themesEnvelope struct {
	State string `json:"state"`
	Facts struct {
		Version int `json:"version"`
	} `json:"facts"`
}

type harness struct {
	t         *testing.T
	tmp       string
	repo      string
	origin    string
	stateDir  string
	gateDir   string
	realGit   string
	httpAddr  string
	sockPath  string
	srvCmd    *exec.Cmd
	srvDone   chan struct{}
	srvErr    error
	baseEnv   []string
	daemonEnv []string
}

func stripWrapperFromPath(p string) string {
	var kept []string
	for _, seg := range filepath.SplitList(p) {
		norm := filepath.ToSlash(filepath.Clean(seg))
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		kept = append(kept, seg)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func findRealGit() (string, string, error) {
	cleanPath := stripWrapperFromPath(os.Getenv("PATH"))
	if g := strings.TrimSpace(os.Getenv("ZN_REAL_GIT")); g != "" && !strings.HasSuffix(filepath.ToSlash(g), "/z-nile/bin/git") {
		if st, err := os.Stat(g); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return g, cleanPath, nil
		}
	}
	for _, dir := range filepath.SplitList(cleanPath) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand, cleanPath, nil
		}
	}
	return "", cleanPath, fmt.Errorf("no real git binary found in PATH %q", cleanPath)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	bin := os.Getenv("D0848_ZNLIVE_BIN")
	if bin == "" {
		t.Fatal("missing D0848_ZNLIVE_BIN")
	}
	realGit, cleanPath, err := findRealGit()
	if err != nil {
		t.Fatalf("find git: %v", err)
	}
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	stateDir := filepath.Join(tmp, "live")
	gateDir := filepath.Join(tmp, "gate")
	shimDir := filepath.Join(tmp, "shim")
	if err := os.MkdirAll(gateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}

	baseEnv := append(os.Environ(),
		"ZN_LIVE=",
		"GIT_OPTIONAL_LOCKS=0",
		"PATH="+cleanPath,
	)
	h := &harness{
		t:        t,
		tmp:      tmp,
		repo:     repo,
		origin:   origin,
		stateDir: stateDir,
		gateDir:  gateDir,
		realGit:  realGit,
		baseEnv:  baseEnv,
	}

	h.git("init", "-q", "--bare", "-b", "main", origin)
	h.git("clone", "-q", origin, repo)
	h.gitIn(repo, "config", "user.name", "D0848 Test")
	h.gitIn(repo, "config", "user.email", "d0848@example.invalid")

	h.writeFile("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	h.writeFile("z-nile/app/index.html", "<!doctype html><title>app</title>")
	h.writeFile("z-nile/app/live.js", "// live")
	h.writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	h.writeFile(".trackers/z-nile/issues/c0009/c0009.md", "---\nid: c0009\ntype: chore\ntitle: Old nine\nslug: old-nine\ncreated: 2026-12-01\ntributary: ui\nstatus: new\n---\n\n# c0009: Old nine\n")
	h.writeFile(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Live ten\nslug: live-ten\ncreated: 2026-12-02\ntributary: ui\nstatus: new\n---\n\n# c0010: Live ten\n")
	h.writeFile(".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Live eleven\nslug: live-eleven\ncreated: 2026-12-03\ntributary: ui\nstatus: new\n---\n\n# c0011: Live eleven\n")
	h.gitIn(repo, "add", "-A")
	h.gitIn(repo, "commit", "-qm", "seed items")

	// Withdraw/renumber c0009 -> c0010 so the withdrawn scan finds a real stub.
	h.gitIn(repo, "rm", "-rq", ".trackers/z-nile/issues/c0009")
	h.writeFile(".trackers/compaction.txt", "c0009 c0010\n")
	h.gitIn(repo, "add", "-A")
	h.gitIn(repo, "commit", "-qm", "renumber c0009 to c0010")
	h.gitIn(repo, "push", "-q", "-u", "origin", "main")

	// Write POSIX sh git wrapper that gates only the withdrawn deletion-log scan.
	shimPath := filepath.Join(shimDir, "git")
	shimScript := fmt.Sprintf(`#!/bin/sh
has_diff=0
has_names=0
for arg in "$@"; do
  case "$arg" in
    --diff-filter=D) has_diff=1 ;;
    --name-only) has_names=1 ;;
  esac
done
if [ "$has_diff" = "1" ] && [ "$has_names" = "1" ]; then
  printf 'hit\n' >> %q
  i=0
  while [ ! -f %q ] && [ "$i" -lt 600 ]; do
    sleep 0.025
    i=$((i + 1))
  done
fi
exec %q "$@"
`, filepath.Join(gateDir, "started"), filepath.Join(gateDir, "release"), realGit)
	if err := os.WriteFile(shimPath, []byte(shimScript), 0o755); err != nil {
		t.Fatal(err)
	}

	sockDir := strings.TrimRight(os.TempDir(), "/")
	sockDir = strings.TrimPrefix(sockDir, "/private")
	h.daemonEnv = append(os.Environ(),
		"ZN_LIVE=",
		"ZN_LIVE_SOCKDIR="+sockDir,
		"PATH="+shimDir+string(os.PathListSeparator)+cleanPath,
	)

	cmd := exec.Command(bin, "serve",
		"--dir", stateDir,
		"--repo-root", repo,
		"--sock-dir", sockDir,
		"--http",
		"--port", "0",
		"--bus-sync-every", "200ms",
		"--lost-after", "60s",
	)
	cmd.Env = h.daemonEnv
	if err := cmd.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	h.srvCmd = cmd
	h.srvDone = make(chan struct{})
	go func() {
		h.srvErr = cmd.Wait()
		close(h.srvDone)
	}()

	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(gateDir, "release"), []byte("1\n"), 0o644)
		select {
		case <-h.srvDone:
			return
		default:
		}
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-h.srvDone:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			<-h.srvDone
		}
	})

	// Wait briefly for HTTP & socket pointers (must come up even while withdrawn scan is blocked).
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if h.httpAddr == "" {
			if b, rerr := os.ReadFile(filepath.Join(stateDir, "http")); rerr == nil && strings.TrimSpace(string(b)) != "" {
				h.httpAddr = strings.TrimSpace(string(b))
			}
		}
		if h.sockPath == "" {
			if b, rerr := os.ReadFile(filepath.Join(stateDir, "socket")); rerr == nil && strings.TrimSpace(string(b)) != "" {
				h.sockPath = strings.TrimSpace(string(b))
			}
		}
		if h.httpAddr != "" && h.sockPath != "" {
			break
		}
		select {
		case <-h.srvDone:
			t.Fatalf("znlive exited before listening: %v", h.srvErr)
		default:
		}
		time.Sleep(20 * time.Millisecond)
	}
	if h.httpAddr == "" || h.sockPath == "" {
		t.Fatalf("znlive did not publish http/socket pointers while withdrawn scan was blocked (http=%q sock=%q)", h.httpAddr, h.sockPath)
	}
	return h
}

func (h *harness) git(args ...string) string {
	h.t.Helper()
	return h.gitIn(h.tmp, args...)
}

func (h *harness) gitIn(dir string, args ...string) string {
	h.t.Helper()
	cmd := exec.Command(h.realGit, args...)
	cmd.Dir = dir
	cmd.Env = h.baseEnv
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (h *harness) writeFile(rel, body string) {
	h.t.Helper()
	p := filepath.Join(h.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) scanStarts() int {
	b, err := os.ReadFile(filepath.Join(h.gateDir, "started"))
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func (h *harness) waitForScans(want int, timeout time.Duration) {
	h.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if h.scanStarts() >= want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.t.Fatalf("timed out waiting for %d withdrawn git log start(s); got %d", want, h.scanStarts())
}

func (h *harness) release() {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.gateDir, "release"), []byte("1\n"), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) block() {
	h.t.Helper()
	_ = os.Remove(filepath.Join(h.gateDir, "release"))
}

func (h *harness) getJSON(path string, timeout time.Duration) ([]byte, string, time.Duration) {
	h.t.Helper()
	client := &http.Client{Timeout: timeout}
	t0 := time.Now()
	resp, err := client.Get("http://" + h.httpAddr + path)
	if err != nil {
		h.t.Fatalf("GET %s failed (timeout %v): %v", path, timeout, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatalf("read GET %s body: %v", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		h.t.Fatalf("GET %s status=%d body=%s", path, resp.StatusCode, string(body))
	}
	return body, resp.Header.Get("ETag"), time.Since(t0)
}

func (h *harness) rpcStatus(timeout time.Duration) (map[string]any, time.Duration) {
	h.t.Helper()
	realDir, err := filepath.EvalSymlinks(h.stateDir)
	if err != nil {
		h.t.Fatalf("EvalSymlinks(%s): %v", h.stateDir, err)
	}
	t0 := time.Now()
	conn, err := net.DialTimeout("unix", h.sockPath, timeout)
	if err != nil {
		h.t.Fatalf("dial socket %s: %v", h.sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	req, err := json.Marshal(map[string]any{
		"op":    "status",
		"dir":   realDir,
		"proto": 1,
	})
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := conn.Write(append(req, '\n')); err != nil {
		h.t.Fatalf("write status RPC: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		h.t.Fatalf("read status RPC reply (timeout %v): %v", timeout, err)
	}
	var rep map[string]any
	if err := json.Unmarshal(line, &rep); err != nil {
		h.t.Fatalf("decode status RPC reply %q: %v", string(line), err)
	}
	if ok, _ := rep["ok"].(bool); !ok {
		h.t.Fatalf("status RPC returned not ok: %+v", rep)
	}
	return rep, time.Since(t0)
}

func findUnit(env unitsEnvelope, id string) (state, fate, to string, ok bool) {
	for _, u := range env.Facts.Units {
		if u.ID == id {
			return u.State, u.Fate, u.To, true
		}
	}
	return "", "", "", false
}

func TestD0848AC1_RequestsDoNotBlockDuringWithdrawnScan(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.waitForScans(1, 5*time.Second)

	unitsBody, _, ud := h.getJSON("/api/units", time.Second)
	var ue unitsEnvelope
	if err := json.Unmarshal(unitsBody, &ue); err != nil || ue.State != "ok" || ue.Facts.Version != 1 {
		t.Fatalf("/api/units invalid while scan blocked: err=%v state=%q ver=%d body=%s", err, ue.State, ue.Facts.Version, string(unitsBody))
	}
	if state, _, _, ok := findUnit(ue, "c0010"); !ok || state != "backlog" {
		t.Fatalf("expected live item c0010 in /api/units while scan blocked: ok=%v state=%q", ok, state)
	}

	themesBody, _, td := h.getJSON("/api/themes", time.Second)
	var te themesEnvelope
	if err := json.Unmarshal(themesBody, &te); err != nil || te.State != "ok" || te.Facts.Version != 1 {
		t.Fatalf("/api/themes invalid while scan blocked: err=%v state=%q ver=%d body=%s", err, te.State, te.Facts.Version, string(themesBody))
	}

	rep, sd := h.rpcStatus(time.Second)
	if _, hasIndex := rep["index"]; !hasIndex {
		t.Fatalf("status RPC reply missing index metadata: %+v", rep)
	}

	if _, err := os.Stat(filepath.Join(h.gateDir, "release")); err == nil {
		t.Fatal("release marker unexpectedly existed during non-blocking assertions")
	}
	t.Logf("served while withdrawn scan blocked: /api/units=%v /api/themes=%v status=%v", ud, td, sd)
}

func TestD0848AC2_WithdrawnStubsConvergeAndPreserveCacheOnAdvance(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.waitForScans(1, 5*time.Second)

	// Capture initial /api/units response while cold scan is blocked.
	_, initialETag, _ := h.getJSON("/api/units", time.Second)

	// Release cold scan and wait for c0009 withdrawn stub to appear with unchanged schema and new ETag.
	h.release()
	var afterColdETag string
	deadline := time.Now().Add(5 * time.Second)
	converged := false
	for time.Now().Before(deadline) {
		body, etag, _ := h.getJSON("/api/units", time.Second)
		var ue unitsEnvelope
		if err := json.Unmarshal(body, &ue); err == nil && ue.State == "ok" {
			if st, fate, to, ok := findUnit(ue, "c0009"); ok && st == "withdrawn" && fate == "renumbered" && to == "c0010" && ue.Facts.WithdrawnCut == 0 {
				afterColdETag = etag
				converged = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !converged {
		t.Fatal("withdrawn stub c0009 (renumbered -> c0010) did not converge in /api/units after scan completed")
	}
	if initialETag != "" && afterColdETag == initialETag {
		t.Fatalf("/api/units ETag did not advance after withdrawn stub arrived: %q", afterColdETag)
	}

	// Re-arm block, advance origin/main with a deletion (c0011), and confirm cached c0009 stays visible and requests stay fast.
	before := h.scanStarts()
	h.block()
	h.gitIn(h.repo, "rm", "-rq", ".trackers/z-nile/issues/c0011")
	h.gitIn(h.repo, "commit", "-qm", "remove c0011")
	h.gitIn(h.repo, "push", "-q", "origin", "main")

	bodyDuring, _, _ := h.getJSON("/api/units", time.Second)
	h.waitForScans(before+1, 5*time.Second)

	var ueDuring unitsEnvelope
	if err := json.Unmarshal(bodyDuring, &ueDuring); err != nil || ueDuring.State != "ok" {
		t.Fatalf("/api/units invalid during second blocked scan: err=%v", err)
	}
	if st, fate, to, ok := findUnit(ueDuring, "c0009"); !ok || st != "withdrawn" || fate != "renumbered" || to != "c0010" {
		t.Fatalf("cached withdrawn stub c0009 lost during second blocked scan: ok=%v state=%q fate=%q to=%q", ok, st, fate, to)
	}
	h.getJSON("/api/themes", time.Second)
	h.rpcStatus(time.Second)

	// Release second scan and verify newly deleted c0011 converges as withdrawn/removed.
	h.release()
	deadline = time.Now().Add(5 * time.Second)
	converged11 := false
	for time.Now().Before(deadline) {
		body, _, _ := h.getJSON("/api/units", time.Second)
		var ue unitsEnvelope
		if err := json.Unmarshal(body, &ue); err == nil && ue.State == "ok" {
			st9, _, _, ok9 := findUnit(ue, "c0009")
			st11, fate11, _, ok11 := findUnit(ue, "c0011")
			if ok9 && st9 == "withdrawn" && ok11 && st11 == "withdrawn" && fate11 == "removed" {
				converged11 = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !converged11 {
		t.Fatal("newly deleted c0011 did not converge as withdrawn/removed after second scan completed")
	}
}

func TestD0848AC3_ShutdownCancelsBlockedWithdrawnScan(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.waitForScans(1, 5*time.Second)

	// Never create release marker: SIGINT must cancel the in-flight withdrawn scan and exit promptly.
	t0 := time.Now()
	if err := h.srvCmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("signal SIGINT: %v", err)
	}
	select {
	case <-h.srvDone:
		if h.srvErr != nil {
			t.Fatalf("znlive exited with error on SIGINT during blocked withdrawn scan: %v", h.srvErr)
		}
		t.Logf("znlive shut down in %v while withdrawn scan was blocked", time.Since(t0))
	case <-time.After(2 * time.Second):
		t.Fatalf("znlive did not shut down within 2s while withdrawn scan was blocked")
	}
}
