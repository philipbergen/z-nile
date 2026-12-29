package web_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/live"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

func f0815ZnBin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("F0815_ZN")
	if bin == "" {
		t.Fatal("F0815_ZN must point to the built zn binary")
	}
	return bin
}

func f0815RepoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("F0815_TOP")
	if top == "" {
		t.Fatal("F0815_TOP must point to the repository root")
	}
	return top
}

func f0815WriteFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func f0815CopyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func f0815GitInit(t *testing.T, dir, msg string) {
	t.Helper()
	f0815RunGit(t, dir, "init", "-b", "main")
	f0815RunGit(t, dir, "add", ".")
	f0815RunGit(t, dir, "commit", "-m", msg)
}

func f0815RunGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func f0815RunZN(t *testing.T, dir string, extraEnv []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(f0815ZnBin(t), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %v: %v", args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func f0815BaseFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	f0815WriteFile(t, dir, "z-nile/projects.toml",
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f0815WriteFile(t, dir, ".trackers/next", "issue 10 alpha-beta-gamma\nraft 10 delta-epsilon-zeta\n")
	return dir
}

func TestF0815AC1_TributarySchema(t *testing.T) {
	t.Parallel()
	dir := f0815BaseFixture(t)
	f0815WriteFile(t, dir, ".trackers/z-nile/tributaries.toml", strings.Join([]string{
		"[[tributary]]",
		`name = "ui"`,
		`purpose = "Grand Plan control center"`,
		`deadline = "2027-01-15"`,
		`poc = "philip"`,
		`assignees = ["philip", "alice"]`,
		"",
		"[[tributary]]",
		`name = "gate"`,
		`purpose = "Fast deterministic checks"`,
		"",
	}, "\n"))
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0001/f0001.md", strings.Join([]string{
		"---",
		"id: f0001",
		"type: feature",
		"title: Valid ticket",
		"slug: valid-ticket",
		"tributary: ui",
		"design: draft",
		"created: 2026-12-27",
		"status: new-a-b-c",
		"---",
		"",
		"# f0001: Valid ticket",
		"",
	}, "\n"))
	f0815GitInit(t, dir, "valid fixture")

	code, stdout, stderr := f0815RunZN(t, dir, nil, "audit")
	if code != 0 {
		t.Fatalf("zn audit on valid ownership tributaries.toml failed (exit %d):\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	// Refusal cases: each must exit non-zero and mention tributaries.toml and the bad field/rule.
	badCases := []struct {
		name string
		toml string
		want string
	}{
		{"unknown key", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\nowner = \"philip\"\n", "owner"},
		{"non-string deadline", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\ndeadline = 20270115\n", "deadline"},
		{"impossible calendar date", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\ndeadline = \"2026-02-30\"\n", "deadline"},
		{"malformed deadline", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\ndeadline = \"2026-1-5\"\n", "deadline"},
		{"non-string poc", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\npoc = 42\n", "poc"},
		{"blank poc", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\npoc = \"   \"\n", "poc"},
		{"non-list assignees", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\nassignees = \"philip\"\n", "assignees"},
		{"non-string assignee entry", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\nassignees = [\"philip\", 9]\n", "assignees"},
		{"empty assignee entry", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\nassignees = [\"philip\", \"\"]\n", "assignees"},
		{"duplicate assignee", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\nassignees = [\"philip\", \"philip\"]\n", "assignees"},
	}
	for _, tc := range badCases {
		badDir := f0815BaseFixture(t)
		f0815WriteFile(t, badDir, ".trackers/z-nile/tributaries.toml", tc.toml)
		f0815GitInit(t, badDir, "bad "+tc.name)
		c, out, errOut := f0815RunZN(t, badDir, nil, "audit")
		combined := out + "\n" + errOut
		if c == 0 {
			t.Errorf("%s: zn audit unexpectedly succeeded", tc.name)
		} else if !strings.Contains(combined, "tributaries.toml") || !strings.Contains(strings.ToLower(combined), tc.want) {
			t.Errorf("%s: zn audit output missing tributaries.toml or %q:\n%s", tc.name, tc.want, combined)
		}
	}
}

func TestF0815AC2_TicketAssigneesSchema(t *testing.T) {
	t.Parallel()
	dir := f0815BaseFixture(t)
	f0815WriteFile(t, dir, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0001/f0001.md",
		"---\nid: f0001\ntype: feature\ntitle: No assignees\nslug: no-assignees\ntributary: ui\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0001\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0002/f0002.md",
		"---\nid: f0002\ntype: feature\ntitle: Empty key\nslug: empty-key\ntributary: ui\nassignees:\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0002\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0003/f0003.md",
		"---\nid: f0003\ntype: feature\ntitle: Empty list\nslug: empty-list\ntributary: ui\nassignees: []\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0003\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0004/f0004.md",
		"---\nid: f0004\ntype: feature\ntitle: Plain list\nslug: plain-list\ntributary: ui\nassignees: [philip, alice]\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0004\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0005/f0005.md",
		"---\nid: f0005\ntype: feature\ntitle: Quoted list\nslug: quoted-list\ntributary: ui\nassignees: [\"philip\", 'bob']\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0005\n")
	f0815GitInit(t, dir, "valid tickets")

	code, stdout, stderr := f0815RunZN(t, dir, nil, "audit")
	if code != 0 {
		t.Fatalf("zn audit on valid ticket assignees failed (exit %d):\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	badCases := []struct {
		name string
		line string
	}{
		{"unbracketed scalar", "assignees: philip"},
		{"empty element", "assignees: [philip, ]"},
		{"unterminated quote", `assignees: ["philip]`},
		{"duplicate assignee", "assignees: [philip, philip]"},
		{"bracket inside entry", "assignees: [philip[1]]"},
		{"control character", "assignees: [philip\x07]"},
	}
	for _, tc := range badCases {
		badDir := f0815BaseFixture(t)
		f0815WriteFile(t, badDir, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")
		f0815WriteFile(t, badDir, ".trackers/z-nile/issues/f0001/f0001.md",
			"---\nid: f0001\ntype: feature\ntitle: Bad\nslug: bad\ntributary: ui\n"+tc.line+"\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0001\n")
		f0815GitInit(t, badDir, "bad "+tc.name)
		c, out, errOut := f0815RunZN(t, badDir, nil, "audit")
		combined := strings.ToLower(out + "\n" + errOut)
		if c == 0 {
			t.Errorf("%s: zn audit unexpectedly succeeded", tc.name)
		} else if !strings.Contains(combined, "f0001") || !strings.Contains(combined, "assignees") {
			t.Errorf("%s: zn audit output missing f0001 or assignees:\n%s%s", tc.name, out, errOut)
		}
	}
}

func TestF0815AC3_TrackerIndexViews(t *testing.T) {
	t.Parallel()
	dir := f0815BaseFixture(t)
	f0815WriteFile(t, dir, ".trackers/z-nile/tributaries.toml", strings.Join([]string{
		"[[tributary]]",
		`name = "ui"`,
		`purpose = "Grand Plan control center"`,
		`deadline = "2027-01-15"`,
		`poc = "philip"`,
		"assignees = [",
		`  "philip",`,
		`  "alice",`,
		"]",
		"",
		"[[tributary]]",
		`name = "gate"`,
		`purpose = "No ownership keys"`,
		"",
		"[[tributary]]",
		`name = "bad"`,
		`purpose = "Invalid optional fields dropped safely"`,
		`deadline = "2026-02-30"`,
		`poc = "   "`,
		`assignees = ["ok", "ok", ""]`,
		"",
	}, "\n"))
	f0815WriteFile(t, dir, ".trackers/z-nile/rafts/R0001/R0001.md",
		"---\nid: R0001\ntype: feature\ntitle: UI raft\nslug: ui-raft\ntributary: ui\ndesign: ready\nissues: [f0001]\nstatus: prepared-a-b-c\n---\n\n# R0001\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0001/f0001.md",
		"---\nid: f0001\ntype: feature\ntitle: Owned ticket\nslug: owned-ticket\nraft: R0001\ntributary: ui\nassignees: [alice, bob]\ndesign: ready\ncreated: 2026-12-27\nstatus: prepared-a-b-c\n---\n\n# f0001\n\n## Problem\n- P\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0002/f0002.md",
		"---\nid: f0002\ntype: feature\ntitle: Unowned ticket\nslug: unowned-ticket\ntributary: gate\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0002\n\n## Problem\n- P\n")
	f0815GitInit(t, dir, "trackerindex fixture")

	idx := trackerindex.New(trackerindex.Config{RepoRoot: dir})
	ctx := context.Background()

	// 1. ThemesJSON (/api/themes)
	themesBody, _, ok := idx.ThemesJSON(ctx)
	if !ok {
		t.Fatal("ThemesJSON returned ok=false")
	}
	var themesEnv struct {
		State string `json:"state"`
		Facts struct {
			Dropped int              `json:"dropped"`
			Themes  []map[string]any `json:"themes"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(themesBody, &themesEnv); err != nil || themesEnv.State != "ok" {
		t.Fatalf("decode ThemesJSON: err=%v body=%s", err, themesBody)
	}
	themeByID := map[string]map[string]any{}
	for _, th := range themesEnv.Facts.Themes {
		id, _ := th["id"].(string)
		themeByID[id] = th
	}
	ui := themeByID["ui"]
	if ui["deadline"] != "2027-01-15" || ui["poc"] != "philip" {
		t.Errorf("themes[ui] deadline/poc = (%v, %v), want (2027-01-15, philip)", ui["deadline"], ui["poc"])
	}
	if got := f0815AsStrings(ui["assignees"]); !slices.Equal(got, []string{"philip", "alice"}) {
		t.Errorf("themes[ui] assignees = %v, want [philip alice]", got)
	}
	gate := themeByID["gate"]
	for _, k := range []string{"deadline", "poc", "assignees"} {
		if _, exists := gate[k]; exists {
			t.Errorf("themes[gate] should omit %q when unset, got %v", k, gate[k])
		}
	}
	bad := themeByID["bad"]
	if bad == nil || bad["purpose"] != "Invalid optional fields dropped safely" {
		t.Errorf("themes[bad] should be preserved despite bad optional fields: %v", bad)
	}
	if _, has := bad["deadline"]; has {
		t.Errorf("themes[bad] should drop invalid deadline: %v", bad["deadline"])
	}
	if _, has := bad["poc"]; has {
		t.Errorf("themes[bad] should drop blank poc: %v", bad["poc"])
	}
	if got := f0815AsStrings(bad["assignees"]); !slices.Equal(got, []string{"ok"}) {
		t.Errorf("themes[bad] assignees = %v, want [ok]", got)
	}

	// 2. UnitsJSON (/api/units)
	unitsBody, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned ok=false")
	}
	var unitsEnv struct {
		State string `json:"state"`
		Facts struct {
			Units []map[string]any `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(unitsBody, &unitsEnv); err != nil || unitsEnv.State != "ok" {
		t.Fatalf("decode UnitsJSON: err=%v body=%s", err, unitsBody)
	}
	unitByID := map[string]map[string]any{}
	for _, u := range unitsEnv.Facts.Units {
		id, _ := u["id"].(string)
		unitByID[id] = u
	}
	if got := f0815AsStrings(unitByID["f0001"]["assignees"]); !slices.Equal(got, []string{"alice", "bob"}) {
		t.Errorf("units[f0001] assignees = %v, want [alice bob]", got)
	}
	if _, exists := unitByID["f0002"]["assignees"]; exists {
		t.Errorf("units[f0002] should omit assignees when unset, got %v", unitByID["f0002"]["assignees"])
	}

	// 3. ItemJSON (/api/item/<id>) for ticket and raft member_items
	itemBody, _, ok := idx.ItemJSON(ctx, "f0001")
	if !ok {
		t.Fatal("ItemJSON(f0001) returned ok=false")
	}
	var itemEnv struct {
		State string         `json:"state"`
		Item  map[string]any `json:"item"`
	}
	if err := json.Unmarshal(itemBody, &itemEnv); err != nil || itemEnv.State != "ok" {
		t.Fatalf("decode ItemJSON(f0001): err=%v body=%s", err, itemBody)
	}
	if got := f0815AsStrings(itemEnv.Item["assignees"]); !slices.Equal(got, []string{"alice", "bob"}) {
		t.Errorf("item[f0001] assignees = %v, want [alice bob]", got)
	}

	raftBody, _, ok := idx.ItemJSON(ctx, "R0001")
	if !ok {
		t.Fatal("ItemJSON(R0001) returned ok=false")
	}
	var raftEnv struct {
		Item struct {
			MemberItems []map[string]any `json:"member_items"`
		} `json:"item"`
	}
	if err := json.Unmarshal(raftBody, &raftEnv); err != nil || len(raftEnv.Item.MemberItems) != 1 {
		t.Fatalf("decode ItemJSON(R0001): err=%v members=%d body=%s", err, len(raftEnv.Item.MemberItems), raftBody)
	}
	if got := f0815AsStrings(raftEnv.Item.MemberItems[0]["assignees"]); !slices.Equal(got, []string{"alice", "bob"}) {
		t.Errorf("raft[R0001].member_items[0] assignees = %v, want [alice bob]", got)
	}
}

func TestF0815AC4_BoardFactsAndWebHandlers(t *testing.T) {
	t.Parallel()
	top := f0815RepoTop(t)
	dir := f0815BaseFixture(t)
	f0815CopyFile(t, filepath.Join(top, "z-nile", "vendor", "marked.umd.js"), filepath.Join(dir, "z-nile", "vendor", "marked.umd.js"))
	f0815CopyFile(t, filepath.Join(top, "z-nile", "templates", "board.html"), filepath.Join(dir, "z-nile", "templates", "board.html"))
	f0815WriteFile(t, dir, ".trackers/z-nile/tributaries.toml", strings.Join([]string{
		"[[tributary]]",
		`name = "ui"`,
		`purpose = "Grand Plan"`,
		`deadline = "2027-01-15"`,
		`poc = "philip"`,
		`assignees = ["philip", "alice"]`,
		"",
		"[[tributary]]",
		`name = "gate"`,
		`purpose = "Plain"`,
		"",
	}, "\n"))
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0001/f0001.md",
		"---\nid: f0001\ntype: feature\ntitle: Owned\nslug: owned\ntributary: ui\nassignees: [alice]\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0001\n\n## Problem\n- P\n")
	f0815WriteFile(t, dir, ".trackers/z-nile/issues/f0002/f0002.md",
		"---\nid: f0002\ntype: feature\ntitle: Plain\nslug: plain\ntributary: gate\ndesign: draft\ncreated: 2026-12-27\nstatus: new-a-b-c\n---\n\n# f0002\n\n## Problem\n- P\n")
	f0815GitInit(t, dir, "board fixture")

	liveDir := filepath.Join(t.TempDir(), "live")
	env := []string{"ZN_LIVE_DIR=" + liveDir, "ZN_LIVE=off"}
	code, out, errOut := f0815RunZN(t, dir, env, "board", "-O")
	if code != 0 {
		t.Fatalf("zn board -O failed (exit %d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}

	themesPath := filepath.Join(liveDir, "themes.json")
	unitsPath := filepath.Join(liveDir, "units.json")
	h := &web.Handler{Core: live.New(live.Config{}), ThemesPath: themesPath, UnitsPath: unitsPath}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.Addr = srv.Listener.Addr().String()

	getJSON := func(path string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Host = h.Addr
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", path, resp.StatusCode, b)
		}
		var env map[string]any
		if err := json.Unmarshal(b, &env); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return env
	}

	thBody := getJSON("/api/themes")
	themes := thBody["facts"].(map[string]any)["themes"].([]any)
	thByID := map[string]map[string]any{}
	for _, raw := range themes {
		m := raw.(map[string]any)
		thByID[m["id"].(string)] = m
	}
	if thByID["ui"]["deadline"] != "2027-01-15" || thByID["ui"]["poc"] != "philip" || !slices.Equal(f0815AsStrings(thByID["ui"]["assignees"]), []string{"philip", "alice"}) {
		t.Errorf("GET /api/themes ui = %v", thByID["ui"])
	}
	if _, has := thByID["gate"]["deadline"]; has {
		t.Errorf("GET /api/themes gate unexpectedly has deadline: %v", thByID["gate"])
	}

	unBody := getJSON("/api/units")
	units := unBody["facts"].(map[string]any)["units"].([]any)
	unByID := map[string]map[string]any{}
	for _, raw := range units {
		m := raw.(map[string]any)
		unByID[m["id"].(string)] = m
	}
	if !slices.Equal(f0815AsStrings(unByID["f0001"]["assignees"]), []string{"alice"}) {
		t.Errorf("GET /api/units f0001 = %v", unByID["f0001"])
	}
	if _, has := unByID["f0002"]["assignees"]; has {
		t.Errorf("GET /api/units f0002 unexpectedly has assignees: %v", unByID["f0002"])
	}

	// Verify file-backed web.Handler sanitization counts dropped invalid optional fields.
	badThemes := filepath.Join(t.TempDir(), "bad-themes.json")
	if err := os.WriteFile(badThemes, []byte(`{"version":1,"at":1,"live":true,"approvalsScope":"","commit":"abc","themes":[{"id":"ui","project":"z-nile","title":"ui","purpose":"p","deadline":"bad","poc":"  ","assignees":["ok","ok",""],"counts":{},"workers":[],"units":[]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	badUnits := filepath.Join(t.TempDir(), "bad-units.json")
	if err := os.WriteFile(badUnits, []byte(`{"version":1,"at":1,"commit":"abc","sig":"s","withdrawn_cut":0,"units":[{"id":"f0001","kind":"ticket","title":"t","project":"z-nile","state":"backlog","tributary":"ui","themes":["ui"],"raft":"","members":[],"depends_on":[],"assignees":["ok","ok",""]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h.ThemesPath = badThemes
	h.UnitsPath = badUnits

	sanTh := getJSON("/api/themes")
	stFacts := sanTh["facts"].(map[string]any)
	stUI := stFacts["themes"].([]any)[0].(map[string]any)
	if _, has := stUI["deadline"]; has {
		t.Errorf("sanitized /api/themes kept bad deadline: %v", stUI)
	}
	if _, has := stUI["poc"]; has {
		t.Errorf("sanitized /api/themes kept blank poc: %v", stUI)
	}
	if !slices.Equal(f0815AsStrings(stUI["assignees"]), []string{"ok"}) || stFacts["dropped"].(float64) < 4 {
		t.Errorf("sanitized /api/themes = %v dropped=%v", stUI, stFacts["dropped"])
	}

	sanUn := getJSON("/api/units")
	suFacts := sanUn["facts"].(map[string]any)
	suF1 := suFacts["units"].([]any)[0].(map[string]any)
	if !slices.Equal(f0815AsStrings(suF1["assignees"]), []string{"ok"}) || suFacts["dropped"].(float64) < 2 {
		t.Errorf("sanitized /api/units = %v dropped=%v", suF1, suFacts["dropped"])
	}
}

func f0815AsStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, el := range arr {
		if s, ok := el.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
