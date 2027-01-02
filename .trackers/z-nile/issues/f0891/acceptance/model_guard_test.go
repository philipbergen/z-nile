package model_test

// f0891 AC2 (sequestered): `zn model` accepts higher/equal-tier sessions on aliases,
// non-delegated activities, and delegated activities (without run=dispatch), records
// `session=<actual>` on guard output, and refuses strictly lower-tier or unrankable sessions.
// Overlaid into z-nile/go/internal/cmd/model.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/model"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
)

const f0891ModelTOML = `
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
all = "light"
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

func f0891AgyEnv(t *testing.T, base, sessionModel string) []string {
	t.Helper()
	home := filepath.Join(base, "home-"+sessionModel)
	conv := "f0891-conv"
	logDir := filepath.Join(home, "brain", conv, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2027-01-01T10:00:00Z","model":"` + sessionModel + `","input_tokens":10,"output_tokens":5}` + "\n"
	if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	return gittest.Env(t,
		"ZN_LIVE=off",
		"ZN_CLI=agy",
		"HOME="+home,
		"ANTIGRAVITY_APP_DATA_DIR="+home,
		"ANTIGRAVITY_CONVERSATION_ID="+conv,
	)
}

func TestF0891AC2_ModelCLIAndGuardOutput(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(f0891ModelTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	gitEnv := gittest.Env(t, "ZN_LIVE=off")
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", gittest.Name},
		{"config", "user.email", gittest.Email},
		{"add", "-A"},
		{"commit", "-q", "-m", "seed"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"},
	} {
		if _, stderr, code, err := cli.GitRun(context.Background(), repo, gitEnv, args...); err != nil || code != 0 {
			t.Fatalf("git %v: %v %s", args, err, stderr)
		}
	}

	runModel := func(session string, pos []string, flags map[string][]string) (int, string, string) {
		var out, errBuf bytes.Buffer
		code := model.Run(context.Background(), pos, flags, query.Options{
			Dir:    repo,
			Env:    f0891AgyEnv(t, base, session),
			Stdout: &out,
			Stderr: &errBuf,
		})
		return code, strings.TrimSpace(out.String()), strings.TrimSpace(errBuf.String())
	}

	// Higher-tier (ultra) session on heavy delegated activity: allowed directly, no run=dispatch, records session=<actual>.
	code, out, errOut := runModel("gemini-4-neon-high", []string{"code"}, map[string][]string{"--risk": {"normal"}, "--cli": {"agy"}})
	if code != 0 || !strings.Contains(out, "model=gemini-4-neon-medium") || !strings.Contains(out, "session=gemini-4-neon-high") || strings.Contains(out, "run=dispatch") || errOut != "" {
		t.Fatalf("higher-tier delegated: code=%d out=%q err=%q", code, out, errOut)
	}

	// Equal catalog heavy session (gemini-helium-high at [clis.agy].light) on heavy alias: allowed, records session=<actual>.
	code, out, errOut = runModel("gemini-helium-high", []string{"heavy"}, map[string][]string{"--cli": {"agy"}})
	if code != 0 || !strings.Contains(out, "model=gemini-4-neon-medium") || !strings.Contains(out, "session=gemini-helium-high") {
		t.Fatalf("equal-tier alias: code=%d out=%q err=%q", code, out, errOut)
	}

	// Lower-tier (xlight) session on heavy delegated activity: still hands off via run=dispatch.
	code, out, errOut = runModel("gemini-helium-low", []string{"code"}, map[string][]string{"--risk": {"normal"}, "--cli": {"agy"}})
	if code != 0 || !strings.Contains(out, "session=gemini-helium-low run=dispatch") || !strings.Contains(errOut, "zn dispatch") {
		t.Fatalf("lower-tier delegated must hand off: code=%d out=%q err=%q", code, out, errOut)
	}

	// Lower-tier (xlight) session on heavy alias: refused (exit 1).
	code, out, errOut = runModel("gemini-helium-low", []string{"heavy"}, map[string][]string{"--cli": {"agy"}})
	if code != 1 || !strings.Contains(errOut, "gemini-helium-low") {
		t.Fatalf("lower-tier alias must exit 1: code=%d out=%q err=%q", code, out, errOut)
	}
}
