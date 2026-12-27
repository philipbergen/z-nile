package work_test

// f0802 (sequestered): `zn work --prefer` and `zn work next --prefer` (and `ZN_PREFER`)
// end-to-end validation, session instruction, mismatch prompt, unmatched notice,
// non-delegated waiting, and immutability of .models.toml. Overlaid into z-nile/go/internal/cmd/work.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/work"
	"znile/internal/gittest"
)

const f0802ModelsTOML = `
[catalog]
xlight = ["gemini-helium-low", "gemini-4-neon-low"]
light = ["gemini-helium-medium", "gemini-4-neon-medium"]
heavy = ["gemini-helium-high", "gemini-4-neon-high"]
ultra = ["gemini-helium-xhigh", "gemini-4-carbon"]

[clis.agy]
offers = ["gemini-helium-", "gemini-4-neon-", "gemini-4-carbon"]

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
`

func f0802SeedRepo(t *testing.T, sessionModel string) (repoDir, homeDir string, env []string) {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	repoDir = filepath.Join(base, "main")
	homeDir = filepath.Join(base, "home")
	gitEnv := gittest.Env(t, "ZN_LIVE=off")
	runGit := func(dir string, args ...string) {
		t.Helper()
		_, stderr, code, err := cli.GitRun(context.Background(), dir, gitEnv, args...)
		if err != nil || code != 0 {
			t.Fatalf("git %v failed (%d %v): %s", args, code, err, stderr)
		}
	}
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(repoDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(base, "init", "-q", "-b", "main", repoDir)
	runGit(repoDir, "config", "user.name", gittest.Name)
	runGit(repoDir, "config", "user.email", gittest.Email)
	runGit(repoDir, "remote", "add", "origin", origin)

	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	write(".models.toml", f0802ModelsTOML)
	write("z-nile/skills/z-work/SKILL.md", "---\nname: z-work\n---\n# Work\nDo the work.\n")
	// An unchallenged issue makes `zn work next` require the non-delegated `idea` activity if picked;
	// here we also seed a rework issue needing `idea` so CapabilityOfPreferred filters it.
	write(".trackers/z-nile/issues/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft: \ndepends_on: []\ndesign: draft\nrisk: normal\ncreated: 2026-12-26\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0010: One\n")
	write(".trackers/z-nile/issues/f0010/idea-review-001.md", "# Idea Review 001\n\nVerdict: approve\n")
	rwText, _, err := guardutil.AppendRework("", guardutil.NewReworkEntry{
		Stage:    "idea",
		When:     "2026-12-26T00:00:00Z",
		Guess:    "none",
		Rejected: strings.Repeat("a", 64),
		Owner:    "re-idea",
	})
	if err != nil {
		t.Fatalf("AppendRework: %v", err)
	}
	write(".trackers/z-nile/issues/f0010/rework.md", rwText)
	runGit(repoDir, "add", "-A")
	runGit(repoDir, "commit", "-q", "-m", "seed")
	runGit(repoDir, "push", "-q", "-u", "origin", "main")

	// Write a fake agy transcript reporting sessionModel.
	convID := "f0802-conv"
	logDir := filepath.Join(homeDir, "brain", convID, ".system_generated", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	transcript := `{"type":"PLANNER_RESPONSE","model":"` + sessionModel + `","status":"DONE"}` + "\n"
	if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(transcript), 0o644); err != nil {
		t.Fatal(err)
	}
	env = gittest.Env(t,
		"ZN_LIVE=off",
		"ZN_CLI=agy",
		"HOME="+homeDir,
		"ANTIGRAVITY_APP_DATA_DIR="+homeDir,
		"ANTIGRAVITY_CONVERSATION_ID="+convID,
	)
	return repoDir, homeDir, env
}

func f0802Run(repoDir string, env []string, args ...string) (int, string, string) {
	var out, errBuf bytes.Buffer
	code := work.Run(context.Background(), guardutil.Env{
		RepoRoot: repoDir,
		Environ:  env,
		Stdout:   &out,
		Stderr:   &errBuf,
	}, args)
	return code, out.String(), errBuf.String()
}

func TestF0802AC3_WorkPreferCLIAndMismatchPrompt(t *testing.T) {
	repoDir, _, env := f0802SeedRepo(t, "gemini-helium-low")
	modelsBefore, err := os.ReadFile(filepath.Join(repoDir, ".models.toml"))
	if err != nil {
		t.Fatal(err)
	}

	// 1. Invalid --prefer values and ZN_PREFER fail closed (non-zero, naming the flag/var).
	for _, tc := range [][]string{
		{"--prefer", ""},
		{"--prefer", "bad model"},
		{"--prefer", "a", "--prefer", "b"},
		{"next", "--prefer", "bad model"},
	} {
		code, _, stderr := f0802Run(repoDir, env, tc...)
		if code == 0 || !strings.Contains(stderr, "--prefer") {
			t.Fatalf("work %v = (code=%d, stderr=%q), want non-zero naming --prefer", tc, code, stderr)
		}
	}
	badEnv := append(append([]string{}, env...), "ZN_PREFER=bad model")
	if code, _, stderr := f0802Run(repoDir, badEnv, "next"); code == 0 || !strings.Contains(stderr, "ZN_PREFER") {
		t.Fatalf("work next with bad ZN_PREFER = (code=%d, stderr=%q), want non-zero naming ZN_PREFER", code, stderr)
	}

	// 2. `zn work --prefer gemini-4-neon` prints session instruction on stdout and mismatch prompt on stderr.
	code, stdout, stderr := f0802Run(repoDir, env, "--prefer", "gemini-4-neon")
	if code != 0 {
		t.Fatalf("work --prefer failed (%d): stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "--prefer gemini-4-neon") || !strings.Contains(stdout, "ZN_PREFER") {
		t.Fatalf("work --prefer stdout missing instruction: %q", stdout)
	}
	for _, want := range []string{"mismatch", "agy", "gemini-helium-low", "gemini-4-neon", "/model "} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("work --prefer stderr missing %q: %q", want, stderr)
		}
	}

	// 3. `zn work next --prefer gemini-4-neon-low` emits mismatch prompt and waits on non-delegated idea activity.
	code, stdout, stderr = f0802Run(repoDir, env, "next", "--prefer", "gemini-4-neon-low")
	if code != 0 {
		t.Fatalf("work next --prefer failed (%d): stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "mismatch") || !strings.Contains(stderr, "gemini-4-neon-low") {
		t.Fatalf("work next --prefer stderr missing mismatch prompt: %q", stderr)
	}
	if !strings.Contains(stdout, "wait") || !strings.Contains(stdout, "gemini-4-neon-low") {
		t.Fatalf("work next --prefer stdout = %q, want wait naming gemini-4-neon-low", stdout)
	}

	// 4. Matching family emits no mismatch prompt.
	_, _, stderrMatch := f0802Run(repoDir, env, "--prefer", "gemini-helium")
	if strings.Contains(stderrMatch, "mismatch") {
		t.Fatalf("matching family emitted unexpected mismatch prompt: %q", stderrMatch)
	}

	// 5. Unmatched valid model ID emits both unmatched notice and mismatch prompt without crashing.
	code, _, stderrUnmatched := f0802Run(repoDir, env, "next", "--prefer", "claude-opus-5-5")
	if code != 0 {
		t.Fatalf("work next --prefer unmatched failed (%d): %q", code, stderrUnmatched)
	}
	if !strings.Contains(stderrUnmatched, "claude-opus-5-5") || !strings.Contains(stderrUnmatched, "matches no model") {
		t.Fatalf("unmatched stderr missing notice: %q", stderrUnmatched)
	}
	if !strings.Contains(stderrUnmatched, "mismatch") {
		t.Fatalf("unmatched stderr missing mismatch prompt: %q", stderrUnmatched)
	}

	// 6. .models.toml remains byte-for-byte untouched.
	modelsAfter, err := os.ReadFile(filepath.Join(repoDir, ".models.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(modelsBefore, modelsAfter) {
		t.Fatal("zn work --prefer mutated .models.toml")
	}
}
