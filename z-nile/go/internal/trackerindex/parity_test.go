package trackerindex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/statebus"
	"znile/internal/trackerfmt"
)

func TestTrackerIndexFormatAndWebParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile("z-nile/templates/issue/doc.md", "<!-- template hint to drop -->\n")

	// Seed an issue that we will delete to verify withdrawn stubs in /api/units.
	writeFile(".trackers/z-nile/issues/c0009/c0009.md", "---\nid: c0009\ntype: chore\ntitle: Old item\nslug: old-item\ncreated: 2026-12-01\nstatus: new\n---\n\n# c0009: Old item\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed old item")
	gittest.Run(t, repo, env, "rm", "-rq", ".trackers/z-nile/issues/c0009")
	writeFile(".trackers/compaction.txt", "c0009 c0010\n")

	// 1. Approved issue with acceptance spec AND real 4-column TSV approval.md + same-day rework.md.
	doc10 := "---\nid: c0010\ntype: chore\ntitle: Approved with spec\nslug: approved-with-spec\nraft: R0010\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: risky\nsize: 20\nstatus: prepared\n---\n\n# c0010: Approved with spec\n\n## Problem\n<!-- template hint to drop -->\nReal problem text.\n\n## Solution\nReal solution text.\n\n## Design\n```md\n### Not a subheading\n## Fenced heading breaks contract\noutside line 1\noutside line 2\n```\n\n## Acceptance criteria\nMust pass.\n\n## Test plan\nRun tests.\n"
	check10 := "#!/usr/bin/env bash\ncheck \"ac1\" true\n"
	spec10 := "describe('ac1', function() end)\n"
	parts10, err := trackerfmt.BuildContract(doc10, check10, map[string]string{"build.spec.luau": spec10}, "")
	if err != nil {
		t.Fatalf("BuildContract: %v", err)
	}
	hash10 := trackerfmt.HashContract(parts10)
	ph10 := trackerfmt.PartHashes(parts10)
	partCells := make([]string, 0, len(ph10))
	for k, v := range ph10 {
		partCells = append(partCells, k+"="+v)
	}
	approval10 := trackerfmt.ApprovalHeader + "2026-12-18T08:00:00Z\thuman:owner\t" + hash10 + "\t" + strings.Join(partCells, ";") + "\n"
	// Same-day rework after 08:00:00Z approval (12:00:00Z > 08:00:00Z) with different rejected hash so it sets ReworkSince=1.
	rework10 := "# rework\n\n## W1 (design, 2026-12-18T12:00:00Z)\n- guess: none\n- rejected: " + strings.Repeat("a", 64) + "\n- owner: revisit\n"
	spend10 := "# Spend: c0010 Approved with spec\n\n| # | when | commit | +lines | -lines | minutes | attribution | phase | tokens |\n|---|---|---|---|---|---|---|---|---|\n| 1 | 2026-12-18 09:00 | prep | 10 | 0 | 2.5 | agent | prep | 1200 |\n"

	writeFile(".trackers/z-nile/issues/c0010/c0010.md", doc10)
	writeFile(".trackers/z-nile/issues/c0010/check.sh", check10)
	writeFile(".trackers/z-nile/issues/c0010/acceptance/build.spec.luau", spec10)
	writeFile(".trackers/z-nile/issues/c0010/approval.md", approval10)
	writeFile(".trackers/z-nile/issues/c0010/rework.md", rework10)
	writeFile(".trackers/z-nile/issues/c0010/spend.md", spend10)

	// 2. Issue with promoted acceptance spec (empty acceptance/ dir) and malformed guesses.md.
	doc11 := "---\nid: c0011\ntype: chore\ntitle: Promoted spec\nslug: promoted-spec\nraft: R0010\ndepends_on: []\ndesign: ready\ncreated: 2026-12-18\nrisk: easy\nstatus: prepared\n---\n\n# c0011: Promoted spec\n\n## Problem\nP11\n\n## Solution\nS11\n\n## Design\nD11\n\n## Acceptance criteria\nAC11\n\n## Test plan\nTP11\n"
	prom11 := "describe('promoted', function() end)\n"
	parts11, err := trackerfmt.BuildContract(doc11, "", map[string]string{"prom.spec.luau": prom11}, "")
	if err != nil {
		t.Fatalf("BuildContract c0011: %v", err)
	}
	hash11 := trackerfmt.HashContract(parts11)
	writeFile(".trackers/z-nile/issues/c0011/c0011.md", doc11)
	writeFile("z-nile/tests/acceptance/c0011/prom.spec.luau", prom11)

	// 3. Issue with malformed guesses.md must fail closed (ApprovalState == "bad", ApprovalHash == "").
	writeFile(".trackers/z-nile/issues/c0012/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Bad guesses\nslug: bad-guesses\ndesign: ready\ncreated: 2026-12-18\nrisk: normal\nstatus: prepared\n---\n\n# c0012: Bad guesses\n")
	writeFile(".trackers/z-nile/issues/c0012/guesses.md", "not a valid guesses header\n")

	// 4. Raft R0010 grouping c0010 (risky) and c0011 (easy) -> raft Risk must be "risky".
	writeFile(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Test raft\nslug: test-raft\nissues: [c0010, c0011]\ndesign: ready\ncreated: 2026-12-18\nstatus: prepared\n---\n\n# R0010\n\n## Order & dependencies\n1. c0010\n2. c0011\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "withdraw c0009 and add fixtures")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")
	// Create a local layer branch for c0010 so Links.Branch is populated.
	gittest.Run(t, repo, env, "branch", "R0010/1/c0010")

	// Seed operational spend on refs/zn/state/spend for c0010 to verify union.
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	busRow := statebus.SpendHeader + "\n2026-12-18 10:00\tbuild\t5\t0\tbuild\t800\tm1\t1.000\t0.100\t1.000\t\t\n"
	if _, err := bus.AppendLocalSpend(ctx, map[string]map[string]string{"c0010": {"host-a": busRow}}, "bus spend"); err != nil {
		t.Fatalf("AppendLocalSpend: %v", err)
	}

	idx := New(Config{RepoRoot: repo, Bus: bus, Env: env})
	snap, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("idx.Get: %v", err)
	}

	// Verify c0010: TSV approval holds, contract hash matches, same-day rework sets ReworkSince=1, Fenced populated, template comment stripped, Cost unioned, Links.Branch populated.
	it10 := snap.Items["c0010"]
	if it10 == nil {
		t.Fatal("c0010 missing")
	}
	if it10.ApprovalHash != hash10 {
		t.Errorf("c0010 ApprovalHash = %s, want %s", it10.ApprovalHash, hash10)
	}
	if it10.ApprovalState != "holds" || !it10.ApprovalValid {
		t.Errorf("c0010 ApprovalState = %q (valid=%v), want holds/true", it10.ApprovalState, it10.ApprovalValid)
	}
	if it10.ReworkSince == nil || *it10.ReworkSince != 1 {
		t.Errorf("c0010 ReworkSince = %v, want 1 (same-day ISO-8601 rework)", it10.ReworkSince)
	}
	if it10.Comments != 1 {
		t.Errorf("c0010 Comments = %d, want 1", it10.Comments)
	}
	if len(it10.Fenced) != 1 || it10.Fenced[0].Heading != "Design" || it10.Fenced[0].Lines != 3 {
		t.Errorf("c0010 Fenced = %+v, want [{Heading:Design Lines:3}]", it10.Fenced)
	}
	if it10.Cost == nil || it10.Cost.Tokens != 2000 || it10.Cost.Minutes != 2.5 {
		t.Errorf("c0010 Cost = %+v, want tokens=2000 minutes=2.5", it10.Cost)
	}
	if it10.Links.Branch != "R0010/1/c0010" {
		t.Errorf("c0010 Links.Branch = %q, want R0010/1/c0010", it10.Links.Branch)
	}

	// Verify c0011 promoted spec contract hash parity.
	it11 := snap.Items["c0011"]
	if it11 == nil || it11.ApprovalHash != hash11 {
		t.Errorf("c0011 promoted-spec ApprovalHash = %q, want %q", it11.ApprovalHash, hash11)
	}

	// Verify c0012 malformed guesses fails closed.
	it12 := snap.Items["c0012"]
	if it12 == nil || it12.ApprovalState != "bad" || it12.ApprovalHash != "" {
		t.Errorf("c0012 malformed guesses = state:%q hash:%q, want bad/empty", it12.ApprovalState, it12.ApprovalHash)
	}

	// Verify R0010 raft Risk derived from members (risky + easy => risky).
	r10 := snap.Items["R0010"]
	if r10 == nil || r10.Risk != "risky" {
		t.Errorf("R0010 Risk = %q, want risky", r10.Risk)
	}

	// Verify withdrawn stub c0009 (renumbered -> c0010) appears in snap.Withdrawn and /api/units.
	unitsBody, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned ok=false")
	}
	var unitsEnv struct {
		Facts struct {
			Units []struct {
				ID    string `json:"id"`
				State string `json:"state"`
				Fate  string `json:"fate"`
				To    string `json:"to"`
				Risk  string `json:"risk"`
			} `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(unitsBody, &unitsEnv); err != nil {
		t.Fatalf("unmarshal units: %v", err)
	}
	foundWithdrawn := false
	for _, u := range unitsEnv.Facts.Units {
		if u.ID == "c0009" && u.State == "withdrawn" && u.Fate == "renumbered" && u.To == "c0010" {
			foundWithdrawn = true
		}
	}
	if !foundWithdrawn {
		t.Errorf("withdrawn stub c0009 missing from /api/units: %+v", unitsEnv.Facts.Units)
	}

	// Verify worktree waiting scan picks up edits to acceptance/*.spec.luau even when doc/check/guesses/approval match origin/main.
	wtPath := filepath.Join(repo, ".worktree", "prep-approved-with-spec")
	gittest.Run(t, repo, env, "worktree", "add", "-q", "-b", "prep/approved-with-spec", wtPath, "HEAD")
	wtSpecPath := filepath.Join(wtPath, ".trackers/z-nile/issues/c0010/acceptance/build.spec.luau")
	if err := os.WriteFile(wtSpecPath, []byte("describe('changed spec', function() end)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap2, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatalf("idx.Get after worktree spec edit: %v", err)
	}
	foundWT := false
	for _, wt := range snap2.WorktreeApprovals {
		if wt.ID == "c0010" && strings.Contains(wt.Why, "build.spec.luau") {
			foundWT = true
		}
	}
	if !foundWT {
		t.Errorf("worktree acceptance/*.spec.luau edit not detected in WorktreeApprovals: %+v", snap2.WorktreeApprovals)
	}
}

// TestUnitsOmittedRiskAndFieldSanitizationParity pins /api/units normalization and
// sanitization rules matching board/read.go, board/collect.go, and web/units.go:
// omitted risk defaults to "normal" on issues and inside multi-member rafts, invalid
// risk/raft/tributary values are sanitized without dropping valid units, while raw
// invalid risk still surfaces in QueryWorkSummary.RoundsProblem.
func TestUnitsOmittedRiskAndFieldSanitizationParity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"velocity\"\ntitle = \"Velocity\"\n")

	// Multi-member raft R0020: c0020 omits risk:, c0021 has risk: risky.
	writeFile(".trackers/z-nile/issues/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: Omitted risk\nslug: omitted-risk\nraft: R0020\ntributary: velocity\ndepends_on: []\ndesign: draft\ncreated: 2026-12-18\nstatus: new\n---\n\n# c0020\n")
	writeFile(".trackers/z-nile/issues/c0021/c0021.md", "---\nid: c0021\ntype: chore\ntitle: Risky member\nslug: risky-member\nraft: R0020\ntributary: velocity\ndepends_on: []\ndesign: draft\ncreated: 2026-12-18\nrisk: risky\nstatus: new\n---\n\n# c0021\n")
	writeFile(".trackers/z-nile/rafts/R0020/R0020.md", "---\nid: R0020\ntype: chore\ntitle: Mixed risk raft\nslug: mixed-risk\nissues: [c0020, c0021]\ntributary: velocity\ndesign: draft\ncreated: 2026-12-18\nstatus: new\n---\n\n# R0020\n")

	// Malformed standalone issue c0030: risk: spicy, raft: ../bad, tributary: ../bad.
	writeFile(".trackers/z-nile/issues/c0030/c0030.md", "---\nid: c0030\ntype: chore\ntitle: Malformed fields\nslug: malformed-fields\nraft: ../bad\ntributary: ../bad\ndepends_on: []\ndesign: draft\ncreated: 2026-12-18\nrisk: spicy\nstatus: new\n---\n\n# c0030\n")
	// Raft R0030 with valid-tributary member c0031 having invalid risk: spicy (to verify RoundsProblem + raft Risk == "").
	writeFile(".trackers/z-nile/issues/c0031/c0031.md", "---\nid: c0031\ntype: chore\ntitle: Spicy member\nslug: spicy-member\nraft: R0030\ntributary: velocity\ndepends_on: []\ndesign: draft\ncreated: 2026-12-18\nrisk: spicy\nstatus: new\n---\n\n# c0031\n")
	writeFile(".trackers/z-nile/rafts/R0030/R0030.md", "---\nid: R0030\ntype: chore\ntitle: Spicy raft\nslug: spicy-raft\nissues: [c0031]\ntributary: undefined-theme\ndesign: draft\ncreated: 2026-12-18\nstatus: new\n---\n\n# R0030\n")

	// Done issue c0040 omitting tributary -> "earlier-work".
	writeFile(".trackers/z-nile/issues/done/c0040/c0040.md", "---\nid: c0040\ntype: chore\ntitle: Earlier work\nslug: earlier-work\nraft:\ndepends_on: []\ndesign: ready\ncreated: 2026-12-17\nstatus: done\n---\n\n# c0040\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	idx := New(Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}, Env: env})
	body, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned ok=false")
	}
	var envJSON struct {
		State string `json:"state"`
		Facts struct {
			Dropped int `json:"dropped"`
			Units   []struct {
				ID        string   `json:"id"`
				Risk      string   `json:"risk"`
				Raft      string   `json:"raft"`
				Tributary string   `json:"tributary"`
				Themes    []string `json:"themes"`
			} `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(body, &envJSON); err != nil {
		t.Fatalf("unmarshal UnitsJSON: %v", err)
	}
	byID := make(map[string]struct {
		Risk, Raft, Tributary string
		Themes                []string
	})
	for _, u := range envJSON.Facts.Units {
		byID[u.ID] = struct {
			Risk, Raft, Tributary string
			Themes                []string
		}{u.Risk, u.Raft, u.Tributary, u.Themes}
	}
	if envJSON.Facts.Dropped != 0 {
		t.Errorf("expected dropped=0 after board-level sanitization, got %d", envJSON.Facts.Dropped)
	}
	if u := byID["c0020"]; u.Risk != "normal" || u.Raft != "R0020" || u.Tributary != "velocity" {
		t.Errorf("c0020 mismatch: %+v (want risk=normal raft=R0020 trib=velocity)", u)
	}
	if u := byID["R0020"]; u.Risk != "risky" || u.Raft != "" || u.Tributary != "velocity" {
		t.Errorf("R0020 mismatch: %+v (want risk=risky raft=\"\" trib=velocity)", u)
	}
	if u := byID["c0030"]; u.Risk != "" || u.Raft != "" || u.Tributary != "unsorted" {
		t.Errorf("c0030 mismatch: %+v (want risk=\"\" raft=\"\" trib=unsorted)", u)
	}
	if u := byID["R0030"]; u.Risk != "" || u.Tributary != "unsorted" {
		t.Errorf("R0030 mismatch: %+v (want risk=\"\" trib=unsorted)", u)
	}
	if u := byID["c0040"]; u.Risk != "normal" || u.Tributary != "earlier-work" {
		t.Errorf("c0040 mismatch: %+v (want risk=normal trib=earlier-work)", u)
	}

	// Verify raw invalid risk on c0031 still produces a RoundsProblem in QueryWorkSummary.
	snap, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := QueryWorkSummary(snap, WorkQuery{})
	if err != nil {
		t.Fatal(err)
	}
	foundR30 := false
	for _, rf := range ws.Rafts {
		if rf.ID == "R0030" {
			foundR30 = true
			if !strings.Contains(rf.RoundsProblem, "c0031") {
				t.Errorf("R0030 expected RoundsProblem mentioning c0031's invalid risk, got %q", rf.RoundsProblem)
			}
		}
	}
	if !foundR30 {
		t.Fatal("R0030 missing from QueryWorkSummary")
	}

	// Verify second-line-of-defense shape sanitization counts Dropped when a unit carries invalid Since/Fate.
	neg := -5.0
	snap.Items["c0020"].Since = &neg
	snap.Withdrawn = append(snap.Withdrawn, WithdrawnStub{ID: "c0099", Kind: "ticket", Fate: "bogus-fate", To: "../bad"})
	body2, _ := encodeUnitsView(snap)
	var envJSON2 struct {
		Facts struct {
			Dropped int `json:"dropped"`
			Units   []struct {
				ID    string   `json:"id"`
				Fate  string   `json:"fate"`
				To    string   `json:"to"`
				Since *float64 `json:"since"`
			} `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(body2, &envJSON2); err != nil {
		t.Fatal(err)
	}
	if envJSON2.Facts.Dropped < 3 {
		t.Errorf("expected Dropped >= 3 for negative Since + bogus Fate + bad To, got %d", envJSON2.Facts.Dropped)
	}
	for _, u := range envJSON2.Facts.Units {
		if u.ID == "c0020" && u.Since != nil {
			t.Errorf("negative Since was not stripped: %v", *u.Since)
		}
		if u.ID == "c0099" && (u.Fate != "" || u.To != "") {
			t.Errorf("malformed Fate/To not stripped on withdrawn stub: %+v", u)
		}
	}
}

func TestDoneSinceParityAndWarmCache(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	wantTime := "2026-11-17T10:20:30Z"
	wantParsed, err := time.Parse(time.RFC3339, wantTime)
	if err != nil {
		t.Fatal(err)
	}
	wantSec := float64(wantParsed.Unix())
	env := gittest.Env(t, "GIT_AUTHOR_DATE="+wantTime, "GIT_COMMITTER_DATE="+wantTime)

	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	write := func(rel, content string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")
	write(".trackers/z-nile/rafts/done/R0001/R0001.md", "---\nid: R0001\ntype: chore\ntitle: Done raft\nslug: done-raft\nissues: [c0001]\ntributary: ui\ndesign: ready\ncreated: 2026-11-10\nstatus: done\n---\n\n# R0001\n")
	write(".trackers/z-nile/issues/done/c0001/c0001.md", "---\nid: c0001\ntype: chore\ntitle: Done issue\nslug: done-issue\nraft: R0001\ntributary: ui\ndesign: ready\ncreated: 2026-11-10\nidea: challenged\nrisk: easy\nsize: 10\nstatus: done\n---\n\n# c0001\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "tracker: done R0001 c0001")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	var gitCalls atomic.Int64
	idx := New(Config{
		RepoRoot: repo,
		Bus:      &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		Env:      env,
		Loader: LoaderHooks{
			OnGitExec: func(args []string) { gitCalls.Add(1) },
		},
	})
	body, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned ok=false")
	}
	parseUnits := func(b []byte) map[string]*float64 {
		t.Helper()
		var v struct {
			Facts struct {
				Units []struct {
					ID    string   `json:"id"`
					Since *float64 `json:"since"`
				} `json:"units"`
			} `json:"facts"`
		}
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("unmarshal UnitsJSON: %v", err)
		}
		m := make(map[string]*float64, len(v.Facts.Units))
		for _, u := range v.Facts.Units {
			m[u.ID] = u.Since
		}
		return m
	}
	got := parseUnits(body)
	if got["c0001"] == nil || *got["c0001"] != wantSec {
		t.Fatalf("done issue c0001 since = %v, want %v", got["c0001"], wantSec)
	}
	if got["R0001"] == nil || *got["R0001"] != wantSec {
		t.Fatalf("done raft R0001 since = %v, want %v", got["R0001"], wantSec)
	}

	// Warm cache hit performs zero git calls.
	gitCalls.Store(0)
	if _, _, err := idx.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if n := gitCalls.Load(); n != 0 {
		t.Fatalf("warm Get performed %d git calls, want 0", n)
	}

	// Incremental rebuild when a new done item arrives populates its since.
	wantTime2 := "2026-11-18T12:00:00Z"
	wantParsed2, _ := time.Parse(time.RFC3339, wantTime2)
	wantSec2 := float64(wantParsed2.Unix())
	env2 := gittest.Env(t, "GIT_AUTHOR_DATE="+wantTime2, "GIT_COMMITTER_DATE="+wantTime2)
	write(".trackers/z-nile/issues/done/c0002/c0002.md", "---\nid: c0002\ntype: chore\ntitle: Second done\nslug: second-done\ntributary: ui\ndesign: ready\ncreated: 2026-11-11\nidea: challenged\nrisk: easy\nsize: 10\nstatus: done\n---\n\n# c0002\n")
	gittest.Run(t, repo, env2, "add", "-A")
	gittest.Run(t, repo, env2, "commit", "-qm", "tracker: done c0002")
	gittest.Run(t, repo, env2, "push", "-q", "origin", "main")
	body2, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON (incremental) returned ok=false")
	}
	got2 := parseUnits(body2)
	if got2["c0002"] == nil || *got2["c0002"] != wantSec2 {
		t.Fatalf("incremental done issue c0002 since = %v, want %v", got2["c0002"], wantSec2)
	}

	// Merge-commit (--no-ff) landing moving a raft + issue into done/ populates since via -m --first-parent.
	wantTime3 := "2026-11-19T08:15:00Z"
	wantParsed3, _ := time.Parse(time.RFC3339, wantTime3)
	wantSec3 := float64(wantParsed3.Unix())
	env3 := gittest.Env(t, "GIT_AUTHOR_DATE="+wantTime3, "GIT_COMMITTER_DATE="+wantTime3)
	gittest.Run(t, repo, env3, "checkout", "-qb", "land-r0002")
	write(".trackers/z-nile/rafts/done/R0002/R0002.md", "---\nid: R0002\ntype: chore\ntitle: Merged done raft\nslug: merged-done-raft\nissues: [c0004]\ntributary: ui\ndesign: ready\ncreated: 2026-11-12\nstatus: done\n---\n\n# R0002\n")
	write(".trackers/z-nile/issues/done/c0004/c0004.md", "---\nid: c0004\ntype: chore\ntitle: Merged done issue\nslug: merged-done-issue\nraft: R0002\ntributary: ui\ndesign: ready\ncreated: 2026-11-12\nidea: challenged\nrisk: easy\nsize: 10\nstatus: done\n---\n\n# c0004\n")
	gittest.Run(t, repo, env3, "add", "-A")
	gittest.Run(t, repo, env3, "commit", "-qm", "R0002: done c0004")
	gittest.Run(t, repo, env3, "checkout", "-q", "main")
	gittest.Run(t, repo, env3, "merge", "--no-ff", "-qm", "R0002: land merged done", "land-r0002")

	// Cross-root relocation commit moving a done/ item from z-nile/.tracker/ to .trackers/z-nile/ preserves its original done/ timestamp.
	wantTime4 := "2026-11-15T06:00:00Z"
	wantParsed4, _ := time.Parse(time.RFC3339, wantTime4)
	wantSec4 := float64(wantParsed4.Unix())
	env4 := gittest.Env(t, "GIT_AUTHOR_DATE="+wantTime4, "GIT_COMMITTER_DATE="+wantTime4)
	write("z-nile/.tracker/issues/done/c0005/c0005.md", "---\nid: c0005\ntype: chore\ntitle: Relocated done issue\nslug: relocated-done\ntributary: ui\ndesign: ready\ncreated: 2026-11-01\nidea: challenged\nrisk: easy\nsize: 10\nstatus: done\n---\n\n# c0005\n")
	gittest.Run(t, repo, env4, "add", "-A")
	gittest.Run(t, repo, env4, "commit", "-qm", "tracker: legacy done c0005")
	wantTime5 := "2026-11-20T09:00:00Z"
	env5 := gittest.Env(t, "GIT_AUTHOR_DATE="+wantTime5, "GIT_COMMITTER_DATE="+wantTime5)
	if err := os.RemoveAll(filepath.Join(repo, "z-nile", ".tracker", "issues", "done", "c0005")); err != nil {
		t.Fatal(err)
	}
	write(".trackers/z-nile/issues/done/c0005/c0005.md", "---\nid: c0005\ntype: chore\ntitle: Relocated done issue\nslug: relocated-done\ntributary: ui\ndesign: ready\ncreated: 2026-11-01\nidea: challenged\nrisk: easy\nsize: 10\nstatus: done\n---\n\n# c0005\n")
	gittest.Run(t, repo, env5, "add", "-A")
	gittest.Run(t, repo, env5, "commit", "-qm", "tracker: relocate done c0005")
	gittest.Run(t, repo, env5, "push", "-q", "-u", "origin", "main")

	idxFresh := New(Config{
		RepoRoot: repo,
		Bus:      &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env5},
		Env:      env5,
	})
	body3, _, ok := idxFresh.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON (merge+relocate) returned ok=false")
	}
	got3 := parseUnits(body3)
	if got3["R0002"] == nil || *got3["R0002"] != wantSec3 {
		t.Fatalf("merged done raft R0002 since = %v, want %v", got3["R0002"], wantSec3)
	}
	if got3["c0004"] == nil || *got3["c0004"] != wantSec3 {
		t.Fatalf("merged done issue c0004 since = %v, want %v", got3["c0004"], wantSec3)
	}
	if got3["c0005"] == nil || *got3["c0005"] != wantSec4 {
		t.Fatalf("relocated done issue c0005 since = %v, want original %v", got3["c0005"], wantSec4)
	}

	// Undated done item with empty DoneAt leaves Since nil.
	snap := &Snapshot{
		Items: map[string]*IndexedItem{
			"c0003": {ID: "c0003", Kind: "issue", Where: "done", DocExists: true},
		},
		DoneAt: map[string]float64{},
	}
	finalizeGraphAndAudit(snap)
	if snap.Items["c0003"].Since != nil {
		t.Fatalf("undated done issue c0003 got non-nil Since: %v", *snap.Items["c0003"].Since)
	}
}

func TestUnitsDesignStageAndOpenHumanParity(t *testing.T) {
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
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\ntitle = \"UI\"\n")
	write(".trackers/z-nile/issues/c0050/c0050.md", "---\nid: c0050\ntype: chore\ntitle: Open rulings and questions\nslug: open-rulings\ntributary: ui\ndesign: reviewed\ncreated: 2026-12-20\nstatus: new\n---\n\n# c0050\n\n## Problem\nNeeds ruling.\n\n## Open to the human\n- F1: Should retries back off exponentially?\n- JC1: What timeout should apply?\n- F2: Already ruled.\n  Ruled (user, 2026-12-20): keep default\n")
	write(".trackers/z-nile/issues/c0050/questions.md", "# Questions\n\n1. Which default?\n")
	write(".trackers/z-nile/issues/c0051/c0051.md", "---\nid: c0051\ntype: chore\ntitle: Ready design\nslug: ready-design\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# c0051\n\n## Problem\nReady.\n")
	write(".trackers/z-nile/issues/done/c0052/c0052.md", "---\nid: c0052\ntype: chore\ntitle: Done item\nslug: done-item\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: done\n---\n\n# c0052\n\n## Open to the human\n- Legacy unruled note\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed design_stage and open_human items")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	idx := New(Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}, Env: env})
	body, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned ok=false")
	}
	var envJSON struct {
		Facts struct {
			Units []struct {
				ID           string   `json:"id"`
				DesignStage  string   `json:"design_stage"`
				HasQuestions bool     `json:"has_questions"`
				HasOpenHuman bool     `json:"has_open_human"`
				OpenHuman    []string `json:"open_human"`
			} `json:"units"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(body, &envJSON); err != nil {
		t.Fatal(err)
	}
	got := map[string]struct {
		DesignStage  string
		HasQuestions bool
		HasOpenHuman bool
		OpenHuman    []string
	}{}
	for _, u := range envJSON.Facts.Units {
		got[u.ID] = struct {
			DesignStage  string
			HasQuestions bool
			HasOpenHuman bool
			OpenHuman    []string
		}{u.DesignStage, u.HasQuestions, u.HasOpenHuman, u.OpenHuman}
	}
	u50 := got["c0050"]
	if u50.DesignStage != "reviewed" || !u50.HasQuestions || !u50.HasOpenHuman || len(u50.OpenHuman) != 2 {
		t.Fatalf("c0050 = %+v", u50)
	}
	u51 := got["c0051"]
	if u51.DesignStage != "ready" || u51.HasQuestions || u51.HasOpenHuman || len(u51.OpenHuman) != 0 {
		t.Fatalf("c0051 = %+v", u51)
	}
	u52 := got["c0052"]
	if u52.DesignStage != "" || u52.HasQuestions || u52.HasOpenHuman || len(u52.OpenHuman) != 0 {
		t.Fatalf("done c0052 should omit open-only fields: %+v", u52)
	}
}

func TestItemJSONReturnsUnclippedTabsData(t *testing.T) {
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
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\ntitle = \"UI\"\n")
	write(".trackers/z-nile/issues/c0060/c0060.md", "---\nid: c0060\ntype: chore\ntitle: Full reader check\nslug: full-reader-check\ntributary: ui\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# c0060\n\n## Problem\nFull unclipped problem.\n\n## Solution\nFull unclipped solution.\n\n## Design\n### Architecture\nDetailed architecture prose.\n\n## Acceptance criteria\n- AC1 passes.\n\n## Test plan\nRun check.sh.\n")
	write(".trackers/z-nile/issues/c0060/check.sh", "#!/usr/bin/env bash\ncheck \"ac1\" true\n")
	write(".trackers/z-nile/issues/c0060/acceptance/ac1.spec.luau", "describe('ac1', function() end)\n")
	write(".trackers/z-nile/issues/c0060/idea-review-001.md", "# Idea review\n\nVerdict: pass\n")
	write(".trackers/z-nile/issues/done/c0061/c0061.md", "---\nid: c0061\ntype: chore\ntitle: Done reader check\nslug: done-reader-check\ntributary: ui\ndesign: ready\ncreated: 2026-12-19\nstatus: done\n---\n\n# c0061\n\n## Problem\nDone problem text.\n\n## Solution\nDone solution text.\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed item reader fixtures")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	idx := New(Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}, Env: env})
	body, etag, ok := idx.ItemJSON(ctx, "c0060")
	if !ok || etag == "" {
		t.Fatalf("ItemJSON(c0060) failed: ok=%v etag=%q", ok, etag)
	}
	var env60 struct {
		State string `json:"state"`
		Item  struct {
			ID       string `json:"id"`
			Problem  string `json:"problem"`
			Solution string `json:"solution"`
			CheckSh  string `json:"check_sh"`
			Design   []struct {
				Heading string `json:"heading"`
				Text    string `json:"text"`
			} `json:"design"`
			Extra []struct {
				Heading string `json:"heading"`
				Text    string `json:"text"`
			} `json:"extra"`
			Specs []struct {
				Name string `json:"name"`
				Text string `json:"text"`
			} `json:"specs"`
			Reviews []struct {
				Name    string `json:"name"`
				Verdict string `json:"verdict"`
			} `json:"reviews"`
		} `json:"item"`
	}
	if err := json.Unmarshal(body, &env60); err != nil {
		t.Fatal(err)
	}
	if env60.State != "ok" || env60.Item.ID != "c0060" || !strings.Contains(env60.Item.CheckSh, `check "ac1" true`) {
		t.Fatalf("unexpected c0060 item: %+v", env60)
	}
	if len(env60.Item.Design) == 0 || len(env60.Item.Extra) < 2 || len(env60.Item.Specs) != 1 || len(env60.Item.Reviews) != 1 {
		t.Fatalf("missing sections/specs/reviews: design=%d extra=%d specs=%d reviews=%d", len(env60.Item.Design), len(env60.Item.Extra), len(env60.Item.Specs), len(env60.Item.Reviews))
	}

	// Done item parses DocText on demand too.
	body61, _, ok61 := idx.ItemJSON(ctx, "c0061")
	if !ok61 || !strings.Contains(string(body61), "Done problem text.") {
		t.Fatalf("done item c0061 failed: ok=%v body=%s", ok61, string(body61))
	}
	// Invalid ID fails closed.
	if _, _, okBad := idx.ItemJSON(ctx, "../bad"); okBad {
		t.Fatal("invalid ID returned ok=true")
	}
}

func TestItemJSONIncludesGoAndNodeSpecsExcludesWatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\ntitle = \"UI\"\n")
	writeFile(".trackers/z-nile/issues/f0070/f0070.md", "---\nid: f0070\ntype: feature\ntitle: Multi-lang specs\nslug: multi-lang-specs\ntributary: ui\ndesign: ready\ncreated: 2026-12-21\nstatus: prepared\n---\n\n# f0070\n\n## Problem\n- Test specs.\n")
	writeFile(".trackers/z-nile/issues/f0070/acceptance/api_test.go", "package web_test\nfunc TestAPI() {}\n")
	writeFile(".trackers/z-nile/issues/f0070/acceptance/ui.test.mjs", "import test from 'node:test';\n")
	writeFile(".trackers/z-nile/issues/f0070/acceptance/watch.txt", "z-nile/app/live.js\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-q", "-m", "seed f0070")
	gittest.Run(t, repo, env, "push", "-q", "origin", "main")

	idx := New(Config{RepoRoot: repo})
	body, _, ok := idx.ItemJSON(ctx, "f0070")
	if !ok {
		t.Fatal("ItemJSON(f0070) returned ok=false")
	}
	var out struct {
		Item struct {
			Specs []struct {
				Name string `json:"name"`
			} `json:"specs"`
		} `json:"item"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(out.Item.Specs))
	for _, s := range out.Item.Specs {
		got = append(got, s.Name)
	}
	if len(got) != 2 || got[0] != "api_test.go" || got[1] != "ui.test.mjs" {
		t.Fatalf("ItemJSON(f0070) specs = %v, want [api_test.go ui.test.mjs] (excluding watch.txt)", got)
	}
	snap, _, err := idx.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Items["f0070"].AcceptanceSpecs) != 0 {
		t.Fatalf("AcceptanceSpecs (approval-hash parity) unexpectedly includes non-.spec.luau files: %v", snap.Items["f0070"].AcceptanceSpecs)
	}
}

func TestItemJSONServesRaftTheme(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	writeFile := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFile(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")
	writeFile(".trackers/z-nile/rafts/R0080/R0080.md", "---\nid: R0080\ntype: feature\ntitle: Theme raft\nslug: theme-raft\nissues: [f0081]\ntributary: ui\ndesign: ready\ncreated: 2026-12-21\nstatus: prepared\n---\n\n# R0080\r\n\r\n## Theme\r\nRaft theme body text.\r\n\r\n## Order & dependencies\r\nf0081\r\n")
	writeFile(".trackers/z-nile/issues/f0081/f0081.md", "---\nid: f0081\ntype: feature\ntitle: Theme child\nslug: theme-child\nraft: R0080\ntributary: ui\ndesign: ready\ncreated: 2026-12-21\nstatus: prepared\n---\n\n# f0081\n\n## Problem\nP\n\n## Theme\nIgnored on issue.\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-q", "-m", "seed R0080")
	gittest.Run(t, repo, env, "push", "-q", "origin", "main")

	idx := New(Config{RepoRoot: repo})
	rb, _, ok := idx.ItemJSON(ctx, "R0080")
	if !ok {
		t.Fatal("ItemJSON(R0080) returned ok=false")
	}
	var rEnv struct {
		Item map[string]any `json:"item"`
	}
	if err := json.Unmarshal(rb, &rEnv); err != nil {
		t.Fatal(err)
	}
	if got, _ := rEnv.Item["theme"].(string); got != "Raft theme body text." {
		t.Fatalf("R0080 theme = %q, want %q", got, "Raft theme body text.")
	}
	ib, _, ok := idx.ItemJSON(ctx, "f0081")
	if !ok {
		t.Fatal("ItemJSON(f0081) returned ok=false")
	}
	var iEnv struct {
		Item map[string]any `json:"item"`
	}
	if err := json.Unmarshal(ib, &iEnv); err != nil {
		t.Fatal(err)
	}
	if _, has := iEnv.Item["theme"]; has {
		t.Fatalf("f0081 unexpectedly carries theme key: %v", iEnv.Item["theme"])
	}
	if got := extractSection("", "Theme"); got != "" {
		t.Fatalf("extractSection empty doc = %q, want empty", got)
	}
	if got := extractSection("## Theme\nBody", ""); got != "" {
		t.Fatalf("extractSection empty heading = %q, want empty", got)
	}
	if got := extractSection("## Other\nBody", "Theme"); got != "" {
		t.Fatalf("extractSection missing heading = %q, want empty", got)
	}
}
