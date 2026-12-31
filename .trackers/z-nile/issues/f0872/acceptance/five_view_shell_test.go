package f0872

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("F0872_REPO_ROOT"); r != "" {
		return r
	}
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func appDir(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("F0872_APP_DIR"); d != "" {
		return d
	}
	return filepath.Join(repoRoot(t), "z-nile", "app")
}

func harnessPath(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("F0872_HARNESS_PATH"); p != "" {
		return p
	}
	return filepath.Join(repoRoot(t), "z-nile", "tests", "tooling", "app-page-harness.js")
}

func runNodeScript(t *testing.T, script string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-e", script)
	cmd.Dir = filepath.Join(repoRoot(t), "z-nile")
	cmd.Env = append(os.Environ(),
		"F0872_APP_DIR="+appDir(t),
		"F0872_HARNESS_PATH="+harnessPath(t),
		"F0872_REPO_ROOT="+repoRoot(t),
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("node script failed: %v\n%s", err, out.String())
	}
	return out.String()
}

func commonFactsJS() string {
	return `
const NOW_MS = Date.parse("2026-12-31T18:00:00Z");
const NOW_S = NOW_MS / 1000;
function makeFacts(apOverride) {
  return {
    "/api/state": { seq: 1, now: NOW_S, workers: [{ id: "w1", cli: "agy", state: "working" }], claims: [] },
    "/api/units": {
      state: "ok",
      facts: {
        version: 1, at: NOW_S - 5, commit: "abc1234", sig: "sig-f0872", withdrawn_cut: 0, dropped: 0,
        units: [
          { id: "f0871", kind: "ticket", title: "Instant engine", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal" },
          { id: "f0872", kind: "ticket", title: "Five view shell", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["f0871"], risk: "normal" },
          { id: "c0010", kind: "ticket", title: "Done item", project: "z-nile", state: "done", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy", since: NOW_S - 3600 },
        ],
      },
    },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: NOW_S - 5, live: true, approvalsScope: "", commit: "abc1234", dropped: 0,
        themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] }],
      },
    },
    "/api/approvals": apOverride !== undefined ? apOverride : {
      state: "ok",
      facts: {
        version: 2, at: NOW_S - 5, run: "r1", scope: "",
        questions: [
          { id: "f0871", title: "Instant engine", question: "Q1" },
          { id: "f0899", title: "Standalone question", question: "Q2" },
        ],
        themes: [{
          id: "ui", project: "z-nile", title: "UI", purpose: "UI",
          rafts: [{
            id: "f0871", title: "Instant engine", single: true, themes: ["ui"],
            tickets: [
              { id: "f0871", title: "Instant engine", hash: "h1", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} },
              { id: "f0872", title: "Five view shell", hash: "h2", why: "waiting", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} },
            ],
          }],
        }],
      },
    },
  };
}
`
}

func TestAC1_TopNavRoutesAndAlias(t *testing.T) {
	t.Parallel()
	runNodeScript(t, `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0872_HARNESS_PATH);
const dir = process.env.F0872_APP_DIR;
`+commonFactsJS()+`
(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_MS, facts: makeFacts() });
  await h.flush();
  assert.equal(h.registry.errors.length, 0, "load errors: " + h.registry.errors.join("; "));
  assert.equal(h.box.location.hash, "#/plan", "#/god normalizes to #/plan");

  const nav = h.elOf("#top nav.shell-nav");
  assert.ok(nav, "#top contains persistent <nav class=\"shell-nav\">");
  const expected = [
    ["plan", "#/plan", "Grand Plan"],
    ["inbox", "#/inbox", "Inbox"],
    ["outbox", "#/outbox", "Outbox"],
    ["stats", "#/stats", "Stats"],
    ["reports", "#/reports", "Progress Report"],
  ];
  for (const [view, href, label] of expected) {
    const link = nav.querySelector('a[href="' + href + '"][data-shell-view="' + view + '"]');
    assert.ok(link, "nav contains link for " + view + " (" + href + ")");
    assert.ok(link.textContent.includes(label), view + " link text includes " + label);
  }
  assert.ok(h.elOf("#top .live"), "live status indicator visible in #top");
  const refreshBtn = h.elOf('#top [data-gv-act="refresh-plan"]');
  assert.ok(refreshBtn, "manual Refresh button visible in #top");

  const beforeFetches = h.registry.fetches.length;
  for (const [view, href] of expected) {
    h.go(href);
    await h.flush();
    assert.equal(h.registry.errors.length, 0, "errors on " + href + ": " + h.registry.errors.join("; "));
    const activeLink = h.elOf('#top nav.shell-nav a[data-shell-view="' + view + '"]');
    assert.equal(activeLink.getAttribute("aria-current"), "page", view + " link has aria-current=page");
    assert.equal(activeLink.getAttribute("data-active"), "true", view + " link has data-active=true");
    assert.ok(h.elOf("#top .live"), "live status stays visible on " + view);
    assert.ok(h.elOf('#top [data-gv-act="refresh-plan"]'), "Refresh button stays visible on " + view);
    const filters = h.elOf("#gv-filters");
    if (filters) {
      assert.equal(filters.hidden, view !== "plan", "#gv-filters hidden state on " + view);
    }
  }
  assert.equal(h.registry.fetches.length, beforeFetches, "switching across all 5 views issues zero fetches");

  // Manual Refresh triggers a fetch
  h.click('#top [data-gv-act="refresh-plan"]');
  await h.flush();
  assert.ok(h.registry.fetches.length > beforeFetches, "manual Refresh button triggers network refresh");
})().catch(e => { console.error(e && e.stack || e); process.exit(1); });
`)
}

func TestAC2_KeyboardNavigationAndEditableGuard(t *testing.T) {
	t.Parallel()
	runNodeScript(t, `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0872_HARNESS_PATH);
const dir = process.env.F0872_APP_DIR;
`+commonFactsJS()+`
(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan#t=deadbeef01234567", live: true, now: NOW_MS, facts: makeFacts() });
  await h.flush();
  assert.equal(h.registry.errors.length, 0, "load errors: " + h.registry.errors.join("; "));

  const press = (key, target, mods) => {
    const ev = Object.assign({ key, ctrlKey: false, metaKey: false, altKey: false, preventDefault() {} }, mods || {});
    h.fire("keydown", target || h.doc.body, ev);
  };
  const activeView = () => h.elOf(".shell-views").getAttribute("data-active-view");

  // Digit shortcuts 1-5
  for (const [k, view] of [["2", "inbox"], ["3", "outbox"], ["4", "stats"], ["5", "reports"], ["1", "plan"]]) {
    press(k);
    assert.equal(activeView(), view, "key " + k + " switches to " + view);
    assert.equal(h.box.location.hash, "#/" + view, "key " + k + " updates hash to #/" + view);
  }

  // Two-key g chords (also verifying g i and g r do NOT open owner idea/rework modal!)
  for (const [k, view] of [["i", "inbox"], ["o", "outbox"], ["s", "stats"], ["r", "reports"], ["p", "plan"]]) {
    press("g");
    press(k);
    assert.equal(activeView(), view, "chord g " + k + " switches to " + view);
    assert.equal(h.elOf("#modal").hidden, true, "chord g " + k + " must not open owner modal");
  }

  // Modifier keys ignored
  press("2", h.doc.body, { ctrlKey: true });
  assert.equal(activeView(), "plan", "Ctrl+2 ignored");
  press("2", h.doc.body, { metaKey: true });
  assert.equal(activeView(), "plan", "Meta+2 ignored");
  press("2", h.doc.body, { altKey: true });
  assert.equal(activeView(), "plan", "Alt+2 ignored");

  // Focus inside input, textarea, select, and [contenteditable] ignores shortcuts
  for (const spec of [
    { tag: "input", ce: false },
    { tag: "textarea", ce: false },
    { tag: "select", ce: false },
    { tag: "div", ce: true },
  ]) {
    const el = h.doc.createElement(spec.tag);
    if (spec.ce) {
      el.setAttribute("contenteditable", "true");
      el.isContentEditable = true;
    }
    h.doc.body.appendChild(el);
    press("2", el);
    assert.equal(activeView(), "plan", "digit 2 ignored inside " + spec.tag + (spec.ce ? "[contenteditable]" : ""));
    press("g", el);
    press("i", el);
    assert.equal(activeView(), "plan", "chord g i ignored inside " + spec.tag + (spec.ce ? "[contenteditable]" : ""));
    el.remove();
  }
})().catch(e => { console.error(e && e.stack || e); process.exit(1); });
`)
}

func TestAC3_MountSlotsAndBadges(t *testing.T) {
	t.Parallel()
	runNodeScript(t, `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0872_HARNESS_PATH);
const dir = process.env.F0872_APP_DIR;
`+commonFactsJS()+`
(async () => {
  // 1. Loaded approvals with 3 deduped waiting items (f0871 in both approvals+questions, f0872, f0899)
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: makeFacts() });
  await h.flush();

  const inboxBadge = h.elOf('[data-shell-badge="inbox"]');
  assert.ok(inboxBadge, "inbox badge element exists");
  assert.equal(inboxBadge.hidden, false, "inbox badge visible when waiting count > 0");
  assert.equal(inboxBadge.textContent.trim(), "3", "inbox badge shows deduped count 3 (not 4)");

  const outboxBadge = h.elOf('[data-shell-badge="outbox"]');
  assert.ok(outboxBadge, "outbox badge slot exists");
  assert.equal(outboxBadge.hidden, true, "outbox badge is initially hidden");

  // All 4 non-plan mount slots exist simultaneously and render only title + placeholder
  for (const [slot, title] of [
    ["inbox", "Inbox"],
    ["outbox", "Outbox"],
    ["stats", "Stats"],
    ["reports", "Progress Report"],
  ]) {
    const el = h.elOf('[data-view-slot="' + slot + '"]');
    assert.ok(el, 'mount slot data-view-slot="' + slot + '" is mounted');
    assert.equal(el.hidden, true, slot + " slot is hidden while on #/plan");
    assert.ok(el.textContent.includes(title), slot + " slot includes view title " + title);
  }

  // Exact DOM identity of .gv-shell is preserved across switching away and back
  const planShellBefore = h.elOf(".gv-shell");
  assert.ok(planShellBefore, ".gv-shell is mounted");
  planShellBefore.setAttribute("data-f0872-sentinel", "kept");
  h.go("#/inbox");
  await h.flush();
  assert.equal(h.elOf('[data-view-slot="inbox"]').hidden, false, "inbox slot visible on #/inbox");
  assert.equal(h.elOf('[data-view-slot="plan"]').hidden, true, "plan slot hidden on #/inbox");
  h.go("#/reports");
  await h.flush();
  assert.equal(h.elOf('[data-view-slot="reports"]').hidden, false, "reports slot visible on #/reports");
  h.go("#/plan");
  await h.flush();
  const planShellAfter = h.elOf(".gv-shell");
  assert.strictEqual(planShellAfter, planShellBefore, ".gv-shell DOM node identity is preserved across view switches");
  assert.equal(planShellAfter.getAttribute("data-f0872-sentinel"), "kept", "sentinel attribute on .gv-shell survived switching");

  // 2. Zero waiting approvals -> inbox badge hidden
  const hZero = H.loadPage({
    dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS,
    facts: makeFacts({ state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], themes: [] } }),
  });
  await hZero.flush();
  assert.equal(hZero.elOf('[data-shell-badge="inbox"]').hidden, true, "inbox badge hidden when waiting count is 0");

  // 3. Unloaded / absent approvals -> inbox badge hidden
  const hAbsent = H.loadPage({
    dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS,
    facts: makeFacts({ state: "absent", why: "not loaded", facts: null }),
  });
  await hAbsent.flush();
  assert.equal(hAbsent.elOf('[data-shell-badge="inbox"]').hidden, true, "inbox badge hidden when approvals are unloaded");
})().catch(e => { console.error(e && e.stack || e); process.exit(1); });
`)
}

func findChromeBinary(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("F0872_CHROME_BIN"); p != "" {
		return p
	}
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Fatalf("headless Chromium/Chrome binary not found; set F0872_CHROME_BIN or install Chrome")
	return ""
}

func TestAC4_HeadlessChromiumZeroRefetchAndSub100msSwitch(t *testing.T) {
	t.Parallel()
	chrome := findChromeBinary(t)
	app := appDir(t)

	type benchResult struct {
		OK            bool               `json:"ok"`
		Error         string             `json:"error"`
		DOMPreserved  bool               `json:"domPreserved"`
		TimingsMs     map[string]float64 `json:"timingsMs"`
		MaxMs         float64            `json:"maxMs"`
		InboxBadge    string             `json:"inboxBadge"`
		OutboxHidden  bool               `json:"outboxHidden"`
		SwitchFetches []string           `json:"switchFetches"`
	}

	var (
		mu              sync.Mutex
		counting        bool
		postInitFetches []string
		gotReport       = make(chan benchResult, 1)
	)

	nowS := float64(time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC).Unix())
	fixtures := map[string]string{
		"/api/state":     fmt.Sprintf(`{"seq":1,"now":%.0f,"workers":[{"id":"w1","cli":"agy","state":"working"}],"claims":[]}`, nowS),
		"/api/units":     fmt.Sprintf(`{"state":"ok","facts":{"version":1,"at":%.0f,"commit":"abc1234","sig":"sig-ch","withdrawn_cut":0,"dropped":0,"units":[{"id":"f0871","kind":"ticket","title":"Instant engine","project":"z-nile","state":"active","tributary":"ui","themes":["ui"],"raft":"","members":[],"depends_on":[],"risk":"normal"},{"id":"f0872","kind":"ticket","title":"Five view shell","project":"z-nile","state":"backlog","tributary":"ui","themes":["ui"],"raft":"","members":[],"depends_on":["f0871"],"risk":"normal"}]}}`, nowS),
		"/api/themes":    fmt.Sprintf(`{"state":"ok","facts":{"version":1,"at":%.0f,"live":true,"approvalsScope":"","commit":"abc1234","dropped":0,"themes":[{"id":"ui","project":"z-nile","title":"UI","purpose":"UI","counts":{},"workers":[],"units":[]}]}}`, nowS),
		"/api/approvals": fmt.Sprintf(`{"state":"ok","facts":{"version":2,"at":%.0f,"run":"r1","scope":"","questions":[{"id":"f0871","title":"Instant engine","question":"Q1"}],"themes":[{"id":"ui","project":"z-nile","title":"UI","purpose":"UI","rafts":[{"id":"f0871","title":"Instant engine","single":true,"themes":["ui"],"tickets":[{"id":"f0871","title":"Instant engine","hash":"h1","why":"waiting","place":"origin/main","idea":{"problem":"P","solution":"S"},"design":[],"extra":[],"guesses":[],"reviews":[],"links":{}},{"id":"f0872","title":"Five view shell","hash":"h2","why":"waiting","place":"origin/main","idea":{"problem":"P","solution":"S"},"design":[],"extra":[],"guesses":[],"reviews":[],"links":{}}]}]}]}}`, nowS),
	}

	driverHTML := `<!doctype html>
<html><body>
<iframe id="app" src="/index.html#/plan" style="width:1280px;height:800px;border:0"></iframe>
<script>
"use strict";
function nextFrame(win) {
  return new Promise(resolve => win.requestAnimationFrame(() => resolve(win.performance.now())));
}
function sleep(ms) { return new Promise(r => setTimeout(r, ms)); }
async function run() {
  const frame = document.getElementById("app");
  if (!frame.contentDocument || frame.contentDocument.readyState !== "complete" || frame.contentWindow.location.href === "about:blank") {
    await new Promise(resolve => frame.addEventListener("load", resolve, { once: true }));
  }
  const win = frame.contentWindow;
  const doc = frame.contentDocument;
  // Wait for initial live Grand Plan mount
  for (let i = 0; i < 100; i++) {
    if (doc.querySelector(".gv-shell") && doc.querySelector("nav.shell-nav") && doc.querySelector(".shell-views")) break;
    await sleep(25);
  }
  const planBefore = doc.querySelector(".gv-shell");
  if (!planBefore || !doc.querySelector("nav.shell-nav") || !doc.querySelector(".shell-views")) {
    throw new Error("shell did not mount (.gv-shell, nav.shell-nav, or .shell-views missing)");
  }
  await fetch("/__reset_counts", { method: "POST" });

  const timingsMs = {};
  let maxMs = 0;
  async function measureClick(view) {
    const link = doc.querySelector('nav.shell-nav a[data-shell-view="' + view + '"]');
    if (!link) throw new Error("missing nav link for " + view);
    const t0 = win.performance.now();
    link.click();
    const t1 = await nextFrame(win);
    const dt = t1 - t0;
    timingsMs["click:" + view] = dt;
    if (dt > maxMs) maxMs = dt;
    const panel = doc.querySelector('[data-view-slot="' + view + '"]');
    if (!panel || panel.hidden) throw new Error("click " + view + " did not show panel");
    if (win.location.hash !== "#/" + view) throw new Error("click " + view + " hash=" + win.location.hash);
  }
  async function measureKey(label, keys, wantView) {
    const t0 = win.performance.now();
    for (const k of keys) {
      doc.body.dispatchEvent(new win.KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }));
    }
    const t1 = await nextFrame(win);
    const dt = t1 - t0;
    timingsMs[label] = dt;
    if (dt > maxMs) maxMs = dt;
    const panel = doc.querySelector('[data-view-slot="' + wantView + '"]');
    if (!panel || panel.hidden) throw new Error("key " + label + " did not show " + wantView);
    if (win.location.hash !== "#/" + wantView) throw new Error("key " + label + " hash=" + win.location.hash);
  }

  for (const v of ["inbox", "outbox", "stats", "reports", "plan"]) await measureClick(v);
  await measureKey("key:2", ["2"], "inbox");
  await measureKey("key:3", ["3"], "outbox");
  await measureKey("key:4", ["4"], "stats");
  await measureKey("key:5", ["5"], "reports");
  await measureKey("key:1", ["1"], "plan");
  await measureKey("chord:gi", ["g", "i"], "inbox");
  await measureKey("chord:go", ["g", "o"], "outbox");
  await measureKey("chord:gs", ["g", "s"], "stats");
  await measureKey("chord:gr", ["g", "r"], "reports");
  await measureKey("chord:gp", ["g", "p"], "plan");

  const planAfter = doc.querySelector(".gv-shell");
  const inboxBadgeEl = doc.querySelector('[data-shell-badge="inbox"]');
  const outboxBadgeEl = doc.querySelector('[data-shell-badge="outbox"]');
  await fetch("/__report", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      ok: true,
      domPreserved: planBefore === planAfter,
      timingsMs,
      maxMs,
      inboxBadge: inboxBadgeEl ? inboxBadgeEl.textContent.trim() : "",
      outboxHidden: outboxBadgeEl ? !!outboxBadgeEl.hidden : false,
    }),
  });
}
run().catch(e => {
  fetch("/__report", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ok: false, error: String(e && e.stack || e) }),
  });
});
</script>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/__test_driver.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, driverHTML)
		case "/__reset_counts":
			mu.Lock()
			counting = true
			postInitFetches = nil
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		case "/__report":
			body, _ := io.ReadAll(r.Body)
			var res benchResult
			_ = json.Unmarshal(body, &res)
			mu.Lock()
			res.SwitchFetches = append([]string(nil), postInitFetches...)
			mu.Unlock()
			select {
			case gotReport <- res:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/events":
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			<-r.Context().Done()
		case "/", "/index.html", "/live.js", "/elk.bundled.js":
			name := strings.TrimPrefix(r.URL.Path, "/")
			if name == "" {
				name = "index.html"
			}
			if name == "index.html" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
			} else {
				w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			}
			b, err := os.ReadFile(filepath.Join(app, name))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(b)
		default:
			if payload, ok := fixtures[r.URL.Path]; ok {
				mu.Lock()
				if counting {
					postInitFetches = append(postInitFetches, r.Method+" "+r.URL.Path)
				}
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, payload)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				mu.Lock()
				if counting {
					postInitFetches = append(postInitFetches, r.Method+" "+r.URL.Path)
				}
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"state":"ok","facts":{}}`)
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	profileDir := filepath.Join(t.TempDir(), "chrome-profile")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome,
		"--headless=new",
		"--no-sandbox",
		"--disable-gpu",
		"--disable-software-rasterizer",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-crash-reporter",
		"--user-data-dir="+profileDir,
		srv.URL+"/__test_driver.html",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start headless Chrome: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	var res benchResult
	select {
	case res = <-gotReport:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for headless Chromium report; stderr:\n%s", stderr.String())
	}
	if !res.OK {
		t.Fatalf("headless Chromium driver failed: %s", res.Error)
	}
	if !res.DOMPreserved {
		t.Fatalf("Grand Plan .gv-shell DOM node was replaced during view switching")
	}
	if len(res.SwitchFetches) != 0 {
		t.Fatalf("switching between already-loaded views issued network requests: %v", res.SwitchFetches)
	}
	if res.MaxMs >= 100.0 {
		t.Fatalf("view switch exceeded 100 ms budget (max=%.2f ms, timings=%v)", res.MaxMs, res.TimingsMs)
	}
	if res.InboxBadge != "2" {
		t.Fatalf("inbox badge = %q, want %q", res.InboxBadge, "2")
	}
	if !res.OutboxHidden {
		t.Fatalf("outbox badge must be initially hidden")
	}
}

func TestAC5_GoldETokensAndExistingAppSuites(t *testing.T) {
	t.Parallel()
	// Verify live.js has zero web storage/cookie and index.html reuses existing CSS tokens without literals/purple/opacity
	app := appDir(t)
	liveRaw, err := os.ReadFile(filepath.Join(app, "live.js"))
	if err != nil {
		t.Fatalf("read live.js: %v", err)
	}
	if regexp.MustCompile(`\b(localStorage|sessionStorage|cookie)\b`).Match(liveRaw) {
		t.Fatalf("live.js must not access localStorage, sessionStorage, or cookie")
	}

	idxRaw, err := os.ReadFile(filepath.Join(app, "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	idx := string(idxRaw)
	if !strings.Contains(idx, ".shell-nav") {
		t.Fatalf("index.html must define .shell-nav CSS rules")
	}
	shellRuleRe := regexp.MustCompile(`\.shell-[^{]+\{[^}]*\}`)
	colorLitRe := regexp.MustCompile(`(?i)(#[0-9a-f]{3,8}\b|\b(?:rgba?|hsla?)\(|\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b|\bopacity\s*:|\bfilter\s*:)`)
	for _, rule := range shellRuleRe.FindAllString(idx, -1) {
		if colorLitRe.MatchString(rule) {
			t.Fatalf("shell CSS rule must reuse existing CSS custom properties without literals/purple/opacity: %s", rule)
		}
	}
}
