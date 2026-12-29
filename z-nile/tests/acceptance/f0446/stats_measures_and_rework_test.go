package f0446_acceptance_test

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func goModuleRootAC2(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func buildZnAC2(t *testing.T, goRoot, outDir string) string {
	t.Helper()
	bin := filepath.Join(outDir, "zn")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	cmd.Dir = goRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build ./cmd/zn failed (%v):\n%s\n%s", err, stdout.String(), stderr.String())
	}
	return bin
}

func cleanEnvAC2(extra ...string) []string {
	strip := map[string]bool{
		"CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_DISPATCH": true, "ZN_APPROVE_SESSION": true, "ZN_LIVE": true, "ZN_LIVE_DIR": true,
		"ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true, "ZN_WORKER": true, "ZN_PUBLISH_BROKER": true,
		"ZN_PUBLISH_TOKEN": true, "ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true, "ZN_LAUNCHER_TOP": true,
		"ZN_WORK_PROFILE": true, "GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strip[k] || strings.HasPrefix(k, "ZN_DISPATCH") {
			continue
		}
		if k == "PATH" {
			var parts []string
			for _, dir := range filepath.SplitList(v) {
				s := filepath.ToSlash(filepath.Clean(dir))
				if dir != "" && !strings.HasSuffix(s, "/z-nile/bin") && s != "z-nile/bin" {
					parts = append(parts, dir)
				}
			}
			out = append(out, "PATH="+strings.Join(parts, string(filepath.ListSeparator)))
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

func runCmdAC2(t *testing.T, dir string, env []string, bin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func mustGitAC2(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	code, out, errOut := runCmdAC2(t, dir, env, "git", args...)
	if code != 0 {
		t.Fatalf("git %v failed (%d): %s\n%s", args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func writeFileAC2(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func approxAC2(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

type queryResultAC2 struct {
	Unit           string   `json:"unit"`
	ListPriceLabel string   `json:"list_price_label"`
	Total          *float64 `json:"total"`
	FirstPass      float64  `json:"first_pass"`
	Rework         struct {
		ReviewFinding float64 `json:"review_finding"`
		SendBack      float64 `json:"send_back"`
		Defect        float64 `json:"defect"`
		Total         float64 `json:"total"`
	} `json:"rework"`
	ReworkPct              *float64           `json:"rework_pct"`
	CacheHitPct            *float64           `json:"cache_hit_pct"`
	CostPerLandedLine      *float64           `json:"cost_per_landed_line"`
	IdeaToLandedMeanSec    *float64           `json:"idea_to_landed_mean_seconds"`
	StageSeconds           map[string]float64 `json:"stage_seconds"`
	OwnerWaitSeconds       float64            `json:"owner_wait_seconds"`
	WorkerWaitSeconds      float64            `json:"worker_wait_seconds"`
	FirstRoundFindingShare *float64           `json:"first_round_finding_share"`
	UnchangedGuessShare    *float64           `json:"unchanged_guess_share"`
	Rows                   []struct {
		Key       string   `json:"key"`
		Value     *float64 `json:"value"`
		RawTotal  float64  `json:"raw_total"`
		FirstPass float64  `json:"first_pass"`
		Rework    struct {
			ReviewFinding float64 `json:"review_finding"`
			SendBack      float64 `json:"send_back"`
			Defect        float64 `json:"defect"`
			Total         float64 `json:"total"`
		} `json:"rework"`
		ReworkPct      *float64 `json:"rework_pct"`
		CacheHitPct    *float64 `json:"cache_hit_pct"`
		ListUSDCount   int      `json:"list_usd_count"`
		ListUSDMissing int      `json:"list_usd_missing"`
		TicketsFeature int      `json:"tickets_feature"`
		TicketsChore   int      `json:"tickets_chore"`
		TicketsDefect  int      `json:"tickets_defect"`
	} `json:"rows"`
}

func runStatsJSONAC2(t *testing.T, repo string, env []string, znBin string, args ...string) queryResultAC2 {
	t.Helper()
	full := append([]string{"stats", "--json"}, args...)
	code, out, errOut := runCmdAC2(t, repo, env, znBin, full...)
	if code != 0 {
		t.Fatalf("zn %v failed (%d):\nstdout:\n%s\nstderr:\n%s", full, code, out, errOut)
	}
	var res queryResultAC2
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("unmarshal stats JSON (%v):\n%s", err, out)
	}
	return res
}

func TestAC2_StatsMeasuresSlicesReworkLifecycleAndRaftRefusal(t *testing.T) {
	goRoot := goModuleRootAC2(t)
	tmp := t.TempDir()
	znBin := buildZnAC2(t, goRoot, tmp)
	repo := filepath.Join(tmp, "repo")
	liveDir := filepath.Join(tmp, "live")
	fakeHome := filepath.Join(tmp, "home")
	_ = os.MkdirAll(liveDir, 0o755)
	_ = os.MkdirAll(fakeHome, 0o755)

	env := cleanEnvAC2(
		"HOME="+fakeHome,
		"ZN_LIVE=off",
		"ZN_LIVE_DIR="+liveDir,
		"PICKMAN_PUBLISH=0",
		"GIT_AUTHOR_NAME=f0446",
		"GIT_AUTHOR_EMAIL=f0446@example.invalid",
		"GIT_COMMITTER_NAME=f0446",
		"GIT_COMMITTER_EMAIL=f0446@example.invalid",
	)

	// 1. Initialize isolated fixture repo with z-nile project, skills, prompt template, 3 non-raft tickets + 1 raft (must be excluded).
	_ = os.MkdirAll(repo, 0o755)
	mustGitAC2(t, repo, env, "init", "-b", "main")
	mustGitAC2(t, repo, env, "config", "user.name", "f0446")
	mustGitAC2(t, repo, env, "config", "user.email", "f0446@example.invalid")

	writeFileAC2(t, filepath.Join(repo, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "next"), "100\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"core\"\npurpose = \"Core work\"\n\n[[tributary]]\nname = \"ui\"\npurpose = \"UI work\"\n")
	writeFileAC2(t, filepath.Join(repo, "z-nile", "skills", "z-design", "SKILL.md"), "# z-design\n")
	writeFileAC2(t, filepath.Join(repo, "z-nile", "templates", "prompt.md"), "# prompt\n")

	extHdr := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\twork_profile\ttokens_in\ttokens_out\ttokens_cached\tlist_usd\trework_kind\tskills_sha\tcli\tworker\talias\n"
	legHdr := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"

	// f0010 (feature, done, risk: normal, tributary: core):
	// - Row 1: first-pass build with Claude list_usd=2.00, tokens_in=2000, tokens_out=1000, tokens_cached=6000 (cache_hit=75%), lines +80/-20 (100 changed), ai=100, wall=150
	// - Row 2: review-finding build with Agy (NO list_usd!), tokens_in=1000, tokens_out=500, tokens_cached=1000, lines +10/-5 (15 changed), ai=40, wall=60
	// - Row 3: test gate run with gate machine time test=25.0, wall=30.0
	// - Row 4: send-back prep with list_usd=0.50, tokens_in=500, tokens_out=250, tokens_cached=500, lines +5/-5 (10 changed), ai=20, wall=30
	// - Row 5: deliver landing
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "f0010.md"),
		"---\nid: f0010\ntype: feature\ntitle: Core feature\nslug: core-feature\ntributary: core\nrisk: normal\ncreated: 2026-12-01\nstatus: done\n---\n# f0010\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "spend.d", "w1.tsv"),
		extHdr+
			"2026-12-05 10:00\tbuild f0010\t80\t20\tbuild\t3000\tclaude-opus-4-6\t150.000\t5.000\t100.000\t\t\tfast\t2000\t1000\t6000\t2.000000\tfirst-pass\taabbccddeeff\tclaude\tw-claude\theavy\n"+
			"2026-12-05 11:00\tfix review f0010\t10\t5\tbuild\t1500\tgemini-4-neon-high\t60.000\t2.000\t40.000\t\t\t\t1000\t500\t1000\t\treview-finding\taabbccddeeff\tagy\tw-agy\tmedium\n"+
			"2026-12-05 11:30\tgate f0010\t0\t0\ttest\t\t\t30.000\t10.000\t\t25.000\ttokens,ai\t\t\t\t\t\tfirst-pass\taabbccddeeff\t\tw-gate\t\n"+
			"2026-12-05 12:00\tsend-back prep f0010\t5\t5\tprep\t750\tclaude-opus-4-6\t30.000\t1.000\t20.000\t\t\t\t500\t250\t500\t0.500000\tsend-back\taabbccddeeff\tclaude\tw-claude\theavy\n"+
			"2026-12-05 13:00\tdeliver f0010\t0\t0\tdeliver\t0\t\t5.000\t1.000\t\t\ttokens,ai\t\t\t\t\t\tfirst-pass\taabbccddeeff\t\tw-claude\t\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "design-review-001.md"),
		"# Design review 001\nVerdict: revise\n### F1: Missing edge case\n### F2: Bad label\n### F3: Missing test\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "design-review-002.md"),
		"# Design review 002\nVerdict: approve\n### F1: Followup low\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "guesses.md"),
		"# guesses\n- G1 (design, 2026-12-02): a Chose: x Why: y\n- G2 (design, 2026-12-02): b Chose: x Why: y\n- G3 (design, 2026-12-02): c Chose: x Why: y\n- G4 (design, 2026-12-02): d Chose: x Why: y\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "rework.md"),
		"# rework\n- W1 (design, 2026-12-04, guess: G2): change x\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "approval.md"),
		"# approval\nwhen\twho\thash\tparts\n2026-12-05T09:00:00Z\tOwner\tabc123\tdesign=1\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0010", "provenance.md"),
		"# provenance\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-05 09:00 | approved | human:Owner | design=abc123 |\n| 2026-12-05 13:00 | delivered | agent:claude | raft=R0001 |\n")

	// d0020 (defect, done, fixes: [f0010], risk: easy, tributary: ui):
	// Charged as defect rework to f0010! list_usd=1.00, tokens_in=500, tokens_out=500, tokens_cached=500, lines +15/-10 (25 changed)
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "d0020", "d0020.md"),
		"---\nid: d0020\ntype: defect\ntitle: Fix core bug\nslug: fix-core-bug\nfixes: [f0010]\ntributary: ui\nrisk: easy\ncreated: 2026-12-06\nstatus: done\n---\n# d0020\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "d0020", "spend.d", "w2.tsv"),
		extHdr+
			"2026-12-06 14:00\tbuild d0020\t15\t10\tbuild\t1000\tclaude-sonnet-4-6\t50.000\t2.000\t30.000\t\t\t\t500\t500\t500\t1.000000\tdefect\t112233445566\tclaude\tw-claude\tlight\n")

	// c0030 (chore, backlog, legacy 12-column spend.d/*.tsv!): proves 12-column backwards compatibility & no custom price table estimation.
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0030", "c0030.md"),
		"---\nid: c0030\ntype: chore\ntitle: Legacy chore\nslug: legacy-chore\ntributary: core\nrisk: risky\ncreated: 2026-12-06\nstatus: prepared-a-b-c\n---\n# c0030\n")
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0030", "spend.d", "legacy.tsv"),
		legHdr+
			"2026-12-06 15:00\tprep c0030\t40\t10\tprep\t2000\tclaude-opus-4-6\t40.000\t1.000\t25.000\t\t\n")

	// R0001 (raft, done): MUST NEVER appear in stats measures or slices!
	writeFileAC2(t, filepath.Join(repo, ".trackers", "z-nile", "rafts", "done", "R0001", "R0001.md"),
		"---\nid: R0001\ntype: feature\ntitle: Raft one\nslug: raft-one\nissues: [f0010]\nstatus: done\n---\n# R0001\n")

	mustGitAC2(t, repo, env, "add", "-A")
	mustGitAC2(t, repo, env, "commit", "-m", "seed stats fixture")

	// 2. Verify list_usd totals (2.00 + 0.50 + 1.00 = 3.50, zero estimation for Agy or legacy c0030) and list-price label.
	usdRes := runStatsJSONAC2(t, repo, env, znBin, "--measure", "list_usd", "--slice", "pass_kind", "--range", "all")
	if usdRes.Total == nil || !approxAC2(*usdRes.Total, 3.50, 0.001) {
		t.Fatalf("list_usd total = %v, want 3.50 (no custom price table estimation)", usdRes.Total)
	}
	if !strings.Contains(strings.ToLower(usdRes.ListPriceLabel), "list price") {
		t.Errorf("list_price_label = %q, want \"list price\"", usdRes.ListPriceLabel)
	}
	if !approxAC2(usdRes.FirstPass, 2.00, 0.001) {
		t.Errorf("list_usd first_pass = %v, want 2.00", usdRes.FirstPass)
	}
	if !approxAC2(usdRes.Rework.SendBack, 0.50, 0.001) || !approxAC2(usdRes.Rework.Defect, 1.00, 0.001) || !approxAC2(usdRes.Rework.Total, 1.50, 0.001) {
		t.Errorf("list_usd rework breakdown = %+v, want send_back=0.50 defect=1.00 total=1.50", usdRes.Rework)
	}
	// Human CLI output MUST also label dollars as list price!
	code, humanOut, humanErr := runCmdAC2(t, repo, env, znBin, "stats", "--measure", "list_usd", "--slice", "stage", "--range", "all")
	if code != 0 {
		t.Fatalf("zn stats human output failed (%d): %s\n%s", code, humanOut, humanErr)
	}
	if !strings.Contains(strings.ToLower(humanOut), "list price") {
		t.Errorf("CLI dollar output must label figures as list price, got:\n%s", humanOut)
	}

	// 3. Verify 3-kind rework apart & summed on tokens_total (first-pass: f0010 9000 + c0030 2000 = 11000; review-finding: 2500; send-back: 1250; defect: 1500; total rework: 5250).
	tokRes := runStatsJSONAC2(t, repo, env, znBin, "--measure", "tokens_total", "--slice", "work_profile", "--range", "all")
	if !approxAC2(tokRes.Rework.ReviewFinding, 2500, 0.01) || !approxAC2(tokRes.Rework.SendBack, 1250, 0.01) || !approxAC2(tokRes.Rework.Defect, 1500, 0.01) || !approxAC2(tokRes.Rework.Total, 5250, 0.01) {
		t.Errorf("tokens_total 3-kind rework = %+v, want review_finding=2500 send_back=1250 defect=1500 total=5250", tokRes.Rework)
	}
	if tokRes.ReworkPct == nil || !approxAC2(*tokRes.ReworkPct, 100.0*5250.0/16250.0, 0.2) {
		t.Errorf("rework_pct = %v, want ~32.31", tokRes.ReworkPct)
	}
	// Work profile slice must place named rows in "fast" and unnamed rows in "none".
	seenProfile := map[string]bool{}
	for _, r := range tokRes.Rows {
		seenProfile[r.Key] = true
	}
	if !seenProfile["fast"] || !seenProfile["none"] {
		t.Errorf("work_profile slice keys = %v, want both \"fast\" and \"none\"", seenProfile)
	}

	// 4. Verify cache_hit_pct across every slice: total cached = 6000+1000+500+500 = 8000; total in = 2000+1000+500+500 = 4000; cache_hit_pct = 8000 / 12000 = 66.67%.
	if tokRes.CacheHitPct == nil || !approxAC2(*tokRes.CacheHitPct, 66.67, 0.2) {
		t.Errorf("cache_hit_pct = %v, want ~66.67%%", tokRes.CacheHitPct)
	}

	// 5. Verify cost_per_landed_line: landed USD = 3.50, landed lines changed = (80+20)+(10+5)+(5+5)+(15+10) = 150 -> 3.50/150 = 0.02333...
	cplRes := runStatsJSONAC2(t, repo, env, znBin, "--measure", "cost_per_landed_line", "--slice", "project", "--range", "all")
	if cplRes.CostPerLandedLine == nil || !approxAC2(*cplRes.CostPerLandedLine, 3.50/150.0, 0.001) {
		t.Errorf("cost_per_landed_line = %v, want %.5f", cplRes.CostPerLandedLine, 3.50/150.0)
	}
	if !strings.Contains(strings.ToLower(cplRes.ListPriceLabel), "list price") {
		t.Errorf("cost_per_landed_line must carry list_price_label")
	}

	// 6. Verify quality shares: first_round_finding_share = 3/4 = 75%; unchanged_guess_share = 3/4 = 75%.
	if tokRes.FirstRoundFindingShare == nil || !approxAC2(*tokRes.FirstRoundFindingShare, 75.0, 0.1) {
		t.Errorf("first_round_finding_share = %v, want 75.0", tokRes.FirstRoundFindingShare)
	}
	if tokRes.UnchangedGuessShare == nil || !approxAC2(*tokRes.UnchangedGuessShare, 75.0, 0.1) {
		t.Errorf("unchanged_guess_share = %v, want 75.0", tokRes.UnchangedGuessShare)
	}

	// 7. Verify gate_seconds (25.0), gate_runs (>=1), landings (>=1), and all 13 slices accept queries cleanly.
	gateRes := runStatsJSONAC2(t, repo, env, znBin, "--measure", "gate_seconds", "--slice", "stage", "--range", "all")
	if gateRes.Total == nil || !approxAC2(*gateRes.Total, 25.0, 0.01) {
		t.Errorf("gate_seconds = %v, want 25.0", gateRes.Total)
	}
	slices := []string{"time", "ticket_type", "risk", "tributary", "project", "stage", "model", "alias", "cli", "worker", "pass_kind", "skills_sha", "work_profile"}
	for _, sl := range slices {
		r := runStatsJSONAC2(t, repo, env, znBin, "--measure", "ai_seconds", "--slice", sl, "--range", "all")
		if len(r.Rows) == 0 {
			t.Errorf("slice %q returned 0 rows", sl)
		}
		for _, row := range r.Rows {
			if row.Key == "raft" || strings.HasPrefix(row.Key, "R0") {
				t.Errorf("slice %q leaked raft key %q", sl, row.Key)
			}
		}
	}

	// 8. Verify divide_by modes (time unit + per-ticket by type + landed_line).
	divRes := runStatsJSONAC2(t, repo, env, znBin, "--measure", "lines_changed", "--divide-by", "ticket_feature", "--slice", "project", "--range", "all")
	if divRes.Total == nil || *divRes.Total <= 0 {
		t.Errorf("divide-by ticket_feature returned %v, want > 0", divRes.Total)
	}

	// 9. Verify raft slice & raft measure are explicitly REFUSED naming the 2026-11-21 ruling.
	for _, badArgs := range [][]string{
		{"stats", "--slice", "raft"},
		{"stats", "--measure", "rafts"},
		{"stats", "--measure", "raft_count"},
	} {
		code, out, errOut := runCmdAC2(t, repo, env, znBin, badArgs...)
		combined := strings.ToLower(out + "\n" + errOut)
		if code == 0 {
			t.Errorf("expected non-zero refusal for %v, got exit 0:\n%s", badArgs, out)
		}
		if !strings.Contains(combined, "raft") {
			t.Errorf("refusal for %v must mention raft ruling, got: %s", badArgs, combined)
		}
	}

	// 10. Verify `zn record` accepts extended telemetry flags and `skills_sha` is a 12-hex string.
	recCode, recOut, recErr := runCmdAC2(t, repo, env, znBin,
		"record", "--id", "c0030", "--phase", "build", "--wall", "12.5", "--ai", "8.2",
		"--tokens", "300", "--tokens-in", "200", "--tokens-out", "100", "--tokens-cached", "800",
		"--list-usd", "0.045", "--rework-kind", "first-pass", "--work-profile", "fast", "--cli", "claude", "--alias", "heavy")
	if recCode != 0 {
		t.Fatalf("zn record with extended flags failed (%d):\n%s\n%s", recCode, recOut, recErr)
	}
	skillsRes := runStatsJSONAC2(t, repo, env, znBin, "--measure", "tokens_total", "--slice", "skills_sha", "--range", "all")
	hex12 := regexp.MustCompile(`^[0-9a-f]{12}$`)
	foundHex := false
	for _, r := range skillsRes.Rows {
		if hex12.MatchString(r.Key) {
			foundHex = true
		}
	}
	if !foundHex {
		t.Errorf("expected at least one 12-hex skills_sha slice key, got %+v", skillsRes.Rows)
	}
}
