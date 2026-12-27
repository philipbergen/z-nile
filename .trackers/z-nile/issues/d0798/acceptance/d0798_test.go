package d0798_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestExplicitModelFlagWinsOverSessionModel(t *testing.T) {
	t.Parallel()
	znBin := os.Getenv("ZN_TEST_BIN")
	if znBin == "" {
		t.Fatal("ZN_TEST_BIN must be set to the zn binary path")
	}
	if _, err := os.Stat(znBin); err != nil {
		t.Fatalf("cannot find zn binary at %s: %v", znBin, err)
	}

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	mainDir := filepath.Join(tmp, "main")
	wtDir := filepath.Join(tmp, "wt")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatalf("mkdir mainDir: %v", err)
	}

	env := append(os.Environ(),
		"HOME="+home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"PICKMAN_PUBLISH=0",
		"ZN_NO_SESSION_LOG=1",
	)

	run := func(dir string, args ...string) (string, error) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// Initialize a throwaway git repo with a minimal backlog issue c0010.
	for _, args := range [][]string{
		{"git", "init", "-b", "main"},
		{"git", "config", "user.name", "Test"},
		{"git", "config", "user.email", "test@example.invalid"},
	} {
		if out, err := run(mainDir, args...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	issueRel := filepath.Join(".trackers", "z-nile", "issues", "c0010")
	issueDir := filepath.Join(mainDir, issueRel)
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatalf("mkdir issueDir: %v", err)
	}
	issueDoc := "---\nid: c0010\ntype: chore\ntitle: sample\nslug: sample\n---\n\n# c0010: sample\n"
	if err := os.WriteFile(filepath.Join(issueDir, "c0010.md"), []byte(issueDoc), 0o644); err != nil {
		t.Fatalf("write issue: %v", err)
	}
	trackerCfg := "root = \".trackers/z-nile\"\n"
	if err := os.WriteFile(filepath.Join(mainDir, ".trackers", "config.toml"), []byte(trackerCfg), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if out, err := run(mainDir, "git", "add", "."); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	if out, err := run(mainDir, "git", "commit", "-m", "init"); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
	if out, err := run(mainDir, "git", "worktree", "add", "-b", "prep-sample", wtDir, "main"); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	issueDir = filepath.Join(wtDir, issueRel)

	// Begin a spend span.
	if out, err := run(wtDir, znBin, "spend", "c0010", "--phase", "prep", "--begin"); err != nil {
		t.Fatalf("spend --begin: %v\n%s", err, out)
	}

	// Write a fake Claude session log with model "claude-test-1".
	now := time.Now().UTC()
	ts := now.Format("2006-01-02T15:04:05.000Z")
	claudeLine := `{"type":"assistant","timestamp":"` + ts + `","message":{"id":"msg_1","model":"claude-test-1","usage":{"input_tokens":100,"cache_creation_input_tokens":20,"output_tokens":30}}}` + "\n"
	claudeEnc := strings.NewReplacer("/", "-", ".", "-").Replace(strings.TrimRight(wtDir, "/"))
	sessionDir := filepath.Join(home, ".claude", "projects", claudeEnc)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatalf("mkdir sessionDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sessionDir, "s1.jsonl"), []byte(claudeLine), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}

	// Record spend with explicit --model claude-opus-4-6.
	if out, err := run(wtDir, znBin, "spend", "c0010", "--phase", "prep", "--model", "claude-opus-4-6", "--note", "prep-test"); err != nil {
		t.Fatalf("spend record: %v\n%s", err, out)
	}

	// Verify the recorded row keeps explicit --model claude-opus-4-6 rather than claude-test-1.
	spendPath := filepath.Join(issueDir, "spend.jsonl")
	raw, err := os.ReadFile(spendPath)
	if err != nil {
		t.Fatalf("read spend.jsonl: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, `"model":"claude-opus-4-6"`) && !strings.Contains(content, `"model": "claude-opus-4-6"`) {
		t.Fatalf("expected explicit model claude-opus-4-6 in spend.jsonl (at %s), got:\n%s", strconv.Quote(spendPath), content)
	}
	if strings.Contains(content, "claude-test-1") {
		t.Fatalf("measured session model claude-test-1 must not overwrite explicit --model; got:\n%s", content)
	}
}
