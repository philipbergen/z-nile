package guardutil_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
)

func TestIDsCounterAndMap(t *testing.T) {
	t.Parallel()
	if s, ok := guardutil.SpaceOf("c0547"); !ok || s != "issue" {
		t.Fatalf("SpaceOf(c0547) = (%q, %v)", s, ok)
	}
	if s, ok := guardutil.SpaceOf("R0267"); !ok || s != "raft" {
		t.Fatalf("SpaceOf(R0267) = (%q, %v)", s, ok)
	}
	if _, ok := guardutil.SpaceOf("x0001"); ok {
		t.Fatal("SpaceOf(x0001) should be false")
	}
	if n, ok := guardutil.NumberOf("c0547"); !ok || n != 547 {
		t.Fatalf("NumberOf(c0547) = (%d, %v)", n, ok)
	}
	if got := guardutil.Highest("issue", []string{"c0010", "f0500", "R0999"}); got != 500 {
		t.Fatalf("Highest(issue) = %d, want 500", got)
	}

	c, ok := guardutil.ParseCounter("issue 12 alpha-beta-gamma\nraft 3 delta-echo\n")
	if !ok || c.Issue != 12 || c.Raft != 3 {
		t.Fatalf("ParseCounter valid = (%+v, %v)", c, ok)
	}
	if _, ok := guardutil.ParseCounter("issue 0 alpha\nraft 1 beta\n"); ok {
		t.Fatal("ParseCounter should reject zero")
	}
	if _, ok := guardutil.ParseCounter("issue 1 bad--phrase\nraft 1 ok\n"); ok {
		t.Fatal("ParseCounter should reject double hyphen phrase")
	}

	m, ok := guardutil.ParseMap("# header\nc0010 c0001\nf0020 f0020\n")
	if !ok || m["c0010"] != "c0001" || m["f0020"] != "f0020" {
		t.Fatalf("ParseMap valid = (%v, %v)", m, ok)
	}
	ren := guardutil.RenamedIn(m)
	if !ren["c0010"] || !ren["c0001"] || ren["f0020"] {
		t.Fatalf("RenamedIn = %v", ren)
	}
	if _, ok := guardutil.ParseMap("c0010 f0001\n"); ok {
		t.Fatal("ParseMap should reject prefix change")
	}
}

func TestTrailPureFunctions(t *testing.T) {
	t.Parallel()
	if !guardutil.IsDoc("c0010.md") || !guardutil.IsDoc("c0010-legacy.md") {
		t.Fatal("IsDoc should accept item docs")
	}
	for _, nonDoc := range []string{"spend.md", "harvest.md", "prompt.md", "trace.md", "approval.md", "guesses.md", "rework.md", "provenance.md", "staged.md", "design-review-001.md", "final-refute-002.md", "stream-review-c0010-001.md", "sub/c0010.md"} {
		if guardutil.IsDoc(nonDoc) {
			t.Errorf("IsDoc(%q) = true, want false", nonDoc)
		}
	}

	ids := guardutil.NamedIDs("tracker: new c0010, f0020; some title")
	if len(ids) != 2 || ids[0] != "c0010" || ids[1] != "f0020" {
		t.Fatalf("NamedIDs = %v", ids)
	}
	if got := guardutil.NamedIDs("tracker: new raft R0010 slug"); len(got) != 0 {
		t.Fatalf("NamedIDs raft = %v, want empty", got)
	}

	dirs := guardutil.Dirs("issues", "c0010", []string{".trackers/z-nile"})
	log := strings.Join([]string{
		"@@aaaa111 200 edit c0010",
		"@AAlice",
		"@Ealice@example.invalid",
		"@Pbbbb222",
		"@T",
		"M\t.trackers/z-nile/issues/c0010/c0010.md",
		"@@bbbb222 100 tracker: new c0010 demo",
		"@AAlice",
		"@Ealice@example.invalid",
		"@P",
		"@T",
		"A\t.trackers/z-nile/issues/c0010/c0010.md",
	}, "\n") + "\n"
	commits := guardutil.ParseLog(log, dirs, guardutil.IsDoc)
	if len(commits) != 2 {
		t.Fatalf("ParseLog len = %d, want 2", len(commits))
	}
	lived, notes := guardutil.LifeOf(commits, "c0010", map[string]string{}, guardutil.IsDoc, nil)
	if len(lived) != 2 || len(notes) != 0 {
		t.Fatalf("LifeOf = (%d, %v)", len(lived), notes)
	}
	capCommit, isCap := guardutil.Capture(lived)
	if capCommit == nil || !isCap || capCommit.SHA != "bbbb222" {
		t.Fatalf("Capture = (%+v, %v)", capCommit, isCap)
	}
	if guardutil.Ambiguous(lived) {
		t.Fatal("Ambiguous should be false")
	}
}

func TestLayerGitPure(t *testing.T) {
	t.Parallel()
	l, ok := guardutil.ParseLayer("origin/R0267/1/c0547")
	if !ok || l.Raft != "R0267" || l.Position != 1 || l.Issue != "c0547" || l.Name != "R0267/1/c0547" {
		t.Fatalf("ParseLayer = (%+v, %v)", l, ok)
	}
	if _, ok := guardutil.ParseLayer("R0267/01/c0547"); ok {
		t.Fatal("ParseLayer should reject padded position")
	}
	if !guardutil.Owns("R0267/1/c0547", "R0267") || guardutil.Owns("R0268/1/c0547", "R0267") {
		t.Fatal("Owns mismatch")
	}
	if got := guardutil.FinishSubject("c0547", "Go\twave\na3"); got != "c0547: Go wave a3" {
		t.Fatalf("FinishSubject = %q", got)
	}
	if !guardutil.Finished(1, "c0547: Go wave a3", "abc", "abc", "c0547", "Go wave a3") {
		t.Fatal("Finished should be true")
	}
	rendered := guardutil.RenderStack("R0267", []guardutil.StackRow{
		{Position: 1, Name: "R0267/1/c0547", Issue: "c0547", State: "missing", SHA: "-"},
	})
	if rendered != "R0267\n1 R0267/1/c0547 c0547 missing -" {
		t.Fatalf("RenderStack = %q", rendered)
	}
	if !guardutil.IsPostFinishPath(".trackers/z-nile/rafts/active/R0267/staged.md", "R0267") {
		t.Fatal("IsPostFinishPath should accept staged.md directly under active raft dir")
	}
	for _, bad := range []string{
		".trackers/z-nile/rafts/active/R0999/staged.md",
		".trackers/z-nile/rafts/active/R0267/sub/staged.md",
		".trackers/z-nile/rafts/R0267/staged.md",
		".trackers/z-nile/rafts/active/R0267/notes.md",
	} {
		if guardutil.IsPostFinishPath(bad, "R0267") {
			t.Errorf("IsPostFinishPath(%q, R0267) = true, want false", bad)
		}
	}
}

func TestStagedMemberDirsFailsClosedOnBatchError(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	lsTree := "100644 blob " + strings.Repeat("a", 40) + "\t.trackers/z-nile/issues/active/c0010/c0010.md\x00"
	dirs, err := guardutil.StagedMemberDirs(context.Background(), missing, nil, "HEAD", lsTree, ".trackers/z-nile", "R0010")
	if err == nil {
		t.Fatalf("expected error from StagedMemberDirs on unreadable dir, got dirs=%v", dirs)
	}
	if len(dirs) != 0 {
		t.Fatalf("expected nil/empty dirs on error, got %v", dirs)
	}
}

func TestModelsAndConsentAndPreflight(t *testing.T) {
	t.Parallel()
	tomlText := `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }

[activities.idea]
max_tokens = 500000
all = "xlight"

[activities.idea-challenge]
max_tokens = 500000
all = "light"

[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"

[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"

[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"

[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"

[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"

[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"

[activities.approve]
max_tokens = 3000000
all = "heavy"

[rounds]
idea = 2
[rounds.design]
risky = 4
`
	layer, err := guardutil.Parse(tomlText, ".models.toml")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	layers := []guardutil.ModelsLayer{layer}
	spec, why := guardutil.ResolveActivity(layers, "claude", "design-review", "risky", "", "")
	if why != "" || spec == nil || spec.Model != "claude-fable-5-2" || spec.Context != 1000000 {
		t.Fatalf("ResolveActivity = (%+v, %q)", spec, why)
	}
	rounds, err := guardutil.ParseRounds(tomlText, ".models.toml")
	if err != nil || rounds["idea"] != 2 || rounds["design.risky"] != 4 {
		t.Fatalf("ParseRounds = (%v, %v)", rounds, err)
	}

	consentText := "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n2026-11-24T20:00:00Z\tPhilip\tagy\treview\tultra\tgemini-4-neon-high\tyes\n"
	rows, err := guardutil.ParseConsent(consentText, "model-consent.md")
	if err != nil || len(rows) != 1 || rows[0].Answer != "yes" {
		t.Fatalf("ParseConsent = (%+v, %v)", rows, err)
	}

	ids, err := guardutil.ParseCatalog("agy", "gemini-4-neon-high\tNeon High\ngemini-4-carbon-high\tCarbon High\n")
	if err != nil || len(ids) != 2 {
		t.Fatalf("ParseCatalog agy = (%v, %v)", ids, err)
	}

	tmp := t.TempDir()
	binPath := filepath.Join(tmp, "agy")
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\nprintf 'gemini-4-neon-high\\tNeon\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolved := guardutil.ResolveBin("agy", tmp)
	if resolved == "" {
		t.Fatal("ResolveBin failed to find fake agy")
	}
	probe := guardutil.ProbeCLI(context.Background(), "agy", resolved, []string{"PATH=" + tmp + ":/usr/bin:/bin"}, func(b string) string {
		return "blocked by guard"
	})
	if probe.GuardError != "blocked by guard" {
		t.Fatalf("ProbeCLI guard failed: %+v", probe)
	}
}

func TestSessionReadAgyAndCLIOf(t *testing.T) {
	t.Parallel()
	cliName, errMsg := guardutil.CLIOf("", map[string]string{"CLAUDE_CODE_SESSION_ID": "abc"})
	if errMsg != "" || cliName != "claude" {
		t.Fatalf("CLIOf = (%q, %q)", cliName, errMsg)
	}
	_, errMsg = guardutil.CLIOf("", map[string]string{
		"CLAUDE_CODE_SESSION_ID": "a",
		"GROK_SESSION_ID":        "b",
	})
	if !strings.Contains(errMsg, "are both set") {
		t.Fatalf("CLIOf clash = %q", errMsg)
	}

	tmp := t.TempDir()
	logDir := filepath.Join(tmp, "brain", "conv-1", ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	transcript := "{\"type\":\"PLANNER_RESPONSE\",\"status\":\"DONE\",\"model\":\"gemini-4-neon-high\",\"created_at\":\"2026-12-07T10:00:00Z\",\"input_tokens\":10,\"output_tokens\":20}\n"
	if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}
	m, why := guardutil.AgyModel(map[string]string{
		"ANTIGRAVITY_APP_DATA_DIR":    tmp,
		"ANTIGRAVITY_CONVERSATION_ID": "conv-1",
	})
	if why != "" || m != "gemini-4-neon-high" {
		t.Fatalf("AgyModel = (%q, %q)", m, why)
	}

	home := filepath.Join(tmp, "home")
	sessionDir := filepath.Join(home, ".grok", "agent-host", "sessions", "27e26b4e-1824-4d9f-ab8b-72610963018a")
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessionDir, "grok-session-model"), []byte("grok-4.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	agentEnv := map[string]string{
		"HOME":            home,
		"GROK_SESSION_ID": "27e26b4e-1824-4d9f-ab8b-72610963018a",
		"ZN_CLI":          "agent",
	}
	am, aw := guardutil.AgentModel(agentEnv)
	if aw != "" || am != "grok-4.7" {
		t.Fatalf("AgentModel = (%q, %q)", am, aw)
	}
	if !guardutil.DelegatingSession(agentEnv) {
		t.Fatal("DelegatingSession(agent) = false")
	}
	bad, badWhy := guardutil.AgentModel(map[string]string{"HOME": home, "GROK_SESSION_ID": "../x", "ZN_CLI": "agent"})
	if bad != "" || !strings.Contains(badWhy, "not a session id") {
		t.Fatalf("AgentModel bad id = (%q, %q)", bad, badWhy)
	}
}

func TestModelsDefaultDispatchTimeouts(t *testing.T) {
	t.Parallel()
	if guardutil.DefaultStallSeconds != 900 {
		t.Fatalf("DefaultStallSeconds = %d, want 900", guardutil.DefaultStallSeconds)
	}
	if guardutil.DefaultToolSeconds != 2400 {
		t.Fatalf("DefaultToolSeconds = %d, want 2400", guardutil.DefaultToolSeconds)
	}

	def := guardutil.SettingsOf(nil)
	if len(def.AutoMerge) != 0 || def.StallSeconds != 900 || def.ToolSeconds != 2400 {
		t.Fatalf("SettingsOf(nil) = %+v, want {AutoMerge:[], StallSeconds:900, ToolSeconds:2400}", def)
	}

	closer, err := guardutil.Parse("[dispatch]\nstall_seconds = 120\ntool_seconds = 600\n", "item/.models.toml")
	if err != nil {
		t.Fatalf("Parse closer failed: %v", err)
	}
	overridden := guardutil.SettingsOf([]guardutil.ModelsLayer{closer})
	if overridden.StallSeconds != 120 || overridden.ToolSeconds != 600 {
		t.Fatalf("SettingsOf(closer) = %+v, want StallSeconds=120 ToolSeconds=600", overridden)
	}
}

func TestFallbackSpecs(t *testing.T) {
	t.Parallel()
	const newShape = `
[dispatch]
stall_seconds = 120
tool_seconds = 240
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-4-neon" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
	layer, err := guardutil.Parse(newShape, ".models.toml")
	if err != nil {
		t.Fatalf("Parse new-shape: %v", err)
	}
	layers := []guardutil.ModelsLayer{layer}

	// Non-review activity: CLIs order skipping primary, excluding CLIs lacking alias (grok lacks heavy).
	got, err := guardutil.FallbackSpecs(layers, "agy", "design", "normal", nil)
	if err != nil {
		t.Fatalf("FallbackSpecs design: %v", err)
	}
	if len(got) != 3 || got[0].CLI != "claude" || got[1].CLI != "agent" || got[2].CLI != "kimi" {
		t.Fatalf("design fallbacks = %+v, want [claude, agent, kimi]", got)
	}

	// Review activity: non-same-model siblings precede same-model siblings while staying stable-ordered.
	rev, err := guardutil.FallbackSpecs(layers, "claude", "design-review", "normal", []string{"gemini-4-neon-high"})
	if err != nil {
		t.Fatalf("FallbackSpecs review: %v", err)
	}
	if len(rev) != 3 || rev[0].CLI != "kimi" || rev[0].SameAsAuthor || rev[1].CLI != "agy" || rev[1].SameAsAuthor || rev[2].CLI != "agent" || !rev[2].SameAsAuthor {
		t.Fatalf("review fallbacks = %+v, want [kimi(false), agy(false), agent(true)]", rev)
	}

	// Legacy shape: uses roles.<role>.fallbacks in declared order.
	const legacy = `
[fallback.kimi]
model = "kimi-code-k3.1-pro"
runtime = "kimi-cli"
[fallback.grok]
model = "grok-4.7"
runtime = "grok-cli"
[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "high"
fallbacks = ["kimi", "grok"]
`
	legLayer, err := guardutil.Parse(legacy, ".models.toml")
	if err != nil {
		t.Fatalf("Parse legacy: %v", err)
	}
	legGot, err := guardutil.FallbackSpecs([]guardutil.ModelsLayer{legLayer}, "claude", "design", "normal", nil)
	if err != nil {
		t.Fatalf("FallbackSpecs legacy: %v", err)
	}
	if len(legGot) != 2 || legGot[0].CLI != "kimi" || legGot[1].CLI != "grok" {
		t.Fatalf("legacy fallbacks = %+v, want [kimi, grok]", legGot)
	}
}

// f0619: auto_merge may name the run gate; any other gate is refused, naming the three it may hold.
func TestAutoMergeGates(t *testing.T) {
	t.Parallel()
	layer, err := guardutil.Parse("[dispatch]\nauto_merge = [\"prep\", \"raft\", \"run\"]\n", "t.models.toml")
	if err != nil {
		t.Fatalf("auto_merge naming run: %v", err)
	}
	if got, _ := layer.Settings["autoMerge"].([]string); strings.Join(got, ",") != "prep,raft,run" {
		t.Fatalf("auto_merge read as %v", layer.Settings["autoMerge"])
	}
	if _, err := guardutil.Parse("[dispatch]\nauto_merge = [\"deploy\"]\n", "t.models.toml"); err == nil || !strings.Contains(err.Error(), "may merge only prep, raft, run") {
		t.Fatalf("an unknown gate: %v", err)
	}
}

func TestClaudeProjectDir(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	home := filepath.Join(base, "home")

	now := time.Now().UTC().Truncate(time.Second)
	t1 := now.Add(-10 * time.Second).Format("2006-01-02T15:04:05.000Z")
	t2 := now.Format("2006-01-02T15:04:05.000Z")
	sinceISO := now.Add(-60 * time.Second).Format("2006-01-02T15:04:05.000Z")
	untilISO := now.Add(60 * time.Second).Format("2006-01-02T15:04:05.999Z")
	sinceUnix := now.Add(-60 * time.Second).Unix()
	untilUnix := now.Add(60 * time.Second).Unix()

	jsonl := `{"type":"assistant","timestamp":"` + t1 + `","message":{"id":"msg_1","model":"claude-test-dir","usage":{"input_tokens":40,"cache_creation_input_tokens":10,"output_tokens":50}}}` + "\n" +
		`{"type":"assistant","timestamp":"` + t2 + `","message":{"id":"msg_2","model":"claude-test-dir","usage":{"input_tokens":0,"cache_creation_input_tokens":0,"output_tokens":0}}}` + "\n"

	cases := []struct {
		name string
		cwd  string
	}{
		{name: "single trailing slash", cwd: filepath.Join(base, "repo_a", ".worktree", "item_one") + "/"},
		{name: "multiple trailing slashes", cwd: filepath.Join(base, "repo_b", ".worktree", "item_two") + "///"},
		{name: "underscore and space preserved", cwd: filepath.Join(base, "my repo_c", ".worktree", "task_three") + "/"},
		{name: "no trailing slash", cwd: filepath.Join(base, "repo_d", ".worktree", "item_four")},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			enc := strings.NewReplacer("/", "-", ".", "-").Replace(strings.TrimRight(tc.cwd, "/"))
			projDir := filepath.Join(home, ".claude", "projects", enc)
			if err := os.MkdirAll(projDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(projDir, "s1.jsonl"), []byte(jsonl), 0o644); err != nil {
				t.Fatal(err)
			}
			// Seed decoys for trailing '-', unmapped '.', and mapped '_' / ' '.
			decoyEncs := []string{
				enc + "-",
				strings.ReplaceAll(strings.TrimRight(tc.cwd, "/"), "/", "-"),
				strings.NewReplacer("/", "-", ".", "-", "_", "-").Replace(strings.TrimRight(tc.cwd, "/")),
			}
			if strings.Contains(tc.cwd, " ") {
				decoyEncs = append(decoyEncs, strings.NewReplacer("/", "-", ".", "-", " ", "-").Replace(strings.TrimRight(tc.cwd, "/")))
			}
			for _, decoy := range decoyEncs {
				if decoy == enc {
					continue
				}
				d := filepath.Join(home, ".claude", "projects", decoy)
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
				bad := `{"type":"assistant","timestamp":"` + t2 + `","message":{"id":"msg_bad","model":"claude-wrong","usage":{"input_tokens":9000,"cache_creation_input_tokens":0,"output_tokens":0}}}` + "\n"
				if err := os.WriteFile(filepath.Join(d, "s1.jsonl"), []byte(bad), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			env := map[string]string{
				"HOME":                   home,
				"CLAUDE_CODE_SESSION_ID": "s1",
			}
			span := guardutil.SessionSpan(tc.cwd, sinceISO, sinceUnix, untilISO, untilUnix, env, false, false, nil)
			if !span.HasTokens || span.Tokens != 100 || !span.HasAI || span.AI <= 0 || span.Model != "claude-test-dir" {
				t.Fatalf("SessionSpan(%q) = %+v, want tokens=100 ai>0 model=claude-test-dir", tc.cwd, span)
			}
			running := guardutil.SessionRunning(tc.cwd, env, false)
			if !running.HasTokens || running.Tokens != 100 || !running.HasAI || running.AI <= 0 || running.Model != "claude-test-dir" {
				t.Fatalf("SessionRunning(%q) = %+v, want tokens=100 ai>0 model=claude-test-dir", tc.cwd, running)
			}
		})
	}

	t.Run("empty and root cwd match nothing", func(t *testing.T) {
		t.Parallel()
		otherDir := filepath.Join(home, ".claude", "projects", "-some-other-project")
		if err := os.MkdirAll(otherDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(otherDir, "s1.jsonl"), []byte(jsonl), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".claude", "projects", "s1.jsonl"), []byte(jsonl), 0o644); err != nil {
			t.Fatal(err)
		}
		env := map[string]string{
			"HOME":                   home,
			"CLAUDE_CODE_SESSION_ID": "s1",
		}
		for _, emptyCwd := range []string{"", "/"} {
			span := guardutil.SessionSpan(emptyCwd, sinceISO, sinceUnix, untilISO, untilUnix, env, false, false, nil)
			if span.HasTokens || span.Tokens != 0 || span.HasAI || span.Model != "" {
				t.Fatalf("SessionSpan(%q) = %+v, want no tokens/ai/model", emptyCwd, span)
			}
			running := guardutil.SessionRunning(emptyCwd, env, false)
			if running.HasTokens || running.Tokens != 0 || running.HasAI || running.Model != "" {
				t.Fatalf("SessionRunning(%q) = %+v, want no tokens/ai/model", emptyCwd, running)
			}
		}
	})
}

func TestPostIssueFileAllowsExplainer(t *testing.T) {
	t.Parallel()
	if !guardutil.IsPostFinishPath(".trackers/z-nile/issues/active/f0339/explainer.html", "R0407") {
		t.Errorf("expected explainer.html to be allowed as a post-finish issue file")
	}
	if !guardutil.IsPostFinishPath(".trackers/z-nile/issues/active/f0744/decisions.md", "R0436") {
		t.Errorf("expected decisions.md to be allowed as a post-finish issue file")
	}
	if guardutil.IsDoc("decisions.md") {
		t.Errorf("expected decisions.md to be excluded from IsDoc")
	}
	if guardutil.IsPostFinishPath(".trackers/z-nile/issues/active/f0339/notes.md", "R0407") {
		t.Errorf("expected notes.md to be rejected as a post-finish issue file")
	}
}

func TestDispatchFallthroughAndFallbacks(t *testing.T) {
	t.Parallel()

	// Unset settings default Fallthrough=true and FallbacksSet=false.
	def := guardutil.SettingsOf(nil)
	if !def.Fallthrough || def.FallbacksSet || len(def.Fallbacks) != 0 {
		t.Fatalf("SettingsOf(nil) = %+v, want Fallthrough=true FallbacksSet=false", def)
	}

	// Explicit empty list sets FallbacksSet=true with len 0 (distinct from unset).
	emptyLayer, err := guardutil.Parse("[dispatch]\nfallbacks = []\n", ".models.toml")
	if err != nil {
		t.Fatalf("Parse empty fallbacks: %v", err)
	}
	es := guardutil.SettingsOf([]guardutil.ModelsLayer{emptyLayer})
	if !es.FallbacksSet || es.Fallbacks == nil || len(es.Fallbacks) != 0 {
		t.Fatalf("SettingsOf(empty) = %+v, want FallbacksSet=true len=0 non-nil", es)
	}

	// Unknown-key errors advertise fallthrough and fallbacks.
	if _, err := guardutil.Parse("[dispatch]\nunknown = 1\n", "a.toml"); err == nil ||
		!strings.Contains(err.Error(), "fallthrough, fallbacks") {
		t.Fatalf("dispatch unknown key err = %v", err)
	}
	if _, err := guardutil.Parse("[activities.design]\nunknown = 1\n", "a.toml"); err == nil ||
		!strings.Contains(err.Error(), "max_tokens, fallbacks or a level") {
		t.Fatalf("activity unknown key err = %v", err)
	}

	// Exact validation errors for dispatch.fallthrough and parseFallbackCLIs.
	for _, tc := range []struct {
		text, want string
	}{
		{"[dispatch]\nfallthrough = \"yes\"\n", "dispatch.fallthrough is a boolean (true or false)"},
		{"[dispatch]\nfallbacks = \"claude\"\n", "dispatch.fallbacks is a list of CLIs"},
		{"[dispatch]\nfallbacks = [42]\n", "dispatch.fallbacks names 42, which is not a supported CLI"},
		{"[dispatch]\nfallbacks = [\"claude\", \"claude\"]\n", "dispatch.fallbacks names claude twice"},
		{"[activities.code]\nfallbacks = \"agy\"\n", "activities.code.fallbacks is a list of CLIs"},
		{"[activities.code]\nfallbacks = [\"agy\", \"agy\"]\n", "activities.code.fallbacks names agy twice"},
		{"[activities.code]\nfallthrough = false\n", "activities.code.fallthrough is not max_tokens, fallbacks or a level"},
	} {
		_, err := guardutil.Parse(tc.text, "bad.toml")
		if err == nil || !strings.Contains(err.Error(), "bad.toml: "+tc.want) {
			t.Errorf("Parse(%q) err = %v, want substring %q", tc.text, err, "bad.toml: "+tc.want)
		}
	}

	// Closer layer setting only activities.code.fallbacks preserves max_tokens and levels,
	// and writer-backed activities (final-answer, trace, fix) inherit code's fallbacks.
	const base = `
[dispatch]
fallbacks = ["kimi"]
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.kimi]
light = { model = "kimi-code-k3.1-pro" }
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[activities.idea]
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
	rootLayer, err := guardutil.Parse(base, ".models.toml")
	if err != nil {
		t.Fatalf("Parse base: %v", err)
	}
	closerLayer, err := guardutil.Parse("[activities.code]\nfallbacks = [\"claude\", \"kimi\"]\n", "sub/.models.toml")
	if err != nil {
		t.Fatalf("Parse closer: %v", err)
	}
	layers := []guardutil.ModelsLayer{rootLayer, closerLayer}
	cfg, err := guardutil.Config(layers)
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if cfg.Activities["code"].MaxTokens != 5000 || !cfg.Activities["code"].FallbacksSet {
		t.Fatalf("merged code activity = %+v", cfg.Activities["code"])
	}
	for _, act := range []string{"code", "final-answer", "trace", "fix"} {
		got, err := guardutil.FallbackSpecsAt(layers, "agy", act, "normal", nil, 0)
		if err != nil {
			t.Fatalf("FallbackSpecsAt(%s): %v", act, err)
		}
		if len(got) != 2 || got[0].CLI != "claude" || got[1].CLI != "kimi" {
			t.Fatalf("FallbackSpecsAt(%s) = %+v, want [claude kimi]", act, got)
		}
	}
	// Mutating SettingsOf.Fallbacks does not mutate the parsed layer slice.
	orig := guardutil.SettingsOf(layers)
	orig.Fallbacks[0] = "mutated"
	if again := guardutil.SettingsOf(layers); again.Fallbacks[0] != "kimi" {
		t.Fatalf("SettingsOf returned aliased slice: %v", again.Fallbacks)
	}
}

func writeTestCatalogBin(t *testing.T, dir, name, countFile, stdout string, exitCode int) string {
	t.Helper()
	bin := filepath.Join(dir, name)
	qCount := "'" + strings.ReplaceAll(countFile, "'", "'\\''") + "'"
	qOut := "'" + strings.ReplaceAll(stdout, "'", "'\\''") + "'"
	rc := "0"
	if exitCode != 0 {
		rc = "1"
	}
	script := "#!/bin/sh\nprintf x >> " + qCount + "\nprintf '%s' " + qOut + "\nexit " + rc + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func testCatalogCount(t *testing.T, countFile string) int {
	t.Helper()
	data, err := os.ReadFile(countFile)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(data)
}

func testCatalogCacheFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

func rewriteCacheJSON(t *testing.T, path string, mutate func(map[string]any)) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	mutate(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPreflightCacheDirAndEnvRules(t *testing.T) {
	t.Parallel()
	const agyOut = "gemini-4-neon-high\tGemini 4 Neon (High)\n"
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	countFile := filepath.Join(tmp, "count")
	bin := writeTestCatalogBin(t, binDir, "agy", countFile, agyOut, 0)

	// XDG_CACHE_HOME takes precedence over HOME when ZN_MODEL_PREFLIGHT_CACHE_DIR is unset.
	xdg := filepath.Join(tmp, "xdg")
	home := filepath.Join(tmp, "home")
	xdgEnv := []string{"PATH=/usr/bin:/bin", "XDG_CACHE_HOME=" + xdg, "HOME=" + home}
	r := guardutil.ProbeCLI(context.Background(), "agy", bin, xdgEnv, nil)
	if !r.OK || r.Stdout != agyOut {
		t.Fatalf("XDG ProbeCLI = %+v", r)
	}
	if got := testCatalogCacheFiles(t, filepath.Join(xdg, "zn", "model-preflight")); len(got) != 1 {
		t.Fatalf("XDG cache files = %v, want 1", got)
	}
	if got := testCatalogCacheFiles(t, filepath.Join(home, ".cache", "zn", "model-preflight")); len(got) != 0 {
		t.Fatalf("HOME cache unexpectedly written when XDG_CACHE_HOME set: %v", got)
	}

	// HOME fallback when XDG_CACHE_HOME is empty or relative.
	homeEnv := []string{"PATH=/usr/bin:/bin", "XDG_CACHE_HOME=relative/xdg", "HOME=" + home}
	r = guardutil.ProbeCLI(context.Background(), "agy", bin, homeEnv, nil)
	if !r.OK {
		t.Fatalf("HOME fallback ProbeCLI = %+v", r)
	}
	if got := testCatalogCacheFiles(t, filepath.Join(home, ".cache", "zn", "model-preflight")); len(got) != 1 {
		t.Fatalf("HOME cache files = %v, want 1", got)
	}

	// Slash-only XDG_CACHE_HOME falls through to valid HOME instead of using relative "zn/model-preflight".
	slashXdgHome := filepath.Join(tmp, "slash-xdg-home")
	slashXdgEnv := []string{"PATH=/usr/bin:/bin", "XDG_CACHE_HOME=/", "HOME=" + slashXdgHome}
	r = guardutil.ProbeCLI(context.Background(), "agy", bin, slashXdgEnv, nil)
	if !r.OK {
		t.Fatalf("slash XDG fallback ProbeCLI = %+v", r)
	}
	if got := testCatalogCacheFiles(t, filepath.Join(slashXdgHome, ".cache", "zn", "model-preflight")); len(got) != 1 {
		t.Fatalf("slash XDG fallback HOME cache files = %v, want 1", got)
	}

	// Slash-only HOME disables caching and writes nothing relative to cwd.
	slashHomeCount := filepath.Join(tmp, "slash-home-count")
	slashHomeBin := writeTestCatalogBin(t, binDir, "agy-slash-home", slashHomeCount, agyOut, 0)
	slashHomeEnv := []string{"PATH=/usr/bin:/bin", "HOME=/"}
	if r := guardutil.ProbeCLI(context.Background(), "agy", slashHomeBin, slashHomeEnv, nil); !r.OK {
		t.Fatalf("slash HOME first call = %+v", r)
	}
	if r := guardutil.ProbeCLI(context.Background(), "agy", slashHomeBin, slashHomeEnv, nil); !r.OK {
		t.Fatalf("slash HOME second call = %+v", r)
	}
	if got := testCatalogCount(t, slashHomeCount); got != 2 {
		t.Fatalf("slash HOME invocations = %d, want 2 (slash-only HOME must disable caching)", got)
	}

	// Relative and slash-only ZN_MODEL_PREFLIGHT_CACHE_DIR fail closed to disabled caching.
	for _, tc := range []struct {
		name string
		val  string
	}{
		{"relative dir", "relative/cache"},
		{"slash only", "///"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := filepath.Join(tmp, strings.ReplaceAll(tc.name, " ", "_"))
			b := writeTestCatalogBin(t, binDir, "agy-"+strings.ReplaceAll(tc.name, " ", "_"), c, agyOut, 0)
			h := filepath.Join(tmp, "h-"+strings.ReplaceAll(tc.name, " ", "_"))
			env := []string{"PATH=/usr/bin:/bin", "HOME=" + h, "ZN_MODEL_PREFLIGHT_CACHE_DIR=" + tc.val}
			if r := guardutil.ProbeCLI(context.Background(), "agy", b, env, nil); !r.OK {
				t.Fatalf("first call = %+v", r)
			}
			if r := guardutil.ProbeCLI(context.Background(), "agy", b, env, nil); !r.OK {
				t.Fatalf("second call = %+v", r)
			}
			if got := testCatalogCount(t, c); got != 2 {
				t.Fatalf("invocations = %d, want 2 (invalid cache dir must disable caching)", got)
			}
			if got := testCatalogCacheFiles(t, filepath.Join(h, ".cache", "zn", "model-preflight")); len(got) != 0 {
				t.Fatalf("invalid override fell back to HOME cache: %v", got)
			}
		})
	}
}

func TestPreflightCacheSchemaAndSymlinkDir(t *testing.T) {
	t.Parallel()
	const agyOut = "gemini-4-neon-high\tGemini 4 Neon (High)\n"
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	countFile := filepath.Join(tmp, "count")
	bin := writeTestCatalogBin(t, binDir, "agy", countFile, agyOut, 0)
	cacheDir := filepath.Join(tmp, "cache")
	env := []string{"PATH=/usr/bin:/bin", "ZN_MODEL_PREFLIGHT_CACHE_DIR=" + cacheDir}

	if r := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil); !r.OK {
		t.Fatalf("seed ProbeCLI = %+v", r)
	}
	files := testCatalogCacheFiles(t, cacheDir)
	if len(files) != 1 {
		t.Fatalf("seed cache files = %v, want 1", files)
	}
	cf := files[0]
	validRaw, err := os.ReadFile(cf)
	if err != nil {
		t.Fatal(err)
	}
	wantCount := 1

	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"wrong version", func(m map[string]any) { m["version"] = 2 }},
		{"zero created_at", func(m map[string]any) { m["created_at"] = 0 }},
		{"negative created_at", func(m map[string]any) { m["created_at"] = -1 }},
		{"empty stdout", func(m map[string]any) { m["stdout"] = "" }},
		{"unparseable stdout", func(m map[string]any) { m["stdout"] = "not a model catalog\n" }},
	} {
		if err := os.WriteFile(cf, validRaw, 0o600); err != nil {
			t.Fatal(err)
		}
		rewriteCacheJSON(t, cf, tc.mutate)
		r := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil)
		if !r.OK || r.Stdout != agyOut {
			t.Fatalf("%s: ProbeCLI = %+v", tc.name, r)
		}
		wantCount++
		if got := testCatalogCount(t, countFile); got != wantCount {
			t.Fatalf("%s: invocations = %d, want %d", tc.name, got, wantCount)
		}
	}

	// Symlinked cache directory refuses cache write and read without failing a valid live probe.
	realDir := filepath.Join(tmp, "real-cache")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(tmp, "link-cache")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	linkEnv := []string{"PATH=/usr/bin:/bin", "ZN_MODEL_PREFLIGHT_CACHE_DIR=" + linkDir}
	if r := guardutil.ProbeCLI(context.Background(), "agy", bin, linkEnv, nil); !r.OK {
		t.Fatalf("symlink cache dir ProbeCLI = %+v", r)
	}
	if got := testCatalogCacheFiles(t, realDir); len(got) != 0 {
		t.Fatalf("symlink cache dir unexpectedly wrote %v", got)
	}
	if got := testCatalogCount(t, countFile); got != wantCount+1 {
		t.Fatalf("symlink cache dir invocations = %d, want %d", got, wantCount+1)
	}
	wantCount++

	// Symlinked parent directory (<link>/model-preflight) refuses cache write and read without failing a valid live probe.
	realParent := filepath.Join(tmp, "real-parent")
	if err := os.MkdirAll(realParent, 0o700); err != nil {
		t.Fatal(err)
	}
	linkParent := filepath.Join(tmp, "link-parent")
	if err := os.Symlink(realParent, linkParent); err != nil {
		t.Fatal(err)
	}
	linkParentCache := filepath.Join(linkParent, "model-preflight")
	linkParentEnv := []string{"PATH=/usr/bin:/bin", "ZN_MODEL_PREFLIGHT_CACHE_DIR=" + linkParentCache}
	if r := guardutil.ProbeCLI(context.Background(), "agy", bin, linkParentEnv, nil); !r.OK {
		t.Fatalf("symlink parent ProbeCLI = %+v", r)
	}
	if got := testCatalogCacheFiles(t, filepath.Join(realParent, "model-preflight")); len(got) != 0 {
		t.Fatalf("symlink parent unexpectedly wrote %v", got)
	}
	if _, err := os.Lstat(filepath.Join(realParent, "model-preflight")); err == nil {
		t.Fatalf("symlink parent unexpectedly created leaf dir inside symlink target")
	}
	wantCount++
	if got := testCatalogCount(t, countFile); got != wantCount {
		t.Fatalf("symlink parent invocations = %d, want %d", got, wantCount)
	}

	// FIFO at the cache file path misses cache and completes promptly without hanging.
	if err := os.Remove(cf); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(cf, 0o600); err != nil {
		t.Fatalf("mkfifo failed: %v", err)
	}
	if r := guardutil.ProbeCLI(context.Background(), "agy", bin, env, nil); !r.OK || r.Stdout != agyOut {
		t.Fatalf("FIFO ProbeCLI = %+v", r)
	}
	wantCount++
	if got := testCatalogCount(t, countFile); got != wantCount {
		t.Fatalf("FIFO invocations = %d, want %d", got, wantCount)
	}

	// Timeout and TTL constants contract.
	if guardutil.PreflightTimeout != 60*time.Second {
		t.Fatalf("PreflightTimeout = %v, want 60s", guardutil.PreflightTimeout)
	}
	if guardutil.PreflightCacheTTL != 5*time.Minute {
		t.Fatalf("PreflightCacheTTL = %v, want 5m", guardutil.PreflightCacheTTL)
	}
}

func TestIsPostFinishPathAllowsLateHarvestAndLessons(t *testing.T) {
	t.Parallel()
	accept := []string{
		".trackers/z-nile/rafts/active/R0490/harvest.md",
		"z-nile/skills/zz-execute/lessons/late-harvest-lesson.md",
		"skills/zz-rules/lessons/wait-before-shortening-check.md",
		".trackers/z-nile/rafts/active/R0490/trace-002.md",
	}
	for _, p := range accept {
		if !guardutil.IsPostFinishPath(p, "R0490") {
			t.Errorf("IsPostFinishPath(%q, R0490) = false, want true", p)
		}
	}
	reject := []string{
		".trackers/z-nile/rafts/active/R0999/harvest.md",
		".claude/skills/zz-execute/lessons/late-harvest-lesson.md",
		"z-nile/skills/zz-execute/SKILL.md",
		"z-nile/skills/graduated.tsv",
		"z-nile/skills/zz-execute/lessons/sub/foo.md",
		"z-nile/skills/zz-execute/lessons/foo.txt",
		"z-nile/skills/zz-execute/lessons/../foo.md",
		"z-nile/go/internal/cmd/trace/trace.go",
	}
	for _, p := range reject {
		if guardutil.IsPostFinishPath(p, "R0490") {
			t.Errorf("IsPostFinishPath(%q, R0490) = true, want false", p)
		}
	}
}

func TestIdentityOfAndSameModelTrailingBracket(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id   string
		want guardutil.Identity
	}{
		{"claude-opus-4-6", guardutil.Identity{Family: "claude-opus-4-6"}},
		{"claude-opus-4-6[1m]", guardutil.Identity{Family: "claude-opus-4-6"}},
		{"claude-opus-4-6[1M]", guardutil.Identity{Family: "claude-opus-4-6"}},
		{"claude-opus-4-6-high[1m]", guardutil.Identity{Family: "claude-opus-4-6", Effort: "high"}},
		{"claude-opus-4-6-fast[200k]", guardutil.Identity{Family: "claude-opus-4-6", Fast: true}},
		{"claude-opus-4-6-high-fast[1m]", guardutil.Identity{Family: "claude-opus-4-6", Effort: "high", Fast: true}},
		{"claude-opus-4-6[1m][2m]", guardutil.Identity{Family: "claude-opus-4-6[1m]"}},
		{"claude-opus-4-6[1m]-high", guardutil.Identity{Family: "claude-opus-4-6[1m]", Effort: "high"}},
		{"claude-opus-4-6[]", guardutil.Identity{Family: "claude-opus-4-6[]"}},
		{"[1m]", guardutil.Identity{Family: "[1m]"}},
		{"claude-opus-4-6[1 m]", guardutil.Identity{Family: "claude-opus-4-6[1 m]"}},
		{"claude-opus-4-6[1/m]", guardutil.Identity{Family: "claude-opus-4-6[1/m]"}},
	}
	for _, tc := range cases {
		if got := guardutil.IdentityOf(tc.id); got != tc.want {
			t.Errorf("IdentityOf(%q) = %+v, want %+v", tc.id, got, tc.want)
		}
	}
	sameCases := []struct {
		a, b string
		want bool
	}{
		{"claude-opus-4-6[1m]", "claude-opus-4-6-high", true},
		{"claude-opus-4-6[1m][2m]", "claude-opus-4-6", false},
		{"claude-opus-4-6[1m][2m]", "claude-opus-4-6[1m]", false},
		{"claude-opus-4-6[1m]", "claude-sonnet-4-6[1m]", false},
		{"claude-opus-4-6[1m]", "", false},
	}
	for _, tc := range sameCases {
		if got := guardutil.SameModel(tc.a, tc.b); got != tc.want {
			t.Errorf("SameModel(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestIsModelIDTrailingBracket(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id   string
		want bool
	}{
		{"claude-opus-4-6", true},
		{"claude-opus-4-6[1m]", true},
		{"claude-opus-4-6[200k]", true},
		{"claude-opus-4-6-high[1m]", true},
		{"claude-opus-4-6[1.5m]", true},
		{"gpt-5.4[ctx_1m]", true},
		{"", false},
		{"[1m]", false},
		{"claude-opus-4-6[]", false},
		{"claude-opus-4-6[1m][2m]", false},
		{"claude-opus-4-6[1m]-high", false},
		{"claude-opus-4-6[[1m]]", false},
		{"claude-opus-4-6[1m", false},
		{"claude-opus-4-6[1 m]", false},
		{"claude-opus-4-6[1/m]", false},
		{"claude-opus-4-6[1m]]", false},
	}
	for _, tc := range cases {
		if got := guardutil.IsModelID(tc.id); got != tc.want {
			t.Errorf("IsModelID(%q) = %v, want %v", tc.id, got, tc.want)
		}
	}
}

func TestLegacyRolesAuthorMatchesWithoutEffort(t *testing.T) {
	t.Parallel()
	const legacyTOML = `
[fallback.kimi]
model = "kimi-code-k3.1-pro"
runtime = "kimi-cli"

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "high"

[roles.design-challenge]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "medium"
author = "design"
fallbacks = ["kimi"]

[roles.final-review]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "low"
`
	layer, err := guardutil.Parse(legacyTOML, ".models.toml")
	if err != nil {
		t.Fatalf("Parse legacy: %v", err)
	}
	layers := []guardutil.ModelsLayer{layer}
	sp, why := guardutil.ResolveActivity(layers, "claude", "design-review", "normal", "", "")
	if sp == nil {
		t.Fatalf("design-review on claude returned nil: %s", why)
	}
	if !sp.SameAsAuthor || sp.Writer != "claude-opus-5-5-high" {
		t.Errorf("legacy role author: SameAsAuthor=%v Writer=%q, want true and %q", sp.SameAsAuthor, sp.Writer, "claude-opus-5-5-high")
	}
	fb, why := guardutil.ResolveActivity(layers, "kimi", "design-review", "normal", "", "")
	if fb == nil {
		t.Fatalf("design-review on kimi returned nil: %s", why)
	}
	if fb.SameAsAuthor {
		t.Errorf("legacy fallback kimi: SameAsAuthor=true, want false")
	}
	for _, tc := range []struct {
		author   string
		wantSame bool
	}{
		{"claude-opus-5-5-high", true},
		{"claude-opus-5-5-high[1m]", true},
		{"claude-opus-5-5-high[1m][2m]", false},
		{"claude-sonnet-5-5-low", false},
	} {
		got, why, rerr := guardutil.ResolveReviewAt(layers, "claude", "final-review", "normal", []string{tc.author}, "", 0)
		if rerr != nil || got == nil {
			t.Fatalf("ResolveReviewAt(%q): got=%+v why=%q err=%v", tc.author, got, why, rerr)
		}
		if got.SameAsAuthor != tc.wantSame {
			t.Errorf("ResolveReviewAt(%q).SameAsAuthor = %v, want %v (Writer=%q)", tc.author, got.SameAsAuthor, tc.wantSame, got.Writer)
		}
		if tc.wantSame && got.Writer != tc.author {
			t.Errorf("ResolveReviewAt(%q).Writer = %q, want %q", tc.author, got.Writer, tc.author)
		}
	}
}
