package f0873accept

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

func f0873Env(t *testing.T) (appDir, harnessPath, repoRoot string) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("F0873_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	appDir = strings.TrimSpace(os.Getenv("F0873_APP_DIR"))
	if appDir == "" {
		appDir = filepath.Join(repoRoot, "z-nile", "app")
	}
	harnessPath = strings.TrimSpace(os.Getenv("F0873_HARNESS_PATH"))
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

func TestAC1_ReverseDAGRankerOrderAndRationale(t *testing.T) {
	t.Parallel()
	_, _, repoRoot := f0873Env(t)
	src := `package inbox_test

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/inbox"
	"znile/internal/questions"
	"znile/internal/trackerindex"
)

func TestF0873RankerContract(t *testing.T) {
	snap := &trackerindex.Snapshot{
		BuiltAt: 1735660000,
		Items: map[string]*trackerindex.IndexedItem{
			// f0001: approval waiting; immediately unblocks f0010 and f0011 (f0012 depends on f0010 -> depth 2, 3 transitive)
			"f0001": {
				ID: "f0001", Kind: "issue", Where: "backlog", DocExists: true,
				Project: "z-nile", Tributary: "ui", Type: "feature", Title: "Root A",
				Risk: "risky", Design: "ready", ApprovalState: "none", ApprovalHash: strings.Repeat("a", 64),
				Created: "2026-12-20",
			},
			"f0010": {ID: "f0010", Kind: "issue", Where: "backlog", DocExists: true, DependsOn: []string{"f0001"}},
			"f0011": {ID: "f0011", Kind: "issue", Where: "backlog", DocExists: true, DependsOn: []string{"f0001"}},
			"f0012": {ID: "f0012", Kind: "issue", Where: "backlog", DocExists: true, DependsOn: []string{"f0010"}},

			// f0002: approval waiting; 1 immediate (f0020) and 3 transitive (f0020->f0021->f0022, depth 3),
			// plus f0023 depends on [f0002, f0020] so f0023 is NOT immediately unblocked by f0002 alone.
			"f0002": {
				ID: "f0002", Kind: "issue", Where: "backlog", DocExists: true,
				Project: "z-nile", Tributary: "ui", Type: "feature", Title: "Root B",
				Risk: "risky", Design: "ready", ApprovalState: "none", ApprovalHash: strings.Repeat("b", 64),
				Created: "2026-12-10",
			},
			"f0020": {ID: "f0020", Kind: "issue", Where: "backlog", DocExists: true, DependsOn: []string{"f0002"}},
			"f0021": {ID: "f0021", Kind: "issue", Where: "backlog", DocExists: true, DependsOn: []string{"f0020"}},
			"f0022": {ID: "f0022", Kind: "issue", Where: "backlog", DocExists: true, DependsOn: []string{"f0021"}},
			"f0023": {ID: "f0023", Kind: "issue", Where: "backlog", DocExists: true, DependsOn: []string{"f0002", "f0020"}},

			// f0003: open_human, 0 downstream, older created date than f0004
			"f0003": {
				ID: "f0003", Kind: "issue", Where: "backlog", DocExists: true,
				Project: "z-nile", Tributary: "ui", Type: "feature", Title: "Older leaf",
				Risk: "normal", Design: "draft", HasOpenHuman: true, OpenHuman: []string{"- F1: Decide layout"},
				Created: "2026-12-01",
			},
			// f0004: guess-only item, 0 downstream, newer created date than f0003
			"f0004": {
				ID: "f0004", Kind: "issue", Where: "backlog", DocExists: true,
				Project: "z-nile", Tributary: "ui", Type: "feature", Title: "Newer leaf",
				Risk: "normal", Design: "draft", Created: "2026-12-25",
				Guesses: []trackerindex.GuessFact{{ID: "G1", Step: "design", Open: "opt?", Chose: "A", Why: "simple"}},
				GuessesCount: 1,
			},
			// f0005: same created date as f0004, 0 downstream, higher ID -> sorts after f0004
			"f0005": {
				ID: "f0005", Kind: "issue", Where: "backlog", DocExists: true,
				Project: "z-nile", Tributary: "ui", Type: "feature", Title: "Same-date higher ID",
				Risk: "normal", Design: "draft", Created: "2026-12-25",
				HasOpenHuman: true, OpenHuman: []string{"- F2: Confirm token"},
			},
			// f0006 & f0007: cycle resilience test (f0006 <-> f0007)
			"f0006": {
				ID: "f0006", Kind: "issue", Where: "backlog", DocExists: true,
				Project: "z-nile", Tributary: "ui", Type: "feature", Title: "Cycle node",
				Risk: "normal", Design: "draft", Created: "2026-12-30",
				DependsOn: []string{"f0007"},
			},
			"f0007": {
				ID: "f0007", Kind: "issue", Where: "backlog", DocExists: true,
				Project: "z-nile", Tributary: "ui", Type: "feature", Title: "Cycle peer",
				Risk: "normal", Design: "draft", Created: "2026-12-30",
				DependsOn: []string{"f0006"},
			},
		},
		ReverseDeps: map[string][]string{
			"f0001": {"f0010", "f0011"},
			"f0010": {"f0012"},
			"f0002": {"f0020", "f0023"},
			"f0020": {"f0021", "f0023"},
			"f0021": {"f0022"},
			"f0006": {"f0007"},
			"f0007": {"f0006"},
		},
	}
	for id := range snap.Items {
		snap.ItemIDs = append(snap.ItemIDs, id)
	}
	slices.Sort(snap.ItemIDs)

	qRaw := "## Q1: Pick storage\n- **Option A** (cost: low): Memory\n- **Option B** (cost: med): Disk\n"
	dispatchQs := []questions.FileEntry{{
		ID:     "f0006",
		Source: "dispatch",
		Path:   ".cache/dispatch/f0006/questions.md",
		Raw:    qRaw,
		Parsed: questions.Parse(qRaw),
	}}

	res := inbox.Rank(snap, dispatchQs)
	if len(res.Entries) != 6 {
		t.Fatalf("got %d entries, want 6: %+v", len(res.Entries), res.Entries)
	}
	wantOrder := []string{"f0001", "f0002", "f0006", "f0003", "f0004", "f0005"}
	for i, wantID := range wantOrder {
		if res.Entries[i].ID != wantID {
			t.Fatalf("entry[%d].ID = %s, want %s (full order: %+v)", i, res.Entries[i].ID, wantID, res.Entries)
		}
	}
	e0 := res.Entries[0]
	if !slices.Equal(e0.ImmediateUnblocked, []string{"f0010", "f0011"}) {
		t.Fatalf("f0001 immediate_unblocked = %v, want [f0010 f0011]", e0.ImmediateUnblocked)
	}
	if !slices.Equal(e0.TransitiveDownstream, []string{"f0010", "f0011", "f0012"}) {
		t.Fatalf("f0001 transitive_downstream = %v, want [f0010 f0011 f0012]", e0.TransitiveDownstream)
	}
	if e0.CriticalPathDepth != 2 {
		t.Fatalf("f0001 critical_path_depth = %d, want 2", e0.CriticalPathDepth)
	}
	for _, wantSub := range []string{"2", "f0010", "f0011", "3", "2"} {
		if !strings.Contains(e0.Rationale, wantSub) {
			t.Fatalf("f0001 rationale %q missing %q", e0.Rationale, wantSub)
		}
	}
	e1 := res.Entries[1]
	if !slices.Equal(e1.ImmediateUnblocked, []string{"f0020"}) {
		t.Fatalf("f0002 immediate_unblocked = %v, want [f0020] (f0023 still blocked by f0020)", e1.ImmediateUnblocked)
	}
	if e1.CriticalPathDepth != 3 {
		t.Fatalf("f0002 critical_path_depth = %d, want 3", e1.CriticalPathDepth)
	}
	e2 := res.Entries[2]
	if e2.Kind != "question" || e2.Question == nil || len(e2.Question.Sections) != 1 || len(e2.Question.Sections[0].Options) != 2 {
		t.Fatalf("f0006 question payload invalid: %+v", e2.Question)
	}
}
`
	runOverlayGoTest(t, repoRoot, "./internal/inbox", "internal/inbox/f0873_accept_test.go", "TestF0873RankerContract", src)
}

func TestAC2_InboxEndpointPreEncodedPreGzippedAndGuarded(t *testing.T) {
	t.Parallel()
	_, _, repoRoot := f0873Env(t)
	src := `package web_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"znile/internal/web"
)

type inboxStubIndex struct {
	body []byte
	gz   []byte
	etag string
}

func (s inboxStubIndex) UnitsJSON(context.Context) ([]byte, string, bool)           { return nil, "", false }
func (s inboxStubIndex) ThemesJSON(context.Context) ([]byte, string, bool)          { return nil, "", false }
func (s inboxStubIndex) ApprovalsJSON(context.Context) ([]byte, string, bool)       { return nil, "", false }
func (s inboxStubIndex) ItemJSON(context.Context, string) ([]byte, string, bool)    { return nil, "", false }
func (s inboxStubIndex) ExplainerHTML(context.Context, string) ([]byte, string, bool) { return nil, "", false }
func (s inboxStubIndex) InboxJSON(context.Context) ([]byte, []byte, string, bool)   { return s.body, s.gz, s.etag, len(s.body) > 0 }
func (s inboxStubIndex) BusClaims(context.Context) []web.BusClaim                   { return nil }
func (s inboxStubIndex) BusWorkers(context.Context) []web.BusWorker                 { return nil }

func TestF0873InboxRouteContract(t *testing.T) {
	if !slices.Contains(web.Routes, "/api/inbox") {
		t.Fatalf("web.Routes = %v, missing /api/inbox", web.Routes)
	}
	payload := []byte(` + "`" + `{"state":"ok","facts":{"version":1,"at":1735660000,"total":1,"entries":[{"key":"f0873:approval","kind":"approval","id":"f0873","title":"Ui inbox view","immediate_unblocked":["f0874"],"transitive_downstream":["f0874"],"critical_path_depth":1,"rationale":"Unblocks 1 immediately (f0874), 1 transitive downstream, critical-path depth 1"}]}}` + "`" + `)
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write(payload)
	_ = gw.Close()
	tag := ` + "`" + `W/"idx-inbox-test"` + "`" + `

	h := &web.Handler{
		Addr:  "127.0.0.1:43210",
		Index: inboxStubIndex{body: payload, gz: gzBuf.Bytes(), etag: tag},
	}

	// 1. Plain GET returns JSON + ETag + Vary
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/inbox", nil)
	req.Host = "127.0.0.1:43210"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/inbox status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("unexpected Content-Encoding without Accept-Encoding: %q", rec.Header().Get("Content-Encoding"))
	}
	if rec.Header().Get("ETag") != tag {
		t.Fatalf("ETag = %q, want %q", rec.Header().Get("ETag"), tag)
	}
	var env map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env["state"] != "ok" {
		t.Fatalf("invalid JSON body: %s (err=%v)", rec.Body.String(), err)
	}

	// 2. Accept-Encoding: gzip serves pre-gzipped bytes
	reqGz := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/inbox", nil)
	reqGz.Host = "127.0.0.1:43210"
	reqGz.Header.Set("Accept-Encoding", "gzip, deflate")
	recGz := httptest.NewRecorder()
	h.ServeHTTP(recGz, reqGz)
	if recGz.Code != http.StatusOK || recGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip GET status=%d encoding=%q", recGz.Code, recGz.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(bytes.NewReader(recGz.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	decoded, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil || !bytes.Equal(decoded, payload) {
		t.Fatalf("gzipped body mismatch: err=%v got=%s", err, string(decoded))
	}

	// 3. Matching If-None-Match returns 304
	req304 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:43210/api/inbox", nil)
	req304.Host = "127.0.0.1:43210"
	req304.Header.Set("If-None-Match", tag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match status = %d, want 304", rec304.Code)
	}

	// 4. POST rejected with 405, bad Host rejected with 403
	reqPost := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/api/inbox", bytes.NewReader([]byte(` + "`{}`" + `)))
	reqPost.Host = "127.0.0.1:43210"
	recPost := httptest.NewRecorder()
	h.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/inbox status = %d, want 405", recPost.Code)
	}
	reqEvil := httptest.NewRequest(http.MethodGet, "http://evil.example/api/inbox", nil)
	reqEvil.Host = "evil.example"
	recEvil := httptest.NewRecorder()
	h.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Fatalf("evil Host status = %d, want 403", recEvil.Code)
	}
}
`
	runOverlayGoTest(t, repoRoot, "./internal/web", "internal/web/f0873_accept_test.go", "TestF0873InboxRouteContract", src)
}

func TestAC3_InboxViewRendersSingleTopItemAndReadOnlyQueuePeek(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0873Env(t)
	script := `
const assert = require("assert");
const { loadPage } = require(process.env.HARNESS);

const inboxFacts = {
  state: "ok",
  facts: {
    version: 1,
    at: 1735660000,
    total: 3,
    entries: [
      {
        key: "f0871:approval",
        kind: "approval",
        id: "f0871",
        title: "Ui instant engine",
        project: "z-nile",
        tributary: "ui",
        risk: "risky",
        created: "2026-12-31",
        immediate_unblocked: ["f0872"],
        transitive_downstream: ["f0872", "f0873", "f0874"],
        critical_path_depth: 3,
        rationale: "Unblocks 1 immediately (f0872), 3 transitive downstream, critical-path depth 3",
        approval: {
          hash: "a".repeat(64),
          why: "waiting for approval",
          place: "origin/main",
          problem: "Handlers block on idx.mu.",
          solution: "Serve lock-free snapshot.",
          guesses: [],
          explainer: { valid: true, idea: "Instant engine explainer summary", before_svg: "<svg></svg>", after_svg: "<svg></svg>", changes: ["z-nile/go/internal/trackerindex/index.go"], choices: [] }
        }
      },
      {
        key: "f0873:question:dispatch",
        kind: "question",
        id: "f0873",
        title: "Ui inbox view",
        project: "z-nile",
        tributary: "ui",
        risk: "normal",
        created: "2026-12-31",
        immediate_unblocked: ["f0874"],
        transitive_downstream: ["f0874"],
        critical_path_depth: 1,
        rationale: "Unblocks 1 immediately (f0874), 1 transitive downstream, critical-path depth 1",
        question: { source: "dispatch", path: ".cache/dispatch/f0873/questions.md", sha256: "b".repeat(64), raw: "## Q1\n", sections: [] }
      },
      {
        key: "f0875:open_human",
        kind: "open_human",
        id: "f0875",
        title: "Ui stats view",
        project: "z-nile",
        tributary: "ui",
        risk: "normal",
        created: "2026-12-31",
        immediate_unblocked: [],
        transitive_downstream: [],
        critical_path_depth: 0,
        rationale: "Unblocks 0 immediately (none), 0 transitive downstream, critical-path depth 0",
        open_human: { hash: "c".repeat(64), bullets: ["- F1: Confirm window"] }
      }
    ]
  }
};

(async () => {
  const p = loadPage({
    dir: process.env.APP_DIR,
    protocol: "http:",
    hash: "#/inbox",
    live: true,
    facts: { "/api/inbox": inboxFacts, "/api/units": { state: "ok", facts: { version: 1, units: [] } }, "/api/themes": { state: "ok", facts: { version: 1, themes: [] } }, "/api/approvals": { state: "ok", facts: { version: 2, themes: [], questions: [] } } }
  });
  await p.flush();
  const slot = p.elOf('[data-view-slot="inbox"]');
  assert.ok(slot, "data-view-slot=inbox must exist");
  const cards = slot.querySelectorAll("[data-inbox-card]");
  assert.strictEqual(cards.length, 1, "must render strictly one focused item card at a time");
  assert.ok(cards[0].textContent.includes("f0871"), "focused card must be top-ranked f0871");
  const rationale = slot.querySelector("[data-inbox-rationale]");
  assert.ok(rationale && rationale.textContent.includes("f0872") && rationale.textContent.includes("3"), "rationale banner must show unblocked IDs and counts");
  const peek = slot.querySelector("[data-inbox-queue-peek]");
  assert.ok(peek && peek.hidden === true, "remaining queue peek must be hidden by default");
  const pill = slot.querySelector("[data-inbox-queue-pill]");
  assert.ok(pill, "compact count pill must exist");
  p.click(pill);
  await p.flush();
  const peekAfter = slot.querySelector("[data-inbox-queue-peek]");
  assert.ok(peekAfter && !peekAfter.hidden, "clicking count pill must reveal read-only queue peek");
  assert.ok(peekAfter.textContent.includes("f0873") && peekAfter.textContent.includes("f0875"), "peek must list remaining ranked items");
  assert.strictEqual(peekAfter.querySelectorAll("button").length, 0, "queue peek must be strictly read-only with zero action buttons");
  console.log("AC3_OK");
})();
`
	out := runNodeScript(t, script, []string{"APP_DIR=" + appDir, "HARNESS=" + harnessPath})
	if !strings.Contains(out, "AC3_OK") {
		t.Fatalf("expected AC3_OK, got:\n%s", out)
	}
}

func TestAC4_InboxInlinePayloadsAndNoVerticalClipping(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0873Env(t)
	script := `
const assert = require("assert");
const fs = require("fs");
const path = require("path");
const { loadPage } = require(process.env.HARNESS);

const htmlText = fs.readFileSync(path.join(process.env.APP_DIR, "index.html"), "utf8");
assert.ok(!/\.inbox-[^{]*\{[^}]*(max-height|overflow\s*:\s*hidden)/i.test(htmlText), "inbox payload CSS must not clip vertically with max-height or overflow:hidden");

(async () => {
  // Question payload with Option A/B/C cards
  const qFacts = {
    state: "ok",
    facts: {
      version: 1, at: 1735660000, total: 1,
      entries: [{
        key: "f0873:question:dispatch", kind: "question", id: "f0873", title: "Ui inbox view",
        project: "z-nile", tributary: "ui", risk: "normal", created: "2026-12-31",
        immediate_unblocked: ["f0874"], transitive_downstream: ["f0874"], critical_path_depth: 1,
        rationale: "Unblocks 1 immediately (f0874), 1 transitive downstream, critical-path depth 1",
        question: {
          source: "dispatch", path: ".cache/dispatch/f0873/questions.md", sha256: "b".repeat(64),
          raw: "## Q1: Pick route\n- **Option A** (cost: low): Reuse\n- **Option B** (cost: med): New\n- **Option C** (cost: high): Skip\n",
          sections: [{
            key: "Q1", heading: "Q1: Pick route", prompt: "Choose how to wire rulings.",
            options: [
              { key: "Option A", label: "Option A", cost: "low", description: "Reuse /api/rework" },
              { key: "Option B", label: "Option B", cost: "med", description: "New endpoint" },
              { key: "Option C", label: "Option C", cost: "high", description: "Skip action" }
            ]
          }]
        }
      }]
    }
  };
  const pq = loadPage({
    dir: process.env.APP_DIR, protocol: "http:", hash: "#/inbox", live: true,
    facts: { "/api/inbox": qFacts, "/api/units": { state: "ok", facts: { version: 1, units: [] } }, "/api/themes": { state: "ok", facts: { version: 1, themes: [] } }, "/api/approvals": { state: "ok", facts: { version: 2, themes: [], questions: [] } } }
  });
  await pq.flush();
  const qSlot = pq.elOf('[data-view-slot="inbox"]');
  assert.ok(qSlot.textContent.includes("Option A") && qSlot.textContent.includes("Option B") && qSlot.textContent.includes("Option C"), "question view must render Option A/B/C cards");

  // Open-to-the-human payload
  const ohFacts = {
    state: "ok",
    facts: {
      version: 1, at: 1735660000, total: 1,
      entries: [{
        key: "f0875:open_human", kind: "open_human", id: "f0875", title: "Ui stats view",
        project: "z-nile", tributary: "ui", risk: "normal", created: "2026-12-31",
        immediate_unblocked: [], transitive_downstream: [], critical_path_depth: 0,
        rationale: "Unblocks 0 immediately (none), 0 transitive downstream, critical-path depth 0",
        open_human: { hash: "c".repeat(64), bullets: ["- F1: Confirm bucket rule for paused workers"] }
      }]
    }
  };
  const poh = loadPage({
    dir: process.env.APP_DIR, protocol: "http:", hash: "#/inbox", live: true,
    facts: { "/api/inbox": ohFacts, "/api/units": { state: "ok", facts: { version: 1, units: [] } }, "/api/themes": { state: "ok", facts: { version: 1, themes: [] } }, "/api/approvals": { state: "ok", facts: { version: 2, themes: [], questions: [] } } }
  });
  await poh.flush();
  const ohSlot = poh.elOf('[data-view-slot="inbox"]');
  assert.ok(ohSlot.textContent.includes("Confirm bucket rule for paused workers"), "open-to-the-human payload must render full bullet text");
  console.log("AC4_OK");
})();
`
	out := runNodeScript(t, script, []string{"APP_DIR=" + appDir, "HARNESS=" + harnessPath})
	if !strings.Contains(out, "AC4_OK") {
		t.Fatalf("expected AC4_OK, got:\n%s", out)
	}
}

func TestAC5_InboxActionsRefreshAndAdvanceToNextItem(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0873Env(t)
	script := `
const assert = require("assert");
const { loadPage } = require(process.env.HARNESS);

const queue = [
  {
    key: "f0871:approval", kind: "approval", id: "f0871", title: "Ui instant engine",
    project: "z-nile", tributary: "ui", risk: "risky", created: "2026-12-31",
    immediate_unblocked: ["f0872"], transitive_downstream: ["f0872"], critical_path_depth: 1,
    rationale: "Unblocks 1 immediately (f0872), 1 transitive downstream, critical-path depth 1",
    approval: { hash: "a".repeat(64), why: "waiting", place: "origin/main", problem: "P", solution: "S", guesses: [] }
  },
  {
    key: "f0873:question:dispatch", kind: "question", id: "f0873", title: "Ui inbox view",
    project: "z-nile", tributary: "ui", risk: "normal", created: "2026-12-31",
    immediate_unblocked: [], transitive_downstream: [], critical_path_depth: 0,
    rationale: "Unblocks 0 immediately (none), 0 transitive downstream, critical-path depth 0",
    question: {
      source: "dispatch", path: ".cache/dispatch/f0873/questions.md", sha256: "b".repeat(64), raw: "## Q1\n",
      sections: [{ key: "Q1", heading: "Q1: Pick", prompt: "Pick one", options: [{ key: "Option A", label: "Option A", cost: "low", description: "Go" }] }]
    }
  }
];

(async () => {
  const posts = [];
  const p = loadPage({
    dir: process.env.APP_DIR,
    protocol: "http:",
    hash: "#/inbox&t=" + "1".repeat(64),
    live: true,
    fetch: async (url, opts) => {
      const method = (opts && opts.method) || "GET";
      if (url === "/api/inbox" && method === "GET") {
        const body = JSON.stringify({ state: "ok", facts: { version: 1, at: 1735660000, total: queue.length, entries: queue } });
        return { ok: true, status: 200, headers: { get: () => "application/json" }, text: async () => body, json: async () => JSON.parse(body) };
      }
      if (method === "POST" && (url === "/api/approve" || url === "/api/answer" || url === "/api/rework")) {
        posts.push({ url, body: JSON.parse(opts.body) });
        queue.shift();
        const body = JSON.stringify({ ok: true });
        return { ok: true, status: 200, headers: { get: () => "application/json" }, text: async () => body, json: async () => JSON.parse(body) };
      }
      if (url === "/api/state") {
        const body = JSON.stringify({ workers: [], claims: [], recent: [] });
        return { ok: true, status: 200, headers: { get: () => "application/json" }, text: async () => body, json: async () => JSON.parse(body) };
      }
      const empty = JSON.stringify({ state: "ok", facts: { version: 2, units: [], themes: [], questions: [] } });
      return { ok: true, status: 200, headers: { get: () => "application/json" }, text: async () => empty, json: async () => JSON.parse(empty) };
    }
  });
  await p.flush();
  const slot = p.elOf('[data-view-slot="inbox"]');
  const approveBtn = slot.querySelector('[data-inbox-act="approve"]');
  assert.ok(approveBtn, "approve button must exist on approval item");
  p.click(approveBtn);
  await p.flush();
  assert.strictEqual(posts.length, 1, "expected 1 POST to /api/approve");
  assert.strictEqual(posts[0].url, "/api/approve");
  assert.strictEqual(posts[0].body.id, "f0871");
  const nextSlot = p.elOf('[data-view-slot="inbox"]');
  assert.ok(nextSlot.textContent.includes("f0873"), "after approving f0871, inbox must refresh and display next ranked item f0873");
  console.log("AC5_OK");
})();
`
	out := runNodeScript(t, script, []string{"APP_DIR=" + appDir, "HARNESS=" + harnessPath})
	if !strings.Contains(out, "AC5_OK") {
		t.Fatalf("expected AC5_OK, got:\n%s", out)
	}
}

func TestAC6_ExistingAppAndWebRegressionsGreen(t *testing.T) {
	t.Parallel()
	appDir, _, repoRoot := f0873Env(t)
	surfScript := filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-surfaces.node.js")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", surfScript, appDir, repoRoot, "page")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("app-surfaces.node.js failed (%v):\n%s", err, out.String())
	}
	goDir := filepath.Join(repoRoot, "z-nile", "go")
	gcmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-run", "^(TestRoutesAreTheReviewedSet|TestNoRouteOrMethodCanApprove)$", "./internal/web")
	gcmd.Dir = goDir
	gcmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	var gout bytes.Buffer
	gcmd.Stdout = &gout
	gcmd.Stderr = &gout
	if err := gcmd.Run(); err != nil {
		t.Fatalf("internal/web route guard tests failed (%v):\n%s", err, gout.String())
	}
}
