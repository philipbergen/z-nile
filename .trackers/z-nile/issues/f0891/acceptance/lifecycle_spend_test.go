package commit_test

// f0891 AC3 (sequestered): lifecycle guards for `zn commit`, `zn finish`, and `zn status`
// allow higher-tier and equal-tier sessions, refuse lower-tier or unrankable sessions,
// and record the actual live session model in spend rows.
// Overlaid into z-nile/go/internal/cmd/commit.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/commit"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
	"znile/internal/gittest"
)

const f0891LifecycleTOML = `
[catalog]
xlight = ["gemini-helium-low"]
light = ["gemini-helium-medium"]
heavy = ["gemini-helium-high", "gemini-4-neon-medium"]
ultra = ["gemini-helium-xhigh", "gemini-4-neon-high"]

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-"]
xlight = { model = "gemini-helium-low" }
light = { model = "gemini-helium-high" }
heavy = { model = "gemini-4-neon-medium" }
ultra = { model = "gemini-4-neon-high" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.design-review]
max_tokens = 3000000
all = "heavy"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "heavy"
[activities.code]
max_tokens = 12000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.final-review]
max_tokens = 3000000
all = "heavy"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func TestF0891AC3_LifecycleGuardsAndSpendAttribution(t *testing.T) {
	t.Parallel()

	// 1. Pure CheckGuard across status-preparing, status-prepared, commit-build, finish:
	// higher-tier and equal-tier pass; strictly lower and unrankable refuse.
	for _, cmd := range []string{"status-preparing", "status-prepared", "commit-build", "finish"} {
		if msg := model.CheckGuard(model.GuardFacts{
			Command: cmd, ID: "f0010", Raft: "R0010", CLI: "agy",
			Expected: "gemini-4-neon-medium", ExpectedRank: 3,
			Session: "gemini-4-neon-high", SessionRank: 4,
		}); msg != "" {
			t.Fatalf("%s refused higher-tier session: %q", cmd, msg)
		}
		if msg := model.CheckGuard(model.GuardFacts{
			Command: cmd, ID: "f0010", Raft: "R0010", CLI: "agy",
			Expected: "gemini-4-neon-medium", ExpectedRank: 3,
			Session: "gemini-helium-high", SessionRank: 3,
		}); msg != "" {
			t.Fatalf("%s refused equal-tier session: %q", cmd, msg)
		}
		if msg := model.CheckGuard(model.GuardFacts{
			Command: cmd, ID: "f0010", Raft: "R0010", CLI: "agy",
			Expected: "gemini-4-neon-medium", ExpectedRank: 3,
			Session: "gemini-helium-low", SessionRank: 1,
		}); msg == "" {
			t.Fatalf("%s allowed strictly lower-tier session", cmd)
		}
		if msg := model.CheckGuard(model.GuardFacts{
			Command: cmd, ID: "f0010", Raft: "R0010", CLI: "agy",
			Expected: "gemini-4-neon-medium", ExpectedRank: 3,
			Session: "gemini-unranked", SessionRank: 0,
		}); msg == "" {
			t.Fatalf("%s allowed unrankable session", cmd)
		}
	}

	// 2. End-to-end `zn commit` on a higher-tier agy session succeeds and records the actual session model in spend.d.
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	home := filepath.Join(base, "home")
	conv := "f0891-commit-conv"
	logDir := filepath.Join(home, "brain", conv, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	transcript := `{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2027-01-01T10:00:00Z","model":"gemini-4-neon-high","input_tokens":50,"output_tokens":20}` + "\n"
	if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}

	gitEnv := gittest.Env(t, "ZN_LIVE=off")
	runGit := func(dir string, args ...string) {
		t.Helper()
		if _, stderr, code, err := cli.GitRun(context.Background(), dir, gitEnv, args...); err != nil || code != 0 {
			t.Fatalf("git %v: %v %s", args, err, stderr)
		}
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", repo)
	runGit(repo, "config", "user.name", gittest.Name)
	runGit(repo, "config", "user.email", gittest.Email)
	runGit(repo, "remote", "add", "origin", origin)

	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".models.toml", f0891LifecycleTOML)
	write(".trackers/z-nile/rafts/active/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: Demo\nslug: demo\nissues: [f0010]\nstatus: active-a-b-c\n---\n# R0010\n")
	write(".trackers/z-nile/issues/active/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\nraft: R0010\nrisk: normal\nstatus: active-a-b-c\n---\n# f0010\n")
	runGit(repo, "add", "-A")
	runGit(repo, "commit", "-q", "-m", "seed")
	runGit(repo, "push", "-q", "-u", "origin", "main")
	runGit(repo, "checkout", "-q", "-b", "R0010/1/f0010")
	write("z-nile/hello.txt", "hello from ultra session\n")

	env := gittest.Env(t,
		"ZN_LIVE=off",
		"ZN_CLI=agy",
		"HOME="+home,
		"ANTIGRAVITY_APP_DATA_DIR="+home,
		"ANTIGRAVITY_CONVERSATION_ID="+conv,
	)
	var out, errBuf bytes.Buffer
	code := commit.Run(context.Background(), guardutil.Env{
		RepoRoot: repo,
		Environ:  env,
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"-m", "f0010: higher-tier commit"})
	if code != 0 {
		t.Fatalf("commit on higher-tier agy session failed (code=%d): stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	spendDir := filepath.Join(repo, ".trackers/z-nile/issues/active/f0010/spend.d")
	entries, err := os.ReadDir(spendDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected spend.d file after commit: err=%v entries=%v", err, entries)
	}
	foundActual := false
	for _, e := range entries {
		raw, rerr := os.ReadFile(filepath.Join(spendDir, e.Name()))
		if rerr == nil && strings.Contains(string(raw), "gemini-4-neon-high") {
			foundActual = true
			break
		}
	}
	if !foundActual {
		t.Fatal("spend.d row did not record actual live session model gemini-4-neon-high")
	}
}
