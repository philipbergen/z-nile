package web_test

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/web"
)

// f0437 step 4: the Approvals view's data. The engine writes the facts file (`./zn approve <scope> --queue`); the daemon
// serves it, GET only, and never records or accepts an approval.

const goodFacts = `{"version":1,"at":1700000000.5,"run":"20261122T010203Z-a1b2","scope":"R0002","themes":[
 {"id":"alpha","title":"Alpha","purpose":"first theme","rafts":[
  {"id":"R0001","title":"Raft one","tickets":[
   {"id":"c0001","title":"Bottom","hash":"0123abcd","why":"no approval (1 guesses)","place":"origin/main",
    "idea":{"problem":"P1","solution":"S1"},
    "design":[{"heading":"Slim design","text":"D1"}],
    "guesses":[{"id":"G1","step":"design","when":"2026-11-20","open":"which","chose":"this","why":"because"}],
    "reviews":[{"name":"design-review-001","verdict":"pass"}],
    "cost":{"tokens":1200,"minutes":14},
    "links":{"pr":"https://example.test/pr/1","branch":"c0001-x"},
    "secret":"never served"}]}]},
 {"id":"beta","title":"Beta","purpose":"","rafts":[]}]}`

func writeFacts(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "approvals.json")
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func approvalsOf(t *testing.T, r *rig) map[string]any {
	t.Helper()
	resp := r.get("/api/approvals", r.host, "")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("status %d type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(readAll(resp)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestApprovalsAbsentSaysSo(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = filepath.Join(t.TempDir(), "approvals.json")
	got := approvalsOf(t, r)
	if got["state"] != "absent" || got["facts"] != nil {
		t.Fatalf("got %v", got)
	}
	if why, _ := got["why"].(string); !strings.Contains(why, "./zn approve --queue") || strings.Contains(why, r.h.FactsPath) {
		t.Fatalf("the reason must name the command and no path: %q", why)
	}
}

func TestApprovalsServesTheFactsAndOnlyTheKnownFields(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, goodFacts)
	got := approvalsOf(t, r)
	if got["state"] != "ok" {
		t.Fatalf("got %v", got)
	}
	facts := got["facts"].(map[string]any)
	themes := facts["themes"].([]any)
	if len(themes) != 2 || themes[0].(map[string]any)["id"] != "alpha" {
		t.Fatalf("themes keep their order: %v", themes)
	}
	tk := themes[0].(map[string]any)["rafts"].([]any)[0].(map[string]any)["tickets"].([]any)[0].(map[string]any)
	// the exact key set of a ticket: a field added to the struct, or lost from it, is seen here
	want := []string{"comments", "cost", "design", "extra", "fenced", "guesses", "hash", "id", "idea", "links", "place", "reviews", "title", "why"}
	var have []string
	for k := range tk {
		have = append(have, k)
	}
	sort.Strings(have)
	if strings.Join(have, ",") != strings.Join(want, ",") {
		t.Errorf("ticket keys %v, want exactly %v", have, want)
	}
	if _, has := tk["secret"]; has {
		t.Error("an unknown field was passed through")
	}
	if facts["scope"] != "R0002" || tk["hash"] != "0123abcd" {
		t.Errorf("scope %v hash %v", facts["scope"], tk["hash"])
	}
	if facts["run"] != "20261122T010203Z-a1b2" {
		t.Errorf("run %v", facts["run"])
	}
}

func TestApprovalsUnreadableFileIsNamedNotServed(t *testing.T) {
	for name, text := range map[string]string{"not json": "{", "wrong version": `{"version":3,"themes":[]}`, "no themes": `{"version":1}`} {
		r := newRig(t, "", 0)
		r.h.FactsPath = writeFacts(t, text)
		got := approvalsOf(t, r)
		if got["state"] != "unreadable" || got["facts"] != nil {
			t.Errorf("%s: got %v", name, got)
		}
		if why, _ := got["why"].(string); why == "" || strings.Contains(why, r.h.FactsPath) {
			t.Errorf("%s: reason %q", name, why)
		}
	}
}

func TestApprovalsRefusesALinkAndAHugeFile(t *testing.T) {
	r := newRig(t, "", 0)
	dir := t.TempDir()
	real := filepath.Join(dir, "real.json")
	os.WriteFile(real, []byte(goodFacts), 0o644)
	link := filepath.Join(dir, "approvals.json")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks")
	}
	r.h.FactsPath = link
	if got := approvalsOf(t, r); got["state"] != "unreadable" {
		t.Errorf("a symlink was followed: %v", got)
	}
	big := filepath.Join(dir, "big.json")
	os.WriteFile(big, []byte(`{"version":1,"themes":[],"pad":"`+strings.Repeat("x", 9<<20)+`"}`), 0o644)
	r.h.FactsPath = big
	if got := approvalsOf(t, r); got["state"] != "unreadable" {
		t.Errorf("a file over the cap was read: %v", got)
	}
}

func TestApprovalsIsSameOriginGetOnly(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, goodFacts)
	if resp := r.get("/api/approvals", "evil.example:80", ""); resp.StatusCode != 403 {
		t.Errorf("wrong host: %d", resp.StatusCode)
	}
	if resp := r.get("/api/approvals", r.host, "http://evil.example"); resp.StatusCode != 403 {
		t.Errorf("wrong origin: %d", resp.StatusCode)
	}
}

// The hard rule: approving is the person's own act. The set of routes is the reviewed one: adding a route fails this test
// until its author has argued it here.
// /api/setup (f0483) and /api/approve, /api/answer, /api/rework, /api/ideas (f0482) are gated by a memory-only owner token
// minted on a clean human TTY + Host + same-origin Origin + Sec-Fetch-Site: same-origin + Cache-Control: no-store, and
// delegate every repository mutation to the Luau engine.
func TestRoutesAreTheReviewedSet(t *testing.T) {
	want := []string{
		"/", "/api/answer", "/api/approvals", "/api/approve", "/api/events",
		"/api/ideas", "/api/rework", "/api/setup", "/api/state", "/api/themes", "/api/units", "/live.js",
	}
	got := append([]string(nil), web.Routes...)
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("web.Routes = %v, reviewed set %v", got, want)
	}
}

func TestNoRouteOrMethodCanApprove(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, goodFacts)
	for _, path := range []string{"/api/approvals/approve", "/api/approvals/c0001", "/api/ruling", "/api/rulings", "/api/send-back", "/api/apply"} {
		if resp := r.get(path, r.host, ""); resp.StatusCode != 404 {
			t.Errorf("GET %s answered %d, want 404", path, resp.StatusCode)
		}
	}
	// Audited owner POST routes refuse GET/PUT/PATCH/DELETE with 405 and unauthenticated POST with 403/401.
	for _, path := range []string{"/api/approve", "/api/answer", "/api/rework", "/api/ideas"} {
		for _, m := range []string{"GET", "PUT", "PATCH", "DELETE"} {
			req := httptest.NewRequest(m, path, nil)
			req.Host = r.host
			rec := httptest.NewRecorder()
			r.h.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s answered %d, want 405", m, path, rec.Code)
			}
		}
		req := httptest.NewRequest("POST", path, strings.NewReader(`{}`))
		req.Host = r.host
		req.Header.Set("Origin", "http://"+r.host)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		r.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauthenticated POST %s answered %d, want 401", path, rec.Code)
		}
	}
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		for _, path := range []string{"/api/approvals", "/api/ruling", "/"} {
			req := httptest.NewRequest(m, path, strings.NewReader(`{"ticket":"c0001"}`))
			req.Host = r.host
			rec := httptest.NewRecorder()
			r.h.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s answered %d, want 405", m, path, rec.Code)
			}
		}
	}
}

func TestTheCoreHasNoApproveOp(t *testing.T) {
	core := live.New(live.Config{})
	for _, op := range []string{"approve", "approval", "ruling", "rework", "apply", "send-back"} {
		rep := core.Do(live.Request{Op: op, Proto: live.Proto, Unit: "c0001"})
		if rep.OK() {
			t.Errorf("op %q was accepted", op)
		}
	}
}

// No Go source of the daemon directly writes approval/rework/question tracker files or bypasses the engine bridge (f0482):
// internal/web never imports os/exec and only routes the four reviewed POST endpoints to ActionRunner; only
// internal/livecmd/engine.go invokes the Luau engine for owner actions.
func TestNoGoSourceRecordsAnApproval(t *testing.T) {
	root := filepath.Join("..", "..")
	bannedWeb := []string{`"ruling"`, `approve --apply`, `os/exec`, `os.WriteFile`, `os.Create`, `approval.md`, `rework.md`, `.trackers/`}
	bannedOther := []string{`"approve"`, `"/api/approve`, `"ruling"`, `approve --apply`, `approval.md`, `rework.md`}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		sl := filepath.ToSlash(p)
		if strings.Contains(sl, "/cmd/zn/") || strings.Contains(sl, "/internal/host/") {
			return nil // the zn binary and the host layer are the person's own commands, not the daemon
		}
		b, _ := os.ReadFile(p)
		src := string(b)
		if strings.HasSuffix(sl, "/internal/livecmd/engine.go") {
			// The reviewed engine bridge invokes the Luau engine; it must never touch tracker files directly.
			for _, w := range []string{`approval.md`, `rework.md`, `questions.md`, `.trackers/`, `os.WriteFile`, `os.Create`} {
				if strings.Contains(src, w) {
					t.Errorf("%s directly references %s", p, w)
				}
			}
			return nil
		}
		if strings.Contains(sl, "/internal/web/") {
			for _, w := range bannedWeb {
				if strings.Contains(src, w) {
					t.Errorf("%s names %s", p, w)
				}
			}
			return nil
		}
		for _, w := range bannedOther {
			if strings.Contains(src, w) {
				t.Errorf("%s names %s", p, w)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A named pipe in place of the facts file must not hang the request (f0437 review 5).
func TestApprovalsFifoDoesNotHang(t *testing.T) {
	r := newRig(t, "", 0)
	p := filepath.Join(t.TempDir(), "approvals.json")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip("no fifo")
	}
	r.h.FactsPath = p
	done := make(chan map[string]any, 1)
	go func() { done <- approvalsOf(t, r) }()
	select {
	case got := <-done:
		if got["state"] != "unreadable" {
			t.Errorf("got %v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the request hung on a named pipe")
	}
}

// Lune's JSON encoder writes an empty table as {}: a real facts file holds {} for a ticket with no guesses, and for no themes.
func TestApprovalsReadsTheEnginesEmptyLists(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, `{"version":1,"at":1,"run":"","scope":"","themes":{}}`)
	if got := approvalsOf(t, r); got["state"] != "ok" {
		t.Fatalf("no themes: %v", got)
	}
	r.h.FactsPath = writeFacts(t, `{"version":1,"at":1,"run":"20261122T010203Z-a1b2","scope":"","themes":[{"id":"a","title":"a","purpose":"","rafts":[{"id":"c0001","title":"T","single":true,"tickets":[{"id":"c0001","title":"T","hash":"h","why":"w","place":"p","idea":{"problem":"P","solution":"S"},"design":{},"guesses":{},"reviews":{},"links":{}}]}]}]}`)
	if got := approvalsOf(t, r); got["state"] != "ok" {
		t.Fatalf("empty lists in a ticket: %v", got)
	}
}

// f0437 empty lists: the engine's JSON encoder writes an empty list as `{}`; the reader takes that as an empty list.

// engineEmptyGuesses is shaped like what approvalfacts.encode writes (empty lists as {}) for a ticket with no guesses, reviews
// or design (the encoder's form is pinned by tests/tooling/approval-facts.spec.luau, "pins what the encoder writes for an empty list").
const engineEmptyGuesses = `{"at":5,"run":"20261122T010203Z-a1b2","scope":"","themes":[{"id":"alpha","purpose":"first","rafts":[{"id":"R0001","single":false,"tickets":[{"design":{},"guesses":{},"hash":"0123","id":"c0001","idea":{"problem":"P","solution":"S"},"links":{},"place":"origin/main","reviews":{},"title":"T","why":"w"}],"title":"Raft"}],"title":"Alpha"}],"version":1}`

func TestEngineEmptyListFixture(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, engineEmptyGuesses)
	got := approvalsOf(t, r)
	if got["state"] != "ok" {
		t.Fatalf("got %v", got)
	}
	tk := got["facts"].(map[string]any)["themes"].([]any)[0].(map[string]any)["rafts"].([]any)[0].(map[string]any)["tickets"].([]any)[0].(map[string]any)
	for _, k := range []string{"design", "guesses", "reviews"} {
		if l, ok := tk[k].([]any); !ok || len(l) != 0 {
			t.Errorf("%s must be an empty list, got %#v", k, tk[k])
		}
	}
}

// factsWith puts one list field empty in the given shape, the others valid.
func factsWith(field, val string) string {
	f := map[string]string{"themes": "[]", "rafts": "[]", "tickets": "[]", "design": "[]", "extra": "[]", "fenced": "[]", "guesses": "[]", "reviews": "[]"}
	f[field] = val
	return `{"version":1,"themes":` + func() string {
		if field == "themes" {
			return val
		}
		return `[{"id":"a","title":"A","purpose":"","rafts":` + func() string {
			if field == "rafts" {
				return val
			}
			return `[{"id":"R1","title":"R","tickets":` + func() string {
				if field == "tickets" {
					return val
				}
				return `[{"id":"c1","title":"T","design":` + f["design"] + `,"extra":` + f["extra"] + `,"fenced":` + f["fenced"] + `,"guesses":` + f["guesses"] + `,"reviews":` + f["reviews"] + `}]`
			}() + `}]`
		}() + `}]`
	}() + `}`
}

func TestEveryFactsListTakesAnEmptyObjectAndRefusesAFullOne(t *testing.T) {
	for _, field := range []string{"themes", "rafts", "tickets", "design", "extra", "fenced", "guesses", "reviews"} {
		t.Run(field+" empty object", func(t *testing.T) {
			r := newRig(t, "", 0)
			r.h.FactsPath = writeFacts(t, factsWith(field, "{}"))
			got := approvalsOf(t, r)
			if got["state"] != "ok" {
				t.Fatalf("got %v", got)
			}
		})
		t.Run(field+" full object", func(t *testing.T) {
			r := newRig(t, "", 0)
			r.h.FactsPath = writeFacts(t, factsWith(field, `{"a":1}`))
			got := approvalsOf(t, r)
			if got["state"] != "unreadable" || !strings.Contains(got["why"].(string), "unexpected shape") {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestEmptyListsAreWrittenAsArrays(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, engineEmptyGuesses)
	resp := r.get("/api/approvals", r.host, "")
	body := readAll(resp)
	for _, k := range []string{`"design":[]`, `"guesses":[]`, `"reviews":[]`} {
		if !strings.Contains(body, k) {
			t.Errorf("%s missing in %s", k, body)
		}
	}
	for _, bad := range []string{`"design":{}`, `"guesses":{}`, `"reviews":{}`, `"themes":null`, `"design":null`, `"guesses":null`, `"reviews":null`} {
		if strings.Contains(body, bad) {
			t.Errorf("an empty list leaked as %s: %s", bad, body)
		}
	}
}

func TestEmptyThemesObjectIsOkWithNoThemes(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, `{"version":1,"themes":{}}`)
	resp := r.get("/api/approvals", r.host, "")
	body := readAll(resp)
	if !strings.Contains(body, `"state":"ok"`) || !strings.Contains(body, `"themes":[]`) {
		t.Fatalf("got %s", body)
	}
}

// A list key missing from the file (the only way a list is nil) is served as [], never null.
func TestApprovalsMissingListsAreServedAsEmptyArrays(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, `{"version":1,"themes":[{"id":"a","title":"A","purpose":"","rafts":[{"id":"R1","title":"R"}]},{"id":"b","title":"B","purpose":""}]}`)
	body := readAll(r.get("/api/approvals", r.host, ""))
	if !strings.Contains(body, `"state":"ok"`) {
		t.Fatalf("got %s", body)
	}
	for _, want := range []string{`"tickets":[]`, `"rafts":[]`} {
		if !strings.Contains(body, want) {
			t.Errorf("%s missing in %s", want, body)
		}
	}
	r.h.FactsPath = writeFacts(t, `{"version":1,"themes":[{"id":"a","title":"A","purpose":"","rafts":[{"id":"R1","title":"R","tickets":[{"id":"c1","title":"T"}]}]}]}`)
	body = readAll(r.get("/api/approvals", r.host, ""))
	for _, want := range []string{`"design":[]`, `"guesses":[]`, `"reviews":[]`} {
		if !strings.Contains(body, want) {
			t.Errorf("%s missing in %s", want, body)
		}
	}
	if strings.Contains(body, "null") {
		t.Errorf("a missing list leaked as null: %s", body)
	}
}

// f0437: a raft names every theme it belongs to and a theme its project, so a filter by theme can count what the overview counts.
func TestApprovalsServesProjectAndRaftThemes(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, `{"version":1,"at":1,"run":"","scope":"","themes":[{"id":"a","project":"z-nile","title":"a","purpose":"","rafts":[{"id":"R1","title":"R","themes":["a","b"],"tickets":[]}]}]}`)
	got := approvalsOf(t, r)
	th := got["facts"].(map[string]any)["themes"].([]any)[0].(map[string]any)
	if th["project"] != "z-nile" {
		t.Errorf("project %v", th["project"])
	}
	if ts := th["rafts"].([]any)[0].(map[string]any)["themes"].([]any); len(ts) != 2 || ts[1] != "b" {
		t.Errorf("raft themes %v", ts)
	}
}

// f0437 step 6 (G40, G41): the walk carries every section whole: Acceptance criteria and Test plan arrive as `extra`, and the
// count of template comments the engine dropped as `comments`. A field the struct lacks would be dropped by the decoder.
func TestApprovalsServesExtraAndComments(t *testing.T) {
	r := newRig(t, "", 0)
	big := strings.Repeat("x", 300000) // far past the old 1,500-character clip: passed on whole
	r.h.FactsPath = writeFacts(t, `{"version":1,"themes":[{"id":"a","title":"A","purpose":"","rafts":[{"id":"R1","title":"R","tickets":[{"id":"c1","title":"T","design":[],"extra":[{"heading":"Acceptance criteria","text":"`+big+`"},{"heading":"Test plan","text":"TP"}],"comments":3,"guesses":[],"reviews":[]}]}]}]}`)
	got := approvalsOf(t, r)
	if got["state"] != "ok" {
		t.Fatalf("got %v", got["why"])
	}
	tk := got["facts"].(map[string]any)["themes"].([]any)[0].(map[string]any)["rafts"].([]any)[0].(map[string]any)["tickets"].([]any)[0].(map[string]any)
	extra := tk["extra"].([]any)
	if len(extra) != 2 || extra[0].(map[string]any)["heading"] != "Acceptance criteria" || len(extra[0].(map[string]any)["text"].(string)) != 300000 || extra[1].(map[string]any)["text"] != "TP" {
		t.Fatalf("extra: %v", len(extra))
	}
	if tk["comments"] != float64(3) {
		t.Fatalf("comments: %v", tk["comments"])
	}
}

// an older facts file has neither field: they are served as an empty list and zero, never null
func TestApprovalsOldFactsHaveNoExtra(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, goodFacts)
	got := approvalsOf(t, r)
	tk := got["facts"].(map[string]any)["themes"].([]any)[0].(map[string]any)["rafts"].([]any)[0].(map[string]any)["tickets"].([]any)[0].(map[string]any)
	if e, ok := tk["extra"].([]any); !ok || len(e) != 0 {
		t.Fatalf("extra: %v", tk["extra"])
	}
	if tk["comments"] != float64(0) {
		t.Fatalf("comments: %v", tk["comments"])
	}
}

// f0437 step 6 (F12): the one-time real-data proof. tests/chain/walk-chain.sh makes the facts of the real waiting tickets with
// the engine, this test serves them through the reader exactly as the daemon does, and the page's renderer runs over what was
// served. Skipped unless ZN_REAL_FACTS names the file, so the gate never reads the real tracker.
func TestRealFactsChain(t *testing.T) {
	in, out := os.Getenv("ZN_REAL_FACTS"), os.Getenv("ZN_REAL_SERVED")
	if in == "" || out == "" {
		t.Skip("one-time real-data proof: set ZN_REAL_FACTS and ZN_REAL_SERVED (tests/chain/walk-chain.sh does)")
	}
	r := newRig(t, "", 0)
	r.h.FactsPath = in
	resp := r.get("/api/approvals", r.host, "")
	body := readAll(resp)
	var got struct {
		State string `json:"state"`
		Why   string `json:"why"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.State != "ok" {
		t.Fatalf("the real facts were not served: %v %q %q", err, got.State, got.Why)
	}
	if err := os.WriteFile(out, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// review F4: the facts are version 2 now (whole sections); version 1 files are still read, and the version is passed on so the
// page can say a file was made by an older engine. A version this daemon does not know says what it reads and what to do.
func TestApprovalsAcceptsVersionsOneAndTwoAndPassesTheVersionOn(t *testing.T) {
	for _, v := range []string{"1", "2"} {
		r := newRig(t, "", 0)
		r.h.FactsPath = writeFacts(t, `{"version":`+v+`,"at":1,"run":"r","scope":"","themes":[]}`)
		got := approvalsOf(t, r)
		if got["state"] != "ok" || got["facts"].(map[string]any)["version"] != float64(map[string]int{"1": 1, "2": 2}[v]) {
			t.Errorf("version %s: got %v", v, got)
		}
	}
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, `{"version":3,"themes":[]}`)
	got := approvalsOf(t, r)
	why, _ := got["why"].(string)
	if got["state"] != "unreadable" || !strings.Contains(why, "versions 1 and 2") || !strings.Contains(why, "update ./zn") || !strings.Contains(why, "./zn approve --queue") {
		t.Fatalf("a newer version must say what this daemon reads and what to do: %v", got)
	}
}

// review F6: a section that the contract ends at a heading inside a code block is reported by the engine and passed on
func TestApprovalsServesFencedSections(t *testing.T) {
	r := newRig(t, "", 0)
	r.h.FactsPath = writeFacts(t, `{"version":2,"themes":[{"id":"a","title":"A","purpose":"","rafts":[{"id":"R1","title":"R","tickets":[{"id":"c1","title":"T","fenced":[{"heading":"Design","lines":71}],"secret":1}]}]}]}`)
	got := approvalsOf(t, r)
	tk := got["facts"].(map[string]any)["themes"].([]any)[0].(map[string]any)["rafts"].([]any)[0].(map[string]any)["tickets"].([]any)[0].(map[string]any)
	f := tk["fenced"].([]any)
	if len(f) != 1 || f[0].(map[string]any)["heading"] != "Design" || f[0].(map[string]any)["lines"] != float64(71) {
		t.Fatalf("fenced: %v", tk["fenced"])
	}
}

func TestCollectWaitingApprovalsAndQuestions(t *testing.T) {
	dir := t.TempDir()
	ap := filepath.Join(dir, "approvals.json")
	th := filepath.Join(dir, "themes.json")
	os.WriteFile(ap, []byte(`{"version":2,"at":10,"run":"20261129T010203Z-a1b2","scope":"","themes":[
		{"id":"alpha","project":".trackers/z-nile","title":"alpha","purpose":"","rafts":[
			{"id":"R0001","title":"Raft","single":false,"themes":["alpha","beta"],"tickets":[
				{"id":"c0001","title":"First","hash":"h1","why":"no approval (1 guesses)","place":"origin/main","idea":{"problem":"P","solution":"S"},"design":[],"guesses":[],"reviews":[],"links":{}},
				{"id":"c0002","title":"Empty hash and why","hash":"","why":"","place":"origin/main","idea":{"problem":"P","solution":"S"},"design":[],"guesses":[],"reviews":[],"links":{}}
			]}
		]},
		{"id":"beta","project":".trackers/z-nile","title":"beta","purpose":"","rafts":[
			{"id":"R0001","title":"Raft","single":false,"themes":["alpha","beta"],"tickets":[
				{"id":"c0001","title":"First","hash":"h1","why":"no approval (1 guesses)","place":"origin/main","idea":{"problem":"P","solution":"S"},"design":[],"guesses":[],"reviews":[],"links":{}}
			]}
		]}
	]}`), 0o600)
	os.WriteFile(th, []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","commit":"abc","themes":[
		{"id":"alpha","project":".trackers/z-nile","title":"alpha","purpose":"","counts":{},"workers":[],"units":[
			{"id":"R0002","title":"Needs owner","stage":"design","phase":"owner","holder":""},
			{"id":"c0003","title":"In flight","stage":"code","phase":"flight","holder":"w1"}
		]},
		{"id":"beta","project":".trackers/z-nile","title":"beta","purpose":"","counts":{},"workers":[],"units":[
			{"id":"R0002","title":"Needs owner","stage":"design","phase":"owner","holder":""}
		]}
	]}`), 0o600)
	got := web.CollectWaiting(ap, th)
	want := []web.WaitingItem{
		{Key: "c0001:h1", ID: "c0001", Title: "First", What: "no approval (1 guesses)"},
		{Key: "c0002:-", ID: "c0002", Title: "Empty hash and why", What: "waiting for approval"},
		{Key: "R0002:question", ID: "R0002", Title: "Needs owner", What: "waiting on you (questions.md)"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d items %#v, want %d %#v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] got %#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestCollectWaitingRejectsEmptyAndControlChars(t *testing.T) {
	dir := t.TempDir()
	ap := filepath.Join(dir, "approvals.json")
	th := filepath.Join(dir, "themes.json")
	os.WriteFile(ap, []byte(`{"version":2,"at":10,"run":"","scope":"","themes":[{"id":"alpha","title":"alpha","purpose":"","rafts":[{"id":"R1","title":"R","tickets":[
		{"id":"","title":"No ID","hash":"h1","why":"w"},
		{"id":"c0001\tbad","title":"Tab ID","hash":"h1","why":"w"},
		{"id":"c0002","title":"Bad hash","hash":"h2\nbad","why":"w"},
		{"id":"c0003","title":"DEL hash","hash":"h3\u007f","why":"w"},
		{"id":"c0004","title":"Valid","hash":"h4","why":"w"}
	]}]}]}`), 0o600)
	os.WriteFile(th, []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","counts":{},"workers":[],"units":[
		{"id":"","title":"Empty","phase":"owner"},
		{"id":"R0002\n","title":"Newline","phase":"owner"},
		{"id":"R0003","title":"Valid Q","phase":"owner"}
	]}]}`), 0o600)
	got := web.CollectWaiting(ap, th)
	if len(got) != 2 || got[0].Key != "c0004:h4" || got[1].Key != "R0003:question" {
		t.Fatalf("got %#v, want only c0004:h4 and R0003:question", got)
	}
}

func TestCollectWaitingAbsentOrUnreadable(t *testing.T) {
	dir := t.TempDir()
	got := web.CollectWaiting(filepath.Join(dir, "missing-ap.json"), filepath.Join(dir, "missing-th.json"))
	if len(got) != 0 {
		t.Fatalf("expected empty for missing files, got %#v", got)
	}
	badAp := filepath.Join(dir, "bad.json")
	os.WriteFile(badAp, []byte("{"), 0o600)
	th := filepath.Join(dir, "themes.json")
	os.WriteFile(th, []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","counts":{},"workers":[],"units":[{"id":"R0005","title":"Q","phase":"owner"}]}]}`), 0o600)
	got = web.CollectWaiting(badAp, th)
	if len(got) != 1 || got[0].Key != "R0005:question" {
		t.Fatalf("expected R0005:question even when approvals.json is unreadable, got %#v", got)
	}
}

func TestCollectWaitingQuestionsDeduplicatesAndSkipsAnswered(t *testing.T) {
	dir := t.TempDir()
	ap := filepath.Join(dir, "approvals.json")
	th := filepath.Join(dir, "themes.json")
	os.WriteFile(ap, []byte(`{"version":2,"at":10,"run":"","scope":"","themes":[],"questions":[
		{"id":"f0010","title":"Dispatch Q","source":"dispatch","sha256":"`+strings.Repeat("a", 64)+`","answered":false,"sections":[]},
		{"id":"R0002","title":"Raft Q","source":"tracker","sha256":"`+strings.Repeat("b", 64)+`","answered":false,"sections":[]},
		{"id":"c0009","title":"Already answered","source":"tracker","sha256":"`+strings.Repeat("c", 64)+`","answered":true,"sections":[]}
	],"projects":["pickman"]}`), 0o600)
	os.WriteFile(th, []byte(`{"version":1,"at":10,"live":true,"approvalsScope":"","themes":[{"id":"alpha","project":"p","title":"alpha","purpose":"","counts":{},"workers":[],"units":[
		{"id":"R0002","title":"Raft Q","phase":"owner"}
	]}]}`), 0o600)
	got := web.CollectWaiting(ap, th)
	if len(got) != 2 || got[0].Key != "f0010:question" || got[1].Key != "R0002:question" {
		t.Fatalf("got %#v, want [f0010:question, R0002:question] (deduped, answered excluded)", got)
	}
}
