package f0843accept

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func f0843Env(t *testing.T) (appDir, harnessPath, repoRoot string) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("F0843_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	appDir = strings.TrimSpace(os.Getenv("F0843_APP_DIR"))
	if appDir == "" {
		appDir = filepath.Join(repoRoot, "z-nile", "app")
	}
	harnessPath = strings.TrimSpace(os.Getenv("F0843_HARNESS_PATH"))
	if harnessPath == "" {
		harnessPath = filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js")
	}
	return appDir, harnessPath, repoRoot
}

func runNodeScript(t *testing.T, script string, env []string) string {
	t.Helper()
	tmp := t.TempDir()
	scriptPath := filepath.Join(tmp, "probe.cjs")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write probe script: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", scriptPath)
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("node probe timed out:\n%s", out.String())
	}
	if err != nil {
		t.Fatalf("node probe failed (%v):\n%s", err, out.String())
	}
	return out.String()
}

func runOverlayGoTest(t *testing.T, repoRoot, pkgRel, virtualFile, testName, src string) {
	t.Helper()
	goDir := filepath.Join(repoRoot, "z-nile", "go")
	tmp := t.TempDir()
	injected := filepath.Join(tmp, filepath.Base(virtualFile))
	if err := os.WriteFile(injected, []byte(src), 0o600); err != nil {
		t.Fatalf("write injected test: %v", err)
	}
	virtual := filepath.Join(goDir, filepath.FromSlash(virtualFile))
	overlayBytes, err := json.Marshal(map[string]map[string]string{
		"Replace": {virtual: injected},
	})
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayPath, overlayBytes, 0o600); err != nil {
		t.Fatalf("write overlay: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-v", "-overlay", overlayPath, "-run", "^"+testName+"$", pkgRel)
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("overlay go test timed out:\n%s", out.String())
	}
	if err != nil || !strings.Contains(out.String(), "--- PASS: "+testName) {
		t.Fatalf("overlay go test %s failed (%v):\n%s", testName, err, out.String())
	}
}

func TestAC1_ExplainerRouteServesWithStrictCSPAndGuards(t *testing.T) {
	t.Parallel()
	_, _, repoRoot := f0843Env(t)
	src := `package web_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"znile/internal/web"
)

type expStubIndex struct {
	html map[string]string
}

func (s expStubIndex) UnitsJSON(context.Context) ([]byte, string, bool)     { return nil, "", false }
func (s expStubIndex) ThemesJSON(context.Context) ([]byte, string, bool)    { return nil, "", false }
func (s expStubIndex) ApprovalsJSON(context.Context) ([]byte, string, bool) { return nil, "", false }
func (s expStubIndex) ItemJSON(context.Context, string) ([]byte, string, bool) {
	return nil, "", false
}
func (s expStubIndex) ExplainerHTML(_ context.Context, id string) ([]byte, string, bool) {
	body, ok := s.html[id]
	if !ok {
		return nil, "", false
	}
	return []byte(body), ` + "`" + `W/"exp-` + "`" + ` + id + ` + "`" + `"` + "`" + `, true
}
func (s expStubIndex) BusClaims(context.Context) []web.BusClaim   { return nil }
func (s expStubIndex) BusWorkers(context.Context) []web.BusWorker { return nil }

func TestF0843AC1_ExplainerRoute(t *testing.T) {
	t.Parallel()
	if !slices.Contains(web.Routes, "/explainer/") {
		t.Fatalf("web.Routes = %v, missing /explainer/", web.Routes)
	}
	h := &web.Handler{
		Index: expStubIndex{html: map[string]string{
			"f0010": "<!doctype html><html><body><h1>f0010 explainer</h1></body></html>",
		}},
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	h.Addr = strings.TrimPrefix(srv.URL, "http://")

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/explainer/f0010", nil)
	req.Host = h.Addr
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /explainer/f0010 = %d, want 200 (%s)", resp.StatusCode, string(body))
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "script-src") {
		t.Errorf("CSP = %q, want strict default-src 'none' with no script-src", csp)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Errorf("missing X-Frame-Options DENY header")
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("missing Referrer-Policy no-referrer header")
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("missing Cache-Control no-store header")
	}
	if !strings.Contains(string(body), "f0010 explainer") {
		t.Errorf("body = %q, missing explainer content", string(body))
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	req304, _ := http.NewRequest(http.MethodGet, srv.URL+"/explainer/f0010", nil)
	req304.Host = h.Addr
	req304.Header.Set("If-None-Match", etag)
	resp304, err := http.DefaultClient.Do(req304)
	if err != nil {
		t.Fatal(err)
	}
	resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Errorf("If-None-Match status = %d, want 304", resp304.StatusCode)
	}

	for _, bad := range []string{"/explainer/", "/explainer/f9999", "/explainer/R0001", "/explainer/../secret", "/explainer/f0010/extra", "/explainer/bad"} {
		rBad, _ := http.NewRequest(http.MethodGet, srv.URL+bad, nil)
		rBad.Host = h.Addr
		out, err := http.DefaultClient.Do(rBad)
		if err != nil {
			t.Fatal(err)
		}
		out.Body.Close()
		if out.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", bad, out.StatusCode)
		}
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rMeth := httptest.NewRequest(m, "/explainer/f0010", strings.NewReader("{}"))
		rMeth.Host = h.Addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, rMeth)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /explainer/f0010 = %d, want 405", m, rec.Code)
		}
	}
	rHost, _ := http.NewRequest(http.MethodGet, srv.URL+"/explainer/f0010", nil)
	rHost.Host = "evil.example:80"
	outH, err := http.DefaultClient.Do(rHost)
	if err != nil {
		t.Fatal(err)
	}
	outH.Body.Close()
	if outH.StatusCode != http.StatusForbidden {
		t.Errorf("wrong Host = %d, want 403", outH.StatusCode)
	}
	rOrig, _ := http.NewRequest(http.MethodGet, srv.URL+"/explainer/f0010", nil)
	rOrig.Host = h.Addr
	rOrig.Header.Set("Origin", "http://evil.example")
	outO, err := http.DefaultClient.Do(rOrig)
	if err != nil {
		t.Fatal(err)
	}
	outO.Body.Close()
	if outO.StatusCode != http.StatusForbidden {
		t.Errorf("wrong Origin = %d, want 403", outO.StatusCode)
	}
}
`
	runOverlayGoTest(t, repoRoot, "./internal/web", "internal/web/f0843_ac1_test.go", "TestF0843AC1_ExplainerRoute", src)
}

func TestAC2_HasExplainerExposedAndLinkedOnlyWhenPresent(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, repoRoot := f0843Env(t)
	src := `package trackerindex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/statebus"
)

func TestF0843AC2_IndexHasExplainer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	write := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")
	write(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: UI raft\nslug: ui-raft\nissues: [f0011, f0012]\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# R0010\n")
	write(".trackers/z-nile/issues/f0011/f0011.md", "---\nid: f0011\ntype: feature\ntitle: With explainer\nslug: with-explainer\nraft: R0010\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# f0011\n\n## Problem\nP\n")
	write(".trackers/z-nile/issues/f0011/explainer.html", "<!doctype html><html><body>f0011-exp</body></html>")
	write(".trackers/z-nile/issues/f0012/f0012.md", "---\nid: f0012\ntype: feature\ntitle: Without explainer\nslug: without-explainer\nraft: R0010\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# f0012\n\n## Problem\nP\n")
	write(".trackers/z-nile/issues/done/c0013/c0013.md", "---\nid: c0013\ntype: chore\ntitle: Done with explainer\nslug: done-with-explainer\ntributary: ui\ndesign: ready\ncreated: 2026-12-19\nstatus: done\n---\n\n# c0013\n\n## Problem\nDone\n")
	write(".trackers/z-nile/issues/done/c0013/explainer.html", "<!doctype html><html><body>c0013-done-exp</body></html>")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed explainer fixture")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	idx := New(Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}, Env: env})
	ub, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned false")
	}
	var uEnv struct {
		Facts struct {
			Units []struct {
				ID           string ` + "`" + `json:"id"` + "`" + `
				HasExplainer bool   ` + "`" + `json:"has_explainer"` + "`" + `
			} ` + "`" + `json:"units"` + "`" + `
		} ` + "`" + `json:"facts"` + "`" + `
	}
	if err := json.Unmarshal(ub, &uEnv); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, u := range uEnv.Facts.Units {
		got[u.ID] = u.HasExplainer
	}
	if !got["f0011"] || !got["c0013"] || got["f0012"] || got["R0010"] {
		t.Fatalf("UnitsJSON has_explainer = %v, want f0011=true, c0013=true, f0012=false, R0010=false", got)
	}
	ep, ok := any(idx).(interface {
		ExplainerHTML(context.Context, string) ([]byte, string, bool)
	})
	if !ok {
		t.Fatal("trackerindex.Index does not implement ExplainerHTML(context.Context, string) ([]byte, string, bool)")
	}
	b11, _, ok11 := ep.ExplainerHTML(ctx, "f0011")
	if !ok11 || !strings.Contains(string(b11), "f0011-exp") {
		t.Fatalf("ExplainerHTML(f0011) = ok=%v body=%q", ok11, string(b11))
	}
	b13, _, ok13 := ep.ExplainerHTML(ctx, "c0013")
	if !ok13 || !strings.Contains(string(b13), "c0013-done-exp") {
		t.Fatalf("ExplainerHTML(c0013) = ok=%v body=%q", ok13, string(b13))
	}
	if _, _, ok12 := ep.ExplainerHTML(ctx, "f0012"); ok12 {
		t.Fatalf("ExplainerHTML(f0012) unexpectedly returned true")
	}
	if _, _, okR := ep.ExplainerHTML(ctx, "R0010"); okR {
		t.Fatalf("ExplainerHTML(R0010) unexpectedly returned true for raft")
	}
	rb, _, okR := idx.ItemJSON(ctx, "R0010")
	if !okR {
		t.Fatal("ItemJSON(R0010) failed")
	}
	var rEnv struct {
		Item struct {
			MemberItems []struct {
				ID           string ` + "`" + `json:"id"` + "`" + `
				HasExplainer bool   ` + "`" + `json:"has_explainer"` + "`" + `
			} ` + "`" + `json:"member_items"` + "`" + `
		} ` + "`" + `json:"item"` + "`" + `
	}
	if err := json.Unmarshal(rb, &rEnv); err != nil {
		t.Fatal(err)
	}
	mg := map[string]bool{}
	for _, m := range rEnv.Item.MemberItems {
		mg[m.ID] = m.HasExplainer
	}
	if !mg["f0011"] || mg["f0012"] {
		t.Fatalf("R0010 member_items has_explainer = %v, want f0011=true, f0012=false", mg)
	}
}
`
	runOverlayGoTest(t, repoRoot, "./internal/trackerindex", "internal/trackerindex/f0843_ac2_test.go", "TestF0843AC2_IndexHasExplainer", src)

	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0843_HARNESS_PATH);
const dir = process.env.F0843_APP_DIR;
const NOW_S = Math.floor(Date.parse("2026-12-28T12:00:00Z") / 1000);
const u = (id, over) => Object.assign({
  id, kind: id[0] === "R" ? "raft" : "ticket", title: "Title " + id, project: "z-nile",
  state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal",
}, over);
const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: NOW_S, commit: "abc", sig: "ac2", dropped: 0, withdrawn_cut: 0, units: [
    u("R0010", { kind: "raft", members: ["f0011", "f0012"] }),
    u("f0011", { raft: "R0010", has_explainer: true }),
    u("f0012", { raft: "R0010" }),
    u("f0014", { state: "backlog" }),
  ]}},
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", units: [] }] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "r", scope: "", projects: ["z-nile"], themes: [], questions: [] } },
  "/api/item/f0011": { state: "ok", item: { id: "f0011", kind: "ticket", title: "With exp", project: "z-nile", state: "active", tributary: "ui", has_explainer: true, members: [], depends_on: [], design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} } },
  "/api/item/f0012": { state: "ok", item: { id: "f0012", kind: "ticket", title: "No exp", project: "z-nile", state: "active", tributary: "ui", members: [], depends_on: [], design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} } },
  "/api/item/f0014": { state: "ok", item: { id: "f0014", kind: "ticket", title: "Loose no exp", project: "z-nile", state: "backlog", tributary: "ui", members: [], depends_on: [], design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} } },
  "/api/item/R0010": { state: "ok", item: { id: "R0010", kind: "raft", title: "UI raft", project: "z-nile", state: "active", tributary: "ui", members: ["f0011", "f0012"], depends_on: [], design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {}, member_items: [
    { id: "f0011", title: "With exp", state: "active", has_explainer: true, design: [], extra: [] },
    { id: "f0012", title: "No exp", state: "active", design: [], extra: [] },
  ]}},
};
(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/ticket/f0011", live: true, now: NOW_S * 1000, facts });
  await h.flush();
  const sp11 = h.elOf(".gv-sidepane").innerHTML;
  assert.ok(sp11.includes('href="/explainer/f0011"'), "f0011 sidepane must link to /explainer/f0011");

  const card14 = h.elOf('[data-node-id="f0014"]');
  assert.ok(card14 && card14.innerHTML.includes("f0014"), "loose card f0014 must render on board");
  assert.ok(!/missing explainer|no explainer/i.test(card14.innerHTML), "ticket card must not indicate missing explainer");

  const h12 = H.loadPage({ dir, protocol: "http:", hash: "#/ticket/f0012", live: true, now: NOW_S * 1000, facts });
  await h12.flush();
  const act12 = h12.elOf(".gv-sp-actions").innerHTML;
  assert.ok(!act12.includes("/explainer/f0012"), "f0012 without explainer must not render explainer link");
  assert.ok(!/missing explainer|no explainer/i.test(act12), "f0012 actions bar must not indicate missing explainer");

  const hR = H.loadPage({ dir, protocol: "http:", hash: "#/raft/R0010", live: true, now: NOW_S * 1000, facts });
  await hR.flush();
  const spR = hR.elOf(".gv-sidepane").innerHTML;
  assert.ok(spR.includes('href="/explainer/f0011"'), "raft member f0011 must link to /explainer/f0011");
  assert.ok(!spR.includes('href="/explainer/f0012"'), "raft member f0012 must not link to /explainer/f0012");
})();
`
	runNodeScript(t, script, []string{
		"F0843_APP_DIR=" + appDir,
		"F0843_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC3_ItemJSONReturnsAllUnclippedDocSections(t *testing.T) {
	t.Parallel()
	_, _, repoRoot := f0843Env(t)
	src := `package trackerindex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/statebus"
)

func TestF0843AC3_UnclippedDocSections(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	write := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	longProb := strings.Repeat("P", 70000) + "ENDPROB"
	longSpec := strings.Repeat("x", 70000)
	doc := "---\nid: f0020\ntype: feature\ntitle: Full doc\nslug: full-doc\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# f0020\n\n" +
		"## Problem\n" + longProb + "\n\n" +
		"## Solution\nSolution body.\n\n" +
		"## Steelman\nSimpler: direct sections.\n\n" +
		"## Design\n### Core\nCore text.\n\n" +
		"## Unknowns & experiments\n- E1 (run): ok.\n\n" +
		"## Regression guard\nOverrides: none\n\n" +
		"## Implementation steps\n1. Build it.\n\n" +
		"## Custom notes\n" + "~~~md\n## Not a heading\n~~~\n\nTail custom text.\n\n" +
		"## Verification log\nVerified ok.\n"
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")
	write(".trackers/z-nile/issues/f0020/f0020.md", doc)
	write(".trackers/z-nile/issues/f0020/acceptance/big.spec.luau", longSpec)

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed full doc")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	idx := New(Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}, Env: env})
	body, _, ok := idx.ItemJSON(ctx, "f0020")
	if !ok {
		t.Fatal("ItemJSON(f0020) returned ok=false")
	}
	var envOut struct {
		Item struct {
			Problem     string ` + "`" + `json:"problem"` + "`" + `
			DocSections []struct {
				Heading string ` + "`" + `json:"heading"` + "`" + `
				Text    string ` + "`" + `json:"text"` + "`" + `
			} ` + "`" + `json:"doc_sections"` + "`" + `
			Specs []struct {
				Text string ` + "`" + `json:"text"` + "`" + `
				Size int    ` + "`" + `json:"size"` + "`" + `
			} ` + "`" + `json:"specs"` + "`" + `
		} ` + "`" + `json:"item"` + "`" + `
	}
	if err := json.Unmarshal(body, &envOut); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(envOut.Item.Problem, "ENDPROB") || strings.HasSuffix(envOut.Item.Problem, "...") {
		t.Fatalf("problem was truncated: len=%d suffix=%q", len(envOut.Item.Problem), envOut.Item.Problem[max(0, len(envOut.Item.Problem)-20):])
	}
	heads := make([]string, 0, len(envOut.Item.DocSections))
	byHead := map[string]string{}
	for _, s := range envOut.Item.DocSections {
		heads = append(heads, s.Heading)
		byHead[s.Heading] = s.Text
	}
	for _, want := range []string{"Problem", "Solution", "Steelman", "Design", "Unknowns & experiments", "Regression guard", "Implementation steps", "Custom notes", "Verification log"} {
		if _, ok := byHead[want]; !ok {
			t.Errorf("doc_sections missing %q; got %v", want, heads)
		}
	}
	if _, bad := byHead["Not a heading"]; bad {
		t.Errorf("fenced heading leaked into doc_sections: %v", heads)
	}
	if !strings.Contains(byHead["Custom notes"], "Tail custom text.") {
		t.Errorf("Custom notes truncated at fence: %q", byHead["Custom notes"])
	}
	if len(envOut.Item.Specs) != 1 || len(envOut.Item.Specs[0].Text) > 65536+3 || !strings.HasSuffix(envOut.Item.Specs[0].Text, "...") {
		t.Fatalf("specs[0] must remain capped at 64 KiB with ... per f0712")
	}
}
`
	runOverlayGoTest(t, repoRoot, "./internal/trackerindex", "internal/trackerindex/f0843_ac3_test.go", "TestF0843AC3_UnclippedDocSections", src)
}

func TestAC4_SidepaneRendersCompleteTicketWithoutTruncationCSS(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0843Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const H = require(process.env.F0843_HARNESS_PATH);
const dir = process.env.F0843_APP_DIR;
const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const css = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
assert.match(css, /\.gv-sidepane\b[^{]*\{[^}]*overflow-x\s*:\s*hidden/, ".gv-sidepane keeps overflow-x:hidden");
assert.match(css, /\.gv-sidepane\b[^{]*\{[^}]*overflow-y\s*:\s*auto/, ".gv-sidepane keeps overflow-y:auto");
assert.match(css, /\.gv-sidepane\s+\.gv-code\s*\{[^}]*max-height\s*:\s*none/, ".gv-sidepane .gv-code removes max-height cap");
for (const m of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
  if (/\.gv-sp-/.test(m[1])) {
    assert.ok(!/text-overflow\s*:\s*ellipsis|line-clamp|max-height\s*:\s*\d/.test(m[2]), "sidepane CSS clips content: " + m[1].trim());
  }
}

const NOW_S = Math.floor(Date.parse("2026-12-28T12:00:00Z") / 1000);
const FULL_HASH = "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90";
const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: NOW_S, commit: "abc", sig: "ac4", dropped: 0, withdrawn_cut: 0, units: [
    { id: "f0030", kind: "ticket", title: "Full render", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", problem: "SHORT...", clipped: true },
  ]}},
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", units: [] }] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "r", scope: "", projects: ["z-nile"], themes: [], questions: [] } },
  "/api/item/f0030": { state: "ok", item: {
    id: "f0030", kind: "ticket", title: "Full render", project: "z-nile", state: "active", tributary: "ui",
    problem: "COMPLETE_PROBLEM_TEXT", non_goals: "COMPLETE_NON_GOALS", solution: "COMPLETE_SOLUTION_TEXT",
    design: [{ heading: "Arch", text: "COMPLETE_DESIGN_ARCH", size: 20 }],
    extra: [{ heading: "Acceptance criteria", text: "COMPLETE_AC_TEXT", size: 16 }],
    doc_sections: [
      { heading: "Problem", text: "COMPLETE_PROBLEM_TEXT", size: 21 },
      { heading: "Steelman", text: "COMPLETE_STEELMAN_TEXT", size: 22 },
      { heading: "Unknowns & experiments", text: "COMPLETE_UNKNOWNS_TEXT", size: 22 },
      { heading: "Regression guard", text: "COMPLETE_REGRESSION_TEXT", size: 24 },
      { heading: "Implementation steps", text: "COMPLETE_IMPL_TEXT", size: 18 },
      { heading: "Verification log", text: "COMPLETE_VERIFY_TEXT", size: 20 },
      { heading: "Custom appendix", text: "COMPLETE_CUSTOM_TEXT", size: 20 },
    ],
    approval: { state: "holds", hash: FULL_HASH, changed: [] },
    check_sh: 'check "AC1: ok" true', specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
  }},
};
(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/ticket/f0030", live: true, now: NOW_S * 1000, facts });
  await h.flush();
  const txt = H.textOf(H.parse(h.elOf(".gv-sidepane").innerHTML));
  for (const needle of [
    "COMPLETE_PROBLEM_TEXT", "COMPLETE_NON_GOALS", "COMPLETE_SOLUTION_TEXT",
    "COMPLETE_STEELMAN_TEXT", "COMPLETE_CUSTOM_TEXT",
    "COMPLETE_DESIGN_ARCH", "COMPLETE_UNKNOWNS_TEXT", "COMPLETE_REGRESSION_TEXT", "COMPLETE_IMPL_TEXT",
    "COMPLETE_AC_TEXT", "COMPLETE_VERIFY_TEXT", FULL_HASH,
  ]) {
    assert.ok(txt.includes(needle), "sidepane missing complete text: " + needle);
  }
  assert.ok(!txt.includes("SHORT..."), "clipped preview must be replaced by full item content");
})();
`
	runNodeScript(t, script, []string{
		"F0843_APP_DIR=" + appDir,
		"F0843_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC5_SidepaneExpandTo60PercentToggle(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0843Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const H = require(process.env.F0843_HARNESS_PATH);
const dir = process.env.F0843_APP_DIR;
const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(dir, "live.js"), "utf8");
assert.match(page, /\.gv-sidepane\[data-expanded="true"\]\s*\{[^}]*width\s*:\s*60vw/, "expanded sidepane must set width:60vw");
assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must not persist width in storage/cookie");

const NOW_S = Math.floor(Date.parse("2026-12-28T12:00:00Z") / 1000);
const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: NOW_S, commit: "abc", sig: "ac5", dropped: 0, withdrawn_cut: 0, units: [
    { id: "f0040", kind: "ticket", title: "Expandable", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal" },
  ]}},
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", units: [] }] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "r", scope: "", projects: ["z-nile"], themes: [], questions: [] } },
  "/api/item/f0040": { state: "ok", item: { id: "f0040", kind: "ticket", title: "Expandable", project: "z-nile", state: "active", tributary: "ui", members: [], depends_on: [], design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} } },
};
(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/ticket/f0040", live: true, now: NOW_S * 1000, facts });
  await h.flush();
  const sp = () => h.elOf(".gv-sidepane");
  const btn = () => h.elOf('[data-gv-act="toggle-sidepane-width"]');
  assert.equal(sp().getAttribute("data-expanded"), "false", "starts at default width");
  assert.equal(btn().getAttribute("aria-pressed"), "false");

  h.click('[data-gv-act="toggle-sidepane-width"]');
  await h.flush();
  assert.equal(sp().getAttribute("data-expanded"), "true", "expands to 60vw");
  assert.equal(btn().getAttribute("aria-pressed"), "true");

  // Survives tab switch and full renderView repaint
  h.click('[data-gv-sp-tab="design"]');
  await h.flush();
  h.run("renderView()");
  await h.flush();
  assert.equal(sp().getAttribute("data-expanded"), "true", "expanded state survives tab switch and repaint");

  // Resets on close
  h.click('[data-gv-act="close-sidepane"]');
  await h.flush();
  assert.equal(sp().getAttribute("data-expanded"), "false", "closing sidepane resets expanded state");

  // Tributary and walkthrough views also expose data-expanded and toggle button
  const hTrib = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_S * 1000, facts });
  await hTrib.flush();
  hTrib.click('[data-gp-act="open-trib"]');
  await hTrib.flush();
  if (hTrib.elOf(".gv-sidepane").getAttribute("data-open") === "true") {
    assert.equal(hTrib.elOf(".gv-sidepane").getAttribute("data-expanded"), "false", "trib view starts collapsed");
    hTrib.click('[data-gv-act="toggle-sidepane-width"]');
    await hTrib.flush();
    assert.equal(hTrib.elOf(".gv-sidepane").getAttribute("data-expanded"), "true", "trib view expands");
  }
  const hWalk = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_S * 1000, facts });
  await hWalk.flush();
  hWalk.click('[data-gp-act="open-walkthrough"]');
  await hWalk.flush();
  assert.equal(hWalk.elOf(".gv-sidepane").getAttribute("data-sp-view"), "walkthrough");
  assert.equal(hWalk.elOf(".gv-sidepane").getAttribute("data-expanded"), "false", "walkthrough view starts collapsed");
  hWalk.click('[data-gv-act="toggle-sidepane-width"]');
  await hWalk.flush();
  assert.equal(hWalk.elOf(".gv-sidepane").getAttribute("data-expanded"), "true", "walkthrough view expands");
})();
`
	runNodeScript(t, script, []string{
		"F0843_APP_DIR=" + appDir,
		"F0843_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC6_RegressionsAndRoutesGreen(t *testing.T) {
	t.Parallel()
	appDir, _, repoRoot := f0843Env(t)
	testsDir := filepath.Join(repoRoot, "z-nile", "tests")
	for _, spec := range [][]string{
		{filepath.Join(testsDir, "tooling", "app-surfaces.node.js"), appDir, repoRoot},
		{filepath.Join(testsDir, "tooling", "app-links.node.js"), appDir},
		{filepath.Join(testsDir, "tooling", "app-live.node.js"), appDir},
		{filepath.Join(testsDir, "tooling", "app-md.node.js"), appDir},
		{filepath.Join(testsDir, "acceptance", "f0482", "app-owner-ui.node.js"), appDir},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		cmd := exec.CommandContext(ctx, "node", spec...)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("regression %s failed (%v):\n%s", filepath.Base(spec[0]), err, string(out))
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--test",
		filepath.Join(testsDir, "acceptance", "f0562", "app-explainer-staged.test.mjs"),
		filepath.Join(testsDir, "acceptance", "f0630", "godview.test.mjs"),
		filepath.Join(testsDir, "acceptance", "f0712", "godview-elk.test.mjs"),
	)
	cmd.Env = append(os.Environ(), "ZN_APP_DIR="+appDir, "ZN_ROOT="+repoRoot)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node acceptance regressions failed (%v):\n%s", err, string(out))
	}
}
