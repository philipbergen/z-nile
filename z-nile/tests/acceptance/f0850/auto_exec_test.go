package f0850_acceptance_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

var hex64Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

type rig struct {
	t       *testing.T
	tmp     string
	sockDir string
	bin     string
	orig    []byte
	cmds    []*exec.Cmd
}

func newRig(t *testing.T) *rig {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Short socket dir so Unix socket paths stay well under the 100-byte limit inside jails.
	sockDir, err := os.MkdirTemp("", "f0850s-")
	if err != nil {
		t.Fatal(err)
	}
	sockDir, err = filepath.EvalSymlinks(sockDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	goDir := os.Getenv("F0850_GO_DIR")
	if goDir == "" {
		goDir, err = filepath.Abs("../../../go")
		if err != nil {
			t.Fatal(err)
		}
	}
	built := filepath.Join(tmp, "znlive.built")
	build := exec.Command("go", "build", "-o", built, "./cmd/znlive")
	build.Dir = goDir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/znlive (in %s): %v\n%s", goDir, err, out)
	}
	orig, err := os.ReadFile(built)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, "znlive")
	if err := os.WriteFile(bin, orig, 0o755); err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, tmp: tmp, sockDir: sockDir, bin: bin, orig: orig}
	t.Cleanup(func() {
		for _, c := range r.cmds {
			if c.Process != nil && c.ProcessState == nil {
				_ = c.Process.Signal(syscall.SIGKILL)
				_, _ = c.Process.Wait()
			}
		}
	})
	return r
}

func (r *rig) makeAppPage(dir, marker string) string {
	r.t.Helper()
	appDir := filepath.Join(dir, "z-nile", "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		r.t.Fatal(err)
	}
	idx := filepath.Join(appDir, "index.html")
	if err := os.WriteFile(idx, []byte("<!doctype html><title>"+marker+"</title>"), 0o644); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "live.js"), []byte("// "+marker+"\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
	return idx
}

func (r *rig) env() []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + r.tmp,
		"TMPDIR=" + r.sockDir,
		"ZN_LIVE_SOCKDIR=" + r.sockDir,
		"ZN_LIVE_BUS_SYNC=off",
	}
}

func (r *rig) startServeSync(stateDir string, logBuf io.Writer, extra ...string) *exec.Cmd {
	r.t.Helper()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		r.t.Fatal(err)
	}
	args := append([]string{"serve", "--dir", stateDir, "--sock-dir", r.sockDir, "--check-every", "500ms", "--idle-exit", "30s"}, extra...)
	var cmd *exec.Cmd
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		cmd = exec.Command(r.bin, args...)
		cmd.Env = r.env()
		if logBuf != nil {
			cmd.Stderr = logBuf
		}
		err = cmd.Start()
		if err == nil || !errors.Is(err, syscall.ETXTBSY) {
			break
		}
		time.Sleep(time.Duration(attempt+1) * time.Millisecond)
	}
	if err != nil {
		r.t.Fatalf("start serve: %v", err)
	}
	r.cmds = append(r.cmds, cmd)
	return cmd
}

type syncBuf struct {
	mu  chan struct{}
	buf bytes.Buffer
}

func newSyncBuf() *syncBuf {
	ch := make(chan struct{}, 1)
	ch <- struct{}{}
	return &syncBuf{mu: ch}
}

func (s *syncBuf) Write(p []byte) (int, error) {
	<-s.mu
	defer func() { s.mu <- struct{}{} }()
	return s.buf.Write(p)
}

func (s *syncBuf) String() string {
	<-s.mu
	defer func() { s.mu <- struct{}{} }()
	return s.buf.String()
}

func (r *rig) waitFile(path string, timeout time.Duration) string {
	r.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(path); err == nil {
			if s := strings.TrimSpace(string(b)); s != "" {
				return s
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.t.Fatalf("timed out waiting for non-empty file %s", path)
	return ""
}

func (r *rig) sendSock(sockPath string, payload map[string]any) map[string]any {
	r.t.Helper()
	conn, err := net.DialTimeout("unix", sockPath, 3*time.Second)
	if err != nil {
		r.t.Fatalf("dial %s: %v", sockPath, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	b, err := json.Marshal(payload)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := conn.Write(append(b, '\n')); err != nil {
		r.t.Fatal(err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		r.t.Fatalf("read reply: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(line, &out); err != nil {
		r.t.Fatalf("decode reply %q: %v", line, err)
	}
	return out
}

func (r *rig) replaceBinary(data []byte, mode os.FileMode) {
	r.t.Helper()
	tmp := r.bin + ".new"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Rename(tmp, r.bin); err != nil {
		r.t.Fatal(err)
	}
}

func openHelloSSE(t *testing.T, addr string) (hello map[string]any, rawLine string, closed <-chan struct{}, cancel func()) {
	t.Helper()
	ctx, cancelFn := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		cancelFn()
		t.Fatalf("GET /api/events: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		cancelFn()
		_ = resp.Body.Close()
		t.Fatalf("GET /api/events status = %d, want 200", resp.StatusCode)
	}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data: ") {
			rawLine = line
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &hello); err != nil {
				cancelFn()
				_ = resp.Body.Close()
				t.Fatalf("bad hello JSON %q: %v", line, err)
			}
			break
		}
	}
	if hello == nil {
		cancelFn()
		_ = resp.Body.Close()
		t.Fatalf("SSE stream ended before hello event")
	}
	ch := make(chan struct{})
	go func() { // owner: openHelloSSE; ends when server closes stream or caller cancels
		defer close(ch)
		defer resp.Body.Close()
		for sc.Scan() {
		}
	}()
	return hello, rawLine, ch, cancelFn
}

func portOf(addr string) string {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	return p
}

func lockHeldByOther(lockPath string) bool {
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// AC1: replacing the serving binary execs into the new binary with the same PID, drains SSE, preserves port and state, and advertises a new build.
func TestAC1_BinaryReplacementExecsSamePIDAndPort(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	state := filepath.Join(r.tmp, "state1")
	repo := filepath.Join(r.tmp, "repo1")
	page := r.makeAppPage(repo, "ac1-page")
	logs := newSyncBuf()
	cmd := r.startServeSync(state, logs, "--http", "--port", "0", "--page", page)
	pid1 := cmd.Process.Pid
	sock := r.waitFile(filepath.Join(state, "socket"), 5*time.Second)
	addr1 := r.waitFile(filepath.Join(state, "http"), 5*time.Second)
	port1 := portOf(addr1)
	if port1 == "" {
		t.Fatalf("bad http address %q", addr1)
	}
	if last := r.waitFile(filepath.Join(state, "http.last"), 2*time.Second); last != port1 {
		t.Fatalf("http.last = %q, want %q", last, port1)
	}
	if rep := r.sendSock(sock, map[string]any{
		"op": "register", "proto": 1, "dir": state, "worker": "w1", "cli": "fake", "pid": os.Getpid(),
	}); rep["ok"] != true {
		t.Fatalf("register failed: %v", rep)
	}
	hello1, raw1, closed1, cancel1 := openHelloSSE(t, addr1)
	defer cancel1()
	build1, _ := hello1["build"].(string)
	if build1 == "" {
		t.Fatalf("SSE hello missing non-empty build field: %s", raw1)
	}
	if strings.Contains(raw1, "token") || strings.Contains(raw1, "#t=") {
		t.Fatalf("SSE hello leaked token data: %s", raw1)
	}

	// Atomically replace the binary on disk with a newer build (distinct size and mtime).
	r.replaceBinary(append(append([]byte{}, r.orig...), '\n'), 0o755)

	select {
	case <-closed1:
	case <-time.After(6 * time.Second):
		t.Fatalf("old SSE stream was not drained after binary replacement; logs:\n%s", logs.String())
	}

	// Poll until the exec'd daemon answers on the exact same port with a new build id.
	deadline := time.Now().Add(6 * time.Second)
	var hello2 map[string]any
	var raw2 string
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid1, 0); err != nil {
			t.Fatalf("daemon pid %d exited instead of execing into the new binary: %v; logs:\n%s", pid1, err, logs.String())
		}
		resp, err := (&http.Client{Timeout: 500 * time.Millisecond}).Get("http://" + addr1 + "/api/events")
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data: ") {
				raw2 = line
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &hello2)
				break
			}
		}
		_ = resp.Body.Close()
		if b2, _ := hello2["build"].(string); b2 != "" && b2 != build1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	build2, _ := hello2["build"].(string)
	if build2 == "" || build2 == build1 {
		t.Fatalf("after replacement expected new hello build != %q, got %q (raw=%q); logs:\n%s", build1, build2, raw2, logs.String())
	}
	if gotAddr := r.waitFile(filepath.Join(state, "http"), 2*time.Second); gotAddr != addr1 {
		t.Fatalf("http addr changed across exec: %q -> %q", addr1, gotAddr)
	}
	if gotLast := r.waitFile(filepath.Join(state, "http.last"), 2*time.Second); gotLast != port1 {
		t.Fatalf("http.last changed across exec: %q -> %q", port1, gotLast)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Get("http://" + addr1 + "/api/state")
	if err != nil {
		t.Fatalf("GET /api/state after exec: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"w1"`) {
		t.Fatalf("/api/state lost worker w1 after exec: %s", body)
	}
}

// AC2: dynamically enabled HTTP app survives exec on the same port without persisting owner tokens, lock stays held, and HTTP-off daemons stay HTTP-off.
func TestAC2_DynamicAppPreservedAndPoolDrained(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	state := filepath.Join(r.tmp, "state2")
	stateNoHTTP := filepath.Join(r.tmp, "state-no-http")
	repo := filepath.Join(r.tmp, "repo2")
	page := r.makeAppPage(repo, "ac2-canon-marker")
	logs := newSyncBuf()
	cmd := r.startServeSync(state, logs, "--repo-root", repo)
	pid1 := cmd.Process.Pid
	sock := r.waitFile(filepath.Join(state, "socket"), 5*time.Second)
	if _, err := os.Stat(filepath.Join(state, "http")); err == nil {
		t.Fatal("daemon opened HTTP before app request")
	}

	// Second daemon with HTTP off must stay HTTP-off across exec.
	logs2 := newSyncBuf()
	cmd2 := r.startServeSync(stateNoHTTP, logs2)
	pid2 := cmd2.Process.Pid
	sock2 := r.waitFile(filepath.Join(stateNoHTTP, "socket"), 5*time.Second)
	if rep := r.sendSock(sock2, map[string]any{
		"op": "register", "proto": 1, "dir": stateNoHTTP, "worker": "w2", "cli": "fake", "pid": os.Getpid(),
	}); rep["ok"] != true {
		t.Fatalf("register state2 failed: %v", rep)
	}

	// Enable HTTP dynamically and mint an owner token.
	appRep := r.sendSock(sock, map[string]any{
		"op": "app", "proto": 1, "dir": state, "page": page, "owner": true, "explicit_page": false,
	})
	if appRep["ok"] != true {
		t.Fatalf("dynamic owner app failed: %v", appRep)
	}
	addr1, _ := appRep["addr"].(string)
	tok1, _ := appRep["token"].(string)
	if addr1 == "" || !hex64Re.MatchString(tok1) {
		t.Fatalf("unexpected app reply: %v", appRep)
	}
	hello1, raw1, closed1, cancel1 := openHelloSSE(t, addr1)
	defer cancel1()
	build1, _ := hello1["build"].(string)
	if build1 == "" {
		t.Fatalf("SSE hello missing build field: %s", raw1)
	}

	// Replace binary on disk.
	r.replaceBinary(append(append([]byte{}, r.orig...), '\n'), 0o755)

	select {
	case <-closed1:
	case <-time.After(6 * time.Second):
		t.Fatalf("old SSE stream was not drained after binary replacement; logs:\n%s", logs.String())
	}

	// Wait for new build on same port.
	deadline := time.Now().Add(6 * time.Second)
	var build2 string
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid1, 0); err != nil {
			t.Fatalf("daemon pid %d exited instead of execing: %v; logs:\n%s", pid1, err, logs.String())
		}
		resp, err := (&http.Client{Timeout: 500 * time.Millisecond}).Get("http://" + addr1 + "/api/events")
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data: ") {
				var h map[string]any
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &h)
				build2, _ = h["build"].(string)
				break
			}
		}
		_ = resp.Body.Close()
		if build2 != "" && build2 != build1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if build2 == "" || build2 == build1 {
		t.Fatalf("dynamic app did not exec to new build (build1=%q build2=%q); logs:\n%s", build1, build2, logs.String())
	}

	// Lock must still be held continuously.
	if !lockHeldByOther(filepath.Join(state, "lock")) {
		t.Fatal("daemon lock was not held after exec")
	}

	// Canonical page marker preserved on the same port.
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Get("http://" + addr1 + "/")
	if err != nil {
		t.Fatalf("GET / after exec: %v", err)
	}
	pageBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(pageBody), "ac2-canon-marker") {
		t.Fatalf("GET / after exec: status=%d body=%q", resp.StatusCode, pageBody)
	}

	// Pre-exec owner token must NOT survive restart.
	req, _ := http.NewRequest(http.MethodPost, "http://"+addr1+"/api/approve", strings.NewReader(`{}`))
	req.Header.Set("Origin", "http://"+addr1)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-Zn-Token", tok1)
	postResp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("POST /api/approve with old token: %v", err)
	}
	_ = postResp.Body.Close()
	if postResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old owner token returned %d after exec, want 401", postResp.StatusCode)
	}

	// Plain app request after exec returns same port and no token.
	sock = r.waitFile(filepath.Join(state, "socket"), 2*time.Second)
	plain := r.sendSock(sock, map[string]any{
		"op": "app", "proto": 1, "dir": state, "page": page, "owner": false, "explicit_page": false,
	})
	if plain["ok"] != true || plain["addr"] != addr1 {
		t.Fatalf("plain app after exec: %v, want addr %q", plain, addr1)
	}
	if _, hasTok := plain["token"]; hasTok {
		t.Fatalf("plain app returned token after exec: %v", plain)
	}

	// Second daemon (HTTP off) stayed alive with same PID and never opened HTTP.
	time.Sleep(800 * time.Millisecond)
	if err := syscall.Kill(pid2, 0); err != nil {
		t.Fatalf("HTTP-off daemon pid %d exited instead of execing: %v; logs:\n%s", pid2, err, logs2.String())
	}
	if _, err := os.Stat(filepath.Join(stateNoHTTP, "http")); err == nil {
		t.Fatalf("HTTP-off daemon unexpectedly opened HTTP after exec")
	}
	logText := logs.String()
	if !strings.Contains(logText, "replaced") || !strings.Contains(logText, "exec") {
		t.Fatalf("daemon log missing replacement/exec message: %s", logText)
	}
}

// AC3: replacing the binary with a non-executable file exits cleanly without hanging or leaking lock/state files.
func TestAC3_NonExecutableReplacementExitsCleanly(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	state := filepath.Join(r.tmp, "state3")
	repo := filepath.Join(r.tmp, "repo3")
	page := r.makeAppPage(repo, "ac3-page")
	logs := newSyncBuf()
	cmd := r.startServeSync(state, logs, "--http", "--port", "0", "--page", page)
	sock := r.waitFile(filepath.Join(state, "socket"), 5*time.Second)
	r.waitFile(filepath.Join(state, "http"), 5*time.Second)
	if rep := r.sendSock(sock, map[string]any{
		"op": "register", "proto": 1, "dir": state, "worker": "w3", "cli": "fake", "pid": os.Getpid(),
	}); rep["ok"] != true {
		t.Fatalf("register failed: %v", rep)
	}

	// Replace with non-executable regular file.
	r.replaceBinary([]byte("not executable"), 0o644)

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }() // owner: test; ends when daemon exits
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("daemon did not exit after non-executable binary replacement; logs:\n%s", logs.String())
	}

	snapBytes, err := os.ReadFile(filepath.Join(state, "snapshot.json"))
	if err != nil {
		t.Fatalf("missing snapshot.json after clean exit: %v", err)
	}
	var snap map[string]any
	if err := json.Unmarshal(snapBytes, &snap); err != nil {
		t.Fatalf("invalid snapshot.json: %v", err)
	}
	for _, f := range []string{filepath.Join(state, "http"), sock} {
		if _, err := os.Stat(f); err == nil {
			t.Fatalf("stale %s remained after clean exit", f)
		}
	}
	if lockHeldByOther(filepath.Join(state, "lock")) {
		t.Fatal("daemon lock remained held after clean exit")
	}
}

// AC4: live.js reloads once when a reconnected SSE hello event reports a different build, without elevating privileges or storing tokens.
func TestAC4_BrowserReloadsOnBuildChangeWithoutElevation(t *testing.T) {
	t.Parallel()
	appDir := os.Getenv("F0850_APP_DIR")
	if appDir == "" {
		var err error
		appDir, err = filepath.Abs("../../../app")
		if err != nil {
			t.Fatal(err)
		}
	}
	script := fmt.Sprintf(`
"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const appDir = %q;
const live = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
if (/\b(localStorage|sessionStorage|cookie)\b/.test(live)) {
  console.error("FAIL: live.js references forbidden web storage or cookies");
  process.exit(1);
}
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
if (!escLine) {
  console.error("FAIL: missing single-line esc in index.html");
  process.exit(1);
}
const sources = [];
const timers = [];
let reloads = 0;
const els = Object.create(null);
function makeEl(id) {
  return {
    id: id || "",
    dataset: {},
    className: "",
    innerHTML: "",
    textContent: "",
    style: { setProperty() {}, removeProperty() {} },
    classList: { add() {}, remove() {}, toggle() {}, contains() { return false; } },
    setAttribute() {},
    getAttribute() { return ""; },
    removeAttribute() {},
    appendChild() {},
    removeChild() {},
    addEventListener() {},
    removeEventListener() {},
    querySelector() { return null; },
    querySelectorAll() { return []; },
    closest() { return null; },
    focus() {},
  };
}
function getEl(sel) {
  if (!els[sel]) els[sel] = makeEl(sel);
  return els[sel];
}
const doc = {
  title: "z-nile",
  activeElement: null,
  body: makeEl("body"),
  getElementById(id) { return getEl("#" + id); },
  querySelector(sel) { return getEl(sel); },
  querySelectorAll() { return []; },
  createElement() { return makeEl(""); },
  addEventListener() {},
};
function MockES(url) {
  this.url = url;
  this.readyState = 1;
  this.closed = false;
  this.close = () => { this.closed = true; };
  sources.push(this);
}
const box = {
  location: { protocol: "http:", hash: "#/god", reload() { reloads++; } },
  history: { replaceState() {} },
  console: { error() {}, log() {} },
  document: doc,
  st: { view: "god", route: {} },
  sim: {},
  renderView() {},
  renderRail() {},
  ensurePage() {},
  withFocus: fn => fn(),
  $: sel => getEl(sel),
  $$: () => [],
  updateLive() {},
  parseRoute() { return { view: "god", kind: null, id: null }; },
  applyRoute() {},
  liveText: () => ["ok", ""],
  fmtDur: () => "0s",
  ptTime: () => "",
  pl: (n, s) => n + " " + s,
  mono: s => s,
  ic: () => "",
  WSTATE: {},
  SURFACES: {},
  EventSource: MockES,
  setInterval() { return 0; },
  setTimeout(fn, ms) { timers.push({ fn, ms }); return timers.length; },
  addEventListener() {},
  fetch() { return Promise.resolve({ ok: true, status: 200, headers: { get() { return ""; } }, json() { return Promise.resolve({ seq: 1, workers: [], claims: [] }); }, text() { return Promise.resolve("{}"); } }); },
  Promise,
  Date,
  Math,
  JSON,
  Object,
  Array,
  String,
  Number,
  Boolean,
  RegExp,
  Set,
  Map,
  Error,
  encodeURIComponent,
  decodeURIComponent,
  isFinite,
  parseInt,
  parseFloat,
};
box.globalThis = box;
box.window = box;
box.self = box;
vm.createContext(box);
vm.runInContext("const esc = " + escLine[1] + ";\n" + live, box);

function assert(cond, msg) {
  if (!cond) { console.error("FAIL: " + msg); process.exit(1); }
}

assert(sources.length === 1, "expected initial EventSource");
const es1 = sources[0];
es1.onopen();
es1.onmessage({ data: JSON.stringify({ kind: "hello", seq: 1, build: "build-a" }) });
assert(reloads === 0, "initial hello must not reload");

// Malformed/legacy empty payload must not throw or reload (f0481 compatibility).
es1.onmessage({ data: "{}" });
assert(reloads === 0, "empty SSE payload must not reload");

// Simulate daemon close during restart.
es1.readyState = 2;
es1.onerror();
assert(es1.closed === true, "onerror readyState=2 must close old EventSource");
assert(timers.length >= 1, "onerror readyState=2 must schedule reconnect");

// Reconnect with same build must not reload.
timers[timers.length - 1].fn();
assert(sources.length === 2, "reconnect must open second EventSource");
const es2 = sources[1];
es2.onopen();
es2.onmessage({ data: JSON.stringify({ kind: "hello", seq: 2, build: "build-a" }) });
assert(reloads === 0, "same build on reconnect must not reload");

// Simulate second restart arriving on a new build -> reload once, no #t= elevation.
es2.readyState = 2;
es2.onerror();
timers[timers.length - 1].fn();
assert(sources.length === 3, "second reconnect must open third EventSource");
const es3 = sources[2];
es3.onopen();
es3.onmessage({ data: JSON.stringify({ kind: "hello", seq: 3, build: "build-b" }) });
assert(reloads === 1, "expected exactly 1 reload on build change, got " + reloads);
assert(!String(box.location.hash).includes("#t="), "read-only reload must not add #t= token");
console.log("OK");
`, appDir)
	cmd := exec.Command("node", "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node reload harness failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "OK") {
		t.Fatalf("unexpected node output: %s", out)
	}
}
