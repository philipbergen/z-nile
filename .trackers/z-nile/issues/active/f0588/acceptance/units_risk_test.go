package web_test

// f0588 AC9 (sequestered): the daemon passes a unit's risk and the time it entered its current state through /api/units, and
// leaves out, and counts in `dropped` as it does a bad tributary, a value that is not one: a risk other than easy, normal or
// risky, and a time before 0. (A value of the wrong JSON type makes the whole index unreadable, as for every other field.)
// check.sh runs this file from a copy of z-nile/go under the home's .cache (internal/web), so it uses only the package's
// exported API.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/live"
	"znile/internal/web"
)

const f0588Units = `{"version":1,"at":1700000100,"commit":"abc1234","sig":"s","withdrawn_cut":0,"dropped":0,"units":[
 {"id":"c0001","kind":"ticket","title":"A","project":"p","state":"backlog","tributary":"alpha","themes":["alpha"],"raft":"R0010","members":[],"depends_on":[],"risk":"risky","since":1796292000},
 {"id":"c0002","kind":"ticket","title":"B","project":"p","state":"backlog","tributary":"alpha","themes":["alpha"],"raft":"","members":[],"depends_on":["c0001"],"risk":"normal","since":1796119200.5},
 {"id":"c0003","kind":"ticket","title":"C","project":"p","state":"backlog","tributary":"alpha","themes":["alpha"],"raft":"","members":[],"depends_on":[],"risk":"spicy","since":-5},
 {"id":"c0005","kind":"ticket","title":"E","project":"p","state":"backlog","tributary":"alpha","themes":["alpha"],"raft":"","members":[],"depends_on":[]},
 {"id":"R0010","kind":"raft","title":"R","project":"p","state":"active","tributary":"alpha","themes":["alpha"],"raft":"","members":["c0001"],"depends_on":[],"risk":"easy","since":1796378400}]}`

func f0588Get(t *testing.T, text string) map[string]map[string]any {
	t.Helper()
	p := filepath.Join(t.TempDir(), "units.json")
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &web.Handler{Core: live.New(live.Config{}), UnitsPath: p}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.Addr = srv.Listener.Addr().String()
	req, _ := http.NewRequest("GET", srv.URL+"/api/units", nil)
	req.Host = h.Addr
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out struct {
		State string `json:"state"`
		Facts struct {
			Dropped int              `json:"dropped"`
			Units   []map[string]any `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(b, &out); err != nil || out.State != "ok" {
		t.Fatalf("status %d, state %q, err %v: %s", resp.StatusCode, out.State, err, b)
	}
	by := map[string]map[string]any{}
	for _, u := range out.Facts.Units {
		id, _ := u["id"].(string)
		by[id] = u
	}
	by["#dropped"] = map[string]any{"n": float64(out.Facts.Dropped)}
	return by
}

func TestF0588UnitsCarryRiskAndSince(t *testing.T) {
	by := f0588Get(t, f0588Units)
	want := map[string][2]any{
		"c0001": {"risky", 1796292000.0},
		"c0002": {"normal", 1796119200.5},
		"R0010": {"easy", 1796378400.0},
	}
	for id, w := range want {
		u := by[id]
		if u == nil {
			t.Fatalf("%s is not served", id)
		}
		if u["risk"] != w[0] {
			t.Errorf("%s: risk %v, want %v", id, u["risk"], w[0])
		}
		if u["since"] != w[1] {
			t.Errorf("%s: since %v, want %v", id, u["since"], w[1])
		}
	}
}

func TestF0588UnitsLeaveOutWhatIsNotARiskOrATime(t *testing.T) {
	by := f0588Get(t, f0588Units)
	for _, id := range []string{"c0003", "c0005"} {
		u := by[id]
		if u == nil {
			t.Fatalf("%s is still served: a bad risk or time drops the field, not the unit", id)
		}
		if _, ok := u["risk"]; ok {
			t.Errorf("%s: risk %v is served", id, u["risk"])
		}
		if _, ok := u["since"]; ok {
			t.Errorf("%s: since %v is served", id, u["since"])
		}
	}
	if n := by["#dropped"]["n"]; n != 2.0 {
		t.Errorf("dropped %v, want 2 (c0003's risk and since)", n)
	}
}
