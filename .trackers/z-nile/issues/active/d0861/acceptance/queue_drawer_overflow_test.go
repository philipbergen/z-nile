// Sequestered acceptance tests for d0861: Godview queue drawer overflow.
package d0861accept

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func d0861Paths(t *testing.T) (repoRoot, appDir, harnessPath string) {
	t.Helper()
	repoRoot = os.Getenv("D0861_REPO_ROOT")
	appDir = os.Getenv("D0861_APP_DIR")
	harnessPath = os.Getenv("D0861_HARNESS_PATH")
	if repoRoot == "" || appDir == "" || harnessPath == "" {
		t.Fatalf("missing D0861_REPO_ROOT / D0861_APP_DIR / D0861_HARNESS_PATH")
	}
	return repoRoot, appDir, harnessPath
}

func runNode(t *testing.T, script string, args ...string) string {
	t.Helper()
	cmdArgs := append([]string{"-e", script}, args...)
	cmd := exec.Command("node", cmdArgs...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("node failed: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errBuf.String())
	}
	return out.String()
}

func TestAC1_QueueDrawerClosedByDefaultAndToggles(t *testing.T) {
	_, appDir, harnessPath := d0861Paths(t)
	script := `
const assert = require("node:assert/strict");
const [appDir, harnessPath] = process.argv.slice(1);
const H = require(harnessPath);
const NOW_S = 1798654500;
const claims = [];
for (let i = 1; i <= 15; i++) {
  claims.push({
    id: "R" + String(300 + i).padStart(4, "0"),
    kind: "active",
    state: "expired",
    releasable: true,
    worker: "",
    age_sec: 40000 + i * 100,
    why: "no live worker and carrier absent or older than 6h",
  });
}
const facts = {
  "/api/state": { seq: 1, now: NOW_S, paused: false, paused_units: [], workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: NOW_S - 5, commit: "abc", sig: "u1", withdrawn_cut: 0, dropped: 0, units: [
    { id: "c0010", kind: "ticket", title: "Sample UI ticket", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", design_stage: "ready", since: NOW_S - 100 },
  ] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S - 5, commit: "abc", live: true, themes: [{ name: "ui", project: "z-nile", purpose: "UI", counts: { backlog: 1 } }], projects: ["z-nile"], order: ["ui"] } },
  "/api/approvals": { state: "ok", facts: { version: 1, at: NOW_S - 5, themes: [], projects: ["z-nile"], questions: [] } },
  "/api/queue": { state: "ok", facts: { version: 1, at: NOW_S - 5, commit: "abc", next_picks: [{ rank: 1, unit: "R0301", ticket: "c0010", activity: "code", why: "ready" }], skipped: [{ unit: "R0062", category: "preparing", why: "preparing in backlog" }], claims } },
};
const fetcher = async (url) => {
  const key = String(url).split("?")[0];
  const body = Object.prototype.hasOwnProperty.call(facts, key) ? facts[key] : { state: "absent", facts: null };
  return { ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => body, text: async () => JSON.stringify(body) };
};
(async () => {
  const h = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/plan", live: true, fetch: fetcher });
  await h.flush();
  const slot = h.elOf('[data-slot="plan.run-controls"]');
  assert.ok(slot, "plan.run-controls slot must exist");
  assert.equal(!!slot.querySelector(".gv-queue-drawer"), false, "queue drawer must be closed by default even with 15 expired claims");
  assert.ok(slot.innerHTML.includes("15 stale claims"), "stale claim chip must stay visible while drawer is closed");
  const btn = () => h.elOf('[data-slot="plan.run-controls"] [data-gv-act="queue-toggle"]');
  assert.equal(btn().getAttribute("aria-expanded"), "false");
  assert.equal(btn().textContent.trim(), "Queue");

  h.click(btn());
  await h.flush();
  const drawer = h.elOf('[data-slot="plan.run-controls"] .gv-queue-drawer');
  assert.ok(drawer, "clicking Queue must open .gv-queue-drawer");
  assert.ok(drawer.innerHTML.includes("Next up"), "open drawer must show Next up");
  assert.ok(drawer.innerHTML.includes("Silent &amp; expired claims") || drawer.innerHTML.includes("Silent & expired claims"), "open drawer must show Silent & expired claims");
  assert.ok(drawer.innerHTML.includes("Skipped"), "open drawer must show Skipped");
  assert.equal(btn().getAttribute("aria-expanded"), "true");
  assert.equal(btn().textContent.trim(), "Hide queue");

  h.click(btn());
  await h.flush();
  assert.equal(!!h.doc.querySelector('[data-slot="plan.run-controls"] .gv-queue-drawer'), false, "clicking Hide queue must close .gv-queue-drawer");
  assert.equal(btn().getAttribute("aria-expanded"), "false");
})().catch((e) => { console.error(e && e.message ? e.message : String(e)); process.exit(1); });
`
	runNode(t, script, appDir, harnessPath)
}

func TestAC2_QueueDrawerBoundedCSSAndTokens(t *testing.T) {
	_, appDir, _ := d0861Paths(t)
	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const html = fs.readFileSync(path.join(process.argv[1], "index.html"), "utf8");
const m = html.match(/<style[^>]*>([\s\S]*?)<\/style>/i);
assert.ok(m, "index.html must contain a <style> block");
const css = m[1];
const qm = css.match(/\.gv-queue-drawer\s*\{([^}]*)\}/);
assert.ok(qm, "index.html must define a .gv-queue-drawer CSS rule");
const qRule = qm[1];
assert.match(qRule, /max-height\s*:\s*[^;]+/, ".gv-queue-drawer must set max-height");
assert.match(qRule, /overflow(?:-y)?\s*:\s*auto\b/, ".gv-queue-drawer must set overflow-y:auto or overflow:auto");
assert.ok(!/#[0-9a-f]{3,8}\b/i.test(qRule) && !/\brgba?\(/i.test(qRule) && !/\bhsla?\(/i.test(qRule), ".gv-queue-drawer must use CSS tokens, zero literal colors: " + qRule);
const rm = css.match(/\.gv-run-controls\s*\{([^}]*)\}/);
assert.ok(rm, "index.html must define a .gv-run-controls CSS rule");
assert.match(rm[1], /flex\s*:\s*none\b/, ".gv-run-controls must set flex:none");
`
	runNode(t, script, appDir)
}

func findHeadlessBrowser() string {
	for _, name := range []string{"google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	for _, p := range []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func TestAC3_HeadlessBrowserRiverVisibleWith15ExpiredClaims(t *testing.T) {
	repoRoot, appDir, _ := d0861Paths(t)
	chrome := findHeadlessBrowser()
	if chrome == "" {
		t.Fatalf("no Chrome/Chromium binary found on PATH for headless visual check")
	}
	nowS := int64(1798654500)
	claims := make([]map[string]any, 0, 15)
	for i := 1; i <= 15; i++ {
		claims = append(claims, map[string]any{
			"id":         fmt.Sprintf("R%04d", 300+i),
			"kind":       "active",
			"state":      "expired",
			"releasable": true,
			"worker":     "",
			"age_sec":    40000 + i*100,
			"why":        "no live worker and carrier absent or older than 6h",
		})
	}
	skipped := make([]map[string]any, 0, 5)
	for i := 1; i <= 5; i++ {
		skipped = append(skipped, map[string]any{
			"unit":     fmt.Sprintf("R%04d", 60+i),
			"category": "preparing",
			"why":      "is preparing in .trackers/z-nile/rafts: only a prepared raft is readied",
		})
	}
	apiJSON := map[string]any{
		"/api/state": map[string]any{"seq": 1, "now": nowS, "paused": false, "paused_units": []any{}, "workers": []any{}, "claims": []any{}},
		"/api/units": map[string]any{"state": "ok", "facts": map[string]any{
			"version": 1, "at": nowS - 5, "commit": "abc123", "sig": "u1", "withdrawn_cut": 0, "dropped": 0,
			"units": []map[string]any{
				{"id": "c0010", "kind": "ticket", "title": "Sample UI ticket", "project": "z-nile", "state": "backlog", "tributary": "ui", "themes": []string{"ui"}, "raft": "", "members": []string{}, "depends_on": []string{}, "risk": "normal", "design_stage": "ready", "since": nowS - 100},
				{"id": "c0011", "kind": "ticket", "title": "Sample pipeline ticket", "project": "z-nile", "state": "backlog", "tributary": "pipeline", "themes": []string{"pipeline"}, "raft": "", "members": []string{}, "depends_on": []string{}, "risk": "normal", "design_stage": "ready", "since": nowS - 90},
			},
		}},
		"/api/themes": map[string]any{"state": "ok", "facts": map[string]any{
			"version": 1, "at": nowS - 5, "commit": "abc123", "live": true,
			"themes": []map[string]any{
				{"name": "ui", "project": "z-nile", "purpose": "UI", "counts": map[string]int{"backlog": 1}},
				{"name": "pipeline", "project": "z-nile", "purpose": "Pipeline", "counts": map[string]int{"backlog": 1}},
			},
			"projects": []string{"z-nile"}, "order": []string{"ui", "pipeline"},
		}},
		"/api/approvals": map[string]any{"state": "ok", "facts": map[string]any{"version": 1, "at": nowS - 5, "themes": []any{}, "projects": []string{"z-nile"}, "questions": []any{}}},
		"/api/queue": map[string]any{"state": "ok", "facts": map[string]any{
			"version": 1, "at": nowS - 5, "commit": "abc123",
			"next_picks": []map[string]any{{"rank": 1, "unit": "R0301", "ticket": "c0010", "activity": "code", "why": "next ready layer"}},
			"skipped":    skipped,
			"claims":     claims,
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			http.ServeFile(w, r, filepath.Join(appDir, "index.html"))
		case "/live.js":
			w.Header().Set("Content-Type", "application/javascript")
			http.ServeFile(w, r, filepath.Join(appDir, "live.js"))
		case "/elk.bundled.js":
			w.Header().Set("Content-Type", "application/javascript")
			http.ServeFile(w, r, filepath.Join(appDir, "elk.bundled.js"))
		case "/favicon.ico":
			w.WriteHeader(http.StatusNoContent)
		case "/api/events":
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("event: hello\ndata: {\"build\":\"test\"}\n\n"))
		default:
			if payload, ok := apiJSON[r.URL.Path]; ok {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(payload)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"state":"absent","facts":null}`))
		}
	}))
	defer srv.Close()

	outDir := filepath.Join(repoRoot, ".cache", ".tmp", "d0861-visual")
	_ = os.MkdirAll(outDir, 0o755)
	closedPNG := filepath.Join(outDir, "closed.png")
	openPNG := filepath.Join(outDir, "open.png")
	profileDir := t.TempDir()

	// Drive headless Chrome via DevTools Protocol over Node built-in WebSocket (zero npm deps).
	cdpScript := `
const { spawn } = require("node:child_process");
const fs = require("node:fs");
const [chrome, url, profile, closedPng, openPng] = process.argv.slice(1);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
(async () => {
  const proc = spawn(chrome, [
    "--headless=new", "--disable-gpu", "--no-sandbox", "--disable-dev-shm-usage",
    "--user-data-dir=" + profile, "--remote-debugging-port=0", "--window-size=1440,900", "about:blank",
  ], { stdio: ["ignore", "ignore", "pipe"] });
  let wsUrl = "";
  proc.stderr.on("data", (buf) => {
    const m = String(buf).match(/DevTools listening on (ws:\/\/\S+)/);
    if (m) wsUrl = m[1];
  });
  for (let i = 0; i < 100 && !wsUrl; i++) await sleep(100);
  if (!wsUrl) throw new Error("Chrome DevTools URL did not appear");
  const port = new URL(wsUrl).port;
  const targets = await (await fetch("http://127.0.0.1:" + port + "/json/list")).json();
  const pageTarget = targets.find((x) => x.type === "page");
  const ws = new WebSocket(pageTarget.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  let seq = 0;
  const pending = new Map();
  const errors = [];
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data);
    if (msg.id && pending.has(msg.id)) {
      const { res, rej } = pending.get(msg.id);
      pending.delete(msg.id);
      if (msg.error) rej(new Error(JSON.stringify(msg.error)));
      else res(msg.result);
    } else if (msg.method === "Runtime.exceptionThrown") {
      errors.push("exception: " + (msg.params.exceptionDetails.text || "unknown"));
    } else if (msg.method === "Runtime.consoleAPICalled" && msg.params.type === "error") {
      errors.push("console.error: " + (msg.params.args || []).map((a) => a.value || a.description || "").join(" "));
    }
  };
  const send = (method, params = {}) => new Promise((res, rej) => {
    const id = ++seq;
    pending.set(id, { res, rej });
    ws.send(JSON.stringify({ id, method, params }));
  });
  const evalJSON = async (expression) => {
    const r = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
    if (r.exceptionDetails) throw new Error("eval failed: " + r.exceptionDetails.text);
    return r.result.value;
  };
  const shot = async (p) => {
    const r = await send("Page.captureScreenshot", { format: "png" });
    fs.writeFileSync(p, Buffer.from(r.data, "base64"));
  };
  try {
    await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
    await send("Runtime.enable");
    await send("Page.enable");
    await send("Page.navigate", { url });
    await sleep(1800);
    const sClosed = await evalJSON('(() => {' +
      'const r = document.querySelector(".gv-river");' +
      'const q = document.querySelector(".gv-queue-drawer");' +
      'const rr = r ? r.getBoundingClientRect() : null;' +
      'return { river: rr ? { top: rr.top, height: rr.height, bottom: rr.bottom } : null, drawerPresent: !!q };' +
      '})()');
    await shot(closedPng);
    await evalJSON('document.querySelector(\'[data-gv-act="queue-toggle"]\').click()');
    await sleep(500);
    const sOpen = await evalJSON('(() => {' +
      'const r = document.querySelector(".gv-river");' +
      'const q = document.querySelector(".gv-queue-drawer");' +
      'const rr = r ? r.getBoundingClientRect() : null;' +
      'const qr = q ? q.getBoundingClientRect() : null;' +
      'return {' +
      '  river: rr ? { top: rr.top, height: rr.height, bottom: rr.bottom } : null,' +
      '  drawer: qr ? { height: qr.height, scrollHeight: q.scrollHeight, clientHeight: q.clientHeight } : null,' +
      '};' +
      '})()');
    await shot(openPng);
    console.log(JSON.stringify({ errors, sClosed, sOpen }));
  } finally {
    ws.close();
    proc.kill("SIGTERM");
  }
})().catch((e) => { console.error(e); process.exit(1); });
`
	out := runNode(t, cdpScript, chrome, srv.URL+"/", profileDir, closedPNG, openPNG)
	var res struct {
		Errors  []string `json:"errors"`
		SClosed struct {
			River         *struct{ Top, Height, Bottom float64 } `json:"river"`
			DrawerPresent bool                                   `json:"drawerPresent"`
		} `json:"sClosed"`
		SOpen struct {
			River  *struct{ Top, Height, Bottom float64 }                `json:"river"`
			Drawer *struct{ Height, ScrollHeight, ClientHeight float64 } `json:"drawer"`
		} `json:"sOpen"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &res); err != nil {
		t.Fatalf("bad cdp json %q: %v", out, err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("console errors: %v", res.Errors)
	}
	if res.SClosed.DrawerPresent {
		t.Fatalf("closed state: .gv-queue-drawer should not be present on initial load")
	}
	if res.SClosed.River == nil || res.SClosed.River.Height < 360 || res.SClosed.River.Top >= 500 {
		t.Fatalf("closed state: .gv-river crushed or pushed off-screen: %+v", res.SClosed.River)
	}
	if res.SOpen.Drawer == nil || res.SOpen.Drawer.Height > 275 || res.SOpen.Drawer.ScrollHeight <= res.SOpen.Drawer.ClientHeight {
		t.Fatalf("open state: .gv-queue-drawer must be bounded (<=275px) and scrollable: %+v", res.SOpen.Drawer)
	}
	if res.SOpen.River == nil || res.SOpen.River.Height < 360 || res.SOpen.River.Top >= 500 {
		t.Fatalf("open state: .gv-river crushed when queue drawer open: %+v", res.SOpen.River)
	}
}

func TestAC4_RegressionsGreen(t *testing.T) {
	repoRoot, appDir, _ := d0861Paths(t)
	run := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), "ZN_APP_DIR="+appDir)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
		}
	}
	run("node", filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-surfaces.node.js"), appDir, repoRoot, "page")
	run("node", filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-live.node.js"), appDir)
	run("node", "--test", filepath.Join(repoRoot, "z-nile", "tests", "acceptance", "f0566", "godview-run-controls.test.mjs"))
}
